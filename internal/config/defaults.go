package config

// Defaults returns baton's built-in configuration, the base layer onto which
// user and project config are applied.
func Defaults() Config {
	return Config{
		DefaultReviewer: "codex",
		Backends: map[string]BackendConf{
			"claude": {Bin: "claude", Flags: []string{"-p"}},
			"codex":  {Bin: "codex", Flags: []string{"exec"}},
		},
		Review: ReviewConf{
			MaxDiffBytes:  50_000,
			Timeout:       "5m",
			PromptVersion: "", // empty = use the role's current version
		},
		Logging: LoggingConf{Level: "warn"},
	}
}
