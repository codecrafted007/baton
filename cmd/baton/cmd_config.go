package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/codecrafted007/baton/internal/backend"
	"github.com/codecrafted007/baton/internal/config"
	"github.com/codecrafted007/baton/internal/git"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print resolved config and detected backends",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return runConfigShow(cmd) },
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "path",
			Short: "Print the resolved config file paths",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return runConfigPath(cmd) },
		},
		&cobra.Command{
			Use:   "edit",
			Short: "Open the project config in $EDITOR",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return runConfigEdit() },
		},
	)
	return cmd
}

func runConfigShow(cmd *cobra.Command) error {
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	cfg, err := config.Load(wd)
	if err != nil {
		return fail(1, "fix the offending .baton/config.yaml", err)
	}

	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, "# Resolved configuration")
	enc := yaml.NewEncoder(out)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		return fail(1, "", err)
	}
	_ = enc.Close()

	_, _ = fmt.Fprintln(out, "\n# Detected backends")
	for _, name := range detectableBackends(cfg) {
		_, _ = fmt.Fprintf(out, "%-10s %s\n", name+":", detectBackend(cfg, name))
	}
	return nil
}

// detectBackend probes one backend's availability and returns a human-readable
// status. Each call uses its own fresh timeout so a slow probe cannot starve
// later backends, and the reason for unavailability is distinguished rather
// than flattened to a single message.
func detectBackend(cfg config.Config, name string) string {
	var override backend.Override
	if bc, ok := cfg.Backends[name]; ok {
		override = backend.Override{Bin: bc.Bin, Flags: bc.Flags, Model: bc.Model}
	}
	be, err := backend.Get(name, backend.NewRealRunner(), override)
	if err != nil {
		return "unknown backend"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ok, availErr := be.Available(ctx)
	return availabilityStatus(ok, availErr)
}

// availabilityStatus maps a backend probe result to a status string, keeping
// the distinct failure modes visible instead of collapsing them.
func availabilityStatus(ok bool, err error) string {
	switch {
	case ok:
		return "available"
	case errors.Is(err, exec.ErrNotFound):
		return "not found on PATH"
	case errors.Is(err, context.DeadlineExceeded):
		return "probe timed out"
	case err != nil:
		return "unavailable: " + firstLine(err.Error())
	default:
		return "unavailable"
	}
}

// detectableBackends is the union of the built-in backends and any named in
// config, sorted for stable output.
func detectableBackends(cfg config.Config) []string {
	seen := map[string]bool{}
	for _, n := range backend.Known() {
		seen[n] = true
	}
	for n := range cfg.Backends {
		seen[n] = true
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func runConfigPath(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()
	if home, err := os.UserHomeDir(); err == nil {
		_, _ = fmt.Fprintf(out, "user:    %s\n", filepath.Join(home, ".baton", "config.yaml"))
	}
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	if repo, err := git.Open(wd); err == nil {
		_, _ = fmt.Fprintf(out, "project: %s\n", filepath.Join(repo.Root, ".baton", "config.yaml"))
	} else {
		_, _ = fmt.Fprintln(out, "project: (not in a git repository)")
	}
	return nil
}

func runConfigEdit() error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return fail(1, "set $EDITOR, e.g. export EDITOR=vim", fmt.Errorf("$EDITOR is not set"))
	}
	wd, err := os.Getwd()
	if err != nil {
		return fail(1, "", err)
	}
	repo, err := git.Open(wd)
	if err != nil {
		return fail(2, "run baton from inside a git repository", err)
	}
	path := filepath.Join(repo.Root, ".baton", "config.yaml")

	bin, args := editorArgv(editor, path)
	c := exec.Command(bin, args...) //nolint:gosec // editor is the user's own $EDITOR
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fail(1, "", fmt.Errorf("running $EDITOR: %w", err))
	}
	return nil
}

// editorArgv splits an $EDITOR value into the binary and its argument list,
// appending path. $EDITOR commonly carries flags (e.g. "code -w",
// "emacsclient -c"), so the whole string must not be treated as one binary.
func editorArgv(editor, path string) (string, []string) {
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return editor, []string{path}
	}
	return fields[0], append(fields[1:], path)
}
