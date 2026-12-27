//go:build linux

package engine

import (
	"net"
	"syscall"
	"time"
)

// newMarkedDialer pins a socket to the policy-routing table selected by mark.
func newMarkedDialer(mark int, timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout: timeout,
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_MARK, mark)
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
}
