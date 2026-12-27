package wprobe

import (
	"context"
	"testing"
	"time"
)

func TestUnusableTargetsReportTargetUnavailable(t *testing.T) {
	res := CheckTargets(context.Background(), 0x51a, []string{"://bad", "not a url", "ftp://example.com/x"}, time.Second, time.Second)
	if res.OK {
		t.Fatalf("invalid targets must not be OK")
	}
	if res.Reason != "target_unavailable" {
		t.Fatalf("expected target_unavailable, got %q", res.Reason)
	}
	if CheckTargets(context.Background(), 0x51a, nil, time.Second, time.Second).Reason != "target_unavailable" {
		t.Fatalf("empty target list must be target_unavailable")
	}
}
