package adapter

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestConformance(t *testing.T) {
	for k, spec := range Registry {
		t.Run(k, func(t *testing.T) {
			target := Target{Type: k, ID: "lab", Secret: "example", Host: "localhost", Database: "testing", Port: 1, Timeout: 500, Rows: 2, TLS: true, Mask: []string{"person"}}
			if target.Validate() != nil || spec.Help == "" || spec.Example == "" || target.Secure() == nil {
				t.Fatal("configuration")
			}
			c, err := spec.Dial(target, "invalid", "")
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if c.Test(ctx) == nil {
				t.Fatal("offline test falsely passed")
			}
			for _, req := range []Request{{Object: "bad.name", Limit: 1, Timeout: 10}, {Object: "a", Limit: 3, Timeout: 1}, {Object: "x", Limit: 1, Timeout: 600}, {Object: "x", Limit: 1, Timeout: 2, Offset: -1}} {
				if _, _, e := target.Context(ctx, &req); e == nil {
					t.Fatal("invalid request")
				}
			}
			rows := []M{{"id": 10, "person": "private", "meta": M{"password": "private"}}, {"id": 2, "email": "private"}, {"id": 1, "token": "private"}}
			res, e := target.Finish(rows, Request{Limit: 2, Sort: "id"})
			if e != nil || !res.More || res.Rows[0]["id"] != 1 {
				t.Fatal("sort/page")
			}
			b, _ := json.Marshal(res)
			if strings.Contains(string(b), "private") {
				t.Fatal("unmasked")
			}
			res, e = target.Finish(rows, Request{Offset: 2, Limit: 2, Sort: "id"})
			if e != nil || res.More || len(res.Rows) != 1 {
				t.Fatal("last page")
			}
			_, e = target.Finish([]M{{"data": strings.Repeat("x", 65537)}}, Request{Limit: 1})
			if e != Large {
				t.Fatal("large response")
			}
			for _, q := range []string{"INSERT INTO x", "BEGIN", "SELECT * FROM x; DROP TABLE x", "SELECT pg_sleep(10)", "FLUSHALL", "[{\"$out\":\"x\"}]", "[{\"$match\":{\"x\":{\"$ne\":0}}}]"} {
				if _, err := c.Read(ctx, Request{Object: "testing", Query: q, Limit: 1, Timeout: 100}); err != Invalid {
					t.Fatalf("unexpected query acceptance %v", err)
				}
			}
		})
	}
}
