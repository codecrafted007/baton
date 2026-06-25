// Package prompt loads and parses baton's embedded prompt templates. The
// templates themselves are rendered with text/template — no fancy templating
// engine. See the prompts package for the embedded files.
package prompt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/codecrafted007/baton/prompts"
)

// Load reads and parses the prompt template identified by version, e.g.
// "reviewer/v1". The ".md" suffix is implied.
//
// overrideDirs are searched in order before the embedded templates, so a team
// can drop a custom template at <dir>/<version>.md (e.g. .baton/prompts/
// reviewer/v1.md) without recompiling baton. The first existing file wins;
// otherwise the embedded copy is used. An error is returned only if no source
// is found or the chosen template fails to parse.
func Load(version string, overrideDirs ...string) (*template.Template, error) {
	rel := version + ".md"

	var data []byte
	var err error
	if src := findOverride(rel, overrideDirs); src != "" {
		data, err = os.ReadFile(src)
	} else {
		data, err = prompts.FS.ReadFile(rel)
	}
	if err != nil {
		return nil, fmt.Errorf("loading prompt %s: %w", version, err)
	}

	tmpl, err := template.New(version).Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("parsing prompt %s: %w", version, err)
	}
	return tmpl, nil
}

// findOverride returns the first overrideDir containing rel as a regular file,
// or "" if none do. A rel containing ".." is ignored as a guard against
// escaping the override directories.
func findOverride(rel string, dirs []string) string {
	if strings.Contains(rel, "..") {
		return ""
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		p := filepath.Join(d, rel)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
