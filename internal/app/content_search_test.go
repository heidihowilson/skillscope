package app

import (
	"crypto/sha256"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/search"
)

func contentRec(path, name, harnessID string, kind harness.ScopeKind, raw string) scan.SkillRecord {
	r := scan.SkillRecord{
		Name: name,
		Path: path,
		Raw:  raw,
		Body: raw,
		// House rule (CLAUDE.md): all scope paths flow through
		// filepath.Join — even in tests, since hardcoded `/` separators
		// have historically broken the Windows build.
		Scope: harness.Scope{Harness: harnessID, Kind: kind, Path: filepath.Join("/scope", harnessID)},
	}
	r.Hash = sha256.Sum256([]byte(raw))
	return r
}

func contentSearchModel() *Model {
	m := NewModel(harness.Context{})
	m.Skills = []scan.SkillRecord{
		contentRec("/a", "alpha", "claude-code", harness.User, "intro\nkubectl apply\nkubectl get"),
		contentRec("/b", "beta", "codex", harness.User, "nothing relevant here"),
		contentRec("/c", "gamma", "cursor", harness.Project, "kubectl debug pod\nfoo"),
		contentRec("/d", "delta", "opencode", harness.User, "kubectl rollout\nkubectl restart\nkubectl logs"),
	}
	return m
}

func TestFilteredSkills_ContentSearchFiltersAndOrders(t *testing.T) {
	m := contentSearchModel()
	m.SearchQuery = "kubectl"
	got := m.FilteredSkills()

	if len(got) != 3 {
		t.Fatalf("expected 3 matching skills, got %d: %v", len(got), skillNamesT(got))
	}
	// Sorted by count desc → delta(3), alpha(2), gamma(1).
	if got[0].Name != "delta" {
		t.Errorf("first should be delta (3 hits), got %q", got[0].Name)
	}
	if got[2].Name != "gamma" {
		t.Errorf("last should be gamma (1 hit), got %q", got[2].Name)
	}
}

func TestFilteredSkills_ContentSearchFallsBackToFuzzy(t *testing.T) {
	// Query that doesn't appear in any Raw body but does match a name.
	// We should still get *something* back via the fuzzy fallback rather
	// than a dead-end empty list.
	m := contentSearchModel()
	m.SearchQuery = "alpha"
	got := m.FilteredSkills()
	if len(got) == 0 {
		t.Fatal("expected fuzzy-name fallback to surface 'alpha'")
	}
}

func TestMatchCount(t *testing.T) {
	m := contentSearchModel()
	m.SearchQuery = "kubectl"
	_ = m.FilteredSkills() // forces index refresh

	cases := map[string]int{
		"/a": 2,
		"/b": 0,
		"/c": 1,
		"/d": 3,
	}
	for path, want := range cases {
		got := m.MatchCount(scan.SkillRecord{Path: path})
		if got != want {
			t.Errorf("MatchCount(%s) = %d, want %d", path, got, want)
		}
	}
}

func TestHarnessMatchCounts(t *testing.T) {
	m := contentSearchModel()
	m.SearchQuery = "kubectl"
	_ = m.FilteredSkills()

	got := m.HarnessMatchCounts()
	want := map[string]int{
		"claude-code": 2,
		"cursor":      1,
		"opencode":    3,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("HarnessMatchCounts[%q] = %d, want %d", k, got[k], v)
		}
	}
	if _, present := got["codex"]; present && got["codex"] != 0 {
		t.Errorf("codex should have 0 matches, got %d", got["codex"])
	}
}

