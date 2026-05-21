package ui_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/heidihowilson/skillscope/internal/search"
	"github.com/heidihowilson/skillscope/internal/ui"
)

func init() {
	// Strip ANSI from highlight output so byte-equality checks are
	// portable across CI environments that detect different color
	// profiles. The package-level color profile is restored by Go's
	// process isolation when this test binary exits.
	lipgloss.SetColorProfile(termenv.Ascii)
}

func TestMatchLinesIdentifiesAllHits(t *testing.T) {
	lines := []string{
		"first line no match",
		"second has kubectl in it",
		"third blank",
		"fourth kubectl twice kubectl",
	}
	matcher, err := search.Compile(search.Query{Text: "kubectl"})
	if err != nil {
		t.Fatal(err)
	}
	got := ui.MatchLines(lines, matcher)
	want := []int{1, 3}
	if len(got) != len(want) {
		t.Fatalf("MatchLines got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("MatchLines[%d] = %d, want %d", i, got[i], want[i])
		}
	}
}

func TestMatchLinesNilMatcher(t *testing.T) {
	if ui.MatchLines([]string{"any"}, nil) != nil {
		t.Error("nil matcher should produce no hits")
	}
}

func TestHighlightMatchesPreservesOrder(t *testing.T) {
	matcher, err := search.Compile(search.Query{Text: "foo"})
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{
		"alpha foo beta",
		"no match",
		"foo at start",
	}
	got := ui.HighlightMatches(lines, matcher)
	if len(got) != len(lines) {
		t.Fatalf("got %d lines, want %d", len(got), len(lines))
	}
	// Plain-text containment check (we set ASCII profile so the
	// highlight wrappers are zero-width).
	if !strings.Contains(got[0], "alpha foo beta") {
		t.Errorf("line 0 lost content: %q", got[0])
	}
	// Non-matching line should be passed through verbatim.
	if got[1] != "no match" {
		t.Errorf("line 1 = %q, want %q", got[1], "no match")
	}
	if !strings.Contains(got[2], "foo at start") {
		t.Errorf("line 2 lost content: %q", got[2])
	}
}

func TestHighlightMatchesNilMatcher(t *testing.T) {
	in := []string{"unchanged"}
	out := ui.HighlightMatches(in, nil)
	if out[0] != in[0] {
		t.Errorf("nil matcher should pass through: got %q", out[0])
	}
}
