// Package scaffold renders the boilerplate files needed to add a new
// harness or view. Templates are embedded — no external files required —
// and rendering is pure (returns strings), so callers can dry-run.
package scaffold

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
	"unicode"
)

//go:embed harness.tmpl
var harnessTmpl string

// HarnessSpec is the data fed into the harness template.
type HarnessSpec struct {
	ID    string // lowercase identifier, e.g. "antigravity"
	Pkg   string // Go package name; usually same as ID, sanitised
	Name  string // human display name, e.g. "Antigravity"
	Color string // hex like "#FF66CC"
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var validHex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// NewHarness validates the spec and renders the harness.go content.
// Returns the rendered Go source plus the relative filesystem path the
// caller should write it to and the blank-import line that needs to be
// added to cmd/skillscope/main.go.
func NewHarness(spec HarnessSpec) (path, importLine, source string, err error) {
	if !validID.MatchString(spec.ID) {
		return "", "", "", fmt.Errorf("invalid harness id %q: must match [a-z][a-z0-9-]*", spec.ID)
	}
	if spec.Color == "" {
		spec.Color = "#FF66CC"
	}
	if !validHex.MatchString(spec.Color) {
		return "", "", "", fmt.Errorf("invalid color %q: must be #RRGGBB", spec.Color)
	}
	if spec.Pkg == "" {
		spec.Pkg = pkgify(spec.ID)
	}
	if spec.Name == "" {
		spec.Name = titlecase(spec.ID)
	}

	t, err := template.New("harness").Parse(harnessTmpl)
	if err != nil {
		return "", "", "", err
	}
	var buf strings.Builder
	if err := t.Execute(&buf, spec); err != nil {
		return "", "", "", err
	}

	path = fmt.Sprintf("internal/harness/%s/harness.go", spec.Pkg)
	importLine = fmt.Sprintf(`	_ "github.com/heidihowilson/skillscope/internal/harness/%s"`, spec.Pkg)
	return path, importLine, buf.String(), nil
}

// pkgify converts "kebab-case" → "kebabcase" since Go packages can't have
// hyphens. Falls back to "harness" if the id sanitises to nothing.
func pkgify(id string) string {
	var b strings.Builder
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	if b.Len() == 0 {
		return "harness"
	}
	return b.String()
}

// InjectImport inserts importLine into mainSrc inside the
// "// Register harnesses." block, keeping the existing entries sorted
// alphabetically. Returns the new source. Idempotent: if the line is
// already present, returns mainSrc unchanged.
func InjectImport(mainSrc, importLine string) (string, error) {
	if strings.Contains(mainSrc, importLine) {
		return mainSrc, nil
	}
	const sentinel = "// Register harnesses."
	idx := strings.Index(mainSrc, sentinel)
	if idx == -1 {
		return "", fmt.Errorf("could not find %q sentinel in main.go — did the file structure change?", sentinel)
	}

	// Collect the contiguous block of `_ "..."` lines after the sentinel.
	rest := mainSrc[idx:]
	lines := strings.Split(rest, "\n")
	insertAt := -1
	blockStart := -1
	for i, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if strings.HasPrefix(trimmed, `_ "github.com/heidihowilson/skillscope/internal/harness/`) {
			if blockStart == -1 {
				blockStart = i
			}
			if trimmed > strings.TrimSpace(importLine) {
				insertAt = i
				break
			}
			continue
		}
		if blockStart != -1 {
			// Left the block — insert at the end.
			insertAt = i
			break
		}
	}
	if blockStart == -1 {
		return "", fmt.Errorf("could not find the harness-import block")
	}
	if insertAt == -1 {
		insertAt = blockStart + 1
	}

	newLines := append([]string{}, lines[:insertAt]...)
	newLines = append(newLines, importLine)
	newLines = append(newLines, lines[insertAt:]...)
	return mainSrc[:idx] + strings.Join(newLines, "\n"), nil
}

// titlecase makes a display name from an id by splitting on '-' and
// uppercasing each word.
func titlecase(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}
