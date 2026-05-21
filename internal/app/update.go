package app

import (
	"context"
	"fmt"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/ops"
	"github.com/heidihowilson/skillscope/internal/scan"
	"github.com/heidihowilson/skillscope/internal/ui"
)

// Preview modal layout, expressed as percent of viewport.
const (
	previewModalWidthPercent  = 80
	previewModalHeightPercent = 80
)

// Side-preview layout: main pane width as percent of viewport; the
// preview takes the remainder minus a one-column gap.
const (
	previewSideMainPercent = 60
	previewSideGap         = 1
)

// previewModalChromeWidth is the border+padding overhead subtracted from
// the modal's outer width to get the inner content width (1 border + 1
// padding on each side = 4).
const previewModalChromeWidth = 4

// previewMinContentWidth is the floor for the preview's content width in
// the app layout — below this, glamour output becomes unreadable.
const previewMinContentWidth = 20

// previewScrollStep is how many lines pgup/pgdn advances the preview
// scroll offset.
const previewScrollStep = 10

// isScrollingPreview reports whether j/k should scroll the preview body
// instead of moving the active view's cursor.
//
//	Modal: always — preview owns the screen.
//	Side + Focus on preview pane: yes.
//	Otherwise: no — j/k navigates skills.
func (m *Model) isScrollingPreview() bool {
	if m.PreviewMode == ui.PreviewModal {
		return true
	}
	if m.PreviewMode == ui.PreviewSide && m.Focus == FocusPreview {
		return true
	}
	return false
}

// previewWidth is the width passed to glamour when rendering the preview
// for the current mode. Has to match what render.go uses to display it.
func (m *Model) previewWidth() int {
	switch m.PreviewMode {
	case ui.PreviewModal:
		// Floating modal: ~80% of screen, minus border + padding.
		w := (m.Width*previewModalWidthPercent)/100 - previewModalChromeWidth
		if w < previewMinContentWidth {
			w = previewMinContentWidth
		}
		return w
	case ui.PreviewSide:
		mainW := (m.Width * previewSideMainPercent) / 100
		w := m.Width - mainW - previewSideGap
		if w < previewMinContentWidth {
			w = previewMinContentWidth
		}
		return w
	}
	return m.Width
}

// cancelPreviewRender cancels any in-flight render and clears the stored
// cancel func. Safe to call when there's no render in flight.
func (m *Model) cancelPreviewRender() {
	if m.previewCancel != nil {
		m.previewCancel()
		m.previewCancel = nil
	}
}

