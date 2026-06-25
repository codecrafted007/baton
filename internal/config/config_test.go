package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.DefaultReviewer != "codex" {
		t.Errorf("DefaultReviewer = %q, want codex", d.DefaultReviewer)
	}
	if _, ok := d.Backends["claude"]; !ok {
		t.Error("default backends should include claude")
	}
	if d.Review.MaxDiffBytes != 50_000 {
		t.Errorf("MaxDiffBytes = %d, want 50000", d.Review.MaxDiffBytes)
	}
}

func TestApplyFileMissingIsNoError(t *testing.T) {
	cfg := Defaults()
	if err := applyFile(&cfg, filepath.Join(t.TempDir(), "absent.yaml")); err != nil {
		t.Errorf("missing file should be a no-op, got %v", err)
	}
	if cfg.DefaultReviewer != "codex" {
		t.Error("missing file must not mutate config")
	}
}

func TestApplyFileMalformedIsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(path, []byte("default_reviewer: [unterminated"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	if err := applyFile(&cfg, path); err == nil {
		t.Error("malformed YAML should be an error")
	}
}

func TestApplyFilePreservesUntouchedFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proj.yaml")
	// Only override the reviewer; backends and review settings should remain.
	if err := os.WriteFile(path, []byte("default_reviewer: claude\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	if err := applyFile(&cfg, path); err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultReviewer != "claude" {
		t.Errorf("DefaultReviewer = %q, want claude (overridden)", cfg.DefaultReviewer)
	}
	if cfg.Review.MaxDiffBytes != 50_000 {
		t.Errorf("untouched MaxDiffBytes lost: %d", cfg.Review.MaxDiffBytes)
	}
	if _, ok := cfg.Backends["codex"]; !ok {
		t.Error("untouched default backend codex lost")
	}
}

func TestLoadLayersProjectOverUser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeYAML(t, filepath.Join(home, ".baton", "config.yaml"),
		"default_reviewer: claude\nlogging:\n  level: info\n")

	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeYAML(t, filepath.Join(repo, ".baton", "config.yaml"),
		"default_reviewer: codex\n")

	cfg, err := Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// Project overrides the reviewer...
	if cfg.DefaultReviewer != "codex" {
		t.Errorf("DefaultReviewer = %q, want codex (project wins)", cfg.DefaultReviewer)
	}
	// ...but the user-layer logging level survives where project is silent.
	if cfg.Logging.Level != "info" {
		t.Errorf("Logging.Level = %q, want info (from user layer)", cfg.Logging.Level)
	}
}

func TestLoadNormalizesBackendBin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// A partial backend override that omits bin should still get a usable bin.
	writeYAML(t, filepath.Join(home, ".baton", "config.yaml"),
		"backends:\n  gemini:\n    flags: [\"chat\"]\n")

	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Backends["gemini"].Bin; got != "gemini" {
		t.Errorf("gemini bin = %q, want defaulted to name", got)
	}
}

func TestValidate(t *testing.T) {
	bad := Defaults()
	bad.Logging.Level = "loud"
	if err := bad.validate(); err == nil {
		t.Error("invalid logging level should fail validation")
	}

	badTimeout := Defaults()
	badTimeout.Review.Timeout = "soon"
	if err := badTimeout.validate(); err == nil {
		t.Error("invalid timeout should fail validation")
	}
}

func TestReviewTimeout(t *testing.T) {
	c := Defaults()
	if d, err := c.ReviewTimeout(); err != nil || d != 5*time.Minute {
		t.Errorf("ReviewTimeout = %v, %v; want 5m", d, err)
	}
	c.Review.Timeout = ""
	if d, err := c.ReviewTimeout(); err != nil || d != 0 {
		t.Errorf("blank timeout = %v, %v; want 0", d, err)
	}
}

func TestFindRepoRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findRepoRoot(nested); got != root {
		t.Errorf("findRepoRoot(%q) = %q, want %q", nested, got, root)
	}
	if got := findRepoRoot(t.TempDir()); got != "" {
		t.Errorf("findRepoRoot(non-repo) = %q, want empty", got)
	}
}

func writeYAML(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
