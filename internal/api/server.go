// Package api implements the existing /api/v1 contract for the web panel and
// LuCI. UI and API shapes stay compatible; handlers only translate HTTP to
// orchestrator commands.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"warp-transport/internal/history"
	"warp-transport/internal/orchestrator"
)

// Backend is the orchestrator surface consumed by HTTP handlers. Keeping it
// as an interface allows contract tests without a live daemon.
type Backend interface {
	Snapshot() orchestrator.Snapshot
	SettingsView() orchestrator.SettingsPayload
	UpdateSettings(orchestrator.SettingsPayload) error
	Availability(endpoint, rangeKey string, now time.Time) history.Response
	Subscribe() (chan []byte, []byte)
	Unsubscribe(ch chan []byte)
	JournalTail() []map[string]any
	StartTransport() error
	StopTransport() error
	SetAutostart(enabled bool) error
	SwitchToReserve() error
	ReplaceReserve() error
	RequestRefresh() error
	RestoreProfiles() error
	DeletePrimary() error
	DeleteReserve() error
	AddVless(raw string) error
	DeleteVless(id string) error
	MoveVless(id string, dir int) error
}

// Server exposes the HTTP API and static UI handler.
type Server struct {
	o   Backend
	ui  http.Handler
	mux *http.ServeMux
}

// New returns the API+UI HTTP handler.
func New(o Backend, ui http.Handler) http.Handler {
	s := &Server{o: o, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return withCORS(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.o.Snapshot())
	})
	s.mux.HandleFunc("GET /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.o.SettingsView())
	})
	s.mux.HandleFunc("PUT /api/v1/settings", s.updateSettings)
	s.mux.HandleFunc("POST /api/v1/settings", s.updateSettings)
	s.mux.HandleFunc("GET /api/v1/provisioning/wait", s.provisioningWait)
	s.mux.HandleFunc("GET /api/v1/events", s.events)
	s.mux.HandleFunc("GET /api/v1/availability", s.availability)
	s.mux.HandleFunc("GET /api/v1/journal", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"events": s.o.JournalTail()})
	})
	s.mux.HandleFunc("POST /api/v1/transport/start", s.action(s.o.StartTransport))
	s.mux.HandleFunc("POST /api/v1/transport/stop", s.action(s.o.StopTransport))
	s.mux.HandleFunc("POST /api/v1/transport/autostart", s.setAutostart)
	s.mux.HandleFunc("POST /api/v1/warp/switch-reserve", s.action(s.o.SwitchToReserve))
	s.mux.HandleFunc("POST /api/v1/warp/replace-reserve", s.action(s.o.ReplaceReserve))
	s.mux.HandleFunc("POST /api/v1/warp/refresh", s.action(s.o.RequestRefresh))
	s.mux.HandleFunc("POST /api/v1/warp/restore", s.action(s.o.RestoreProfiles))
	s.mux.HandleFunc("DELETE /api/v1/warp/primary", s.action(s.o.DeletePrimary))
	s.mux.HandleFunc("DELETE /api/v1/warp/reserve", s.action(s.o.DeleteReserve))
	s.mux.HandleFunc("POST /api/v1/vless", s.addVless)
	s.mux.HandleFunc("DELETE /api/v1/vless/{id}", s.deleteVless)
	s.mux.HandleFunc("POST /api/v1/vless/{id}/move", s.moveVless)
	s.mux.Handle("/", s.ui)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req orchestrator.SettingsPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("не удалось разобрать настройки"))
		return
	}
	if err := s.o.UpdateSettings(req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, s.o.SettingsView())
}

func (s *Server) availability(w http.ResponseWriter, r *http.Request) {
	endpoint := r.URL.Query().Get("endpoint")
	rangeKey := r.URL.Query().Get("range")
	if rangeKey == "" {
		rangeKey = "24h"
	}
	if !history.ValidRange(rangeKey) {
		writeErr(w, http.StatusBadRequest, errors.New("неизвестный период"))
		return
	}
	writeJSON(w, http.StatusOK, s.o.Availability(endpoint, rangeKey, time.Now()))
}

func (s *Server) provisioningWait(w http.ResponseWriter, r *http.Request) {
	ch, initial := s.o.Subscribe()
	defer s.o.Unsubscribe(ch)
	check := func(data []byte) bool {
		var snap orchestrator.Snapshot
		if json.Unmarshal(data, &snap) != nil {
			return false
		}
		if snap.Provisioning.State == "ready" {
			writeJSON(w, http.StatusOK, snap.Provisioning)
			return true
		}
		return false
	}
	if check(initial) {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case data, ok := <-ch:
			if !ok || check(data) {
				return
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": err.Error()}})
}

func (s *Server) action(fn func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *Server) addVless(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("не удалось разобрать запрос"))
		return
	}
	if err := s.o.AddVless(req.URL); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("не удалось разобрать запрос"))
		return
	}
	if err := s.o.SetAutostart(req.Enabled); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) deleteVless(w http.ResponseWriter, r *http.Request) {
	if err := s.o.DeleteVless(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) moveVless(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir int `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("не удалось разобрать запрос"))
		return
	}
	if err := s.o.MoveVless(r.PathValue("id"), req.Dir); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, errors.New("поток событий не поддерживается"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	ch, initial := s.o.Subscribe()
	defer s.o.Unsubscribe(ch)
	fmt.Fprintf(w, "event: state\ndata: %s\n\n", initial)
	flusher.Flush()
	keep := time.NewTicker(15 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data := <-ch:
			fmt.Fprintf(w, "event: state\ndata: %s\n\n", data)
			flusher.Flush()
		case <-keep.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(hostport, "[]")
}

func sameHost(origin, host string) bool {
	if origin == "" || host == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}
	return strings.EqualFold(u.Hostname(), hostOnly(host))
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		own := sameHost(origin, r.Host)
		if origin != "" && !own {
			writeErr(w, http.StatusForbidden, errors.New("запрос с чужого узла запрещён"))
			return
		}
		if origin == "" {
			switch r.Header.Get("Sec-Fetch-Site") {
			case "cross-site", "same-site":
				writeErr(w, http.StatusForbidden, errors.New("межсайтовый запрос запрещён"))
				return
			}
		}
		if own {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if !own {
				writeErr(w, http.StatusForbidden, errors.New("предзапрос с чужого узла запрещён"))
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}
