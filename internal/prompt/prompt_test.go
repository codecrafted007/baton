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

func TestFindOverrideRejectsSymlink(t *testing.T) {
	// An override planted as a symlink (e.g. by a malicious checked-out repo)
	// must be ignored, so it cannot redirect the read to arbitrary secrets.
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	if err := os.WriteFile(secret, []byte("ssh-private-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "reviewer", "v1.md")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	if src := findOverride("reviewer/v1.md", []string{dir}); src != "" {
		t.Errorf("findOverride accepted a symlink at %q; want it rejected", src)
	}

	if t.Failed() {
		return
	}

	checkLeak(t, dir)
}

// TestFindOverrideRejectsSymlinkedDir covers a symlinked *intermediate*
// directory (reviewer -> outside), which an os.Lstat-on-leaf-only check would
// miss because path resolution follows the directory symlink first.
func TestFindOverrideRejectsSymlinkedDir(t *testing.T) {
	root := t.TempDir()    // the trusted override dir
	outside := t.TempDir() // attacker-controlled target outside it
	if err := os.WriteFile(filepath.Join(outside, "v1.md"), []byte("ssh-private-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	// root/reviewer -> outside (a real regular file lives at the leaf).
	if err := os.Symlink(outside, filepath.Join(root, "reviewer")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	if src := findOverride("reviewer/v1.md", []string{root}); src != "" {
		t.Errorf("findOverride followed a symlinked intermediate dir to %q; want rejected", src)
	}

	tmpl, err := Load("reviewer/v1", root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var buf strings.Builder
	_ = tmpl.Execute(&buf, map[string]string{})
	if strings.Contains(buf.String(), "ssh-private-key") {
		t.Error("Load followed the symlinked dir and leaked the secret")
	}
}

// checkLeak asserts that loading with override dir falls back to the embedded
// reviewer template (containing VERDICT) rather than leaking a planted secret.
func checkLeak(t *testing.T, dir string) {
	t.Helper()
	tmpl, err := Load("reviewer/v1", dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var buf strings.Builder
	_ = tmpl.Execute(&buf, map[string]string{})
	if strings.Contains(buf.String(), "ssh-private-key") {
		t.Error("Load followed the symlink and leaked the secret")
	}
	if !strings.Contains(buf.String(), "VERDICT") {
		t.Error("expected fallback to embedded reviewer template")
	}
}
