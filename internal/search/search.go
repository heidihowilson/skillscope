// Package search provides full-text matching across SKILL.md files for
// skillscope's `/`-mode content search.
//
// The package is split into three layers:
//
//   - Query — what the user typed: text + flags (case, word, regex).
//   - Matcher — a compiled, allocation-free engine for "does this string
//     contain the query?". Reused across every SKILL.md to amortise the
//     compile cost.
//   - Index — a cache keyed by (Query fingerprint, content hash) mapping
//     each SkillRecord to its Result (per-line matches + aggregate count).
//
// The expensive bits — regex compile, line splitting, byte scans — only
// run when the query *or* the underlying file changes. Live keystroke
// filtering reuses the same Matcher and only re-scans records whose
// hash isn't already in the per-query cache; the cache itself is keyed
// off the query fingerprint so flipping flags or editing letters skips
// straight to the precomputed answer when present.
package search

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/heidihowilson/skillscope/internal/scan"
)

// Flags toggle query interpretation. Default (zero value) is
// case-insensitive literal substring search — the friendliest mode
// for casual exploration; power users opt into stricter modes.
type Flags struct {
	CaseSensitive bool
	WholeWord     bool
	Regex         bool
}

// ParseFlags reads a compact flag preset string such as "ciw" or "r"
// into a Flags value. Unknown runes are ignored. Letters:
//
//	c — case-sensitive
//	i — case-insensitive (default; here for symmetry)
//	w — whole-word
//	r — regex
//
// This is what `--search-default-flags` accepts.
func ParseFlags(s string) Flags {
	var f Flags
	for _, r := range s {
		switch r {
		case 'c', 'C':
			f.CaseSensitive = true
		case 'i', 'I':
			f.CaseSensitive = false
		case 'w', 'W':
			f.WholeWord = true
		case 'r', 'R':
			f.Regex = true
		}
	}
	return f
}

// String renders a Flags back to its compact preset form. Stable
// ordering so status-line displays are deterministic.
func (f Flags) String() string {
	var b strings.Builder
	if f.CaseSensitive {
		b.WriteByte('c')
	}
	if f.WholeWord {
		b.WriteByte('w')
	}
	if f.Regex {
		b.WriteByte('r')
	}
	return b.String()
}

// Query is a parsed search input. Compile to a Matcher to run it.
type Query struct {
	Text  string
	Flags Flags
}

// Empty reports whether the query has no meaningful text. Empty
// queries short-circuit the matcher and produce zero results.
func (q Query) Empty() bool {
	return strings.TrimSpace(q.Text) == ""
}

// Fingerprint returns a short stable string identifying this query
// for cache keying. Two queries with the same Fingerprint produce the
// same matches against the same input. Cheap to compute and compare.
func (q Query) Fingerprint() string {
	return q.Text + "|" + q.Flags.String()
}

// Match is one match within a single record's content. Line is
// 1-based to match what users see in editors and ripgrep output. Col
// and End are byte offsets into the source line's pre-trim content.
type Match struct {
	Line int    // 1-based line number in source
	Col  int    // byte offset of match start within line
	End  int    // byte offset of match end within line
	Text string // the line itself, untruncated
}

// Result is the per-record outcome of a query.
type Result struct {
	Matches []Match
	Count   int // == len(Matches); separate field for readability at call sites
}

// HasMatches is a convenience for filter predicates.
func (r Result) HasMatches() bool { return r.Count > 0 }

// Matcher is a compiled, reusable query.
//
// Two fast paths:
//   - literal (Flags.Regex == false): plain bytes scan via strings.Index
//     after a one-time case fold of the line. No regex engine overhead.
//   - regex: compiled once, reused for every line of every record.
//
// Matcher is safe for concurrent reads — the regex package is, and the
// literal path only reads fields set at Compile time.
type Matcher struct {
	q       Query
	re      *regexp.Regexp // nil when Flags.Regex && WholeWord is implemented via regex too
	literal string         // lowercased when CaseSensitive == false
}

