// Package opencode is the [harness.Harness] implementation for the
// OpenCode CLI. It resolves a User scope under
// ~/.config/opencode/skills and (when inside a git repo) a Project
// scope under <repo>/.opencode/skills. Registers itself via
// harness.Register from init().
package opencode
