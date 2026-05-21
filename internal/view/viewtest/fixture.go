// Package viewtest provides shared helpers for view golden tests:
// a deterministic in-memory model (no filesystem scan), an ANSI stripper,
// and a Compare helper that supports a -update flag for regenerating
// golden files.
//
// Why deterministic in-memory skills? The whole point of a golden test is
// "exact same input → exact same output." Real scopes pull in $HOME, real
// timestamps, real OS path separators; goldens with those would tear on
// every machine. We bypass the scanner and hand the Model a fixed slice.
package viewtest

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

// Update is true when the test binary was invoked with -update. We register
// the flag from init() so each view's TestMain doesn't have to.
var Update bool

func init() {
	flag.BoolVar(&Update, "update", false, "rewrite golden files from current output")
}

// DisableColor strips colors globally for the duration of the test run.
// Lipgloss's renderer reads from a process-wide default — set it once in
// TestMain and every Style.Render call across every package skips ANSI.
//
// This sidesteps having to grep escape codes out of goldens at compare
// time, which would also lose layout signal (zero-width escapes occupy 0
// cells, but their byte length still leaks into diffs).
func DisableColor() {
	lipgloss.SetColorProfile(termenv.Ascii)
}

// stub harness used only for the Model fixture — gives the views a stable
// id → color mapping without dragging in the real harness registrations
// (which would touch $HOME and break under -race + parallel views).
type stubHarness struct {
	id    string
	color lipgloss.Color
}

func (s stubHarness) ID() string                               { return s.id }
func (s stubHarness) Name() string                             { return s.id }
func (s stubHarness) Color() lipgloss.Color                    { return s.color }
func (s stubHarness) Scopes(_ harness.Context) []harness.Scope { return nil }

// DeterministicModel builds a Model with a fixed, in-memory skill set.
// It does NOT register harnesses globally — it only sets m.Harnesses on
// the returned model, so concurrent tests don't fight over the global
// registry.
//
// The fixture is intentionally diverse:
//   - "alpha" exists in claude-code at both User and Project scope
//     (shadowed-in-same-harness — exercises diff's pair detection and
//     matrix's shadow glyph).
//   - "beta" lives once in codex (User) — single-scope path.
//   - "gamma" lives in cursor (Project) and has a ParseErr — exercises
//     the "!" error glyph in matrix/tree.
//   - "delta" lives once in opencode (User).
//   - "epsilon" lives once in antigravity (User).
func DeterministicModel(t *testing.T, width, height int) *app.Model {
	t.Helper()

	harnesses := []harness.Harness{
		stubHarness{id: "claude-code", color: lipgloss.Color("#D97757")},
		stubHarness{id: "codex", color: lipgloss.Color("#10A37F")},
		stubHarness{id: "cursor", color: lipgloss.Color("#7B61FF")},
		stubHarness{id: "opencode", color: lipgloss.Color("#F2C744")},
		stubHarness{id: "antigravity", color: lipgloss.Color("#4285F4")},
	}

	// Each record carries a Raw body too — the search package operates
	// on Raw, so leaving it empty would make every search-aware golden
	// test return zero matches. The content is hand-tuned so a query
	// for "kubectl" produces a deterministic spread of hits across the
	// fixture: alpha/user gets 2, alpha/project gets 1, delta gets 3,
	// the others get 0.
	skills := []scan.SkillRecord{
		{
			Name:        "alpha",
			Description: "first skill",
			Body:        "alpha body line 1\nalpha body line 2",
			Raw:         "alpha body line 1\nrun kubectl apply -f x.yaml\nthen kubectl get pods",
			Path:        "/fixture/home/.claude/skills/alpha/SKILL.md",
			Scope:       harness.Scope{Harness: "claude-code", Kind: harness.User, Path: "/fixture/home/.claude/skills"},
			Frontmatter: map[string]any{"name": "alpha", "description": "first skill"},
		},
		{
			Name:        "alpha",
			Description: "first skill (project)",
			Body:        "alpha body line 1\nalpha body line 2 changed",
			Raw:         "alpha body line 1\nproject-only kubectl tweak",
			Path:        "/fixture/project/.claude/skills/alpha/SKILL.md",
			Scope:       harness.Scope{Harness: "claude-code", Kind: harness.Project, Path: "/fixture/project/.claude/skills"},
			Frontmatter: map[string]any{"name": "alpha", "description": "first skill (project)"},
		},
		{
			Name:        "beta",
			Description: "second skill",
			Body:        "beta body",
			Raw:         "beta body",
			Path:        "/fixture/home/.codex/skills/beta/SKILL.md",
			Scope:       harness.Scope{Harness: "codex", Kind: harness.User, Path: "/fixture/home/.codex/skills"},
			Frontmatter: map[string]any{"name": "beta", "description": "second skill"},
		},
		{
			Name:        "gamma",
			Description: "third skill (with parse error)",
			Body:        "gamma body",
			Raw:         "gamma body",
			Path:        "/fixture/project/.cursor/skills/gamma/SKILL.md",
			Scope:       harness.Scope{Harness: "cursor", Kind: harness.Project, Path: "/fixture/project/.cursor/skills"},
			ParseErr:    errStub("bad frontmatter"),
		},
		{
			Name:        "delta",
			Description: "fourth skill",
			Body:        "delta body",
			Raw:         "delta body\nkubectl rollout status\nkubectl describe pod xyz\nfinally kubectl logs",
			Path:        "/fixture/home/.config/opencode/skills/delta/SKILL.md",
			Scope:       harness.Scope{Harness: "opencode", Kind: harness.User, Path: "/fixture/home/.config/opencode/skills"},
		},
		{
			Name:        "epsilon",
			Description: "fifth skill",
			Body:        "epsilon body",
			Raw:         "epsilon body",
			Path:        "/fixture/home/.antigravity/skills/epsilon/SKILL.md",
			Scope:       harness.Scope{Harness: "antigravity", Kind: harness.User, Path: "/fixture/home/.antigravity/skills"},
		},
	}

	m := app.NewModel(harness.Context{})
	m.Width = width
	m.Height = height
	m.Harnesses = harnesses
	m.Skills = skills
	return m
}

