// Command baton is a small coordinator that lets one LLM CLI ask another for
// help — a code review, a second opinion, an explanation — using the git
// repository as the shared context. It shells out to locally-installed LLM
// CLIs (claude, codex, ...) which handle their own authentication. baton
// never sees a credential and never calls an LLM API directly.
//
// See docs/HLD.md and docs/LLD.md for the design.
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/codecrafted007/baton/internal/config"
	"github.com/codecrafted007/baton/internal/version"
)

func main() {
	err := newRootCmd().Execute()
	if err == nil {
		return
	}
	// Commands silence cobra's own error printing so we can render the
	// "baton: <what>: <why>" / "hint: ..." convention (docs/LLD.md §14).
	fmt.Fprintf(os.Stderr, "baton: %s\n", err)
	var ee *exitError
	if errors.As(err, &ee) && ee.hint != "" {
		fmt.Fprintf(os.Stderr, "hint: %s\n", ee.hint)
	}
	os.Exit(exitCode(err))
}

// exitError carries a process exit code (and an optional next-step hint)
// alongside an error, so commands can map failures to the codes documented in
// docs/LLD.md §8.2.
type exitError struct {
	code int
	err  error
	hint string
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

// fail wraps err with an exit code and optional hint.
func fail(code int, hint string, err error) error {
	return &exitError{code: code, err: err, hint: hint}
}

// exitCode returns the code carried by err, or 1 for a plain error.
func exitCode(err error) int {
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	return 1
}

// newRootCmd assembles the root command and its subcommands. Keeping this in a
// constructor (rather than a package-level var) keeps wiring explicit and makes
// the command tree testable.
func newRootCmd() *cobra.Command {
	var verbose, debug bool

	root := &cobra.Command{
		Use:   "baton",
		Short: "Ask another LLM CLI for a code review or second opinion",
		Long: "baton coordinates locally-installed LLM CLIs. It gathers git context,\n" +
			"renders a role prompt, invokes a backend CLI as a subprocess, and writes\n" +
			"the response to an inspectable artifact under .baton/.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			setupLogging(resolveLogLevel(configLogLevel(), verbose, debug))
		},
	}

	root.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "info-level logging")
	root.PersistentFlags().BoolVar(&debug, "debug", false, "debug-level logging")

	root.AddCommand(newVersionCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(newReviewCmd())
	root.AddCommand(newAskCmd())
	root.AddCommand(newConfigCmd())

	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version, commit, and build date",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "baton %s (commit %s, built %s)\n",
				version.Version, version.Commit, version.Date)
			return err
		},
	}
}

// resolveLogLevel picks the effective log level. The configured level (from
// logging.level) is the base; --verbose and --debug override it, with --debug
// winning. An empty base falls back to warn so the happy path stays quiet.
func resolveLogLevel(configLevel string, verbose, debug bool) string {
	switch {
	case debug:
		return "debug"
	case verbose:
		return "info"
	case configLevel != "":
		return configLevel
	default:
		return "warn"
	}
}

// configLogLevel returns the logging.level from resolved config, or "" if it
// cannot be loaded. It is best-effort: a missing or malformed config must not
// stop a command from running (e.g. `baton version`), it just leaves logging
// at the default.
func configLogLevel() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	cfg, err := config.Load(wd)
	if err != nil {
		return ""
	}
	return cfg.Logging.Level
}

// setupLogging installs a text slog handler on stderr so stdout stays clean for
// piping. See docs/LLD.md §12.
func setupLogging(level string) {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	default:
		lvl = slog.LevelWarn
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})
	slog.SetDefault(slog.New(h))
}
