package app

import (
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

func skill(name string) scan.SkillRecord {
	return scan.SkillRecord{Name: name, Scope: harness.Scope{Harness: "stub", Kind: harness.User}}
}

func TestFilteredSkills_FuzzyRanking(t *testing.T) {
	m := NewModel(harness.Context{})
	m.Skills = []scan.SkillRecord{
		skill("antigravity-deploy"),
		skill("git-helper"),
		skill("git-rebase-helper"),
		skill("opencode-skill"),
	}

	// Subsequence match: "gthlp" should find both git-* skills.
	m.SearchQuery = "gthlp"
	got := m.FilteredSkills()
	names := make([]string, len(got))
	for i, s := range got {
		names[i] = s.Name
	}
	if len(got) < 2 {
		t.Fatalf("expected at least 2 fuzzy matches for 'gthlp', got %d: %v", len(got), names)
	}
	for _, n := range names {
		if n != "git-helper" && n != "git-rebase-helper" {
			t.Errorf("unexpected match in 'gthlp' results: %q", n)
		}
	}

	// Closer match ranks higher: "githelp" should put git-helper before
	// git-rebase-helper (shorter intervening text → better score).
	m.SearchQuery = "githelp"
	got = m.FilteredSkills()
	if len(got) < 2 {
		t.Fatalf("expected at least 2 matches for 'githelp', got %d", len(got))
	}
	if got[0].Name != "git-helper" {
		t.Errorf("expected git-helper first for 'githelp', got %q (full order: %v)", got[0].Name, skillNamesT(got))
	}
}

func TestFilteredSkills_EmptyQueryKeepsOrder(t *testing.T) {
	m := NewModel(harness.Context{})
	m.Skills = []scan.SkillRecord{skill("alpha"), skill("beta"), skill("gamma")}
	got := m.FilteredSkills()
	if len(got) != 3 || got[0].Name != "alpha" || got[2].Name != "gamma" {
		t.Errorf("empty query should preserve order, got %v", skillNamesT(got))
	}
}

func skillNamesT(recs []scan.SkillRecord) []string {
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = r.Name
	}
	return out
}
