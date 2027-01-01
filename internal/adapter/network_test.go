package adapter

import (
	"context"
	"net"
	"testing"
	"time"
)

// Simulate a partition after TCP establishment and a peer that cannot negotiate TLS.
// No part of this harness connects outside loopback or logs a wire payload.
func TestTransportFailures(t *testing.T) {
	for kind, spec := range Registry {
		for _, mode := range []string{"partition", "invalid-certificate-peer"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				l, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
				done := make(chan struct{})
				defer close(done)
				accepted := make(chan bool, 1)
				go func() {
					for {
						c, e := l.Accept()
						if e != nil {
							return
						}
						select {
						case accepted <- true:
						default:
						}
						go func(c net.Conn) {
							defer c.Close()
							if mode == "invalid-certificate-peer" {
								c.Write([]byte("non-TLS fixture\r\n"))
								return
							}
							<-done
						}(c)
					}
				}()
				target := Target{ID: "fixture", Type: kind, Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Database: "fixture", Secret: "reader", Timeout: 350, Rows: 20, TLS: mode != "partition"}
				d, e := spec.Dial(target, "fixture", "")
				if e != nil {
					t.Fatal(e)
				}
				defer d.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
				defer cancel()
				start := time.Now()
				if d.Test(ctx) == nil {
					t.Fatal("accepted broken peer")
				}
				if time.Since(start) > 2500*time.Millisecond {
					t.Fatal("connection not bounded")
				}
				select {
				case <-accepted:
				default:
					t.Fatal("no protocol attempt observed")
				}
			})
		}
	}
}
