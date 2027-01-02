package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pageLabel(page int) string {
	if page == 0 {
		return ""
	}
	return strconv.Itoa(page)
}

func zoomLabel(zoom float32) string {
	return fmt.Sprintf("%d%%", int(math.Round(float64(zoom)*100)))
}

// syncToolbarEntries puts the active reading pane's page and zoom in the
// toolbar fields unless a field has the focus and the reader is editing it.
func (d *demo) syncToolbarEntries() {
	d.syncPageEntry()
	d.syncZoomEntry()
}

// syncPageEntry puts the active reading pane's page in the page field unless
// the field has the focus and the reader is editing it.
func (d *demo) syncPageEntry() {
	if d.pageField != nil && d.pageField.Focused() {
		return
	}
	d.pageEntry.Set(pageLabel(d.sidebarState().Peek().Page))
}

// syncZoomEntry puts the active reading pane's zoom in the zoom field unless
// the field has the focus and the reader is editing it.
func (d *demo) syncZoomEntry() {
	if d.zoomField != nil && d.zoomField.Focused() {
		return
	}
	d.zoomEntry.Set(zoomLabel(d.sidebarState().Peek().Zoom))
}

func (d *demo) changed(state pdf.State) {
	// A path the worker cannot open falls back to the reader once; withholding
	// the failed state keeps the status reading as loading until that attempt
	// reports.
	if d.retryOpen(state) {
		return
	}
	prev := d.status.Peek()
	// A remembered password PDFium refuses is stale: drop it so that the card
	// asks again, without reporting an attempt the user did not make.
	if d.autoPassword && !state.Loading && errors.Is(state.Err, pdf.ErrPassword) {
		d.autoPassword = false
		d.password.Set("")
		d.passwordTried.Set(false)
		if path := d.path.Peek(); path != "" {
			d.forgetSavedPassword(path)
		}
	}
	if state.DisplayedGeneration != prev.DisplayedGeneration {
		if state.DisplayedGeneration == d.openGeneration && state.DisplayedGeneration != 0 {
			// The document is open: keep the password only when the user asked
			// to remember it, and never keep it in memory.
			d.keepPassword()
			d.autoPassword = false
			d.password.Set("")
			d.passwordTried.Set(false)
		}
	}
	d.status.Set(state)
	// Keep where the displayed file stands, so the next launch opens there.
	d.rememberReading(state)
	d.rememberTabPlace(state)
	d.syncToolbarEntries()
	d.sidebarChanged(readerMain, prev, state)
	d.annotationsChanged(readerMain, state)
}

// resetDocumentState drops what belongs to the document that was displayed:
// its outline, page previews and matches.
func (d *demo) resetDocumentState() {
	d.outline.Set(pdf.OutlineResult{})
	d.outlineID = 0
	d.outlineLoading.Set(false)
	d.expanded.Clear()
	// Page previews and the hidden pages belong to the document that rendered
	// them.
	d.thumbs.Set(nil)
	d.thumbTried = nil
	d.thumbBusy = false
	d.thumbScrolled = false
	d.hiddenThumbs.Clear()
	d.applyHiddenPages()
	// Matches belong to the document that was scanned.
	d.findResults.Set(pdf.FindResults{})
	d.findRows.Set(nil)
	d.findAllID = 0
	d.findActive.Set(-1)
}

// needsFind reports whether the Find panel holds a query that has no scan yet:
// it never ran one, or the document it ran on has been replaced.
func (d *demo) needsFind() bool {
	if d.findAllID != 0 {
		return false
	}
	st, results := d.sidebarState().Peek(), d.findResults.Peek()
	return st.PageCount > 0 && !st.Loading && results.RequestGeneration == 0 && results.Err == nil &&
		strings.TrimSpace(d.findQuery.Peek()) != ""
}

// openFind shows the Find panel and puts the caret in its field, so the
// shortcut reaches the same scan the rail button opens. A hidden sidebar comes
// back first, because the Find panel lives in it and the shortcut must never
// leave focus in a control nobody can see.
func (d *demo) openFind() {
	if d.sidebarState().Peek().PageCount == 0 {
		return
	}
	d.sidebarHidden.Set(false)
	if d.panel.Peek() != panelFind {
		d.setPanel(panelFind)
	}
	ui.Flush()
	if d.findField != nil && d.findField.Valid() {
		d.findField.Focus()
		d.findField.SetTextSelection(0, math.MaxInt)
	}
}

// findRow is one match of a scan, numbered by its place in the scan. A
// scan only appends, so a row keeps its key as more matches arrive.
type findRow struct {
	key   int
	match pdf.FindMatch
}

