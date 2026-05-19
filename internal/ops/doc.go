// Package ops is the only package that writes to disk. It exposes
// [Copy], [Move], and [Delete] over [scan.SkillRecord] values targeted at
// [harness.Scope] destinations.
//
// Every entry point enforces the same invariant up front: a scope with
// ReadOnly=true (plugin scopes today) is refused, with an error that
// names the path. Move prefers os.Rename and falls back to copy + delete
// across filesystems. Symlinks on the source side are stat'd with
// os.Lstat and refused, so a malicious symlink in a scope directory
// can't trick ops into writing outside the scope root.
//
// The app's Update loop dispatches a rescan after every successful op
// so the UI reflects the change without a manual refresh.
package ops
