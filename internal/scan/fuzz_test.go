package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/heidihowilson/skillscope/internal/harness"
)

// maxFuzzInputBytes caps the size of inputs the fuzz target will exercise.
// The dedicated size-cap PR (#64) is the right home for runtime read limits
// inside parseSkill itself; here we just want the fuzzer to spend its budget
// on parser shape rather than re-discovering that 100 MB of YAML allocates a
// lot. If/when #64 lands and enforces a real cap in parseSkill, this can
// shrink to match.
const maxFuzzInputBytes = 64 * 1024

// fuzzWallClockBudget is the per-input wall-clock limit. yaml.v3 has no
// built-in nesting / alias bound, so pathological inputs (e.g. billion-laughs
// style alias expansion) could in principle spin. We assert termination
// inside the budget so a regression here is loud, not silent.
const fuzzWallClockBudget = 2 * time.Second

// seedCorpus is a small set of representative SKILL.md frontmatter shapes
// (good and bad). Reused as table-driven entries by TestParseSkillSeeds so
// the fuzz seeds also run under a plain `go test` (no fuzzing args).
var seedCorpus = []struct {
	name string
	in   string
}{
	{"valid-simple", "---\nname: foo\ndescription: bar\n---\nbody\n"},
	{"valid-crlf", "---\r\nname: foo\r\ndescription: bar\r\n---\r\nbody\r\n"},
	{"valid-bom", "\ufeff---\nname: foo\ndescription: bar\n---\nbody\n"},
	{"empty", ""},
	{"no-frontmatter", "just a markdown body, no fences\n"},
	{"unclosed", "---\nname: foo\nbody but no closer\n"},
	{"malformed-yaml", "---\nname: [unclosed\n---\nbody\n"},
	{"name-not-string", "---\nname: 42\ndescription: ok\n---\nbody\n"},
	{"name-is-list", "---\nname: [a, b, c]\ndescription: ok\n---\nbody\n"},
	{"name-is-map", "---\nname: {a: 1}\ndescription: ok\n---\nbody\n"},
	{"description-not-string", "---\nname: ok\ndescription: 42\n---\nbody\n"},
	{"name-null", "---\nname: null\ndescription: ok\n---\nbody\n"},
	{"deeply-nested", "---\n" + strings.Repeat("a:\n  ", 200) + "x\n---\nbody\n"},
	{"alias-self", "---\na: &a\n  b: *a\n---\nbody\n"},
	{"only-delims", "---\n---\n"},
	{"binary-junk", "---\n\x00\x01\x02\x03name: foo\n---\nbody\n"},
}

// TestParseSkillSeeds exercises the fuzz seed corpus under a normal
// `go test` run so the same inputs that guard the parser are also
// regression-tested without fuzzing args.
func TestParseSkillSeeds(t *testing.T) {
	for _, tc := range seedCorpus {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			runParseSkill(t, []byte(tc.in))
		})
	}
}

// FuzzParseFrontmatter feeds arbitrary bytes through parseSkill, asserting
// no panic, that a SkillRecord is always returned, and that parsing
// terminates inside fuzzWallClockBudget. SKILL.md content is third-party;
// fuzzing the parser is cheap insurance against yaml.v3 surprises.
func FuzzParseFrontmatter(f *testing.F) {
	for _, tc := range seedCorpus {
		f.Add([]byte(tc.in))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzInputBytes {
			// Deferring oversize handling to the size-cap PR (#64).
			t.Skip("input over fuzz size threshold")
		}
		runParseSkill(t, data)
	})
}

// runParseSkill writes data to a temp SKILL.md and invokes parseSkill under
// a wall-clock guard. Any panic, nil-record return, or budget overrun is a
// test failure.
func runParseSkill(t *testing.T, data []byte) {
	t.Helper()

	dir := t.TempDir()
	skillDir := filepath.Join(dir, "fuzz-skill")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	scope := harness.Scope{
		Harness:  "fuzz",
		Kind:     harness.User,
		Path:     dir,
		ReadOnly: false,
	}

	type result struct {
		rec SkillRecord
	}
	done := make(chan result, 1)
	panicked := make(chan any, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				panicked <- r
			}
		}()
		rec := parseSkill(path, scope, time.Now())
		done <- result{rec: rec}
	}()

	select {
	case r := <-done:
		// Path/Scope are always set; Name always has a fallback. Any
		// malformed-YAML / type-mismatch case should be reflected in
		// ParseErr — but we don't assert that here because some
		// well-formed-but-weird YAML legitimately parses clean.
		if r.rec.Path != path {
			t.Errorf("rec.Path = %q, want %q", r.rec.Path, path)
		}
		if r.rec.Name == "" {
			t.Error("rec.Name is empty; dirname fallback should have fired")
		}
	case p := <-panicked:
		t.Fatalf("parseSkill panicked: %v", p)
	case <-time.After(fuzzWallClockBudget):
		t.Fatalf("parseSkill exceeded %v wall-clock budget", fuzzWallClockBudget)
	}
}

// TestParseSkill_NameWrongType locks down the explicit error path added
// alongside the fuzz target: non-string `name` should populate ParseErr,
// not silently drop to the dirname fallback.
func TestParseSkill_NameWrongType(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "wrongtype")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(path, []byte("---\nname: 42\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := parseSkill(path, harness.Scope{Path: dir}, time.Now())
	if rec.ParseErr == nil {
		t.Fatal("expected ParseErr for non-string name, got nil")
	}
	if !strings.Contains(rec.ParseErr.Error(), "name must be a string") {
		t.Errorf("ParseErr = %v, want message about name type", rec.ParseErr)
	}
	if rec.Name != "wrongtype" {
		t.Errorf("rec.Name = %q, want dirname fallback %q", rec.Name, "wrongtype")
	}
}

// TestParseSkill_DescriptionWrongType is the description-field analogue.
func TestParseSkill_DescriptionWrongType(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "descwrong")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(path, []byte("---\nname: ok\ndescription: [a, b]\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := parseSkill(path, harness.Scope{Path: dir}, time.Now())
	if rec.ParseErr == nil {
		t.Fatal("expected ParseErr for non-string description, got nil")
	}
	if !strings.Contains(rec.ParseErr.Error(), "description must be a string") {
		t.Errorf("ParseErr = %v, want message about description type", rec.ParseErr)
	}
	// Name still parses cleanly when description is the bad field.
	if rec.Name != "ok" {
		t.Errorf("rec.Name = %q, want %q", rec.Name, "ok")
	}
}

// TestParseSkill_NameNullFallsBackToDirname documents that an explicit
// `name: null` is treated as missing (dirname fallback), not as a type error.
func TestParseSkill_NameNullFallsBackToDirname(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "nullname")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(path, []byte("---\nname: null\ndescription: ok\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := parseSkill(path, harness.Scope{Path: dir}, time.Now())
	if rec.ParseErr != nil {
		t.Errorf("unexpected ParseErr for null name: %v", rec.ParseErr)
	}
	if rec.Name != "nullname" {
		t.Errorf("rec.Name = %q, want dirname fallback %q", rec.Name, "nullname")
	}
}
