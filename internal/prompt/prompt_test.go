package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadKnown(t *testing.T) {
	tmpl, err := Load("reviewer/v1")
	if err != nil {
		t.Fatalf("Load(reviewer/v1): %v", err)
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, map[string]string{"Diff": "x"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(buf.String(), "VERDICT") {
		t.Errorf("reviewer template did not render expected content:\n%s", buf.String())
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load("reviewer/v999"); err == nil {
		t.Error("Load(missing) = nil error, want error")
	}
}

func TestLoadOverrideWins(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "reviewer", "v1.md")
	if err := os.MkdirAll(filepath.Dir(custom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(custom, []byte("CUSTOM TEMPLATE {{.Diff}}"), 0o644); err != nil {
		t.Fatal(err)
	}

	tmpl, err := Load("reviewer/v1", dir)
	if err != nil {
		t.Fatalf("Load with override: %v", err)
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, map[string]string{"Diff": "D"}); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "CUSTOM TEMPLATE D" {
		t.Errorf("override not used, got %q", got)
	}
}

func TestLoadFallsBackToEmbedded(t *testing.T) {
	// An override dir that lacks the file must fall back to the embedded copy.
	tmpl, err := Load("reviewer/v1", t.TempDir())
	if err != nil {
		t.Fatalf("Load fallback: %v", err)
	}
	var buf strings.Builder
	_ = tmpl.Execute(&buf, map[string]string{})
	if !strings.Contains(buf.String(), "VERDICT") {
		t.Error("expected embedded reviewer template when override absent")
	}
}

func TestLoadOverrideIgnoresTraversal(t *testing.T) {
	// A version containing ".." must not be honored as an override path.
	if src := findOverride("../../etc/passwd.md", []string{t.TempDir()}); src != "" {
		t.Errorf("findOverride should reject traversal, got %q", src)
	}
}
