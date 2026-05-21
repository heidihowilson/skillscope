package search_test

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/search"
)

func mkRec(path, body string) scan.SkillRecord {
	r := scan.SkillRecord{Path: path, Raw: body, Body: body}
	r.Hash = sha256.Sum256([]byte(body))
	return r
}

func TestParseFlags(t *testing.T) {
	cases := []struct {
		in   string
		want search.Flags
	}{
		{"", search.Flags{}},
		{"c", search.Flags{CaseSensitive: true}},
		{"cw", search.Flags{CaseSensitive: true, WholeWord: true}},
		{"ciw", search.Flags{CaseSensitive: false, WholeWord: true}},
		{"r", search.Flags{Regex: true}},
		{"CWR", search.Flags{CaseSensitive: true, WholeWord: true, Regex: true}},
		// Unknown chars ignored.
		{"q!#z", search.Flags{}},
		// 'i' resets case-sensitivity even if 'c' came earlier.
		{"ci", search.Flags{CaseSensitive: false}},
	}
	for _, c := range cases {
		got := search.ParseFlags(c.in)
		if got != c.want {
			t.Errorf("ParseFlags(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestFlagsStringRoundtrip(t *testing.T) {
	cases := []search.Flags{
		{},
		{CaseSensitive: true},
		{WholeWord: true},
		{Regex: true},
		{CaseSensitive: true, WholeWord: true, Regex: true},
	}
	for _, f := range cases {
		got := search.ParseFlags(f.String())
		if got != f {
			t.Errorf("roundtrip %+v → %q → %+v", f, f.String(), got)
		}
	}
}

func TestCompileEmpty(t *testing.T) {
	m, err := search.Compile(search.Query{})
	if err != nil {
		t.Fatalf("Compile empty: %v", err)
	}
	if m.MatchString("anything") != nil {
		t.Error("empty query matched something")
	}
}

func TestCompileInvalidRegex(t *testing.T) {
	_, err := search.Compile(search.Query{Text: "(unclosed", Flags: search.Flags{Regex: true}})
	if err == nil {
		t.Error("expected compile error for invalid regex")
	}
}

func TestMatchStringLiteral(t *testing.T) {
	tests := []struct {
		name      string
		hay       string
		query     string
		flags     search.Flags
		wantStart []int // wantStart[i] is start byte of match i
	}{
		{"single", "hello world", "world", search.Flags{}, []int{6}},
		{"case-insensitive default", "Hello World", "world", search.Flags{}, []int{6}},
		{"case-sensitive miss", "Hello World", "world", search.Flags{CaseSensitive: true}, nil},
		{"case-sensitive hit", "Hello World", "World", search.Flags{CaseSensitive: true}, []int{6}},
		// Non-overlapping semantics (matches grep / ripgrep / Go regexp):
		// "aa" in "aaaa" matches at 0 and 2, not at 1.
		{"non-overlapping", "aaaa", "aa", search.Flags{}, []int{0, 2}},
		{"no match", "abc", "xyz", search.Flags{}, nil},
		{"empty haystack", "", "x", search.Flags{}, nil},
		// Whole-word semantics match grep/ripgrep: \b is a transition
		// between \w and \W. So "kubectl-pro" *does* contain a whole-word
		// "kubectl" (the `-` is a word boundary). "kubectlpro" does not.
		{"whole-word substring rejected", "kubectlpro", "kubectl", search.Flags{WholeWord: true}, nil},
		{"whole-word match standalone", "use kubectl now", "kubectl", search.Flags{WholeWord: true}, []int{4}},
		{"whole-word match with punctuation boundary", "kubectl-pro", "kubectl", search.Flags{WholeWord: true}, []int{0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := search.Compile(search.Query{Text: tt.query, Flags: tt.flags})
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got := m.MatchString(tt.hay)
			if len(got) != len(tt.wantStart) {
				t.Fatalf("got %d matches, want %d (%v)", len(got), len(tt.wantStart), got)
			}
			for i, want := range tt.wantStart {
				if got[i][0] != want {
					t.Errorf("match %d start = %d, want %d", i, got[i][0], want)
				}
			}
		})
	}
}

// TestMatchStringUnicodeOffsetsValid guards against the "lowercase
// changes byte length" trap. ẞ (U+1E9E) lowercases to ß (U+00DF) —
// 3 bytes to 2 — so a naïve ToLower-both-sides literal scan would
// return offsets into a shorter string that slice the original at
// invalid positions. The fix routes case-insensitive matching
// through (?i) regex, where offsets line up with the haystack.
func TestMatchStringUnicodeOffsetsValid(t *testing.T) {
	hay := "prefix ẞ suffix needle"
	m, err := search.Compile(search.Query{Text: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	pairs := m.MatchString(hay)
	if len(pairs) != 1 {
		t.Fatalf("got %d matches, want 1", len(pairs))
	}
	// The slice must be valid against the original haystack.
	got := hay[pairs[0][0]:pairs[0][1]]
	if got != "needle" {
		t.Errorf("slice with returned offsets = %q, want %q", got, "needle")
	}
}

func TestMatchStringRegex(t *testing.T) {
	m, err := search.Compile(search.Query{Text: `k[u8]bectl`, Flags: search.Flags{Regex: true}})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	got := m.MatchString("run kubectl, but not k8bectl-prod oh wait k8bectl")
	// k8bectl-prod is a match (regex doesn't impose word boundary), and k8bectl at end.
	if len(got) < 2 {
		t.Errorf("regex got %d matches, want >=2: %v", len(got), got)
	}
}

func TestMatchRecord(t *testing.T) {
	body := `---
name: deploy-rules
description: deployment helpers
---
Then run kubectl apply -f manifest.yaml
or kubectl delete pod xyz
finally check kubectl get pods`
	rec := mkRec("/x/SKILL.md", body)
	m, err := search.Compile(search.Query{Text: "kubectl"})
	if err != nil {
		t.Fatal(err)
	}
	res := m.MatchRecord(rec)
	if res.Count != 3 {
		t.Errorf("count = %d, want 3 (matches: %+v)", res.Count, res.Matches)
	}
	// Line numbers should be 1-based and increasing.
	for i, mm := range res.Matches {
		if mm.Line < 1 {
			t.Errorf("match %d has 0-line", i)
		}
		if i > 0 && res.Matches[i-1].Line > mm.Line {
			t.Errorf("match line numbers not non-decreasing: %d then %d", res.Matches[i-1].Line, mm.Line)
		}
		if !strings.Contains(mm.Text, "kubectl") {
			t.Errorf("match %d text = %q, missing 'kubectl'", i, mm.Text)
		}
	}
}

func TestMatchRecordFrontmatterHit(t *testing.T) {
	// A query that only hits in frontmatter still counts — we search Raw.
	body := `---
name: rolling-release
description: blue-green deploy
---
nothing relevant here`
	rec := mkRec("/x/SKILL.md", body)
	m, _ := search.Compile(search.Query{Text: "blue-green"})
	res := m.MatchRecord(rec)
	if res.Count != 1 {
		t.Fatalf("expected 1 frontmatter match, got %d", res.Count)
	}
	if res.Matches[0].Line != 3 {
		t.Errorf("line = %d, want 3", res.Matches[0].Line)
	}
}

func TestMatchRecordEmptyRaw(t *testing.T) {
	rec := scan.SkillRecord{Path: "/x", Raw: ""}
	m, _ := search.Compile(search.Query{Text: "anything"})
	res := m.MatchRecord(rec)
	if res.Count != 0 {
		t.Errorf("empty Raw should produce 0 matches, got %d", res.Count)
	}
}

func TestIndexRefresh(t *testing.T) {
	idx := search.NewIndex()
	recs := []scan.SkillRecord{
		mkRec("/a", "alpha kubectl one"),
		mkRec("/b", "no match here"),
		mkRec("/c", "kubectl kubectl two"),
	}
	if err := idx.Refresh(search.Query{Text: "kubectl"}, recs); err != nil {
		t.Fatal(err)
	}
	if got := idx.Count("/a"); got != 1 {
		t.Errorf("/a count = %d, want 1", got)
	}
	if got := idx.Count("/b"); got != 0 {
		t.Errorf("/b count = %d, want 0", got)
	}
	if got := idx.Count("/c"); got != 2 {
		t.Errorf("/c count = %d, want 2", got)
	}
	if got := idx.TotalMatches(); got != 3 {
		t.Errorf("total = %d, want 3", got)
	}
}

func TestIndexRefreshEmptyQuery(t *testing.T) {
	idx := search.NewIndex()
	recs := []scan.SkillRecord{mkRec("/a", "anything")}
	if err := idx.Refresh(search.Query{}, recs); err != nil {
		t.Fatal(err)
	}
	if got := idx.TotalMatches(); got != 0 {
		t.Errorf("empty query total = %d, want 0", got)
	}
}

func TestIndexRefreshInvalidRegexPreserves(t *testing.T) {
	idx := search.NewIndex()
	recs := []scan.SkillRecord{mkRec("/a", "kubectl here")}
	if err := idx.Refresh(search.Query{Text: "kubectl"}, recs); err != nil {
		t.Fatal(err)
	}
	if idx.TotalMatches() == 0 {
		t.Fatal("setup: expected matches before bad regex")
	}
	// Now try a bad regex — must error AND preserve prior results.
	err := idx.Refresh(search.Query{Text: "(unclosed", Flags: search.Flags{Regex: true}}, recs)
	if err == nil {
		t.Error("expected compile error")
	}
	if idx.TotalMatches() == 0 {
		t.Error("prior results were wiped on regex error — want preserved")
	}
}

func TestIndexCacheHitSameQuery(t *testing.T) {
	idx := search.NewIndex()
	recs := []scan.SkillRecord{mkRec("/a", "kubectl")}
	q := search.Query{Text: "kubectl"}
	if err := idx.Refresh(q, recs); err != nil {
		t.Fatal(err)
	}
	first := idx.Count("/a")

	// Second refresh with identical query+recs should be a no-op,
	// and the result should still be there.
	if err := idx.Refresh(q, recs); err != nil {
		t.Fatal(err)
	}
	if idx.Count("/a") != first {
		t.Errorf("second refresh changed count: %d → %d", first, idx.Count("/a"))
	}
}
