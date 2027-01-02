package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tab is one open document. path is empty for the embedded sample.
type tab struct {
	id    uint64
	path  string
	title string // the file name, with its extension, for the tooltip
	name  string // the file name without its extension, as the tab shows it
}

// tabPlace is where a tab's document reads. The viewer shows one document at
// a time, so the place of a tab that is not shown is kept here.
type tabPlace struct {
	page        int
	fraction    float32
	edge        float32
	zoom        float32
	fit         pdf.Fit
	rotation    int
	pagesPerRow int
}

const (
	tabHeight        = 40
	tabMinWidth      = 72
	tabMaxWidth      = 200
	tabCloseSize     = 32
	tabToggleSize    = 32
	maxCachedViewers = 8
)

// newTab names the tab for path: its file name without the .pdf suffix.
func newTab(id uint64, path string) tab {
	title := documentTitle(path)
	return tab{id: id, path: path, title: title, name: strings.TrimSuffix(title, filepath.Ext(title))}
}

// documentTitle is the file name with its extension that the Recent files
// panel and the folder tree list for the PDF at path; the embedded sample is
// Sample.pdf.
func documentTitle(path string) string {
	if path == "" {
		return "Sample.pdf"
	}
	return filepath.Base(path)
}

// tabIndex is the place of the tab id among the open tabs, -1 for one that
// is not open.
func (d *demo) tabIndex(id uint64) int {
	for i, t := range d.tabs.Peek() {
		if t.id == id {
			return i
		}
	}
	return -1
}

// tabByID is the tab id.
func (d *demo) tabByID(id uint64) (tab, int) {
	for i, t := range d.tabs.Peek() {
		if t.id == id {
			return t, i
		}
	}
	return tab{}, -1
}

// pathIndex is the place of the tab showing path, -1 for one that is not
// open.
func (d *demo) pathIndex(path string) int {
	for i, t := range d.tabs.Peek() {
		if t.path == path {
			return i
		}
	}
	return -1
}

// activeTabID is the id of the tab the chosen index shows, 0 for none. The
// viewer follows this value: a click, a close and a reorder all change it.
// The tabs are read without following them: a close changes the list and then
// the index, so the viewer is told once, with the list the index goes with. A
// close that leaves the index where it was calls showActive.
func (d *demo) activeTabID() uint64 {
	tabs, i := d.tabs.Peek(), d.active.Get()
	if i < 0 || i >= len(tabs) {
		return 0
	}
	return tabs[i].id
}

// showTab makes the window show the tab id, or no document for 0. A tab that
// still has its viewer shows its document without loading it again.
func (d *demo) showTab(id uint64) {
	if id == 0 {
		d.stopOpen()
		if d.viewer != nil {
			d.viewer.Clear()
		} else {
			d.changed(pdf.State{})
		}
		return
	}
	if id == d.openTab {
		return
	}
	if t, i := d.tabByID(id); i >= 0 {
		if viewer := d.viewers[id]; viewer != nil {
			d.captureReading()
			d.flushReading()
			d.useViewer(t, viewer)
			return
		}
		d.loadTab(t, "")
	}
}

// showActive makes the viewer show the tab the chosen index names now. A close
// changes the list first and the index after, which the viewer follows; when
// the closed tab was the chosen one and one after it takes its place, the
// index stays where it was, so the viewer is told which tab shows.
func (d *demo) showActive() { d.showTab(d.activeTabID()) }

// stopOpen ends the load in flight and forgets the tab it was for.
func (d *demo) stopOpen() {
	if d.openCancel != nil {
		d.openCancel()
		d.openCancel = nil
	}
	d.openTab = 0
	d.openGeneration = 0
	d.restoreFor = 0
}

