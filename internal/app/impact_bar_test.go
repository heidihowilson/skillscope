package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/muesli/termenv"
)

func init() {
	// Match the rest of the package's test discipline: ASCII profile so
	// substring assertions don't trip over ANSI escapes.
	lipgloss.SetColorProfile(termenv.Ascii)
}

func TestHarnessImpactBar_HiddenWhenInactive(t *testing.T) {
	m := contentSearchModel()
	// No SearchQuery set → bar should be empty so callers can omit the
	// whole row.
	if got := m.renderHarnessImpact(); got != "" {
		t.Errorf("inactive search rendered impact bar: %q", got)
	}
}

func TestHarnessImpactBar_VisibleWhenActive(t *testing.T) {
	m := contentSearchModel()
	m.Harnesses = []harness.Harness{
		stubHarness{id: "claude-code"},
		stubHarness{id: "codex"},
		stubHarness{id: "cursor"},
		stubHarness{id: "opencode"},
	}
	m.Width = 120
	m.SearchQuery = "kubectl"

	got := m.renderHarnessImpact()
	if got == "" {
		t.Fatal("active search produced no impact bar")
	}
	// Should mention the query, each harness with non-zero hits, and
	// the totals.
	for _, want := range []string{
		"kubectl",
		"claude-code",
		"opencode",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("impact bar missing %q: %s", want, got)
		}
	}
	// Should show match counts for the two harnesses that have hits.
	if !strings.Contains(got, "2") || !strings.Contains(got, "3") {
		t.Errorf("impact bar missing per-harness counts: %s", got)
	}
}

func TestHarnessImpactBar_NoMatchesNotice(t *testing.T) {
	m := contentSearchModel()
	m.Harnesses = []harness.Harness{stubHarness{id: "claude-code"}}
	m.Width = 80
	// Query that nothing in the fixture contains.
	m.SearchQuery = "nonexistent-xyzzy-token"

	got := m.renderHarnessImpact()
	if got == "" {
		t.Fatal("query without hits should still render the bar")
	}
	if !strings.Contains(got, "no matches") {
		t.Errorf("impact bar missing 'no matches' notice: %s", got)
	}
}
