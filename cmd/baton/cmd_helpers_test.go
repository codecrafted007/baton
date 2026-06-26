package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "20260626-120000-codex.md")

	// Nothing there yet -> unchanged.
	if got := uniquePath(p); got != p {
		t.Errorf("uniquePath(fresh) = %q, want %q", got, p)
	}

	// Create it, then expect a "-2" suffix before the extension.
	mustWrite(t, p, "first")
	got := uniquePath(p)
	want := filepath.Join(dir, "20260626-120000-codex-2.md")
	if got != want {
		t.Errorf("uniquePath(existing) = %q, want %q", got, want)
	}

	// Create the -2 as well, expect -3.
	mustWrite(t, want, "second")
	if got := uniquePath(p); got != filepath.Join(dir, "20260626-120000-codex-3.md") {
		t.Errorf("uniquePath(two existing) = %q, want -3 suffix", got)
	}
}

func TestStarterConfigEscapesReviewer(t *testing.T) {
	// A reviewer value with YAML-special characters must round-trip safely.
	tricky := "weird: value #x"
	out := starterConfig(tricky)

	var parsed struct {
		DefaultReviewer string `yaml:"default_reviewer"`
	}
	if err := yaml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("starter config is not valid YAML: %v\n%s", err, out)
	}
	if parsed.DefaultReviewer != tricky {
		t.Errorf("default_reviewer round-trip = %q, want %q\n%s", parsed.DefaultReviewer, tricky, out)
	}
}

func TestStarterConfigPlainReviewer(t *testing.T) {
	out := starterConfig("codex")
	if !strings.Contains(out, "default_reviewer: codex") {
		t.Errorf("plain reviewer should be unquoted:\n%s", out)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
