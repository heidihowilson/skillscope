package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/ui"
)

// strip colour for any tests that compare rendered output substring-wise.
// Set once at init; lipgloss reads the profile lazily so this is safe to
// do alongside other tests in the package.
func init() {
	lipgloss.SetColorProfile(termenv.Ascii)
}

// --- fixture --------------------------------------------------------------

// stubView is a no-op view used to populate m.Views without dragging in
// the real view packages (which would create an import cycle: app → view
// → app). It exposes a counter so we can assert Navigate was called.
type stubView struct {
	id, name, key string
	navCalls      *int
	rows          int // how many "rows" this view exposes for cursor clamping
}

func (s stubView) ID() string                                 { return s.id }
func (s stubView) Name() string                               { return s.name }
func (s stubView) KeyHint() string                            { return s.key }
func (s stubView) Init(_ *Model) tea.Cmd                      { return nil }
func (s stubView) Update(_ *Model, _ tea.Msg) (View, tea.Cmd) { return s, nil }
func (s stubView) Render(_ *Model, _, _ int) string           { return "stub:" + s.id }
func (s stubView) Navigate(m *Model, dir int) {
	if s.navCalls != nil {
		*s.navCalls++
	}
	if s.rows == 0 {
		m.Cursor = 0
		return
	}
	m.Cursor += dir
	if m.Cursor < 0 {
		m.Cursor = 0
	}
	if m.Cursor >= s.rows {
		m.Cursor = s.rows - 1
	}
}
func (s stubView) Selected(m *Model) *scan.SkillRecord {
	if m.Cursor < 0 || m.Cursor >= len(m.Skills) {
		return nil
	}
	out := m.Skills[m.Cursor]
	return &out
}

// stubHarness mirrors viewtest.stubHarness but lives in this package to
// keep this test file self-contained and avoid widening the export surface.
type stubHarness struct{ id string }

func (s stubHarness) ID() string                               { return s.id }
func (s stubHarness) Name() string                             { return s.id }
func (s stubHarness) Color() lipgloss.Color                    { return lipgloss.Color("#888888") }
func (s stubHarness) Scopes(_ harness.Context) []harness.Scope { return nil }

func newFullModel(t *testing.T) (*Model, *int) {
	t.Helper()
	nav := new(int)
	m := NewModel(harness.Context{})
	m.Width = 100
	m.Height = 30
	m.Harnesses = []harness.Harness{
		stubHarness{"claude-code"},
		stubHarness{"codex"},
		stubHarness{"cursor"},
	}
	m.Skills = []scan.SkillRecord{
		{Name: "alpha", Description: "first", Path: "/tmp/a", Scope: harness.Scope{Harness: "claude-code", Kind: harness.User, Path: "/tmp/u"}},
		{Name: "alpha", Description: "first proj", Path: "/tmp/ap", Scope: harness.Scope{Harness: "claude-code", Kind: harness.Project, Path: "/tmp/p"}},
		{Name: "beta", Description: "second", Path: "/tmp/b", Scope: harness.Scope{Harness: "codex", Kind: harness.User, Path: "/tmp/c"}},
		{Name: "gamma", Description: "third", Path: "/tmp/g", Scope: harness.Scope{Harness: "cursor", Kind: harness.Project, Path: "/tmp/cr"}},
	}
	m.Views = []View{
		stubView{id: "matrix", name: "Matrix", key: "1", navCalls: nav, rows: len(m.Skills)},
		stubView{id: "tree", name: "Tree", key: "2", navCalls: nav, rows: len(m.Skills)},
		stubView{id: "diff", name: "Diff", key: "3", navCalls: nav, rows: len(m.Skills)},
	}
	return m, nav
}

func keyMsg(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// --- Update message tests -------------------------------------------------

func TestUpdate_WindowSizeMsg(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 50})
	if m.Width != 140 || m.Height != 50 {
		t.Errorf("WindowSize not applied: got %dx%d", m.Width, m.Height)
	}
}

func TestUpdate_ScanDoneMsg(t *testing.T) {
	m, _ := newFullModel(t)
	m.Loading = true
	newSkills := []scan.SkillRecord{{Name: "x", Scope: harness.Scope{Harness: "codex", Kind: harness.User}}}
	m.Update(ScanDoneMsg{Skills: newSkills})
	if m.Loading {
		t.Error("Loading should be cleared after ScanDoneMsg")
	}
	if len(m.Skills) != 1 || m.Skills[0].Name != "x" {
		t.Errorf("Skills not replaced: %v", m.Skills)
	}
	if m.Cursor != 0 {
		t.Errorf("Cursor not reset on rescan, got %d", m.Cursor)
	}
}

