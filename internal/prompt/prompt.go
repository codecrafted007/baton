// Package prompt loads and parses baton's embedded prompt templates. The
// templates themselves are rendered with text/template — no fancy templating
// engine. See the prompts package for the embedded files.
package prompt

import (
	"fmt"
	"text/template"

	"github.com/codecrafted007/baton/prompts"
)

// Load reads and parses the prompt template identified by version, e.g.
// "reviewer/v1". The ".md" suffix is implied. It returns an error if the
// template is missing (a programming error, since templates are embedded) or
// fails to parse.
func Load(version string) (*template.Template, error) {
	data, err := prompts.FS.ReadFile(version + ".md")
	if err != nil {
		return nil, fmt.Errorf("loading prompt %s: %w", version, err)
	}
	tmpl, err := template.New(version).Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("parsing prompt %s: %w", version, err)
	}
	return tmpl, nil
}
