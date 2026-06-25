// Command baton is a small coordinator that lets one LLM CLI ask another for
// help — a code review, a second opinion, an explanation — using the git
// repository as the shared context. It shells out to locally-installed LLM
// CLIs (claude, codex, ...) which handle their own authentication. baton
// never sees a credential and never calls an LLM API directly.
//
// See docs/HLD.md and docs/LLD.md for the design.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/codecrafted007/baton/internal/version"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		// cobra already prints the error; just set the exit code.
		os.Exit(1)
	}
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
		SilenceErrors: false,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			setupLogging(logLevel(verbose, debug))
		},
	}

	root.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "info-level logging")
	root.PersistentFlags().BoolVar(&debug, "debug", false, "debug-level logging")

	root.AddCommand(newVersionCmd())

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

// logLevel resolves the textual level from the persistent flags. --debug wins
// over --verbose; the default is warn so the happy path stays quiet.
func logLevel(verbose, debug bool) string {
	switch {
	case debug:
		return "debug"
	case verbose:
		return "info"
	default:
		return "warn"
	}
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
