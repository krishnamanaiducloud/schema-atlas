package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"
)

func TestIdentity(t *testing.T) {
	old, prev, root, client, ck := config, store, authRoot, oidcHTTP, cookie
	defer func() { config, store, authRoot, oidcHTTP, cookie = old, prev, root, client, ck }()
	authRoot = t.TempDir() + "/"
	cookie = "__Host-atlas"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signing, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	var issuer, nonce, challenge, group, shape string
	var down, badNonce, missingMFA bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(M{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			if r.FormValue("code") != "approved" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != challenge {
				http.Error(w, "invalid", 400)
				return
			}
			claims := M{"iss": issuer, "aud": "atlas", "sub": "account", "nonce": nonce, "groups": []string{group}, "amr": []string{"mfa"}, "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix()}
			switch shape {
			case "expired":
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			case "issuer":
				claims["iss"] = "https://wrong.invalid"
			case "audience":
				claims["aud"] = "unrelated"
			case "missing":
				delete(claims, "groups")
			case "google":
				claims["hd"] = "example.invalid"
				delete(claims, "groups")
			case "auth0":
				claims["https://atlas.invalid/groups"] = claims["groups"]
				delete(claims, "groups")
			case "keycloak":
				claims["realm_access"] = M{"roles": []string{"admin"}}
				delete(claims, "groups")
			case "entra":
				claims["groups"] = []string{"00000000-0000-4000-8000-000000000012"}
			case "okta":
				claims["groups"] = []string{"read", "ops"}
			case "multi":
				claims["aud"] = []string{"atlas", "second"}
				claims["azp"] = "second"
			}
			if badNonce {
				claims["nonce"] = "mismatch"
			}
			if missingMFA {
				delete(claims, "amr")
			}
			raw, err := jwt.Signed(signing).Claims(claims).Serialize()
			if err != nil {
				t.Error(err)
				return
			}
			json.NewEncoder(w).Encode(M{"id_token": raw, "access_token": "fixture", "token_type": "Bearer"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL
	oidcHTTP = server.Client()
	config = Config{Secure: true, Seconds: 600, Retention: 300, Days: 1, Identity: Identity{Issuer: issuer, RedirectURL: "https://portal.test/auth/callback", ClientID: "atlas", DisableLocal: true, RequireMFA: true, Groups: map[string]string{"ops": "operator", "read": "viewer", "admins": "admin"}}}
	if err := os.WriteFile(authRoot+"client-secret", []byte(random()), 0600); err != nil {
		t.Fatal(err)
	}
	if !config.Identity.valid() {
		t.Fatal("invalid configuration")
	}
	dir := t.TempDir()
	dbURL := os.Getenv("SCHEMA_ATLAS_TEST_DATABASE_URL")
	if dbURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		db, e := pgx.Connect(ctx, dbURL)
		if e != nil {
			t.Fatalf("fixture database unavailable: %T", e)
		}
		defer db.Close(ctx)
		schema := "identity_" + random()[:16]
		if _, e = db.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if _, e := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); e != nil {
				t.Error(e)
			}
		}()
		t.Setenv("PGOPTIONS", "-c search_path="+schema)
		check, e := pgx.Connect(ctx, dbURL)
		if e != nil {
			t.Fatalf("schema connection: %T", e)
		}
		defer check.Close(ctx)
		var actual string
		if e = check.QueryRow(ctx, "SELECT current_schema()").Scan(&actual); e != nil || actual != schema {
			t.Fatal("unexpected test schema")
		}
	}
	store, err = openStore(filepath.Join(dir, "state"), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	if dbURL != "" {
		defer store.db.Close()
	}
	primary := store
	request := func(path, body string, c *http.Cookie, csrf string) *httptest.ResponseRecorder {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "https://portal.test"+path, strings.NewReader(body))
		r.TLS = &tls.ConnectionState{}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-SchemaAtlas", "1")
		r.Header.Set("X-CSRF", csrf)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		serve(w, r)
		return w
	}
	if request("/api", "{\"Action\":\"login\"}", nil, "").Code != 403 {
		t.Fatal("local bypass")
	}
	for _, test := range []struct {
		group, role string
		bad, mfa    bool
		status      int
	}{
		{"expired", "", false, false, 401}, {"issuer", "", false, false, 401}, {"audience", "", false, false, 401}, {"missing", "", false, false, 403},
		{"okta", "operator", false, false, 303}, {"entra", "viewer", false, false, 303}, {"auth0", "operator", false, false, 303}, {"google", "", false, false, 403}, {"keycloak", "", false, false, 403}, {"multi", "", false, false, 403},
		{"read", "viewer", false, false, 303}, {"ops", "operator", false, false, 303}, {"admins", "admin", false, false, 303}, {"none", "", false, false, 403}, {"ops", "", true, false, 401}, {"admins", "", false, true, 403},
	} {
		group, badNonce, missingMFA = test.group, test.bad, test.mfa
		shape = test.group
		config.Identity.GroupsClaim = "groups"
		if shape == "auth0" {
			config.Identity.GroupsClaim = "https://atlas.invalid/groups"
			group = "ops"
		}
		if shape == "entra" {
			config.Identity.Groups["00000000-0000-4000-8000-000000000012"] = "viewer"
		}
		response := request("/auth/login", "", nil, "")
		if response.Code != 302 {
			t.Fatalf("start %d", response.Code)
		}
		u, _ := url.Parse(response.Header().Get("Location"))
		q := u.Query()
		nonce = q.Get("nonce")
		challenge = q.Get("code_challenge")
		if nonce == "" || q.Get("code_challenge_method") != "S256" || challenge == "" {
			t.Fatal("missing challenge")
		}
		browser := response.Result().Cookies()[0]
		path := "/auth/callback?code=approved&state=" + url.QueryEscape(q.Get("state"))
		if request(path, "", nil, "").Code != 403 {
			t.Fatal("missing flow cookie accepted")
		}
		other, e := openStore(filepath.Join(dir, "state"), dbURL)
		if e != nil {
			t.Fatal(e)
		}
		if dbURL != "" {
			defer other.db.Close()
		}
		store = other
		got := request(path, "", browser, "")
		store = primary
		if got.Code != test.status {
			t.Fatalf("callback %s: %d", group, got.Code)
		}
		if request(path, "", browser, "").Code != 403 {
			t.Fatal("replay")
		}
		if got.Code != 303 {
			continue
		}
		login := got.Result().Cookies()[1]
		if !login.Secure || !login.HttpOnly {
			t.Fatal("insecure session")
		}
		var state struct{ Role, CSRF string }
		resp := request("/api", "{\"Action\":\"session\"}", login, "")
		if json.Unmarshal(resp.Body.Bytes(), &state) != nil || state.Role != test.role {
			t.Fatal("incorrect role")
		}
		if request("/api", "{\"Action\":\"logout\"}", login, state.CSRF).Code != 200 || request("/api", "{\"Action\":\"session\"}", login, "").Code != 401 {
			t.Fatal("logout")
		}
	}
	down = true
	if request("/auth/login", "", nil, "").Code != 503 {
		t.Fatal("outage")
	}
	config.Identity = Identity{}
	hash, _ := bcrypt.GenerateFromPassword([]byte("fixture"), 10)
	seed := strings.Repeat("A", 32)
	raw, _ := json.Marshal(map[string]User{"tester": {Role: "viewer", Hash: string(hash), TOTP: seed}})
	if err := os.WriteFile(authRoot+"users.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	body := func(code string) string {
		b, _ := json.Marshal(Input{Action: "login", User: "tester", Password: "fixture", OTP: code})
		return string(b)
	}
	if request("/api", body(""), nil, "").Code != 401 {
		t.Fatal("OTP missing")
	}
	code, _ := totp.GenerateCode(seed, time.Now())
	if request("/api", body("wrong"), nil, "").Code != 401 {
		t.Fatal("wrong code")
	}
	signed := request("/api", body(code), nil, "")
	if signed.Code != 200 || request("/api", body(code), nil, "").Code != 401 {
		t.Fatal("TOTP verification or replay")
	}
	saved := signed.Result().Cookies()[0]
	setUser := func(seed string, hash []byte) {
		raw, _ = json.Marshal(map[string]User{"tester": {Role: "viewer", Hash: string(hash), TOTP: seed}})
		if os.WriteFile(authRoot+"users.json", raw, 0600) != nil {
			t.Fatal("rotation")
		}
	}
	setUser("", hash)
	config.RequireTOTP = true
	if users() != nil {
		t.Fatal("missing enrollment")
	}
	config.RequireTOTP = false
	if request("/api", "{\"Action\":\"session\"}", saved, "").Code != 401 {
		t.Fatal("removed factor retained session")
	}
	oldSession := request("/api", body(""), nil, "")
	if oldSession.Code != 200 {
		t.Fatal("legacy login")
	}
	fresh := random()
	newHash, _ := bcrypt.GenerateFromPassword([]byte(fresh), 10)
	setUser("", newHash)
	if request("/api", "{\"Action\":\"session\"}", oldSession.Result().Cookies()[0], "").Code != 401 || request("/api", body(""), nil, "").Code != 401 {
		t.Fatal("old credentials accepted")
	}
	loginBody, _ := json.Marshal(Input{Action: "login", User: "tester", Password: fresh})
	if request("/api", string(loginBody), nil, "").Code != 200 {
		t.Fatal("rotated login")
	}

}
