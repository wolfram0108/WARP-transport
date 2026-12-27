//go:build !linux

package wprobe

import (
	"errors"
	"net"
	"syscall"
	"time"
)

func markedDialer(mark uint32, timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout: timeout,
		Control: func(network, address string, c syscall.RawConn) error {
			return errors.New("SO_MARK is supported only on Linux")
		},
	}
}
