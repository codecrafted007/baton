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
// reviewer/v1.md) without recompiling baton. The first existing regular file
// wins; if none is found — or a discovered override turns out to be unreadable
// — the embedded copy is used. An error is returned only if no source can be
// read or the chosen template fails to parse.
func Load(version string, overrideDirs ...string) (*template.Template, error) {
	rel := version + ".md"

	var data []byte
	var err error
	if src := findOverride(rel, overrideDirs); src != "" {
		if data, err = os.ReadFile(src); err != nil {
			data, err = prompts.FS.ReadFile(rel) // unreadable override -> embedded
		}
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

// findOverride returns the first overrideDir containing rel as a regular file
// that genuinely lives inside that dir, or "" if none do.
//
// Security: the override dirs include a checked-out repo's .baton/prompts/,
// which is attacker-controllable when reviewing untrusted code. A planted
// symlink — at the leaf (v1.md -> ~/.ssh/id_rsa) or at an intermediate
// component (reviewer -> /tmp/outside) — must not redirect the read outside
// the trusted tree and exfiltrate secrets to the LLM backend. We defend by:
//   - refusing any rel containing ".." (which would let filepath.Join escape
//     the dir; note this disables override resolution for the whole call,
//     falling through to the embedded template);
//   - requiring the leaf to be a regular file (os.Lstat, no symlink follow);
//   - requiring the fully symlink-resolved path to still lie within the
//     resolved override dir, which covers symlinked intermediate directories.
func findOverride(rel string, dirs []string) string {
	if strings.Contains(rel, "..") {
		return ""
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		p := filepath.Join(d, rel)
		if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
			continue
		}
		if withinDir(d, p) {
			return p
		}
	}
	return ""
}

// withinDir reports whether candidate, after resolving symlinks in every path
// component, still lies inside dir. Both paths must exist.
func withinDir(dir, candidate string) bool {
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	realPath, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(realDir, realPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