// ensurePreviewRendered returns a tea.Cmd to render the current preview
// in a goroutine when (and only when) it's open and the cache doesn't
// already have the result. Returns nil if no work is needed.
//
// The glamour pass is too slow to do inline — calling it from Update or
// View blocks the input loop and produces visible lag on every keystroke.
// Bubble Tea's pattern: dispatch a Cmd, get a Msg back, store the result.
//
// Any previously-dispatched render is cancelled before a new one starts.
// Glamour itself doesn't honor context, so cancellation only prevents the
// stale result from being stored — the goroutine still runs to completion.
// That's acceptable: it bounds wasted work to one orphan goroutine per
// selection change.
func (m *Model) ensurePreviewRendered() tea.Cmd {
	if m.PreviewMode == ui.PreviewOff {
		m.cancelPreviewRender()
		return nil
	}
	sk := m.SelectedSkill()
	if sk == nil {
		m.cancelPreviewRender()
		return nil
	}
	width := m.previewWidth()
	if _, ok := m.Preview.Get(sk, width); ok {
		return nil
	}
	// Cancel any prior in-flight render — its result would be at a stale
	// (skill, width) and we don't want it landing in the cache after the
	// fresh one.
	m.cancelPreviewRender()
	ctx, cancel := context.WithCancel(context.Background())
	m.previewCancel = cancel
	skCopy := *sk
	return func() tea.Msg {
		return PreviewRenderedMsg{
			Key:   ui.Key(&skCopy, width),
			Lines: ui.Render(ctx, &skCopy, width),
		}
	}
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	m.Loading = true
	harnesses := m.Harnesses
	hctx := m.HCtx
	return func() tea.Msg {
		// TODO: thread program-lifetime context once tea.Program exposes one.
		s := scan.Scanner{Harnesses: harnesses}
		skills := s.Scan(context.Background(), hctx)
		return ScanDoneMsg{Skills: skills}
	}
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		// Resize changes preview width — kick a re-render if needed.
		return m, m.ensurePreviewRendered()

	case ScanDoneMsg:
		m.Loading = false
		m.LoadErr = msg.Err
		m.Skills = msg.Skills
		m.Cursor = 0
		return m, m.ensurePreviewRendered()

	case WatchTriggerMsg:
		// fsnotify saw a change in a scope dir — kick a rescan.
		m.Loading = true
		m.StatusMsg = "rescanning…"
		return m, m.Init()

	case PreviewRenderedMsg:
		// A goroutine finished rendering markdown — store it. View() will
		// pick it up on the next frame. Nil Lines means the render was
		// cancelled mid-flight (selection changed, preview closed, etc.);
		// drop the result so we don't pollute the cache with stale work.
		if msg.Lines != nil {
			m.Preview.Set(msg.Key, msg.Lines)
		}
		return m, nil

	case previewJumpToFirstMatchMsg:
		// PreviewMatchLines was populated by the most-recent render
		// pass. Snap PreviewScroll to the first match (if any) and let
		// the next frame redraw.
		if len(m.PreviewMatchLines) > 0 {
			m.PreviewMatch = 0
			line := m.PreviewMatchLines[0]
			bodyH := m.previewBodyHeight()
			if bodyH < 1 {
				bodyH = 1
			}
			target := line - bodyH/2
			if target < 0 {
				target = 0
			}
			m.PreviewScroll = target
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Delegate to active view.
	if len(m.Views) > 0 && m.ActiveView < len(m.Views) {
		v, cmd := m.Views[m.ActiveView].Update(m, msg)
		m.Views[m.ActiveView] = v
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Search input mode.
	if m.SearchActive {
		return m.handleSearchKey(msg)
	}

	// Operation overlays.
	if m.OpMode != OpNone {
		return m.handleOpKey(msg)
	}

	// Help overlay.
	if m.ShowHelp {
		m.ShowHelp = false
		return m, nil
	}

	k := msg.String()

	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "?":
		m.ShowHelp = true
		return m, nil

	case "/":
		// Re-entering search keeps any prior query as the starting buffer
		// so users can refine without retyping. Empty buffer when no
		// previous query.
		m.SearchActive = true
		m.SearchInput.SetValue(m.SearchQuery)
		m.SearchInput.CursorEnd()
		m.SearchInput.Focus()
		return m, textinput.Blink

	case "esc":
		// Priority: preview > everything else. With no preview open Esc
		// is "clear filters" — search query, shadowed-only, and the
		// search-result view restore all reset together so users have a
		// single key for "give me back the default state."
		if m.PreviewMode != ui.PreviewOff {
			m.PreviewMode = ui.PreviewOff
			m.PreviewScroll = 0
			m.Focus = FocusMain
			m.cancelPreviewRender()
			return m, nil
		}
		if m.SearchQuery != "" {
			m.SearchInput.SetValue("")
			m.SearchHit = 0
			m.restoreSearchView()
		}
		m.SearchQuery = ""
		m.ShadowedOnly = false
		m.ClampCursor()
		return m, nil

	case "n":
		// Inside an open preview, n cycles match lines *within* the
		// file. Outside a preview, it cycles to the next skill hit in
		// the active view. Either way: requires an active search.
		if m.SearchQuery != "" {
			if m.PreviewMode != ui.PreviewOff {
				m.gotoPreviewMatch(+1)
				return m, nil
			}
			m.gotoSearchHit(+1)
			return m, m.ensurePreviewRendered()
		}

	case "N":
		if m.SearchQuery != "" {
			if m.PreviewMode != ui.PreviewOff {
				m.gotoPreviewMatch(-1)
				return m, nil
			}
			m.gotoSearchHit(-1)
			return m, m.ensurePreviewRendered()
		}

	case "ctrl+v":
		// Issue spec: Ctrl-v cycles search-result presentation across
		// the three visualizations. Only meaningful while search is
		// active; outside that, v / V already cycle views.
		if m.SearchQuery != "" {
			m.cycleSearchView()
			return m, m.ensurePreviewRendered()
		}

	case "f":
		return m.cycleHarnessFilter()

	case "F":
		m.HarnessFilter = nil
		m.StatusMsg = "harness filter cleared"
		return m, nil

	case "s":
		return m.cycleScopeFilter()

	case "tab":
		// Only meaningful when the side panel is open. Modal preview
		// already owns the input; off has nothing to switch to.
		if m.PreviewMode == ui.PreviewSide {
			if m.Focus == FocusMain {
				m.Focus = FocusPreview
			} else {
				m.Focus = FocusMain
			}
		}
		return m, nil

	case "v":
		m.setActiveView((m.ActiveView + 1) % len(m.Views))
		return m, nil

	case "V":
		m.setActiveView((m.ActiveView - 1 + len(m.Views)) % len(m.Views))
		return m, nil

	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(k[0] - '1')
		if idx < len(m.Views) {
			m.setActiveView(idx)
		}
		return m, nil

	case " ", "space":
		// Toggle modal preview.
		if m.PreviewMode == ui.PreviewModal {
			m.PreviewMode = ui.PreviewOff
			m.PreviewScroll = 0
			m.cancelPreviewRender()
			return m, nil
		}
		m.PreviewMode = ui.PreviewModal
		m.PreviewScroll = 0
		m.PreviewMatch = 0
		m.Focus = FocusMain
		return m, tea.Batch(m.ensurePreviewRendered(), m.scrollPreviewToFirstMatchCmd())

	case "P":
		// Toggle side panel.
		if m.PreviewMode == ui.PreviewSide {
			m.PreviewMode = ui.PreviewOff
			m.PreviewScroll = 0
			m.Focus = FocusMain
			m.cancelPreviewRender()
			return m, nil
		}
		m.PreviewMode = ui.PreviewSide
		m.PreviewScroll = 0
		m.PreviewMatch = 0
		return m, tea.Batch(m.ensurePreviewRendered(), m.scrollPreviewToFirstMatchCmd())

	case "g":
		m.ShadowedOnly = !m.ShadowedOnly
		m.ClampCursor()
		return m, nil

	case "r":
		// Inside a preview, r toggles raw <-> rendered. Otherwise no-op
		// (uppercase R handles re-scan, which is the action shells expect
		// for "reload" anyway).
		if m.PreviewMode != ui.PreviewOff {
			m.PreviewRendered = !m.PreviewRendered
			m.PreviewScroll = 0
			// Rendered cache should already be warm — kicked off when the
			// preview opened. ensure covers the case where the user toggles
			// before the goroutine finished.
			return m, m.ensurePreviewRendered()
		}
		return m, nil

	case "R":
		// Re-scan the filesystem (works in any mode).
		m.Loading = true
		m.StatusMsg = ""
		return m, m.Init()

	// Navigation. j/k normally moves the cursor in the active view; in
	// modal preview mode (and in side mode when the preview pane is
	// focused) it scrolls the preview body instead.
	case "up", "k":
		if m.isScrollingPreview() {
			m.PreviewScroll--
			return m, nil
		}
		if len(m.Views) > 0 && m.ActiveView < len(m.Views) {
			m.Views[m.ActiveView].Navigate(m, -1)
		}
		// Selected skill probably changed → start preview at the top
		// and (if preview is open) kick a render for the new selection.
		m.PreviewScroll = 0
		return m, m.ensurePreviewRendered()

	case "down", "j":
		if m.isScrollingPreview() {
			m.PreviewScroll++
			return m, nil
		}
		if len(m.Views) > 0 && m.ActiveView < len(m.Views) {
			m.Views[m.ActiveView].Navigate(m, +1)
		}
		m.PreviewScroll = 0
		return m, m.ensurePreviewRendered()

	case "pgup":
		if m.isScrollingPreview() {
			m.PreviewScroll -= previewScrollStep
			return m, nil
		}
		return m, nil

	case "pgdown", "pgdn":
		if m.isScrollingPreview() {
			m.PreviewScroll += previewScrollStep
			return m, nil
		}
		return m, nil

	case "e":
		return m.openEditor()

	case "y":
		return m.yankPath()

	case "c":
		return m.beginCopy()

	case "m":
		return m.beginMove()

	case "d":
		return m.beginDelete()
	}

	// Delegate unhandled keys to active view.
	if len(m.Views) > 0 && m.ActiveView < len(m.Views) {
		v, cmd := m.Views[m.ActiveView].Update(m, msg)
		m.Views[m.ActiveView] = v
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Flag modifiers — toggled inside the input so the user can flip
	// them while typing. The textinput swallows Alt-prefixed keys as
	// no-ops, so we intercept before forwarding.
	switch msg.String() {
	case "esc":
		// Cancel: clear the query AND exit search mode. Matches the
		// issue's spec ("Esc exits and clears").
		m.SearchActive = false
		m.SearchQuery = ""
		m.SearchInput.SetValue("")
		m.SearchInput.Blur()
		m.SearchHit = 0
		m.restoreSearchView()
		m.ClampCursor()
		return m, m.ensurePreviewRendered()
	case "enter":
		// Commit: keep the query but leave input mode. Jump to first hit.
		m.SearchActive = false
		m.SearchQuery = m.SearchInput.Value()
		m.SearchInput.Blur()
		m.SearchHit = 0
		m.ClampCursor()
		m.maybeSwitchToSearchView()
		return m, m.ensurePreviewRendered()
	case "alt+c":
		m.SearchFlags.CaseSensitive = !m.SearchFlags.CaseSensitive
		m.SearchQuery = m.SearchInput.Value()
		m.ClampCursor()
		return m, nil
	case "alt+w":
		m.SearchFlags.WholeWord = !m.SearchFlags.WholeWord
		m.SearchQuery = m.SearchInput.Value()
		m.ClampCursor()
		return m, nil
	case "alt+r":
		m.SearchFlags.Regex = !m.SearchFlags.Regex
		m.SearchQuery = m.SearchInput.Value()
		m.ClampCursor()
		return m, nil
	}
	var cmd tea.Cmd
	m.SearchInput, cmd = m.SearchInput.Update(msg)
	m.SearchQuery = m.SearchInput.Value()
	m.ClampCursor()
	return m, cmd
}

// maybeSwitchToSearchView honours the `--search-view` flag: if the
// user configured a default view for active searches, switch to it on
// search commit. The previous view is saved so Esc can restore.
func (m *Model) maybeSwitchToSearchView() {
	if m.SearchView == "" {
		return
	}
	for i, v := range m.Views {
		if v.ID() == m.SearchView {
			if i != m.ActiveView {
				m.SearchPrevView = m.ActiveView
				m.SearchSavedView = true
				m.setActiveView(i)
			}
			return
		}
	}
}

// restoreSearchView reverses maybeSwitchToSearchView on Esc.
func (m *Model) restoreSearchView() {
	if !m.SearchSavedView {
		return
	}
	if m.SearchPrevView >= 0 && m.SearchPrevView < len(m.Views) {
		m.setActiveView(m.SearchPrevView)
	}
	m.SearchSavedView = false
}

func (m *Model) handleOpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.OpMode {
	case OpDeleteConfirm:
		switch k {
		case "esc", "ctrl+c":
			m.OpMode = OpNone
			m.OpSkill = nil
			m.DeleteInput.Blur()
			m.DeleteMismatch = false
			return m, nil
		case "enter":
			if m.OpSkill == nil {
				m.OpMode = OpNone
				return m, nil
			}
			typed := m.DeleteInput.Value()
			if typed != m.OpSkill.Name {
				m.DeleteMismatch = true
				return m, nil
			}
			if err := ops.Delete(*m.OpSkill); err != nil {
				m.StatusMsg = "delete failed: " + err.Error()
			} else {
				m.StatusMsg = fmt.Sprintf("deleted %s", m.OpSkill.Name)
				m.rescan()
			}
			m.OpMode = OpNone
			m.OpSkill = nil
			m.DeleteInput.Blur()
			m.DeleteMismatch = false
			return m, nil
		}
		// Forward all other keys to the textinput.
		var cmd tea.Cmd
		m.DeleteInput, cmd = m.DeleteInput.Update(msg)
		m.DeleteMismatch = false
		return m, cmd

	case OpCopyPicker, OpMovePicker:
		switch k {
		case "esc", "q":
			m.OpMode = OpNone
			m.OpSkill = nil
		case "up", "k":
			if m.OpCursor > 0 {
				m.OpCursor--
			}
		case "down", "j":
			if m.OpCursor < len(m.OpScopes)-1 {
				m.OpCursor++
			}
		case "enter":
			if m.OpCursor < len(m.OpScopes) && m.OpSkill != nil {
				dest := m.OpScopes[m.OpCursor]
				var err error
				if m.OpMode == OpCopyPicker {
					err = ops.Copy(*m.OpSkill, dest)
				} else {
					err = ops.Move(*m.OpSkill, dest)
				}
				if err != nil {
					m.StatusMsg = "op failed: " + err.Error()
				} else {
					m.StatusMsg = fmt.Sprintf("done → %s", dest.Path)
					m.rescan()
				}
			}
			m.OpMode = OpNone
			m.OpSkill = nil
		default:
			// Number shortcut: 1-9 selects scope.
			if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
				idx := int(k[0] - '1')
				if idx < len(m.OpScopes) && m.OpSkill != nil {
					dest := m.OpScopes[idx]
					var err error
					if m.OpMode == OpCopyPicker {
						err = ops.Copy(*m.OpSkill, dest)
					} else {
						err = ops.Move(*m.OpSkill, dest)
					}
					if err != nil {
						m.StatusMsg = "op failed: " + err.Error()
					} else {
						m.StatusMsg = fmt.Sprintf("done → %s", dest.Path)
						m.rescan()
					}
					m.OpMode = OpNone
					m.OpSkill = nil
				}
			}
		}
	}
	return m, nil
}

