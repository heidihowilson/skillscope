package diff_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/view/viewtest"

	_ "github.com/heidihowilson/skillscope/internal/view/diff"
)

func TestMain(m *testing.M) {
	viewtest.DisableColor()
	os.Exit(m.Run())
}

func findGoldenDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "testdata", "golden")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root walking up from %s", wd)
		}
		dir = parent
	}
}

func TestDiffGolden(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	// Cursor starts at 0, which is "alpha" — the only skill with a
	// shadowed pair, so the diff renderer takes its happy path.
	m.Cursor = 0

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "diff" {
			view = v
			break
		}
	}
	if view == nil {
		t.Fatal("diff view not registered")
	}

	got := view.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "diff.golden")
	viewtest.Compare(t, golden, got)
}

// TestDiffSingleScope: when the cursored skill only exists once, the diff
// renderer should show the "no diff available" message instead of panicking.
func TestDiffSingleScope(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "diff" {
			view = v
			break
		}
	}

	// Move to "beta" — single-scope.
	m.Cursor = 1
	out := view.Render(m, 100, 30)
	out = viewtest.StripANSI(out)
	if out == "" {
		t.Error("single-scope diff produced empty output")
	}
}

func TestDiffNavigate(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "diff" {
			view = v
			break
		}
	}

	view.Navigate(m, +1)
	if m.Cursor != 1 {
		t.Errorf("Cursor after +1 = %d, want 1", m.Cursor)
	}
	if sk := view.Selected(m); sk == nil {
		t.Error("Selected returned nil")
	}
}
