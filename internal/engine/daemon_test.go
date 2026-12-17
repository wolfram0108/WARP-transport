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