// useViewer makes v the viewer the window shows for tab t. The viewer keeps
// its document, position and zoom across the switch, so showing a tab again
// costs no load. What the application shows about the document is rebuilt
// from the viewer's state.
func (d *demo) useViewer(t tab, v *pdf.Viewer) {
	d.viewer = v
	d.shownViewer.Set(v)
	d.openTab = t.id
	d.path.Set(t.path)
	d.readingFile = ""
	if t.path != "" {
		d.readingFile = readingKey(t.path)
	}
	d.readErr.Set(nil)
	d.password.Set("")
	d.passwordTried.Set(errors.Is(v.State().Err, pdf.ErrPassword))
	d.rememberPass.Set(false)
	d.autoPassword = false
	d.noticeClosed.Set(0)
	d.openAttempt = d.viewAttempts[t.id]
	d.openGeneration = v.State().RequestGeneration
	d.openCancel = d.viewCancels[t.id]
	d.resetDocumentState()
	d.status.Set(pdf.State{})
	d.changed(v.State())
	d.touchViewer(t.id)
	d.annotBump()
}

// touchViewer makes id the most recently used viewer in viewOrder.
func (d *demo) touchViewer(id uint64) {
	for i, shown := range d.viewOrder {
		if shown == id {
			d.viewOrder = slices.Delete(d.viewOrder, i, i+1)
			break
		}
	}
	d.viewOrder = append(d.viewOrder, id)
}

// dropViewer closes the viewer of a tab that is no longer open.
func (d *demo) dropViewer(id uint64) {
	d.viewOrder = slices.DeleteFunc(d.viewOrder, func(shown uint64) bool { return shown == id })
	viewer := d.viewers[id]
	if viewer == nil {
		return
	}
	if cancel := d.viewCancels[id]; cancel != nil {
		cancel()
	}
	delete(d.viewers, id)
	delete(d.viewCancels, id)
	delete(d.viewAttempts, id)
	if d.viewer == viewer {
		d.viewer = nil
		d.shownViewer.Set(nil)
		d.openTab = 0
		d.openGeneration = 0
		d.openCancel = nil
	}
	viewer.Close()
}

// trimViewers bounds the viewers kept for open tabs: the least recently
// shown tab loses its viewer. The displayed tab is never evicted.
func (d *demo) trimViewers() {
	for len(d.viewOrder) > maxCachedViewers {
		oldest := d.viewOrder[0]
		if oldest == d.openTab {
			d.viewOrder = append(d.viewOrder[1:], oldest)
			continue
		}
		d.dropViewer(oldest)
	}
}

