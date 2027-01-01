package adapter

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Reserved names and documentation ranges only. These are driver selection and
// transport policy fixtures, not cloud connections or cloud IAM tests.
func TestManagedProfiles(t *testing.T) {
	for _, p := range []struct {
		label, driver, scheme string
		port                  int
	}{
		{"rds", "postgres", "postgresql", 5432}, {"aurora", "mysql", "mysql", 3306},
		{"documentdb", "mongodb", "mongodb", 27017}, {"elasticache", "redis", "rediss", 6379},
		{"cloud-sql", "mysql", "mysql", 3306}, {"alloydb", "postgres", "postgresql", 5432},
		{"azure-postgres", "postgres", "postgres", 5432}, {"cosmos-mongo", "mongodb", "mongodb", 10255},
		{"digitalocean", "postgres", "postgresql", 25060}, {"atlas", "mongodb", "mongodb+srv", 27017},
		{"supabase", "postgres", "postgresql", 5432}, {"neon", "postgres", "postgresql", 5432},
		{"planetscale", "mysql", "mysql", 3306}, {"managed-valkey", "valkey", "valkeys", 6379},
	} {
		t.Run(p.label, func(t *testing.T) {
			tr := Target{ID: "managed", Type: p.driver, Host: p.label + ".db.invalid", Port: p.port, Secret: "reader", Database: "lab", TLS: true, Public: true, URI: true, Rows: 25, Timeout: 2500, AllowedCIDRs: []string{"192.0.2.0/28"}}
			if tr.Validate() != nil {
				t.Fatal("invalid profile")
			}
			host := tr.Addr()
			db := "lab"
			if p.scheme == "mongodb+srv" {
				host = tr.Host
			}
			if p.driver == "redis" || p.driver == "valkey" {
				db = "0"
			}
			dir := t.TempDir()
			if os.WriteFile(filepath.Join(dir, "uri"), []byte(p.scheme+"://reader:synthetic@"+host+"/"+db), 0600) != nil {
				t.Fatal("secret")
			}
			if _, _, err := tr.LoadSecret(dir); err != nil {
				t.Fatal("secret resolution")
			}
			if tr.Secure().ServerName != tr.Host || tr.Secure().InsecureSkipVerify || !tr.allows(netip.MustParseAddr("192.0.2.4")) || tr.allows(netip.MustParseAddr("192.0.2.16")) {
				t.Fatal("address or CA policy")
			}
			tr.TLS = false
			if _, _, err := tr.LoadSecret(dir); err != EndpointDenied {
				t.Fatal("plaintext endpoint")
			}
		})
	}
	for _, name := range []string{"dynamodb", "bigquery", "azuresql", "cosmos-native", "oracle", "cassandra", "scylla", "clickhouse", "elasticsearch", "opensearch", "snowflake", "sqlite"} {
		if Registry[name].Dial != nil {
			t.Fatal("update capability matrix")
		}
	}
}
func TestMutualTLS(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	srv.StartTLS()
	defer srv.Close()
	cert := srv.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	defer server.Close()
	dir := t.TempDir()
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string][]byte{"ca.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), "tls.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), "tls.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), "password": []byte("synthetic")} {
		if os.WriteFile(filepath.Join(dir, file), data, 0600) != nil {
			t.Fatal("fixture file")
		}
	}
	target := Target{Host: "127.0.0.1", TLS: true, CustomCA: true, ClientCert: true}
	if _, _, err := target.LoadSecret(dir); err != nil {
		t.Fatal("mount")
	}
	for _, mode := range []string{"valid", "wrong-host", "unknown-ca", "missing-client"} {
		cfg := target.Secure()
		switch mode {
		case "wrong-host":
			cfg.ServerName = "bad.invalid"
		case "unknown-ca":
			cfg.RootCAs = x509.NewCertPool()
		case "missing-client":
			cfg.Certificates = nil
		}
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 2 * time.Second}
		res, err := client.Get(server.URL)
		if (err == nil) != (mode == "valid") {
			t.Fatal(mode)
		}
		if err == nil {
			res.Body.Close()
		}
		client.CloseIdleConnections()
	}
	if _, e := target.DialContext(context.Background(), "tcp", server.Listener.Addr().String()); e != EndpointDenied {
		t.Fatal("loopback")
	}
}
func TestResultsBoundary(t *testing.T) {
	tr := Target{Mask: []string{"private"}}
	data := []M{{"name": "తెలుగు <&>", "private": "hidden", "n": 11}, {"name": "é", "n": 2}, {"name": "sample", "n": 35}}
	for _, search := range []string{"తెలుగు", "<&>", "é"} {
		res, e := tr.Finish(data, Request{Limit: 10, Search: search})
		if e != nil || len(res.Rows) != 1 {
			t.Fatal("unicode filtering")
		}
	}
	for _, search := range []string{"hidden", "private", "name"} {
		res, _ := tr.Finish(data, Request{Limit: 10, Search: search})
		if len(res.Rows) != 0 {
			t.Fatal("filtered non-visible data")
		}
	}
	a, _ := tr.Finish(data, Request{Limit: 1, Sort: "n", Offset: 1})
	if !a.More || a.Rows[0]["n"] != 11 || a.Rows[0]["private"] != "••••" {
		t.Fatal("sort and paging")
	}
	for _, n := range []int{1, 20} {
		rows := []M{}
		for i := 0; i < n; i++ {
			rows = append(rows, M{"value": strings.Repeat("x", map[int]int{1: 65537, 20: 59000}[n])})
		}
		if _, e := tr.Finish(rows, Request{Limit: 20}); e != Large {
			t.Fatal("size cap")
		}
	}
}
