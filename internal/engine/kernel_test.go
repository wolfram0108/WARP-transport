package engine

import "testing"

func TestSlotParams(t *testing.T) {
	iface, table, mark, pref, err := slotParams("b")
	if err != nil || iface != "warpk-b" || table != "5182" || mark != "0x51b" || pref != "121" {
		t.Fatalf("unexpected b params: %s %s %s %s %v", iface, table, mark, pref, err)
	}
	if _, _, _, _, err := slotParams("c"); err == nil {
		t.Fatal("expected error for unknown slot")
	}
}

func TestHasSlotRule(t *testing.T) {
	out := "0:\tfrom all lookup local\n120:\tfrom all fwmark 0x51a lookup 5181\n121:\tfrom all fwmark 0x51b lookup 5182\n"
	if !hasSlotRule(out, markA, tableA) || !hasSlotRule(out, markB, tableB) {
		t.Fatal("expected both rules to be detected")
	}
	if hasSlotRule("120:\tfrom all fwmark 0x51a lookup 5181\n", markB, tableB) {
		t.Fatal("missing rule was reported present")
	}
}

func TestHasSlotRoute(t *testing.T) {
	guardOnly := "unreachable default metric 1000\n"
	if hasSlotRoute(guardOnly, "warpk-b") {
		t.Fatal("guard alone must not count as a working route")
	}
	ready := "unreachable default metric 1000\ndefault dev warpk-b scope link src 172.16.0.2 metric 100\n"
	if !hasSlotRoute(ready, "warpk-b") {
		t.Fatal("working route was not detected")
	}
	if hasSlotRoute(ready, "warpk-a") {
		t.Fatal("route for another interface was reported ready")
	}
}
