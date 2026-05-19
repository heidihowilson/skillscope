package scan_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/scan"
)

// manyScopeHarness exposes a configurable number of identical scope roots
// (all rooted at the same path) so we can pile up enough per-scope work
// to make cancellation observable. Each scope-root holds many skill dirs.
type manyScopeHarness struct {
	root  string
	count int
}

func (manyScopeHarness) ID() string            { return "manyscope" }
func (manyScopeHarness) Name() string          { return "manyscope" }
func (manyScopeHarness) Color() lipgloss.Color { return lipgloss.Color("#000000") }
func (h manyScopeHarness) Scopes(_ harness.Context) []harness.Scope {
	out := make([]harness.Scope, h.count)
	for i := range out {
		out[i] = harness.Scope{Harness: "manyscope", Kind: harness.User, Path: h.root}
	}
	return out
}

// TestScanRespectsCancelledContext asserts that a context cancelled before
// Scan starts returns no results — the per-scope goroutines see ctx.Err()
// at the top and bail immediately. The number-of-scopes amplification
// makes this robust against goroutine scheduling: even if a few slip
// through, a pre-cancelled ctx must keep the total output well below the
// uncancelled case.
func TestScanRespectsCancelledContext(t *testing.T) {
	root := t.TempDir()
	// Plant a bunch of skill dirs so an uncancelled scan would return
	// many records. 50 dirs * 20 scope-copies = 1000 potential records.
	for i := 0; i < 50; i++ {
		dir := filepath.Join(root, "skill-"+itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: skill-" + itoa(i) + "\n---\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	h := manyScopeHarness{root: root, count: 20}
	s := scan.Scanner{Harnesses: []harness.Harness{h}}

	// Sanity: uncancelled scan returns the full set (50 dirs * 20 scopes).
	uncancelled := s.Scan(t.Context(), harness.Context{})
	if len(uncancelled) != 50*20 {
		t.Fatalf("uncancelled baseline: got %d, want %d", len(uncancelled), 50*20)
	}

	// Pre-cancelled ctx: every per-scope goroutine should see ctx.Err()
	// at its entry check and skip the walk entirely.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := s.Scan(ctx, harness.Context{})
	if len(got) != 0 {
		t.Errorf("cancelled scan returned %d records, want 0", len(got))
	}
}

// TestScanCancelMidFlight cancels the context after Scan has already
// started a goroutine for at least one scope but before they all finish.
// Because cancellation is cooperative we can't guarantee an exact count,
// only that the cancelled-mid-flight result is strictly less than the
// uncancelled baseline — confirming the early-exit fired for at least
// one scope's worth of work.
//
// This test is intentionally loose: glamour-style sync work doesn't honor
// context, so the realistic guarantee is "cancel reduces wasted work,"
// not "cancel produces deterministic counts."
func TestScanCancelMidFlight(t *testing.T) {
	root := t.TempDir()
	// 200 dirs ensures walkScope spends measurable time per scope so the
	// cancel has room to land between scopes.
	for i := 0; i < 200; i++ {
		dir := filepath.Join(root, "skill-"+itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: s" + itoa(i) + "\n---\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 100 scope-copies so there's a long queue to cancel partway through.
	h := manyScopeHarness{root: root, count: 100}
	s := scan.Scanner{Harnesses: []harness.Harness{h}}

	ctx, cancel := context.WithCancel(context.Background())
	// Fire the cancel from another goroutine right after Scan starts.
	// 1ms is enough for several scope goroutines to start walking under
	// any plausible scheduler.
	go func() {
		time.Sleep(time.Millisecond)
		cancel()
	}()

	got := s.Scan(ctx, harness.Context{})
	// 200 * 100 = 20_000 is the uncancelled max. A mid-flight cancel
	// must produce strictly less than that, otherwise the early-exit
	// checks aren't doing anything.
	if len(got) >= 200*100 {
		t.Errorf("mid-flight cancel produced %d records, expected < %d (cancellation did nothing)", len(got), 200*100)
	}
}

// itoa is a tiny strconv.Itoa to keep this file's import list lean.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	n := len(b)
	neg := i < 0
	if neg {
		i = -i
	}
	for i > 0 {
		n--
		b[n] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		n--
		b[n] = '-'
	}
	return string(b[n:])
}
