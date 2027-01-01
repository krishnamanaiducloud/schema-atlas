package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"regexp"
	"strings"
)

type pg struct {
	Target
	p *pgxpool.Pool
}

func init() {
	Register("postgres", Spec{dialPG, []string{"browse", "query", "explain", "indexes", "advisor", "metrics", "replication", "roles"}, "SELECT * FROM {object}", "PostgreSQL · public tables only. Optional WHERE field = 'value'. The server applies a read-only transaction and a hard cap."})
}
func dialPG(t Target, user, pw string) (Adapter, error) {
	mode := "disable"
	if t.TLS {
		mode = "verify-full"
	}
	u := url.URL{Scheme: "postgresql", User: url.UserPassword(user, pw), Host: t.Addr(), Path: "/" + t.Database, RawQuery: "sslmode=" + mode + "&default_transaction_read_only=on&connect_timeout=3"}
	cfg, e := pgxpool.ParseConfig(u.String())
	if e != nil {
		return nil, e
	}
	cfg.ConnConfig.DialFunc = t.DialContext
	cfg.ConnConfig.TLSConfig = t.Secure()
	cfg.MaxConns = 2
	p, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		return nil, e
	}
	return &pg{t, p}, nil
}
func (a *pg) Close()                       { a.p.Close() }
func (a *pg) Test(c context.Context) error { return a.p.Ping(c) }
func (a *pg) Discover(c context.Context) (Report, error) {
	out := Report{Metrics: M{}, Backup: "Unknown"}
	rows, e := a.p.Query(c, `select t.relname,pg_get_userbyid(t.relowner),pg_total_relation_size(t.oid),t.reltuples::bigint,
 array(select attname||' · '||format_type(atttypid,atttypmod) from pg_attribute where attrelid=t.oid and attnum>0 and not attisdropped order by attnum),
 coalesce((select json_agg(json_build_object('Name',i.indexrelname,'Bytes',pg_relation_size(i.indexrelid),'Scans',i.idx_scan,'Valid',x.indisvalid,'Keys',array(select attname from unnest(x.indkey) with ordinality as k(num,ord) join pg_attribute a on a.attrelid=t.oid and a.attnum=k.num order by k.ord),'Unique',x.indisunique,'Partial',x.indpred is not null,'Expression',x.indexprs is not null)) from pg_stat_user_indexes i join pg_index x on x.indexrelid=i.indexrelid where i.relid=t.oid),'[]')
 from pg_class t where t.relnamespace='public'::regnamespace and t.relkind='r' and has_table_privilege(t.oid,'select') order by 1 limit 100`)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		o := Object{Kind: "Table", Database: a.Database + ".public"}
		var b []byte
		if e = rows.Scan(&o.Name, &o.Owner, &o.Bytes, &o.Count, &o.Fields, &b); e != nil {
			rows.Close()
			return out, e
		}
		if !Name.MatchString(o.Name) {
			continue
		}
		json.Unmarshal(b, &o.Indexes)
		out.Objects = append(out.Objects, o)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	var waiting, connected, capacity, days int
	if err := a.p.QueryRow(c, `SELECT count(*) FILTER (WHERE datname=current_database() AND wait_event_type='Lock'),
    count(*) FILTER (WHERE backend_type='client backend'), current_setting('max_connections')::int,
    coalesce((SELECT floor(extract(epoch from now()-stats_reset)/86400)::int FROM pg_stat_database WHERE datname=current_database()),-1)
    FROM pg_stat_activity`).Scan(&waiting, &connected, &capacity, &days); err == nil {
		out.Metrics["LockWaits"] = waiting
		out.Metrics["Connections"] = connected
		out.Metrics["MaxConnections"] = capacity
		out.Metrics["StatsAgeDays"] = days
	}
	var active int
	var replica bool
	var role string
	if e = a.p.QueryRow(c, "select count(*) filter(where state='active' and pid<>pg_backend_pid()),pg_is_in_recovery(),current_user from pg_stat_activity where datname=current_database()").Scan(&active, &replica, &role); e == nil {
		out.Metrics["Active"] = active
		out.Users = []M{{"Name": role, "Scope": "Connected role"}}
		out.Members = []M{{"Name": a.Host, "Role": map[bool]string{true: "Standby", false: "Writer"}[replica]}}
	}
	return out, nil
}

var selectOnly = regexp.MustCompile(`(?i)^select\s+\*\s+from\s+([a-z_][a-z0-9_]*)(?:\s+where\s+([a-z_][a-z0-9_]*)\s*=\s*'([a-z0-9 _.-]{1,96})')?;?$`)

func (a *pg) Read(c context.Context, r Request) (Result, error) {
	var z Result
	if r.Query == "" {
		r.Query = "SELECT * FROM " + r.Object
	}
	m := selectOnly.FindStringSubmatch(strings.TrimSpace(r.Query))
	if m == nil || m[1] != r.Object || a.Masked(m[2]) {
		return z, Invalid
	}
	tx, e := a.p.BeginTx(c, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return z, e
	}
	defer tx.Rollback(c)
	var ok bool
	if e = tx.QueryRow(c, "select exists(select from pg_class where relnamespace='public'::regnamespace and relname=$1 and relkind='r')", r.Object).Scan(&ok); e != nil || !ok {
		return z, Missing
	}
	sql := "select * from " + pgx.Identifier{"public", r.Object}.Sanitize()
	args := []any{}
	if m[2] != "" {
		sql += " where " + pgx.Identifier{m[2]}.Sanitize() + "=$1"
		args = append(args, m[3])
	}
	sql += fmt.Sprintf(" order by ctid limit %d", a.Rows)
	if _, e = tx.Exec(c, fmt.Sprintf("SET LOCAL statement_timeout = %d", r.Timeout)); e != nil {
		return z, e
	}
	var plan []byte
	if e = tx.QueryRow(c, "EXPLAIN (FORMAT JSON) "+sql, args...).Scan(&plan); e != nil {
		return z, e
	}
	var info []struct{ Plan pgNode }
	if json.Unmarshal(plan, &info) != nil || len(info) == 0 {
		return z, Invalid
	}
	p := info[0].Plan
	nodes := p.describe()
	z.Plan = fmt.Sprintf("%s · estimated rows %d · cost %.2f", nodes, p.Rows, p.Cost)
	if r.Explain {
		return z, nil
	}
	if p.Cost > 100000 {
		return z, Invalid
	}
	rows, e := tx.Query(c, sql, args...)
	if e != nil {
		return z, e
	}
	defer rows.Close()
	list := []M{}
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return z, err
		}
		row := M{}
		for i, f := range rows.FieldDescriptions() {
			row[f.Name] = v[i]
		}
		list = append(list, row)
	}
	if e = rows.Err(); e != nil {
		return z, e
	}
	res, e := a.Finish(list, r)
	res.Plan = z.Plan
	return res, e
}

type pgNode struct {
	Type     string   `json:"Node Type"`
	Cost     float64  `json:"Total Cost"`
	Rows     int      `json:"Plan Rows"`
	Children []pgNode `json:"Plans"`
}

func (n pgNode) describe() string {
	out := n.Type
	for _, child := range n.Children {
		out += " → " + child.describe()
	}
	return out
}
