package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"sort"
	"time"
)

type document struct {
	Target
	client *mongo.Client
}

func init() {
	Register("mongodb", Spec{dialMongo, []string{"browse", "query", "explain", "indexes", "advisor", "replication", "metrics"}, "[{\"$match\":{}}]", "MongoDB · one $match stage with scalar equality on ordinary fields. Read from primary. Server enforces the final limit."})
}
func dialMongo(t Target, u, p string) (Adapter, error) {
	source := t.Database
	if t.authSource != "" {
		source = t.authSource
	}
	cfg := options.Client()
	if t.srv {
		cfg.ApplyURI("mongodb+srv://" + t.Host + "/")
	} else {
		cfg.SetHosts([]string{t.Addr()})
	}
	tc := t.Secure()
	if tc != nil {
		tc.ServerName = ""
	}
	cfg.SetDialer(t).SetServerSelectionTimeout(3 * time.Second).SetMaxPoolSize(3).SetAuth(options.Credential{Username: u, Password: p, AuthSource: source}).SetTLSConfig(tc)
	conn, e := mongo.Connect(cfg)
	if e != nil {
		return nil, e
	}
	return &document{t, conn}, nil
}
func (a *document) Test(c context.Context) error { return a.client.Ping(c, nil) }
func (a *document) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a.client.Disconnect(ctx)
}
func (a *document) Discover(c context.Context) (Report, error) {
	out := Report{Backup: "Unknown", Metrics: M{}}
	db := a.client.Database(a.Database)
	names, e := db.ListCollectionNames(c, bson.M{"type": "collection"})
	if e != nil {
		return out, e
	}
	sort.Strings(names)
	for _, n := range names {
		if !Name.MatchString(n) || len(out.Objects) >= 100 {
			continue
		}
		col := db.Collection(n)
		o := Object{Name: n, Kind: "Collection", Database: a.Database, Bytes: -1, Count: -1}
		var stats struct{ Count, Size int64 }
		if db.RunCommand(c, bson.D{{Key: "collStats", Value: n}}).Decode(&stats) == nil {
			o.Count = stats.Count
			o.Bytes = stats.Size
		}
		var sample bson.M
		if col.FindOne(c, bson.M{}).Decode(&sample) == nil {
			for k, v := range sample {
				o.Fields = append(o.Fields, fmt.Sprintf("%s · %T", k, v))
			}
			sort.Strings(o.Fields)
		}
		if it, e := col.Indexes().List(c); e == nil {
			for it.Next(c) {
				var idx struct {
					Name string
					Key  bson.D
				}
				if it.Decode(&idx) == nil {
					o.Indexes = append(o.Indexes, M{"Name": idx.Name, "Keys": fmt.Sprint(idx.Key)})
				}
			}
			it.Close(c)
		}
		out.Objects = append(out.Objects, o)
	}
	var h struct {
		Hosts             []string
		Primary, Me       string
		IsWritablePrimary bool
	}
	if db.RunCommand(c, bson.D{{Key: "hello", Value: 1}}).Decode(&h) == nil {
		if len(h.Hosts) == 0 {
			out.Members = []M{{"Name": a.Host, "Role": "Standalone"}}
		}
		for _, member := range h.Hosts {
			out.Members = append(out.Members, M{"Name": member, "Role": map[bool]string{true: "Primary", false: "Member"}[h.Primary == member]})
		}
	}
	var status struct {
		Members []struct {
			Name   string
			State  string `bson:"stateStr"`
			Health float64
			OpTime time.Time `bson:"optimeDate"`
		}
	}
	if a.client.Database("admin").RunCommand(c, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&status) == nil && len(status.Members) > 0 {
		var primary time.Time
		for _, v := range status.Members {
			if v.State == "PRIMARY" {
				primary = v.OpTime
			}
		}
		out.Members = nil
		for _, v := range status.Members {
			row := M{"Name": v.Name, "Role": v.State, "Healthy": v.Health == 1}
			if v.State == "SECONDARY" && v.Health == 1 && !primary.IsZero() && !v.OpTime.IsZero() {
				row["Lag"] = max(0, primary.Sub(v.OpTime).Milliseconds())
			}
			out.Members = append(out.Members, row)
		}
	}
	return out, nil
}
func (a *document) Read(c context.Context, r Request) (Result, error) {
	var z Result
	match := bson.M{}
	if r.Query != "" {
		var stages []map[string]M
		if json.Unmarshal([]byte(r.Query), &stages) != nil || len(stages) != 1 || len(stages[0]) != 1 || stages[0]["$match"] == nil {
			return z, Invalid
		}
		for k, v := range stages[0]["$match"] {
			if !Name.MatchString(k) || a.Masked(k) {
				return z, Invalid
			}
			switch v.(type) {
			case bool, float64, string, nil:
				match[k] = v
			default:
				return z, Invalid
			}
		}
	}
	db := a.client.Database(a.Database)
	pipeline := mongo.Pipeline{bson.D{{Key: "$match", Value: match}}, bson.D{{Key: "$limit", Value: a.Rows}}}
	if r.Explain || len(match) > 0 {
		var plan bson.M
		e := db.RunCommand(c, bson.D{{Key: "explain", Value: bson.D{{Key: "aggregate", Value: r.Object}, {Key: "pipeline", Value: pipeline}, {Key: "cursor", Value: bson.M{}}}}, {Key: "verbosity", Value: "queryPlanner"}}).Decode(&plan)
		if e != nil {
			return z, e
		}
		z.Plan = "Planner returned no scan stage"
		var walk func(any)
		walk = func(v any) {
			switch x := v.(type) {
			case bson.M:
				for k, v := range x {
					if k == "stage" && (v == "COLLSCAN" || v == "IXSCAN" || v == "EXPRESS_IXSCAN") {
						z.Plan = fmt.Sprint(v)
					} else if k != "rejectedPlans" && k != "command" && k != "parsedQuery" {
						walk(v)
					}
				}
			case bson.D:
				for _, item := range x {
					walk(bson.M{item.Key: item.Value})
				}
			case bson.A:
				for _, v := range x {
					walk(v)
				}
			}
		}
		walk(plan)
		if r.Explain {
			return z, nil
		}
		if z.Plan == "COLLSCAN" {
			count, err := db.Collection(r.Object).EstimatedDocumentCount(c)
			if err != nil || count > 100000 {
				return z, Invalid
			}
		}
	}
	cur, e := db.Collection(r.Object).Aggregate(c, pipeline, options.Aggregate().SetAllowDiskUse(false).SetBatchSize(10))
	if e != nil {
		return z, e
	}
	defer cur.Close(c)
	rows := []M{}
	for cur.Next(c) {
		if len(cur.Current) > 65536 {
			return z, Large
		}
		var m bson.M
		if e = cur.Decode(&m); e != nil {
			return z, e
		}
		for k, v := range m {
			if id, ok := v.(bson.ObjectID); ok {
				m[k] = id.Hex()
			}
		}
		rows = append(rows, M(m))
	}
	if cur.Err() != nil {
		return z, cur.Err()
	}
	res, err := a.Finish(rows, r)
	res.Plan = z.Plan
	return res, err
}
