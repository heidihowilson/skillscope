package ui

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/heidihowilson/skillscope/internal/scan"
	"gopkg.in/yaml.v3"
)

// LineMatcher is the minimal interface ui needs from a search matcher.
// Stays a local interface so this package doesn't import internal/search
// (which would bring chroma + glamour into the matcher's reverse-deps).
type LineMatcher interface {
	MatchString(s string) [][2]int
}

// HighlightMatches returns a copy of lines with every match wrapped in
// an underlined+bold accent style. ANSI escapes in the input are
// stripped per-line before matching so we don't confuse the matcher
// with chroma's color codes, then re-rendered as plain text with only
// the match highlights — a deliberate trade: while a search is active
// the user wants matches to dominate visually, not chroma's tokens.
func HighlightMatches(lines []string, matcher LineMatcher) []string {
	if matcher == nil {
		return lines
	}
	out := make([]string, len(lines))
	hi := lipgloss.NewStyle().Bold(true).Underline(true).
		Foreground(ColorAccent)
	for i, line := range lines {
		plain := ansi.Strip(line)
		ranges := matcher.MatchString(plain)
		if len(ranges) == 0 {
			// No matches → preserve the original (possibly chroma-styled) line.
			out[i] = line
			continue
		}
		var b strings.Builder
		cur := 0
		for _, p := range ranges {
			if p[0] < cur {
				continue
			}
			if p[0] > cur {
				b.WriteString(plain[cur:p[0]])
			}
			b.WriteString(hi.Render(plain[p[0]:p[1]]))
			cur = p[1]
		}
		if cur < len(plain) {
			b.WriteString(plain[cur:])
		}
		out[i] = b.String()
	}
	return out
}

// MatchLines returns the indexes (into lines) of every line that
// contains at least one match. Stable order — useful as a direct
// driver for "scroll to first / next match" navigation.
func MatchLines(lines []string, matcher LineMatcher) []int {
	if matcher == nil {
		return nil
	}
	var hits []int
	for i, line := range lines {
		plain := ansi.Strip(line)
		if matcher.MatchString(plain) != nil {
			hits = append(hits, i)
		}
	}
	return hits
}

// previewCacheCap bounds both the per-Preview rendered cache and the
// package-level raw-highlight cache. ~256 distinct (skill, width) pairs
// covers any realistic working set while bounding heap growth to a few
// MB even with worst-case content.
const previewCacheCap = 256

// minRenderWidth is the floor for the width handed to glamour. Below
// this, wrap math collapses and the renderer produces unusable output.
const minRenderWidth = 10

// PreviewMode controls how the preview is shown.
//
//	PreviewOff   — no preview rendered.
//	PreviewSide  — preview opens in the right ~40% of the screen alongside
//	               the active view.
//	PreviewModal — preview opens as a floating overlay centered on top of
//	               the underlying view.
type PreviewMode int

const (
	PreviewOff PreviewMode = iota
	PreviewSide
	PreviewModal
)

// Preview is a thread-safe, bounded cache of pre-rendered skill body
// lines keyed by (skill hash, width). Rendering is expensive (glamour
// parses markdown synchronously); the caller does the render in a
// goroutine via `Render` and stores the result with `Set`. View()
// should only ever call `Get` — never block on `Render`.
//
// Backed by an LRU of `previewCacheCap` entries — unbounded growth
// would otherwise leak across many skills × resize events.
type Preview struct {
	mu    sync.Mutex
	cache *lru.Cache[string, []string]
}

// Key returns the cache key for (rec, width). Empty when rec is nil.
func Key(rec *scan.SkillRecord, width int) string {
	if rec == nil {
		return ""
	}
	return fmt.Sprintf("%x|%d", rec.Hash, width)
}