func (m *Model) openEditor() (tea.Model, tea.Cmd) {
	sk := m.SelectedSkill()
	if sk == nil {
		return m, nil
	}
	return m, tea.ExecProcess(editorCmd(sk.Path), func(err error) tea.Msg {
		if err != nil {
			return ScanDoneMsg{Err: err}
		}
		// Re-scan after editing.
		s := scan.Scanner{Harnesses: m.Harnesses}
		return ScanDoneMsg{Skills: s.Scan(context.Background(), m.HCtx)}
	})
}

func (m *Model) yankPath() (tea.Model, tea.Cmd) {
	sk := m.SelectedSkill()
	if sk == nil {
		return m, nil
	}
	if err := clipboard.WriteAll(sk.Path); err != nil {
		m.StatusMsg = "yank failed: " + err.Error()
	} else {
		m.StatusMsg = "yanked: " + sk.Path
	}
	return m, nil
}

func (m *Model) beginCopy() (tea.Model, tea.Cmd) {
	sk := m.SelectedSkill()
	if sk == nil {
		return m, nil
	}
	m.OpSkill = sk
	m.OpScopes = writableScopes(m.AllScopes())
	m.OpCursor = 0
	m.OpMode = OpCopyPicker
	return m, nil
}

func (m *Model) beginMove() (tea.Model, tea.Cmd) {
	sk := m.SelectedSkill()
	if sk == nil {
		return m, nil
	}
	m.OpSkill = sk
	m.OpScopes = writableScopes(m.AllScopes())
	m.OpCursor = 0
	m.OpMode = OpMovePicker
	return m, nil
}

