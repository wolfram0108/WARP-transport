package engine

import (
	"testing"
	"time"
)

func TestParseAvailabilityLine(t *testing.T) {
	at, slot, ok, delay, valid := parseAvailabilityLine("2026-12-18T02:03:04Z role=primary slot=a ok=1 delay_ms=358")
	if !valid || slot != "a" || !ok || delay != 358 || !at.Equal(time.Date(2026, 12, 18, 2, 3, 4, 0, time.UTC)) {
		t.Fatalf("parsed = %v %q %v %d %v", at, slot, ok, delay, valid)
	}
	_, _, ok, _, valid = parseAvailabilityLine("2026-12-18T02:03:04Z role=reserve slot=b ok=0 delay_ms=0")
	if !valid || ok {
		t.Fatalf("failed probe parsed wrong: ok=%v valid=%v", ok, valid)
	}
	if _, _, _, _, valid := parseAvailabilityLine("garbage"); valid {
		t.Fatal("garbage line must be rejected")
	}
}
