package annot

// PageGeometry describes one PDF page's coordinate frame. The box is the
// visible unrotated page area in PDF page user space (points, origin at the
// bottom-left of the media box), matching the space PDF annotations and text
// boxes use. Rotation is the page's intrinsic /Rotate in clockwise quarter
// turns.
type PageGeometry struct {
	MinX     float64 `json:"minX"`
	MinY     float64 `json:"minY"`
	MaxX     float64 `json:"maxX"`
	MaxY     float64 `json:"maxY"`
	Rotation int     `json:"rotation"`
}

// Normalized returns g with an ordered box and rotation in 0..3.
func (g PageGeometry) Normalized() PageGeometry {
	if g.MinX > g.MaxX {
		g.MinX, g.MaxX = g.MaxX, g.MinX
	}
	if g.MinY > g.MaxY {
		g.MinY, g.MaxY = g.MaxY, g.MinY
	}
	g.Rotation = ((g.Rotation % 4) + 4) % 4
	return g
}

// Valid reports whether the box has a positive area.
func (g PageGeometry) Valid() bool {
	return g.MaxX > g.MinX && g.MaxY > g.MinY
}

// DisplaySize returns the page's width and height in points after its
// intrinsic rotation.
func (g PageGeometry) DisplaySize() (width, height float64) {
	g = g.Normalized()
	width, height = g.MaxX-g.MinX, g.MaxY-g.MinY
	if g.Rotation%2 != 0 {
		width, height = height, width
	}
	return width, height
}

// PDFToPage converts a PDF user-space point to normalized page display
// coordinates: (0,0) is the top-left corner of the intrinsically rotated page
// and (1,1) its bottom-right corner.
func PDFToPage(p Point, g PageGeometry) (u, v float64) {
	g = g.Normalized()
	w, h := g.MaxX-g.MinX, g.MaxY-g.MinY
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	px := (p.X - g.MinX) / w
	py := (p.Y - g.MinY) / h
	switch g.Rotation {
	case 1:
		return py, px
	case 2:
		return 1 - px, py
	case 3:
		return 1 - py, 1 - px
	default:
		return px, 1 - py
	}
}

// PageToPDF converts normalized page display coordinates back to PDF user
// space.
func PageToPDF(u, v float64, g PageGeometry) Point {
	g = g.Normalized()
	w, h := g.MaxX-g.MinX, g.MaxY-g.MinY
	var px, py float64
	switch g.Rotation {
	case 1:
		px, py = v, u
	case 2:
		px, py = 1-u, v
	case 3:
		px, py = 1-v, 1-u
	default:
		px, py = u, 1-v
	}
	return Point{X: g.MinX + px*w, Y: g.MinY + py*h}
}

// RotatePagePoint rotates a normalized page display coordinate clockwise by
// turns quarter turns, as the viewer's rotation does for text boxes.
func RotatePagePoint(u, v float64, turns int) (float64, float64) {
	switch ((turns % 4) + 4) % 4 {
	case 1:
		return 1 - v, u
	case 2:
		return 1 - u, 1 - v
	case 3:
		return v, 1 - u
	default:
		return u, v
	}
}

// ViewTransform maps a page into viewport content coordinates. Rect is the
// page rectangle in content pixels (including the viewer rotation and the
// current layout scale); Rotation is the viewer's extra clockwise rotation on
// top of the page's intrinsic rotation.
type ViewTransform struct {
	Page     PageGeometry
	Rotation int
	Rect     ViewRect
}

// ViewRect is the page's rectangle in viewport content pixels.
type ViewRect struct {
	X, Y, W, H float64
}

// PDFToScreen converts a PDF user-space point to viewport content pixels.
func PDFToScreen(p Point, t ViewTransform) (x, y float64) {
	u, v := PDFToPage(p, t.Page)
	u, v = RotatePagePoint(u, v, t.Rotation)
	return t.Rect.X + u*t.Rect.W, t.Rect.Y + v*t.Rect.H
}

// ScreenToPDF converts viewport content pixels back to PDF user space. The
// viewer rotation is reversed before undoing the page's intrinsic rotation.
func ScreenToPDF(x, y float64, t ViewTransform) Point {
	if t.Rect.W == 0 || t.Rect.H == 0 {
		return Point{}
	}
	u := (x - t.Rect.X) / t.Rect.W
	v := (y - t.Rect.Y) / t.Rect.H
	u, v = RotatePagePoint(u, v, -t.Rotation)
	return PageToPDF(u, v, t.Page)
}

// RectToScreen converts a PDF-space axis-aligned rectangle to the content
// pixel rectangle covering it in the current view.
func RectToScreen(r Rect, t ViewTransform) ViewRect {
	ax, ay := PDFToScreen(Point{X: r.Left, Y: r.Bottom}, t)
	bx, by := PDFToScreen(Point{X: r.Right, Y: r.Bottom}, t)
	cx, cy := PDFToScreen(Point{X: r.Right, Y: r.Top}, t)
	dx, dy := PDFToScreen(Point{X: r.Left, Y: r.Top}, t)
	minX, maxX := min(ax, bx, cx, dx), max(ax, bx, cx, dx)
	minY, maxY := min(ay, by, cy, dy), max(ay, by, cy, dy)
	return ViewRect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

// PointsPerPixel returns how many PDF points one content pixel spans
// vertically at the current view, used to turn screen hit tolerances into
// PDF-space tolerances.
func PointsPerPixel(t ViewTransform) float64 {
	if t.Rect.H <= 0 {
		return 1
	}
	_, displayHeight := t.Page.Normalized().DisplaySize()
	if displayHeight <= 0 {
		return 1
	}
	return displayHeight / t.Rect.H
}
