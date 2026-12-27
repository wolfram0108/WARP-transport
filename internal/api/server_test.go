package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostOnlyAndSameHost(t *testing.T) {
	if got := hostOnly("192.168.2.1:8090"); got != "192.168.2.1" {
		t.Fatalf("hostOnly = %q", got)
	}
	if got := hostOnly("[::1]:8090"); got != "::1" {
		t.Fatalf("hostOnly IPv6 = %q", got)
	}
	if !sameHost("http://192.168.2.1:8090", "192.168.2.1:8090") {
		t.Fatalf("same host must be accepted regardless of port")
	}
	if sameHost("http://evil.example:8090", "192.168.2.1:8090") {
		t.Fatalf("foreign host must not match")
	}
	if sameHost("", "192.168.2.1:8090") || sameHost("not a url", "192.168.2.1:8090") {
		t.Fatalf("empty/invalid origin must not match")
	}
}

func corsHandler(hit *bool) http.Handler {
	return withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hit = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
}

func TestWithCORSSameOrigin(t *testing.T) {
	hit := false
	h := corsHandler(&hit)
	req := httptest.NewRequest(http.MethodGet, "http://192.168.2.1:8090/api/v1/state", nil)
	req.Header.Set("Origin", "http://192.168.2.1:8090")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !hit {
		t.Fatalf("same-origin request must reach handler, code=%d hit=%v", rec.Code, hit)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://192.168.2.1:8090" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	// Preflight from the same host must be answered without hitting the handler.
	hit = false
	pre := httptest.NewRequest(http.MethodOptions, "http://192.168.2.1:8090/api/v1/settings", nil)
	pre.Header.Set("Origin", "http://192.168.2.1:8090")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, pre)
	if rec.Code != http.StatusNoContent || hit {
		t.Fatalf("same-origin preflight must be 204 without handler, code=%d hit=%v", rec.Code, hit)
	}
	if rec.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatalf("preflight must advertise allowed methods")
	}
}

func TestWithCORSRejectsForeignAndCrossSite(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		site   string
		subnet string
	}{
		{"foreign-origin", "http://evil.example", "", ""},
		{"foreign-preflight", "http://evil.example", "", ""},
		{"cross-site-no-origin", "", "cross-site", ""},
		{"same-site-no-origin", "", "same-site", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hit := false
			h := corsHandler(&hit)
			method := http.MethodGet
			if tc.name == "foreign-preflight" {
				method = http.MethodOptions
			}
			req := httptest.NewRequest(method, "http://192.168.2.1:8090/api/v1/state", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				req.Header.Set("Sec-Fetch-Site", tc.site)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden || hit {
				t.Fatalf("request must be rejected before handler, code=%d hit=%v", rec.Code, hit)
			}
			if rec.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("rejected request must not get CORS headers")
			}
		})
	}
}

func TestWithCORSLoopbackAndSameHostWithoutOrigin(t *testing.T) {
	hit := false
	h := corsHandler(&hit)
	// Requests without Origin and without cross-site fetch metadata (CLI/tests)
	// are allowed; they are not browser cross-origin requests.
	req := httptest.NewRequest(http.MethodGet, "http://192.168.2.1:8090/api/v1/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !hit {
		t.Fatalf("plain request must reach handler, code=%d hit=%v", rec.Code, hit)
	}
	// OPTIONS without Origin is not a browser preflight owned by us; reject it.
	hit = false
	pre := httptest.NewRequest(http.MethodOptions, "http://192.168.2.1:8090/api/v1/state", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, pre)
	if rec.Code != http.StatusForbidden || hit {
		t.Fatalf("OPTIONS without origin must be rejected, code=%d hit=%v", rec.Code, hit)
	}
}
