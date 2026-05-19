// Package cursor is the [harness.Harness] implementation for the
// Cursor editor's agent CLI. It resolves a User scope under
// ~/.cursor/skills and (when inside a git repo) a Project scope under
// <repo>/.cursor/skills. Registers itself via harness.Register from
// init().
package cursor
