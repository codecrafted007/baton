// Package config loads baton's two-tier YAML configuration: user defaults from
// ~/.baton/config.yaml, overlaid by project overrides from
// <repo>/.baton/config.yaml. CLI flags (applied by the command layer) override
// both. There is no environment-variable layer — it would complicate
// debugging without earning its keep.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the resolved baton configuration.
type Config struct {
	DefaultReviewer string                 `yaml:"default_reviewer"`
	Backends        map[string]BackendConf `yaml:"backends"`
	Review          ReviewConf             `yaml:"review"`
	Logging         LoggingConf            `yaml:"logging"`
}

// BackendConf describes how to invoke one backend CLI.
type BackendConf struct {
	Bin   string   `yaml:"bin"`
	Flags []string `yaml:"flags"`
	Model string   `yaml:"model,omitempty"`
}

// ReviewConf holds review-specific settings.
type ReviewConf struct {
	IncludeContextFiles []string `yaml:"include_context_files"`
	PromptVersion       string   `yaml:"prompt_version"` // overrides the role's default
	MaxDiffBytes        int      `yaml:"max_diff_bytes"` // warn threshold
	Timeout             string   `yaml:"timeout"`        // e.g. "5m"
}

// LoggingConf holds logging settings.
type LoggingConf struct {
	Level string `yaml:"level"` // warn | info | debug
}

// ReviewTimeout parses the configured review timeout. A blank value yields the
// zero duration (callers treat that as "use the built-in default").
func (c Config) ReviewTimeout() (time.Duration, error) {
	if c.Review.Timeout == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(c.Review.Timeout)
	if err != nil {
		return 0, fmt.Errorf("invalid review.timeout %q: %w", c.Review.Timeout, err)
	}
	return d, nil
}

// Load resolves configuration for workdir by layering the user config under the
// project config (project wins). Missing files are not errors; a present but
// malformed file is. The result is validated and normalized before return.
func Load(workdir string) (Config, error) {
	cfg := Defaults()

	if home, err := os.UserHomeDir(); err == nil {
		if err := applyFile(&cfg, filepath.Join(home, ".baton", "config.yaml")); err != nil {
			return Config{}, err
		}
	}

	if root := findRepoRoot(workdir); root != "" {
		if err := applyFile(&cfg, filepath.Join(root, ".baton", "config.yaml")); err != nil {
			return Config{}, err
		}
	}

	cfg.normalize()
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// applyFile overlays the YAML at path onto cfg. A nonexistent file is a no-op;
// a malformed file is an error. Fields and map keys absent from the file keep
// their prior (default or user-layer) values.
func applyFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading config %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parsing config %s: %w", path, err)
	}
	return nil
}

// normalize fills in derivable defaults that a partial override may have left
// blank — chiefly a backend's bin, which defaults to the backend's own name.
func (c *Config) normalize() {
	for name, b := range c.Backends {
		if b.Bin == "" {
			b.Bin = name
			c.Backends[name] = b
		}
	}
}

// validate rejects configurations that would fail confusingly later.
func (c Config) validate() error {
	switch c.Logging.Level {
	case "", "warn", "info", "debug":
	default:
		return fmt.Errorf("invalid logging.level %q (want warn, info, or debug)", c.Logging.Level)
	}
	if _, err := c.ReviewTimeout(); err != nil {
		return err
	}
	return nil
}

// findRepoRoot walks up from workdir looking for a .git entry, returning the
// directory that contains it, or "" if none is found. Kept dependency-free
// (no git shell-out) so config loading is cheap and side-effect-free.
func findRepoRoot(workdir string) string {
	dir := workdir
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