// loadTab starts loading the document of t into the viewer that owns its tab.
// The tab gets its own viewer on first load, so its document stays loaded
// while another tab shows.
func (d *demo) loadTab(t tab, password string) {
	if d.window == nil {
		return
	}
	// Keep where the outgoing file was left before the path names the new one.
	d.captureReading()
	d.flushReading()
	mode := loadMode(d.status.Peek().DisplayedGeneration, d.path.Peek(), t.path)
	viewer := d.viewers[t.id]
	if viewer == nil {
		viewer = d.newTabViewer(t.id)
		viewer.SetFit(pdf.FitPage)
	}
	if d.viewer != viewer {
		d.useViewer(t, viewer)
	}
	d.touchViewer(t.id)
	if d.openCancel != nil {
		d.openCancel()
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.openCancel = cancel
	d.viewCancels[t.id] = cancel
	// Keep what the user typed while the same file is retried. A different
	// file starts with an empty field and without a failed attempt behind it.
	if t.path != d.path.Peek() {
		d.password.Set("")
		d.rememberPass.Set(false)
	}
	d.passwordTried.Set(password != "")
	d.autoPassword = false
	d.readErr.Set(nil)
	d.path.Set(t.path)
	d.openTab = t.id
	d.restoreFor = 0
	if place, ok := d.places[t.id]; ok {
		d.restore, d.restoreFor = place, t.id
	}

	// A remembered password opens the file without asking. A stale one is
	// dropped when PDFium refuses it (see changed), so the card appears again
	// without blaming the user for an attempt they did not make.
	fromStore := false
	if password == "" && t.path != "" {
		if remembered, ok := rememberedPassword(t.path); ok {
			password, fromStore = remembered, true
		}
	}

	var generation uint64
	if t.path == "" {
		d.readingFile = ""
		d.autoPassword = fromStore
		generation = viewer.LoadBytes(ctx, sampleBytes(), pdf.OpenDocument)
	} else {
		d.autoPassword = fromStore
		d.readingFile = readingKey(t.path)
		options := pdf.LoadOptions{Mode: mode, Password: password}
		// A file the last run left part-read opens where it was left. A tab
		// returning in this session, or a saved one, is put back by its own
		// place instead: the page and the point on it.
		options.Start = readingPosition(d.readings(), t.path)
		if d.restoreFor == t.id {
			if start := placeStart(d.restore); start != (pdf.Position{}) {
				options.Start = start
			}
		}
		generation = viewer.LoadFile(ctx, t.path, options)
	}
	d.openGeneration = generation
	d.openAttempt = openAttempt{path: t.path, password: password, generation: generation}
	d.viewAttempts[t.id] = d.openAttempt
	d.trimViewers()
}

// reloadPath loads path again into the tab that holds it. openPath shows an
// already open tab without loading it again, so a rewritten file needs this.
func (d *demo) reloadPath(path string) {
	if i := d.pathIndex(path); i >= 0 {
		d.loadTab(d.tabs.Peek()[i], "")
		return
	}
	d.openPath(path, "")
}

// rememberTabPlace keeps the place the displayed document reads at for its
// tab, and puts the viewer back there the first time the tab shows again.
func (d *demo) rememberTabPlace(state pdf.State) {
	if d.openTab == 0 || state.DisplayedGeneration == 0 || state.DisplayedGeneration != d.openGeneration {
		return
	}
	position := d.viewer.Position()
	d.places[d.openTab] = tabPlace{page: state.Page, fraction: position.Fraction, edge: position.Edge, zoom: state.Zoom, fit: state.Fit, rotation: state.Rotation, pagesPerRow: state.PagesPerRow}
	if d.restoreFor == d.openTab {
		d.restoreFor = 0
		d.restoreTabPlace()
	}
}

// restoreTabPlace puts the viewer at the place its tab read: fit, zoom,
// rotation and page. The point on the page comes from the load's start; the
// view keeps that anchor while the modes are set.
func (d *demo) restoreTabPlace() {
	place := d.restore
	if place.page == 0 {
		return
	}
	d.viewer.SetFit(place.fit)
	d.viewer.SetZoom(place.zoom)
	d.viewer.SetRotation(place.rotation)
	d.viewer.SetPagesPerRow(place.pagesPerRow)
	if place.fraction == 0 && place.edge == 0 {
		d.viewer.GoToPage(place.page)
	}
}

// closeTabAt closes the tab at index i. The tab after it is chosen, or the
// one before it for the last, as the systems' tab bars do.
func (d *demo) closeTabAt(i int) {
	tabs := d.tabs.Peek()
	if i < 0 || i >= len(tabs) {
		return
	}
	d.dropViewer(tabs[i].id)
	delete(d.places, tabs[i].id)
	d.dropSidebarCacheForTab(tabs[i].id)
	d.dropAnnotations(tabs[i].id)
	out := slices.Delete(slices.Clone(tabs), i, i+1)
	d.tabs.Set(out)
	d.validateSplitTab()
	s := d.active.Peek()
	switch {
	case len(out) == 0:
		d.active.Set(-1)
	case i < s:
		d.active.Set(s - 1)
	case i == s && i >= len(out):
		d.active.Set(len(out) - 1)
	}
	d.showActive()
}

// closeTabID closes the tab id.
func (d *demo) closeTabID(id uint64) {
	if i := d.tabIndex(id); i >= 0 {
		d.closeTabAt(i)
	}
}

// closeOthersByID closes every tab but id, and the pinned tabs.
func (d *demo) closeOthersByID(id uint64) {
	tabs := d.tabs.Peek()
	if d.tabIndex(id) < 0 {
		return
	}
	out := make([]tab, 0, len(tabs))
	for _, t := range tabs {
		if t.id == id || d.pinned.Has(t.id) {
			out = append(out, t)
		} else {
			d.dropViewer(t.id)
			delete(d.places, t.id)
			d.dropSidebarCacheForTab(t.id)
			d.dropAnnotations(t.id)
		}
	}
	d.tabs.Set(out)
	d.validateSplitTab()
	for i, t := range out {
		if t.id == id {
			d.active.Set(i)
			break
		}
	}
	d.showActive()
}

// closeAll closes every tab but the pinned ones.
func (d *demo) closeAll() {
	tabs := d.tabs.Peek()
	out := make([]tab, 0, len(tabs))
	for _, t := range tabs {
		if d.pinned.Has(t.id) {
			out = append(out, t)
		} else {
			d.dropViewer(t.id)
			delete(d.places, t.id)
			d.dropSidebarCacheForTab(t.id)
			d.dropAnnotations(t.id)
		}
	}
	if len(out) == len(tabs) {
		return
	}
	current := d.activeTabID()
	d.tabs.Set(out)
	d.validateSplitTab()
	if len(out) == 0 {
		d.active.Set(-1)
		d.showActive()
		return
	}
	for i, t := range out {
		if t.id == current {
			d.active.Set(i)
			d.showActive()
			return
		}
	}
	d.active.Set(0)
	d.showActive()
}

// cancelOpen closes the tab whose open was canceled: a document that cannot
// be opened has nothing to show.
func (d *demo) cancelOpen() {
	id := d.openTab
	d.stopOpen()
	d.password.Set("")
	if i := d.tabIndex(id); i >= 0 {
		d.closeTabAt(i)
	}
}

// moveTab moves the tab at from to the place to, as the tab bar's drag asks.
func (d *demo) moveTab(from, to int) {
	tabs := d.tabs.Peek()
	if from < 0 || from >= len(tabs) || to < 0 || to > len(tabs) {
		return
	}
	d.tabs.Set(ui.MoveItems(tabs, []int{from}, to))
}

// tabBar is the row of open documents, and the window's title bar: the system
// controls sit at its right end, so one row carries both. The application's
// icon is at the left; the new-tab button follows the tabs. A press on the
// row's blank room moves the window, and a double click there does what one
// on the system's title bar does.
func (d *demo) tabBar() {
	bar := ui.Current().TitleBar()
	tabs := ui.TabsBase(d.active)
	tabs.OnClose(d.closeTabAt)
	tabs.Reorder(d.moveTab)
	tabs.List.Label(locales.OpenDocuments()).
		DragWindow().
		Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
			s.Dynamic(func() s.Attr {
				b := bar.Get()
				// The controls fill the row, and are gone in full screen, where
				// the bar is zero: the row keeps its height, and always clears
				// the room of the controls.
				return s.Of(
					s.Height(max(b.Height, tabHeight)),
					s.Padding(0, b.Right+chromeInset, 0, b.Left+chromeInset),
				)
			})).
		Material(tabGlass).
		Children(func() {
			d.brand()
			ui.For(d.tabs, func(t tab) uint64 { return t.id }, func(t tab) {
				d.tabItem(tabs, t)
			})
			// The new-tab button opens another document in a new tab. It sits
			// directly after the tabs; the spacer keeps the toolbar toggle at
			// the row's right end.
			ui.Button("").
				Label(locales.NewTab()).Tooltip(locales.NewTab()).
				Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0), s.Shrink(0),
					s.Radius(func() float32 { return ui.Current().Theme().Radius }), designTransition,
					s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))).
				Children(func() { toolbarIcon(iconPlus) }).
				OnClick(d.open)
			ui.Spacer()
			// The update button shows while a check found a newer version, and
			// the toggle ends the row, before the window controls: it hides
			// the toolbar row so the pages fill the window, and shows it again.
			d.updateButton()
			ui.Button("").
				Label(d.toolbarToggleLabel).Tooltip(d.toolbarToggleLabel).
				Style(s.Width(tabToggleSize), s.Height(tabToggleSize), s.Padding(0), s.Shrink(0), designTransition,
					s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))).
				Children(func() { toolbarIcon(iconPanelTop) }).
				OnClick(d.toggleToolbar)
		})
}

