package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStateValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	for _, invalid := range []string{"", "null", "[]", "{", "{\"Prefs\":null}", "{\"Sessions\":null}", "{\"Decisions\":null}"} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := openStore(path, ""); err == nil {
			t.Fatal("corrupt state accepted")
		}
		b, _ := os.ReadFile(path)
		if string(b) != invalid {
			t.Fatal("corroborating data changed")
		}
	}
	if os.Remove(path) != nil {
		t.Fatal("reset")
	}
	db, e := openStore(path, "")
	if e != nil {
		t.Fatal(e)
	}
	epoch := time.Unix(1, 0)
	if os.Chtimes(path, epoch, epoch) != nil {
		t.Fatal("mtime")
	}
	if db.view(func(s *State) { s.Labels["noop"] = "not persisted" }) != nil {
		t.Fatal("view")
	}
	info, _ := os.Stat(path)
	if !info.ModTime().Equal(epoch) {
		t.Fatal("read caused write")
	}
}
func TestContract(t *testing.T) {
	for _, body := range []string{"{}{}", "{", strings.Repeat(" ", 17000) + "{}", "{\"unexpected\":true}"} {
		req := httptest.NewRequest("POST", "https://lab.invalid/api", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SchemaAtlas", "1")
		w := httptest.NewRecorder()
		serve(w, req)
		if w.Code != 400 || w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Strict-Transport-Security") == "" {
			t.Fatal(w.Code)
		}
		req.Header.Set("Origin", "https://elsewhere.invalid")
		w = httptest.NewRecorder()
		serve(w, req)
		if w.Code != 403 {
			t.Fatal("origin")
		}
	}
	for _, k := range []string{"../path", "/", "id/../x", "a/b/c", "a/\r\n"} {
		if validKey(k) {
			t.Fatal("invalid key")
		}
	}
}

func TestDrainingReadiness(t *testing.T) {
	draining.Store(true)
	defer draining.Store(false)
	for path, want := range map[string]int{"/readyz": 503, "/healthz": 200, "/": 200} {
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("%s returned %d, expected %d", path, w.Code, want)
		}
	}
}
