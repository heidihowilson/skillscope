// Package claudecode is the [harness.Harness] implementation for
// Anthropic's Claude Code CLI. It resolves user / project / project-local
// skill directories under ~/.claude and the repo's .claude, and also
// expands the various plugin layouts (flat, marketplace, cache) into
// read-only Plugin scopes. Registers itself via harness.Register from
// init().
package claudecode
