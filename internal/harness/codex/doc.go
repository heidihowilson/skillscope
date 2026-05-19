// Package codex is the [harness.Harness] implementation for OpenAI's
// Codex CLI. It resolves a User scope under ~/.codex/skills and (when
// inside a git repo) a Project scope under <repo>/.codex/skills.
// Registers itself via harness.Register from init().
package codex
