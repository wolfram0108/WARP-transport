package main

import "testing"

func TestParseMode(t *testing.T) {
	for _, args := range [][]string{{}, {"run"}, {"version"}} {
		if _, err := parseMode(args); err != nil {
			t.Fatalf("parseMode(%v): %v", args, err)
		}
	}
	for _, args := range [][]string{{"--help"}, {"run", "extra"}, {"unknown"}} {
		if _, err := parseMode(args); err == nil {
			t.Fatalf("parseMode(%v) unexpectedly succeeded", args)
		}
	}
}