// runFind starts a scan of the displayed document for the query and match
// options the Find panel holds, and drops the matches of an older scan.
func (d *demo) runFind() {
	d.retireFind()
	query := strings.TrimSpace(d.findQuery.Peek())
	if query == "" {
		return
	}
	if st := d.sidebarState().Peek(); st.PageCount == 0 || st.Loading {
		return
	}
	options := pdf.FindOptions{MatchCase: d.matchCase.Peek(), Regex: d.matchRegex.Peek()}
	d.findAllID = d.sidebarViewer().FindAll(d.ctx, query, options, func(result pdf.FindResults) {
		if result.RequestGeneration != d.findAllID {
			return
		}
		if len(result.Matches) > 0 {
			rows := d.findRows.Peek()
			next := make([]*findRow, len(rows), len(rows)+len(result.Matches))
			copy(next, rows)
			for i, match := range result.Matches {
				next = append(next, &findRow{key: result.First + i, match: match})
			}
			d.findRows.Set(next)
		}
		d.findResults.Set(result)
	})
}

// retireFind cancels the running scan and forgets what it listed, so the panel
// lists only matches of the query it holds now.
func (d *demo) retireFind() {
	if v := d.sidebarViewer(); v != nil {
		v.CancelFindAll()
	}
	d.findAllID = 0
	d.findResults.Set(pdf.FindResults{})
	d.findRows.Set(nil)
	d.findActive.Set(-1)
}

// findQueryChanged retires the scan and its list while the query is edited, and
// clears the highlight the last match left.
func (d *demo) findQueryChanged() {
	d.retireFind()
	if v := d.sidebarViewer(); v != nil {
		v.ClearFind()
	}
}

// findOptionsChanged restarts the scan when the match case or the regular
// expression option changes.
func (d *demo) findOptionsChanged() {
	if v := d.sidebarViewer(); v != nil {
		v.ClearFind()
	}
	d.runFind()
}

// findStatusView is the line under the field: how the scan stands and how many
// matches it has found so far. Only its text follows the state, so the list
// below is made once.
func (d *demo) findStatusView() {
	ui.Text(func() string { return d.findStatusText() }).Style(s.PaddingX(4), s.FontSize(12), s.TextColor(func() s.Color {
		if d.findResults.Get().Err != nil {
			return s.Palette.Danger
		}
		return s.Palette.TextMuted
	}))
}

// findStatusText says what the Find panel knows about its scan: a query yet to
// be submitted, an error, how many matches the scan found so far, or how it
// ended.
func (d *demo) findStatusText() string {
	results := d.findResults.Get()
	switch {
	case strings.TrimSpace(d.findQuery.Get()) == "":
		return locales.TypeKeyword()
	case results.Err != nil:
		return results.Err.Error()
	case results.RequestGeneration == 0:
		return locales.PressEnterToSearch()
	}
	total := results.First + len(results.Matches)
	switch {
	case !results.Done:
		return locales.FindingMatches(total)
	case results.Truncated:
		return locales.ShowingFirstMatches(total)
	case total == 0:
		return locales.NoMatches()
	default:
		return locales.MatchCount(total)
	}
}

// findResultsView lists the matches of the last scan. The list is made once and
// follows the rows signal, so pages that arrive while the scan runs append rows
// without rebuilding the list or losing its scroll position.
func (d *demo) findResultsView() {
	ui.List(d.findRows, func(row *findRow) int { return row.key }, func(row *findRow, _ ui.ListRow) {
		d.findRowView(row)
	}).Style(s.Grow(1))
}

// findRowView is one match: its page, and the text around it with the match
// highlighted. A document that forbids copying shows the page only.
func (d *demo) findRowView(row *findRow) {
	c := ui.Current()
	match := row.match
	active := func() bool { return d.findActive.Get() == row.key }
	snippet := strings.TrimSpace(match.Before + match.Text + match.After)
	label := locales.Page(match.Page)
	if snippet != "" {
		label += ": " + snippet
	}
	ui.ButtonBase().
		Style(
			s.Direction(s.Vertical), s.Width(s.Fill), s.Padding(8), s.Gap(4),
			s.Radius(func() float32 { return c.Theme().Radius }),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.When(active, s.Background(s.Palette.SurfacePressed)),
		).
		Label(label).
		OnClick(func() { d.goToMatch(row) }).
		ContextMenu(func(m *ui.Menu) {
			addMenu(m, []menuAction{{
				label: locales.GoToMatch(), icon: iconChevronRight, run: func() { d.goToMatch(row) },
			}})
		}).
		Children(func() {
			ui.Text(locales.Page(match.Page)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			if snippet == "" {
				ui.Text(locales.NoExtractableText()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				return
			}
			ui.RichText(func() {
				ui.Spans([]ui.Span{
					{Text: match.Before},
					{Text: match.Text, Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))},
					{Text: match.After},
				})
			}).Style(s.FontSize(12.5), s.MaxLines(3))
		})
}

