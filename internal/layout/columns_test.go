package layout

import (
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/render"
)

func nearFloat(t *testing.T, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func TestColumnsLayoutGeometry(t *testing.T) {
	sizes := make([]render.PageSize, 5)
	for i := range sizes {
		sizes[i] = render.PageSize{Width: 300, Height: 430}
	}
	l := NewGeometry(sizes).Fit(Viewport{Width: 600, Height: 800, Gap: 12, Columns: 2, Zoom: 1})
	if l.Columns != 2 {
		t.Fatalf("columns = %d", l.Columns)
	}
	nearFloat(t, float32(l.Scale), float32(float64(600-2*12)/float64(2*300+12)))
	nearFloat(t, l.Width, 600)
	nearFloat(t, l.Width, float32((2*300+12)*l.Scale+24))
	nearFloat(t, l.Height, float32(3*430*l.Scale+4*12))
	p0, p1, p2 := l.Page(0), l.Page(1), l.Page(2)
	nearFloat(t, p0.Y, 12)
	nearFloat(t, p1.Y, p0.Y)
	nearFloat(t, p1.X-p0.X-p0.W, 12)
	nearFloat(t, p0.X, (l.Width-(p1.X-p0.X+p1.W))/2)
	if p2.Y <= p0.Y || p2.X != p0.X {
		t.Fatalf("row 2 starts at %v, want x %v and below row 1", p2, p0.X)
	}
	// The last row has one page and is centered in the content width.
	p4 := l.Page(4)
	nearFloat(t, p4.X+p4.W/2, l.Width/2)
	nearFloat(t, p4.Y, p2.Y+430*float32(l.Scale)+12)
	// Row lookups: each row covers Columns pages.
	if first, last := l.VisiblePages(0, p0.H); first != 0 || last != 1 {
		t.Fatalf("row 1 visible = %d..%d", first, last)
	}
	if first, last := l.VisiblePages(p2.Y+1, 1); first != 2 || last != 3 {
		t.Fatalf("row 2 visible = %d..%d", first, last)
	}
	if first, last := l.VisiblePages(p4.Y+1, 1); first != 4 || last != 4 {
		t.Fatalf("last row visible = %d..%d", first, last)
	}
	if got := l.FirstPage(p1.Y + 1); got != 0 {
		t.Fatalf("FirstPage in row 1 = %d", got)
	}
	if got := l.FirstPage(p2.Y + 1); got != 2 {
		t.Fatalf("FirstPage in row 2 = %d", got)
	}
	if got := l.PageAt(p1.X+p1.W/2, p1.Y+p1.H/2); got != 1 {
		t.Fatalf("PageAt page 2 = %d", got)
	}
	if got := l.PageAt((p0.X+p0.W+p1.X)/2, p0.Y+1); got != -1 {
		t.Fatalf("PageAt gutter = %d", got)
	}
	if got := l.PageAt(0, 0); got != -1 {
		t.Fatalf("PageAt margin = %d", got)
	}
	if anchor := l.Anchor(p2.Y + p2.H/2); anchor.Page != 2 || anchor.Fraction <= 0 || anchor.Fraction >= 1 {
		t.Fatalf("Anchor in row 2 = %+v", anchor)
	}
}

func TestColumnsLayoutUsesRowWidthsAndRotation(t *testing.T) {
	g := NewGeometry([]render.PageSize{
		{Width: 400, Height: 200}, {Width: 200, Height: 200},
		{Width: 200, Height: 200}, {Width: 200, Height: 200},
	})
	l := g.Fit(Viewport{Width: 500, Height: 500, Gap: 10, Columns: 2, Zoom: 1})
	// Row 1 is wider, so it sets one scale for the document; page 1 is
	// centred in its slot below it.
	nearFloat(t, float32(l.Scale), float32(float64(500-2*10)/float64(2*400+10)))
	wide, narrow := l.Page(0), l.Page(1)
	nearFloat(t, wide.W, 400*float32(l.Scale))
	nearFloat(t, narrow.W, 200*float32(l.Scale))
	slot := 400 * float32(l.Scale)
	nearFloat(t, wide.X, (l.Width-(2*slot+10))/2)
	nearFloat(t, narrow.X+narrow.W/2, wide.X+slot+10+slot/2)
	if l.Page(2).W != l.Page(3).W || l.Page(2).Y != l.Page(3).Y || l.Page(2).Y <= wide.Y {
		t.Fatalf("row 2 layout = %v %v", l.Page(2), l.Page(3))
	}

	r := g.Fit(Viewport{Width: 500, Height: 500, Gap: 10, Columns: 3, Rotation: 1, Zoom: 1})
	if r.Columns != 3 || r.Page(0).W != float32(200*r.Scale) || r.Page(0).H != float32(400*r.Scale) {
		t.Fatalf("rotated columns layout = %+v", r.Page(0))
	}
}

func TestColumnsLayoutFitsViewportWidth(t *testing.T) {
	sizes := make([]render.PageSize, 5)
	for i := range sizes {
		sizes[i] = render.PageSize{Width: 300, Height: 430}
	}
	g := NewGeometry(sizes)
	for _, columns := range []int{2, 3} {
		vp := Viewport{Width: 600, Height: 800, Gap: 12, Zoom: 1, Columns: columns}
		l := g.Fit(vp)
		rowWidth := float64(columns*300 + (columns-1)*12)
		nearFloat(t, float32(l.Scale), float32(float64(vp.Width-2*vp.Gap)/rowWidth))
		nearFloat(t, l.Width, vp.Width)
		for i := 0; i < columns; i++ {
			r := l.Page(i)
			if r.X < 0 || r.X+r.W > vp.Width+0.01 {
				t.Fatalf("%d columns: page %d spans %v..%v outside viewport %v", columns, i, r.X, r.X+r.W, vp.Width)
			}
		}
	}

	// FitPage additionally bounds the fit scale by the viewport height.
	vp := Viewport{Width: 600, Height: 300, Gap: 12, Zoom: 1, Columns: 2, FitPage: true}
	l := g.Fit(vp)
	nearFloat(t, float32(l.Scale), float32(float64(vp.Height-2*vp.Gap)/float64(430)))
	if l.Scale >= float64(vp.Width-2*vp.Gap)/float64(2*300+12) {
		t.Fatalf("FitPage scale %g was not bounded by height", l.Scale)
	}
}
