//go:build testbackend

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReviewEndToEnd drives the real `review` command against a fixture repo,
// backed by the build-tagged fake backend. Run with:
//
//	go test -tags testbackend ./cmd/baton/
func TestReviewEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	// Isolate from any real ~/.baton config so the test is hermetic.
	t.Setenv("HOME", t.TempDir())
	repo := newFixtureRepo(t)
	chdir(t, repo)

	var stdout bytes.Buffer
	root := newRootCmd()
	root.SetOut(&stdout)
	root.SetErr(&stdout)
	root.SetArgs([]string{"review", "--reviewer", "fake", "--stdout"})

	if err := root.Execute(); err != nil {
		t.Fatalf("review failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "Verdict: approve") {
		t.Errorf("stdout missing verdict line:\n%s", out)
	}

	// The artifact should exist with frontmatter and the fake's body.
	matches, _ := filepath.Glob(filepath.Join(repo, ".baton", "reviews", "*-fake.md"))
	if len(matches) != 1 {
		t.Fatalf("expected exactly one review artifact, found %v", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	art := string(data)
	for _, want := range []string{
		"backend: fake",
		"prompt_version: reviewer/v1",
		"# Review by fake",
		"VERDICT: approve",
	} {
		if !strings.Contains(art, want) {
			t.Errorf("artifact missing %q:\n%s", want, art)
		}
	}
}

func newFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(cmd.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q")
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	run("add", "-A")
	run("commit", "-q", "-m", "Initial commit")
	// A second commit so HEAD~1..HEAD produces a diff.
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() { println(\"hi\") }\n")
	run("add", "-A")
	run("commit", "-q", "-m", "Add greeting")
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
}
