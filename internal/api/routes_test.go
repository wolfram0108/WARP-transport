package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"warp-transport/internal/history"
	"warp-transport/internal/orchestrator"
)

type fakeBackend struct {
	mu       sync.Mutex
	calls    []string
	snapshot orchestrator.Snapshot
	settings orchestrator.SettingsPayload
	journal  []map[string]any

	updateErr error
	actionErr error
	addErr    error
	deleteErr error
	moveErr   error

	lastUpdate  orchestrator.SettingsPayload
	lastAction  bool
	lastVless   string
	lastDelete  string
	lastMoveID  string
	lastMoveDir int
	lastEP      string
	lastRange   string
	availCalls  int

	subCh   chan []byte
	initial []byte
}

func (f *fakeBackend) record(name string) {
	f.mu.Lock()
	f.calls = append(f.calls, name)
	f.mu.Unlock()
}

func (f *fakeBackend) called(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == name {
			return true
		}
	}
	return false
}

func (f *fakeBackend) Snapshot() orchestrator.Snapshot {
	f.record("snapshot")
	return f.snapshot
}

func (f *fakeBackend) SettingsView() orchestrator.SettingsPayload {
	f.record("settings")
	return f.settings
}

func (f *fakeBackend) UpdateSettings(p orchestrator.SettingsPayload) error {
	f.record("update_settings")
	f.mu.Lock()
	f.lastUpdate = p
	f.mu.Unlock()
	return f.updateErr
}

func (f *fakeBackend) Availability(endpoint, rangeKey string, _ time.Time) history.Response {
	f.mu.Lock()
	f.lastEP, f.lastRange = endpoint, rangeKey
	f.availCalls++
	f.mu.Unlock()
	f.record("availability")
	return history.Response{Endpoint: endpoint, Range: rangeKey}
}

func (f *fakeBackend) Subscribe() (chan []byte, []byte) {
	f.record("subscribe")
	return f.subCh, f.initial
}

func (f *fakeBackend) Unsubscribe(chan []byte) { f.record("unsubscribe") }

func (f *fakeBackend) JournalTail() []map[string]any {
	f.record("journal")
	return f.journal
}

func (f *fakeBackend) StartTransport() error      { f.record("start_transport"); return f.actionErr }
func (f *fakeBackend) StopTransport() error       { f.record("stop_transport"); return f.actionErr }
func (f *fakeBackend) SetAutostart(enabled bool) error {
	f.record("autostart")
	f.mu.Lock()
	f.lastAction = enabled
	f.mu.Unlock()
	return f.actionErr
}
func (f *fakeBackend) SwitchToReserve() error     { f.record("switch_reserve"); return f.actionErr }
func (f *fakeBackend) ReplaceReserve() error      { f.record("replace_reserve"); return f.actionErr }
func (f *fakeBackend) RequestRefresh() error      { f.record("refresh"); return f.actionErr }
func (f *fakeBackend) RestoreProfiles() error     { f.record("restore"); return f.actionErr }
func (f *fakeBackend) DeletePrimary() error       { f.record("delete_primary"); return f.actionErr }
func (f *fakeBackend) DeleteReserve() error       { f.record("delete_reserve"); return f.actionErr }
func (f *fakeBackend) AddVless(raw string) error {
	f.mu.Lock()
	f.lastVless = raw
	f.mu.Unlock()
	f.record("add_vless")
	return f.addErr
}
func (f *fakeBackend) DeleteVless(id string) error {
	f.mu.Lock()
	f.lastDelete = id
	f.mu.Unlock()
	f.record("delete_vless")
	return f.deleteErr
}
func (f *fakeBackend) MoveVless(id string, dir int) error {
	f.mu.Lock()
	f.lastMoveID, f.lastMoveDir = id, dir
	f.mu.Unlock()
	f.record("move_vless")
	return f.moveErr
}

func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("error response is not JSON envelope: %v body=%s", err, rec.Body.String())
	}
	return env.Error.Message
}

