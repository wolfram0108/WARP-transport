package localdns

import (
	"context"
	"net"
	"testing"
	"time"
)

func startFakeUpstream(t *testing.T) (net.PacketConn, chan []byte) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 4)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			got <- q
			resp := append([]byte(nil), q...)
			if len(resp) >= 4 {
				resp[2] |= 0x80
				resp[3] = 0x80
			}
			_, _ = pc.WriteTo(resp, addr)
		}
	}()
	t.Cleanup(func() { _ = pc.Close() })
	return pc, got
}

func testQuery() []byte {
	// Minimal DNS header + question for "x" IN A.
	return []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 'x', 0x00, 0x00, 0x01, 0x00, 0x01}
}

func TestForwardsQueryOverUpstreamAndReturnsAnswer(t *testing.T) {
	up, got := startFakeUpstream(t)
	upPort := up.LocalAddr().(*net.UDPAddr).Port
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Server{Listen: "127.0.0.1", Port: 0, Upstream: "127.0.0.1", UpstreamPort: upPort, Timeout: time.Second, Mark: func() (uint32, bool) { return 0x51a, true }}
	if err := s.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer s.Close()
	conn, err := net.Dial("udp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	q := testQuery()
	if _, err := conn.Write(q); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	resp := make([]byte, 512)
	n, err := conn.Read(resp)
	if err != nil {
		t.Fatalf("read answer: %v", err)
	}
	if n < 4 || resp[0] != q[0] || resp[1] != q[1] || resp[2]&0x80 == 0 {
		t.Fatalf("unexpected answer: %x", resp[:n])
	}
	select {
	case seen := <-got:
		if string(seen) != string(q) {
			t.Fatalf("upstream did not receive original query")
		}
	case <-time.After(time.Second):
		t.Fatalf("upstream did not receive query")
	}
	if queries, failures := s.Stats(); queries != 1 || failures != 0 {
		t.Fatalf("stats queries=%d failures=%d", queries, failures)
	}
}

func TestNoHealthySlotReturnsSERVFAILWithoutUpstream(t *testing.T) {
	up, got := startFakeUpstream(t)
	upPort := up.LocalAddr().(*net.UDPAddr).Port
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Server{Listen: "127.0.0.1", Port: 0, Upstream: "127.0.0.1", UpstreamPort: upPort, Timeout: 500 * time.Millisecond, Mark: func() (uint32, bool) { return 0, false }}
	if err := s.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer s.Close()
	conn, err := net.Dial("udp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	q := testQuery()
	_, _ = conn.Write(q)
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	resp := make([]byte, 512)
	n, err := conn.Read(resp)
	if err != nil {
		t.Fatalf("expected servfail answer, got %v", err)
	}
	if n < 12 || resp[3]&0x0f != 2 {
		t.Fatalf("expected RCODE=2 SERVFAIL, got %x", resp[:n])
	}
	if resp[0] != q[0] || resp[1] != q[1] {
		t.Fatalf("SERVFAIL must preserve query ID")
	}
	select {
	case <-got:
		t.Fatalf("upstream must not be contacted without a healthy slot mark")
	default:
	}
	if _, failures := s.Stats(); failures != 1 {
		t.Fatalf("expected failure counter 1, got %d", failures)
	}
}
