package engine

import (
	"math"
	"testing"
	"time"
)

func TestSpeedMetricsUsesBitsPerSecond(t *testing.T) {
	bytesPerSec, mbps := speedMetrics(1024*1024, time.Second)
	if math.Abs(bytesPerSec-1048576) > 0.001 {
		t.Fatalf("bytes/s = %v, want 1048576", bytesPerSec)
	}
	if math.Abs(mbps-8.388608) > 0.0001 {
		t.Fatalf("Mbps = %v, want 8.388608", mbps)
	}
}

func TestSpeedMetricsZeroDurationIsFinite(t *testing.T) {
	_, mbps := speedMetrics(1024, 0)
	if math.IsInf(mbps, 0) || math.IsNaN(mbps) {
		t.Fatalf("Mbps must stay finite: %v", mbps)
	}
}
