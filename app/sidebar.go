package main

import (
	"maps"
	"slices"

	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// readerPane names one of the two reading panes: the main window's viewer, or
// the split pane beside it.
type readerPane uint8

const (
	readerMain readerPane = iota
	readerSplit
)

// sidebarCache is the sidebar state of one reading pane's document: the
// outline, the page previews and the find results already read. Switching to
// the pane shows them without reading the document again.
type sidebarCache struct {
	tab         uint64
	generation  uint64
	outline     pdf.OutlineResult
	expanded    []string
	thumbs      thumbSet
	thumbTried  map[int]bool
	hidden      []int
	findQuery   string
	matchCase   bool
	matchRegex  bool
	findResults pdf.FindResults
	findRows    []*findRow
	findActive  int
}

// sidebarState is the state of the reading pane the sidebar and toolbar
// follow: the last one clicked.
func (d *demo) sidebarState() *ui.Signal[pdf.State] {
	if d.sidebarPane.Get() == readerSplit {
		return d.splitStatus
	}
	return d.status
}

// sidebarViewer is the viewer of the reading pane the sidebar and toolbar
// follow.
func (d *demo) sidebarViewer() *pdf.Viewer {
	if d.sidebarPane.Get() == readerSplit {
		return d.splitViewer
	}
	return d.viewer
}

// sidebarDocumentPath is the path of the document shown in the pane the
// sidebar follows. ok is false when that pane shows no document.
func (d *demo) sidebarDocumentPath() (path string, ok bool) {
	if d.sidebarPane.Get() == readerSplit {
		t, i := d.tabByID(d.splitTab.Get())
		return t.path, i >= 0
	}
	t, i := d.tabByID(d.activeTabID())
	return t.path, i >= 0
}

// sidebarTabID is the tab shown in the pane the sidebar follows.
func (d *demo) sidebarTabID() uint64 {
	if d.sidebarPane.Peek() == readerSplit {
		return d.splitTab.Peek()
	}
	return d.activeTabID()
}

// rememberSidebarCache saves the sidebar state of the pane it follows for the
// document that pane shows. An unfinished find scan is not saved: the query is,
// and the restored pane starts the scan again.
func (d *demo) rememberSidebarCache() {
	state := d.sidebarState().Peek()
	if state.DisplayedGeneration == 0 {
		return
	}
	if d.sidebarCache == nil {
		d.sidebarCache = map[readerPane]*sidebarCache{}
	}
	cache := &sidebarCache{
		tab:        d.sidebarTabID(),
		generation: state.DisplayedGeneration,
		outline:    d.outline.Peek(),
		expanded:   slices.Clone(d.expanded.Keys()),
		thumbs:     d.thumbs.Peek(),
		thumbTried: maps.Clone(d.thumbTried),
		hidden:     d.hiddenThumbs.PeekKeys(),
		findQuery:  d.findQuery.Peek(),
		matchCase:  d.matchCase.Peek(),
		matchRegex: d.matchRegex.Peek(),
		findActive: -1,
	}
	if results := d.findResults.Peek(); results.Done {
		cache.findResults = results
		cache.findRows = slices.Clone(d.findRows.Peek())
		cache.findActive = d.findActive.Peek()
	}
	d.sidebarCache[d.sidebarPane.Peek()] = cache
}

// restoreSidebarCache shows the saved sidebar state of pane when it belongs
// to the document the pane shows now.
func (d *demo) restoreSidebarCache(pane readerPane) bool {
	cache := d.sidebarCache[pane]
	if cache == nil || cache.generation != d.sidebarState().Peek().DisplayedGeneration {
		return false
	}
	d.outline.Set(cache.outline)
	d.expanded.Replace(cache.expanded...)
	d.thumbs.Set(cache.thumbs)
	d.thumbTried = maps.Clone(cache.thumbTried)
	d.hiddenThumbs.Replace(cache.hidden...)
	d.thumbScrolled = false
	d.findQuery.Set(cache.findQuery)
	d.matchCase.Set(cache.matchCase)
	d.matchRegex.Set(cache.matchRegex)
	d.findResults.Set(cache.findResults)
	d.findRows.Set(slices.Clone(cache.findRows))
	d.findActive.Set(cache.findActive)
	return true
}

// dropSidebarCache frees the sidebar state saved for pane.
func (d *demo) dropSidebarCache(pane readerPane) {
	delete(d.sidebarCache, pane)
}

// dropSidebarCacheForTab frees the sidebar state saved for every pane that
// showed tab id.
func (d *demo) dropSidebarCacheForTab(id uint64) {
	for pane, cache := range d.sidebarCache {
		if cache.tab == id {
			delete(d.sidebarCache, pane)
		}
	}
}

// setSidebarPane makes the sidebar and toolbar follow pane and starts the
// sidebar panels again for that pane's document.
func (d *demo) setSidebarPane(pane readerPane) {
	if d.sidebarPane.Peek() == pane {
		return
	}
	if v := d.sidebarViewer(); v != nil {
		v.CancelFindAll()
		v.ClearFind()
	}
	d.rememberSidebarCache()
	d.sidebarPane.Set(pane)
	d.syncToolbarEntries()
	d.resetSidebarDocument()
	d.findQuery.Set("")
	d.matchCase.Set(false)
	d.matchRegex.Set(false)
	d.restoreSidebarCache(pane)
	d.applyHiddenPages()
	d.refreshSidebarPanel()
	d.annotBump()
}

// resetSidebarDocument forgets the sidebar state of the document it followed,
// so the next document read starts from its own state.
func (d *demo) resetSidebarDocument() {
	d.outline.Set(pdf.OutlineResult{})
	d.outlineID = 0
	d.outlineLoading.Set(false)
	d.expanded.Clear()
	// Page previews and the hidden pages belong to the document that showed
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

// refreshSidebarPanel starts again the work of the panel that is open, so it
// reads the document the sidebar now follows.
func (d *demo) refreshSidebarPanel() {
	switch d.panel.Peek() {
	case panelOutline:
		d.requestOutline()
	case panelFind:
		if d.needsFind() {
			d.runFind()
		}
	}
}

// sidebarChanged resets the sidebar state that belonged to the old document of
// pane and starts its panel for the new state. Panes the sidebar does not
// follow keep their own state.
func (d *demo) sidebarChanged(pane readerPane, prev, state pdf.State) {
	if state.DisplayedGeneration != prev.DisplayedGeneration {
		d.dropSidebarCache(pane)
	}
	if d.sidebarPane.Peek() != pane {
		return
	}
	if state.DisplayedGeneration != prev.DisplayedGeneration {
		d.resetSidebarDocument()
	}
	if state.Loading && !prev.Loading {
		d.outlineLoading.Set(false)
		d.thumbBusy = false
	}
	// A load, a refresh or a restored viewer can change what the viewer
	// hides; the sidebar's set is the one the reading area follows.
	d.applyHiddenPages()
	d.refreshSidebarPanel()
}