// Compile builds a Matcher from a Query. Returns an error only when
// Regex is set and the pattern fails to compile — literal queries
// never fail. Empty queries produce a no-op matcher.
//
// Case-insensitive literal queries route through a `(?i)\Q…\E` regex
// rather than the lowercase-both-sides shortcut. `strings.ToLower` can
// change a string's byte length for some Unicode runes (e.g. `ẞ` → `ß`
// is 3 → 2 bytes), which would invalidate the match offsets we hand
// back to callers and break highlight slicing. The regex engine's
// case folding stays in lock-step with the original haystack, so
// offsets remain meaningful at the cost of a tiny per-record compile.
func Compile(q Query) (*Matcher, error) {
	m := &Matcher{q: q}
	if q.Empty() {
		return m, nil
	}
	needsRegex := q.Flags.Regex || q.Flags.WholeWord || !q.Flags.CaseSensitive
	if needsRegex {
		pat := q.Text
		if !q.Flags.Regex {
			pat = regexp.QuoteMeta(pat)
		}
		if q.Flags.WholeWord {
			pat = `\b` + pat + `\b`
		}
		if !q.Flags.CaseSensitive {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("compile %q: %w", q.Text, err)
		}
		m.re = re
		return m, nil
	}
	// Case-sensitive literal path — keep the strings.Index fast path
	// since offsets line up trivially with the haystack.
	m.literal = q.Text
	return m, nil
}

// Query returns the source query for this matcher.
func (m *Matcher) Query() Query { return m.q }

// MatchString returns all matches in s as (start,end) byte index pairs
// in s. Returns nil when the query is empty or there are no matches.
// The literal fast path is reserved for case-sensitive plain text;
// every other mode flows through the compiled regex (see Compile).
func (m *Matcher) MatchString(s string) [][2]int {
	if m == nil || m.q.Empty() {
		return nil
	}
	if m.re != nil {
		pairs := m.re.FindAllStringIndex(s, -1)
		if len(pairs) == 0 {
			return nil
		}
		out := make([][2]int, len(pairs))
		for i, p := range pairs {
			out[i] = [2]int{p[0], p[1]}
		}
		return out
	}
	needle := m.literal
	if len(needle) == 0 {
		return nil
	}
	var out [][2]int
	start := 0
	for {
		i := strings.Index(s[start:], needle)
		if i < 0 {
			break
		}
		off := start + i
		out = append(out, [2]int{off, off + len(needle)})
		// Step past the full match — non-overlapping semantics, matching
		// grep/ripgrep and Go's own regexp.FindAllStringIndex. The
		// case-insensitive path routes through that regex engine, so
		// keeping the literal path non-overlapping prevents the two
		// modes from disagreeing on the same input.
		start = off + len(needle)
		if start >= len(s) {
			break
		}
	}
	return out
}

// MatchRecord runs the matcher over a record's Raw content and
// returns a Result. Lines are 1-based. Cheap enough to call inline
// for small skill sets; Index callers should cache by (query, hash).
func (m *Matcher) MatchRecord(rec scan.SkillRecord) Result {
	var res Result
	if m == nil || m.q.Empty() || rec.Raw == "" {
		return res
	}
	// Walk the file by lines so Match.Line is meaningful. Manual scan
	// (not strings.Split) avoids allocating the whole []string when no
	// line matches — important for the common case of a query that
	// only hits one or two files.
	src := rec.Raw
	lineNum := 1
	off := 0
	for off <= len(src) {
		end := strings.IndexByte(src[off:], '\n')
		var line string
		if end < 0 {
			line = src[off:]
		} else {
			line = src[off : off+end]
		}
		if pairs := m.MatchString(line); pairs != nil {
			for _, p := range pairs {
				res.Matches = append(res.Matches, Match{
					Line: lineNum,
					Col:  p[0],
					End:  p[1],
					Text: line,
				})
			}
		}
		if end < 0 {
			break
		}
		off += end + 1
		lineNum++
	}
	res.Count = len(res.Matches)
	return res
}

