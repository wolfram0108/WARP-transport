package netresolve

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestUsablePublicIPv4(t *testing.T) {
	cases := map[string]bool{
		"162.159.192.1": true,
		"8.47.69.0":     true,
		"198.18.0.1":    false,
		"198.19.255.1":  false,
		"192.168.1.1":   false,
		"10.0.0.1":      false,
		"172.16.0.2":    false,
		"127.0.0.1":     false,
		"0.0.0.0":       false,
	}
	for raw, want := range cases {
		ip := net.ParseIP(raw)
		if got := UsablePublicIPv4(ip); got != want {
			t.Fatalf("UsablePublicIPv4(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestLookupIPv4Literal(t *testing.T) {
	r := New(time.Second)
	got, err := r.LookupIPv4(context.Background(), "162.159.192.1")
	if err != nil || len(got) != 1 || got[0] != "162.159.192.1" {
		t.Fatalf("public literal must be returned directly, got %v err=%v", got, err)
	}
	for _, raw := range []string{"198.18.0.1", "172.16.0.2", "192.168.1.1", "2606:4700:110::1"} {
		if _, err := r.LookupIPv4(context.Background(), raw); err == nil {
			t.Fatalf("non-public literal %s must be rejected", raw)
		}
	}
}

func TestLookupDoHFiltersAndParses(t *testing.T) {
	var gotName, gotType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotName = r.URL.Query().Get("name")
		gotType = r.URL.Query().Get("type")
		_, _ = w.Write([]byte(`{"Answer":[
			{"type":1,"data":"162.159.192.1"},
			{"type":1,"data":"192.168.1.1"},
			{"type":1,"data":"198.18.0.5"},
			{"type":28,"data":"2606:4700:110::1"},
			{"type":1,"data":"162.159.192.1"}
		]}`))
	}))
	defer srv.Close()
	r := New(time.Second)
	ips, err := r.lookupDoH(context.Background(), srv.URL, "example.test")
	if err != nil {
		t.Fatalf("lookupDoH: %v", err)
	}
	if len(ips) != 1 || ips[0] != "162.159.192.1" {
		t.Fatalf("DoH must keep only unique public A records, got %v", ips)
	}
	if gotName != "example.test" || gotType != "A" {
		t.Fatalf("DoH query must ask name=example.test&type=A, got name=%q type=%q", gotName, gotType)
	}
}

func TestLookupDoHErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := New(time.Second).lookupDoH(context.Background(), srv.URL, "example.test"); err == nil {
		t.Fatalf("non-200 DoH response must be an error")
	}
}

func TestLookupDoHBootstrapDialWorksWithoutDNS(t *testing.T) {
	var gotName, gotHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotName = r.URL.Query().Get("name")
		gotHost = r.Host
		_, _ = w.Write([]byte(`{"Answer":[{"type":1,"data":"162.159.192.1"}]}`))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	host := "cloudflare-dns.invalid:" + u.Port()
	ep := dohEndpoint{URL: "http://" + host + "/dns-query", BootstrapIPs: []string{"127.0.0.1"}}
	ips, err := New(time.Second).lookupDoHEndpoint(context.Background(), ep, "example.test")
	if err != nil {
		t.Fatalf("bootstrap DoH lookup must not require DNS for URL host: %v", err)
	}
	if len(ips) != 1 || ips[0] != "162.159.192.1" {
		t.Fatalf("bootstrap DoH returned %v, want [162.159.192.1]", ips)
	}
	if gotName != "example.test" || gotHost != host {
		t.Fatalf("bootstrap DoH query must keep name and URL host: name=%q host=%q want host=%q", gotName, gotHost, host)
	}
}
