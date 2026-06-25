package main

import (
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
	"github.com/codecrafted007/baton/internal/git"
	"github.com/codecrafted007/baton/internal/role"
	"github.com/codecrafted007/baton/internal/version"
)

// maxDiffBytes is the default threshold above which baton warns the diff may
// be too large for a useful review. Configurable in M6; constant for now.
const maxDiffBytes = 50_000

type reviewFlags struct {
	reviewer      string
	model         string
	promptVersion string
	output        string
	stdout        bool
	noSave        bool
	timeout       time.Duration
}

func newReviewCmd() *cobra.Command {
	var f reviewFlags

	cmd := &cobra.Command{
		Use:   "review [RANGE]",
		Short: "Review a commit with another LLM CLI",
		Long: "Gather a git diff, render the reviewer prompt, send it to a backend LLM\n" +
			"CLI, and write the response to .baton/reviews/. RANGE defaults to\n" +
			"HEAD~1..HEAD; the literal 'staged' reviews staged changes.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rangeSpec := "HEAD~1..HEAD"
			if len(args) == 1 {
				rangeSpec = args[0]
			}
			return runReview(cmd, f, rangeSpec)
		},
	}

	cmd.Flags().StringVarP(&f.reviewer, "reviewer", "r", "", "backend to review with (e.g. claude, codex)")
	cmd.Flags().StringVar(&f.model, "model", "", "model override passed to the backend")
	cmd.Flags().StringVar(&f.promptVersion, "prompt-version", "", "override the reviewer prompt version")
	cmd.Flags().StringVar(&f.output, "output", "", "artifact output path (default .baton/reviews/<hash>-<backend>.md)")
	cmd.Flags().BoolVar(&f.stdout, "stdout", false, "also print the review body to stdout")
	cmd.Flags().BoolVar(&f.noSave, "no-save", false, "do not write an artifact file (implies --stdout)")
	cmd.Flags().DurationVar(&f.timeout, "timeout", 5*time.Minute, "backend execution timeout")

	return cmd
}

func runReview(cmd *cobra.Command, f reviewFlags, rangeSpec string) error {
	// Until config layering lands (M6), --reviewer is required.
	if f.reviewer == "" {
		return fail(1, "pass --reviewer, e.g. baton review --reviewer codex",
			errors.New("no reviewer backend specified"))
	}

	// Resolve the repo and the diff.
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	repo, err := git.Open(wd)
	if err != nil {
		return fail(2, "run baton from inside a git repository", err)
	}

	diff, err := repo.Diff(translateRange(rangeSpec))
	if err != nil {
		return fail(2, "", fmt.Errorf("reading diff for %s: %w", rangeSpec, err))
	}
	if strings.TrimSpace(diff) == "" {
		return fail(2, "check the range, e.g. baton review HEAD~1..HEAD",
			fmt.Errorf("nothing to review for %s", rangeSpec))
	}
	if len(diff) > maxDiffBytes {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"baton: warning: diff is %s (> %s); the review may be truncated by the model\n",
			humanBytes(len(diff)), humanBytes(maxDiffBytes))
	}

	commitMsg, _ := repo.LastCommitMessage()
	hash, err := repo.ShortHash("HEAD")
	if err != nil || hash == "" {
		hash = "review"
	}

	// Render the reviewer prompt.
	reviewer, err := role.Get("reviewer")
	if err != nil {
		return fail(1, "", err)
	}
	prompt, err := reviewer.Render(role.Context{
		Diff:          diff,
		CommitMessage: commitMsg,
		CommitHash:    hash,
		RepoRoot:      repo.Root,
	})
	if err != nil {
		return fail(1, "", err)
	}

	// Resolve the backend and confirm it is reachable before spending a call.
	be, err := backend.Get(f.reviewer, backend.NewRealRunner())
	if err != nil {
		return fail(1, "see `baton config` for known backends", err)
	}
	ctx := context.Background()
	if ok, availErr := be.Available(ctx); !ok {
		return fail(3, fmt.Sprintf("install the %s CLI and authenticate it", f.reviewer),
			fmt.Errorf("backend %s not available: %w", f.reviewer, availErr))
	}

	// Invoke the backend.
	start := time.Now()
	resp, err := be.Exec(ctx, prompt, backend.ExecOptions{Timeout: f.timeout, Model: f.model})
	if err != nil {
		return fail(4, "", err)
	}
	duration := time.Since(start)

	body := fmt.Sprintf("# Review by %s\n\n%s", f.reviewer, strings.TrimSpace(resp))

	// Persist the artifact unless suppressed.
	path := f.output
	if path == "" {
		path = filepath.Join(repo.Root, ".baton", "reviews", fmt.Sprintf("%s-%s.md", hash, f.reviewer))
	}
	saved := !f.noSave
	if saved {
		meta := artifact.Metadata{
			BatonVersion:           version.Version,
			PromptVersion:          reviewer.PromptVersion(),
			Backend:                f.reviewer,
			Model:                  f.model,
			Commit:                 hash,
			CommitMessageFirstLine: firstLine(commitMsg),
			CreatedAt:              start,
			DurationMS:             duration.Milliseconds(),
		}
		if err := artifact.Write(path, meta, body); err != nil {
			return fail(1, "", err)
		}
	}

	printSummary(cmd, f, hash, commitMsg, path, body, saved, duration)
	return nil
}

func printSummary(cmd *cobra.Command, f reviewFlags, hash, commitMsg, path, body string, saved bool, d time.Duration) {
	out := cmd.OutOrStdout()
	model := ""
	if f.model != "" {
		model = " (" + f.model + ")"
	}
	_, _ = fmt.Fprintf(out, "Review by %s%s for %s — %q\n", f.reviewer, model, hash, firstLine(commitMsg))
	if saved {
		rel := path
		if wd, err := os.Getwd(); err == nil {
			if r, err := filepath.Rel(wd, path); err == nil && !strings.HasPrefix(r, "..") {
				rel = r
			}
		}
		_, _ = fmt.Fprintf(out, "Saved to %s (%s, %.1fs)\n", rel, humanBytes(len(body)), d.Seconds())
	}
	if v := extractVerdict(body); v != "" {
		_, _ = fmt.Fprintf(out, "Verdict: %s\n", v)
	}
	if f.stdout || f.noSave {
		_, _ = fmt.Fprintf(out, "\n%s\n", body)
	}
}

// translateRange maps the friendly "staged" alias to git's flag.
func translateRange(rangeSpec string) string {
	if rangeSpec == "staged" {
		return "--staged"
	}
	return rangeSpec
}

// extractVerdict returns the value of the trailing "VERDICT: ..." line the
// reviewer prompt asks for, or "" if absent.
func extractVerdict(body string) string {
	lines := strings.Split(body, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if rest, ok := strings.CutPrefix(line, "VERDICT:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func humanBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
