// Package scan walks the [harness.Scope] directories registered by every
// harness, parses the SKILL.md files it finds, and returns
// [SkillRecord] values for the rest of the app to display.
//
// [Scanner].Scan fans out one goroutine per scope, walks one level deep
// under each Scope.Path looking for */SKILL.md, and merges the results.
// Frontmatter parsing is tolerant — a broken YAML block records a
// ParseErr on the record rather than killing the scan, and oversized
// files (see [MaxSkillBytes]) are refused before they hit memory.
// Symlinked SKILL.md files are stat'd with os.Lstat and skipped — the
// scanner never follows symlinks out of a scope root.
//
// [FindRepoRoot] is the helper main uses to build harness.Context.RepoRoot;
// it walks up from a directory looking for a real .git directory (rejecting
// symlinks for the same scope-escape reason).
//
// [Watch] installs a debounced fsnotify watcher on every scope dir for
// --watch mode; the event loop turns each tick into a rescan.
//
// [DumpJSON] is the back-end for skillscope --json — the same scan
// output, serialized for non-TUI consumers (CI checks, completion
// scripts, agentic tooling that wants structured data instead of a TUI).
package scan