// brand is the application's mark at the left of the tab strip: the GoGoPDF
// application icon at 24 pixels, with no visible name.
func (d *demo) brand() {
	ui.Row().Style(s.Padding(0, space1), s.Align(s.Center), s.Shrink(0)).Children(func() {
		ui.Box().
			Label(locales.ApplicationIcon()).
			Style(s.Width(24), s.Height(24), s.Radius(radiusControl), s.Overflow(s.Clip)).
			Children(func() {
				ui.Image(appIcon).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
	})
}

// tabItem shows one open document: its name, and a close button that takes
// no room as it hides until the pointer is over the tab.
func (d *demo) tabItem(tabs *ui.TabsParts, t tab) {
	hovered := ui.NewSignal(false)
	tab := tabs.Tab()
	tab.Label(t.name).Tooltip(t.title).Group().
		OnHover(func(in bool) { hovered.Set(in) }).
		Style(
			s.Height(tabHeight-8), s.MinWidth(tabMinWidth), s.MaxWidth(tabMaxWidth), s.Shrink(1),
			s.Padding(0, 8), s.Gap(4),
			s.Radius(radiusItem),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Checked(s.Background(s.Palette.SurfacePressed), s.BorderColor(s.Palette.Accent),
				s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)),
			designTransition,
		).
		ContextMenu(func(m *ui.Menu) { d.tabMenu(m, t.id) }).
		Children(func() {
			ui.Show(func() bool { return d.pinned.Has(t.id) }, func() { iconElement(iconPin, iconAction) })
			ui.Text(t.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontBody))
			// The close button overlays the tab's right edge instead of taking
			// room from the title: at the minimum tab width a 32px reserved
			// column leaves space for the ellipsis alone, not even for one
			// character. Its right edge sits flush with the tab's inner right
			// edge, so the icon keeps an even inset from the border. It ignores
			// input until the tab is hovered, so the hidden button cannot close
			// a tab whose title it covers.
			tabs.CloseButton().
				Style(s.Position(s.Absolute), s.Right(0), s.Top(0),
					s.Width(tabCloseSize), s.Height(tabCloseSize), s.Shrink(0),
					s.Opacity(0), s.GroupHover(s.Opacity(1))).
				IgnoreInput(func() bool { return !hovered.Get() }).
				Children(func() { iconElement(iconX, iconAction) })
		})
}

// tabMenu is the menu of the tab id.
func (d *demo) tabMenu(m *ui.Menu, id uint64) {
	if d.tabIndex(id) < 0 {
		return
	}
	others, closable := 0, 0
	for _, t := range d.tabs.Peek() {
		if d.pinned.Has(t.id) {
			continue
		}
		closable++
		if t.id != id {
			others++
		}
	}
	addMenu(m,
		[]menuAction{
			{label: locales.Close(), icon: iconX, run: func() { d.closeTabID(id) }, danger: true},
			{label: locales.CloseOthers(), icon: iconX, disabled: others == 0, run: func() { d.closeOthersByID(id) }},
			{label: locales.CloseAll(), icon: iconX, disabled: closable == 0, run: d.closeAll},
		},
		[]menuAction{{label: locales.OpenInSplitView(), icon: iconColumns2, run: func() { d.showSplitTab(id) }}},
		[]menuAction{func() menuAction {
			if d.pinned.PeekHas(id) {
				return menuAction{label: locales.UnpinTab(), icon: iconPin, run: func() { d.pinned.Delete(id) }}
			}
			return menuAction{label: locales.PinTab(), icon: iconPin, run: func() { d.pinned.Add(id) }}
		}()},
	)
}
