package backend

// The Claude Code CLI runs non-interactively with -p (print mode), reading the
// prompt on stdin and writing the response to stdout.
func init() {
	Register("claude", func(r Runner) Backend {
		return &cliBackend{
			name:      "claude",
			runner:    r,
			bin:       "claude",
			flags:     []string{"-p"},
			modelFlag: "--model",
		}
	})
}
