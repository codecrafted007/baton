package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	cmd.Flags().DurationVar(&f.timeout, "timeout", 0, "backend execution timeout (default: review.timeout or 5m)")

	return cmd
}

func runReview(cmd *cobra.Command, f reviewFlags, rangeSpec string) error {
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	cfg, err := config.Load(wd)
	if err != nil {
		return fail(1, "fix the offending .baton/config.yaml", err)
	}

	// Resolve the reviewer backend: the flag wins, else the configured default.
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

	diff, err := repo.Diff(translateRange(rangeSpec))
	if err != nil {
		return fail(2, "", fmt.Errorf("reading diff for %s: %w", rangeSpec, err))
	}
	if strings.TrimSpace(diff) == "" {
		return fail(2, "check the range, e.g. baton review HEAD~1..HEAD",
			fmt.Errorf("nothing to review for %s", rangeSpec))
	}
	maxDiff := cfg.Review.MaxDiffBytes
	if maxDiff <= 0 {
		maxDiff = maxDiffBytes
	}
	if len(diff) > maxDiff {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"baton: warning: diff is %s (> %s); the review may be truncated by the model\n",
			humanBytes(len(diff)), humanBytes(maxDiff))
	}

	commitMsg, _ := repo.LastCommitMessage()
	hash, err := repo.ShortHash("HEAD")
	if err != nil || hash == "" {
		hash = "review"
	}

	// Render the reviewer prompt, honoring a configured prompt-version pin and
	// any project context files.
	promptVersion := f.promptVersion
	if promptVersion == "" {
		promptVersion = cfg.Review.PromptVersion
	}
	reviewerRole, err := role.Get("reviewer", promptVersion, promptOverrideDirs(repo.Root)...)
	if err != nil {
		return fail(1, "", err)
	}
	prompt, err := reviewerRole.Render(role.Context{
		Diff:          diff,
		CommitMessage: commitMsg,
		CommitHash:    hash,
		RepoRoot:      repo.Root,
		ExtraFiles:    loadContextFiles(cmd, repo.Root, cfg.Review.IncludeContextFiles),
	})
	if err != nil {
		return fail(1, "", err)
	}

	// Resolve the backend (with any config override) and confirm it is
	// reachable before spending a call.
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
		timeout, _ = cfg.ReviewTimeout() // already validated by config.Load
	}

	// Invoke the backend.
	start := time.Now()
	resp, err := be.Exec(ctx, prompt, backend.ExecOptions{Timeout: timeout, Model: f.model})
	if err != nil {
		return fail(4, "", err)
	}
	duration := time.Since(start)

	body := fmt.Sprintf("# Review by %s\n\n%s", reviewer, strings.TrimSpace(resp))

	// The model recorded in the artifact is the flag override, else whatever
	// the config pinned for this backend (empty means the backend's default).
	effectiveModel := f.model
	if effectiveModel == "" {
		effectiveModel = override.Model
	}

	// Persist the artifact unless suppressed.
	path := f.output
	if path == "" {
		path = filepath.Join(repo.Root, ".baton", "reviews", fmt.Sprintf("%s-%s.md", hash, reviewer))
	}
	saved := !f.noSave
	if saved {
		meta := artifact.Metadata{
			BatonVersion:           version.Version,
			PromptVersion:          reviewerRole.PromptVersion(),
			Backend:                reviewer,
			Model:                  effectiveModel,
			Commit:                 hash,
			CommitMessageFirstLine: firstLine(commitMsg),
			CreatedAt:              start,
			DurationMS:             duration.Milliseconds(),
		}
		if err := artifact.Write(path, meta, body); err != nil {
			return fail(1, "", err)
		}
	}

	printSummary(cmd, summary{
		reviewer: reviewer, model: effectiveModel, hash: hash, commitMsg: commitMsg,
		path: path, body: body, saved: saved, stdout: f.stdout || f.noSave, dur: duration,
	})
	return nil
}

type summary struct {
	reviewer, model, hash, commitMsg, path, body string
	saved, stdout                                bool
	dur                                          time.Duration
}

func printSummary(cmd *cobra.Command, s summary) {
	out := cmd.OutOrStdout()
	model := ""
	if s.model != "" {
		model = " (" + s.model + ")"
	}
	_, _ = fmt.Fprintf(out, "Review by %s%s for %s — %q\n", s.reviewer, model, s.hash, firstLine(s.commitMsg))
	if s.saved {
		rel := s.path
		if wd, err := os.Getwd(); err == nil {
			if r, err := filepath.Rel(wd, s.path); err == nil && !strings.HasPrefix(r, "..") {
				rel = r
			}
		}
		_, _ = fmt.Fprintf(out, "Saved to %s (%s, %.1fs)\n", rel, humanBytes(len(s.body)), s.dur.Seconds())
	}
	if v := extractVerdict(s.body); v != "" {
		_, _ = fmt.Fprintf(out, "Verdict: %s\n", v)
	}
	if s.stdout {
		_, _ = fmt.Fprintf(out, "\n%s\n", s.body)
	}
}

// loadContextFiles reads the configured project context files relative to the
// repo root. Missing files are warned about and skipped — a stale config entry
// should not abort a review.
func loadContextFiles(cmd *cobra.Command, root string, names []string) map[string]string {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string]string, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "baton: warning: skipping context file %s: %v\n", name, err)
			continue
		}
		out[name] = string(data)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// promptOverrideDirs returns the directories searched for custom prompt
// templates before the embedded ones, mirroring config layering: a repo's
// .baton/prompts/ takes precedence over the user's ~/.baton/prompts/.
func promptOverrideDirs(repoRoot string) []string {
	var dirs []string
	if repoRoot != "" {
		dirs = append(dirs, filepath.Join(repoRoot, ".baton", "prompts"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".baton", "prompts"))
	} else {
		slog.Debug("skipping user prompt overrides: cannot resolve home dir", "err", err)
	}
	return dirs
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
