// Package adapter implements bounded reads over operator-approved targets.
package adapter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type M = map[string]any
type Target struct {
	URI, CustomCA, ClientCert, Public             bool
	AllowedCIDRs                                  []string
	authSource                                    string
	srv, restrict                                 bool
	secure                                        *tls.Config
	ID, Type, Host, Database, Environment, Secret string
	Port, Timeout, Rows                           int
	TLS, Demo, AvailableToAdd                     bool
	Mask                                          []string
}
type Object struct {
	Name, Database, Kind, Owner string
	Count, Bytes                int64
	Fields                      []string
	Indexes                     []M
}
type Report struct {
	Objects        []Object
	Metrics        M
	Members, Users []M
	Backup         string
}
type Request struct {
	Object, Query, Sort, Search string
	Offset, Limit, Timeout      int
	Desc, Explain, Export       bool
}
type Result struct {
	Rows     []M
	Plan     string
	More     bool
	Duration int64
}
type Adapter interface {
	Test(context.Context) error
	Discover(context.Context) (Report, error)
	Read(context.Context, Request) (Result, error)
	Close()
}
type Spec struct {
	Dial          func(Target, string, string) (Adapter, error) `json:"-"`
	Capabilities  []string
	Example, Help string
}

var Registry = map[string]Spec{}

func Register(name string, s Spec) {
	if _, ok := Registry[name]; ok {
		panic("duplicate adapter")
	}
	Registry[name] = s
}

var Invalid = errors.New("unsupported query, field or limit")
var Missing = errors.New("resource unavailable")
var Large = errors.New("result exceeds size limit")
var Name = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
var ID = regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$")
var Host = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}$")

func (t Target) Validate() error {
	if !ID.MatchString(t.ID) || Registry[t.Type].Dial == nil || !Host.MatchString(t.Host) || !Name.MatchString(t.Database) || !ID.MatchString(t.Secret) || t.Port < 1 || t.Port > 65535 || t.Rows < 1 || t.Rows > 500 || t.Timeout < 100 || t.Timeout > 10000 || len(t.Environment) > 40 {
		return Invalid
	}
	return nil
}
func (t Target) Addr() string { return fmt.Sprintf("%s:%d", t.Host, t.Port) }
func (t Target) Secure() *tls.Config {
	if t.secure != nil {
		return t.secure.Clone()
	}
	if t.TLS {
		return &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12}
	}
	return nil
}
func (t Target) Context(c context.Context, r *Request) (context.Context, context.CancelFunc, error) {
	if !Name.MatchString(r.Object) || r.Offset < 0 || r.Offset > 10000 || r.Limit < 1 || r.Limit > t.Rows || r.Timeout < 1 || r.Timeout > t.Timeout || len(r.Query) > 4096 || len(r.Search) > 96 || r.Sort != "" && !Name.MatchString(r.Sort) {
		return nil, nil, Invalid
	}
	ctx, cancel := context.WithTimeout(c, time.Duration(r.Timeout)*time.Millisecond)
	return ctx, cancel, nil
}

var sensitive = regexp.MustCompile("(?i)pass(word|wd)?|secret|token|credential|hash|private.?key|api.?key|authorization|cookie|email|phone|ssn|card|address|salary")

func (t Target) Masked(k string) bool {
	if sensitive.MatchString(k) {
		return true
	}
	for _, m := range t.Mask {
		if strings.EqualFold(m, k) {
			return true
		}
	}
	return false
}
func (t Target) Clean(m M) M {
	out := M{}
	for k, v := range m {
		if t.Masked(k) {
			out[k] = "••••"
			continue
		}
		switch v.(type) {
		case string, float64, int, int64, int32, bool, nil, time.Time:
			out[k] = v
		default:
			out[k] = "[complex value hidden]"
		}
	}
	return out
}
func matches(row M, search string) bool {
	if search == "" {
		return true
	}
	for _, v := range row {
		if strings.Contains(strings.ToLower(fmt.Sprint(v)), strings.ToLower(search)) {
			return true
		}
	}
	return false
}
func (t Target) Finish(rows []M, r Request) (Result, error) {
	out := Result{Rows: []M{}}
	for _, row := range rows {
		row = t.Clean(row)
		b, err := json.Marshal(row)
		if err != nil || len(b) > 65536 {
			return Result{}, Large
		}
		if matches(row, r.Search) {
			out.Rows = append(out.Rows, row)
		}
	}
	if r.Sort != "" {
		sort.SliceStable(out.Rows, func(i, j int) bool {
			a, b := out.Rows[i][r.Sort], out.Rows[j][r.Sort]
			if r.Desc {
				a, b = b, a
			}
			x, e := strconv.ParseFloat(fmt.Sprint(a), 64)
			y, f := strconv.ParseFloat(fmt.Sprint(b), 64)
			nx, ny := e == nil && !math.IsNaN(x), f == nil && !math.IsNaN(y)
			if nx != ny {
				return nx
			}
			if nx {
				return x < y
			}
			return fmt.Sprint(a) < fmt.Sprint(b)
		})
	}
	start := min(r.Offset, len(out.Rows))
	end := min(start+r.Limit, len(out.Rows))
	out.More = end < len(out.Rows)
	out.Rows = out.Rows[start:end]
	b, e := json.Marshal(out)
	if e != nil || len(b) > 1048576 {
		return Result{}, Large
	}
	return out, nil
}
