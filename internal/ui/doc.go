// Package ui holds the presentation primitives shared across every view:
// the lipgloss color palette and styles (styles.go), the bottom toolbar
// (toolbar.go) and status bar (statusbar.go), and the bounded preview
// cache (preview.go).
//
// The preview surface is the only non-trivial piece. [Preview] is a
// thread-safe LRU cache keyed by (skill content hash, render width) so
// expensive glamour passes aren't repeated on every keystroke; [Render]
// is the heavyweight markdown pass and must be invoked from a tea.Cmd
// goroutine, not from Update or View. [RawLines] highlights the
// SKILL.md source with chroma (yaml lexer on the frontmatter, markdown
// on the body) and is also cached. [Window], [ClampScroll], and
// [Placeholder] are layout helpers used by the side and modal preview
// renderers in package app.
//
// [HarnessColor] looks up a harness's registered brand color by ID —
// each harness package is the single source of truth for its own
// color.
package ui
