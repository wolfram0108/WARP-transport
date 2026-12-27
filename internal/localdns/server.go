// Package localdns implements the product's local DNS entry (default
// 127.0.0.53:53 for apps that explicitly choose it). Queries are forwarded to
// the configured upstream over a socket marked for the currently healthy WARP
// slot, so DNS shares the slot's private routing table and never leaks out of
// the transport while a slot is up.
package localdns

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// MarkProvider returns the routing mark of a healthy slot, or false when no
// slot can currently carry the DNS query.
type MarkProvider func() (uint32, bool)

// Server is a small UDP DNS forwarder. It does not cache or rewrite answers.
type Server struct {
	Listen       string
	Port         int
	Upstream     string
	UpstreamPort int
	Timeout      time.Duration
	Mark         MarkProvider

	mu       sync.Mutex
	conn     net.PacketConn
	addr     net.Addr
	closed   bool
	done     chan struct{}
	queries  atomic.Uint64
	failures atomic.Uint64
	wg       sync.WaitGroup
}

// Start binds the UDP listener and serves until ctx is cancelled or Close is
// called. A successful bind returns nil; bind errors are returned directly.
func (s *Server) Start(ctx context.Context) error {
	if s.Listen == "" || s.Port < 0 || s.Port > 65535 {
		return fmt.Errorf("local dns: invalid listen address %q:%d", s.Listen, s.Port)
	}
	if s.Timeout <= 0 {
		s.Timeout = 3 * time.Second
	}
	pc, err := net.ListenPacket("udp", net.JoinHostPort(s.Listen, strconv.Itoa(s.Port)))
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.conn = pc
	s.addr = pc.LocalAddr()
	s.closed = false
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		select {
		case <-ctx.Done():
			s.Close()
		case <-done:
		}
	}()
	go s.serve(pc)
	return nil
}

// Addr returns the bound address (useful when Port is 0 in tests).
func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

// Close stops the listener. It is idempotent.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed || s.conn == nil {
		s.closed = true
		if s.done != nil {
			close(s.done)
			s.done = nil
		}
		s.mu.Unlock()
		return
	}
	s.closed = true
	pc := s.conn
	if s.done != nil {
		close(s.done)
		s.done = nil
	}
	s.mu.Unlock()
	_ = pc.Close()
}

// Stats returns processed query and failure counters.
func (s *Server) Stats() (queries, failures uint64) {
	return s.queries.Load(), s.failures.Load()
}

func (s *Server) serve(pc net.PacketConn) {
	buf := make([]byte, 4096)
	for {
		n, client, err := pc.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if n < 12 {
			continue
		}
		q := append([]byte(nil), buf[:n]...)
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(pc, client, q)
		}()
	}
}

func (s *Server) handle(pc net.PacketConn, client net.Addr, query []byte) {
	s.queries.Add(1)
	mark, ok := uint32(0), false
	if s.Mark != nil {
		mark, ok = s.Mark()
	}
	if !ok {
		s.failures.Add(1)
		_, _ = pc.WriteTo(servfail(query), client)
		return
	}
	resp, err := s.exchange(mark, query)
	if err != nil {
		s.failures.Add(1)
		_, _ = pc.WriteTo(servfail(query), client)
		return
	}
	_, _ = pc.WriteTo(resp, client)
}

func (s *Server) exchange(mark uint32, query []byte) ([]byte, error) {
	port := s.UpstreamPort
	if port <= 0 {
		port = 53
	}
	upstream := net.JoinHostPort(s.Upstream, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), s.Timeout)
	defer cancel()
	conn, err := dialMarked(ctx, mark, "udp", upstream)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(s.Timeout))
	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	if n < 12 {
		return nil, errors.New("short dns answer")
	}
	return buf[:n], nil
}

// servfail builds a minimal DNS SERVFAIL response preserving the question.
func servfail(query []byte) []byte {
	if len(query) < 12 {
		return nil
	}
	out := append([]byte(nil), query...)
	// QR=1, RD copied, RA=0, RCODE=2; ANCOUNT/NSCOUNT/ARCOUNT cleared.
	out[2] = 0x80 | (query[2] & 0x01)
	out[3] = 0x82
	binary.BigEndian.PutUint16(out[6:8], 0)
	binary.BigEndian.PutUint16(out[8:10], 0)
	binary.BigEndian.PutUint16(out[10:12], 0)
	return out
}
