// Package hits is skillscope's ripgrep-style match list — viz C from
// the search spec. Rows are `scope/harness · skill-name · L<line>
// matched line with the term highlighted`. Sorted by hit count
// descending, then by harness id and scope kind. When no search is
// active the view explains itself rather than rendering an empty
// pane.
//
// Like every view this is a single-file plugin registered via
// app.RegisterView in init(); cmd/skillscope/main.go imports the
// package for its side effect.
package hits

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/search"
	"github.com/heidihowilson/skillscope/internal/ui"
)

type v struct{}

func (v) ID() string      { return "hits" }
func (v) Name() string    { return "Hits" }
func (v) KeyHint() string { return "4" }

func (v) Init(m *app.Model) tea.Cmd { return nil }

func (vv v) Update(m *app.Model, msg tea.Msg) (app.View, tea.Cmd) {
	return vv, nil
}

// row is one displayable match row: a back-pointer to the source
// SkillRecord plus the specific Match within it.
type row struct {
	rec   scan.SkillRecord
	match search.Match
}

// rows builds the flattened list of matches across all in-scope skills
// for the current query, ordered by (skill total hits desc, scope kind,
// harness id, line number) so the most "interesting" skill bubbles to
// the top while remaining rows of the same skill stay grouped.
//
// FilteredSkills is already deduplicated and pre-sorted by hit count;
// we just walk it and expand each record's per-line matches.
func rows(m *app.Model) []row {
	if !m.SearchActiveContent() {
		return nil
	}
	skills := m.FilteredSkills()
	out := make([]row, 0, len(skills))
	for _, sk := range skills {
		res := m.MatchResult(sk)
		for _, mm := range res.Matches {
			out = append(out, row{rec: sk, match: mm})
		}
	}
	// FilteredSkills already orders by hit count; within a record the
	// matches are emitted in source-line order, which is what users
	// expect from a ripgrep-style list. No further sort needed.
	return out
}

func (vv v) Navigate(m *app.Model, dir int) {
	rs := rows(m)
	if len(rs) == 0 {
		m.Cursor = 0
		return
	}
	m.Cursor += dir
	if m.Cursor < 0 {
		m.Cursor = 0
	}
	if m.Cursor >= len(rs) {
		m.Cursor = len(rs) - 1
	}
}

// Selected returns the SkillRecord at the cursored row. The match's
// Line is stored in the Model so the preview can scroll to it.
func (vv v) Selected(m *app.Model) *scan.SkillRecord {
	rs := rows(m)
	if len(rs) == 0 || m.Cursor < 0 || m.Cursor >= len(rs) {
		return nil
	}
	r := rs[m.Cursor]
	out := r.rec
	return &out
}

func (vv v) Hints(m *app.Model) []ui.ActionHint {
	if !m.SearchActiveContent() {
		return []ui.ActionHint{
			{Key: "/", Label: "search to populate"},
		}
	}
	return []ui.ActionHint{
		{Key: "↑↓", Label: "row"},
		{Key: "Enter", Label: "preview at line"},
		{Key: "n/N", Label: "next/prev hit"},
		{Key: "Space", Label: "preview"},
	}
}

// emptyState is what we render when no search is active. The view
// has to render *something* — leaving the pane blank looked broken in
// early testing.
func emptyState(width, height int, hasSkills bool) string {
	lines := []string{
		ui.BoldStyle.Render("hits"),
		"",
		ui.DimStyle.Render("  Press / to start a content search."),
	}
	if !hasSkills {
		lines = append(lines, "", ui.DimStyle.Render("  (no skills in scope to search)"))
	}
	content := strings.Join(lines, "\n")
	return lipgloss.NewStyle().Width(width).Height(height).Render(content)
}

func (vv v) Render(m *app.Model, width, height int) string {
	if !m.SearchActiveContent() {
		return emptyState(width, height, len(m.Skills) > 0)
	}

	rs := rows(m)
	if len(rs) == 0 {
		empty := []string{
			ui.BoldStyle.Render("hits"),
			ui.DimStyle.Render(strings.Repeat("─", width)),
			"",
			ui.DimStyle.Render(fmt.Sprintf("  no matches for %q", m.SearchQuery)),
		}
		return lipgloss.NewStyle().Width(width).Height(height).Render(strings.Join(empty, "\n"))
	}

	if m.Cursor >= len(rs) {
		m.Cursor = len(rs) - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}

	// Column widths.
	scopeW := computeScopeColumn(rs)
	nameW := computeNameColumn(rs)
	if scopeW+nameW+12 > width-4 {
		// Compress proportionally so the snippet column still has room.
		over := (scopeW + nameW + 12) - (width - 4)
		if scopeW > 18 {
			take := over / 2
			if take > scopeW-18 {
				take = scopeW - 18
			}
			scopeW -= take
			over -= take
		}
		if over > 0 && nameW > 12 {
			take := over
			if take > nameW-12 {
				take = nameW - 12
			}
			nameW -= take
		}
	}
	snippetW := width - scopeW - nameW - 12
	if snippetW < 10 {
		snippetW = 10
	}

	header := fmt.Sprintf(" %-*s %-*s  %-5s  %s", scopeW, "scope", nameW, "skill", "line", "match")
	header = ui.BoldStyle.Render(header)
	rule := ui.DimStyle.Render(strings.Repeat("─", width))

	// Scroll window — keep the cursor visible.
	maxBody := height - 2
	if maxBody < 1 {
		maxBody = 1
	}
	start := 0
	if m.Cursor >= maxBody {
		start = m.Cursor - maxBody + 1
	}
	end := start + maxBody
	if end > len(rs) {
		end = len(rs)
	}

	matcher := matcherFor(m)

	var body []string
	for i := start; i < end; i++ {
		r := rs[i]
		scope := truncate(fmt.Sprintf("%s/%s", r.rec.Scope.Harness, r.rec.Scope.Kind), scopeW)
		name := truncate(r.rec.Name, nameW)
		snippet := renderSnippet(r.match, matcher, snippetW)
		line := fmt.Sprintf(" %-*s %-*s  %-5s  %s",
			scopeW, scope,
			nameW, name,
			fmt.Sprintf("L%d", r.match.Line),
			snippet,
		)
		if i == m.Cursor {
			line = ui.SelectedStyle.Width(width).Render(line)
		}
		body = append(body, line)
	}

	out := []string{header, rule}
	out = append(out, body...)
	return strings.Join(out, "\n")
}