// Get returns cached lines for (rec, width). ok=false means the render
// hasn't completed yet — the caller should show a placeholder and the
// state machine should be dispatching a Render goroutine to fill it in.
func (p *Preview) Get(rec *scan.SkillRecord, width int) (lines []string, ok bool) {
	if rec == nil {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache == nil {
		return nil, false
	}
	return p.cache.Get(Key(rec, width))
}

// Set stores rendered lines under `key`.
func (p *Preview) Set(key string, lines []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache == nil {
		c, err := lru.New[string, []string](previewCacheCap)
		if err != nil {
			// lru.New only errors on non-positive size; previewCacheCap
			// is a positive const so this branch is unreachable.
			return
		}
		p.cache = c
	}
	p.cache.Add(key, lines)
}

// RawLines returns the original file content split on newlines, with
// chroma syntax highlighting applied: yaml lexer on the frontmatter,
// markdown on the body. Cached per file-hash so we don't re-tokenise
// on every keystroke.
//
// "Raw" here means "shown literally instead of glamour-rendered" — the
// content structure is unchanged, only ANSI color is added.
func RawLines(rec *scan.SkillRecord) []string {
	if rec == nil {
		return nil
	}
	rawCache.mu.Lock()
	defer rawCache.mu.Unlock()
	if rawCache.items == nil {
		c, err := lru.New[string, []string](previewCacheCap)
		if err != nil {
			// Unreachable: previewCacheCap is a positive const.
			return strings.Split(highlightSkillSource(strings.TrimRight(rec.Raw, "\n")), "\n")
		}
		rawCache.items = c
	}
	key := fmt.Sprintf("%x", rec.Hash)
	if v, ok := rawCache.items.Get(key); ok {
		return v
	}
	content := strings.TrimRight(rec.Raw, "\n")
	lines := strings.Split(highlightSkillSource(content), "\n")
	rawCache.items.Add(key, lines)
	return lines
}

// rawCache holds chroma-highlighted output keyed by file content hash.
// Highlighting is deterministic for a given (content, style) so we don't
// need to invalidate on theme switch — that happens once at process start.
// Bounded LRU so a long session over a huge skill set can't grow without
// limit.
var rawCache struct {
	mu    sync.Mutex
	items *lru.Cache[string, []string]
}

// highlightSkillSource splits content into the YAML frontmatter (if any)
// and the markdown body, applies the appropriate chroma lexer to each,
// and returns the concatenated colored output.
func highlightSkillSource(content string) string {
	fm, body := splitFrontmatter(content)
	var out strings.Builder
	if fm != "" {
		out.WriteString(highlightWith(fm, "yaml"))
	}
	if body != "" {
		out.WriteString(highlightWith(body, "markdown"))
	}
	if out.Len() == 0 {
		return content
	}
	return out.String()
}

// splitFrontmatter splits raw SKILL.md content into the leading `---`
// fenced YAML block (including both `---` delimiter lines) and the body
// after it. If there's no frontmatter, returns ("", content).
func splitFrontmatter(content string) (fm, body string) {
	const open = "---\n"
	if !strings.HasPrefix(content, open) {
		return "", content
	}
	rest := content[len(open):]
	end := strings.Index(rest, "\n---")
	if end == -1 {
		return "", content
	}
	// fm includes both delimiter lines + trailing newline.
	fm = open + rest[:end] + "\n---\n"
	body = strings.TrimPrefix(rest[end+len("\n---"):], "\n")
	return fm, body
}

// chromaStyle picks a chroma style appropriate for the terminal
// background. Resolved once at first use.
var chromaStyle = sync.OnceValue(func() string {
	if lipgloss.HasDarkBackground() {
		return "monokai"
	}
	return "github"
})

func highlightWith(src, lang string) string {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	style := styles.Get(chromaStyle())
	if style == nil {
		style = styles.Fallback
	}
	formatter := formatters.Get("terminal256")
	if formatter == nil {
		return src
	}
	iter, err := lexer.Tokenise(nil, src)
	if err != nil {
		return src
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, iter); err != nil {
		return src
	}
	return buf.String()
}

// Render is the heavyweight glamour pass. Call from a goroutine (via
// tea.Cmd) — never inline from Update or View.
//
// ctx is checked before the glamour pass and again before returning the
// result. Returns nil when cancelled — callers should treat nil as
// "discard, don't cache." Glamour itself can't be interrupted, so the
// cancellation is cooperative: a cancelled render still finishes the
// glamour call but its result is dropped before being returned.
func Render(ctx context.Context, rec *scan.SkillRecord, width int) []string {
	if rec == nil {
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	if width < minRenderWidth {
		width = minRenderWidth
	}
	full := buildFullMarkdown(rec)
	r, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return strings.Split(strings.TrimRight(full, "\n"), "\n")
	}
	out, err := r.Render(full)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return strings.Split(strings.TrimRight(full, "\n"), "\n")
	}
	return strings.Split(strings.TrimRight(out, "\n"), "\n")
}

