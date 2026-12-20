package engine

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegisterWarpSessionWith(t *testing.T) {
	var gotKey string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v0a5641/reg" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("CF-Client-Version") != "a-6.38.9-5641" {
			t.Errorf("missing CF-Client-Version header")
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotKey, _ = req["key"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"config":{"interface":{"addresses":{"v4":"172.16.0.2","v6":"2606:4700:110:8a36::1"}},"peers":[{"public_key":"peer-public-key"}]}}`))
	}))
	defer srv.Close()

	sess, err := registerWarpSessionWith(srv.Client(), srv.URL+"/v0a5641/reg")
	if err != nil {
		t.Fatalf("registerWarpSessionWith: %v", err)
	}
	if gotKey == "" {
		t.Fatal("request did not include public key")
	}
	if len(sess.Address) != 2 || sess.Address[0] != "172.16.0.2/32" || sess.Address[1] != "2606:4700:110:8a36::1/128" {
		t.Fatalf("unexpected addresses: %#v", sess.Address)
	}
	if sess.PeerPublicKey != "peer-public-key" {
		t.Fatalf("unexpected peer public key: %q", sess.PeerPublicKey)
	}
	priv, err := base64.StdEncoding.DecodeString(sess.PrivateKey)
	if err != nil || len(priv) != 32 {
		t.Fatalf("private key is not 32-byte base64: len=%d err=%v", len(priv), err)
	}
	if sess.PrivateKey == gotKey {
		t.Fatal("private key must differ from public key")
	}
}

func TestRegisterWarpSessionWithHTTPError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	if _, err := registerWarpSessionWith(srv.Client(), srv.URL); err == nil {
		t.Fatal("expected error for non-200 response")
	}
}

func TestWarpProfilesReady(t *testing.T) {
	w := &WarpFile{Sessions: map[string]WarpSession{}}
	if warpProfilesReady(w) {
		t.Fatal("empty profiles must not be ready")
	}
	for _, name := range []string{"a", "b", "probe"} {
		w.Sessions[name] = WarpSession{PrivateKey: "priv", PeerPublicKey: "peer", Address: []string{"172.16.0.2/32"}}
	}
	if !warpProfilesReady(w) {
		t.Fatal("complete profiles must be ready")
	}
	delete(w.Sessions, "probe")
	if warpProfilesReady(w) {
		t.Fatal("missing probe must not be ready")
	}
}

func TestNewWarpRegistrationClientIsDirect(t *testing.T) {
	client := newWarpRegistrationClient()
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Fatal("WARP registration must not use a proxy")
	}
	client.CloseIdleConnections()
}
