package scan_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

type watchStubHarness struct{ path string }

func (watchStubHarness) ID() string            { return "watchstub" }
func (watchStubHarness) Name() string          { return "watchstub" }
func (watchStubHarness) Color() lipgloss.Color { return lipgloss.Color("#000000") }
func (h watchStubHarness) Scopes(_ harness.Context) []harness.Scope {
	return []harness.Scope{{Harness: "watchstub", Kind: harness.User, Path: h.path}}
}

// TestWatchFiresOnFileChange covers the happy path: writing a SKILL.md
// into a watched scope must produce at least one event on the channel
// within a few seconds, after the 200ms debounce window.
func TestWatchFiresOnFileChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		// fsnotify supports Windows, but CI runners have flaky semantics
		// for inotify-equivalents under heavy load. Skip to keep the
		// suite deterministic.
		t.Skip("fsnotify event ordering is flaky on Windows runners")
	}

	dir := t.TempDir()
	events, stop, err := scan.Watch(
		[]harness.Harness{watchStubHarness{path: dir}},
		harness.Context{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// Plant a skill — the directory was watched non-recursively, so a
	// file created directly inside it should fire an event.
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case <-events:
		// expected
	case <-time.After(3 * time.Second):
		t.Fatal("expected watch event within 3s, got none")
	}
}

// TestWatchSurvivesMissingScopeDir confirms that Watch returns a usable
// channel even if some scope paths don't exist yet (a fresh machine
// with no ~/.claude/skills directory should still be watchable).
func TestWatchSurvivesMissingScopeDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fsnotify event ordering is flaky on Windows runners")
	}

	tmp := t.TempDir()
	missing := filepath.Join(tmp, "definitely-does-not-exist")
	_, stop, err := scan.Watch(
		[]harness.Harness{watchStubHarness{path: missing}},
		harness.Context{},
	)
	if err != nil {
		t.Fatalf("Watch failed entirely on missing dir: %v", err)
	}
	if stop != nil {
		_ = stop()
	}
}
