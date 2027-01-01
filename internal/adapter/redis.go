package adapter

import (
	"context"
	"github.com/redis/go-redis/v9"
	"strings"
	"time"
)

type cache struct {
	Target
	r *redis.Client
}

func init() {
	for _, name := range []string{"redis", "valkey"} {
		Register(name, Spec{dialCache, []string{"browse", "query", "metrics", "replication"}, "SCAN {object}:*", "Bounded SCAN of an approved prefix on DB 0. String values are always masked. No arbitrary commands or server-side scripts."})
	}
}
func dialCache(t Target, u, p string) (Adapter, error) {
	return &cache{t, redis.NewClient(&redis.Options{Addr: t.Addr(), Username: u, Password: p, TLSConfig: t.Secure(), DialTimeout: 2 * time.Second, ContextTimeoutEnabled: true, MaxRetries: -1, DisableIdentity: true})}, nil
}
func (a *cache) Close()                       { a.r.Close() }
func (a *cache) Test(c context.Context) error { return a.r.Ping(c).Err() }
func (a *cache) Discover(c context.Context) (Report, error) {
	o := Report{Backup: "Unknown", Metrics: M{}}
	if e := a.Test(c); e != nil {
		return o, e
	}
	o.Objects = []Object{{Name: a.Database, Database: "DB 0", Kind: "Key prefix", Count: -1, Bytes: -1, Fields: []string{"key · string", "type · string", "TTL · seconds"}}}
	if text, e := a.r.Info(c, "replication").Result(); e == nil {
		for _, s := range strings.Split(text, "\r\n") {
			if strings.HasPrefix(s, "role:") {
				o.Members = []M{{"Name": a.Host, "Role": strings.TrimPrefix(s, "role:")}}
			}
		}
	}
	return o, nil
}
func (a *cache) Read(c context.Context, r Request) (Result, error) {
	var z Result
	if r.Object != a.Database || r.Explain || r.Query != "" && r.Query != "SCAN "+a.Database+":*" {
		return z, Invalid
	}
	cursor := uint64(0)
	seen := map[string]bool{}
	list := []M{}
	for i := 0; i < 20; i++ {
		keys, next, e := a.r.Scan(c, cursor, a.Database+":*", int64(a.Rows)).Result()
		if e != nil {
			return z, e
		}
		for _, k := range keys {
			if seen[k] || len(k) > 120 || !strings.HasPrefix(k, a.Database+":") {
				continue
			}
			seen[k] = true
			typ, err := a.r.Type(c, k).Result()
			if err != nil {
				return z, err
			}
			ttl, err := a.r.TTL(c, k).Result()
			if err != nil {
				return z, err
			}
			row := M{"key": k, "type": typ, "TTL": ttl.Seconds(), "value": "••••"}
			if ttl < 0 {
				row["TTL"] = "No expiry"
			}
			list = append(list, row)
			if len(list) >= a.Rows {
				break
			}
		}
		if next == 0 || len(list) >= a.Rows {
			break
		}
		cursor = next
	}
	return a.Finish(list, r)
}
