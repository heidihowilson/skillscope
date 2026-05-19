package harness_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
)

// stubHarness is a minimal Harness implementation that lets us exercise
// the registry without depending on any real harness package. Importing
// a real one would couple this test to whichever harnesses happen to be
// registered globally.
type stubHarness struct{ id string }

func (s stubHarness) ID() string                             { return s.id }
func (s stubHarness) Name() string                           { return s.id }
func (s stubHarness) Color() lipgloss.Color                  { return lipgloss.Color("#000000") }
func (s stubHarness) Scopes(harness.Context) []harness.Scope { return nil }

func TestRegisterAndAll(t *testing.T) {
	// All() is a package-global; record what's already there so we don't
	// accidentally assert against a clean slate that real init()s have
	// already polluted.
	before := len(harness.All())

	stub := stubHarness{id: "stub-harness-for-registry-test"}
	harness.Register(stub)

	after := harness.All()
	if len(after) != before+1 {
		t.Fatalf("Register/All: len went %d -> %d, want %d", before, len(after), before+1)
	}
	// Newly-registered harness must be findable. We don't assume order
	// beyond "appended" since other init()s share the registry.
	found := false
	for _, h := range after {
		if h.ID() == stub.ID() {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Register: stub %q not present in All()", stub.ID())
	}
}

func TestScopeKindString(t *testing.T) {
	tests := []struct {
		kind harness.ScopeKind
		want string
	}{
		{harness.User, "user"},
		{harness.Project, "project"},
		{harness.ProjectLocal, "local"},
		{harness.Plugin, "plugin"},
		{harness.ScopeKind(99), "unknown"}, // out-of-range exercises the default arm
	}
	for _, tc := range tests {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("ScopeKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
}