func TestUpdate_WatchTriggerMsg(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(WatchTriggerMsg{})
	if !m.Loading {
		t.Error("WatchTriggerMsg should set Loading=true")
	}
	if !strings.Contains(m.StatusMsg, "rescan") {
		t.Errorf("expected rescan status, got %q", m.StatusMsg)
	}
}

func TestUpdate_PreviewRenderedMsg(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(PreviewRenderedMsg{Key: "abc|80", Lines: []string{"hello"}})
	// Now the cache has the key — Get with a matching rec should hit.
	// We can't easily synth a rec with matching hash, but we can assert
	// it didn't panic and the internal state moved. Easiest test: store
	// then verify nothing else changed (no Loading, etc.).
	if m.Loading {
		t.Error("PreviewRenderedMsg should not affect Loading")
	}
}

// --- key handling ---------------------------------------------------------

func TestKey_NumberSwitchesView(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("2"))
	if m.ActiveView != 1 {
		t.Errorf("after '2': ActiveView = %d, want 1", m.ActiveView)
	}
	m.Update(keyMsg("3"))
	if m.ActiveView != 2 {
		t.Errorf("after '3': ActiveView = %d, want 2", m.ActiveView)
	}
	// Out-of-range number is a no-op (no panic, no change).
	m.Update(keyMsg("9"))
	if m.ActiveView != 2 {
		t.Errorf("after '9' (out of range): ActiveView = %d, want 2", m.ActiveView)
	}
}

func TestKey_VCyclesView(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("v"))
	if m.ActiveView != 1 {
		t.Errorf("after 'v': ActiveView = %d, want 1", m.ActiveView)
	}
	m.Update(keyMsg("V"))
	if m.ActiveView != 0 {
		t.Errorf("after 'V': ActiveView = %d, want 0", m.ActiveView)
	}
	// V at view 0 wraps around backward.
	m.Update(keyMsg("V"))
	if m.ActiveView != 2 {
		t.Errorf("after second 'V': ActiveView = %d, want 2 (wrap)", m.ActiveView)
	}
}

func TestKey_ArrowsNavigate(t *testing.T) {
	m, nav := newFullModel(t)
	*nav = 0
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if *nav != 1 {
		t.Errorf("down: nav calls = %d, want 1", *nav)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if *nav != 2 {
		t.Errorf("up: nav calls = %d, want 2", *nav)
	}
}

func TestKey_JKNavigate(t *testing.T) {
	m, nav := newFullModel(t)
	*nav = 0
	m.Update(keyMsg("j"))
	m.Update(keyMsg("j"))
	m.Update(keyMsg("k"))
	if *nav != 3 {
		t.Errorf("j/k: nav calls = %d, want 3", *nav)
	}
	// Resetting PreviewScroll on cursor move.
	m.PreviewScroll = 99
	m.Update(keyMsg("j"))
	if m.PreviewScroll != 0 {
		t.Errorf("PreviewScroll should reset on cursor move, got %d", m.PreviewScroll)
	}
}

func TestKey_SlashOpensSearch(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("/"))
	if !m.SearchActive {
		t.Error("'/' should activate search")
	}
	if !m.SearchInput.Focused() {
		t.Error("search input should be focused")
	}
}

func TestKey_SearchFlow(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("/"))
	// Type "alp" into the search input.
	for _, r := range "alp" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if m.SearchInput.Value() != "alp" {
		t.Errorf("search value = %q, want %q", m.SearchInput.Value(), "alp")
	}
	if m.SearchQuery != "alp" {
		t.Errorf("SearchQuery = %q, want %q", m.SearchQuery, "alp")
	}
	// Enter applies and exits search mode.
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.SearchActive {
		t.Error("Enter should exit search mode")
	}
	if m.SearchQuery != "alp" {
		t.Errorf("query lost after Enter: %q", m.SearchQuery)
	}
}

func TestKey_SearchEscClears(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("/"))
	// Esc inside search exits search and keeps current value as the query.
	m.SearchInput.SetValue("foo")
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.SearchActive {
		t.Error("Esc should exit search mode")
	}
}

func TestKey_EscClosesPreview(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewModal
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.PreviewMode != ui.PreviewOff {
		t.Errorf("Esc should close preview, got %v", m.PreviewMode)
	}
}

