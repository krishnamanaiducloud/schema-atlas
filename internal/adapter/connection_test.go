package adapter

import (
	"encoding/json"
	"net/netip"
	"os"
	"strings"
	"testing"
)

func TestSecretURI(t *testing.T) {
	for _, tc := range []struct {
		kind, scheme, db, params string
		port                     int
	}{
		{"postgres", "postgresql", "sample", "?sslmode=verify-full", 5432},
		{"mysql", "mysql", "sample", "?tls=true", 3306},
		{"mariadb", "mariadb", "sample", "", 3306},
		{"mongodb", "mongodb", "sample", "?authSource=admin", 27017},
		{"mongodb", "mongodb+srv", "sample", "?retryWrites=true&w=majority", 27017},
		{"redis", "rediss", "0", "", 6379},
		{"valkey", "valkeys", "0", "", 6379},
	} {
		t.Run(tc.scheme, func(t *testing.T) {
			tr := Target{Host: "test.db.example", Port: tc.port, Database: "sample", Type: tc.kind, TLS: true, URI: true}
			dir := t.TempDir()
			uri := tc.scheme + "://reader:test%40fixture@" + tr.Host + "/" + tc.db + tc.params
			if err := os.WriteFile(dir+"/uri", []byte(uri), 0600); err != nil {
				t.Fatal(err)
			}
			user, pw, err := tr.LoadSecret(dir)
			if err != nil || user != "reader" || pw != "test@fixture" {
				t.Fatal("secret not loaded")
			}
			b, _ := json.Marshal(tr)
			if strings.Contains(string(b), "fixture") {
				t.Fatal("credential disclosed")
			}
			for _, bad := range []string{strings.Replace(uri, tr.Host, "other.example", 1), uri + "#fragment", strings.Split(uri, "?")[0] + "?tls=false", strings.Split(uri, "?")[0] + "?allowInsecure=true", strings.Replace(uri, tr.Host, tr.Host+":1", 1)} {
				if _, _, e := tr.credentials(bad); e != InvalidSecret {
					t.Fatal("unsafe URI accepted")
				}
			}
		})
	}
}
func TestAddressPolicy(t *testing.T) {
	tr := Target{TLS: true}
	for _, host := range []string{"127.0.0.1", "::1", "169.254.169.254", "203.0.113.5"} {
		if tr.allows(netip.MustParseAddr(host)) {
			t.Fatal("private policy allowed public or special address")
		}
	}
	if !tr.allows(netip.MustParseAddr("10.0.0.4")) {
		t.Fatal("private denied")
	}
	tr.Public = true
	tr.AllowedCIDRs = []string{"203.0.113.0/28"}
	if !tr.allows(netip.MustParseAddr("203.0.113.5")) || tr.allows(netip.MustParseAddr("203.0.113.86")) || tr.allows(netip.MustParseAddr("10.1.0.1")) {
		t.Fatal("CIDR policy")
	}
}
