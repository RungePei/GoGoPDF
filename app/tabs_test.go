package main

import (
	"slices"
	"testing"

	"github.com/RungePei/GoGoPDF/pdf"
)

func TestTouchViewerMovesTheShownTabToMostRecent(t *testing.T) {
	d := newDemo()
	for _, id := range []uint64{3, 1, 2, 3} {
		d.touchViewer(id)
	}
	want := []uint64{1, 2, 3}
	if !slices.Equal(d.viewOrder, want) {
		t.Errorf("viewOrder = %v, want %v", d.viewOrder, want)
	}
}

func TestTrimViewersEvictsTheLeastRecentlyShownTab(t *testing.T) {
	d := newDemo()
	d.openTab = 4
	for id := uint64(1); id <= maxCachedViewers+1; id++ {
		d.touchViewer(id)
	}
	d.trimViewers()
	if len(d.viewOrder) != maxCachedViewers {
		t.Fatalf("viewOrder has %d tabs, want %d", len(d.viewOrder), maxCachedViewers)
	}
	if slices.Contains(d.viewOrder, uint64(1)) {
		t.Error("the least recently shown tab was not evicted")
	}
	if !slices.Contains(d.viewOrder, uint64(4)) {
		t.Error("the displayed tab was evicted")
	}
}

func TestTrimViewersKeepsTheDisplayedTab(t *testing.T) {
	d := newDemo()
	d.openTab = 1
	for id := uint64(1); id <= maxCachedViewers+1; id++ {
		d.touchViewer(id)
	}
	d.trimViewers()
	if !slices.Contains(d.viewOrder, uint64(1)) {
		t.Error("the displayed tab was evicted")
	}
	if slices.Contains(d.viewOrder, uint64(2)) {
		t.Error("the next least recently shown tab was not evicted")
	}
	if len(d.viewOrder) != maxCachedViewers {
		t.Errorf("viewOrder has %d tabs, want %d", len(d.viewOrder), maxCachedViewers)
	}
}

func TestUseViewerRebuildsTheDisplayedTabState(t *testing.T) {
	d := newDemo()
	v := new(pdf.Viewer)
	t0 := tab{id: 7, path: nativePath("C:/docs/a.pdf")}
	d.viewOrder = []uint64{8, 7}
	d.useViewer(t0, v)
	if d.viewer != v || d.shownViewer.Get() != v {
		t.Fatal("useViewer did not show the viewer")
	}
	if d.openTab != t0.id || d.path.Peek() != t0.path {
		t.Errorf("useViewer showed tab %d path %q, want %d %q", d.openTab, d.path.Peek(), t0.id, t0.path)
	}
	if got := d.status.Peek(); got != v.State() {
		t.Errorf("status = %+v, want the viewer's state %+v", got, v.State())
	}
	if len(d.viewOrder) == 0 || d.viewOrder[len(d.viewOrder)-1] != t0.id {
		t.Errorf("viewOrder = %v, want tab %d last", d.viewOrder, t0.id)
	}
}

func TestShowTabReusesTheCachedViewer(t *testing.T) {
	d := newDemo()
	v := new(pdf.Viewer)
	d.tabs.Set([]tab{{id: 3, path: nativePath("C:/docs/a.pdf")}})
	d.viewers[3] = v
	d.showTab(3)
	if d.viewer != v || d.shownViewer.Get() != v {
		t.Fatal("showTab did not reuse the tab's viewer")
	}
	if d.openTab != 3 {
		t.Errorf("openTab = %d, want 3", d.openTab)
	}
}