func TestKey_EscClearsSearchQuery(t *testing.T) {
	m, _ := newFullModel(t)
	m.SearchQuery = "abc"
	m.ShadowedOnly = true
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.SearchQuery != "" {
		t.Errorf("SearchQuery not cleared: %q", m.SearchQuery)
	}
	if m.ShadowedOnly {
		t.Error("ShadowedOnly not cleared")
	}
}

func TestKey_SpaceTogglesModal(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg(" "))
	if m.PreviewMode != ui.PreviewModal {
		t.Errorf("space should open modal, got %v", m.PreviewMode)
	}
	m.Update(keyMsg(" "))
	if m.PreviewMode != ui.PreviewOff {
		t.Errorf("second space should close modal, got %v", m.PreviewMode)
	}
}

func TestKey_PTogglesSide(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("P"))
	if m.PreviewMode != ui.PreviewSide {
		t.Errorf("P should open side panel, got %v", m.PreviewMode)
	}
	m.Update(keyMsg("P"))
	if m.PreviewMode != ui.PreviewOff {
		t.Errorf("second P should close side panel, got %v", m.PreviewMode)
	}
}

func TestKey_TabSwitchesFocus(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewSide
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.Focus != FocusPreview {
		t.Error("Tab should move focus to preview")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.Focus != FocusMain {
		t.Error("Tab again should move focus back to main")
	}
}

func TestKey_RTogglesRendered(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewSide
	if m.PreviewRendered {
		t.Fatal("initial PreviewRendered should be false")
	}
	m.Update(keyMsg("r"))
	if !m.PreviewRendered {
		t.Error("r in preview should set Rendered=true")
	}
	m.Update(keyMsg("r"))
	if m.PreviewRendered {
		t.Error("second r should toggle back to raw")
	}
	// r outside preview is a no-op.
	m.PreviewMode = ui.PreviewOff
	m.PreviewRendered = false
	m.Update(keyMsg("r"))
	if m.PreviewRendered {
		t.Error("r outside preview should not toggle Rendered")
	}
}

func TestKey_RTriggersRescan(t *testing.T) {
	m, _ := newFullModel(t)
	m.Loading = false
	m.Update(keyMsg("R"))
	if !m.Loading {
		t.Error("R should set Loading=true (kicks rescan)")
	}
}

func TestKey_QuitReturnsTeaQuit(t *testing.T) {
	m, _ := newFullModel(t)
	_, cmd := m.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("q should return a tea.Quit cmd")
	}
}

func TestKey_HelpToggle(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("?"))
	if !m.ShowHelp {
		t.Error("? should open help")
	}
	// Any key while help is open closes it.
	m.Update(keyMsg("x"))
	if m.ShowHelp {
		t.Error("any key should close help overlay")
	}
}

func TestKey_PgUpPgDnScrollsPreview(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewModal
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.PreviewScroll != 10 {
		t.Errorf("pgdn: PreviewScroll = %d, want 10", m.PreviewScroll)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if m.PreviewScroll != 0 {
		t.Errorf("pgup: PreviewScroll = %d, want 0", m.PreviewScroll)
	}
}

// --- filter cycling -------------------------------------------------------

func TestKey_FCyclesHarnessFilter(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("f"))
	if len(m.HarnessFilter) != 1 {
		t.Errorf("f should set one filter, got %v", m.HarnessFilter)
	}
	// F clears.
	m.Update(keyMsg("F"))
	if len(m.HarnessFilter) != 0 {
		t.Error("F should clear filter")
	}
}

func TestKey_SCyclesScopeFilter(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("s"))
	if !m.ScopeFilterOn {
		t.Error("s should turn on scope filter")
	}
	if m.ScopeFilter != harness.User {
		t.Errorf("first s should set User scope, got %v", m.ScopeFilter)
	}
	m.Update(keyMsg("s"))
	if m.ScopeFilter != harness.Project {
		t.Errorf("second s should advance to Project, got %v", m.ScopeFilter)
	}
}

func TestKey_GTogglesShadowed(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("g"))
	if !m.ShadowedOnly {
		t.Error("g should turn on ShadowedOnly")
	}
	m.Update(keyMsg("g"))
	if m.ShadowedOnly {
		t.Error("second g should turn off ShadowedOnly")
	}
}

// --- op overlays ----------------------------------------------------------

func TestKey_CBeginsCopy(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("c"))
	if m.OpMode != OpCopyPicker {
		t.Errorf("c should open copy picker, got %v", m.OpMode)
	}
	// Esc cancels.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.OpMode != OpNone {
		t.Errorf("Esc should cancel op, got %v", m.OpMode)
	}
}

