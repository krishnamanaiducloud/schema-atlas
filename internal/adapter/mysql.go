package adapter

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"strings"
	"time"
)

type myDB struct {
	Target
	pool *sql.DB
}

func init() {
	for _, engine := range []string{"mysql", "mariadb"} {
		Register(engine, Spec{dialMy, []string{"browse", "query", "explain", "indexes", "metrics"}, "SELECT * FROM {object}", "MySQL-compatible · one base table, optional WHERE field = 'value'. No multi-statements or functions."})
	}
}
func dialMy(t Target, user, pw string) (Adapter, error) {
	cfg := mysql.NewConfig()
	cfg.User = user
	cfg.Passwd = pw
	cfg.Net = "tcp"
	cfg.Addr = t.Addr()
	cfg.DBName = t.Database
	cfg.TLS = t.Secure()
	cfg.DialFunc = t.DialContext
	cfg.Timeout = 2 * time.Second
	cfg.ReadTimeout = time.Duration(t.Timeout) * time.Millisecond
	cfg.WriteTimeout = cfg.ReadTimeout
	cfg.MaxAllowedPacket = 2 << 20
	connector, e := mysql.NewConnector(cfg)
	if e != nil {
		return nil, e
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(2)
	return &myDB{t, db}, nil
}
func (d *myDB) Test(c context.Context) error { return d.pool.PingContext(c) }
func (d *myDB) Close()                       { d.pool.Close() }
func (d *myDB) Discover(c context.Context) (Report, error) {
	out := Report{Metrics: M{}, Backup: "Unknown"}
	rows, e := d.pool.QueryContext(c, "SELECT table_name,COALESCE(table_rows,-1),COALESCE(data_length+index_length,-1) FROM information_schema.tables WHERE table_schema=database() AND table_type='BASE TABLE' ORDER BY table_name LIMIT 100")
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		o := Object{Database: d.Database, Kind: "Table"}
		if e = rows.Scan(&o.Name, &o.Count, &o.Bytes); e != nil {
			return out, e
		}
		if Name.MatchString(o.Name) {
			out.Objects = append(out.Objects, o)
		}
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	for i := range out.Objects {
		o := &out.Objects[i]
		fields, e := d.pool.QueryContext(c, "SELECT column_name,data_type FROM information_schema.columns WHERE table_schema=database() AND table_name=? ORDER BY ordinal_position", o.Name)
		if e != nil {
			return out, e
		}
		for fields.Next() {
			var f, typ string
			if e = fields.Scan(&f, &typ); e != nil {
				fields.Close()
				return out, e
			}
			o.Fields = append(o.Fields, f+" · "+typ)
		}
		if e = fields.Err(); e != nil {
			return out, e
		}
		ix, e := d.pool.QueryContext(c, "SELECT index_name,GROUP_CONCAT(column_name ORDER BY seq_in_index) FROM information_schema.statistics WHERE table_schema=database() AND table_name=? GROUP BY index_name", o.Name)
		if e != nil {
			return out, e
		}
		for ix.Next() {
			var n string
			var keys sql.NullString
			if e = ix.Scan(&n, &keys); e != nil {
				ix.Close()
				return out, e
			}
			o.Indexes = append(o.Indexes, M{"Name": n, "Keys": keys.String})
		}
		if e = ix.Err(); e != nil {
			return out, e
		}
	}
	return out, nil
}
func (d *myDB) Read(c context.Context, r Request) (Result, error) {
	var z Result
	if r.Query == "" {
		r.Query = "SELECT * FROM " + r.Object
	}
	m := selectOnly.FindStringSubmatch(strings.TrimSpace(r.Query))
	if m == nil || m[1] != r.Object || !Name.MatchString(m[1]) || d.Masked(m[2]) {
		return z, Invalid
	}
	tx, e := d.pool.BeginTx(c, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return z, e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRowContext(c, "SELECT count(*) FROM information_schema.tables WHERE table_schema=database() AND table_type='BASE TABLE' AND table_name=?", r.Object).Scan(&n); e != nil || n != 1 {
		return z, Missing
	}
	quote := func(v string) string { return string(rune(96)) + v + string(rune(96)) }
	stmt := "SELECT * FROM " + quote(m[1])
	var args []any
	if m[2] != "" {
		stmt += " WHERE " + quote(m[2]) + "=?"
		args = append(args, m[3])
	}
	stmt += fmt.Sprintf(" LIMIT %d", d.Rows)
	rows, e := tx.QueryContext(c, "EXPLAIN "+stmt, args...)
	if e != nil {
		return z, e
	}
	plan, e := myRows(rows)
	if e != nil || len(plan) == 0 {
		return z, Invalid
	}
	z.Plan = fmt.Sprintf("Access %v · estimated rows %v", plan[0]["type"], plan[0]["rows"])
	if r.Explain {
		return z, nil
	}
	rows, e = tx.QueryContext(c, stmt, args...)
	if e != nil {
		return z, e
	}
	result, e := myRows(rows)
	if e != nil {
		return z, e
	}
	res, e := d.Finish(result, r)
	res.Plan = z.Plan
	return res, e
}
func myRows(rows *sql.Rows) ([]M, error) {
	defer rows.Close()
	keys, e := rows.Columns()
	if e != nil {
		return nil, e
	}
	var out []M
	for rows.Next() {
		values := make([]any, len(keys))
		pointers := make([]any, len(keys))
		for i := range keys {
			pointers[i] = &values[i]
		}
		if e := rows.Scan(pointers...); e != nil {
			return nil, e
		}
		row := M{}
		for i, k := range keys {
			v := values[i]
			if buf, ok := v.([]byte); ok {
				if len(buf) > 65536 {
					return nil, Large
				}
				v = string(buf)
			}
			row[k] = v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
