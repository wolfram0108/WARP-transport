//go:build linux

package localdns

import (
	"context"
	"net"
	"syscall"
)

// dialMarked opens a UDP socket stamped with the slot mark so the upstream
// query follows the same private routing table as the WARP slot.
func dialMarked(ctx context.Context, mark uint32, network, addr string) (net.Conn, error) {
	d := &net.Dialer{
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
	return d.DialContext(ctx, network, addr)
}
