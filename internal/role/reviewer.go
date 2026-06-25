package role

// reviewer: given a diff, produce structured findings (severity, file, line,
// suggestion) and a trailing VERDICT line.
func init() { register("reviewer", "reviewer/v1") }
