package main

import (
	"context"
	"errors"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// splitShare is where the divider between the two reading panes starts: the
// percentage of the reading area the split pane takes. Double-clicking the
// divider returns to it.
const splitShare = 50

// toggleSplit opens or closes the second reading pane. Opening it again shows
// the document it showed before; closing it forgets that choice.
func (d *demo) toggleSplit() {
	if d.splitOn.Peek() {
		d.closeSplit()
		return
	}
	d.splitOn.Set(true)
}

// showSplitTab shows the tab id in the second reading pane, opening the pane
// when it is closed.
func (d *demo) showSplitTab(id uint64) {
	if d.tabIndex(id) < 0 {
		return
	}
	d.splitOn.Set(true)
	if d.splitTab.Peek() == id && d.splitOpen != 0 {
		return
	}
	d.splitTab.Set(id)
	d.loadSplit()
}

// loadSplit loads the document of the split pane's tab into its own viewer.
func (d *demo) loadSplit() {
	if d.splitViewer == nil {
		return
	}
	d.dropSidebarCache(readerSplit)
	if d.splitCancel != nil {
		d.splitCancel()
		d.splitCancel = nil
	}
	d.splitOpen = 0
	t, i := d.tabByID(d.splitTab.Peek())
	if i < 0 {
		d.splitViewer.Clear()
		d.splitStatus.Set(pdf.State{})
		d.syncToolbarEntries()
		return
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.splitCancel = cancel
	if t.path == "" {
		d.splitOpen = d.splitViewer.LoadBytes(ctx, sampleBytes(), pdf.OpenDocument)
		return
	}
	options := pdf.LoadOptions{Mode: pdf.OpenDocument, Start: readingPosition(d.readings(), t.path)}
	if password, ok := rememberedPassword(t.path); ok {
		options.Password = password
	}
	d.splitOpen = d.splitViewer.LoadFile(ctx, t.path, options)
}

// clearSplitDocument takes the split pane's document away but leaves the pane
// open, ready to choose another.
func (d *demo) clearSplitDocument() {
	d.dropSidebarCache(readerSplit)
	if d.splitCancel != nil {
		d.splitCancel()
		d.splitCancel = nil
	}
	d.splitOpen = 0
	d.splitTab.Set(0)
	if d.splitViewer != nil {
		d.splitViewer.Clear()
	}
	d.splitStatus.Set(pdf.State{})
	d.syncToolbarEntries()
}

// closeSplit closes the second reading pane.
func (d *demo) closeSplit() {
	d.splitOn.Set(false)
	d.splitHeaderHidden.Set(false)
	d.clearSplitDocument()
	d.setSidebarPane(readerMain)
}

// toggleSplitHeader hides or shows the split pane's header row. The toolbar's
// split pane header button is the way back once the row, and its own button,
// are hidden.
func (d *demo) toggleSplitHeader() {
	d.splitHeaderHidden.Set(!d.splitHeaderHidden.Peek())
}

// validateSplitTab forgets the split pane's document when its tab is no longer
// open.
func (d *demo) validateSplitTab() {
	if id := d.splitTab.Peek(); id != 0 && d.tabIndex(id) < 0 {
		d.clearSplitDocument()
	}
}

// splitChanged keeps the split pane's viewer state for its message and the
// toolbar.
func (d *demo) splitChanged(state pdf.State) {
	prev := d.splitStatus.Peek()
	d.splitStatus.Set(state)
	d.syncToolbarEntries()
	d.sidebarChanged(readerSplit, prev, state)
	d.annotationsChanged(readerSplit, state)
}

// splitMessage is what the split pane says over its document: that it is
// loading, that its document needs a password, or why its load failed.
func splitMessage(state pdf.State) string {
	switch {
	case state.Loading:
		return locales.OpeningPDF()
	case errors.Is(state.Err, pdf.ErrPassword):
		return locales.SplitViewPasswordHint()
	case state.Err != nil:
		return state.Err.Error()
	}
	return ""
}

// splitTitle is the name of the document the split pane shows.
func (d *demo) splitTitle() string {
	if t, i := d.tabByID(d.splitTab.Get()); i >= 0 {
		return t.name
	}
	return locales.SplitViewNoDocument()
}

// splitMenu lists the open tabs to choose the document of the split pane.
func (d *demo) splitMenu(menu *ui.Menu) {
	for _, t := range d.tabs.Peek() {
		t := t
		menu.Item(t.name).Radio(t.id == d.splitTab.Peek()).OnClick(func() { d.showSplitTab(t.id) })
	}
}

// splitEmpty is the split pane with no document chosen: a hint and a chooser.
func (d *demo) splitEmpty() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(10)).Children(func() {
		ui.Text(locales.SplitViewHint()).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.FontSize(13))
		ui.MenuButton(locales.SplitChooseDocument(), d.splitMenu).Style(s.Height(controlSize), s.PaddingX(12))
	})
}

