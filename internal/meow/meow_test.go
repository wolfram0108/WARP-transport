package meow

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"warp-transport/internal/domain"
)

func testLinks() []domain.VLESSLink {
	return []domain.VLESSLink{{ID: "l1", URL: "vless://11111111-1111-4111-8111-111111111111@vds.example:443?encryption=none&security=reality&sni=www.example.com&fp=chrome&pbk=PUBKEY&sid=abcd&type=tcp&flow=xtls-rprx-vision"}}
}

func TestRenderYAMLMinimalContract(t *testing.T) {
	out, err := RenderYAML(testLinks(), 10810, "127.0.0.1:19090")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		"mixed-port: 10810", `external-controller: "127.0.0.1:19090"`,
		`name: "vless-a"`, `name: "vless-b"`, `server: "vds.example"`, "port: 443",
		"network: tcp", `flow: "xtls-rprx-vision"`, "servername: \"www.example.com\"",
		"client-fingerprint: \"chrome\"", `public-key: "PUBKEY"`, `short-id: "abcd"`,
		"routing-mark: 1306", "routing-mark: 1307",
		`name: "auto"`, "type: select", "- \"vless-a\"", "- \"vless-b\"", "- REJECT",
		"- MATCH,auto",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("yaml missing %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "routing-mark:") != 3 || !strings.Contains(text, "routing-mark: 1308") ||
		!strings.Contains(text, "name: \"probe-0\"") || strings.Contains(text, "- \"probe-0\"") {
		t.Fatalf("expected exactly two per-node routing marks")
	}
	if _, err := RenderYAML(nil, 10810, "127.0.0.1:19090"); err == nil {
		t.Fatalf("empty links must fail")
	}
	if _, err := RenderYAML([]domain.VLESSLink{{ID: "x", URL: "vless://bad"}}, 10810, ""); err == nil {
		t.Fatalf("invalid link must fail")
	}
}

func TestRenderPanelTLSLinks(t *testing.T) {
	links := []domain.VLESSLink{
		{ID: "v", URL: "vless://11111111-1111-4111-8111-111111111111@213.193.199.99:24451?alpn=h2%2Chttp%2F1.1&flow=xtls-rprx-vision&fp=chrome&pcs=f847a0c7a3e3a3a352a0eb9b98aad802273bfd4b1eeb6211e55daa9f235aca8f&security=tls&sni=git.s38.dev&type=tcp&vcn=git.s38.dev#vless-tls-vision-owner"},
		{ID: "t", URL: "trojan://trojan-password-test@213.193.199.99:24452?alpn=h2%2Chttp%2F1.1&fp=chrome&pcs=f847a0c7a3e3a3a352a0eb9b98aad802273bfd4b1eeb6211e55daa9f235aca8f&security=tls&sni=git.s38.dev&type=tcp&vcn=git.s38.dev#trojan-tls-owner"},
		{ID: "p", URL: "vless://11111111-1111-4111-8111-111111111111@213.193.199.99:24453?type=tcp&encryption=none&security=none#vless-tcp-owner"},
	}
	out, err := RenderYAML(links, 10810, "")
	if err != nil {
		t.Fatalf("render panel TLS links: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		"type: vless", "uuid: \"11111111-1111-4111-8111-111111111111\"",
		"type: trojan", "password: \"trojan-password-test\"", "sni: \"git.s38.dev\"",
		"port: 24451", "port: 24452", "skip-cert-verify: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("yaml missing %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "skip-cert-verify: true") != 6 {
		t.Fatalf("expected both slots and the probe to skip cert verification for both TLS links:\n%s", text)
	}
	if !strings.Contains(text, "port: 24453") {
		t.Fatalf("plain VLESS link missing:\n%s", text)
	}
}

func TestClientSelectDelayConnections(t *testing.T) {
	var mu sync.Mutex
	selected := ""
	closed := ""
	conns := []Connection{{ID: "c1", Chains: []string{"vless-a", "auto"}}, {ID: "c2", Chains: []string{"vless-b", "auto"}}, {ID: "c3", Chains: []string{"auto"}}}
	delayStatus := http.StatusOK
	delayBody := `{"delay":328}`
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"version":"x"}`)) })
	mux.HandleFunc("/proxies/auto", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		selected = body.Name
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/proxies/vless-a/delay", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timeout") == "" || r.URL.Query().Get("url") == "" {
			t.Errorf("delay request must carry timeout and url")
		}
		w.WriteHeader(delayStatus)
		_, _ = w.Write([]byte(delayBody))
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(connectionsEnvelope{Connections: conns})
	})
	mux.HandleFunc("/connections/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/connections/")
		mu.Lock()
		closed = id
		out := conns[:0]
		for _, c := range conns {
			if c.ID != id {
				out = append(out, c)
			}
		}
		conns = out
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := NewClient(strings.TrimPrefix(srv.URL, "http://"))
	ctx := context.Background()
	if !c.Ready(ctx) {
		t.Fatalf("client must be ready")
	}
	if err := c.Select(ctx, "vless-a"); err != nil {
		t.Fatalf("select: %v", err)
	}
	if selected != "vless-a" {
		t.Fatalf("selected=%q", selected)
	}
	d, ok, reason, wall := c.Delay(ctx, "vless-a", "http://cp.cloudflare.com/generate_204", 5000)
	if !ok || d != 328 || reason != "ok" || wall < 0 {
		t.Fatalf("delay result: %d %v %s %v", d, ok, reason, wall)
	}
	delayStatus, delayBody = http.StatusServiceUnavailable, `{"message":"timeout"}`
	if _, ok, reason, _ := c.Delay(ctx, "vless-a", "http://x/", 5000); ok || reason != "vless_unreachable" {
		t.Fatalf("negative delay must be FAIL, got ok=%v reason=%s", ok, reason)
	}
	list, err := c.Connections(ctx)
	if err != nil {
		t.Fatalf("connections: %v", err)
	}
	a := ConnectionsForSlot(list, domain.SlotA)
	if len(a) != 1 || a[0].ID != "c1" {
		t.Fatalf("slot A connections filter wrong: %#v", a)
	}
	b := ConnectionsForSlot(list, domain.SlotB)
	if len(b) != 1 || b[0].ID != "c2" {
		t.Fatalf("slot B connections filter wrong: %#v", b)
	}
	if err := c.CloseConnection(ctx, "c1"); err != nil {
		t.Fatalf("close connection: %v", err)
	}
	if closed != "c1" {
		t.Fatalf("closed=%q", closed)
	}
}

func TestDrainForcedClosesOnlySlotConnections(t *testing.T) {
	var mu sync.Mutex
	conns := []Connection{{ID: "a1", Chains: []string{"vless-a"}}, {ID: "a2", Chains: []string{"auto", "vless-a"}}, {ID: "b1", Chains: []string{"vless-b"}}}
	mux := http.NewServeMux()
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(connectionsEnvelope{Connections: conns})
	})
	mux.HandleFunc("/connections/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/connections/")
		mu.Lock()
		out := conns[:0]
		for _, c := range conns {
			if c.ID != id {
				out = append(out, c)
			}
		}
		conns = out
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	e := &Engine{Client: NewClient(strings.TrimPrefix(srv.URL, "http://")), running: true}
	out := e.Drain(context.Background(), domain.SlotA, domain.DrainForced, time.Second)
	if !out.Forced || out.Closed != 2 || out.Remaining != 0 || out.RemainingUnknown != 0 {
		t.Fatalf("forced drain outcome wrong: %#v", out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(conns) != 1 || conns[0].ID != "b1" {
		t.Fatalf("other slot connection must survive: %#v", conns)
	}
}

func TestDrainGracefulNoConnectionsReturnsImmediately(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[]}`))
	}))
	defer srv.Close()
	e := &Engine{Client: NewClient(strings.TrimPrefix(srv.URL, "http://")), running: true}
	start := time.Now()
	out := e.Drain(context.Background(), domain.SlotA, domain.DrainGraceful, 5*time.Second)
	if out.Forced || out.Remaining != 0 || time.Since(start) > time.Second {
		t.Fatalf("empty graceful drain wrong: %#v in %v", out, time.Since(start))
	}
}

