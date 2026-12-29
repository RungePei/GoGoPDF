package pdf

import (
	"math"
	"testing"
)

func TestPagesPerRowStateAndLayout(t *testing.T) {
	v, view, updates := newTestView(t, 500, 350)
	if got := v.State().PagesPerRow; got != 1 {
		t.Fatalf("initial PagesPerRow = %d, want 1", got)
	}
	id := v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool { return v.State().DisplayedGeneration == id })
	view.Frame()
	onePageWidth := v.layout.page(0).W
	if v.layout.Columns != 1 || v.State().PagesPerRow != 1 {
		t.Fatalf("opening pages with one per row: columns %d state %d", v.layout.Columns, v.State().PagesPerRow)
	}

	v.SetPagesPerRow(2)
	view.Frame()
	if s := v.State(); s.PagesPerRow != 2 || v.layout.Columns != 2 {
		t.Fatalf("after SetPagesPerRow(2): state %d columns %d", s.PagesPerRow, v.layout.Columns)
	}
	p0, p1 := v.layout.page(0), v.layout.page(1)
	if p0.Y != p1.Y || p0.X >= p1.X || p0.W >= onePageWidth || p1.X+p1.W > v.width+0.01 {
		t.Fatalf("two-page row geometry: %v %v (one page width %v)", p0, p1, onePageWidth)
	}
	if first, last := v.visiblePages(); first != 0 || last < 1 {
		t.Fatalf("visible pages in two-page row = %d..%d, want the whole first row", first, last)
	}
	has := func(page int) bool {
		if v.cache[page].frame != nil {
			return true
		}
		for _, key := range v.wanted {
			if key.Page == page && key.Tile.Empty() {
				return true
			}
		}
		return false
	}
	if !has(0) || !has(1) {
		t.Fatalf("raster demand does not cover the visible row: %v", v.wanted)
	}
	for _, invalid := range []int{0, -1, 4, 99} {
		v.SetPagesPerRow(invalid)
		if got := v.State().PagesPerRow; got != 2 {
			t.Fatalf("SetPagesPerRow(%d) changed PagesPerRow to %d", invalid, got)
		}
	}

	v.SetPagesPerRow(3)
	view.Frame()
	if v.layout.Columns != 3 || v.State().PagesPerRow != 3 {
		t.Fatalf("after SetPagesPerRow(3): columns %d state %d", v.layout.Columns, v.State().PagesPerRow)
	}
	for page := 1; page < 3; page++ {
		if got := v.layout.page(page); got.Y != v.layout.page(0).Y {
			t.Fatalf("page %d is not in the first three-page row: %v", page, got)
		}
	}
	if v.layout.page(3).Y <= v.layout.page(0).Y {
		t.Fatal("page 4 did not wrap to a new row")
	}

	v.SetPagesPerRow(1)
	view.Frame()
	if v.layout.Columns != 1 || v.State().PagesPerRow != 1 || v.layout.page(1).Y <= v.layout.page(0).Y {
		t.Fatal("SetPagesPerRow(1) did not restore a single column")
	}

	v.SetPagesPerRow(2)
	view.Frame()
	next := v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.State().DisplayedGeneration == next })
	view.Frame()
	if v.State().PagesPerRow != 1 || v.layout.Columns != 1 {
		t.Fatalf("a new document did not restore the default page count: state %d columns %d", v.State().PagesPerRow, v.layout.Columns)
	}
	v.SetPagesPerRow(3)
	view.Frame()
	v.Clear()
	view.Frame()
	if v.State().PagesPerRow != 1 || v.layout.Columns != 0 {
		t.Fatal("Clear did not reset page view state")
	}
}

func TestSetPagesPerRowKeepsTheCenterAnchor(t *testing.T) {
	v, view, updates := newTestView(t, 500, 350)
	id := v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool { return v.State().DisplayedGeneration == id })
	view.Frame()
	v.SetZoom(2)
	view.Frame()
	if !v.GoToPage(4) {
		t.Fatal("GoToPage(4) rejected")
	}
	view.Frame()
	before := v.centerAnchor()
	if before.Page != 3 {
		t.Fatalf("center anchor page = %d, want 4th page", before.Page)
	}
	if got := v.State().Page; got != 4 {
		t.Fatalf("selected page = %d, want 4", got)
	}

	v.SetPagesPerRow(2)
	view.Frame()
	after := v.centerAnchor()
	if after.Page != before.Page {
		t.Fatalf("center anchor page changed from %d to %d", before.Page, after.Page)
	}
	if math.Abs(float64(after.Fraction-before.Fraction)) > 0.01 ||
		math.Abs(float64(after.point.X-before.point.X)) > 0.01 ||
		math.Abs(float64(after.point.Y-before.point.Y)) > 0.01 {
		t.Fatalf("center anchor moved: before %+v after %+v", before, after)
	}
	if got := v.State().Page; got != 4 {
		t.Fatalf("selected page after SetPagesPerRow = %d, want 4", got)
	}
}

func TestSetPagesPerRowZoomsAroundThePointerPage(t *testing.T) {
	v, view, updates := newTestView(t, 500, 350)
	id := v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool { return v.State().DisplayedGeneration == id })
	view.Frame()
	v.SetPagesPerRow(2)
	view.Frame()
	target := v.layout.page(1)
	x, y := target.X+target.W/2-v.scrollX, target.Y+target.H/2-v.scrollY
	before := v.layout.page(v.layout.PageAt(v.scrollX+x, v.scrollY+y))
	if want := v.layout.page(1); before != want {
		t.Fatalf("pointer is over %v, want %v", before, want)
	}
	beforeX := (v.scrollX + x - before.X) / before.W
	beforeY := (v.scrollY + y - before.Y) / before.H
	if !v.setZoom(2, x, y) {
		t.Fatal("setZoom rejected")
	}
	v.redraw()
	view.Frame()
	afterPage := v.layout.PageAt(v.scrollX+x, v.scrollY+y)
	if afterPage != 1 {
		t.Fatalf("pointer page after zoom = %d, want second page", afterPage)
	}
	after := v.layout.page(afterPage)
	afterX := (v.scrollX + x - after.X) / after.W
	afterY := (v.scrollY + y - after.Y) / after.H
	if math.Abs(float64(afterX-beforeX)) > 0.01 || math.Abs(float64(afterY-beforeY)) > 0.01 {
		t.Fatalf("pointer moved on the page: before %.3f,%.3f after %.3f,%.3f", beforeX, beforeY, afterX, afterY)
	}
}
