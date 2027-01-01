package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/pquerna/otp/totp"
	"golang.org/x/oauth2"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Identity struct {
	Issuer, ClientID, RedirectURL, GroupsClaim string
	DisableLocal, RequireMFA                   bool
	Scopes                                     []string
	Groups                                     map[string]string
}
type Challenge struct {
	Binding, Nonce, Verifier, Generation string
	Until                                int64
}

var authRoot = "/auth/"
var oidcHTTP = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func httpsURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}
func (a Identity) enabled() bool { return a.Issuer != "" }
func (a Identity) valid() bool {
	if !a.enabled() {
		return !a.DisableLocal
	}
	if !config.Secure || !httpsURL(a.Issuer) || strings.Contains(a.Issuer, "?") || !httpsURL(a.RedirectURL) || !strings.HasSuffix(a.RedirectURL, "/auth/callback") || strings.Contains(a.RedirectURL, "?") || a.ClientID == "" || len(a.Groups) == 0 || secret(authRoot+"client-secret") == "" {
		return false
	}
	for group, role := range a.Groups {
		if group == "" || (role != "viewer" && role != "operator" && role != "admin") {
			return false
		}
	}
	return true
}
func (a Identity) generation() string { b, _ := json.Marshal(a); return digest(string(b)) }
func (a Identity) role(groups []string) string {
	role := ""
	for _, g := range groups {
		switch a.Groups[g] {
		case "admin":
			return "admin"
		case "operator":
			role = "operator"
		case "viewer":
			if role == "" {
				role = "viewer"
			}
		}
	}
	return role
}
func validSession(sess Session) bool {
	if sess.User == "" {
		return false
	}
	if strings.HasPrefix(sess.User, "oidc:") {
		return config.Identity.enabled() && sess.Generation == config.Identity.generation()
	}
	if config.Identity.DisableLocal {
		return false
	}
	u, ok := users()[sess.User]
	return ok && sess.Role == u.Role && sess.Generation == digest(u.Role+u.Hash+u.TOTP)
}
func hasOTP() bool {
	for _, u := range users() {
		if u.TOTP != "" {
			return true
		}
	}
	return false
}
func allowedCode(u User, code string, now int64) bool {
	if u.TOTP == "" {
		return !config.RequireTOTP
	}
	v, e := totp.GenerateCode(u.TOTP, time.Unix(now, 0))
	return e == nil && subtle.ConstantTimeCompare([]byte(v), []byte(code)) == 1
}
func loginCookie(w http.ResponseWriter, token string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, HttpOnly: true, Secure: config.Secure, Path: "/", SameSite: http.SameSiteStrictMode, MaxAge: seconds})
}
func identityRoute(w http.ResponseWriter, r *http.Request) {
	a := config.Identity
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	if r.URL.Path == "/auth/options" {
		send(w, 200, M{"sso": a.enabled(), "local": !a.DisableLocal, "totp": config.RequireTOTP, "otpOptional": hasOTP()})
		return
	}
	if !a.enabled() || (r.URL.Path != "/auth/login" && r.URL.Path != "/auth/callback") {
		http.NotFound(w, r)
		return
	}
	reject := func(status int, message string) {
		if err := store.change(func(st *State) {
			st.Audit = append(st.Audit, Audit{At: time.Now().Unix(), Action: "sso", User: "oidc", Result: http.StatusText(status)})
		}); err != nil {
			fail(w, 503, "Metadata unavailable")
			return
		}
		fail(w, status, message)
	}
	redirect, _ := url.Parse(a.RedirectURL)
	if r.TLS == nil || !strings.EqualFold(r.Host, redirect.Host) {
		fail(w, 403, "Use the configured sign-in host")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	ctx = oidc.ClientContext(ctx, oidcHTTP)
	now := time.Now().Unix()
	var flow Challenge
	if r.URL.Path == "/auth/callback" {
		c, err := r.Cookie("__Host-atlas-flow")
		state := r.URL.Query().Get("state")
		if err != nil || state == "" || len(state) > 128 {
			reject(403, "Restart sign-in")
			return
		}
		if store.change(func(st *State) {
			key := digest(state)
			f, ok := st.Pending[key]
			if ok && f.Binding == digest(c.Value) {
				flow = f
				delete(st.Pending, key)
			}
		}) != nil {
			fail(w, 503, "Metadata unavailable")
			return
		}
		if flow.Until <= now || flow.Generation != a.generation() || r.URL.Query().Get("code") == "" {
			reject(403, "Restart sign-in")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-atlas-flow", Path: "/", Secure: true, HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteLaxMode})
	}
	provider, err := oidc.NewProvider(ctx, a.Issuer)
	if err != nil {
		reject(503, "Identity provider unavailable. Try again later.")
		return
	}
	ep := provider.Endpoint()
	var meta struct {
		Keys string `json:"jwks_uri"`
	}
	if provider.Claims(&meta) != nil || !httpsURL(ep.AuthURL) || !httpsURL(ep.TokenURL) || !httpsURL(meta.Keys) {
		reject(503, "Invalid provider configuration")
		return
	}
	conf := oauth2.Config{ClientID: a.ClientID, ClientSecret: secret(authRoot + "client-secret"), Endpoint: ep, RedirectURL: a.RedirectURL, Scopes: append([]string{oidc.ScopeOpenID}, a.Scopes...)}
	if conf.ClientSecret == "" {
		reject(503, "Identity configuration unavailable")
		return
	}
	if r.URL.Path == "/auth/login" {
		binding, state := random(), random()
		flow = Challenge{digest(binding), random(), oauth2.GenerateVerifier(), a.generation(), now + 300}
		added := false
		if store.change(func(st *State) {
			if st.Pending == nil {
				st.Pending = map[string]Challenge{}
			}
			if len(st.Pending) < 256 {
				st.Pending[digest(state)] = flow
				added = true
			}
		}) != nil || !added {
			fail(w, 503, "Sign-in unavailable. Try again later.")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-atlas-flow", Value: binding, Path: "/", Secure: true, HttpOnly: true, MaxAge: 300, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, conf.AuthCodeURL(state, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), 302)
		return
	}
	token, err := conf.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		reject(401, "Sign-in failed. Start again.")
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: a.ClientID}).Verify(ctx, raw)
	if err != nil || id.Nonce != flow.Nonce || id.Subject == "" {
		reject(401, "Identity could not be verified")
		return
	}
	role, err := a.claimRole(id)
	if err != nil {
		reject(403, "No authorized role or required MFA claim. Contact your administrator.")
		return
	}
	user := "oidc:" + digest(a.Issuer+"\n"+id.Subject)
	sid := random()
	ttl := min(config.Seconds, int(time.Until(id.Expiry).Seconds()))
	if ttl <= 0 {
		reject(401, "Sign-in expired")
		return
	}
	if store.change(func(st *State) {
		st.Sessions[digest(sid)] = Session{user, role, random(), a.generation(), time.Now().Unix() + int64(ttl)}
		st.Audit = append(st.Audit, Audit{At: now, Action: "sso", User: user, Result: "Completed"})
	}) != nil {
		fail(w, 503, "Metadata unavailable")
		return
	}
	loginCookie(w, sid, ttl)
	http.Redirect(w, r, "/", 303)
}
func (a Identity) claimRole(id *oidc.IDToken) (string, error) {
	denied := errors.New("access denied")
	var claims map[string]json.RawMessage
	if id.Claims(&claims) != nil {
		return "", denied
	}
	var azp string
	if len(id.Audience) > 1 || claims["azp"] != nil {
		if json.Unmarshal(claims["azp"], &azp) != nil || azp != a.ClientID {
			return "", denied
		}
	}
	if a.RequireMFA {
		var methods []string
		if json.Unmarshal(claims["amr"], &methods) != nil {
			return "", denied
		}
		found := false
		for _, m := range methods {
			if m == "mfa" {
				found = true
			}
		}
		if !found {
			return "", denied
		}
	}
	key := a.GroupsClaim
	if key == "" {
		key = "groups"
	}
	var groups []string
	if json.Unmarshal(claims[key], &groups) != nil {
		return "", denied
	}
	role := a.role(groups)
	if role == "" {
		return "", denied
	}
	return role, nil
}
