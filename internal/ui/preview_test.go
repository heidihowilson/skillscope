package ui

import (
	"context"
	"fmt"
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

// TestPreview_EvictsOldestPastCap inserts more than previewCacheCap
// entries and verifies the oldest one is gone while the newest survives.
// Guards against an accidental revert to the unbounded map.
func TestPreview_EvictsOldestPastCap(t *testing.T) {
	var p Preview
	// Pre-populate with previewCacheCap+50 distinct records.
	total := previewCacheCap + 50
	recs := make([]*scan.SkillRecord, total)
	for i := 0; i < total; i++ {
		r := &scan.SkillRecord{}
		// Make hash unique per i so Key() differs.
		r.Hash[0] = byte(i)
		r.Hash[1] = byte(i >> 8)
		recs[i] = r
		p.Set(Key(r, 80), []string{fmt.Sprintf("line-%d", i)})
	}

	// The very first insert should have been evicted.
	if _, ok := p.Get(recs[0], 80); ok {
		t.Errorf("expected oldest entry to be evicted, still present")
	}
	// The most recent insert should still be there.
	if _, ok := p.Get(recs[total-1], 80); !ok {
		t.Errorf("expected newest entry to be present, got miss")
	}
}

// TestRawCache_EvictsOldestPastCap is the package-level mirror of the
// Preview eviction test for the raw-highlight cache.
func TestRawCache_EvictsOldestPastCap(t *testing.T) {
	total := previewCacheCap + 50
	recs := make([]*scan.SkillRecord, total)
	for i := 0; i < total; i++ {
		r := &scan.SkillRecord{Raw: fmt.Sprintf("body %d\n", i)}
		// Unique hash per i; avoid colliding with other tests by
		// pushing into the high bytes.
		r.Hash[10] = byte(i)
		r.Hash[11] = byte(i >> 8)
		r.Hash[12] = 0x42
		recs[i] = r
		_ = RawLines(r)
	}

	rawCache.mu.Lock()
	defer rawCache.mu.Unlock()
	if rawCache.items == nil {
		t.Fatal("rawCache.items nil after inserts")
	}
	if rawCache.items.Len() > previewCacheCap {
		t.Errorf("rawCache size %d > cap %d", rawCache.items.Len(), previewCacheCap)
	}
	// Oldest gone, newest present.
	oldestKey := fmt.Sprintf("%x", recs[0].Hash)
	if _, ok := rawCache.items.Peek(oldestKey); ok {
		t.Error("expected oldest raw-cache entry evicted")
	}
	newestKey := fmt.Sprintf("%x", recs[total-1].Hash)
	if _, ok := rawCache.items.Peek(newestKey); !ok {
		t.Error("expected newest raw-cache entry present")
	}
}

// TestRender_ReturnsNilOnCancelledContext locks down the cooperative
// cancellation contract: when the context is already cancelled at call
// time Render returns nil so the caller can drop the result instead of
// caching stale work.
func TestRender_ReturnsNilOnCancelledContext(t *testing.T) {
	rec := &scan.SkillRecord{
		Body:        "# Heading\n\nSome body content here.\n",
		Frontmatter: map[string]any{"name": "x", "description": "y"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := Render(ctx, rec, 80); got != nil {
		t.Errorf("Render with cancelled ctx returned %d lines, want nil", len(got))
	}
}

// TestRender_ReturnsLinesOnLiveContext is the positive control — without
// cancellation Render must still produce its rendered lines so the cache
// has something to store.
func TestRender_ReturnsLinesOnLiveContext(t *testing.T) {
	rec := &scan.SkillRecord{
		Body:        "# Heading\n\nbody\n",
		Frontmatter: map[string]any{"name": "x"},
	}
	lines := Render(context.Background(), rec, 80)
	if len(lines) == 0 {
		t.Fatal("Render with live ctx returned no lines")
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
