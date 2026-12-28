package webui

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesPanelWithETag(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("panel content type: %q", rec.Header().Get("Content-Type"))
	}
	if rec.Body.Len() == 0 {
		t.Fatalf("panel body is empty")
	}
	tag := rec.Header().Get("ETag")
	if tag == "" {
		t.Fatalf("panel ETag missing")
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", tag)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("matching ETag must return 304 without body, got %d len=%d", rec.Code, rec.Body.Len())
	}
}

func TestHandlerServesScriptAndGzip(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/warp-panel.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET script = %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("script content type: %q", rec.Header().Get("Content-Type"))
	}
	plain := append([]byte(nil), rec.Body.Bytes()...)
	if len(plain) == 0 {
		t.Fatalf("script body is empty")
	}
	tag := rec.Header().Get("ETag")

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/warp-panel.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip request: code=%d encoding=%q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip body: %v", err)
	}
	unzipped, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	if !bytes.Equal(unzipped, plain) {
		t.Fatalf("gzip body differs from plain script")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/warp-panel.js", nil)
	req.Header.Set("If-None-Match", tag)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("script ETag must produce 304, got %d", rec.Code)
	}
}

func TestHandlerFaviconAndUnknown(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("favicon = %d, want 204", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/no-such-path", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path = %d, want 404", rec.Code)
	}
}

func TestScriptDerivesTunnelProtocolFromLinkSecurity(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/warp-panel.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET script = %d", rec.Code)
	}
	script := rec.Body.String()
	for _, stale := range []string{"'{flow} · Reality'", "t('tunnel.meta'"} {
		if strings.Contains(script, stale) {
			t.Fatalf("script still hardcodes tunnel protocol (%q)", stale)
		}
	}
	for _, want := range []string{"function tunnelMeta(item)", "item.security", "'Reality' : security === 'tls' ? 'TLS'", "без проверки сертификата", "certificate check disabled"} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing protocol-aware tunnel meta fragment %q", want)
		}
	}
}
