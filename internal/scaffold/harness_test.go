package scaffold

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestNewHarness_BasicRender(t *testing.T) {
	path, imp, src, err := NewHarness(HarnessSpec{ID: "myharness"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "internal/harness/myharness/harness.go" {
		t.Errorf("path: got %q", path)
	}
	wantImport := `	_ "github.com/heidihowilson/skillscope/internal/harness/myharness"`
	if imp != wantImport {
		t.Errorf("import line: got %q\nwant %q", imp, wantImport)
	}
	for _, want := range []string{
		"package myharness",
		`func (h) ID() string            { return "myharness" }`,
		`func (h) Name() string          { return "Myharness" }`,
		`func (h) Color() lipgloss.Color { return lipgloss.Color("#FF66CC") }`,
		`harness.Register(h{})`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("source missing %q\n%s", want, src)
		}
	}
}

func TestNewHarness_GeneratesValidGo(t *testing.T) {
	// Walks every plausible spec through go/parser to make sure the
	// template never emits something that won't compile.
	for _, spec := range []HarnessSpec{
		{ID: "simple"},
		{ID: "with-hyphens", Name: "Multi Word", Color: "#10A37F"},
		{ID: "a", Name: "A"},
	} {
		_, _, src, err := NewHarness(spec)
		if err != nil {
			t.Fatalf("%s: %v", spec.ID, err)
		}
		fset := token.NewFileSet()
		if _, err := parser.ParseFile(fset, "harness.go", src, 0); err != nil {
			t.Errorf("%s: generated source is not valid Go: %v\n%s", spec.ID, err, src)
		}
	}
}

func TestNewHarness_KebabIDBecomesValidPkg(t *testing.T) {
	path, _, src, err := NewHarness(HarnessSpec{
		ID:    "my-cool-harness",
		Name:  "My Cool Harness",
		Color: "#10A37F",
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "internal/harness/mycoolharness/harness.go" {
		t.Errorf("path: got %q (kebab should collapse)", path)
	}
	if !strings.Contains(src, "package mycoolharness") {
		t.Errorf("package line missing kebab→collapsed:\n%s", src)
	}
	if !strings.Contains(src, `return "my-cool-harness"`) {
		t.Errorf("ID() should preserve original kebab id:\n%s", src)
	}
}

func TestInjectImport_AlphabeticalInsert(t *testing.T) {
	main := `package main

import (
	// Register harnesses.
	_ "github.com/heidihowilson/skillscope/internal/harness/antigravity"
	_ "github.com/heidihowilson/skillscope/internal/harness/claudecode"
	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
)
`
	imp := `	_ "github.com/heidihowilson/skillscope/internal/harness/codex"`
	out, err := InjectImport(main, imp)
	if err != nil {
		t.Fatal(err)
	}
	// Should land between claudecode and cursor.
	idxC := strings.Index(out, "claudecode")
	idxCdx := strings.Index(out, "codex")
	idxCur := strings.Index(out, "cursor")
	if !(idxC < idxCdx && idxCdx < idxCur) {
		t.Errorf("codex import not inserted in alphabetical order:\n%s", out)
	}
}

func TestInjectImport_Idempotent(t *testing.T) {
	main := `// Register harnesses.
	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
`
	imp := `	_ "github.com/heidihowilson/skillscope/internal/harness/codex"`
	out, err := InjectImport(main, imp)
	if err != nil {
		t.Fatal(err)
	}
	if out != main {
		t.Errorf("idempotent call modified source:\n%s", out)
	}
}

func TestNewHarness_RejectsBadInput(t *testing.T) {
	cases := []HarnessSpec{
		{ID: "BAD-CAPS"},
		{ID: "starts-with-digit-9"},
		{ID: ""},
		{ID: "ok", Color: "blue"},
		{ID: "ok", Color: "#XYZ"},
	}
	// The "starts-with-digit-9" case actually starts with a letter, so it's
	// allowed — drop it and pick a real invalid.
	cases[1] = HarnessSpec{ID: "9starts"}
	for _, c := range cases {
		if _, _, _, err := NewHarness(c); err == nil {
			t.Errorf("expected error for %+v, got nil", c)
		}
	}
}