// errStub is a tiny error type so the fixture doesn't pull in errors.New
// allocations into every test binary — and so the message is stable
// across Go versions.
type errStub string

func (e errStub) Error() string { return string(e) }

// StripANSI removes CSI/OSC escape sequences from s. We use ASCII profile
// in TestMain so this is usually a no-op, but it's a safety net for any
// stray escapes (e.g., from a glamour pass that bypasses lipgloss).
func StripANSI(s string) string {
	return ansi.Strip(s)
}

// Compare reads the golden file at path, compares it byte-exact to got,
// and (when -update is set) writes got back to disk. Empty trailing
// whitespace on each line is preserved — layout matters.
//
// On mismatch the failure shows a unified-ish diff between the two
// strings so you can see exactly which row drifted.
func Compare(t *testing.T, path, got string) {
	t.Helper()

	if Update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden %s: %v", path, err)
		}
		t.Logf("updated %s (%d bytes)", path, len(got))
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v\nrun `go test -update ./...` to create it", path, err)
	}

	if bytes.Equal(want, []byte(got)) {
		return
	}

	t.Errorf("golden mismatch for %s\n%s", path, lineDiff(string(want), got))
}

// lineDiff produces a compact line-by-line diff label for failure output.
// Not Myers-quality, but enough to see which row drifted at a glance.
func lineDiff(want, got string) string {
	wl := strings.Split(want, "\n")
	gl := strings.Split(got, "\n")
	n := len(wl)
	if len(gl) > n {
		n = len(gl)
	}
	var sb strings.Builder
	for i := 0; i < n; i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w == g {
			continue
		}
		sb.WriteString("line ")
		sb.WriteString(itoa(i + 1))
		sb.WriteString(":\n  want: ")
		sb.WriteString(quote(w))
		sb.WriteString("\n   got: ")
		sb.WriteString(quote(g))
		sb.WriteString("\n")
	}
	return sb.String()
}

func quote(s string) string {
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
