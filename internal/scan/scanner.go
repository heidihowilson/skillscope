package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/heidihowilson/skillscope/internal/harness"
	"gopkg.in/yaml.v3"
)

// MaxSkillBytes caps the size of a SKILL.md file we'll fully read into
// memory. Real skills are a few KB at most; anything past 1 MiB is either
// a runaway log, an accidentally-committed binary, or a hostile fixture
// trying to OOM the scanner. We record a ParseErr instead of loading it.
const MaxSkillBytes = 1 << 20 // 1 MiB

// SkillRecord is the parsed representation of a single SKILL.md file.
type SkillRecord struct {
	Name        string
	Description string
	Frontmatter map[string]any
	Body        string
	Raw         string // original file contents, byte-exact
	Path        string
	Scope       harness.Scope
	Hash        [32]byte
	Mtime       time.Time
	ParseErr    error
}

// Scanner walks harness scopes and produces SkillRecords.
type Scanner struct {
	Harnesses []harness.Harness
}

// Scan resolves scopes for all harnesses and walks each one concurrently.
//
// `ctx` is the cancellation context — callers (notably the watch-driven
// rescan loop) cancel it to abandon a stale scan. `hctx` is the config bag
// (HomeDir, RepoRoot, CWD) that harnesses use to resolve their scopes; the
// two are deliberately separate concerns.
//
// Each per-scope goroutine checks `ctx.Err()` before doing work and returns
// early on cancellation. Partial results may be returned when cancelled —
// callers should treat the slice as best-effort in that case.
func (s *Scanner) Scan(ctx context.Context, hctx harness.Context) []SkillRecord {
	var (
		mu      sync.Mutex
		results []SkillRecord
		wg      sync.WaitGroup
	)

	for _, h := range s.Harnesses {
		for _, scope := range h.Scopes(hctx) {
			scope := scope
			wg.Add(1)
			go func() {
				defer wg.Done()
				if ctx.Err() != nil {
					return
				}
				recs := walkScope(ctx, scope)
				if ctx.Err() != nil {
					return
				}
				mu.Lock()
				results = append(results, recs...)
				mu.Unlock()
			}()
		}
	}
	wg.Wait()
	return results
}

// walkScope walks one level deep under scope.Path looking for */SKILL.md.
// Honors ctx cancellation between entries so a watch-triggered rescan can
// abandon an in-flight walk promptly.
func walkScope(ctx context.Context, scope harness.Scope) []SkillRecord {
	entries, err := os.ReadDir(scope.Path)
	if err != nil {
		return nil
	}
	var recs []SkillRecord
	for _, e := range entries {
		if ctx.Err() != nil {
			return recs
		}
		if !e.IsDir() {
			continue
		}
		skillPath := filepath.Join(scope.Path, e.Name(), "SKILL.md")
		info, err := os.Lstat(skillPath)
		if err != nil {
			continue
		}
		// Never follow symlinks out of scope root.
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		recs = append(recs, parseSkill(ctx, skillPath, scope, info.ModTime()))
	}
	return recs
}

