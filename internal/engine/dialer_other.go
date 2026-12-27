//go:build !linux

package engine

import (
	"net"
	"time"
)

// newMarkedDialer is a non-Linux stub so the package builds for local tests.
func newMarkedDialer(mark int, timeout time.Duration) *net.Dialer {
	_ = mark
	return &net.Dialer{Timeout: timeout}
}