// splitPane is the second reading pane: a floating header card naming the
// document it shows, a chooser for the other open tabs, a button hiding the
// card and a close button above the document's own viewer.
func (d *demo) splitPane(canvas s.Color) {
	pane := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(canvas)).
		Label(locales.SplitViewPane()).
		TabStop(false).
		Children(func() {
			ui.Show(func() bool { return !d.splitHeaderHidden.Get() }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(space2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(controlSize+space1), s.PaddingX(space1), s.Gap(space1),
						s.Align(s.Center), s.Radius(radiusItem), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
						ui.Text(func() string { return d.splitTitle() }).
							Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Semibold))
						ui.Show(func() bool { return d.splitTab.Get() != 0 }, func() {
							ui.MenuButton(locales.SplitChooseDocument(), d.splitMenu).
								Style(s.Height(28), s.PaddingX(space2), s.Radius(radiusControl), designTransition,
									s.Background(s.Transparent), s.BorderWidth(0),
									s.TextColor(s.Palette.TextMuted),
									s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
									s.Pressed(s.Background(s.Palette.SurfacePressed)))
						})
						toolbarButton(locales.HideSplitHeader(), iconChevronUp).OnClick(d.toggleSplitHeader)
						toolbarButton(locales.CloseSplitView(), iconX).OnClick(d.closeSplit)
					})
				})
			})
			ui.Show(func() bool { return d.splitTab.Get() != 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					ui.Show(func() bool { return splitMessage(d.splitStatus.Get()) != "" }, func() {
						ui.Text(func() string { return splitMessage(d.splitStatus.Get()) }).
							Style(s.Padding(6, chromeInset), s.TextColor(s.Palette.TextMuted), s.FontSize(13))
					})
					if d.splitViewer != nil {
						d.splitViewer.View()
					}
				})
			})
			ui.Show(func() bool { return d.splitTab.Get() == 0 }, d.splitEmpty)
		})
	ui.Watch(func() bool { return pane.FocusWithin() }, func(within, _ bool) {
		if within {
			d.setSidebarPane(readerSplit)
		}
	})
}

// readingArea is the main reading area: the active tab's viewer, beside the
// split pane while it is open. The permission notice and the password card
// belong to the main viewer alone.
func (d *demo) readingArea(canvas s.Color) {
	ui.SplitPercent(d.splitWidth, func() {
		mainArea := ui.ZStack().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).
			TabStop(false).Children(func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(canvas)).Children(func() {
				d.permissionNotice()
				ui.DynamicOn(d.shownViewer.Get, func(viewer *pdf.Viewer) {
					if viewer != nil {
						viewer.View()
					}
				})
			})
			d.passwordOverlay()
			d.loadingOverlay()
		})
		ui.Watch(func() bool { return mainArea.FocusWithin() }, func(within, _ bool) {
			if within {
				d.setSidebarPane(readerMain)
			}
		})
	}, func() {
		d.splitPane(canvas)
	}).
		Second().
		Reset(splitShare).
		Collapsed(func() bool { return !d.splitOn.Get() }).
		Limits(ui.SplitLimits{FirstMin: 240, SecondMin: 240}).
		Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0))
}