func TestKey_MBeginsMove(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("m"))
	if m.OpMode != OpMovePicker {
		t.Errorf("m should open move picker, got %v", m.OpMode)
	}
}

func TestKey_DBeginsDelete(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("d"))
	if m.OpMode != OpDeleteConfirm {
		t.Errorf("d should open delete confirm, got %v", m.OpMode)
	}
	if !m.DeleteInput.Focused() {
		t.Error("delete input should be focused")
	}
	// Esc cancels.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.OpMode != OpNone {
		t.Error("Esc should cancel delete")
	}
}

func TestKey_DeleteWrongName(t *testing.T) {
	m, _ := newFullModel(t)
	m.Update(keyMsg("d"))
	m.DeleteInput.SetValue("not-the-name")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.DeleteMismatch {
		t.Error("wrong name should set DeleteMismatch")
	}
	if m.OpMode != OpDeleteConfirm {
		t.Error("wrong name should keep delete overlay open")
	}
}

func TestKey_CopyOpNavigation(t *testing.T) {
	m, _ := newFullModel(t)
	// Manually open an op with synthetic scopes — the real path goes through
	// AllScopes which is empty for stub harnesses.
	sk := m.Skills[0]
	m.OpSkill = &sk
	m.OpScopes = []harness.Scope{
		{Harness: "claude-code", Kind: harness.User, Path: "/tmp/u"},
		{Harness: "claude-code", Kind: harness.Project, Path: "/tmp/p"},
	}
	m.OpMode = OpCopyPicker
	m.OpCursor = 0

	m.Update(keyMsg("j"))
	if m.OpCursor != 1 {
		t.Errorf("j in op: cursor = %d, want 1", m.OpCursor)
	}
	m.Update(keyMsg("k"))
	if m.OpCursor != 0 {
		t.Errorf("k in op: cursor = %d, want 0", m.OpCursor)
	}
	// q cancels.
	m.Update(keyMsg("q"))
	if m.OpMode != OpNone {
		t.Error("q should cancel op picker")
	}
}

// --- Model helpers --------------------------------------------------------

func TestIsShadowed(t *testing.T) {
	m, _ := newFullModel(t)
	// alpha exists in both user (precedence 3) and project (precedence 2) of
	// claude-code; the project copy should be marked shadowed.
	var proj scan.SkillRecord
	for _, s := range m.Skills {
		if s.Name == "alpha" && s.Scope.Kind == harness.Project {
			proj = s
			break
		}
	}
	if !m.IsShadowed(proj) {
		t.Error("project-scope alpha should be shadowed by user-scope copy")
	}

	// beta is unique — not shadowed.
	var beta scan.SkillRecord
	for _, s := range m.Skills {
		if s.Name == "beta" {
			beta = s
			break
		}
	}
	if m.IsShadowed(beta) {
		t.Error("beta has no peer; should not be shadowed")
	}
}

func TestAllScopes_Dedup(t *testing.T) {
	m, _ := newFullModel(t)
	// stub harnesses return no scopes; AllScopes should be empty but not panic.
	scopes := m.AllScopes()
	if scopes != nil && len(scopes) != 0 {
		t.Errorf("expected no scopes from stub harnesses, got %v", scopes)
	}
}

func TestClampCursor_OutOfRange(t *testing.T) {
	m, _ := newFullModel(t)
	m.Cursor = 999
	m.ClampCursor()
	// stubView's Navigate clamps to rows-1 = 3.
	if m.Cursor != 3 {
		t.Errorf("ClampCursor: cursor = %d, want 3", m.Cursor)
	}
}

func TestFilteredSkills_HarnessFilter(t *testing.T) {
	m, _ := newFullModel(t)
	m.HarnessFilter = map[string]bool{"codex": true}
	got := m.FilteredSkills()
	if len(got) != 1 || got[0].Name != "beta" {
		t.Errorf("harness filter to codex: got %v", got)
	}
}

func TestFilteredSkills_ScopeFilter(t *testing.T) {
	m, _ := newFullModel(t)
	m.ScopeFilterOn = true
	m.ScopeFilter = harness.Project
	got := m.FilteredSkills()
	for _, r := range got {
		if r.Scope.Kind != harness.Project {
			t.Errorf("scope filter leak: %v", r)
		}
	}
	if len(got) == 0 {
		t.Error("expected at least one project-scope skill")
	}
}

func TestFilteredSkills_ShadowedOnly(t *testing.T) {
	m, _ := newFullModel(t)
	m.ShadowedOnly = true
	got := m.FilteredSkills()
	if len(got) != 1 || got[0].Scope.Kind != harness.Project {
		t.Errorf("shadowed-only should yield only the shadowed alpha, got %v", got)
	}
}

