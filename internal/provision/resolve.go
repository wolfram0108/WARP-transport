package provision

import (
	"net"
	"time"

	"warp-transport/internal/netresolve"
)

// Resolver aliases the shared real-IP resolver used by provisioning and probes.
type Resolver = netresolve.Resolver

// NewResolver creates a resolver with the given per-source timeout.
func NewResolver(timeout time.Duration) *Resolver { return netresolve.New(timeout) }

func usablePublicIPv4(ip net.IP) bool { return netresolve.UsablePublicIPv4(ip) }
