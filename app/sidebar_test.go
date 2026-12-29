package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// The sidebar reads the state and the document of the pane it follows.
func TestSidebarFollowsTheReadingPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{PageCount: 3})
	d.splitStatus.Set(pdf.State{PageCount: 5})

	if got := d.sidebarState().Peek().PageCount; got != 3 {
		t.Errorf("sidebar page count %d, want the main pane's 3", got)
	}
	if path, ok := d.sidebarDocumentPath(); !ok || path != nativePath("C:/docs/paper.pdf") {
		t.Errorf("sidebar document %q, ok %v, want the main pane's paper.pdf", path, ok)
	}

	d.setSidebarPane(readerSplit)
	if got := d.sidebarState().Peek().PageCount; got != 5 {
		t.Errorf("sidebar page count %d, want the split pane's 5", got)
	}
	if path, ok := d.sidebarDocumentPath(); !ok || path != nativePath("C:/docs/notes.pdf") {
		t.Errorf("sidebar document %q, ok %v, want the split pane's notes.pdf", path, ok)
	}

	d.setSidebarPane(readerMain)
	if got := d.sidebarState().Peek().PageCount; got != 3 {
		t.Errorf("sidebar page count %d after returning to main, want 3", got)
	}
}

// Clicking in the split pane gives it the sidebar; moving the pointer into it
// does not, so passing over a pane does not switch the sidebar repeatedly.
func TestSidebarFollowsTheClickIntoTheSplitPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	theme := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	tt := ui.NewTester(func() { d.splitPane(theme.Background) }, 420, 500)
	defer tt.Close()

	if err := tt.Hover("notes"); err != nil {
		t.Fatal(err)
	}
	if got := d.sidebarPane.Get(); got != readerMain {
		t.Errorf("sidebar pane %d after the pointer entered the split pane, want %d", got, readerMain)
	}
	r, ok := tt.Find("notes")
	if !ok {
		t.Fatal("no notes text to click")
	}
	tt.ClickAt(r.Center())
	if got := d.sidebarPane.Get(); got != readerSplit {
		t.Errorf("sidebar pane %d after clicking the split pane, want %d", got, readerSplit)
	}
	tt.MoveTo(ui.Point{})
	if got := d.sidebarPane.Get(); got != readerSplit {
		t.Errorf("sidebar pane %d after the pointer left, want it to stay on the split pane", got)
	}
}

// Switching back to a pane shows the sidebar state its document read before
// without reading the document again.
func TestSidebarPaneSwitchRestoresItsCachedState(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{DisplayedGeneration: 1})
	d.splitStatus.Set(pdf.State{DisplayedGeneration: 1})
	d.outline.Set(pdf.OutlineResult{DisplayedGeneration: 1, Truncated: true})
	d.expanded.Add("outline/0")
	d.thumbs.Set(thumbSet{1: nil})
	d.thumbTried = map[int]bool{1: true}
	d.findQuery.Set("needle")
	d.matchCase.Set(true)
	d.matchRegex.Set(true)
	d.findResults.Set(pdf.FindResults{RequestGeneration: 1, Done: true, First: 2})
	d.findRows.Set([]*findRow{{key: 1}, {key: 2}})
	d.findActive.Set(1)

	d.setSidebarPane(readerSplit)
	if d.outline.Get().DisplayedGeneration != 0 || d.expanded.Has("outline/0") || d.thumbs.Get() != nil {
		t.Error("the uncached split pane showed the main pane's sidebar state")
	}
	if d.findQuery.Get() != "" || d.matchCase.Get() || d.matchRegex.Get() ||
		d.findResults.Get().RequestGeneration != 0 || len(d.findRows.Get()) != 0 || d.findActive.Get() != -1 {
		t.Error("the uncached split pane showed the main pane's find state")
	}
	d.outline.Set(pdf.OutlineResult{DisplayedGeneration: 1})
	d.expanded.Add("outline/1")
	d.thumbs.Set(thumbSet{2: nil})
	d.thumbTried = map[int]bool{2: true}
	d.findQuery.Set("notes")
	d.findResults.Set(pdf.FindResults{RequestGeneration: 2, Done: true})
	d.findRows.Set([]*findRow{{key: 7}})

	d.setSidebarPane(readerMain)
	if got := d.outline.Get(); !got.Truncated || got.DisplayedGeneration != 1 {
		t.Errorf("main outline after switching back = %+v, want the cached result", got)
	}
	if !d.expanded.Has("outline/0") || d.expanded.Has("outline/1") {
		t.Error("main expanded rows after switching back are not the cached ones")
	}
	if _, ok := d.thumbs.Get()[1]; !ok {
		t.Error("main thumbnails after switching back are not the cached ones")
	}
	if !d.thumbTried[1] || d.thumbTried[2] {
		t.Error("main thumbnail tried pages after switching back are not the cached ones")
	}
	if got := d.findQuery.Get(); got != "needle" || !d.matchCase.Get() || !d.matchRegex.Get() {
		t.Errorf("main find query after switching back = %q, case %v, regex %v, want the cached query", got, d.matchCase.Get(), d.matchRegex.Get())
	}
	if got := d.findResults.Get(); got.RequestGeneration != 1 || !got.Done || len(d.findRows.Get()) != 2 {
		t.Errorf("main find results after switching back = %+v with %d rows, want the cached result", got, len(d.findRows.Get()))
	}
	if got := d.findActive.Get(); got != 1 {
		t.Errorf("main find active row after switching back = %d, want the cached 1", got)
	}

	d.setSidebarPane(readerSplit)
	if got := d.outline.Get(); got.Truncated || !d.expanded.Has("outline/1") {
		t.Errorf("split sidebar state after switching back = %+v, want the cached state", got)
	}
	if got := d.findQuery.Get(); got != "notes" || d.findResults.Get().RequestGeneration != 2 {
		t.Errorf("split find state after switching back = query %q, generation %d, want the cached find state", got, d.findResults.Get().RequestGeneration)
	}
}

