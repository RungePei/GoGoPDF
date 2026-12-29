package layout

import (
	"testing"

	"github.com/RungePei/GoGoPDF/internal/render"
)

func hiddenSizes() []render.PageSize {
	return []render.PageSize{
		{Width: 200, Height: 300},
		{Width: 400, Height: 500},
		{Width: 200, Height: 300},
		{Width: 200, Height: 300},
	}
}

// A layout with no hidden page must be exactly the ordinary layout.
func TestFitHiddenWithoutHiddenMatchesFit(t *testing.T) {
	g := NewGeometry(hiddenSizes())
	for _, columns := range []int{1, 2, 3} {
		for rotation := range 4 {
			vp := Viewport{Width: 600, Height: 400, Gap: 12, Zoom: 1.5, Rotation: rotation, Columns: columns}
			got, want := g.FitHidden(vp, nil), g.Fit(vp)
			if got.Height != want.Height || got.Width != want.Width || got.Scale != want.Scale {
				t.Fatalf("fit with no hidden page differs: %+v vs %+v", got, want)
			}
			for page := range hiddenSizes() {
				if got.Page(page) != want.Page(page) || got.Top(page) != want.Top(page) || got.Bottom(page) != want.Bottom(page) {
					t.Fatalf("page %d differs at rotation %d columns %d", page, rotation, columns)
				}
			}
		}
	}
}

// Hiding a page removes its rectangle and its space from the flow while the
// remaining pages keep their real indices.
func TestFitHiddenRemovesPageFromFlow(t *testing.T) {
	g := NewGeometry(hiddenSizes())
	vp := Viewport{Width: 600, Height: 400, Gap: 10, Zoom: 1}
	hidden := []bool{false, true, false, false}
	full, l := g.Fit(vp), g.FitHidden(vp, hidden)
	if l.Page(1) != (Rect{}) {
		t.Fatalf("hidden page has a rectangle: %v", l.Page(1))
	}
	if l.Top(1) != l.Bottom(1) {
		t.Fatalf("hidden page still takes space: top=%v bottom=%v", l.Top(1), l.Bottom(1))
	}
	if float64(l.Page(2).Y) != l.Top(2) || float64(l.Page(0).Y) != l.Top(0) {
		t.Fatalf("shown pages are not placed at their tops: %v %v", l.Page(0), l.Page(2))
	}
	// Only the three shown pages and their four gaps make up the height, and
	// the hidden widest page no longer drives the fit scale.
	if l.Scale == full.Scale {
		t.Fatal("hidden page still sets the fit scale")
	}
	wantHeight := float32(l.shownBottom(l.slot(3))) + 10
	if l.Height != wantHeight {
		t.Fatalf("height = %v, want %v", l.Height, wantHeight)
	}
	for _, page := range []int{0, 2, 3} {
		if l.Page(page).W == 0 || l.Page(page).H == 0 {
			t.Errorf("shown page %d has no rectangle", page)
		}
	}
}

// Lookups, anchors and visible ranges report real page indices, never a
// hidden one, and an anchor survives the layout change.
func TestFitHiddenKeepsRealPageIndices(t *testing.T) {
	g := NewGeometry(hiddenSizes())
	vp := Viewport{Width: 600, Height: 400, Gap: 10, Zoom: 0.2}
	l := g.FitHidden(vp, []bool{false, true, false, false})
	for y := float32(0); y < l.Height; y += 7 {
		if page := l.FirstPage(y); page == 1 {
			t.Fatalf("FirstPage(%v) returned the hidden page", y)
		}
		if page := l.PageAt(l.Width/2, y); page == 1 {
			t.Fatalf("PageAt(%v) returned the hidden page", y)
		}
		anchor := l.Anchor(y)
		if anchor.Page == 1 || anchor.Page < 0 {
			t.Fatalf("Anchor(%v) = %+v, want a shown page", y, anchor)
		}
		if off := l.Offset(anchor); off < 0 || off > l.Height {
			t.Fatalf("Offset(%+v) = %v, outside the layout", anchor, off)
		}
	}
	first, last := l.VisiblePages(0, 400)
	if first != 0 || last < 2 {
		t.Fatalf("visible pages = %d..%d, want to reach page 2", first, last)
	}
}

// The same projection holds for a multi-column layout.
func TestFitHiddenWithColumns(t *testing.T) {
	g := NewGeometry(hiddenSizes())
	vp := Viewport{Width: 600, Height: 400, Gap: 10, Zoom: 1, Columns: 2}
	l := g.FitHidden(vp, []bool{false, true, false, false})
	if l.Page(1) != (Rect{}) {
		t.Fatalf("hidden page has a rectangle: %v", l.Page(1))
	}
	for _, page := range []int{0, 2, 3} {
		if l.Page(page).H == 0 {
			t.Errorf("shown page %d has no rectangle", page)
		}
	}
	first, last := l.VisiblePages(0, 400)
	if first != 0 || last < 2 {
		t.Fatalf("visible pages = %d..%d, want to reach page 2", first, last)
	}
}

// Hiding every page leaves an empty layout without panicking.
func TestFitHiddenEveryPage(t *testing.T) {
	g := NewGeometry(hiddenSizes())
	vp := Viewport{Width: 600, Height: 400, Gap: 10, Zoom: 1}
	l := g.FitHidden(vp, []bool{true, true, true, true})
	if l.Height != 0 || l.Width != 0 {
		t.Fatalf("empty layout has size %v x %v", l.Width, l.Height)
	}
	if l.FirstPage(10) != -1 || l.PageAt(10, 10) != -1 {
		t.Fatal("empty layout still reports a page")
	}
	if first, last := l.VisiblePages(0, 400); first != 0 || last != -1 {
		t.Fatalf("empty layout has visible pages %d..%d", first, last)
	}
	if l.Anchor(0).Page != -1 {
		t.Fatal("empty layout has an anchor")
	}
}

// An incremental geometry hides pages before all measurements have arrived.
func TestFitHiddenIncremental(t *testing.T) {
	sizes := hiddenSizes()
	g := NewIncrementalGeometry(len(sizes), sizes[0])
	g.SetSize(0, sizes[0])
	vp := Viewport{Width: 600, Height: 400, Gap: 10, Zoom: 1}
	l := g.FitHidden(vp, []bool{false, true, false, false})
	if l.Page(1) != (Rect{}) {
		t.Fatalf("hidden page has a rectangle: %v", l.Page(1))
	}
	if l.Page(2).H == 0 {
		t.Fatal("shown page has no rectangle")
	}
}