func writeServerWSFrame(w io.Writer, payload []byte) error {
	var hdr []byte
	hdr = append(hdr, 0x81) // FIN + text
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n < 65536:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		hdr = append(hdr, b[:]...)
	}
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func TestDrainGracefulWaitsForWebSocketSnapshotEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Errorf("hijack unsupported")
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: test\r\n\r\n")
			_ = rw.Flush()
			_ = writeServerWSFrame(conn, []byte(`{"connections":[{"id":"c1","chains":["vless-a"]}]}`))
			time.Sleep(80 * time.Millisecond)
			_ = writeServerWSFrame(conn, []byte(`{"connections":[]}`))
			// keep open until client cancels
			_, _ = bufio.NewReader(conn).ReadByte()
			return
		}
		// REST list used before subscribing.
		_, _ = w.Write([]byte(`{"connections":[{"id":"c1","chains":["vless-a"]}]}`))
	}))
	defer srv.Close()
	e := &Engine{Client: NewClient(strings.TrimPrefix(srv.URL, "http://")), running: true}
	out := e.Drain(context.Background(), domain.SlotA, domain.DrainGraceful, 2*time.Second)
	if out.Forced || out.Remaining != 0 {
		t.Fatalf("graceful drain must finish naturally on empty WS snapshot: %#v", out)
	}
}

