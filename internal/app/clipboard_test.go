package app

import (
	"testing"

	"github.com/atotto/clipboard"
)

// TestClipboardRoundTrip exercises the actual atotto/clipboard integration
// that backs the `y` (yank) action. It's an integration test, not a unit
// test — on Linux it needs xvfb + xclip, on macOS pbcopy is built-in, on
// Windows clip.exe is built-in. Skips cleanly when no clipboard backend is
// present (which used to be the silent failure mode for headless CI).
func TestClipboardRoundTrip(t *testing.T) {
	if clipboard.Unsupported {
		t.Skip("no clipboard backend on this runner")
	}
	const probe = "skillscope-clipboard-roundtrip-marker"
	if err := clipboard.WriteAll(probe); err != nil {
		t.Skipf("WriteAll failed (likely no DISPLAY / tooling): %v", err)
	}
	got, err := clipboard.ReadAll()
	if err != nil {
		t.Fatalf("ReadAll after WriteAll: %v", err)
	}
	if got != probe {
		t.Errorf("clipboard contents: got %q, want %q", got, probe)
	}
}