// --- View() rendering -----------------------------------------------------
//
// View() is the heaviest function in render.go. We don't golden it here
// (that's the view packages' job) but we exercise it under enough states
// to hit the major branches: normal main view, modal, side, help overlay,
// op overlay, loading, tiny terminal, search bar.

func TestView_NormalRender(t *testing.T) {
	m, _ := newFullModel(t)
	out := m.View()
	if out == "" {
		t.Error("normal View should produce non-empty output")
	}
	if !strings.Contains(out, "stub:matrix") {
		t.Errorf("normal View should embed active view's render, got %q", out)
	}
}

func TestView_TinyTerm(t *testing.T) {
	m, _ := newFullModel(t)
	m.Width = 20
	m.Height = 5
	out := m.View()
	if !strings.Contains(out, "Terminal too") {
		t.Errorf("tiny term should show warning, got %q", out)
	}
}

func TestView_Loading(t *testing.T) {
	m, _ := newFullModel(t)
	m.Loading = true
	out := m.View()
	if !strings.Contains(out, "scanning") {
		t.Errorf("loading View should show scanning, got %q", out)
	}
}

func TestView_HelpOverlay(t *testing.T) {
	m, _ := newFullModel(t)
	m.ShowHelp = true
	out := m.View()
	if !strings.Contains(out, "help") && !strings.Contains(out, "Help") {
		t.Errorf("help View should show 'help', got %q", out)
	}
}

func TestView_ModalPreview(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewModal
	out := m.View()
	if out == "" {
		t.Error("modal preview View should produce output")
	}
}

func TestView_SidePreview(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewSide
	out := m.View()
	if out == "" {
		t.Error("side preview View should produce output")
	}
}

func TestView_SearchActive(t *testing.T) {
	m, _ := newFullModel(t)
	m.SearchActive = true
	m.SearchInput.SetValue("foo")
	out := m.View()
	if !strings.Contains(out, "foo") {
		t.Errorf("search-active View should show query in search bar, got %q", out)
	}
}

func TestView_OpOverlay(t *testing.T) {
	for _, mode := range []OpMode{OpCopyPicker, OpMovePicker, OpDeleteConfirm} {
		m, _ := newFullModel(t)
		sk := m.Skills[0]
		m.OpSkill = &sk
		m.OpScopes = []harness.Scope{{Harness: "claude-code", Kind: harness.User, Path: "/tmp/u"}}
		m.OpMode = mode
		out := m.View()
		if out == "" {
			t.Errorf("op mode %v View should produce output", mode)
		}
	}
}

// --- writableScopes -------------------------------------------------------

func TestWritableScopes(t *testing.T) {
	scopes := []harness.Scope{
		{Path: "/a", ReadOnly: false},
		{Path: "/b", ReadOnly: true},
		{Path: "/c", ReadOnly: false},
	}
	out := writableScopes(scopes)
	if len(out) != 2 {
		t.Errorf("got %d writable scopes, want 2", len(out))
	}
	for _, s := range out {
		if s.ReadOnly {
			t.Errorf("writableScopes leaked read-only scope: %v", s)
		}
	}
}

// --- previewWidth/isScrollingPreview --------------------------------------

func TestPreviewWidth_PerMode(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewModal
	if w := m.previewWidth(); w <= 0 {
		t.Errorf("modal previewWidth = %d, want > 0", w)
	}
	m.PreviewMode = ui.PreviewSide
	if w := m.previewWidth(); w <= 0 {
		t.Errorf("side previewWidth = %d, want > 0", w)
	}
	m.PreviewMode = ui.PreviewOff
	if w := m.previewWidth(); w != m.Width {
		t.Errorf("off previewWidth = %d, want %d", w, m.Width)
	}
}

func TestIsScrollingPreview(t *testing.T) {
	m, _ := newFullModel(t)
	m.PreviewMode = ui.PreviewModal
	if !m.isScrollingPreview() {
		t.Error("modal should always scroll preview")
	}
	m.PreviewMode = ui.PreviewSide
	m.Focus = FocusMain
	if m.isScrollingPreview() {
		t.Error("side + main focus should NOT scroll preview")
	}
	m.Focus = FocusPreview
	if !m.isScrollingPreview() {
		t.Error("side + preview focus should scroll preview")
	}
	m.PreviewMode = ui.PreviewOff
	if m.isScrollingPreview() {
		t.Error("off should never scroll preview")
	}
}