func (m *Model) beginDelete() (tea.Model, tea.Cmd) {
	sk := m.SelectedSkill()
	if sk == nil {
		return m, nil
	}
	m.OpSkill = sk
	m.OpMode = OpDeleteConfirm
	m.DeleteInput.SetValue("")
	m.DeleteInput.Placeholder = "type " + sk.Name
	m.DeleteInput.Focus()
	m.DeleteMismatch = false
	return m, textinput.Blink
}

func (m *Model) cycleHarnessFilter() (tea.Model, tea.Cmd) {
	ids := make([]string, 0, len(m.Harnesses))
	for _, h := range m.Harnesses {
		ids = append(ids, h.ID())
	}
	if len(ids) == 0 {
		return m, nil
	}
	if len(m.HarnessFilter) == 0 {
		m.HarnessFilter = map[string]bool{ids[0]: true}
	} else {
		// Find current and advance.
		var cur string
		for k := range m.HarnessFilter {
			cur = k
			break
		}
		found := false
		for i, id := range ids {
			if id == cur {
				next := ids[(i+1)%len(ids)]
				if next == ids[0] && i == len(ids)-1 {
					m.HarnessFilter = nil
				} else {
					m.HarnessFilter = map[string]bool{next: true}
				}
				found = true
				break
			}
		}
		if !found {
			m.HarnessFilter = nil
		}
	}
	m.ClampCursor()
	return m, nil
}

