// Package harness defines the plugin contract for a single agentic-CLI
// tool's skill conventions and the global registry that lists them.
//
// The contract is intentionally small: a [Harness] implementation
// answers ID / Name / Color and resolves a [Context] (CWD, RepoRoot,
// HomeDir) into a slice of [Scope] values — one per root directory it
// wants the scanner to walk. ScopeKind classifies each scope (User /
// Project / ProjectLocal / Plugin) and Scope.ReadOnly marks scopes that
// must reject Copy / Move / Delete in package ops.
//
// Each harness implementation lives in its own subpackage
// (claudecode, codex, cursor, opencode, antigravity) and registers
// itself via [Register] from init(). The binary wires them in with
// blank imports in cmd/skillscope/main.go; there's no central switch
// statement or factory map. Consumers (the scanner, the model) read
// the registry with [All].
package harness
