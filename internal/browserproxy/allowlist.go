package browserproxy

import (
	"net"
	"strings"
)

// Allowlist menentukan host yang boleh diakses (banding hostname saja).
type Allowlist interface{ Allowed(host string) bool }

// DefaultAllowlist hanya mengizinkan loopback.
type DefaultAllowlist struct{}

func (DefaultAllowlist) Allowed(host string) bool {
	switch hostnameOf(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// hostnameOf: lowercase, buang port dan kurung IPv6.
func hostnameOf(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(host, "[") {
		if h, _, err := net.SplitHostPort(host); err == nil {
			return h
		}
		return strings.Trim(host, "[]")
	}
	if strings.Count(host, ":") == 1 {
		if h, _, err := net.SplitHostPort(host); err == nil {
			return h
		}
	}
	return host
}
