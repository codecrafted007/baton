// Package prompts holds baton's prompt templates and embeds them into the
// binary. The templates live next to this file (one directory per role) so
// they are visible and reviewable as the product they are, while still being
// shipped inside the binary — go:embed can only reach files in this package's
// own directory tree, which is why the embed lives here rather than in
// internal/prompt.
package prompts

import "embed"

//go:embed reviewer explainer ask auditor
var FS embed.FS
