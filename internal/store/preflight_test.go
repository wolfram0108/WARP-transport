package store

import "testing"

func TestPreflightManifestDrivesProvisionURL(t *testing.T) {
	entries := PreflightEntries()
	if len(entries) == 0 {
		t.Fatal("preflight manifest is empty")
	}
	var control PreflightDependency
	for _, e := range entries {
		if e.Name == "cloudflare_control" {
			control = e
			break
		}
	}
	if control.Type != "https" || control.Target == "" || control.Condition != "profiles_missing" || control.Timeout <= 0 || control.Attempts <= 0 {
		t.Fatalf("invalid cloudflare control dependency: %#v", control)
	}
	if got := DefaultSettings().ProvisionURL; got != control.Target {
		t.Fatalf("ProvisionURL = %q, want manifest target %q", got, control.Target)
	}
}
