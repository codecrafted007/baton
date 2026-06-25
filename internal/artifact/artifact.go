// Package artifact writes review files to disk. Each file is a markdown
// document with a YAML frontmatter header for traceability, followed by the
// model's response verbatim. Filenames are deterministic so re-running a
// review overwrites cleanly.
package artifact

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Metadata is the YAML frontmatter stamped at the top of every artifact.
type Metadata struct {
	BatonVersion           string    `yaml:"baton_version"`
	PromptVersion          string    `yaml:"prompt_version"`
	Backend                string    `yaml:"backend"`
	Model                  string    `yaml:"model,omitempty"`
	Commit                 string    `yaml:"commit"`
	CommitMessageFirstLine string    `yaml:"commit_message_first_line"`
	CreatedAt              time.Time `yaml:"created_at"`
	DurationMS             int64     `yaml:"duration_ms"`
}

// Write creates the parent directory if needed and writes the artifact at path:
// a YAML frontmatter block built from meta, followed by body. A trailing
// newline is ensured.
func Write(path string, meta Metadata, body string) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating artifact dir: %w", err)
		}
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(meta); err != nil {
		return fmt.Errorf("encoding frontmatter: %w", err)
	}
	_ = enc.Close()
	buf.WriteString("---\n\n")
	buf.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		buf.WriteString("\n")
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("writing artifact: %w", err)
	}
	return nil
}
