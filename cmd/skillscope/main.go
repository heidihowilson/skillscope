package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scaffold"
	"github.com/heidihowilson/skillscope/internal/scan"

	// Register harnesses.
	_ "github.com/heidihowilson/skillscope/internal/harness/antigravity"
	_ "github.com/heidihowilson/skillscope/internal/harness/claudecode"
	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
	_ "github.com/heidihowilson/skillscope/internal/harness/opencode"

	// Register views (order = key index).
	_ "github.com/heidihowilson/skillscope/internal/view/diff"
	_ "github.com/heidihowilson/skillscope/internal/view/matrix"
	_ "github.com/heidihowilson/skillscope/internal/view/tree"
)

var version = "dev"

func main() {
	// Subcommands route before flag parsing so they get their own FlagSet.
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "new-harness":
			os.Exit(runNewHarness(os.Args[2:]))
		}
	}

	var (
		showVersion = flag.Bool("version", false, "print version and exit")
		jsonMode    = flag.Bool("json", false, "dump skills as JSON and exit (no TUI)")
		demoHome    = flag.String("demo-home", "", "use this dir as the simulated home dir (for demos)")
		demoRepo    = flag.String("demo-repo", "", "use this dir as the simulated repo root (for demos)")
	)
	flag.Parse()

	if *showVersion {
		if bi, ok := debug.ReadBuildInfo(); ok {
			fmt.Printf("skillscope %s (%s)\n", version, bi.GoVersion)
		} else {
			fmt.Println("skillscope", version)
		}
		return
	}

	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	repoRoot := scan.FindRepoRoot(cwd)

	if *demoHome != "" {
		home = *demoHome
	}
	if *demoRepo != "" {
		repoRoot = *demoRepo
		cwd = *demoRepo
	}

	ctx := harness.Context{
		CWD:      cwd,
		RepoRoot: repoRoot,
		HomeDir:  home,
	}

	if *jsonMode {
		harnesses := harness.All()
		s := scan.Scanner{Harnesses: harnesses}
		skills := s.Scan(ctx)
		if err := jsonDump(skills, harnesses, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "json error:", err)
			os.Exit(1)
		}
		return
	}

	m := app.NewModel(ctx)
	m.Harnesses = harness.All()
	m.Views = app.AllViews()

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// runNewHarness implements the `skillscope new-harness <id>` subcommand.
// Writes internal/harness/<pkg>/harness.go from the embedded template and
// injects the matching blank-import line into this file (cmd/skillscope/
// main.go). Run from the repo root.
func runNewHarness(args []string) int {
	fs := flag.NewFlagSet("new-harness", flag.ExitOnError)
	name := fs.String("name", "", `display name, e.g. "My Harness"`)
	color := fs.String("color", "#FF66CC", "brand hex color, like #10A37F")
	dryRun := fs.Bool("dry-run", false, "print the files instead of writing them")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: skillscope new-harness <id> [--name X --color #RRGGBB] [--dry-run]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fs.Usage()
		return 2
	}

	spec := scaffold.HarnessSpec{ID: fs.Arg(0), Name: *name, Color: *color}
	path, importLine, src, err := scaffold.NewHarness(spec)
	if err != nil {
		fmt.Fprintln(os.Stderr, "new-harness:", err)
		return 1
	}

	if *dryRun {
		fmt.Println("--- " + path)
		fmt.Print(src)
		fmt.Println("--- (add to cmd/skillscope/main.go)")
		fmt.Println(importLine)
		return 0
	}

	if _, statErr := os.Stat(path); statErr == nil {
		fmt.Fprintln(os.Stderr, "new-harness: refuses to overwrite existing", path)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "new-harness:", err)
		return 1
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "new-harness:", err)
		return 1
	}
	mainPath := filepath.Join("cmd", "skillscope", "main.go")
	mainSrc, err := os.ReadFile(mainPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "new-harness: read main.go:", err)
		return 1
	}
	updated, err := scaffold.InjectImport(string(mainSrc), importLine)
	if err != nil {
		fmt.Fprintln(os.Stderr, "new-harness: inject import:", err)
		return 1
	}
	if err := os.WriteFile(mainPath, []byte(updated), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "new-harness: write main.go:", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "wrote %s\nupdated %s (import inserted)\n", path, mainPath)
	return 0
}

// JSONSchemaVersion is the on-wire contract version for --json output.
// Additive changes (new optional fields) are backward-compatible and keep
// this value. Renames or removals require a major bump (v2, v3, …).
// See docs/schema.md for the full contract.
const JSONSchemaVersion = "v1"

func jsonDump(skills []scan.SkillRecord, harnesses []harness.Harness, w *os.File) error {
	type record struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Harness     string         `json:"harness"`
		Scope       string         `json:"scope"`
		Path        string         `json:"path"`
		Frontmatter map[string]any `json:"frontmatter,omitempty"`
		ParseError  string         `json:"parse_error,omitempty"`
	}
	type envelope struct {
		Schema      string   `json:"schema"`
		GeneratedAt string   `json:"generated_at"`
		Harnesses   []string `json:"harnesses"`
		Skills      []record `json:"skills"`
	}

	recs := make([]record, 0, len(skills))
	for _, s := range skills {
		r := record{
			Name:        s.Name,
			Description: s.Description,
			Harness:     s.Scope.Harness,
			Scope:       s.Scope.Kind.String(),
			Path:        s.Path,
			Frontmatter: s.Frontmatter,
		}
		if s.ParseErr != nil {
			r.ParseError = s.ParseErr.Error()
		}
		recs = append(recs, r)
	}

	hids := make([]string, 0, len(harnesses))
	for _, h := range harnesses {
		hids = append(hids, h.ID())
	}

	env := envelope{
		Schema:      JSONSchemaVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Harnesses:   hids,
		Skills:      recs,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(env)
}
