// Package antigravity is the [harness.Harness] implementation for
// Google's Antigravity CLI. It resolves a User scope under
// ~/.antigravity/skills and (when inside a git repo) a Project scope
// under <repo>/.antigravity/skills. Registers itself via
// harness.Register from init().
package antigravity
