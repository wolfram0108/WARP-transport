//go:build !linux

package localdns

import (
	"context"
	"net"
)

// dialMarked on non-Linux platforms ignores the mark; the production daemon
// runs on OpenWrt Linux. This exists so the package and its tests build on a
// development host.
func dialMarked(ctx context.Context, mark uint32, network, addr string) (net.Conn, error) {
	d := &net.Dialer{}
	return d.DialContext(ctx, network, addr)
}
