//go:build windows

package scan_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"

	_ "github.com/heidihowilson/skillscope/internal/harness/claudecode"
	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
)

// TestScanResolvesWindowsHomeRelativeScopes runs only on Windows. It points
// HomeDir at a t.TempDir() (which returns a native Windows path with
// backslash separators) and verifies every harness's Scopes() resolves to a
// real directory the scanner can walk.
//
// Today every harness uses `filepath.Join(ctx.HomeDir, ".tool", "skills")`,
// so this is really a guard against anyone hardcoding "/" or stripping
// drive letters.
func TestScanResolvesWindowsHomeRelativeScopes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-only test")
	}

	home := t.TempDir()
	// Plant skill dirs for the three harnesses whose paths we want to spot-check.
	plant := func(parts ...string) string {
		dir := filepath.Join(append([]string{home}, parts...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	cases := map[string]string{
		"claude-code-home": plant(".claude", "skills", "win-cc"),
		"codex-home":       plant(".codex", "skills", "win-cdx"),
		"cursor-home":      plant(".cursor", "skills", "win-cur"),
	}
	for name, dir := range cases {
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"),
			[]byte("---\nname: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := scan.Scanner{Harnesses: harness.All()}
	skills := s.Scan(t.Context(), harness.Context{HomeDir: home})

	seen := map[string]bool{}
	for _, sk := range skills {
		seen[sk.Name] = true
	}
	for name := range cases {
		if !seen[name] {
			t.Errorf("expected skill %q from a Windows-resolved home path, missing", name)
		}
	}
}
