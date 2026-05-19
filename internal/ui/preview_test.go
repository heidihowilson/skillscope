package ui

import (
	"strings"
	"testing"

	"github.com/heidihowilson/skillscope/internal/scan"
)

const ansiEsc = "\x1b["

func TestRawLines_HighlightsYAMLAndBody(t *testing.T) {
	rec := &scan.SkillRecord{
		Raw: "---\nname: foo\ndescription: bar\n---\n\n# Heading\n\nSome `inline` code.\n",
	}
	rec.Hash = [32]byte{0x01} // unique hash, avoids cache collision with other tests

	lines := RawLines(rec)
	if len(lines) == 0 {
		t.Fatal("RawLines returned no lines")
	}

	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, ansiEsc) {
		t.Errorf("expected ANSI escape codes in highlighted output, got plain text:\n%q", joined)
	}

	// Strip ANSI to verify content is preserved.
	plain := stripANSI(joined)
	for _, want := range []string{"name", "foo", "description", "bar", "Heading", "inline"} {
		if !strings.Contains(plain, want) {
			t.Errorf("expected %q in stripped output, not found:\n%s", want, plain)
		}
	}
}

func TestRawLines_Cached(t *testing.T) {
	rec := &scan.SkillRecord{Raw: "---\nname: cached\n---\nbody\n"}
	rec.Hash = [32]byte{0x02}

	first := RawLines(rec)
	second := RawLines(rec)
	// Cache returns the same slice header, so a write to first[0] would
	// be visible in second[0]. We can use &first[0] == &second[0].
	if len(first) == 0 || len(second) == 0 {
		t.Fatal("expected non-empty output")
	}
	if &first[0] != &second[0] {
		t.Error("RawLines result not cached (expected identical backing array)")
	}
}

func TestRawLines_NoFrontmatter(t *testing.T) {
	rec := &scan.SkillRecord{Raw: "just a body, no fm\n"}
	rec.Hash = [32]byte{0x03}

	lines := RawLines(rec)
	plain := stripANSI(strings.Join(lines, "\n"))
	if !strings.Contains(plain, "just a body") {
		t.Errorf("body lost: %q", plain)
	}
}

// stripANSI removes CSI escape sequences so tests can assert on text content
// without coupling to the exact color codes chosen by chroma.
func stripANSI(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if i+1 < len(s) && s[i] == 0x1b && s[i+1] == '[' {
			j := i + 2
			for j < len(s) {
				c := s[j]
				j++
				if c >= 0x40 && c <= 0x7e {
					break
				}
			}
			i = j
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}
