package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/heidihowilson/skillscope/internal/app"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/search"

	// Register harnesses.
	_ "github.com/heidihowilson/skillscope/internal/harness/antigravity"
	_ "github.com/heidihowilson/skillscope/internal/harness/claudecode"
	_ "github.com/heidihowilson/skillscope/internal/harness/codex"
	_ "github.com/heidihowilson/skillscope/internal/harness/cursor"
	_ "github.com/heidihowilson/skillscope/internal/harness/opencode"

	// Register views (order = key index).
	_ "github.com/heidihowilson/skillscope/internal/view/diff"
	_ "github.com/heidihowilson/skillscope/internal/view/hits"
	_ "github.com/heidihowilson/skillscope/internal/view/matrix"
	_ "github.com/heidihowilson/skillscope/internal/view/tree"
)

var version = "dev"

func main() {
	var (
		showVersion       = flag.Bool("version", false, "print version and exit")
		jsonMode          = flag.Bool("json", false, "dump skills as JSON and exit (no TUI)")
		watchMode         = flag.Bool("watch", false, "live-refresh on filesystem changes (TUI only)")
		demoHome          = flag.String("demo-home", "", "use this dir as the simulated home dir (for demos)")
		demoRepo          = flag.String("demo-repo", "", "use this dir as the simulated repo root (for demos)")
		searchView        = flag.String("search-view", "", "default view while a search is active (matrix|tree|diff|hits)")
		searchDefaultFlgs = flag.String("search-default-flags", "", "preset search flags as a compact string (c=case w=word r=regex), e.g. \"cw\"")
		searchDiffMode    = flag.String("search-diff-mode", "highlight", "diff view's search behavior: highlight|filter|column")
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

	hctx := harness.Context{
		CWD:      cwd,
		RepoRoot: repoRoot,
		HomeDir:  home,
	}

	if *jsonMode {
		harnesses := harness.All()
		s := scan.Scanner{Harnesses: harnesses}
		skills := s.Scan(context.Background(), hctx)
		if err := jsonDump(skills, harnesses, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "json error:", err)
			os.Exit(1)
		}
		return
	}

	m := app.NewModel(hctx)
	m.Harnesses = harness.All()
	m.Views = app.AllViews()

	// Search-config wiring. Unknown values are silently dropped with a
	// warning so a typo can't break startup — the user lands in defaults
	// instead.
	if *searchView != "" {
		valid := false
		for _, v := range m.Views {
			if v.ID() == *searchView {
				valid = true
				break
			}
		}
		if valid {
			m.SearchView = *searchView
		} else {
			fmt.Fprintf(os.Stderr, "warn: --search-view=%q is not a registered view (ignored)\n", *searchView)
		}
	}
	if *searchDefaultFlgs != "" {
		m.SearchFlags = search.ParseFlags(*searchDefaultFlgs)
	}
	if *searchDiffMode != "" {
		switch app.SearchDiffMode(*searchDiffMode) {
		case app.SearchDiffHighlight, app.SearchDiffFilter, app.SearchDiffColumn:
			m.SearchDiffMode = app.SearchDiffMode(*searchDiffMode)
		default:
			fmt.Fprintf(os.Stderr, "warn: --search-diff-mode=%q invalid (highlight|filter|column); defaulting to highlight\n", *searchDiffMode)
		}
	}

	p := tea.NewProgram(m, tea.WithAltScreen())

	if *watchMode {
		events, stop, err := scan.Watch(harness.All(), hctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "watch:", err)
		} else {
			defer func() { _ = stop() }()
			go func() {
				for range events {
					p.Send(app.WatchTriggerMsg{})
				}
			}()
		}
	}

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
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
