package main

import "testing"

func TestResolveLogLevel(t *testing.T) {
	tests := []struct {
		name        string
		configLevel string
		verbose     bool
		debug       bool
		want        string
	}{
		{"default", "", false, false, "warn"},
		{"config base applied", "info", false, false, "info"},
		{"config debug applied", "debug", false, false, "debug"},
		{"verbose overrides config", "warn", true, false, "info"},
		{"debug overrides config", "info", false, true, "debug"},
		{"debug beats verbose", "warn", true, true, "debug"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveLogLevel(tt.configLevel, tt.verbose, tt.debug); got != tt.want {
				t.Errorf("resolveLogLevel(%q, %v, %v) = %q, want %q",
					tt.configLevel, tt.verbose, tt.debug, got, tt.want)
			}
		})
	}
}
