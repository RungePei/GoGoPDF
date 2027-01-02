package pdf

import (
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// RevealAnnotation selects the annotation and centres it in the viewport.
func TestRevealAnnotationCentresAnnotation(t *testing.T) {
	env, _, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	a := annot.Annotation{
		Page: 0, Type: annot.Rectangle,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 40, Bottom: 40, Right: 200, Top: 90}}},
		Style:    annot.DefaultStyle(annot.Rectangle),
	}
	a.ID = annot.NewID()
	v.SetAnnotations([]annot.Annotation{a})
	env.view.Frame()

	if !v.RevealAnnotation(a.ID) {
		t.Fatal("RevealAnnotation = false, want true")
	}
	if v.AnnotationState().Selected != a.ID {
		t.Fatalf("selected = %q, want %q", v.AnnotationState().Selected, a.ID)
	}

	// The annotation's centre sits at the viewport centre as far as the
	// layout permits: the scroll offsets match the clamped page fractions.
	c, ok := annotationCenterPDF(a)
	if !ok {
		t.Fatal("annotationCenterPDF = false, want true")
	}
	u, frac := annot.PDFToPage(c, env.geom)
	page := v.layout.page(0)
	wantX := max(0, min(page.X+float32(u)*page.W-v.width/2, v.layout.Width-v.width))
	wantY := max(0, min(page.Y+float32(frac)*page.H-v.height/2, v.layout.Height-v.height))
	if math.Abs(float64(v.scrollX-wantX)) > 1 || math.Abs(float64(v.scrollY-wantY)) > 1 {
		t.Errorf("scroll = (%v, %v), want (%v, %v)", v.scrollX, v.scrollY, wantX, wantY)
	}
	if onX, onY := page.X+float32(u)*page.W-v.scrollX, page.Y+float32(frac)*page.H-v.scrollY; onX < 0 || onX > v.width || onY < 0 || onY > v.height {
		t.Errorf("annotation centre (%v, %v) outside the viewport %vx%v", onX, onY, v.width, v.height)
	}

	// An unknown id is rejected and leaves the selection alone.
	if v.RevealAnnotation("missing") {
		t.Error("RevealAnnotation of an unknown id = true, want false")
	}
	if v.AnnotationState().Selected != a.ID {
		t.Errorf("selected after a failed reveal = %q, want %q", v.AnnotationState().Selected, a.ID)
	}
}

// A text note reveals at its anchor, the point the note icon sits on.
func TestRevealAnnotationCentresTextNote(t *testing.T) {
	env, _, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	anchor := annot.Point{X: 250, Y: 380}
	a := annot.Annotation{
		Page: 0, Type: annot.TextNote,
		Geometry: annot.Geometry{Anchor: &anchor},
		Style:    annot.DefaultStyle(annot.TextNote),
	}
	a.ID = annot.NewID()
	v.SetAnnotations([]annot.Annotation{a})
	env.view.Frame()

	if !v.RevealAnnotation(a.ID) {
		t.Fatal("RevealAnnotation = false, want true")
	}
	u, frac := annot.PDFToPage(anchor, env.geom)
	page := v.layout.page(0)
	if onX, onY := page.X+float32(u)*page.W-v.scrollX, page.Y+float32(frac)*page.H-v.scrollY; onX < 0 || onX > v.width || onY < 0 || onY > v.height {
		t.Errorf("note anchor (%v, %v) outside the viewport %vx%v", onX, onY, v.width, v.height)
	}
}
