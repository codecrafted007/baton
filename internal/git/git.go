// Package git is a thin wrapper over the `git` command-line tool. baton does
// not link a git library (go-git) at v1 — it only needs a handful of plumbing
// commands, and shelling out keeps the dependency surface at zero.
//
// All git access in baton goes through this package. Do not call
// exec.Command("git", ...) elsewhere.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ErrNotARepo is returned by Open when workdir is not inside a git work tree.
var ErrNotARepo = errors.New("not a git repository")

// Repo is a handle to a git repository rooted at Root. All operations run with
// git's working directory set to Root.
type Repo struct {
	Root string

	// run executes a git subcommand and returns its stdout. It is a field so
	// tests can inject canned responses without invoking real git.
	run func(args ...string) (string, error)
}

// Open locates the repository containing workdir and returns a handle to it.
// It returns ErrNotARepo if workdir is not inside a git work tree.
func Open(workdir string) (*Repo, error) {
	out, err := runGit(workdir, "rev-parse", "--show-toplevel")
	if err != nil {
		// git exits non-zero with a recognizable message outside a work tree.
		return nil, ErrNotARepo
	}
	root := strings.TrimSpace(out)
	return &Repo{
		Root: root,
		run: func(args ...string) (string, error) {
			return runGit(root, args...)
		},
	}, nil
}

// Diff returns the unified diff for rangeSpec. rangeSpec is typically a
// revision range like "HEAD~1..HEAD" or a flag like "--staged"; an empty
// rangeSpec diffs the working tree against HEAD. The patch is returned
// verbatim (not trimmed) so byte offsets and trailing context are preserved.
func (r *Repo) Diff(rangeSpec string) (string, error) {
	args := []string{"diff"}
	if rangeSpec != "" {
		args = append(args, rangeSpec)
	}
	return r.run(args...)
}

// ListFiles returns the repository-relative paths of tracked files, optionally
// restricted to the given pathspecs (paths or globs). NUL-delimited output is
// parsed so filenames containing spaces or newlines are handled correctly.
func (r *Repo) ListFiles(paths ...string) ([]string, error) {
	out, err := r.run(append([]string{"ls-files", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	out = strings.Trim(out, "\x00")
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\x00"), nil
}

// LastCommitMessage returns the full message of the most recent commit.
func (r *Repo) LastCommitMessage() (string, error) {
	out, err := r.run("log", "-1", "--pretty=%B")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

// ShortHash returns the abbreviated object name for ref (e.g. "HEAD").
func (r *Repo) ShortHash(ref string) (string, error) {
	out, err := r.run("rev-parse", "--short", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// IsClean reports whether the work tree has no uncommitted changes.
func (r *Repo) IsClean() (bool, error) {
	out, err := r.run("status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "", nil
}

// runGit invokes git with its working directory set to dir and returns stdout.
// On failure the error includes git's stderr so callers can surface a useful
// message. A short timeout guards against a hung git process.
func runGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	full := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return stdout.String(), nil
}