// matcherFor returns the compiled matcher for the current query, or
// nil. The hits view re-uses it to highlight matches inside the
// snippet column without re-compiling per row.
func matcherFor(m *app.Model) *search.Matcher {
	if m.SearchIndex == nil {
		return nil
	}
	return m.SearchIndex.Matcher()
}

// renderSnippet centers the matched columns inside a fixed-width
// snippet, with the match itself underlined+bold so it pops at a
// glance. Lines wider than snippetW get an ellipsis trim that keeps
// at least one match visible.
func renderSnippet(mm search.Match, matcher *search.Matcher, snippetW int) string {
	line := strings.TrimRight(mm.Text, "\r\n")
	// Strip any tab/leading whitespace so the column doesn't waste cells.
	line = strings.TrimLeft(line, "\t ")

	// Trim to width centred on the first match position. Recompute the
	// match offset relative to the trim window so highlighting still
	// lines up after the cut.
	col := mm.Col
	if col > len(line) {
		col = len(line)
	}
	trimStart := 0
	if len(line) > snippetW {
		// Keep ~1/3 of the window before the match, the rest after.
		want := col - snippetW/3
		if want < 0 {
			want = 0
		}
		if want+snippetW > len(line) {
			want = len(line) - snippetW
			if want < 0 {
				want = 0
			}
		}
		trimStart = want
		line = line[trimStart:]
		if len(line) > snippetW {
			line = line[:snippetW-1] + "…"
		}
	}

	// Apply highlight ranges. Re-running the matcher against the
	// already-trimmed snippet is the simplest way to find all
	// in-window highlights, including any second matches on the same
	// line, without keeping a parallel offset table.
	if matcher == nil {
		return line
	}
	ranges := matcher.MatchString(line)
	if len(ranges) == 0 {
		return line
	}
	hi := lipgloss.NewStyle().Bold(true).Underline(true).Foreground(ui.ColorAccent)
	var b strings.Builder
	cur := 0
	for _, p := range ranges {
		if p[0] < cur {
			continue
		}
		if p[0] > cur {
			b.WriteString(line[cur:p[0]])
		}
		b.WriteString(hi.Render(line[p[0]:p[1]]))
		cur = p[1]
	}
	if cur < len(line) {
		b.WriteString(line[cur:])
	}
	return b.String()
}

func computeScopeColumn(rs []row) int {
	w := 8
	for _, r := range rs {
		l := len(r.rec.Scope.Harness) + 1 + len(r.rec.Scope.Kind.String())
		if l > w {
			w = l
		}
	}
	if w > 32 {
		w = 32
	}
	return w
}

func computeNameColumn(rs []row) int {
	w := 8
	for _, r := range rs {
		if l := len(r.rec.Name); l > w {
			w = l
		}
	}
	if w > 28 {
		w = 28
	}
	return w
}

// CursorRows exposes the flattened row list for callers that need it
// (e.g. the preview-modal jump-to-line, which reads the match
// associated with the current hits-view cursor). Returns nil for
// non-hits views.
func CursorRows(m *app.Model) []search.Match {
	rs := rows(m)
	out := make([]search.Match, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.match)
	}
	return out
}

// CursorMatch returns the Match at the hits view's current cursor, or
// the zero Match when none. Used by the preview-modal to jump to the
// hit line on Enter.
func CursorMatch(m *app.Model) (search.Match, bool) {
	rs := rows(m)
	if len(rs) == 0 || m.Cursor < 0 || m.Cursor >= len(rs) {
		return search.Match{}, false
	}
	return rs[m.Cursor].match, true
}

func truncate(s string, w int) string {
	if len(s) <= w {
		return s
	}
	if w <= 1 {
		return s[:w]
	}
	return s[:w-1] + "…"
}

func init() { app.RegisterView(v{}) }
