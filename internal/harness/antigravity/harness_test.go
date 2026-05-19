package antigravity_test

import (
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/harness/testutil"

	_ "github.com/heidihowilson/skillscope/internal/harness/antigravity"
)

// TestScopesResolve guards the contract: given a $HOME (and optionally a
// repo root), the antigravity harness returns exactly the documented
// scope paths, kinds, and ReadOnly flags. A typo in the path-join would
// flip the assertion immediately.
func TestScopesResolve(t *testing.T) {
	home := testutil.WithFakeHome(t, map[string]string{
		".antigravity/skills/ag-skill/SKILL.md": "---\nname: ag-skill\n---\n",
	})
	repo := t.TempDir()

	// Look up the antigravity harness from the global registry rather than
	// constructing a private value — the registry path is what the app
	// actually uses, so the test exercises the same surface.
	var ag harness.Harness
	for _, h := range harness.All() {
		if h.ID() == "antigravity" {
			ag = h
		}
	}
	if ag == nil {
		t.Fatal("antigravity harness not registered")
	}

	// Identity sanity check (Name/Color are surfaced in the TUI; cheap to
	// pin so a rename doesn't slip past unnoticed).
	if ag.Name() != "Antigravity" {
		t.Errorf("Name() = %q, want %q", ag.Name(), "Antigravity")
	}
	if ag.Color() == "" {
		t.Error("Color() is empty; harness must declare a color for the TUI")
	}

	tests := []struct {
		name     string
		ctx      harness.Context
		wantUser string
		wantProj string // empty -> expect no project scope
	}{
		{
			name:     "user only (no repo)",
			ctx:      harness.Context{HomeDir: home},
			wantUser: filepath.Join(home, ".antigravity", "skills"),
		},
		{
			name:     "user + project",
			ctx:      harness.Context{HomeDir: home, RepoRoot: repo},
			wantUser: filepath.Join(home, ".antigravity", "skills"),
			wantProj: filepath.Join(repo, ".antigravity", "skills"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scopes := ag.Scopes(tc.ctx)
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