func TestDrainGracefulDeadlineFallsBackToForcedClose(t *testing.T) {
	var mu sync.Mutex
	present := true
	mux := http.NewServeMux()
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Errorf("hijack unsupported")
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: test\r\n\r\n")
			_ = rw.Flush()
			// Connection persists: graceful drain must hit its safeguard.
			_ = writeServerWSFrame(conn, []byte(`{"connections":[{"id":"c1","chains":["vless-a"]}]}`))
			time.Sleep(time.Second)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if present {
			_, _ = w.Write([]byte(`{"connections":[{"id":"c1","chains":["vless-a"]}]}`))
		} else {
			_, _ = w.Write([]byte(`{"connections":[]}`))
		}
	})
	mux.HandleFunc("/connections/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			mu.Lock()
			present = false
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	e := &Engine{Client: NewClient(strings.TrimPrefix(srv.URL, "http://")), running: true}
	start := time.Now()
	out := e.Drain(context.Background(), domain.SlotA, domain.DrainGraceful, 250*time.Millisecond)
	if !out.Forced || out.Closed != 1 || out.Remaining != 0 || out.RemainingUnknown != 0 {
		t.Fatalf("deadline must force-close remaining connections: %#v", out)
	}
	if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
		t.Fatalf("graceful drain must not exceed safeguard noticeably, took %v", elapsed)
	}
}

var _ = fmt.Sprintf

func TestRenderYAMLMultipleLinksAndSlotTags(t *testing.T) {
	base := testLinks()[0]
	links := []domain.VLESSLink{base, {ID: "l2", URL: base.URL}}
	out, err := RenderYAML(links, 10810, "")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		`name: "vless-l2-a"`, `name: "vless-l2-b"`,
		`- "vless-l2-a"`, `- "vless-l2-b"`,
		`name: "vless-a"`, `name: "vless-b"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered YAML missing %q:\n%s", want, text)
		}
	}
	conns := []Connection{
		{ID: "c1", Chains: []string{"vless-l2-b", "auto"}},
		{ID: "c2", Chains: []string{"vless-a", "auto"}},
		{ID: "c3", Chains: []string{"vless-l2-a"}},
	}
	if got := ConnectionsForSlot(conns, domain.SlotB); len(got) != 1 || got[0].ID != "c1" {
		t.Fatalf("slot b must match the second link tag too, got %#v", got)
	}
	if got := ConnectionsForSlot(conns, domain.SlotA); len(got) != 2 {
		t.Fatalf("slot a must match both link tags, got %#v", got)
	}
}

func TestCandidateChecksUseOneLinkAndStopOnSlowSample(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/proxies/probe-0/delay", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"delay":1705}`))
	})
	mux.HandleFunc("/proxies/probe-1/delay", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"delay":320}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := NewClient(server.URL)
	if got := client.ProbeCandidate(context.Background(), 1, "http://example.org/", 1000, 3, 1500); got != 0 {
		t.Fatalf("slow candidate accepted: %d", got)
	}
	if got := client.ProbeCandidate(context.Background(), 2, "http://example.org/", 1000, 3, 1500); got != 320 {
		t.Fatalf("working alternative rejected: %d", got)
	}
}
