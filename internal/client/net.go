package client

import (
	"fmt"
	"net"
	"strings"
)

// ValidateLoopbackAddr ensures the local client service binds only to a loopback interface.
func ValidateLoopbackAddr(addr string) error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return fmt.Errorf("client: invalid listen address %q: %w", addr, err)
	}
	if port == "" {
		return fmt.Errorf("client: listen address %q missing port", addr)
	}
	if host == "" {
		return fmt.Errorf("client: refusing wildcard listen address %q; bind to loopback only", addr)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	// Strip optional IPv6 zone identifier before parsing.
	zoneHost, _, _ := strings.Cut(host, "%")
	ip := net.ParseIP(zoneHost)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("client: refusing non-loopback listen address %q", addr)
	}
	return nil
}
