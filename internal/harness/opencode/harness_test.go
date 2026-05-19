package opencode_test

import (
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/harness/testutil"

	_ "github.com/heidihowilson/skillscope/internal/harness/opencode"
)

// TestScopesResolve pins OpenCode's path layout — note it's asymmetric:
// user scope lives under ~/.config/opencode/skills (XDG-style) while
// project scope lives at <repo>/.opencode/skills. That asymmetry is the
// most-likely typo target, so the test pins both explicitly.
func TestScopesResolve(t *testing.T) {
	home := testutil.WithFakeHome(t, map[string]string{
		".config/opencode/skills/oc-skill/SKILL.md": "---\nname: oc-skill\n---\n",
	})
	repo := t.TempDir()

	var oc harness.Harness
	for _, h := range harness.All() {
		if h.ID() == "opencode" {
			oc = h
		}
	}
	if oc == nil {
		t.Fatal("opencode harness not registered")
	}

	if oc.Name() != "OpenCode" {
		t.Errorf("Name() = %q, want %q", oc.Name(), "OpenCode")
	}
	if oc.Color() == "" {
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
			wantUser: filepath.Join(home, ".config", "opencode", "skills"),
		},
		{
			name:     "user + project (asymmetric layout)",
			ctx:      harness.Context{HomeDir: home, RepoRoot: repo},
			wantUser: filepath.Join(home, ".config", "opencode", "skills"),
			wantProj: filepath.Join(repo, ".opencode", "skills"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scopes := oc.Scopes(tc.ctx)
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
