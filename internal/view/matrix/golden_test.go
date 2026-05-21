package matrix_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/view/viewtest"

	// Register the matrix view (idempotent).
	_ "github.com/heidihowilson/skillscope/internal/view/matrix"
)

// TestMain disables colour for every test in this package so the golden
// file stays ANSI-free and human-readable. The flag is parsed by viewtest
// during init() — testing.M.Run() picks it up the normal way.
func TestMain(m *testing.M) {
	viewtest.DisableColor()
	os.Exit(m.Run())
}

// findGoldenDir walks upward from the test's cwd until it finds the
// repo's testdata/golden/. Doing it dynamically lets the test run from
// anywhere (`go test ./...` cwds into each package).
func findGoldenDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		candidate := filepath.Join(dir, "testdata", "golden")
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root (go.mod) walking up from %s", wd)
		}
		dir = parent
	}
}

func TestMatrixGolden(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "matrix" {
			view = v
			break
		}
	}
	if view == nil {
		t.Fatal("matrix view not registered")
	}

	got := view.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "matrix.golden")
	viewtest.Compare(t, golden, got)
}

// TestMatrixGolden_Search captures viz A: when a content search is
// active, cells switch to heatmap chips with ×N badges. Locks the
// search-mode rendering so future refactors don't silently drop the
// badges or change the chip glyph.
func TestMatrixGolden_Search(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	m.SearchQuery = "kubectl"

	var view app.View
	for _, v := range app.AllViews() {
		if v.ID() == "matrix" {
			view = v
			break
		}
	}
	if view == nil {
		t.Fatal("matrix view not registered")
	}

	got := view.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "matrix_search_kubectl.golden")
	viewtest.Compare(t, golden, got)
}
