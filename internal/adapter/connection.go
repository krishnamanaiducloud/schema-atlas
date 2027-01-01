package adapter

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var EndpointDenied = errors.New("endpoint outside approved address policy")
var InvalidSecret = errors.New("invalid connection secret")

// An operator approves the destination independently of its Secret. Only
// explicitly supported URI options are translated, never arbitrary driver flags.
func (t *Target) credentials(raw string) (string, string, error) {
	bad := func() (string, string, error) { return "", "", InvalidSecret }
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || u.Fragment != "" || u.Opaque != "" || !strings.EqualFold(t.Host, u.Hostname()) {
		return bad()
	}
	user := u.User.Username()
	pw, ok := u.User.Password()
	if !ok || pw == "" || strings.ContainsAny(user+pw, "\x00\r\n") {
		return bad()
	}
	allowed := map[string][]string{"postgres": {"postgres", "postgresql"}, "mysql": {"mysql"}, "mariadb": {"mariadb", "mysql"}, "redis": {"redis", "rediss"}, "valkey": {"valkey", "valkeys", "redis", "rediss"}, "mongodb": {"mongodb", "mongodb+srv"}}
	port := map[string]int{"postgres": 5432, "mongodb": 27017, "mysql": 3306, "mariadb": 3306, "redis": 6379, "valkey": 6379}[t.Type]
	valid := false
	for _, scheme := range allowed[t.Type] {
		if scheme == u.Scheme {
			valid = true
		}
	}
	if !valid {
		return bad()
	}
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil {
			return bad()
		}
	}
	if port != t.Port {
		return bad()
	}
	db := strings.TrimPrefix(u.Path, "/")
	if t.Type == "redis" || t.Type == "valkey" {
		if db != "" && db != "0" || t.TLS != (u.Scheme == "rediss" || u.Scheme == "valkeys") {
			return bad()
		}
	} else if db != t.Database || user == "" {
		return bad()
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return bad()
	}
	for k, v := range q {
		if len(v) != 1 {
			return bad()
		}
		switch k {
		case "sslmode":
			if t.Type != "postgres" || v[0] != "verify-full" || !t.TLS {
				return bad()
			}
		case "tls", "ssl":
			if v[0] != "true" || !t.TLS {
				return bad()
			}
		case "authSource":
			if t.Type != "mongodb" || !Name.MatchString(v[0]) {
				return bad()
			}
			t.authSource = v[0]
		case "retryWrites":
			if t.Type != "mongodb" || (v[0] != "true" && v[0] != "false") {
				return bad()
			}
		case "w":
			if t.Type != "mongodb" || v[0] != "majority" {
				return bad()
			}
		case "appName":
			if t.Type != "mongodb" || len(v[0]) > 128 {
				return bad()
			}
		default:
			return bad()
		}
	}
	if u.Scheme == "mongodb+srv" {
		if !t.TLS || u.Port() != "" || strings.Count(t.Host, ".") < 2 {
			return bad()
		}
		t.srv = true
	}
	return user, pw, nil
}

func (t *Target) LoadSecret(dir string) (string, string, error) {
	read := func(key string) string {
		b, e := os.ReadFile(filepath.Join(dir, key))
		if e != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	t.restrict = true
	if t.Public && (!t.TLS || len(t.AllowedCIDRs) == 0) {
		return "", "", EndpointDenied
	}
	if t.CustomCA || t.ClientCert {
		if !t.TLS {
			return "", "", InvalidSecret
		}
		cfg := t.Secure()
		if t.CustomCA {
			cfg.RootCAs = x509.NewCertPool()
			if !cfg.RootCAs.AppendCertsFromPEM([]byte(read("ca.crt"))) {
				return "", "", InvalidSecret
			}
		}
		if t.ClientCert {
			cert, e := tls.X509KeyPair([]byte(read("tls.crt")), []byte(read("tls.key")))
			if e != nil {
				return "", "", InvalidSecret
			}
			cfg.Certificates = []tls.Certificate{cert}
		}
		t.secure = cfg
	}
	if t.URI {
		return t.credentials(read("uri"))
	}
	if read("password") == "" {
		return "", "", Missing
	}
	return read("username"), read("password"), nil
}

func (t Target) allows(addr netip.Addr) bool {
	addr = addr.Unmap()
	if t.Public && addr.IsPrivate() {
		return false
	}
	if !addr.IsGlobalUnicast() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() {
		return false
	}
	if !t.Public && !addr.IsPrivate() {
		return false
	}
	if len(t.AllowedCIDRs) == 0 {
		return !t.Public
	}
	for _, s := range t.AllowedCIDRs {
		block, err := netip.ParsePrefix(s)
		if err == nil && block.Bits() > 0 && block.Contains(addr) {
			return true
		}
	}
	return false
}

// Resolve once and dial only the checked numeric address, including hosts
// learned by the MongoDB driver. TLS still verifies the logical server name.
func (t Target) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: time.Duration(t.Timeout) * time.Millisecond}
	if !t.restrict {
		return d.DialContext(ctx, network, address)
	}
	host, port, e := net.SplitHostPort(address)
	if e != nil || !strings.HasPrefix(network, "tcp") {
		return nil, EndpointDenied
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	var last error = EndpointDenied
	for _, ip := range ips {
		if !t.allows(ip) {
			continue
		}
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}
func (t Target) cacheDial(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := t.DialContext(ctx, network, addr)
	if err != nil || !t.TLS {
		return c, err
	}
	tc := tls.Client(c, t.Secure())
	if err = tc.HandshakeContext(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return tc, nil
}