// parseSkill reads and parses a single SKILL.md file.
//
// ctx is checked before the read so a cancelled scan won't open files
// unnecessarily; parsing itself is fast enough that we don't bother
// checking inside the YAML/frontmatter passes.
func parseSkill(ctx context.Context, path string, scope harness.Scope, mtime time.Time) SkillRecord {
	rec := SkillRecord{Path: path, Scope: scope, Mtime: mtime}

	if err := ctx.Err(); err != nil {
		rec.ParseErr = err
		return rec
	}

	data, err := os.ReadFile(path)
	if err != nil {
		rec.ParseErr = fmt.Errorf("read: %w", err)
		return rec
	}

	// Reject oversized files before they hit the renderer / cache. We
	// blank out Raw so a multi-GB read isn't pinned in memory by the
	// returned record.
	if len(data) > MaxSkillBytes {
		rec.ParseErr = fmt.Errorf("SKILL.md exceeds %d bytes (got %d)", MaxSkillBytes, len(data))
		rec.Raw = ""
		return rec
	}

	// Compute content hash.
	rec.Hash = sha256.Sum256(data)

	// Extract YAML frontmatter between --- delimiters.
	content := string(data)
	rec.Raw = content
	fm, body, parseErr := parseFrontmatter(content)
	rec.Body = body
	rec.ParseErr = parseErr

	if fm != nil {
		rec.Frontmatter = fm
		// Type-asserting frontmatter values: nil means the field is absent
		// (fall back to dirname below), but a non-nil non-string value is a
		// real bug in the SKILL.md — surface it via ParseErr so the UI can
		// flag the row instead of silently dropping the data.
		if v, ok := fm["name"]; ok && v != nil {
			s, isStr := v.(string)
			if !isStr {
				if rec.ParseErr == nil {
					rec.ParseErr = fmt.Errorf("frontmatter name must be a string, got %T", v)
				}
			} else {
				rec.Name = s
			}
		}
		if v, ok := fm["description"]; ok && v != nil {
			s, isStr := v.(string)
			if !isStr {
				if rec.ParseErr == nil {
					rec.ParseErr = fmt.Errorf("frontmatter description must be a string, got %T", v)
				}
			} else {
				rec.Description = s
			}
		}
	}

	// Fall back to directory name if the `name` field is missing or empty.
	// An explicit-but-wrong-type `name` is handled above (ParseErr set); we
	// still want to display *something* in that case, so dirname is a sane
	// last resort regardless of how we got here.
	if rec.Name == "" {
		rec.Name = filepath.Base(filepath.Dir(path))
	}

	return rec
}

// parseFrontmatter splits YAML front matter from markdown body. Tolerates a
// leading UTF-8 BOM, CRLF / CR line endings, and trailing whitespace on the
// `---` delimiter lines — i.e. anything Notepad / git autocrlf / hand-edited
// files on Windows would produce.
func parseFrontmatter(content string) (map[string]any, string, error) {
	// 1. Strip optional UTF-8 BOM.
	content = strings.TrimPrefix(content, "\ufeff")
	// 2. Normalise line endings — CRLF and bare CR both → LF.
	if strings.ContainsAny(content, "\r") {
		content = strings.ReplaceAll(content, "\r\n", "\n")
		content = strings.ReplaceAll(content, "\r", "\n")
	}

	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return nil, content, nil
	}

	// Find the closing `---` line (any trailing whitespace OK).
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx == -1 {
		return nil, content, fmt.Errorf("unclosed frontmatter")
	}

	fmRaw := strings.Join(lines[1:closeIdx], "\n")
	body := strings.Join(lines[closeIdx+1:], "\n")

	var fm map[string]any
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return nil, body, fmt.Errorf("yaml: %w", err)
	}
	return fm, body, nil
}

// FindRepoRoot walks up from dir until it finds a .git directory.
//
// Uses os.Lstat and refuses symlinked .git entries — a symlinked .git would
// silently redirect the project scope outside the actual repo. See CLAUDE.md:
// "Never follow symlinks out of scope."
func FindRepoRoot(dir string) string {
	for {
		info, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil && info.Mode()&os.ModeSymlink == 0 {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// DumpJSON serialises all skills to a simple JSON format for --json mode.
func DumpJSON(recs []SkillRecord, w io.Writer) error {
	if _, err := fmt.Fprintln(w, "["); err != nil {
		return err
	}
	for i, r := range recs {
		comma := ","
		if i == len(recs)-1 {
			comma = ""
		}
		if _, err := fmt.Fprintf(w, "  {\"name\":%q,\"description\":%q,\"harness\":%q,\"scope\":%q,\"path\":%q,\"parse_error\":%q}%s\n",
			r.Name, r.Description, r.Scope.Harness, r.Scope.Kind.String(), r.Path, errStr(r.ParseErr), comma); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, "]"); err != nil {
		return err
	}
	return nil
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
