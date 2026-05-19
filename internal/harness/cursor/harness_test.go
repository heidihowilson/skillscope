package cursor_test

import (
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/harness/testutil"

	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
)

// TestScopesResolve pins the cursor harness's path layout: ~/.cursor/skills
// for user scope, <repo>/.cursor/skills for project scope, no plugin scope.
func TestScopesResolve(t *testing.T) {
	home := testutil.WithFakeHome(t, map[string]string{
		".cursor/skills/cursor-skill/SKILL.md": "---\nname: cursor-skill\n---\n",
	})
	repo := t.TempDir()

	var cu harness.Harness
	for _, h := range harness.All() {
		if h.ID() == "cursor" {
			cu = h
		}
	}
	if cu == nil {
		t.Fatal("cursor harness not registered")
	}

	if cu.Name() != "Cursor" {
		t.Errorf("Name() = %q, want %q", cu.Name(), "Cursor")
	}
	if cu.Color() == "" {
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
			wantUser: filepath.Join(home, ".cursor", "skills"),
		},
		{
			name:     "user + project",
			ctx:      harness.Context{HomeDir: home, RepoRoot: repo},
			wantUser: filepath.Join(home, ".cursor", "skills"),
			wantProj: filepath.Join(repo, ".cursor", "skills"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scopes := cu.Scopes(tc.ctx)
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
