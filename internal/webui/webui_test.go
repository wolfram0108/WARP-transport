package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPanelBundleBuilds(t *testing.T) {
	h := Handler()
	for _, path := range []string{"/", "/warp-panel.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
		}
		if path == "/warp-panel.js" {
			body := rec.Body.String()
			for _, want := range []string{"WarpTransportPanel", "/availability", "connect.dnsLabel", "data-copy-kind"} {
				if !strings.Contains(body, want) {
					t.Fatalf("panel bundle is missing %q", want)
				}
			}
		}
	}
}
