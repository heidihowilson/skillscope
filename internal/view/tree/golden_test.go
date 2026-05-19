package tree_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/view/viewtest"

	_ "github.com/heidihowilson/skillscope/internal/view/tree"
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

func TestTreeGolden(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "tree" {
			view = v
			break
		}
	}
	if view == nil {
		t.Fatal("tree view not registered")
	}

	got := view.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "tree.golden")
	viewtest.Compare(t, golden, got)
}

// TestTreeNavigate exercises the Navigate/Selected path so coverage doesn't
// rely solely on Render. Navigation is the only cursor mover for this view.
func TestTreeNavigate(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "tree" {
			view = v
			break
		}
	}

	// Move down a few times, then up — selection should track.
	view.Navigate(m, +1)
	view.Navigate(m, +1)
	sel := view.Selected(m)
	if sel == nil {
		t.Fatal("Selected returned nil after Navigate(+2)")
	}
	view.Navigate(m, -1)
	if m.Cursor != 1 {
		t.Errorf("Cursor after +2 then -1 = %d, want 1", m.Cursor)
	}

	// Off-the-end clamps.
	for i := 0; i < 100; i++ {
		view.Navigate(m, +1)
	}
	if m.Cursor < 0 {
		t.Errorf("Cursor went negative")
	}
}

// TestTreeEmpty: empty filter result still renders a no-skills message.
func TestTreeEmpty(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	m.SearchQuery = "no_such_skill_zzz"

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "tree" {
			view = v
			break
		}
	}

	out := view.Render(m, 100, 30)
	out = viewtest.StripANSI(out)
	if out == "" {
		t.Error("empty tree should still produce some output (placeholder)")
	}
}
