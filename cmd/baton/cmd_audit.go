package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/codecrafted007/baton/internal/artifact"
	"github.com/codecrafted007/baton/internal/backend"
	"github.com/codecrafted007/baton/internal/config"
	"github.com/codecrafted007/baton/internal/git"
	"github.com/codecrafted007/baton/internal/role"
	"github.com/codecrafted007/baton/internal/version"
)

// auditWarnBytes is the default total-content threshold above which audit warns
// the prompt may be too large. Unlike a diff, a full-code review is expected to
// be sizeable, so the default is higher than review's max_diff_bytes.
const auditWarnBytes = 200_000

type auditFlags struct {
	reviewer      string
	model         string
	promptVersion string
	output        string
	stdout        bool
	noSave        bool
	timeout       time.Duration
	maxBytes      int
}

func newAuditCmd() *cobra.Command {
	var f auditFlags

	cmd := &cobra.Command{
		Use:   "audit [PATH...]",
		Short: "Review whole files (not a diff) with another LLM CLI",
		Long: "Send the contents of tracked files to a backend LLM CLI for a full-code\n" +
			"review. With no PATH, all tracked text files are included; pass paths or\n" +
			"globs to narrow. Large inputs are warned about, never truncated.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAudit(cmd, f, args)
		},
	}

	cmd.Flags().StringVarP(&f.reviewer, "reviewer", "r", "", "backend to review with (e.g. claude, codex)")
	cmd.Flags().StringVar(&f.model, "model", "", "model override passed to the backend")
	cmd.Flags().StringVar(&f.promptVersion, "prompt-version", "", "override the auditor prompt version")
	cmd.Flags().StringVar(&f.output, "output", "", "artifact output path (default .baton/reviews/audit-<hash>-<backend>.md)")
	cmd.Flags().BoolVar(&f.stdout, "stdout", false, "also print the review body to stdout")
	cmd.Flags().BoolVar(&f.noSave, "no-save", false, "do not write an artifact file (implies --stdout)")
	cmd.Flags().DurationVar(&f.timeout, "timeout", 0, "backend execution timeout (default: review.timeout or 5m)")
	cmd.Flags().IntVar(&f.maxBytes, "max-bytes", auditWarnBytes, "warn when total content exceeds this many bytes")

	return cmd
}

func runAudit(cmd *cobra.Command, f auditFlags, paths []string) error {
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	cfg, err := config.Load(wd)
	if err != nil {
		return fail(1, "fix the offending .baton/config.yaml", err)
	}

	reviewer := f.reviewer
	if reviewer == "" {
		reviewer = cfg.DefaultReviewer
	}
	if reviewer == "" {
		return fail(1, "pass --reviewer or set default_reviewer in config",
			errors.New("no reviewer backend specified"))
	}

	repo, err := git.Open(wd)
	if err != nil {
		return fail(2, "run baton from inside a git repository", err)
	}

	tracked, err := repo.ListFiles(paths...)
	if err != nil {
		return fail(2, "", fmt.Errorf("listing tracked files: %w", err))
	}
	files, total, skipped := gatherFiles(repo.Root, tracked)
	if len(files) == 0 {
		return fail(2, "pass a path or glob that matches tracked text files",
			errors.New("no reviewable files found"))
	}
	if len(skipped) > 0 {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "baton: skipped %d binary/unreadable file(s)\n", len(skipped))
	}
	if total > f.maxBytes {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"baton: warning: %d files total %s (> %s); the review may be truncated by the model — narrow with PATH args\n",
			len(files), humanBytes(total), humanBytes(f.maxBytes))
	}

	auditorRole, err := role.Get("auditor", f.promptVersion, promptOverrideDirs(repo.Root)...)
	if err != nil {
		return fail(1, "", err)
	}
	prompt, err := auditorRole.Render(role.Context{Files: files, RepoRoot: repo.Root})
	if err != nil {
		return fail(1, "", err)
	}

	var override backend.Override
	if bc, ok := cfg.Backends[reviewer]; ok {
		override = backend.Override{Bin: bc.Bin, Flags: bc.Flags, Model: bc.Model}
	}
	be, err := backend.Get(reviewer, backend.NewRealRunner(), override)
	if err != nil {
		return fail(1, "see `baton config` for known backends", err)
	}
	ctx := context.Background()
	if ok, availErr := be.Available(ctx); !ok {
		return fail(3, fmt.Sprintf("install the %s CLI and authenticate it", reviewer),
			fmt.Errorf("backend %s not available: %w", reviewer, availErr))
	}

	timeout := f.timeout
	if timeout == 0 {
		timeout, _ = cfg.ReviewTimeout()
	}

	start := time.Now()
	resp, err := be.Exec(ctx, prompt, backend.ExecOptions{Timeout: timeout, Model: f.model})
	if err != nil {
		return fail(4, "", err)
	}
	duration := time.Since(start)

	body := fmt.Sprintf("# Full-code review by %s (%d files)\n\n%s", reviewer, len(files), strings.TrimSpace(resp))

	hash, err := repo.ShortHash("HEAD")
	if err != nil || hash == "" {
		hash = "worktree"
	}
	effectiveModel := f.model
	if effectiveModel == "" {
		effectiveModel = override.Model
	}

	path := f.output
	if path == "" {
		path = filepath.Join(repo.Root, ".baton", "reviews", fmt.Sprintf("audit-%s-%s.md", hash, reviewer))
	}
	saved := !f.noSave
	if saved {
		meta := artifact.Metadata{
			BatonVersion:           version.Version,
			PromptVersion:          auditorRole.PromptVersion(),
			Backend:                reviewer,
			Model:                  effectiveModel,
			Commit:                 hash,
			CommitMessageFirstLine: fmt.Sprintf("full-code audit of %d files", len(files)),
			CreatedAt:              start,
			DurationMS:             duration.Milliseconds(),
		}
		if err := artifact.Write(path, meta, body); err != nil {
			return fail(1, "", err)
		}
	}

	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(out, "Audit by %s of %d files (%s) for %s\n", reviewer, len(files), humanBytes(total), hash)
	if saved {
		_, _ = fmt.Fprintf(out, "Saved to %s (%.1fs)\n", relTo(wd, path), duration.Seconds())
	}
	if v := extractVerdict(body); v != "" {
		_, _ = fmt.Fprintf(out, "Verdict: %s\n", v)
	}
	if f.stdout || f.noSave {
		_, _ = fmt.Fprintf(out, "\n%s\n", body)
	}
	return nil
}

// gatherFiles reads each tracked path under root, returning the readable text
// files (in order), their combined byte count, and the paths skipped because
// they were binary or unreadable.
func gatherFiles(root string, tracked []string) (files []role.SourceFile, total int, skipped []string) {
	for _, rel := range tracked {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || isBinary(data) {
			skipped = append(skipped, rel)
			continue
		}
		files = append(files, role.SourceFile{Path: rel, Content: string(data)})
		total += len(data)
	}
	return files, total, skipped
}

// isBinary reports whether data looks non-text (contains a NUL byte in its
// leading window), a cheap heuristic that keeps images/binaries out of prompts.
func isBinary(data []byte) bool {
	const window = 8000
	if len(data) > window {
		data = data[:window]
	}
	return bytes.IndexByte(data, 0) >= 0
}
