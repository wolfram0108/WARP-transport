package recorder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func readEvents(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("invalid json line %q: %v", line, err)
		}
		out = append(out, ev)
	}
	return out
}

func TestRecorderStartStopMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.ndjson")
	r, err := Open(Options{Path: path, MaxBytes: 1 << 20, Keep: 2, RingSize: 8, Instance: "inst-1"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop("test-cleanup")
	r.Start(map[string]any{"version": "1.4", "kernel": "test-kernel", "openwrt": "OpenWrt test"})
	r.Write("w_check", map[string]any{"slot": "a", "ok": true})
	r.Stop("shutdown")

	evs := readEvents(t, path)
	if len(evs) != 3 {
		t.Fatalf("expected start + one write + stop = 3 events, got %d: %v", len(evs), evs)
	}
	for i, ev := range evs {
		if ev["kind"] == "" || ev["ts"] == "" || ev["instance_id"] != "inst-1" {
			t.Fatalf("event %d missing mandatory fields: %v", i, ev)
		}
		if seq, _ := ev["seq"].(float64); int(seq) != i+1 {
			t.Fatalf("event %d seq = %v, want %d", i, ev["seq"], i+1)
		}
		if _, ok := ev["mono_ms"]; !ok {
			t.Fatalf("event %d without mono_ms", i)
		}
	}
	if evs[0]["kind"] != "journal_start" || evs[0]["kernel"] != "test-kernel" {
		t.Fatalf("first record must be journal_start with host info, got %v", evs[0])
	}
	last := evs[len(evs)-1]
	if last["kind"] != "journal_stop" {
		t.Fatalf("last record must be journal_stop, got %v", last["kind"])
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if perm := st.Mode().Perm(); perm&0o077 != 0 {
			t.Fatalf("journal must not be group/world accessible, mode=%o", perm)
		}
	}
	// After Stop writes are counted as failed, never panic.
	before := r.Failed()
	r.Write("late", map[string]any{})
	if r.Failed() != before+1 {
		t.Fatalf("write after Stop must increment failed counter")
	}
}

func TestRecorderRotatesBySizeAndRingLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.ndjson")
	r, err := Open(Options{Path: path, MaxBytes: 200, Keep: 2, RingSize: 3, Instance: "inst-2"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop("test-cleanup")
	for i := 0; i < 10; i++ {
		r.Write("pool_changed", map[string]any{"i": i, "reason": "test payload padding 0123456789"})
	}
	ring := r.SeekRing()
	if len(ring) != 3 {
		t.Fatalf("ring must be bounded to 3, got %d", len(ring))
	}
	if ring[2]["i"].(int) != 9 {
		t.Fatalf("ring must keep newest events, got %v", ring[2])
	}
	for _, suffix := range []string{".1", ".2"} {
		if _, err := os.Stat(path + suffix); err != nil {
			t.Fatalf("rotated archive %s missing: %v", suffix, err)
		}
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("keep=2 must not leave a .3 archive")
	}
	active := readEvents(t, path)
	if len(active) == 0 || active[len(active)-1]["i"].(float64) != 9 {
		t.Fatalf("newest event must be in the active journal, got %v", active)
	}
}

func TestRecorderSetLimitsAppliesToNextWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.ndjson")
	r, err := Open(Options{Path: path, MaxBytes: 1 << 20, Keep: 3, RingSize: 4, Instance: "inst-3", Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop("test-cleanup")
	r.Write("error", map[string]any{"class": "first"})
	r.SetLimits(120, 1)
	for i := 0; i < 5; i++ {
		r.Write("error", map[string]any{"class": "after-limit", "i": i})
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("lowered limit must rotate on next write: %v", err)
	}
	if _, err := os.Stat(path + ".2"); !os.IsNotExist(err) {
		t.Fatalf("keep=1 must not leave .2 archive")
	}
}