// Window returns the slice of lines visible at scroll offset, padded
// with full-width blank lines up to `height`.
func Window(lines []string, scroll, height, width int) string {
	if height < 1 {
		height = 1
	}
	n := len(lines)
	if n == 0 {
		blank := strings.Repeat(" ", width)
		out := make([]string, height)
		for i := range out {
			out[i] = blank
		}
		return strings.Join(out, "\n")
	}
	if scroll < 0 {
		scroll = 0
	}
	if scroll > n {
		scroll = n
	}
	end := scroll + height
	if end > n {
		end = n
	}
	visible := append([]string{}, lines[scroll:end]...)
	for len(visible) < height {
		visible = append(visible, strings.Repeat(" ", width))
	}
	return strings.Join(visible, "\n")
}

// ClampScroll bounds scroll to [0, max(0, len(lines)-height)].
func ClampScroll(lines []string, scroll, height int) int {
	maxS := len(lines) - height
	if maxS < 0 {
		maxS = 0
	}
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxS {
		scroll = maxS
	}
	return scroll
}

// RenderHeader returns the always-visible info strip above the preview
// body.
func RenderHeader(rec *scan.SkillRecord, width int) string {
	if rec == nil {
		return DimStyle.Width(width).Render("  no skill selected")
	}
	lines := []string{
		BoldStyle.Render(rec.Name),
		DimStyle.Render(fmt.Sprintf("%s  %s  %s", rec.Scope.Harness, rec.Scope.Kind, rec.Scope.Path)),
		DimStyle.Render(fmt.Sprintf("%s  %d bytes", rec.Mtime.Format("2006-01-02 15:04"), fileSize(rec))),
	}
	if rec.ParseErr != nil {
		lines = append(lines, ErrorStyle.Render("parse error: "+rec.ParseErr.Error()))
	}
	return lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(ColorBorder).
		Render(strings.Join(lines, "\n"))
}

// RenderScrollIndicator returns a "12–34 / 56"-style indicator. Empty when
// the body fits in the available height.
func RenderScrollIndicator(scroll, height, total int) string {
	if total <= height {
		return ""
	}
	first := scroll + 1
	last := scroll + height
	if last > total {
		last = total
	}
	return DimStyle.Render(fmt.Sprintf("↕ %d–%d / %d", first, last, total))
}

// Placeholder is what we show in the body area while a render is in
// flight. Centered "rendering…" so the user sees something is happening
// rather than a frozen empty box.
func Placeholder(width, height int) string {
	if height < 1 {
		height = 1
	}
	style := lipgloss.NewStyle().
		Width(width).
		Height(height).
		Align(lipgloss.Center, lipgloss.Center).
		Foreground(ColorFgDim).
		Italic(true)
	return style.Render("rendering…")
}

func buildFullMarkdown(rec *scan.SkillRecord) string {
	if rec.Frontmatter == nil {
		return rec.Body
	}
	out, _ := yaml.Marshal(rec.Frontmatter)
	return "```yaml\n" + string(out) + "```\n\n" + rec.Body
}

func fileSize(rec *scan.SkillRecord) int64 {
	return int64(len(rec.Body))
}
