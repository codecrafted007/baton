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
	"github.com/codecrafted007/baton/internal/config"
	"github.com/codecrafted007/baton/internal/git"
	"github.com/codecrafted007/baton/internal/role"
	"github.com/codecrafted007/baton/internal/version"
)

func newAskCmd() *cobra.Command {
	var include []string
	var save bool

	cmd := &cobra.Command{
		Use:   "ask BACKEND QUESTION",
		Short: "Ask a one-shot question to a specific backend",
		Long: "Send a single question to a backend LLM CLI, with optional file context.\n" +
			"The response is printed to stdout; --save also writes it under .baton/asks/.",
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAsk(cmd, args[0], strings.Join(args[1:], " "), include, save)
		},
	}
	cmd.Flags().StringArrayVar(&include, "include", nil, "attach a file as context (repeatable)")
	cmd.Flags().BoolVar(&save, "save", false, "also save the answer under .baton/asks/")
	return cmd
}

func runAsk(cmd *cobra.Command, backendName, question string, include []string, save bool) error {
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	cfg, err := config.Load(wd)
	if err != nil {
		return fail(1, "fix the offending .baton/config.yaml", err)
	}

	extra, err := readIncludes(include)
	if err != nil {
		return fail(1, "", err)
	}

	// Resolve the repo root (best-effort) so custom prompts under
	// .baton/prompts/ are honored even though ask does not require a repo.
	root := ""
	if repo, err := git.Open(wd); err == nil {
		root = repo.Root
	}
	askRole, err := role.Get("ask", "", promptOverrideDirs(root)...)
	if err != nil {
		return fail(1, "", err)
	}
	prompt, err := askRole.Render(role.Context{UserQuestion: question, ExtraFiles: extra})
	if err != nil {
		return fail(1, "", err)
	}

	var override backend.Override
	if bc, ok := cfg.Backends[backendName]; ok {
		override = backend.Override{Bin: bc.Bin, Flags: bc.Flags, Model: bc.Model}
	}
	be, err := backend.Get(backendName, backend.NewRealRunner(), override)
	if err != nil {
		return fail(1, "see `baton config` for known backends", err)
	}
	ctx := context.Background()
	if ok, availErr := be.Available(ctx); !ok {
		return fail(3, fmt.Sprintf("install the %s CLI and authenticate it", backendName),
			fmt.Errorf("backend %s not available: %w", backendName, availErr))
	}

	resp, err := be.Exec(ctx, prompt, backend.ExecOptions{})
	if err != nil {
		return fail(4, "", err)
	}
	resp = strings.TrimSpace(resp)

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\n", resp)

	if save {
		if err := saveAsk(cmd, wd, backendName, resp); err != nil {
			return fail(1, "", err)
		}
	}
	return nil
}

func readIncludes(paths []string) (map[string]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("reading --include %s: %w", p, err)
		}
		out[p] = string(data)
	}
	return out, nil
}

// saveAsk writes the answer under <root>/.baton/asks/<timestamp>-<backend>.md,
// where root is the repo root when available, else the working directory.
func saveAsk(cmd *cobra.Command, wd, backendName, resp string) error {
	root := wd
	if repo, err := git.Open(wd); err == nil {
		root = repo.Root
	}
	now := time.Now()
	dir := filepath.Join(root, ".baton", "asks")
	stamp := now.Format("20060102-150405")
	// Asks are append-only history, not deterministic artifacts, so avoid
	// clobbering an earlier answer saved in the same second.
	path := uniquePath(filepath.Join(dir, fmt.Sprintf("%s-%s.md", stamp, backendName)))

	meta := artifact.Metadata{
		BatonVersion: version.Version,
		Backend:      backendName,
		CreatedAt:    now,
	}
	body := fmt.Sprintf("# Answer from %s\n\n%s", backendName, resp)
	if err := artifact.Write(path, meta, body); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "\nSaved to %s\n", relTo(wd, path))
	return nil
}

// uniquePath returns path unchanged if nothing exists there, otherwise the
// path with a "-2", "-3", … suffix inserted before the extension, so callers
// can write without clobbering an existing file.
func uniquePath(path string) string {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}
