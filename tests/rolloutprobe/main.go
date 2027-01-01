package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"time"
)

type M = map[string]any

func main() {
	addr := "https://localhost:8080/api"
	pool := x509.NewCertPool()
	ca, _ := os.ReadFile("/test/ca")
	if !pool.AppendCertsFromPEM(ca) {
		panic("bad fixture CA")
	}
	jar, _ := cookiejar.New(nil)
	client := http.Client{Timeout: 4 * time.Second, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12}, Dial: func(_, _ string) (net.Conn, error) { return net.DialTimeout("tcp", "TARGET:8080", time.Second*2) }}}
	token := ""
	call := func(body M) (string, M) {
		data, _ := json.Marshal(body)
		r, _ := http.NewRequest("POST", addr, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-SchemaAtlas", "1")
		r.Header.Set("X-CSRF", token)
		resp, e := client.Do(r)
		if e != nil {
			var n *net.OpError
			if errors.As(e, &n) {
				return "network-" + n.Op, nil
			}
			return "connection-error", nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Sprint(resp.StatusCode), nil
		}
		var m M
		if json.NewDecoder(resp.Body).Decode(&m) != nil {
			return "no-object", nil
		}
		return "ok", m
	}
	pw, e := os.ReadFile("/test/viewer")
	if e != nil {
		panic("fixture missing")
	}
	call(M{"Action": "login", "User": "viewer", "Password": string(pw)})
	_, s := call(M{"Action": "session"})
	var ok bool
	token, ok = s["CSRF"].(string)
	if !ok {
		panic("login failed")
	}
	fmt.Println("started")
	start := time.Now()
	for time.Since(start) < 82*time.Second {
		a, r := call(M{"Action": "read", "Target": "orders", "Read": M{"Object": "orders", "Limit": 5, "Timeout": 3000}})
		if a == "ok" {
			if rows, valid := r["Rows"].([]any); !valid || len(rows) != 5 {
				a = "bad-rows"
			}
		}
		fmt.Println(time.Now().UnixMilli(), a)
		time.Sleep(280 * time.Millisecond)
	}
	a, r := call(M{"Action": "state"})
	if a != "ok" || r["Role"] != "viewer" {
		panic("session lost")
	}
	call(M{"Action": "logout"})
	fmt.Println("finished")
}
