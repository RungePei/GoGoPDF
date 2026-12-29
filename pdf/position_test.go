package pdf

import (
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/layout"
)

// newPositionView is a viewer that measures three pages in a 600x450 viewport
// without a document, so its positions follow the layout alone.
func newPositionView() *Viewer {
	v := &Viewer{width: 600, height: 450, gap: 20, zoom: 1}
	v.pages = []pageSize{{Width: 550, Height: 850}, {Width: 600, Height: 700}, {Width: 400, Height: 800}}
	v.layout = fitLayout(layout.NewGeometry(v.pages), v.viewport())
	return v
}

// A document at its top has no position to remember.
func TestPositionAtTheTopIsZero(t *testing.T) {
	v := newPositionView()
	if got := v.Position(); got != (Position{}) {
		t.Errorf("position = %+v, want the zero position", got)
	}
	// An empty viewer has no layout to anchor either.
	if got := (&Viewer{}).Position(); got != (Position{}) {
		t.Errorf("position of an empty viewer = %+v, want the zero position", got)
	}
}

// The position follows the top of the viewport, not the page in its middle.
func TestPositionReportsTheViewportTop(t *testing.T) {
	v := newPositionView()
	want := layout.Position{Page: 1, Fraction: 0.4}
	v.scrollY = v.layout.Offset(want)
	got := v.Position()
	if got.Page != want.Page || math.Abs(float64(got.Fraction-want.Fraction)) > 0.001 {
		t.Errorf("position = %+v, want page %d at fraction %v", got, want.Page, want.Fraction)
	}
}

// A load plans from the requested start, so the target page is measured and
// rendered first instead of the document scrolling there after its first page.
func TestLoadViewportOpensAtTheStart(t *testing.T) {
	v := newPositionView()
	start := Position{Page: 2, Fraction: 0.25}
	viewport := v.loadViewport(start)
	if viewport.anchor.Page != start.Page || math.Abs(float64(viewport.anchor.Fraction-start.Fraction)) > 0.001 {
		t.Fatalf("anchor = %+v, want page %d at fraction %v", viewport.anchor, start.Page, start.Fraction)
	}
	plan := viewport.plan(1, fitLayout(layout.NewGeometry(v.pages), viewport.Viewport))
	first, last := plan.layout.VisiblePages(plan.y, viewport.Height)
	if start.Page < first || start.Page > last {
		t.Errorf("visible pages %d..%d, want the start page %d among them", first, last, start.Page)
	}
}

// A start outside the document is clamped to its first page.
func TestLoadViewportClampsTheStartPage(t *testing.T) {
	v := newPositionView()
	if got := v.loadViewport(Position{Page: -3}).anchor.Page; got != 0 {
		t.Errorf("anchor page = %d, want the first page", got)
	}
}

// A viewport the reader scrolled keeps its anchor: the start belongs to the
// document's first layout, not to a reload that would pull the view back.
func TestLoadViewportKeepsAScrolledAnchor(t *testing.T) {
	v := newPositionView()
	v.scrollY = v.layout.Offset(layout.Position{Page: 1, Fraction: 0.5})
	if got := v.loadViewport(Position{Page: 0}).anchor.Page; got != 1 {
		t.Errorf("anchor page = %d, want the scrolled page 1", got)
	}
}
