package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRun returns a run closure that records the args it was called with and
// returns the given output/err.
func fakeRun(out string, err error, gotArgs *[]string) func(...string) (string, error) {
	return func(args ...string) (string, error) {
		*gotArgs = append([]string{}, args...)
		return out, err
	}
}

func TestDiff(t *testing.T) {
	tests := []struct {
		name      string
		rangeSpec string
		wantArgs  []string
	}{
		{"range", "HEAD~1..HEAD", []string{"diff", "HEAD~1..HEAD"}},
		{"staged flag", "--staged", []string{"diff", "--staged"}},
		{"empty", "", []string{"diff"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			r := &Repo{Root: "/repo", run: fakeRun("patch-body\n", nil, &got)}
			out, err := r.Diff(tt.rangeSpec)
			if err != nil {
				t.Fatalf("Diff: unexpected error: %v", err)
			}
			if out != "patch-body\n" {
				t.Errorf("Diff output = %q, want verbatim %q", out, "patch-body\n")
			}
			if strings.Join(got, " ") != strings.Join(tt.wantArgs, " ") {
				t.Errorf("git args = %v, want %v", got, tt.wantArgs)
			}
		})
	}
}

func TestLastCommitMessage(t *testing.T) {
	var got []string
	r := &Repo{Root: "/repo", run: fakeRun("Add rate limiter\n\nBody line.\n\n", nil, &got)}
	msg, err := r.LastCommitMessage()
	if err != nil {
		t.Fatalf("LastCommitMessage: %v", err)
	}
	if want := "Add rate limiter\n\nBody line."; msg != want {
		t.Errorf("message = %q, want trailing newlines trimmed %q", msg, want)
	}
	if strings.Join(got, " ") != "log -1 --pretty=%B" {
		t.Errorf("git args = %v", got)
	}
}

func TestShortHash(t *testing.T) {
	var got []string
	r := &Repo{Root: "/repo", run: fakeRun("abc1234\n", nil, &got)}
	h, err := r.ShortHash("HEAD")
	if err != nil {
		t.Fatalf("ShortHash: %v", err)
	}
	if h != "abc1234" {
		t.Errorf("hash = %q, want trimmed %q", h, "abc1234")
	}
	if strings.Join(got, " ") != "rev-parse --short HEAD" {
		t.Errorf("git args = %v", got)
	}
}

func TestIsClean(t *testing.T) {
	tests := []struct {
		name      string
		porcelain string
		want      bool
	}{
		{"clean", "", true},
		{"clean with whitespace", "  \n", true},
		{"dirty", " M internal/git/git.go\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			r := &Repo{Root: "/repo", run: fakeRun(tt.porcelain, nil, &got)}
			clean, err := r.IsClean()
			if err != nil {
				t.Fatalf("IsClean: %v", err)
			}
			if clean != tt.want {
				t.Errorf("IsClean = %v, want %v", clean, tt.want)
			}
			if strings.Join(got, " ") != "status --porcelain" {
				t.Errorf("git args = %v", got)
			}
		})
	}
}

// TestOpenRealRepo exercises the un-faked Open/runGit path against a real
// throwaway repository, covering the one place baton actually shells out.
func TestOpenRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()

	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		// Make commits deterministic and independent of the host's git config.
		cmd.Env = append(cmd.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "Initial commit\n\nWith a body.")

	repo, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// On macOS TempDir may live under /private symlink; just require non-empty.
	if repo.Root == "" {
		t.Error("Root is empty")
	}

	if msg, err := repo.LastCommitMessage(); err != nil || msg != "Initial commit\n\nWith a body." {
		t.Errorf("LastCommitMessage = %q, err = %v", msg, err)
	}
	if h, err := repo.ShortHash("HEAD"); err != nil || h == "" {
		t.Errorf("ShortHash = %q, err = %v", h, err)
	}
	if clean, err := repo.IsClean(); err != nil || !clean {
		t.Errorf("IsClean = %v, err = %v; want clean", clean, err)
	}

	// Dirty the tree and confirm IsClean flips.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if clean, err := repo.IsClean(); err != nil || clean {
		t.Errorf("IsClean after edit = %v, err = %v; want dirty", clean, err)
	}
}

func TestListFiles(t *testing.T) {
	var got []string
	// git ls-files -z emits NUL-delimited paths with a trailing NUL.
	r := &Repo{Root: "/repo", run: fakeRun("a.go\x00dir/b.go\x00", nil, &got)}
	files, err := r.ListFiles("dir")
	if err != nil {
		t.Fatalf("ListFiles: %v", err)
	}
	if strings.Join(files, ",") != "a.go,dir/b.go" {
		t.Errorf("files = %v, want [a.go dir/b.go]", files)
	}
	if strings.Join(got, " ") != "ls-files -z -- dir" {
		t.Errorf("git args = %v", got)
	}

	// Empty output yields no files, not a single empty entry.
	empty := &Repo{Root: "/repo", run: fakeRun("", nil, &got)}
	if files, _ := empty.ListFiles(); len(files) != 0 {
		t.Errorf("empty ls-files = %v, want none", files)
	}
}

func TestOpenNotARepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	if _, err := Open(t.TempDir()); !errors.Is(err, ErrNotARepo) {
		t.Errorf("Open(non-repo) error = %v, want ErrNotARepo", err)
	}
}

func TestErrorPropagation(t *testing.T) {
	sentinel := errors.New("boom")
	var got []string
	r := &Repo{Root: "/repo", run: fakeRun("", sentinel, &got)}

	if _, err := r.Diff("HEAD"); !errors.Is(err, sentinel) {
		t.Errorf("Diff error = %v, want wrapped sentinel", err)
	}
	if _, err := r.LastCommitMessage(); !errors.Is(err, sentinel) {
		t.Errorf("LastCommitMessage error = %v, want wrapped sentinel", err)
	}
	if _, err := r.ShortHash("HEAD"); !errors.Is(err, sentinel) {
		t.Errorf("ShortHash error = %v, want wrapped sentinel", err)
	}
	if _, err := r.IsClean(); !errors.Is(err, sentinel) {
		t.Errorf("IsClean error = %v, want wrapped sentinel", err)
	}
}
