package codex_test

import (
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/harness/testutil"

	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
)

// TestScopesResolve pins the codex harness's path layout: ~/.codex/skills
// for user scope, <repo>/.codex/skills for project scope, no plugin scope.
func TestScopesResolve(t *testing.T) {
	home := testutil.WithFakeHome(t, map[string]string{
		".codex/skills/foo/SKILL.md": "---\nname: foo\n---\n",
	})
	repo := t.TempDir()

	var cx harness.Harness
	for _, h := range harness.All() {
		if h.ID() == "codex" {
			cx = h
		}
	}
	if cx == nil {
		t.Fatal("codex harness not registered")
	}

	if cx.Name() != "Codex CLI" {
		t.Errorf("Name() = %q, want %q", cx.Name(), "Codex CLI")
	}
	if cx.Color() == "" {
		t.Error("Color() is empty; harness must declare a color for the TUI")
	}

	tests := []struct {
		name     string
		ctx      harness.Context
		wantUser string
		wantProj string
	}{
		{
			name:     "user only (no repo)",
			ctx:      harness.Context{HomeDir: home},
			wantUser: filepath.Join(home, ".codex", "skills"),
		},
		{
			name:     "user + project",
			ctx:      harness.Context{HomeDir: home, RepoRoot: repo},
			wantUser: filepath.Join(home, ".codex", "skills"),
			wantProj: filepath.Join(repo, ".codex", "skills"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scopes := cx.Scopes(tc.ctx)
			testutil.AssertScope(t, scopes, tc.wantUser, harness.User, false)
			if tc.wantProj != "" {
				testutil.AssertScope(t, scopes, tc.wantProj, harness.Project, false)
				if len(scopes) != 2 {
					t.Errorf("got %d scopes, want 2: %+v", len(scopes), scopes)
				}
			} else {
				if len(scopes) != 1 {
					t.Errorf("got %d scopes, want 1: %+v", len(scopes), scopes)
				}
			}
		})
	}
}
