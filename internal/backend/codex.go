package backend

// The Codex CLI runs non-interactively via its `exec` subcommand, reading the
// prompt on stdin. The exact flag set is verified at integration time and can
// be overridden through config if a future Codex release changes its surface.
func init() {
	Register("codex", func(r Runner) Backend {
		return &cliBackend{
			name:      "codex",
			runner:    r,
			bin:       "codex",
			flags:     []string{"exec"},
			modelFlag: "--model",
		}
	})
}
