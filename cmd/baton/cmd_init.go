package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/codecrafted007/baton/internal/git"
)

func newInitCmd() *cobra.Command {
	var reviewer string
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up .baton/ in the current repository",
		Long: "Create .baton/, write a starter config (unless one exists), and add\n" +
			".baton/ to .gitignore. Re-run with --force to overwrite the config.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd, reviewer, force)
		},
	}
	cmd.Flags().StringVarP(&reviewer, "reviewer", "r", "codex", "default reviewer backend to write into the config")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing .baton/config.yaml")
	return cmd
}

func runInit(cmd *cobra.Command, reviewer string, force bool) error {
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	repo, err := git.Open(wd)
	if err != nil {
		return fail(2, "run baton init from inside a git repository", err)
	}

	batonDir := filepath.Join(repo.Root, ".baton")
	if err := os.MkdirAll(batonDir, 0o755); err != nil {
		return fail(1, "", fmt.Errorf("creating %s: %w", batonDir, err))
	}

	out := cmd.OutOrStdout()
	configPath := filepath.Join(batonDir, "config.yaml")
	switch _, statErr := os.Stat(configPath); {
	case statErr == nil && !force:
		_, _ = fmt.Fprintf(out, "Kept existing %s (use --force to overwrite)\n", relTo(wd, configPath))
	default:
		if err := os.WriteFile(configPath, []byte(starterConfig(reviewer)), 0o644); err != nil {
			return fail(1, "", fmt.Errorf("writing config: %w", err))
		}
		_, _ = fmt.Fprintf(out, "Wrote %s\n", relTo(wd, configPath))
	}

	added, err := ensureGitignore(repo.Root)
	if err != nil {
		return fail(1, "", err)
	}
	if added {
		_, _ = fmt.Fprintf(out, "Added .baton/ to .gitignore\n")
	}

	_, _ = fmt.Fprintf(out, "\nNext: wire a slash command into your LLM CLI — see docs/slash-commands.md\n")
	return nil
}

func starterConfig(reviewer string) string {
	return fmt.Sprintf(`# baton project configuration.
# Values here override your user config at ~/.baton/config.yaml.
# See docs/config.md for the full set of options.

default_reviewer: %s

# review:
#   include_context_files:
#     - CLAUDE.md
#   prompt_version: reviewer/v1
#   max_diff_bytes: 50000
#   timeout: 5m
`, yamlScalar(reviewer))
}

// yamlScalar renders s as a YAML scalar, quoting it when necessary so that a
// value containing ':', '#', braces, or other special characters cannot
// produce a malformed or semantically different config line.
func yamlScalar(s string) string {
	b, err := yaml.Marshal(s)
	if err != nil {
		// yaml.Marshal of a string does not fail in practice; fall back to a
		// conservatively quoted form.
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimRight(string(b), "\n")
}

// ensureGitignore appends a ".baton/" entry to the repo's .gitignore if it is
// not already ignored. It returns whether it changed the file.
func ensureGitignore(root string) (bool, error) {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("reading .gitignore: %w", err)
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		switch strings.TrimSpace(scanner.Text()) {
		case ".baton/", ".baton":
			return false, nil
		}
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return false, fmt.Errorf("opening .gitignore: %w", err)
	}
	prefix := ""
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		prefix = "\n"
	}
	if _, err := f.WriteString(prefix + ".baton/\n"); err != nil {
		_ = f.Close()
		return false, fmt.Errorf("writing .gitignore: %w", err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("closing .gitignore: %w", err)
	}
	return true, nil
}

// relTo returns path relative to base when that is cleaner, else path as-is.
func relTo(base, path string) string {
	if r, err := filepath.Rel(base, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}