func (m *Model) cycleScopeFilter() (tea.Model, tea.Cmd) {
	kinds := []harness.ScopeKind{harness.User, harness.Project, harness.ProjectLocal, harness.Plugin}
	if !m.ScopeFilterOn {
		m.ScopeFilterOn = true
		m.ScopeFilter = kinds[0]
	} else {
		next := -1
		for i, k := range kinds {
			if k == m.ScopeFilter {
				next = i + 1
				break
			}
		}
		if next >= len(kinds) {
			m.ScopeFilterOn = false
		} else {
			m.ScopeFilter = kinds[next]
		}
	}
	m.ClampCursor()
	return m, nil
}

func (m *Model) rescan() {
	s := scan.Scanner{Harnesses: m.Harnesses}
	m.Skills = s.Scan(context.Background(), m.HCtx)
	m.ClampCursor()
}

// setActiveView switches view and resets cursor — cursor coords are
// view-relative.
func (m *Model) setActiveView(idx int) {
	if idx == m.ActiveView {
		return
	}
	m.ActiveView = idx
	m.Cursor = 0
}

// gotoSearchHit advances the cursor to the next/prev skill in the
// filtered list. With content search active the filtered list is
// already ordered by hit count, so simple cursor stepping cycles
// through hits in the visualisation's natural order — exactly what
// the issue calls for ("respecting the active view's ordering").
func (m *Model) gotoSearchHit(dir int) {
	filtered := m.FilteredSkills()
	if len(filtered) == 0 {
		return
	}
	if len(m.Views) == 0 || m.ActiveView < 0 || m.ActiveView >= len(m.Views) {
		return
	}
	// Delegating to Navigate keeps view-specific cursor coordinates
	// consistent (matrix tracks unique names, tree tracks leaves, etc.).
	// Navigate clamps at edges, so we detect "didn't move" and wrap
	// manually: jump to a position past the opposite edge, then ask the
	// view to re-clamp with Navigate(0). That gives true ripgrep-style
	// cycling without each view needing to expose its own row count.
	before := m.Cursor
	v := m.Views[m.ActiveView]
	v.Navigate(m, dir)
	if m.Cursor == before {
		if dir > 0 {
			m.Cursor = 0
		} else {
			m.Cursor = 1<<31 - 1 // re-clamp below pins to last row
		}
		v.Navigate(m, 0)
	}
	m.PreviewScroll = 0
	m.SearchHit += dir
}