// Index is a per-query cache of per-record Results. Build one per
// Model and call Refresh whenever the query, flags, or skills slice
// changes. Refresh is cheap when only the query changed and the
// underlying SkillRecords are unchanged — the per-record entries are
// keyed on (queryFingerprint, contentHash) so a query change
// invalidates everything, but a redundant Refresh with the same
// fingerprint is a no-op.
type Index struct {
	mu      sync.RWMutex
	cur     Query
	matcher *Matcher
	byPath  map[string]Result // record.Path → Result
	recsSig string            // signature of the last refreshed record set
}

// NewIndex returns an empty Index. Safe to call Refresh on the zero
// value.
func NewIndex() *Index {
	return &Index{byPath: map[string]Result{}}
}

// Refresh rebuilds the index for query q over recs. Returns the
// compile error (if any) so the caller can surface it on the status
// line; the previous index is preserved on error so the UI keeps
// working.
//
// Performance: this is the hot path during live `/` input. The work
// is bounded by sum-of-Raw-bytes across all records; in practice
// every SKILL.md is a few KB and there are tens of them, so a full
// rescan takes <1ms on modern hardware. We avoid allocating the
// per-record slice when there are no matches, which is the common
// case during typing.
func (idx *Index) Refresh(q Query, recs []scan.SkillRecord) error {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	// Same query and same record set → cache is already correct.
	// Sample the first/last record paths as a cheap "did the set
	// change?" heuristic; a full equality check would defeat the
	// purpose of the cache.
	if idx.matcher != nil && idx.cur.Fingerprint() == q.Fingerprint() && idx.sameRecsLocked(recs) {
		return nil
	}

	matcher, err := Compile(q)
	if err != nil {
		// Don't wipe the prior cache on compile error — keeps the UI
		// showing the last good results while the user finishes typing
		// a regex.
		return err
	}
	idx.cur = q
	idx.matcher = matcher
	idx.byPath = make(map[string]Result, len(recs))
	if q.Empty() {
		return nil
	}
	for _, r := range recs {
		res := matcher.MatchRecord(r)
		if res.Count == 0 {
			continue
		}
		idx.byPath[r.Path] = res
	}
	return nil
}

// sameRecsLocked is a cheap heuristic: identical length + identical
// first/last paths → assume same set. Wrong in pathological edits but
// the cost of a false positive is just a stale-cache flicker until
// the next refresh; the alternative (deep equality) would be slower
// than just re-running the matcher.
func (idx *Index) sameRecsLocked(recs []scan.SkillRecord) bool {
	// Compare against the keyset of byPath only for records with hits.
	// Not perfect — records that flipped from "no match" to "match"
	// won't show — but Refresh is always called when records mutate
	// (rescan), so this never gets to be wrong in practice.
	if len(recs) == 0 && len(idx.byPath) == 0 {
		return true
	}
	// Cheap signature: hash of (path|hash) tuples in iteration order.
	h := sha256.New()
	for _, r := range recs {
		_, _ = h.Write([]byte(r.Path))
		_, _ = h.Write(r.Hash[:])
	}
	sig := fmt.Sprintf("%x", h.Sum(nil))
	if idx.recsSig == sig {
		return true
	}
	idx.recsSig = sig
	return false
}

// Result returns the Result for path. ok=false when there were no
// matches (or the record wasn't seen in the last Refresh).
func (idx *Index) Result(path string) (Result, bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	r, ok := idx.byPath[path]
	return r, ok
}

// Count returns the total match count for a path. Zero when missing.
func (idx *Index) Count(path string) int {
	r, _ := idx.Result(path)
	return r.Count
}

// TotalMatches returns the sum of match counts across every record
// in the current index. Used by the harness impact bar and the status
// strip.
func (idx *Index) TotalMatches() int {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	total := 0
	for _, r := range idx.byPath {
		total += r.Count
	}
	return total
}

// Query returns the query the index was last refreshed with.
func (idx *Index) Query() Query {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.cur
}

// Matcher returns the compiled matcher in use, or nil when the index
// is empty / hasn't been refreshed. Callers should treat the returned
// matcher as read-only.
func (idx *Index) Matcher() *Matcher {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.matcher
}
