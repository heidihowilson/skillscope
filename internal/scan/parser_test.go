package scan

import (
	"strings"
	"testing"
)

func TestParseFrontmatter_Variants(t *testing.T) {
	const bom = "\ufeff"
	cases := []struct {
		name     string
		in       string
		wantName string
		wantBody string
		wantErr  bool
	}{
		{
			name:     "lf clean",
			in:       "---\nname: foo\n---\nbody\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "crlf",
			in:       "---\r\nname: foo\r\n---\r\nbody\r\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "cr-only",
			in:       "---\rname: foo\r---\rbody\r",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "bom + lf",
			in:       bom + "---\nname: foo\n---\nbody\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "bom + crlf",
			in:       bom + "---\r\nname: foo\r\n---\r\nbody\r\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "trailing ws on opening delim",
			in:       "---  \nname: foo\n---\nbody\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "trailing ws on closing delim",
			in:       "---\nname: foo\n---   \nbody\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "tab after closing delim",
			in:       "---\nname: foo\n---\t\nbody\n",
			wantName: "foo",
			wantBody: "body\n",
		},
		{
			name:     "empty frontmatter",
			in:       "---\n---\nbody only\n",
			wantBody: "body only\n",
		},
		{
			name:     "no frontmatter (no leading ---)",
			in:       "just body\n",
			wantBody: "just body\n",
		},
		{
			name:    "unclosed frontmatter",
			in:      "---\nname: foo\nbody continues but no closer\n",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fm, body, err := parseFrontmatter(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (fm=%v, body=%q)", fm, body)
				}
				// Body should still be passed through for display.
				if body == "" {
					t.Errorf("expected body to be passed through on error, got empty")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantName != "" {
				got, _ := fm["name"].(string)
				if got != tc.wantName {
					t.Errorf("name: got %q, want %q", got, tc.wantName)
				}
			}
			if body != tc.wantBody {
				t.Errorf("body: got %q, want %q", body, tc.wantBody)
			}
		})
	}
}

func TestParseFrontmatter_YAMLError(t *testing.T) {
	// Malformed YAML inside well-formed delimiters.
	_, body, err := parseFrontmatter("---\nname: [unclosed\n---\nbody\n")
	if err == nil {
		t.Fatal("expected yaml error")
	}
	if !strings.Contains(err.Error(), "yaml") {
		t.Errorf("expected yaml-prefixed error, got %v", err)
	}
	if body != "body\n" {
		t.Errorf("body: got %q, want %q", body, "body\n")
	}
}