// goToMatch shows the match of a row and marks the row as the last one picked.
func (d *demo) goToMatch(row *findRow) {
	if d.sidebarViewer().GoToMatch(row.match) {
		d.findActive.Set(row.key)
	}
}

func (d *demo) requestOutline() {
	st := d.sidebarState().Peek()
	if st.Loading || d.outlineLoading.Peek() || d.outline.Peek().DisplayedGeneration == st.DisplayedGeneration {
		return
	}
	d.outlineID = d.sidebarViewer().ReadOutline(d.ctx, func(result pdf.OutlineResult) {
		if result.RequestGeneration == d.outlineID {
			d.outline.Set(result)
			d.outlineLoading.Set(false)
		}
	})
	d.outlineLoading.Set(d.outlineID != 0)
}

type outlineRow struct {
	entry pdf.OutlineEntry
	key   string
	depth int
}

func (d *demo) buildOutlineRows(entries []pdf.OutlineEntry, parent string, depth int) []outlineRow {
	var rows []outlineRow
	for i, entry := range entries {
		key := parent + "/" + strconv.Itoa(i)
		rows = append(rows, outlineRow{entry: entry, key: key, depth: depth})
		if len(entry.Children) > 0 && d.expanded.Has(key) {
			rows = append(rows, d.buildOutlineRows(entry.Children, key, depth+1)...)
		}
	}
	return rows
}

func (d *demo) outlineRow(row outlineRow) {
	entry := row.entry
	name := cmp.Or(entry.Title, locales.UntitledBookmark())
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.PaddingStart(float32(min(row.depth, 5))*10)).Children(func() {
		if len(entry.Children) > 0 {
			isExpanded := func() bool { return d.expanded.Has(row.key) }
			label := func() string {
				if isExpanded() {
					return locales.Collapse(name)
				}
				return locales.Expand(name)
			}
			ui.ButtonBase().Style(s.Width(controlSize), s.Height(controlSize)).
				Label(label).Tooltip(label).Expanded(isExpanded).
				OnClick(func() { d.expanded.Toggle(row.key) }).
				Children(func() {
					ui.Show(isExpanded, func() { iconElement(iconChevronDown, iconAction) }, func() { iconElement(iconChevronRight, iconAction) })
				})
		}
		if entry.Page > 0 {
			c := ui.Current()
			isCurrent := func() bool { return d.sidebarState().Get().Page == entry.Page }
			btn := ui.ButtonBase().
				Style(
					s.Grow(1), s.MinWidth(0), s.Height(controlSize), s.PaddingX(6), s.Radius(func() float32 { return c.Theme().Radius }), s.Justify(s.Start),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Pressed(s.Background(s.Palette.SurfacePressed)),
					s.When(isCurrent, s.Background(s.Palette.SurfacePressed)),
				).
				Label(name).Tooltip(name).
				OnClick(func() { d.sidebarViewer().GoToOutline(entry) }).
				ContextMenu(func(m *ui.Menu) {
					var folding menuAction
					if len(entry.Children) > 0 {
						folding = menuAction{
							label: func() string {
								if d.expanded.PeekHas(row.key) {
									return locales.Collapse(name)
								}
								return locales.Expand(name)
							}(),
							icon: iconChevronDown,
							run:  func() { d.expanded.Toggle(row.key) },
						}
					}
					addMenu(m, []menuAction{
						{label: locales.GoToPage(), icon: iconChevronRight, run: func() { d.sidebarViewer().GoToOutline(entry) }},
						folding,
					})
				}).
				Children(func() {
					ui.Text(name).Style(
						s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13),
						s.FontWeight(func() s.Weight {
							if isCurrent() {
								return s.Semibold
							}
							return s.Regular
						}),
					)
					ui.Textf("%d", entry.Page).Style(s.PaddingStart(6), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
				})
			ui.Effect(func() {
				if isCurrent() {
					btn.Current(ui.CurrentPage)
				} else {
					btn.Current(ui.CurrentNone)
				}
			})
		} else {
			ui.Text(name).Style(s.Padding(8))
		}
	})
}