// scrollPreviewToFirstMatchCmd returns a tea.Cmd that, on the next
// frame, snaps PreviewScroll to the first match line of the file. We
// dispatch via Cmd because PreviewMatchLines is computed by render.go
// — it isn't populated until the view function runs. The cmd just
// sends a msg that triggers the snap on receipt.
func (m *Model) scrollPreviewToFirstMatchCmd() tea.Cmd {
	if !m.SearchActiveContent() {
		return nil
	}
	return func() tea.Msg { return previewJumpToFirstMatchMsg{} }
}

// previewJumpToFirstMatchMsg is the post-frame signal that
// PreviewMatchLines is now populated and we can snap the scroll
// offset to the first match. Kept private — it's a render-internal
// handoff, not a public message.
type previewJumpToFirstMatchMsg struct{}

// gotoPreviewMatch scrolls the preview body so the next/prev match
// line is centred. PreviewMatchLines is populated by render.go on
// every frame the preview is open with an active search; this method
// just advances the PreviewMatch cursor and snaps PreviewScroll.
//
// Out-of-bounds steps wrap, ripgrep-style: pressing n past the last
// match takes you back to the first.
func (m *Model) gotoPreviewMatch(dir int) {
	if len(m.PreviewMatchLines) == 0 {
		return
	}
	n := len(m.PreviewMatchLines)
	m.PreviewMatch = ((m.PreviewMatch+dir)%n + n) % n
	line := m.PreviewMatchLines[m.PreviewMatch]
	// Centre the matched line within the visible window when possible.
	// Subtract a few rows so the match doesn't sit pegged to the top
	// row of the pane.
	bodyH := m.previewBodyHeight()
	if bodyH < 1 {
		bodyH = 1
	}
	target := line - bodyH/2
	if target < 0 {
		target = 0
	}
	m.PreviewScroll = target
}

