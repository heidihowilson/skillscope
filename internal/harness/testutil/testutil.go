// Package testutil provides shared helpers for harness tests. The core
// surface every harness shares is `Scopes(ctx) []Scope` — i.e. "given a
// $HOME (and optionally a repo root), tell me where you look for skills".
// These helpers stage a synthetic $HOME and a synthetic repo root on disk
// so per-harness tests can call `Scopes` and assert against real paths
// that exist, with the platform's path separator.
package testutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
)

// WithFakeHome materialises `layout` under a fresh temp directory and
// returns that directory's path. Keys are slash-separated relative paths
// (translated via filepath.FromSlash for cross-platform safety); values
// are file contents. An empty value means "create the parent directory
// only" (i.e. a directory marker). The directory is cleaned up by
// `t.TempDir` after the test.
//
// Example:
//
//	home := testutil.WithFakeHome(t, map[string]string{
//	    ".codex/skills/foo/SKILL.md": "---\nname: foo\n---\n",
//	})
func WithFakeHome(t *testing.T, layout map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for rel, contents := range layout {
		abs := filepath.Join(home, filepath.FromSlash(rel))
		if contents == "" {
			if err := os.MkdirAll(abs, 0o755); err != nil {
				t.Fatalf("mkdir %q: %v", abs, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir parent of %q: %v", abs, err)
		}
		if err := os.WriteFile(abs, []byte(contents), 0o644); err != nil {
			t.Fatalf("write %q: %v", abs, err)
		}
	}
	return home
}

// FindScope returns the first scope matching `path` (compared via
// filepath.Clean) or nil if no such scope was returned. Tests use it to
// avoid order-coupling: callers assert *which* scopes exist, not the
// slice index they appear at.
func FindScope(scopes []harness.Scope, path string) *harness.Scope {
	want := filepath.Clean(path)
	for i := range scopes {
		if filepath.Clean(scopes[i].Path) == want {
			return &scopes[i]
		}
	}
	return nil
}

// AssertScope looks up `path` in `scopes` and asserts Kind / ReadOnly
// match. Failures are reported via t.Errorf so a single test can flag
// multiple scope mismatches in one run.
func AssertScope(t *testing.T, scopes []harness.Scope, path string, kind harness.ScopeKind, readOnly bool) {
	t.Helper()
	got := FindScope(scopes, path)
	if got == nil {
		t.Errorf("scope %q not found in %v", path, scopePaths(scopes))
		return
	}
	if got.Kind != kind {
		t.Errorf("scope %q kind = %v, want %v", path, got.Kind, kind)
	}
	if got.ReadOnly != readOnly {
		t.Errorf("scope %q ReadOnly = %v, want %v", path, got.ReadOnly, readOnly)
	}
}

func scopePaths(scopes []harness.Scope) []string {
	out := make([]string, len(scopes))
	for i, s := range scopes {
		out[i] = s.Path
	}
	return out
}
