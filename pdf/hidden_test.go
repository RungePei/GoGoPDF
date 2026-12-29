package pdf

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Hiding a page takes it out of the reading view without changing the
// document's page count or the numbering of the pages that remain.
func TestSetHiddenPagesRemovesPageFromReadingView(t *testing.T) {
	updates := make(chan func(), 32)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { v.Close(); <-v.Done() })
	view := ui.NewTester(func() { v.View() }, 420, 360)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	v.LoadBytes(t.Context(), samplePDF(4), OpenDocument)
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })

	fullHeight := v.layout.Height
	v.SetHiddenPages([]int{2})
	if got := v.HiddenPages(); !slices.Equal(got, []int{2}) {
		t.Fatalf("hidden pages = %v, want [2]", got)
	}
	if r := v.layout.page(1); r != (ui.Rect{}) {
		t.Fatalf("hidden page still has a rectangle: %v", r)
	}
	if v.layout.Height >= fullHeight {
		t.Fatalf("hidden page still takes space: height %v, full %v", v.layout.Height, fullHeight)
	}
	if got := v.State().PageCount; got != 4 {
		t.Fatalf("page count = %d, want 4", got)
	}
	if v.State().Page == 2 {
		t.Fatal("the current page is hidden")
	}
	if v.GoToPage(2) {
		t.Fatal("GoToPage accepted a hidden page")
	}
	if !v.GoToPage(3) {
		t.Fatal("GoToPage refused a shown page")
	}
	view.Frame()
	if state := v.State(); state.Err != nil || state.Render == RenderFailed || state.Page == 2 {
		t.Fatalf("state after hiding a page: %+v", state)
	}

	// Showing every page again restores the original layout.
	v.SetHiddenPages(nil)
	if got := v.HiddenPages(); len(got) != 0 {
		t.Fatalf("hidden pages after showing all = %v", got)
	}
	if v.layout.Height != fullHeight {
		t.Fatalf("height after showing all = %v, want %v", v.layout.Height, fullHeight)
	}
	if !v.GoToPage(2) {
		t.Fatal("GoToPage refused a restored page")
	}
	view.Frame()
}

// An unchanged set does not rebuild the layout or drop cached bitmaps.
func TestSetHiddenPagesIsIdempotent(t *testing.T) {
	updates := make(chan func(), 32)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { v.Close(); <-v.Done() })
	view := ui.NewTester(func() { v.View() }, 420, 360)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	v.SetHiddenPages([]int{1, 3})
	height, scale, wanted := v.layout.Height, v.layout.Scale, slices.Clone(v.wanted)
	v.SetHiddenPages([]int{3, 1})
	if v.layout.Height != height || v.layout.Scale != scale || !slices.Equal(v.wanted, wanted) {
		t.Fatal("an unchanged hidden set rebuilt the layout or the raster demand")
	}
	v.SetHiddenPages([]int{9})
	if len(v.HiddenPages()) != 0 {
		t.Fatal("an out-of-range page was hidden")
	}
}

// A refresh keeps the hidden pages, and opening another document does not.
func TestHiddenPagesFollowDocumentLoads(t *testing.T) {
	updates := make(chan func(), 32)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { v.Close(); <-v.Done() })
	view := ui.NewTester(func() { v.View() }, 420, 360)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	data := samplePDF(3)
	v.LoadBytes(t.Context(), data, OpenDocument)
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	v.SetHiddenPages([]int{2})
	generation := v.State().DisplayedGeneration

	v.LoadBytes(t.Context(), data, RefreshDocument)
	await(t, updates, view, func() bool {
		return v.State().DisplayedGeneration != generation && v.State().Render == RenderReady
	})
	if got := v.HiddenPages(); !slices.Equal(got, []int{2}) {
		t.Fatalf("hidden pages after a refresh = %v, want [2]", got)
	}
	if r := v.layout.page(1); r != (ui.Rect{}) {
		t.Fatalf("hidden page has a rectangle after a refresh: %v", r)
	}

	v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool {
		return v.State().PageCount == 2 && v.State().Render == RenderReady
	})
	if got := v.HiddenPages(); len(got) != 0 {
		t.Fatalf("hidden pages of the old document survived a new load: %v", got)
	}
}

// Page numbers stay real, so navigation lands on the nearest shown page
// instead of stopping at a hidden one.
func TestNavigationSkipsHiddenPages(t *testing.T) {
	updates := make(chan func(), 32)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { v.Close(); <-v.Done() })
	view := ui.NewTester(func() { v.View() }, 420, 360)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	v.LoadBytes(t.Context(), samplePDF(5), OpenDocument)
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	v.SetHiddenPages([]int{2, 4})
	if !v.GoToPage(1) {
		t.Fatal("GoToPage refused the first page")
	}
	view.Frame()
	if !v.HasNextPage() || v.HasPreviousPage() {
		t.Fatal("next/previous availability ignores the hidden pages")
	}
	if !v.GoToNextPage() {
		t.Fatal("GoToNextPage stopped at a hidden page")
	}
	view.Frame()
	if got := v.State().Page; got != 3 {
		t.Fatalf("page after next = %d, want 3", got)
	}
	if !v.GoToPreviousPage() {
		t.Fatal("GoToPreviousPage stopped at a hidden page")
	}
	view.Frame()
	if got := v.State().Page; got != 1 {
		t.Fatalf("page after previous = %d, want 1", got)
	}
	if !v.GoToShownPage(4) {
		t.Fatal("GoToShownPage refused a hidden page")
	}
	view.Frame()
	if got := v.State().Page; got != 3 {
		t.Fatalf("page after a hidden entry = %d, want the nearest shown page 3", got)
	}
	if v.GoToShownPage(0) || v.GoToShownPage(6) {
		t.Fatal("GoToShownPage accepted an out-of-range page")
	}
	if got := v.State().PageCount; got != 5 {
		t.Fatalf("page count = %d, want 5", got)
	}
	v.SetHiddenPages([]int{1, 2, 3, 4, 5})
	if v.HasNextPage() || v.HasPreviousPage() || v.GoToNextPage() || v.GoToPreviousPage() {
		t.Fatal("navigation found a page while every page is hidden")
	}
	view.Frame()
}

// The zoom gesture's preview layout also leaves hidden pages out.
func TestHiddenPagesKeepZoomViewport(t *testing.T) {
	updates := make(chan func(), 32)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { v.Close(); <-v.Done() })
	view := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { v.View() })
	}, 420, 360)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	v.LoadBytes(t.Context(), samplePDF(4), OpenDocument)
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	v.SetHiddenPages([]int{2, 4})
	preview := v.fitViewport(v.layout.Geometry, v.viewport())
	if preview.page(1) != (ui.Rect{}) || preview.page(3) != (ui.Rect{}) {
		t.Fatal("zoom viewport still draws hidden pages")
	}
	if preview.page(0).H == 0 || preview.page(2).H == 0 {
		t.Fatal("zoom viewport dropped a shown page")
	}
}