// chromeHeight returns the total row count consumed by the tab bar,
// toolbar, status bar, and (when search is active) the harness impact
// strip. Each is one row by construction — kept as a named helper so
// update.go and render.go can't drift in their layout assumptions.
func (m *Model) chromeHeight() int {
	const tabBar, toolbar, statusBar = 1, 1, 1
	h := tabBar + toolbar + statusBar
	if m.SearchActiveContent() {
		h++ // impact bar
	}
	return h
}

// previewBodyHeight returns the inner height available to the
// preview body for the current preview mode. Mirrors the math in
// render.go's preview layout so cursor and scroll math stay
// consistent. Includes the impact-bar row when search is active so
// n/N centering doesn't drift by one when the bar is shown.
func (m *Model) previewBodyHeight() int {
	contentH := m.Height - m.chromeHeight()
	if contentH < 1 {
		contentH = 1
	}
	switch m.PreviewMode {
	case ui.PreviewModal:
		// renderModalPreview sizes the modal off the contentH it
		// receives — not raw m.Height — so we apply the same scaling
		// here. Modal inner = modalH - 2 (border+padding); header is
		// 3 content rows + 1 bottom border = 4.
		modalH := (contentH*previewModalHeightPercent)/100 + 1
		return modalH - 6
	case ui.PreviewSide:
		// Side preview body = contentH minus the preview header (4
		// rows including the bottom border).
		return contentH - 4
	}
	return contentH
}

// cycleSearchView advances the active view among those registered.
// During search the user is moving between visualizations of the
// same result set — same semantics as `v` but bound to Ctrl-V so it
// doesn't conflict with normal navigation inside a wider keymap.
func (m *Model) cycleSearchView() {
	if len(m.Views) == 0 {
		return
	}
	m.setActiveView((m.ActiveView + 1) % len(m.Views))
}

func writableScopes(scopes []harness.Scope) []harness.Scope {
	var out []harness.Scope
	for _, s := range scopes {
		if !s.ReadOnly {
			out = append(out, s)
		}
	}
	return out
}
