package main

import (
	"errors"
	a "github.com/krishnamanaiducloud/schema-atlas/internal/adapter"
	"net"
	"strings"
)

// Do not return the driver text. URLs, credentials and topology can occur there.
func connectionHint(err error) string {
	var dns *net.DNSError
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, a.EndpointDenied):
		return "Address policy denied the connection. Check private routing or the approved TLS address range."
	case errors.Is(err, a.InvalidSecret), errors.Is(err, a.Missing):
		return "Check the mounted Secret, URI destination and certificate keys."
	case errors.As(err, &dns), strings.Contains(msg, "no such host"):
		return "DNS lookup failed. Check private zone resolution and the service name."
	case strings.Contains(msg, "x509"), strings.Contains(msg, "tls"), strings.Contains(msg, "ssl"):
		return "TLS verification failed. Check the CA, hostname and client certificate."
	case strings.Contains(msg, "authentication"), strings.Contains(msg, "access denied"), strings.Contains(msg, "wrongpass"):
		return "Authentication failed. Check the read-only credentials and authentication database."
	case strings.Contains(msg, "permission denied"), strings.Contains(msg, "not authorized"):
		return "Permission denied. Review the read-only role grants."
	case strings.Contains(msg, "unknown database"), strings.Contains(msg, "does not exist"):
		return "Database unavailable. Verify its name and access grants."
	case strings.Contains(msg, "refused"), strings.Contains(msg, "unreachable"):
		return "TCP connection failed. Check the service port, firewall and route."
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return "Connection timed out. Check routing, network policy and database load."
	}
	return "Connection or read failed. Check credentials, TLS, permissions and service health."
}
