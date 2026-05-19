package scan_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"

	_ "github.com/heidihowilson/skillscope/internal/harness/antigravity"
	_ "github.com/heidihowilson/skillscope/internal/harness/claudecode"
	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
	_ "github.com/heidihowilson/skillscope/internal/harness/opencode"
)

// fixedHarness is a test-only harness that exposes a single scope at a
// known path so we can drive the scanner without touching real testdata.
type fixedHarness struct {
	scope harness.Scope
}

func (f fixedHarness) ID() string                               { return "fixed" }
func (f fixedHarness) Name() string                             { return "fixed" }
func (f fixedHarness) Color() lipgloss.Color                    { return lipgloss.Color("#fff") }
func (f fixedHarness) Scopes(_ harness.Context) []harness.Scope { return []harness.Scope{f.scope} }

func testdataDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not determine caller path")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata")
}

func TestScanFixtures(t *testing.T) {
	td := testdataDir(t)
	hctx := harness.Context{
		CWD:      filepath.Join(td, "project"),
		RepoRoot: filepath.Join(td, "project"),
		HomeDir:  filepath.Join(td, "home"),
	}

	s := scan.Scanner{Harnesses: harness.All()}
	skills := s.Scan(t.Context(), hctx)

	if len(skills) == 0 {
		t.Fatal("expected skills, got none")
	}

	// Check all five harnesses produce at least one skill.
	harnessSeen := map[string]bool{}
	for _, sk := range skills {
		harnessSeen[sk.Scope.Harness] = true
	}
	for _, h := range []string{"claude-code", "codex", "cursor", "opencode", "antigravity"} {
		if !harnessSeen[h] {
			t.Errorf("expected skills for harness %q, found none", h)
		}
	}
}

func TestParseFrontmatter(t *testing.T) {
	td := testdataDir(t)
	hctx := harness.Context{
		HomeDir: filepath.Join(td, "home"),
	}
	s := scan.Scanner{Harnesses: harness.All()}
	skills := s.Scan(t.Context(), hctx)

	found := map[string]*scan.SkillRecord{}
	for i := range skills {
		found[skills[i].Name] = &skills[i]
	}

	// test-skill should parse cleanly.
	ts, ok := found["test-skill"]
	if !ok {
		t.Fatal("test-skill not found")
	}
	if ts.ParseErr != nil {
		t.Errorf("test-skill parse error: %v", ts.ParseErr)
	}
	if ts.Description == "" {
		t.Error("test-skill description empty")
	}

	// bad-fm should record a parse error but still be returned.
	bf, ok := found["bad-fm"]
	if !ok {
		t.Fatal("bad-fm not found")
	}
	if bf.ParseErr == nil {
		t.Error("bad-fm: expected parse error, got nil")
	}
}

func TestScanUserAndProjectScopes(t *testing.T) {
	td := testdataDir(t)
	hctx := harness.Context{
		CWD:      filepath.Join(td, "project"),
		RepoRoot: filepath.Join(td, "project"),
		HomeDir:  filepath.Join(td, "home"),
	}
	s := scan.Scanner{Harnesses: harness.All()}
	skills := s.Scan(t.Context(), hctx)

	scopesSeen := map[string]bool{}
	for _, sk := range skills {
		scopesSeen[sk.Scope.Kind.String()] = true
	}
	for _, kind := range []string{"user", "project", "local"} {
		if !scopesSeen[kind] {
			t.Errorf("expected skills with scope %q, found none", kind)
		}
	}
}

func TestFindRepoRoot(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := mkdir(gitDir); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "a", "b", "c")
	if err := mkdirAll(sub); err != nil {
		t.Fatal(err)
	}
	got := scan.FindRepoRoot(sub)
	if got != dir {
		t.Errorf("FindRepoRoot(%q) = %q, want %q", sub, got, dir)
	}
}

// TestFindRepoRootRefusesSymlinkedGit guards the "never follow symlinks out
// of scope" rule from CLAUDE.md: a .git that is itself a symlink must not
// be treated as a repo root, otherwise the project scope silently redirects
// to wherever the symlink points.
func TestFindRepoRootRefusesSymlinkedGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require elevated privileges on Windows")
	}

	root := t.TempDir()

	// Real .git living somewhere unrelated.
	elsewhere := filepath.Join(root, "elsewhere")
	if err := mkdirAll(filepath.Join(elsewhere, ".git")); err != nil {
		t.Fatal(err)
	}

	// repo/.git → elsewhere/.git (symlink).
	repo := filepath.Join(root, "repo")
	if err := mkdirAll(repo); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, ".git"), filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}

	got := scan.FindRepoRoot(repo)
	if got == repo {
		t.Errorf("FindRepoRoot(%q) followed symlinked .git and returned %q; should walk past it", repo, got)
	}
}

func mkdir(p string) error    { return os.Mkdir(p, 0o755) }
func mkdirAll(p string) error { return os.MkdirAll(p, 0o755) }

// TestParseSkill_RejectsOversize ensures a SKILL.md past MaxSkillBytes is
// surfaced as a parse error with no raw content retained — a hostile or
// runaway file must not be loaded into the SkillRecord.
func TestParseSkill_RejectsOversize(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "huge")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	// 2 MiB — twice the cap.
	payload := bytes.Repeat([]byte("a"), 2<<20)
	if err := os.WriteFile(skillPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	h := fixedHarness{scope: harness.Scope{
		Harness: "fixed",
		Kind:    harness.User,
		Path:    root,
	}}
	s := scan.Scanner{Harnesses: []harness.Harness{h}}

	// Should not panic or OOM.
	skills := s.Scan(t.Context(), harness.Context{})

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(skills))
	}
	rec := skills[0]
	if rec.ParseErr == nil {
		t.Fatal("expected ParseErr for oversize SKILL.md, got nil")
	}
	if !strings.Contains(rec.ParseErr.Error(), "exceeds") {
		t.Errorf("ParseErr should mention size limit, got: %v", rec.ParseErr)
	}
	if rec.Raw != "" {
		t.Errorf("Raw should be blanked for oversize file, got %d bytes", len(rec.Raw))
	}
}

// TestParseSkill_AcceptsUnderCap ensures a normal-sized SKILL.md still
// parses cleanly — the size guard only kicks in past MaxSkillBytes.
func TestParseSkill_AcceptsUnderCap(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "small")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: small\ndescription: tiny\n---\n\nhello\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	h := fixedHarness{scope: harness.Scope{Harness: "fixed", Path: root}}
	s := scan.Scanner{Harnesses: []harness.Harness{h}}
	skills := s.Scan(t.Context(), harness.Context{})

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(skills))
	}
	if skills[0].ParseErr != nil {
		t.Errorf("unexpected ParseErr: %v", skills[0].ParseErr)
	}
	if skills[0].Name != "small" {
		t.Errorf("Name = %q, want %q", skills[0].Name, "small")
	}
}
