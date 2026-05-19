package scan_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

// TestScanUsesPlatformPathSep exercises the path-joining behaviour every
// harness depends on: scope paths are built via filepath.Join so they pick
// up the platform's separator. Running this on POSIX hosts isn't enough by
// itself, but pair it with TestScanResolvesWindowsHomeRelativeScopes
// (Windows-only, build-tagged) to cover both worlds.
func TestScanUsesPlatformPathSep(t *testing.T) {
	tmp := t.TempDir()
	// Anything that uses `filepath.Join` will land at tmp/sub/dir; we
	// then point the scanner at the parent and check the SKILL.md is found.
	scopePath := filepath.Join(tmp, "sub", "dir")
	skillDir := filepath.Join(scopePath, "win-platform")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
		[]byte("---\nname: win-platform\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := scan.Scanner{Harnesses: []harness.Harness{stubHarness{scopeRoot: scopePath}}}
	skills := s.Scan(t.Context(), harness.Context{})

	found := false
	for _, sk := range skills {
		if sk.Name == "win-platform" {
			found = true
		}
	}
	if !found {
		t.Fatalf("scanner did not find skill via filepath.Join'd path %q", scopePath)
	}
}