func TestStateSettingsAndJournalRoutes(t *testing.T) {
	f := &fakeBackend{}
	f.snapshot = orchestrator.Snapshot{Version: "1.4-test"}
	f.snapshot.Transport.State = "up"
	f.settings.ProxyPort = 10810
	f.settings.DNSListen = "127.0.0.53"
	f.journal = []map[string]any{{"kind": "journal_start"}}
	h := New(f, http.NotFoundHandler())

	rec := do(t, h, http.MethodGet, "/api/v1/state", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET state = %d", rec.Code)
	}
	if strings.Contains(rec.Header().Get("Cache-Control"), "public") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("state cache-control = %q", rec.Header().Get("Cache-Control"))
	}
	var snap orchestrator.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil || snap.Version != "1.4-test" || snap.Transport.State != "up" {
		t.Fatalf("state body mismatch: %s err=%v", rec.Body.String(), err)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/settings", "")
	if rec.Code != http.StatusOK || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("GET settings = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = do(t, h, http.MethodPut, "/api/v1/settings", `{"PROXY_PORT":12345}`)
	if rec.Code != http.StatusOK || !f.called("update_settings") {
		t.Fatalf("PUT settings = %d calls=%v", rec.Code, f.calls)
	}
	if f.lastUpdate.ProxyPort != 12345 {
		t.Fatalf("PUT settings did not decode payload: %#v", f.lastUpdate)
	}
	// POST /settings is an alias kept for compatibility.
	rec = do(t, h, http.MethodPost, "/api/v1/settings", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST settings = %d", rec.Code)
	}
	// Malformed JSON and backend validation errors map to 400 with the envelope.
	rec = do(t, h, http.MethodPut, "/api/v1/settings", `{`)
	if rec.Code != http.StatusBadRequest || decodeError(t, rec) == "" {
		t.Fatalf("malformed settings body = %d %s", rec.Code, rec.Body.String())
	}
	f.updateErr = errors.New("некорректные настройки")
	rec = do(t, h, http.MethodPut, "/api/v1/settings", `{}`)
	if rec.Code != http.StatusBadRequest || decodeError(t, rec) != "некорректные настройки" {
		t.Fatalf("backend settings error = %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, h, http.MethodGet, "/api/v1/journal", "")
	var journal struct {
		Events []map[string]any `json:"events"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &journal) != nil || len(journal.Events) != 1 {
		t.Fatalf("journal = %d %s", rec.Code, rec.Body.String())
	}
}

func TestCommandRoutes(t *testing.T) {
	f := &fakeBackend{}
	h := New(f, http.NotFoundHandler())
	cases := []struct {
		method, path, call string
	}{
		{http.MethodPost, "/api/v1/transport/start", "start_transport"},
		{http.MethodPost, "/api/v1/transport/stop", "stop_transport"},
		{http.MethodPost, "/api/v1/warp/switch-reserve", "switch_reserve"},
		{http.MethodPost, "/api/v1/warp/replace-reserve", "replace_reserve"},
		{http.MethodPost, "/api/v1/warp/refresh", "refresh"},
		{http.MethodPost, "/api/v1/warp/restore", "restore"},
		{http.MethodDelete, "/api/v1/warp/primary", "delete_primary"},
		{http.MethodDelete, "/api/v1/warp/reserve", "delete_reserve"},
	}
	for _, tc := range cases {
		rec := do(t, h, tc.method, tc.path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) || !f.called(tc.call) {
			t.Fatalf("%s %s = %d body=%s call=%v", tc.method, tc.path, rec.Code, rec.Body.String(), tc.call)
		}
	}
	f.actionErr = errors.New("конфликт состояния")
	rec := do(t, h, http.MethodPost, "/api/v1/transport/start", "")
	if rec.Code != http.StatusConflict || decodeError(t, rec) != "конфликт состояния" {
		t.Fatalf("conflict action = %d %s", rec.Code, rec.Body.String())
	}
	// Wrong HTTP method must not reach the action; the catch-all UI handler
	// serves the 404 for unmatched API requests.
	rec = do(t, h, http.MethodGet, "/api/v1/transport/start", "")
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("GET on POST-only route = %d body=%s, want 404 without action", rec.Code, rec.Body.String())
	}
}

func TestAutostartRoute(t *testing.T) {
	f := &fakeBackend{}
	h := New(f, http.NotFoundHandler())
	rec := do(t, h, http.MethodPost, "/api/v1/transport/autostart", `{"enabled":true}`)
	if rec.Code != http.StatusOK || !f.called("autostart") || !f.lastAction {
		t.Fatalf("autostart = %d body=%s calls=%v", rec.Code, rec.Body.String(), f.calls)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/transport/autostart", `{`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad autostart JSON = %d", rec.Code)
	}
	f.actionErr = errors.New("нельзя")
	rec = do(t, h, http.MethodPost, "/api/v1/transport/autostart", `{"enabled":false}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("autostart conflict = %d", rec.Code)
	}
}

func TestVlessRoutesAndErrors(t *testing.T) {
	f := &fakeBackend{}
	h := New(f, http.NotFoundHandler())
	rec := do(t, h, http.MethodPost, "/api/v1/vless", `{"url":"vless://example"}`)
	if rec.Code != http.StatusOK || f.lastVless != "vless://example" || !f.called("add_vless") {
		t.Fatalf("add vless = %d body=%s last=%q", rec.Code, rec.Body.String(), f.lastVless)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/vless", `{`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad vless body = %d", rec.Code)
	}
	f.addErr = errors.New("некорректная ссылка")
	rec = do(t, h, http.MethodPost, "/api/v1/vless", `{"url":"x"}`)
	if rec.Code != http.StatusBadRequest || decodeError(t, rec) != "некорректная ссылка" {
		t.Fatalf("add vless error = %d %s", rec.Code, rec.Body.String())
	}
	rec = do(t, h, http.MethodDelete, "/api/v1/vless/link-7", "")
	if rec.Code != http.StatusOK || f.lastDelete != "link-7" || !f.called("delete_vless") {
		t.Fatalf("delete vless = %d last=%q", rec.Code, f.lastDelete)
	}
	f.deleteErr = errors.New("ссылка не найдена")
	rec = do(t, h, http.MethodDelete, "/api/v1/vless/missing", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete vless conflict = %d", rec.Code)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/vless/link-7/move", `{"dir":-1}`)
	if rec.Code != http.StatusOK || f.lastMoveID != "link-7" || f.lastMoveDir != -1 || !f.called("move_vless") {
		t.Fatalf("move vless = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = do(t, h, http.MethodPost, "/api/v1/vless/link-7/move", `{`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad move body = %d", rec.Code)
	}
	f.moveErr = errors.New("ссылка уже на краю списка")
	rec = do(t, h, http.MethodPost, "/api/v1/vless/link-7/move", `{"dir":1}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("move conflict = %d", rec.Code)
	}
}

func TestAvailabilityRouteDefaultsAndValidation(t *testing.T) {
	f := &fakeBackend{}
	h := New(f, http.NotFoundHandler())
	rec := do(t, h, http.MethodGet, "/api/v1/availability", "")
	if rec.Code != http.StatusOK || f.lastRange != "24h" || f.lastEP != "" {
		t.Fatalf("availability default = %d range=%q ep=%q", rec.Code, f.lastRange, f.lastEP)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/availability?range=7d&endpoint=ep%3A1701", "")
	if rec.Code != http.StatusOK || f.lastRange != "7d" || f.lastEP != "ep:1701" {
		t.Fatalf("availability query = %d range=%q ep=%q", rec.Code, f.lastRange, f.lastEP)
	}
	before := f.availCalls
	rec = do(t, h, http.MethodGet, "/api/v1/availability?range=bogus", "")
	if rec.Code != http.StatusBadRequest || f.availCalls != before || decodeError(t, rec) != "неизвестный период" {
		t.Fatalf("bad range = %d calls=%d body=%s", rec.Code, f.availCalls, rec.Body.String())
	}
}

func TestProvisioningWait(t *testing.T) {
	readySnap, _ := json.Marshal(orchestrator.Snapshot{Version: "ready"})
	var s orchestrator.Snapshot
	s.Provisioning.State = "ready"
	readySnap, _ = json.Marshal(s)
	var pending orchestrator.Snapshot
	pending.Provisioning.State = "pending"
	pendingSnap, _ := json.Marshal(pending)

	// Already ready in the initial snapshot.
	f := &fakeBackend{subCh: make(chan []byte, 1), initial: readySnap}
	h := New(f, http.NotFoundHandler())
	rec := do(t, h, http.MethodGet, "/api/v1/provisioning/wait", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"ready"`) || !f.called("unsubscribe") {
		t.Fatalf("wait already ready = %d body=%s", rec.Code, rec.Body.String())
	}
	// Pending initially, then ready arrives on the subscription channel.
	f = &fakeBackend{subCh: make(chan []byte, 1), initial: pendingSnap}
	f.subCh <- readySnap
	h = New(f, http.NotFoundHandler())
	rec = do(t, h, http.MethodGet, "/api/v1/provisioning/wait", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"ready"`) || !f.called("unsubscribe") {
		t.Fatalf("wait until ready = %d body=%s", rec.Code, rec.Body.String())
	}
	// A closed subscription channel ends the request without hanging.
	f = &fakeBackend{subCh: make(chan []byte), initial: pendingSnap}
	close(f.subCh)
	h = New(f, http.NotFoundHandler())
	done := make(chan int, 1)
	go func() { done <- do(t, h, http.MethodGet, "/api/v1/provisioning/wait", "").Code }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("provisioningWait hung on closed subscription channel")
	}
}

func TestEventsSSEStreamsInitialSnapshotAndStopsOnClientClose(t *testing.T) {
	var snap orchestrator.Snapshot
	snap.Version = "1.4-sse"
	initial, _ := json.Marshal(snap)
	f := &fakeBackend{subCh: make(chan []byte, 4), initial: initial}
	h := New(f, http.NotFoundHandler())
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("SSE response = %d content-type=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	rd := bufio.NewReader(resp.Body)
	eventLine, err := rd.ReadString('\n')
	if err != nil || strings.TrimSpace(eventLine) != "event: state" {
		t.Fatalf("SSE first line = %q err=%v", eventLine, err)
	}
	dataLine, err := rd.ReadString('\n')
	if err != nil || !strings.HasPrefix(dataLine, "data: ") || !strings.Contains(dataLine, `"1.4-sse"`) {
		t.Fatalf("SSE data line = %q err=%v", dataLine, err)
	}
	if !f.called("subscribe") {
		t.Fatalf("SSE handler did not subscribe")
	}
	_ = resp.Body.Close()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !f.called("unsubscribe") {
		time.Sleep(10 * time.Millisecond)
	}
	if !f.called("unsubscribe") {
		t.Fatalf("SSE handler did not unsubscribe after client disconnect")
	}
}

func TestUIHandlerReceivesUnknownPaths(t *testing.T) {
	f := &fakeBackend{}
	ui := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ui-page"))
	})
	h := New(f, ui)
	rec := do(t, h, http.MethodGet, "/panel", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "ui-page" {
		t.Fatalf("UI fallback = %d %q", rec.Code, rec.Body.String())
	}
}
