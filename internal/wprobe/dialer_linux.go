//go:build linux

package wprobe

import (
	"net"
	"syscall"
	"time"
)

// markedDialer binds every socket to the slot's fwmark so only this slot's
// private routing table carries its traffic.
func markedDialer(mark uint32, timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout: timeout,
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_MARK, int(mark))
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
}
