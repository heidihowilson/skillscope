package diff

import (
	"reflect"
	"testing"
)

func TestAlignLines_Identical(t *testing.T) {
	left := []string{"a", "b", "c"}
	right := []string{"a", "b", "c"}
	got := AlignLines(left, right)
	want := []DiffPair{
		{Op: OpEqual, Left: "a", Right: "a"},
		{Op: OpEqual, Left: "b", Right: "b"},
		{Op: OpEqual, Left: "c", Right: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestAlignLines_Insert(t *testing.T) {
	left := []string{"a", "c"}
	right := []string{"a", "b", "c"}
	got := AlignLines(left, right)
	want := []DiffPair{
		{Op: OpEqual, Left: "a", Right: "a"},
		{Op: OpInsert, Left: "", Right: "b"},
		{Op: OpEqual, Left: "c", Right: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestAlignLines_Delete(t *testing.T) {
	left := []string{"a", "b", "c"}
	right := []string{"a", "c"}
	got := AlignLines(left, right)
	want := []DiffPair{
		{Op: OpEqual, Left: "a", Right: "a"},
		{Op: OpDelete, Left: "b", Right: ""},
		{Op: OpEqual, Left: "c", Right: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// A delete immediately followed by an insert collapses into a single
// "changed" pair so swaps stay aligned.
func TestAlignLines_ChangedMergesAdjacentDelIns(t *testing.T) {
	left := []string{"hello", "world"}
	right := []string{"hello", "WORLD"}
	got := AlignLines(left, right)
	want := []DiffPair{
		{Op: OpEqual, Left: "hello", Right: "hello"},
		{Op: OpChanged, Left: "world", Right: "WORLD"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestAlignChars_BasicReplace(t *testing.T) {
	// "world" → "WORLD" is a five-rune replacement with no common chars.
	// LCS walkback emits the inserts before the deletes for this layout —
	// both sides still render correctly because deletes go to the left
	// stream, inserts to the right stream regardless of emit order.
	got := AlignChars("world", "WORLD")
	delText, insText := collectByOp(got)
	if delText != "world" {
		t.Errorf("delete text: got %q, want %q", delText, "world")
	}
	if insText != "WORLD" {
		t.Errorf("insert text: got %q, want %q", insText, "WORLD")
	}
}

func TestAlignChars_SharedPrefixSuffix(t *testing.T) {
	// "model: opus" → "model: sonnet" should keep the "model: " prefix
	// as a common OpEqual run. LCS may also match further shared chars
	// (e.g. the 'o' in "opus"/"sonnet"), so we don't assert specific
	// del/ins text — we assert the reconstruction is correct.
	left, right := "model: opus", "model: sonnet"
	got := AlignChars(left, right)
	if got[0].Op != OpEqual || got[0].Text != "model: " {
		t.Errorf("first segment: got %+v, want OpEqual %q", got[0], "model: ")
	}
	assertReconstruction(t, got, left, right)
}

// assertReconstruction confirms that walking the segments and routing
// OpEqual → both, OpDelete → left, OpInsert → right produces the original
// inputs byte-for-byte. This is the invariant the renderer depends on.
func assertReconstruction(t *testing.T, segs []CharSegment, left, right string) {
	t.Helper()
	var lb, rb string
	for _, s := range segs {
		switch s.Op {
		case OpEqual:
			lb += s.Text
			rb += s.Text
		case OpDelete:
			lb += s.Text
		case OpInsert:
			rb += s.Text
		}
	}
	if lb != left {
		t.Errorf("left reconstruction: got %q, want %q", lb, left)
	}
	if rb != right {
		t.Errorf("right reconstruction: got %q, want %q", rb, right)
	}
}

func collectByOp(segs []CharSegment) (del, ins string) {
	for _, s := range segs {
		switch s.Op {
		case OpDelete:
			del += s.Text
		case OpInsert:
			ins += s.Text
		}
	}
	return
}

func TestAlignChars_PureInsert(t *testing.T) {
	got := AlignChars("abc", "abXc")
	want := []CharSegment{
		{Op: OpEqual, Text: "ab"},
		{Op: OpInsert, Text: "X"},
		{Op: OpEqual, Text: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestAlignChars_PureDelete(t *testing.T) {
	got := AlignChars("abXc", "abc")
	want := []CharSegment{
		{Op: OpEqual, Text: "ab"},
		{Op: OpDelete, Text: "X"},
		{Op: OpEqual, Text: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// Critical regression: with insertion in the middle, every later line
// must still pair up to its equal counterpart, not slip out of phase.
func TestAlignLines_NoCascadingShift(t *testing.T) {
	left := []string{"a", "b", "c", "d"}
	right := []string{"a", "INSERTED", "b", "c", "d"}
	got := AlignLines(left, right)
	want := []DiffPair{
		{Op: OpEqual, Left: "a", Right: "a"},
		{Op: OpInsert, Left: "", Right: "INSERTED"},
		{Op: OpEqual, Left: "b", Right: "b"},
		{Op: OpEqual, Left: "c", Right: "c"},
		{Op: OpEqual, Left: "d", Right: "d"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