// TestHarnessMatchCounts_RespectsShadowedOnly guards a regression where
// the impact bar's totals diverged from what FilteredSkills showed: the
// bar ignored ShadowedOnly, so toggling `g` + searching displayed
// inflated counts.
func TestHarnessMatchCounts_RespectsShadowedOnly(t *testing.T) {
	// Two records with the same name but different scope precedence;
	// only the "shadowed" one survives ShadowedOnly mode.
	m := NewModel(harness.Context{})
	m.Skills = []scan.SkillRecord{
		contentRec("/wins", "alpha", "claude-code", harness.User, "kubectl apply"),
		contentRec("/loses", "alpha", "claude-code", harness.Project, "kubectl apply"),
	}
	m.SearchQuery = "kubectl"
	m.ShadowedOnly = true

	// Sanity: FilteredSkills only returns the shadowed (loser) record.
	filtered := m.FilteredSkills()
	if len(filtered) != 1 || filtered[0].Path != "/loses" {
		t.Fatalf("ShadowedOnly filter wrong: got %v", skillNamesT(filtered))
	}

	// HarnessMatchCounts must agree — 1 match, not 2.
	got := m.HarnessMatchCounts()
	if got["claude-code"] != 1 {
		t.Errorf("ShadowedOnly should yield 1 match for claude-code, got %d", got["claude-code"])
	}
}

func TestSearchKey_AltCToggleFlags(t *testing.T) {
	m := contentSearchModel()
	m.SearchActive = true
	m.SearchInput.SetValue("kubectl")
	m.SearchQuery = "kubectl"

	// alt+c should flip CaseSensitive.
	prev := m.SearchFlags.CaseSensitive
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}, Alt: true})
	if m.SearchFlags.CaseSensitive == prev {
		t.Error("alt+c did not toggle CaseSensitive")
	}
	// alt+w should flip WholeWord.
	prev = m.SearchFlags.WholeWord
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}, Alt: true})
	if m.SearchFlags.WholeWord == prev {
		t.Error("alt+w did not toggle WholeWord")
	}
	// alt+r should flip Regex.
	prev = m.SearchFlags.Regex
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}, Alt: true})
	if m.SearchFlags.Regex == prev {
		t.Error("alt+r did not toggle Regex")
	}
}

// TestGotoSearchHit_Wraps locks the ripgrep-style cycling contract:
// pressing `n` at the last hit returns to the first, and `N` at the
// first returns to the last. The previous implementation just
// delegated to Navigate, which clamps and silently stopped at edges.
func TestGotoSearchHit_Wraps(t *testing.T) {
	m := contentSearchModel()
	m.SearchQuery = "kubectl"
	// Three views with bounded row counts so Navigate has something
	// concrete to clamp against. rows=3 matches FilteredSkills, which
	// returns delta/alpha/gamma under the kubectl query.
	m.Views = []View{stubView{id: "x", name: "X", key: "1", rows: 3}}

	// Cursor at last row → forward should wrap back to 0.
	m.Cursor = 2
	m.gotoSearchHit(+1)
	if m.Cursor != 0 {
		t.Errorf("forward at end should wrap to 0, got %d", m.Cursor)
	}

	// Cursor at first row → backward should wrap to last.
	m.Cursor = 0
	m.gotoSearchHit(-1)
	if m.Cursor != 2 {
		t.Errorf("backward at start should wrap to last row (2), got %d", m.Cursor)
	}
}

func TestSearchView_RestoreOnEsc(t *testing.T) {
	m := contentSearchModel()
	// Stub a fake view set so we can switch between them. The
	// package-local stubView (defined in update_test.go) does all the
	// View-interface plumbing already; we just instantiate it with
	// distinct ids.
	m.Views = []View{stubView{id: "a", name: "A", key: "1"}, stubView{id: "b", name: "B", key: "2"}}
	m.ActiveView = 0
	m.SearchView = "b"

	// Open search, commit a query → should switch to "b".
	m.SearchActive = true
	m.SearchInput.SetValue("kubectl")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.ActiveView != 1 {
		t.Fatalf("after enter with SearchView=b, ActiveView = %d, want 1", m.ActiveView)
	}

	// Esc should clear search and restore the previous view.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.ActiveView != 0 {
		t.Errorf("Esc should restore prior view 0, got %d", m.ActiveView)
	}
}

func TestSearchFlagsParseSeedsModel(t *testing.T) {
	// Make sure the wired path from ParseFlags lands in Model the way
	// main.go expects.
	got := search.ParseFlags("cwr")
	if !got.CaseSensitive || !got.WholeWord || !got.Regex {
		t.Fatalf("ParseFlags(cwr) = %+v, want all true", got)
	}
	// Keep `strings` referenced even when only the parser path is
	// exercised — otherwise goimports keeps trying to drop it.
	_ = strings.Repeat
}
