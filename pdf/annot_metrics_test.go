package pdf

import (
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// Markup lines draw at the text's baseline, read off the placement, so a font
// that misreports its vertical extent still gets its underline below the
// glyphs and its strikeout through their middle. Without a measurement the
// line falls back to the rect fractions.
func TestMarkupLinesDrawAtBaselines(t *testing.T) {
	v, view, updates := newTestView(t, 500, 700)
	v.LoadBytes(t.Context(), annotationTestPDF(0), OpenDocument)
	await(t, updates, view, func() bool { return v.document != 0 && v.metadata[0].data != nil })
	v.SetPageGeometries(map[int]annot.PageGeometry{0: {MinX: 0, MinY: 0, MaxX: 300, MaxY: 430}})
	view.Frame()

	a := annot.Annotation{
		Page: 0, Type: annot.Underline,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 55, Bottom: 314, Right: 160, Top: 336}}},
		Style:    annot.Style{Color: annot.Palette[2], Opacity: 1, Width: 1.5},
	}
	a.ID = annot.NewID()
	rect := a.Geometry.Rects[0]
	// The sample text sits on the baseline 320 at 20 points.
	if got := v.markupLineY(a.ID, 0, rect, annot.Underline); got != rect.Bottom {
		t.Fatalf("fallback underline y = %v, want the rect bottom %v", got, rect.Bottom)
	}
	v.SetAnnotations([]annot.Annotation{a})
	await(t, updates, view, func() bool { return v.measuredMarkupRects(a.ID) })
	if got := v.markupLineY(a.ID, 0, rect, annot.Underline); math.Abs(got-317) > 0.6 {
		t.Errorf("measured underline y = %v, want 317 (baseline 320 minus 0.15 em)", got)
	}
	if got := v.markupLineY(a.ID, 0, rect, annot.Strikeout); math.Abs(got-326.8) > 0.6 {
		t.Errorf("measured strikeout y = %v, want 326.8 (baseline 320 plus 0.34 em)", got)
	}

	// A moved rect no longer matches its cached measurement: the line falls
	// back until the moved rect has been measured itself.
	moved := a
	moved.Geometry.Rects = []annot.Rect{{Left: 55, Bottom: 254, Right: 160, Top: 276}}
	v.SetAnnotations([]annot.Annotation{moved})
	if got := v.markupLineY(a.ID, 0, moved.Geometry.Rects[0], annot.Underline); got != moved.Geometry.Rects[0].Bottom {
		t.Fatalf("moved fallback y = %v, want the moved rect bottom", got)
	}
	await(t, updates, view, func() bool {
		m := v.markupLineY(a.ID, 0, moved.Geometry.Rects[0], annot.Underline)
		return math.Abs(m-252) <= 0.6
	})
}
