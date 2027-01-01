package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"sync"
	"time"
)

type Session struct {
	User, Role, CSRF, Generation string
	Expires                      int64
}
type Audit struct {
	At                                                             int64
	User, Action, Target, Object, Result, Fingerprint, Plan, Field string
	MS, Rows                                                       int
}
type Preference struct {
	Favorites map[string]bool
	Saved     map[string]string
	Theme     string
}
type Decision struct {
	Status, Reason, User string
	Until                int64
}
type State struct {
	Added     map[string]bool
	Sessions  map[string]Session
	Failures  map[string][]int64
	Audit     []Audit
	Prefs     map[string]Preference
	Decisions map[string]Decision
	Disabled  map[string]bool
	Labels    map[string]string
}
type Store struct {
	mu   sync.Mutex
	db   *pgxpool.Pool
	path string
}

func openStore(path, url string) (*Store, error) {
	s := &Store{path: path}
	if url != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var err error
		s.db, err = pgxpool.New(ctx, url)
		if err != nil {
			return nil, err
		}
		_, err = s.db.Exec(ctx, "create table if not exists portal_state(id integer primary key, body jsonb not null); insert into portal_state values (1,'{}') on conflict do nothing")
		if err != nil {
			return nil, err
		}
	}
	return s, s.change(func(*State) {})
}
func (s *Store) change(f func(*State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var data []byte
	var save func([]byte) error
	if s.db != nil {
		tx, e := s.db.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		if e = tx.QueryRow(ctx, "select body from portal_state where id=1 for update").Scan(&data); e != nil {
			return e
		}
		save = func(b []byte) error {
			if _, e := tx.Exec(ctx, "update portal_state set body=$1 where id=1", b); e != nil {
				return e
			}
			return tx.Commit(ctx)
		}
	} else {
		var err error
		data, err = os.ReadFile(s.path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		save = func(b []byte) error {
			if e := os.WriteFile(s.path+".tmp", b, 0600); e != nil {
				return e
			}
			return os.Rename(s.path+".tmp", s.path)
		}
	}
	st := State{Sessions: map[string]Session{}, Failures: map[string][]int64{}, Prefs: map[string]Preference{}, Decisions: map[string]Decision{}, Disabled: map[string]bool{}, Labels: map[string]string{}, Audit: []Audit{}}
	if len(data) > 0 {
		if e := json.Unmarshal(data, &st); e != nil {
			return e
		}
	}
	now := time.Now().Unix()
	for k, v := range st.Sessions {
		if v.Expires <= now {
			delete(st.Sessions, k)
		}
	}
	for k, v := range st.Failures {
		for len(v) > 0 && v[0] <= now-60 {
			v = v[1:]
		}
		if len(v) == 0 {
			delete(st.Failures, k)
		} else {
			st.Failures[k] = v
		}
	}
	f(&st)
	for len(st.Audit) > config.Retention || len(st.Audit) > 0 && st.Audit[0].At < now-int64(config.Days)*86400 {
		st.Audit = st.Audit[1:]
	}
	b, e := json.Marshal(st)
	if e != nil {
		return e
	}
	return save(b)
}
func secret(path string) string {
	b, e := os.ReadFile(path)
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
