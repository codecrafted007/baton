// Package role defines baton's behaviors — reviewer, explainer, ask. A role
// owns a prompt template and the output convention it asks the model to
// follow. Roles are orthogonal to backends: the user picks a role (what to do)
// and a backend (which LLM CLI does it) independently.
package role

import (
	"fmt"
	"sort"
	"strings"
	"text/template"

	"github.com/codecrafted007/baton/internal/prompt"
)

// SourceFile is one file's content, supplied to roles that review whole files
// (e.g. auditor) rather than a diff. Ordered, unlike ExtraFiles.
type SourceFile struct {
	Path    string
	Content string
}

// Context is the data made available to a role's prompt template.
type Context struct {
	Diff          string            // unified diff
	CommitMessage string            // full commit message
	CommitHash    string            // short hash
	RepoRoot      string            // absolute repo root
	ExtraFiles    map[string]string // path -> content, from config
	UserQuestion  string            // for the "ask" role
	Files         []SourceFile      // whole-file contents, for the "auditor" role
}

// Role is a named behavior that renders a prompt from a Context.
type Role interface {
	Name() string
	PromptVersion() string // e.g. "reviewer/v1"
	Render(ctx Context) (string, error)
}

// registry maps a role name to the prompt version it currently uses. Roles
// register here at init (see reviewer.go etc.); templates are not parsed until
// Get, so a malformed template surfaces as an error rather than an init panic.
var registry = map[string]string{}

func register(name, version string) {
	if _, exists := registry[name]; exists {
		panic("role: duplicate registration for " + name)
	}
	registry[name] = version
}

// Get returns the role registered under name, with its template loaded and
// parsed. It errors if name is unknown or the template fails to load. A
// non-empty version overrides the role's registered prompt version (e.g.
// "reviewer/v2"), letting config pin a specific prompt. overrideDirs are
// searched before the embedded templates, enabling per-repo custom prompts.
func Get(name, version string, overrideDirs ...string) (Role, error) {
	resolved, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown role: %s (known: %s)", name, strings.Join(Known(), ", "))
	}
	if version != "" {
		resolved = version
	}
	tmpl, err := prompt.Load(resolved, overrideDirs...)
	if err != nil {
		return nil, err
	}
	return &templateRole{name: name, version: resolved, tmpl: tmpl}, nil
}

// Known returns the registered role names in sorted order.
func Known() []string {
	out := make([]string, 0, len(registry))
	for name := range registry {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// templateRole is the shared implementation for every role: render the role's
// template against the Context. Concrete roles differ only in their template
// and version, so there is no per-role Go type.
type templateRole struct {
	name    string
	version string
	tmpl    *template.Template
}

func (r *templateRole) Name() string          { return r.name }
func (r *templateRole) PromptVersion() string { return r.version }

func (r *templateRole) Render(ctx Context) (string, error) {
	var buf strings.Builder
	if err := r.tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("rendering %s prompt: %w", r.version, err)
	}
	return buf.String(), nil
}
