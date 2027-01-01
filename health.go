package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"os"
	"time"
)

// Probe the local listener without adding curl or a shell to the runtime.
func probe(secure bool) int {
	scheme := "http"
	client := &http.Client{Timeout: 3 * time.Second}
	if secure {
		scheme = "https"
		data, e := os.ReadFile("/tls/tls.crt")
		if e != nil {
			return 1
		}
		block, _ := pem.Decode(data)
		if block == nil {
			return 1
		}
		leaf, e := x509.ParseCertificate(block.Bytes)
		if e != nil {
			return 1
		}
		pool := x509.NewCertPool()
		pool.AddCert(leaf)
		name := "127.0.0.1"
		if len(leaf.DNSNames) > 0 {
			name = leaf.DNSNames[0]
			if len(name) > 2 && name[:2] == "*." {
				name = "probe" + name[1:]
			}
		}
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12, ServerName: name}}
	}
	res, e := client.Get(scheme + "://127.0.0.1:8080/healthz")
	if e != nil {
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return 1
	}
	return 0
}
