package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	a "github.com/krishnamanaiducloud/schema-atlas/internal/adapter"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

//go:embed web/*
var ui embed.FS

//go:embed VERSION
var version string

type M = map[string]any
type User struct{ Role, Hash, TOTP string }
type Config struct {
	Identity                       Identity
	Seconds, Retention, Days, Slow int
	Targets                        []a.Target
	Secure, Demo, RequireTOTP      bool
}

var config Config
var store *Store
var targets = map[string]a.Target{}
var draining atomic.Bool
var cookie = "atlas"
var privateNote = regexp.MustCompile(`(?i)[\x00-\x1f]|://|bearer\s|(?:password|secret|token|api.?key)\s*[:=]`)
var slots = make(chan struct{}, 12)

func main() {
	version = strings.TrimSpace(version)
	if json.Unmarshal([]byte(secret("/config/settings.json")), &config) != nil || config.Seconds < 10 || config.Retention < 10 || config.Slow < 1 || config.Days < 1 {
		log.Fatal("Invalid settings")
	}
	if len(os.Args) == 2 && os.Args[1] == "health" {
		os.Exit(probe(config.Secure))
	}
	for _, t := range config.Targets {
		if !config.Demo && (!config.Secure || !t.TLS) || t.Validate() != nil || targets[t.ID].ID != "" || config.Demo != t.Demo {
			log.Fatal("Invalid or mixed demo configuration")
		}
		targets[t.ID] = t
	}
	if !config.Identity.valid() || !config.Identity.DisableLocal && len(users()) == 0 {
		log.Fatal("Invalid identity Secret")
	}
	var err error
	db := secret("/metadata/url")
	if !config.Demo && db != "" {
		u, e := url.Parse(db)
		if e != nil || u.RawQuery != "sslmode=verify-full" || u.Fragment != "" || u.Scheme != "postgresql" || u.Hostname() == "" {
			log.Fatal("External metadata requires a verified PostgreSQL TLS URL")
		}
	}
	if os.Getenv("SHARED") == "true" && db == "" {
		log.Fatal("Shared storage is required")
	}
	store, err = openStore("/data/state.json", db)
	if err != nil {
		reason := "other"
		for _, kind := range []string{"no such host", "no such file", "permission denied", "refused", "timeout", "user", "socket", "failed to parse", "unknown", "tls", "context deadline", "unable to open", "password authentication", "invalid", "no pg_hba", "already exists", "duplicate key", "database does not exist", "cannot connect"} {
			if strings.Contains(strings.ToLower(err.Error()), kind) {
				reason = kind
				break
			}
		}
		log.Fatalf("Metadata unavailable (%T, %s)", err, reason)
	}
	srv := http.Server{Addr: ":8080", Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	// EndpointSlice and proxy updates can lag behind SIGTERM. Keep serving
	// existing routes while withdrawing readiness, then finish active work.
	shutdown, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	done := make(chan error, 1)
	go func() {
		<-shutdown.Done()
		draining.Store(true)
		time.Sleep(6 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		done <- srv.Shutdown(ctx)
	}()
	if config.Secure {
		cookie = "__Host-atlas"
		err = srv.ListenAndServeTLS("/tls/tls.crt", "/tls/tls.key")
	} else {
		err = srv.ListenAndServe()
	}
	if !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Listener failed")
	}
	if <-done != nil {
		log.Fatal("Graceful shutdown deadline exceeded")
	}
}
func users() map[string]User {
	m := map[string]User{}
	if json.Unmarshal([]byte(secret(authRoot+"users.json")), &m) != nil {
		return nil
	}
	for name, u := range m {
		cost, err := bcrypt.Cost([]byte(u.Hash))
		if (config.RequireTOTP || u.TOTP != "") && !regexp.MustCompile("^[A-Z2-7]{32}$").MatchString(u.TOTP) || !a.ID.MatchString(name) || err != nil || cost < 10 || cost > 14 || (u.Role != "admin" && u.Role != "operator" && u.Role != "viewer") {
			return nil
		}
	}
	return m
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func random() string         { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func send(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, msg string) { send(w, status, M{"error": msg}) }

type Input struct {
	Action, User, Password, OTP, Target, Key, Value string
	Read                                            a.Request
}

func serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.TLS != nil {
		h.Set("Strict-Transport-Security", "max-age=86400")
	}
	if r.URL.Path == "/healthz" {
		send(w, 200, M{"version": version})
		return
	}
	if r.URL.Path == "/readyz" {
		if draining.Load() {
			fail(w, 503, "Draining")
			return
		}
		if !config.Identity.valid() || !config.Identity.DisableLocal && len(users()) == 0 || store.db != nil && store.db.Ping(r.Context()) != nil {
			fail(w, 503, "Unavailable")
			return
		}
		send(w, 200, true)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/auth/") {
		identityRoute(w, r)
		return
	}
	if r.URL.Path != "/api" {
		name := map[string]string{"/": "index.html", "/app.js": "app.js", "/app.css": "app.css", "/mark.svg": "mark.svg"}[r.URL.Path]
		if name == "" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		b, _ := ui.ReadFile("web/" + name)
		h.Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "application/javascript", "app.css": "text/css", "mark.svg": "image/svg+xml"}[name])
		w.Write(b)
		return
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-SchemaAtlas") != "1" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != scheme+"://"+r.Host {
		fail(w, 403, "Same-origin JSON requests only")
		return
	}
	var in Input
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "Invalid request")
		return
	}
	w.Header().Set("X-Atlas-Version", version)
	if in.Action == "login" {
		login(w, in)
		return
	}
	var session Session
	var snapshot State
	var id string
	if c, e := r.Cookie(cookie); e == nil {
		id = digest(c.Value)
	}
	if store.view(func(st *State) { session = st.Sessions[id]; snapshot = *st }) != nil {
		fail(w, 503, "Metadata unavailable")
		return
	}
	if !validSession(session) {
		if in.Action == "bootstrap" {
			send(w, 200, false)
			return
		}
		fail(w, 401, "Sign in to continue")
		return
	}
	if in.Action != "session" && in.Action != "bootstrap" && subtle.ConstantTimeCompare([]byte(session.CSRF), []byte(r.Header.Get("X-CSRF"))) != 1 {
		fail(w, 403, "Refresh your session")
		return
	}
	if in.Action == "bootstrap" || in.Action == "session" || in.Action == "state" {
		prefs := snapshot.Prefs[session.User]
		var audit []Audit
		for _, v := range snapshot.Audit {
			if session.Role != "viewer" || v.User == session.User {
				audit = append(audit, v)
			}
		}
		ts := []M{}
		for _, t := range config.Targets {
			if t.AvailableToAdd && !snapshot.Added[t.ID] && session.Role != "admin" {
				continue
			}
			env := t.Environment
			if label := snapshot.Labels[t.ID]; label != "" {
				env = label
			}
			credKey := "password"
			if t.URI {
				credKey = "uri"
			}
			item := M{"Public": t.Public, "ID": t.ID, "Type": t.Type, "Database": t.Database, "Environment": env, "TLS": t.TLS, "Demo": t.Demo, "Rows": t.Rows, "Timeout": t.Timeout, "Catalog": t.AvailableToAdd && !snapshot.Added[t.ID], "Disabled": snapshot.Disabled[t.ID] || t.AvailableToAdd && !snapshot.Added[t.ID], "Ready": secret("/targets/"+t.Secret+"/"+credKey) != "", "Spec": a.Registry[t.Type]}
			if session.Role == "admin" {
				item["Host"] = t.Addr()
				item["Ref"] = t.Secret
			}
			ts = append(ts, item)
		}
		send(w, 200, M{"User": session.User, "Role": session.Role, "CSRF": session.CSRF, "Expires": session.Expires, "Targets": ts, "Adapters": a.Registry, "Audit": audit, "Preferences": prefs, "Decisions": snapshot.Decisions, "Version": version, "Demo": config.Demo, "Slow": config.Slow, "Days": config.Days, "Retention": config.Retention, "Shared": store.db != nil, "Secure": config.Secure})
		return
	}
	rec := Audit{User: session.User, At: time.Now().Unix(), Action: in.Action, Result: "Completed"}
	if !a.ID.MatchString(in.Action) {
		fail(w, 400, "Invalid action")
		return
	}
	t, exists := targets[in.Target]
	if exists {
		rec.Target = t.ID
	}
	if a.Name.MatchString(in.Read.Object) {
		rec.Object = in.Read.Object
	}
	finish := func(status int, payload any, edit func(*State)) {
		if status >= 400 {
			rec.Result = http.StatusText(status)
		}
		if store.change(func(st *State) {
			if edit != nil {
				edit(st)
			}
			st.Audit = append(st.Audit, rec)
		}) != nil {
			fail(w, 503, "Audit unavailable")
			return
		}
		if status >= 400 {
			fail(w, status, payload.(string))
		} else {
			send(w, status, payload)
		}
	}
	denied := func() { finish(403, "Permission denied. Inventory queries are read-only.", nil) }
	switch in.Action {
	case "logout":
		http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", Secure: config.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		finish(200, true, func(st *State) { delete(st.Sessions, id) })
		return
	case "theme", "favorite", "save", "forget":
		if in.Action == "theme" && in.Value != "light" && in.Value != "dark" || (in.Action == "favorite" || in.Action == "forget") && !validKey(in.Key) || len(in.Key) > 128 || len(in.Value) > 4096 || in.Action == "save" && (!exists || !safeSaved(t, in)) {
			finish(400, "Only a valid read template can be saved. Do not include credentials.", nil)
			return
		}
		finish(200, true, func(st *State) {
			p := st.Prefs[session.User]
			if p.Saved == nil {
				p.Saved = map[string]string{}
			}
			if p.Favorites == nil {
				p.Favorites = map[string]bool{}
			}
			switch in.Action {
			case "theme":
				if in.Value == "dark" || in.Value == "light" {
					p.Theme = in.Value
				}
			case "favorite":
				if in.Value == "remove" || in.Value != "add" && p.Favorites[in.Key] {
					delete(p.Favorites, in.Key)
				} else if len(p.Favorites) < 100 {
					p.Favorites[in.Key] = true
				}
			case "forget":
				delete(p.Saved, in.Key)
			case "save":
				if _, ok := p.Saved[in.Key]; ok || len(p.Saved) < 50 {
					p.Saved[in.Key] = in.Value
				}
			}
			st.Prefs[session.User] = p
		})
		return
	case "exportaudit":
		if session.Role == "viewer" {
			denied()
			return
		}
		finish(200, snapshot.Audit, nil)
		return
	}
	if !exists {
		finish(400, "Select an approved connection", nil)
		return
	}
	switch in.Action {
	case "add":
		if session.Role != "admin" || !t.AvailableToAdd {
			denied()
			return
		}
		finish(200, true, func(st *State) {
			if st.Added == nil {
				st.Added = map[string]bool{}
			}
			st.Added[t.ID] = true
		})
		return
	case "enable", "disable", "label":
		if session.Role != "admin" {
			denied()
			return
		}
		if in.Action == "label" && !regexp.MustCompile("^[a-zA-Z0-9 _-]{1,40}$").MatchString(in.Value) {
			finish(400, "Use a short environment name", nil)
			return
		}
		finish(200, true, func(st *State) {
			if in.Action == "label" {
				st.Labels[t.ID] = in.Value
			} else {
				st.Disabled[t.ID] = in.Action == "disable"
			}
		})
		return
	case "dismiss", "snooze", "reopen", "reviewed":
		if session.Role == "viewer" {
			denied()
			return
		}
		if !strings.HasPrefix(in.Key, t.ID+"/") || len(in.Key) > 150 || len(in.Value) > 160 || strings.TrimSpace(in.Value) == "" || privateNote.MatchString(in.Value+in.Key) {
			finish(400, "A reason is required", nil)
			return
		}
		finish(200, true, func(st *State) {
			if in.Action == "reopen" {
				delete(st.Decisions, in.Key)
				return
			}
			d := Decision{Status: in.Action, Reason: in.Value, User: session.User}
			if in.Action == "reviewed" {
				d.ReviewedAt = time.Now().Unix()
				for _, item := range st.Audit {
					if item.Target == t.ID && item.Action == "read" && item.Result == "Completed" && t.ID+"/"+item.Fingerprint == in.Key {
						d.BaselineMS += item.MS
						d.Samples++
					}
				}
				if d.Samples > 0 {
					d.BaselineMS /= d.Samples
				}
			}
			if in.Action == "snooze" {
				d.Until = time.Now().Add(24 * time.Hour).Unix()
			}
			st.Decisions[in.Key] = d
		})
		return
	case "export":
		if session.Role == "viewer" {
			denied()
			return
		}
		in.Read.Export = true
	case "read", "explain", "test", "discover":
	default:
		denied()
		return
	}
	if snapshot.Disabled[t.ID] || t.AvailableToAdd && !snapshot.Added[t.ID] {
		finish(409, "Connection disabled by an administrator", nil)
		return
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		finish(429, "Portal busy. Try again shortly.", nil)
		return
	}
	start := time.Now()
	res, e := execute(r.Context(), t, in, &rec)
	rec.MS = int(time.Since(start).Milliseconds())
	if e != nil {
		switch {
		case errors.Is(e, a.Invalid):
			finish(400, "Unsupported read. Use the adapter example and bounded limits.", nil)
		case errors.Is(e, a.Large):
			finish(413, "Result too large. Reduce the limit.", nil)
		case errors.Is(e, context.DeadlineExceeded):
			finish(504, "Read timed out", nil)
		default:
			finish(502, connectionHint(e), nil)
		}
		return
	}
	finish(200, res, nil)
}
func validKey(key string) bool {
	id, obj, ok := strings.Cut(key, "/")
	return ok && a.ID.MatchString(id) && a.Name.MatchString(obj)
}
func safeSaved(t a.Target, in Input) bool {
	return a.Name.MatchString(in.Read.Object) && in.Key == t.ID+"/"+in.Read.Object && in.Value == strings.ReplaceAll(a.Registry[t.Type].Example, "{object}", in.Read.Object)
}
func execute(ctx context.Context, t a.Target, in Input, rec *Audit) (any, error) {
	path := "/targets/" + t.Secret + "/"
	user, pw, e := t.LoadSecret(path)
	if e != nil {
		return nil, e
	}
	conn, e := a.Registry[t.Type].Dial(t, user, pw)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(t.Timeout)*time.Millisecond)
	defer cancel()
	if in.Action == "test" {
		started := time.Now()
		if err := conn.Test(ctx); err != nil {
			return nil, err
		}
		if in.Key != "details" {
			return true, nil
		}
		elapsed := time.Since(started).Milliseconds()
		return M{"Connected": true, "LatencyMS": elapsed, "ServerVersion": a.ServerVersion(ctx, conn), "Capabilities": a.Registry[t.Type].Capabilities, "TLS": t.TLS, "Engine": t.Type, "Public": t.Public}, nil
	}
	if in.Action == "discover" {
		return conn.Discover(ctx)
	}
	r := in.Read
	r.Explain = in.Action == "explain"
	r.Export = in.Action == "export"
	if r.Export {
		r.Limit = t.Rows
		r.Offset = 0
	}
	sub, stop, e := t.Context(ctx, &r)
	if e != nil {
		return nil, e
	}
	defer stop()
	shape := regexp.MustCompile(`'[^']*'|"[^"]*"|[0-9]+`).ReplaceAllString(r.Query, "?")
	rec.Fingerprint = digest(t.Type + "/" + r.Object + "/" + shape)[:16]
	result, e := conn.Read(sub, r)
	rec.Rows = len(result.Rows)
	if e == nil {
		rec.Plan = result.Plan
		if t.Type == "postgres" {
			if match := regexp.MustCompile("(?i)where +([a-z_][a-z0-9_]*) *=").FindStringSubmatch(r.Query); match != nil {
				rec.Field = match[1]
			}
		}
		if t.Type == "mongodb" {
			var q []map[string]M
			if json.Unmarshal([]byte(r.Query), &q) == nil && len(q) == 1 && len(q[0]["$match"]) == 1 {
				for k := range q[0]["$match"] {
					rec.Field = k
				}
			}
		}
	}
	if sub.Err() != nil {
		return nil, sub.Err()
	}
	return result, e
}
func login(w http.ResponseWriter, in Input) {
	if config.Identity.DisableLocal {
		fail(w, 403, "Local login disabled")
		return
	}
	now := time.Now().Unix()
	u, ok := users()[in.User]
	name := "unknown"
	if ok {
		name = in.User
	}
	denied := false
	if store.change(func(st *State) {
		if len(st.Failures[name]) >= 5 || len(st.Failures["*"]) >= 60 {
			denied = true
			return
		}
		st.Failures[name] = append(st.Failures[name], now)
		st.Failures["*"] = append(st.Failures["*"], now)
	}) != nil {
		fail(w, 503, "Metadata unavailable")
		return
	}
	if denied {
		fail(w, 429, "Too many attempts. Wait one minute.")
		return
	}
	if !ok {
		for _, v := range users() {
			u = v
			break
		}
	}
	match := bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(in.Password)) == nil && ok && allowedCode(u, in.OTP, now)
	token := random()
	sess := Session{name, u.Role, random(), digest(u.Role + u.Hash + u.TOTP), now + int64(config.Seconds)}
	if store.change(func(st *State) {
		result := "Denied"
		if match && u.TOTP != "" {
			if st.UsedOTP == nil {
				st.UsedOTP = map[string]int64{}
			}
			if st.UsedOTP[name] > now {
				match = false
			} else {
				st.UsedOTP[name] = (now/30 + 1) * 30
			}
		}
		if match {
			result = "Completed"
			delete(st.Failures, name)
			st.Sessions[digest(token)] = sess
		}
		st.Audit = append(st.Audit, Audit{At: now, User: name, Action: "login", Result: result})
	}) != nil {
		fail(w, 503, "Metadata unavailable")
		return
	}
	if !match {
		fail(w, 401, "Invalid credentials")
		return
	}
	loginCookie(w, token, config.Seconds)
	send(w, 200, true)
}
