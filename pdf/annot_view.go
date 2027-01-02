package pdf

import (
	"math"

	"github.com/RungePei/GoGoPDF/internal/annot"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// paintAnnotations draws the GoGoPDF annotation overlay of one page on top of
// its bitmap. Only the annotations of the page are painted, so a document with
// many annotations stays cheap: each visible page costs its own annotations.
func (v *Viewer) paintAnnotations(p *ui.Painter, bounds ui.Rect, page int) {
	if v.annotHidden {
		return
	}
	tr, ok := v.annotView(page, bounds, false)
	if !ok {
		return
	}
	g := v.annotGesture
	for _, a := range v.annotList {
		if a.Page != page {
			continue
		}
		if g != nil && g.page == page && g.kind != gestureMarkup && g.preview.ID != "" && g.preview.ID == a.ID {
			continue // the moving or resizing preview replaces the stored copy
		}
		v.paintAnnotation(p, a, tr)
	}
	if g != nil && g.page == page && g.kind != gestureMarkup && g.preview.Type != "" {
		v.paintAnnotation(p, g.preview, tr)
	}
	if v.annotSelected == "" {
		return
	}
	if g != nil && g.page == page && g.kind != gestureMarkup && g.preview.ID == v.annotSelected {
		v.paintAnnotationSelection(p, g.preview, tr)
		return
	}
	if a, exists := v.annotationByID(v.annotSelected); exists && a.Page == page {
		v.paintAnnotationSelection(p, a, tr)
	}
}

func (v *Viewer) paintAnnotation(p *ui.Painter, a annot.Annotation, tr annot.ViewTransform) {
	if a.Type == "" {
		return
	}
	opacity := float32(clamp01(a.Style.Opacity))
	ppp := float32(annot.PointsPerPixel(tr))
	if ppp <= 0 {
		ppp = 1
	}
	// Stroke widths are stored in PDF points and painted in pixels, never
	// thinner than one pixel.
	strokeWidth := float32(math.Max(a.Style.Width, 0)) / ppp
	if a.Style.Width > 0 && strokeWidth < 1 {
		strokeWidth = 1
	}
	base := annotationColor(a.Style.Color, opacity)
	switch a.Type {
	case annot.Highlight:
		for _, r := range a.Geometry.Rects {
			p.Fill(annotationScreenBounds(r, tr), base, 0)
		}
	case annot.Underline, annot.Strikeout:
		for i, r := range a.Geometry.Rects {
			// The line follows the text: its endpoints sit on one PDF-space
			// horizontal, so a rotated view draws it along the glyphs.
			y := v.markupLineY(a.ID, i, r, a.Type)
			x0, y0 := annot.PDFToScreen(annot.Point{X: r.Left, Y: y}, tr)
			x1, y1 := annot.PDFToScreen(annot.Point{X: r.Right, Y: y}, tr)
			p.Line(float32(x0), float32(y0), float32(x1), float32(y1), max(strokeWidth, 1), base)
		}
	case annot.Rectangle:
		if len(a.Geometry.Rects) == 0 {
			return
		}
		p.Border(annotationScreenBounds(a.Geometry.Rects[0], tr), base, strokeWidth, 0)
	case annot.Ellipse:
		if len(a.Geometry.Rects) == 0 {
			return
		}
		p.StrokePath(ellipsePath(annotationScreenBounds(a.Geometry.Rects[0], tr)), strokeWidth, base)
	case annot.Line:
		if a.Geometry.Start == nil || a.Geometry.End == nil {
			return
		}
		x0, y0 := annot.PDFToScreen(*a.Geometry.Start, tr)
		x1, y1 := annot.PDFToScreen(*a.Geometry.End, tr)
		p.StrokePolyline([][2]float32{{float32(x0), float32(y0)}, {float32(x1), float32(y1)}}, strokeWidth, base)
	case annot.Arrow:
		if a.Geometry.Start == nil || a.Geometry.End == nil {
			return
		}
		x0, y0 := annot.PDFToScreen(*a.Geometry.Start, tr)
		x1, y1 := annot.PDFToScreen(*a.Geometry.End, tr)
		p.StrokePolyline([][2]float32{{float32(x0), float32(y0)}, {float32(x1), float32(y1)}}, strokeWidth, base)
		angle := math.Atan2(y1-y0, x1-x0)
		head := math.Max(10, float64(strokeWidth)*4)
		for _, spread := range []float64{2.6, -2.6} {
			bx := x1 + head*math.Cos(angle+spread)
			by := y1 + head*math.Sin(angle+spread)
			p.StrokePolyline([][2]float32{{float32(x1), float32(y1)}, {float32(bx), float32(by)}}, strokeWidth, base)
		}
	case annot.Ink:
		for _, path := range a.Geometry.Paths {
			if len(path) < 2 {
				continue
			}
			points := make([][2]float32, 0, len(path))
			for _, pt := range path {
				x, y := annot.PDFToScreen(pt, tr)
				points = append(points, [2]float32{float32(x), float32(y)})
			}
			p.StrokePolyline(points, max(strokeWidth, 1), base)
		}
	case annot.TextNote:
		if a.Geometry.Anchor == nil {
			return
		}
		x, y := annot.PDFToScreen(*a.Geometry.Anchor, tr)
		r := ui.Rect{X: float32(x) - 9, Y: float32(y) - 9, W: 18, H: 18}
		p.Fill(r, base, 4)
		white := s.RGBA(255, 255, 255, 0.92)
		p.Line(r.X+4, r.Y+6, r.X+14, r.Y+6, 1.5, white)
		p.Line(r.X+4, r.Y+9.5, r.X+14, r.Y+9.5, 1.5, white)
		p.Line(r.X+4, r.Y+13, r.X+11, r.Y+13, 1.5, white)
	}
}

func (v *Viewer) paintAnnotationSelection(p *ui.Painter, a annot.Annotation, tr annot.ViewTransform) {
	r, ok := v.annotationScreenRect(a, tr)
	if !ok || (r.W <= 0 && r.H <= 0) {
		return
	}
	r = ui.Rect{X: r.X - 3, Y: r.Y - 3, W: r.W + 6, H: r.H + 6}
	accent := s.Palette.Accent
	p.Border(r, accent, 1.5, 2)
	if a.Type == annot.TextNote {
		return
	}
	for _, corner := range [4][2]float32{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X + r.W, r.Y + r.H}, {r.X, r.Y + r.H}} {
		handle := ui.Rect{X: corner[0] - 4, Y: corner[1] - 4, W: 8, H: 8}
		p.Fill(handle, s.Palette.Background, 2)
		p.Border(handle, accent, 1.5, 2)
	}
}

// ellipsePath builds an ellipse inscribed in r from four cubic curves.
func ellipsePath(r ui.Rect) *ui.Path {
	const kappa = 0.5522848
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rx, ry := r.W/2, r.H/2
	kx, ky := kappa*rx, kappa*ry
	path := &ui.Path{}
	path.MoveTo(cx, r.Y)
	path.CubeTo(cx+kx, r.Y, r.X+r.W, cy-ky, r.X+r.W, cy)
	path.CubeTo(r.X+r.W, cy+ky, cx+kx, r.Y+r.H, cx, r.Y+r.H)
	path.CubeTo(cx-kx, r.Y+r.H, r.X, cy+ky, r.X, cy)
	path.CubeTo(r.X, cy-ky, cx-kx, r.Y, cx, r.Y)
	path.Close()
	return path
}
