package orchestrator

import "testing"

func TestParseOSRelease(t *testing.T) {
	cases := map[string]string{
		"PRETTY_NAME=\"OpenWrt 24.10.8\"\nNAME=\"OpenWrt\"\nVERSION_ID=\"24.10.8\"\n": "OpenWrt 24.10.8",
		"NAME=\"OpenWrt\"\nVERSION_ID=\"24.10.8\"\n":                                 "OpenWrt 24.10.8",
		"NAME=OpenWrt\n":                                                          "OpenWrt",
		"# comment\nbroken line\n":                                                "",
	}
	for in, want := range cases {
		if got := parseOSRelease(in); got != want {
			t.Fatalf("parseOSRelease(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseHostResourceMetrics(t *testing.T) {
	if got := parseLoad1("0.42 0.31 0.22 1/123 456\n"); got != 0.42 {
		t.Fatalf("parseLoad1 = %v, want 0.42", got)
	}
	if got := parseLoad1(""); got != 0 {
		t.Fatalf("parseLoad1(empty) = %v, want 0", got)
	}
	mem := "MemTotal:       1000000 kB\nMemFree:          20000 kB\nMemAvailable:    345678 kB\n"
	if got := parseMemAvailableKB(mem); got != 345678 {
		t.Fatalf("parseMemAvailableKB = %d, want 345678", got)
	}
	if got := parseMemAvailableKB("MemTotal: 100 kB\n"); got != 0 {
		t.Fatalf("parseMemAvailableKB without MemAvailable = %d, want 0", got)
	}
}

func TestResourceSampleFields(t *testing.T) {
	f := resourceSampleFields(7, 2, 3, 1)
	if f["pool_count"] != 7 || f["own_ifaces"] != 2 || f["own_rules"] != 3 || f["own_procs"] != 1 {
		t.Fatalf("unexpected resource sample counts: %v", f)
	}
	for _, k := range []string{"load1", "mem_available_kb"} {
		if _, ok := f[k]; !ok {
			t.Fatalf("resource sample missing %s: %v", k, f)
		}
	}
}

func TestHostInfoFieldsHaveRequiredKeys(t *testing.T) {
	f := hostInfoFields()
	for _, k := range []string{"kernel", "openwrt"} {
		if _, ok := f[k]; !ok {
			t.Fatalf("host info missing key %s: %v", k, f)
		}
	}
}
