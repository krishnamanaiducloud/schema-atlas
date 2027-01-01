package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
	ReviewedAt           int64
	BaselineMS           int
	Samples              int
}
type State struct {
	Pending   map[string]Challenge
	UsedOTP   map[string]int64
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
		if err := initializeMetadata(ctx, s.db); err != nil {
			s.db.Close()
			return nil, err
		}
	}
	if err := s.change(func(*State) {}); err != nil {
		if s.db != nil {
			s.db.Close()
		}
		return nil, err
	}
	return s, nil
}

// Keep this database-local key stable across releases. IF NOT EXISTS alone
// cannot serialize concurrent first-time creation of the PostgreSQL row type.
const metadataLockID int64 = 0x5341544c41530001

func initializeMetadata(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Acquire in a separate statement so the DDL gets a fresh snapshot
		// after the previous initializer commits. Rollback also releases it.
		if _, err := tx.Exec(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", metadataLockID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS portal_state (id integer PRIMARY KEY, body jsonb NOT NULL)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO portal_state (id, body) VALUES (1, '{}') ON CONFLICT (id) DO NOTHING")
		return err
	})
}

func (s *Store) change(f func(*State)) error {
	return s.access(true, f)
}

// A read must not rewrite the entire state or lock the shared PostgreSQL row.
func (s *Store) view(f func(*State)) error { return s.access(false, f) }
func (s *Store) access(write bool, f func(*State)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var data []byte
	var save func([]byte) error
	if s.db != nil && !write {
		if err := s.db.QueryRow(ctx, "select body from portal_state where id=1").Scan(&data); err != nil {
			return err
		}
	} else if s.db != nil {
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
		s.mu.Lock()
		defer s.mu.Unlock()
		var err error
		data, err = os.ReadFile(s.path)
		if err == nil && len(data) == 0 {
			return errors.New("empty metadata file")
		}
		if !write && err != nil {
			return err
		}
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
		if strings.TrimSpace(string(data)) == "null" {
			return errors.New("null metadata")
		}
		if e := json.Unmarshal(data, &st); e != nil {
			return e
		}
	}
	if st.Sessions == nil || st.Failures == nil || st.Prefs == nil || st.Decisions == nil || st.Disabled == nil || st.Labels == nil {
		return errors.New("invalid metadata map")
	}
	now := time.Now().Unix()
	for k, f := range st.Pending {
		if f.Until <= now {
			delete(st.Pending, k)
		}
	}
	for k, until := range st.UsedOTP {
		if until <= now {
			delete(st.UsedOTP, k)
		}
	}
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
	for len(st.Audit) > config.Retention || len(st.Audit) > 0 && st.Audit[0].At < now-int64(config.Days)*86400 {
		st.Audit = st.Audit[1:]
	}
	f(&st)
	if !write {
		return nil
	}
	if len(st.Audit) > config.Retention {
		st.Audit = st.Audit[len(st.Audit)-config.Retention:]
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
