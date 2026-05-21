package hits_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/view/viewtest"

	_ "github.com/heidihowilson/skillscope/internal/view/hits"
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

func hitsView(t *testing.T) app.View {
	t.Helper()
	for _, v := range app.AllViews() {
		if v.ID() == "hits" {
			return v
		}
	}
	t.Fatal("hits view not registered")
	return nil
}

func TestHitsGolden_NoQuery(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	v := hitsView(t)

	got := v.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "hits_empty.golden")
	viewtest.Compare(t, golden, got)
}

func TestHitsGolden_WithQuery(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	m.SearchQuery = "kubectl"
	v := hitsView(t)

	got := v.Render(m, 100, 30)
	got = viewtest.StripANSI(got)

	golden := filepath.Join(findGoldenDir(t), "hits_kubectl.golden")
	viewtest.Compare(t, golden, got)
}

func TestHitsNavigateRespectsBounds(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	m.SearchQuery = "kubectl"

	v := hitsView(t)
	// Push the cursor past the end; Navigate should clamp.
	for i := 0; i < 50; i++ {
		v.Navigate(m, +1)
	}
	if m.Cursor < 0 {
		t.Errorf("cursor went negative: %d", m.Cursor)
	}
	out := v.Render(m, 100, 30)
	if strings.TrimSpace(out) == "" {
		t.Error("hits view rendered empty after over-navigate")
	}
}

func TestHitsSelectedReturnsRecord(t *testing.T) {
	m := viewtest.DeterministicModel(t, 100, 30)
	m.Views = app.AllViews()
	m.SearchQuery = "kubectl"

	v := hitsView(t)
	if got := v.Selected(m); got == nil {
		t.Error("Selected returned nil for an active hit query")
	}
}
