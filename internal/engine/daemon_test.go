package engine

import (
	"testing"
	"time"

	"warp-transport/internal/model"
)

func TestResetTelemetryClearsCachedSlotMetrics(t *testing.T) {
	d := &Daemon{
		enabled: true,
		probeAt: "2026-12-17T18:00:00Z",
		slotOK:  map[string]bool{"a": true},
		state: &model.State{
			Primary: "a",
			Slots:   map[string]model.SlotState{"a": {Endpoint: "192.0.2.1:1701"}},
		},
		channels: map[string]model.ChannelResult{
			"192.0.2.1:1701": {
				Endpoint:  "192.0.2.1:1701",
				OK:        true,
				LatencyMS: 500,
				SpeedMbps: 25,
				Checked:   "2026-12-17T18:00:00Z",
			},
		},
		telemetryTried: map[string]time.Time{"192.0.2.1:1701": time.Now()},
	}
	d.resetTelemetryLocked()
	ci := d.channelInfoLocked("a")
	if ci.LatencyMS != nil || ci.SpeedMbps != nil || ci.Checked != "" {
		t.Fatalf("stale cached metrics leaked into slot: %+v", ci)
	}
	if len(d.channels) != 0 || len(d.telemetryTried) != 0 {
		t.Fatalf("telemetry cache was not cleared: %v %v", d.channels, d.telemetryTried)
	}
}

func TestUpdateChannelLatencyPreservesSpeed(t *testing.T) {
	d := &Daemon{
		probeAt: "2026-12-18T02:03:04Z",
		state: &model.State{
			Primary: "a",
			Slots:   map[string]model.SlotState{"a": {Endpoint: "192.0.2.1:1701"}},
		},
		channels: map[string]model.ChannelResult{
			"192.0.2.1:1701": {
				Endpoint:  "192.0.2.1:1701",
				OK:        true,
				LatencyMS: 900,
				SpeedMbps: 37.5,
				Checked:   "2026-12-18T02:00:00Z",
			},
		},
	}
	d.updateChannelLatencyLocked("a", 358)
	r := d.channels["192.0.2.1:1701"]
	if r.LatencyMS != 358 || r.SpeedMbps != 37.5 || r.Checked != d.probeAt || !r.OK {
		t.Fatalf("latency update did not preserve speed telemetry: %+v", r)
	}
}

func TestAvailabilityLineFormat(t *testing.T) {
	at := time.Date(2026, 12, 18, 2, 3, 4, 0, time.UTC)
	line := formatAvailabilityLine(at, "primary", "a", true, 358)
	want := "2026-12-18T02:03:04Z role=primary slot=a ok=1 delay_ms=358\n"
	if line != want {
		t.Fatalf("availability line = %q, want %q", line, want)
	}
	if len(line) != 59 {
		t.Fatalf("availability line length = %d, want 59", len(line))
	}
}

func TestSlotProbePrefersActiveExit(t *testing.T) {
	d := &Daemon{
		activeID: "b",
		state: &model.State{
			Primary: "a",
			Vless:   []model.VLESSEntry{{ID: "a"}, {ID: "b"}},
		},
	}
	results := map[string]map[string]vlessProbe{
		"a": {"a": {OK: true, DelayMS: 400}, "b": {OK: true, DelayMS: 250}},
	}
	ok, delay := d.slotProbeLocked(results, "a")
	if !ok || delay != 250 {
		t.Fatalf("active exit probe = %v %d, want true 250", ok, delay)
	}
}
