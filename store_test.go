package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestMetadataRecovery(t *testing.T) {
	config.Retention = 12
	config.Days = 1
	path := filepath.Join(t.TempDir(), "state")
	s, e := openStore(path, "")
	if e != nil {
		t.Fatal(e)
	}
	var group sync.WaitGroup
	for i := 0; i < 24; i++ {
		group.Go(func() {
			if err := s.change(func(st *State) {
				st.Audit = append(st.Audit, Audit{At: time.Now().Unix(), Action: "test"})
				st.Sessions["expired"] = Session{Expires: 1}
				st.Prefs["test"] = Preference{Theme: "dark"}
			}); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	newPath := filepath.Join(t.TempDir(), "restored")
	if e := os.WriteFile(newPath, b, 0600); e != nil {
		t.Fatal(e)
	}
	restored, e := openStore(newPath, "")
	if e != nil {
		t.Fatal(e)
	}
	if e = restored.change(func(st *State) {
		if len(st.Sessions) != 0 || len(st.Audit) != 12 || st.Prefs["test"].Theme != "dark" {
			t.Error("retention or restore")
		}
	}); e != nil {
		t.Fatal(e)
	}
}
