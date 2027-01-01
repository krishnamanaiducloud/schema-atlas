package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Use a disposable PostgreSQL database. The test creates its own empty schema.
func TestPostgresConcurrentBootstrap(t *testing.T) {
	url := os.Getenv("SCHEMA_ATLAS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set SCHEMA_ATLAS_TEST_DATABASE_URL for the PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("test connection: %T", err)
	}
	defer db.Close(ctx)
	id := make([]byte, 10)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	schema := "bootstrap_" + hex.EncodeToString(id)
	if _, err := db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	// Override the search path on every connection, including pooled connections.
	t.Setenv("PGOPTIONS", "-c search_path="+schema)
	check, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("schema connection: %T", err)
	}
	defer check.Close(ctx)
	var current string
	if err := check.QueryRow(ctx, "SELECT current_schema()").Scan(&current); err != nil || current != schema {
		t.Fatal("test schema was not selected")
	}
	const count = 12
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Go(func() {
			<-start
			store, err := openStore("", url)
			if err != nil {
				t.Errorf("bootstrap %d: %T %v", i, err, err)
				return
			}
			defer store.db.Close()
			if err := store.change(func(st *State) { st.Labels[fmt.Sprint(i)] = "saved" }); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if t.Failed() {
		return
	}
	reopened, err := openStore("", url)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	if err := reopened.change(func(st *State) {
		for i := 0; i < count; i++ {
			if st.Labels[fmt.Sprint(i)] != "saved" {
				t.Errorf("lost update %d", i)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := check.QueryRow(ctx, "SELECT count(*) FROM portal_state").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("metadata rows = %d, error = %v", rows, err)
	}
}
