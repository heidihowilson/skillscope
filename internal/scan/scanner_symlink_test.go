package scan_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

// TestScannerRefusesSymlinkedSkill guards against silently following symlinks
// when walking a scope. A symlinked SKILL.md pointing outside the scope root
// must never be returned — that path is how a hostile skill could trick the
// preview/diff into reading arbitrary files.
func TestScannerRefusesSymlinkedSkill(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation on Windows requires elevation")
	}

	tmp := t.TempDir()
	scopeRoot := filepath.Join(tmp, "scope")
	outside := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(filepath.Join(scopeRoot, "real-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}

	realFile := filepath.Join(scopeRoot, "real-skill", "SKILL.md")
	if err := os.WriteFile(realFile, []byte("---\nname: real-skill\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Plant a real file outside the scope and a symlink to it inside.
	outsideFile := filepath.Join(outside, "target.md")
	if err := os.WriteFile(outsideFile, []byte("---\nname: evil\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(scopeRoot, "linky"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(scopeRoot, "linky", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	s := scan.Scanner{Harnesses: []harness.Harness{stubHarness{scopeRoot: scopeRoot}}}
	skills := s.Scan(t.Context(), harness.Context{})

	if len(skills) != 1 {
		t.Fatalf("expected exactly 1 skill (real-skill), got %d: %+v", len(skills), skillNames(skills))
	}
	if skills[0].Name != "real-skill" {
		t.Errorf("expected real-skill, got %q", skills[0].Name)
	}
}

func skillNames(recs []scan.SkillRecord) []string {
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = r.Name
	}
	return out
}

// stubHarness exposes one scope rooted at a test-controlled directory.
type stubHarness struct{ scopeRoot string }

func (stubHarness) ID() string            { return "stub" }
func (stubHarness) Name() string          { return "stub" }
func (stubHarness) Color() lipgloss.Color { return lipgloss.Color("#000000") }
func (h stubHarness) Scopes(_ harness.Context) []harness.Scope {
	return []harness.Scope{{
		Harness: "stub",
		Kind:    harness.User,
		Path:    h.scopeRoot,
	}}
}