// An unfinished find scan is not cached; the query returns with the pane and
// starts a fresh scan there.
func TestSidebarCacheLeavesAnUnfinishedFindScanToRunAgain(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{DisplayedGeneration: 1})
	d.splitStatus.Set(pdf.State{DisplayedGeneration: 1})
	d.findQuery.Set("needle")
	d.findResults.Set(pdf.FindResults{RequestGeneration: 1, First: 1, Done: false})
	d.findRows.Set([]*findRow{{key: 1}})

	d.setSidebarPane(readerSplit)
	d.setSidebarPane(readerMain)

	if got := d.findQuery.Get(); got != "needle" {
		t.Errorf("find query after switching back = %q, want the unfinished scan's query", got)
	}
	if got := d.findResults.Get(); got.RequestGeneration != 0 || len(d.findRows.Get()) != 0 {
		t.Errorf("unfinished find scan after switching back = %+v with %d rows, want an empty scan to run again", got, len(d.findRows.Get()))
	}
}

// A new document in a pane and closing its tab both free the cached state.
func TestSidebarCacheIsDroppedWhenItsDocumentOrTabGoes(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{DisplayedGeneration: 1})
	d.splitStatus.Set(pdf.State{DisplayedGeneration: 1})
	d.outline.Set(pdf.OutlineResult{DisplayedGeneration: 1})
	d.setSidebarPane(readerSplit)
	if _, ok := d.sidebarCache[readerMain]; !ok {
		t.Fatal("switching panes did not cache the main pane's sidebar state")
	}

	d.splitStatus.Set(pdf.State{DisplayedGeneration: 2})
	d.sidebarChanged(readerSplit, pdf.State{DisplayedGeneration: 1}, pdf.State{DisplayedGeneration: 2})
	if _, ok := d.sidebarCache[readerSplit]; ok {
		t.Error("a new document kept the cached sidebar state of the old one")
	}
	if _, ok := d.sidebarCache[readerMain]; !ok {
		t.Error("the new document of the split pane dropped the main pane's cache")
	}

	d.closeTabAt(0)
	for pane, cache := range d.sidebarCache {
		if cache.tab == 1 {
			t.Errorf("closing tab 1 kept its cached sidebar state in pane %d", pane)
		}
	}
}

// Following another document forgets the outline, previews and finds of the
// document the sidebar read before.
func TestSetSidebarPaneResetsTheOldDocumentState(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.outline.Set(pdf.OutlineResult{DisplayedGeneration: 1})
	d.outlineLoading.Set(true)
	d.expanded.Add("outline/0")
	d.thumbs.Set(thumbSet{1: nil})
	d.thumbTried = map[int]bool{1: true}
	d.thumbBusy = true
	d.thumbScrolled = true
	d.findResults.Set(pdf.FindResults{RequestGeneration: 1})
	d.findRows.Set([]*findRow{{key: 7}})
	d.findAllID = 7
	d.findActive.Set(2)
	d.findQuery.Set("needle")
	d.matchCase.Set(true)
	d.matchRegex.Set(true)

	d.setSidebarPane(readerSplit)

	if got := d.outline.Get(); got.DisplayedGeneration != 0 {
		t.Errorf("outline generation %d after following the split pane, want 0", got.DisplayedGeneration)
	}
	if d.outlineLoading.Get() || d.expanded.Has("outline/0") || d.thumbs.Get() != nil || d.thumbTried != nil ||
		d.thumbBusy || d.thumbScrolled {
		t.Error("the sidebar kept outline or preview state of the document it left")
	}
	if got := d.findResults.Get(); got.RequestGeneration != 0 {
		t.Errorf("find results generation %d after following the split pane, want 0", got.RequestGeneration)
	}
	if len(d.findRows.Get()) != 0 || d.findAllID != 0 || d.findActive.Get() != -1 {
		t.Error("the sidebar kept find results of the document it left")
	}
	if d.findQuery.Get() != "" || d.matchCase.Get() || d.matchRegex.Get() {
		t.Error("the sidebar kept the find query of the document it left")
	}
}

// A new displayed document clears the sidebar state of the pane it follows but
// not the state of the other pane.
func TestSidebarChangedClearsOnlyTheFollowedPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	d.setSidebarPane(readerSplit)
	d.findResults.Set(pdf.FindResults{RequestGeneration: 1})
	d.findRows.Set([]*findRow{{key: 7}})
	d.findAllID = 7
	d.findActive.Set(2)

	d.sidebarChanged(readerMain, pdf.State{DisplayedGeneration: 1}, pdf.State{DisplayedGeneration: 2})
	if got := d.findResults.Get().RequestGeneration; got != 1 {
		t.Errorf("main document change cleared the sidebar state of the split pane: generation %d", got)
	}

	d.sidebarChanged(readerSplit, pdf.State{DisplayedGeneration: 1}, pdf.State{DisplayedGeneration: 2})
	if got := d.findResults.Get().RequestGeneration; got != 0 {
		t.Errorf("split document change left find results generation %d, want cleared", got)
	}
	if d.findAllID != 0 || d.findActive.Get() != -1 || len(d.findRows.Get()) != 0 {
		t.Error("split document change left the find state of the old document")
	}
}

// Closing the split pane gives the sidebar back to the main pane.
func TestClosingTheSplitPaneReturnsTheSidebarToMain(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	d.setSidebarPane(readerSplit)

	d.closeSplit()

	if got := d.sidebarPane.Get(); got != readerMain {
		t.Errorf("sidebar pane %d after closing the split view, want %d", got, readerMain)
	}
}
