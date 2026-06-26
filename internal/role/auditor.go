package role

// auditor: given whole files (not a diff), produce a full-code review —
// cross-cutting design issues as well as line-level findings.
func init() { register("auditor", "auditor/v1") }
