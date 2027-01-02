package pdf

import (
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/egoist/mygo/ui"
)

// annotationTestPDF is a one-page document with three text lines and the given
// intrinsic rotation, used to drive annotation gestures and painting.
func annotationTestPDF(rotation int) []byte {
	const stream = "BT /F1 20 Tf 55 320 Td (The next line) Tj -20 -65 Td (The next) Tj -10 -65 Td (The) Tj ET\n"
	return encodePDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 430] /Rotate %d /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", rotation),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
	})
}

type annotTestEnv struct {
	v      *Viewer
	view   *ui.Tester
	geom   annot.PageGeometry
	window func(p annot.Point) ui.Point
	page   ui.Rect
}

// newAnnotTestEnv loads a one-page test document, installs its page geometry
// and registers annotation callbacks that append to the returned slices.
func newAnnotTestEnv(t *testing.T, rotation int, viewerRotation int) (*annotTestEnv, *[]annot.Annotation, *[]annot.Annotation, *[]string) {
	t.Helper()
	v, view, updates := newTestView(t, 500, 700)
	var created, updated []annot.Annotation
	var deleted []string
	v.options.OnAnnotationCreate = func(a annot.Annotation) {
		created = append(created, a.Clone())
		a.ID = annot.NewID()
		next := append(v.annotListCopy(), a)
		v.SetAnnotations(next)
		v.SelectAnnotation(a.ID)
	}
	v.options.OnAnnotationUpdate = func(a annot.Annotation) {
		updated = append(updated, a.Clone())
		list := v.annotListCopy()
		for i := range list {
			if list[i].ID == a.ID {
				list[i] = a.Clone()
			}
		}
		v.SetAnnotations(list)
	}
	v.options.OnAnnotationDelete = func(id string) {
		deleted = append(deleted, id)
		list := v.annotListCopy()
		out := list[:0]
		for _, a := range list {
			if a.ID != id {
				out = append(out, a)
			}
		}
		v.SetAnnotations(out)
	}
	v.LoadBytes(t.Context(), annotationTestPDF(rotation), OpenDocument)
	await(t, updates, view, func() bool { return v.document != 0 && v.metadata[0].data != nil })
	if viewerRotation != 0 {
		v.SetRotation(viewerRotation)
	}
	geom := annot.PageGeometry{MinX: 0, MinY: 0, MaxX: 300, MaxY: 430, Rotation: rotation}.Normalized()
	v.SetPageGeometries(map[int]annot.PageGeometry{0: geom})
	view.Frame()
	page, ok := view.Find("Page 1")
	if !ok || page.W <= 0 || page.H <= 0 {
		t.Fatalf("page is not visible: %+v", page)
	}
	view.Frame()
	env := &annotTestEnv{v: v, view: view, geom: geom, page: page}
	env.window = func(p annot.Point) ui.Point {
		x, y := annot.PDFToScreen(p, annot.ViewTransform{
			Page: geom, Rotation: v.rotation,
			Rect: annot.ViewRect{X: float64(page.X), Y: float64(page.Y), W: float64(page.W), H: float64(page.H)},
		})
		return ui.Point{X: float32(x), Y: float32(y)}
	}
	return env, &created, &updated, &deleted
}

// annotListCopy returns the viewer's annotation list for tests that act as the
// application when a callback fires.
func (v *Viewer) annotListCopy() []annot.Annotation {
	out := make([]annot.Annotation, len(v.annotList))
	for i, a := range v.annotList {
		out[i] = a.Clone()
	}
	return out
}

func approximately(a, b annot.Rect, tol float64) bool {
	return math.Abs(a.Left-b.Left) <= tol && math.Abs(a.Bottom-b.Bottom) <= tol &&
		math.Abs(a.Right-b.Right) <= tol && math.Abs(a.Top-b.Top) <= tol
}

// paintedNear reports whether any pixel within two pixels of p differs
// between before and after, tolerating rounding of stroke positions.
func paintedNear(after, before *image.RGBA, p ui.Point) bool {
	cx, cy := int(math.Round(float64(p.X))), int(math.Round(float64(p.Y)))
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			b := image.Pt(cx+dx, cy+dy)
			if b.In(after.Bounds()) && after.RGBAAt(b.X, b.Y) != before.RGBAAt(b.X, b.Y) {
				return true
			}
		}
	}
	return false
}

func TestAnnotationOverlayPaintsInPDFSpace(t *testing.T) {
	for _, tc := range []struct {
		name           string
		pageRotation   int
		viewerRotation int
	}{
		{"plain", 0, 0},
		{"page rotated 90", 90, 0},
		{"viewer rotated 90", 0, 1},
		{"page and viewer rotated", 90, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _, _, _ := newAnnotTestEnv(t, tc.pageRotation, tc.viewerRotation)
			view := env.view
			before := view.Image()
			target := annot.Rect{Left: 30, Bottom: 40, Right: 120, Top: 90}
			env.v.SetAnnotations([]annot.Annotation{{
				ID: "a-1", Page: 0, Type: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle),
				Geometry: annot.Geometry{Rects: []annot.Rect{target}},
			}})
			view.Frame()
			after := view.Image()
			inside := env.window(annot.Point{X: 75, Y: 65})
			outside := env.window(annot.Point{X: 240, Y: 380})
			if paintedNear(after, before, inside) {
				t.Errorf("interior of the unfilled rectangle changed at %v", inside)
			}
			if paintedNear(after, before, outside) {
				t.Errorf("pixel outside the annotation changed at %v", outside)
			}
			// Points on the top and left edges must be painted.
			edge := env.window(annot.Point{X: 75, Y: 90})
			if !paintedNear(after, before, edge) {
				t.Errorf("top edge not painted at %v", edge)
			}
			left := env.window(annot.Point{X: 30, Y: 65})
			if !paintedNear(after, before, left) {
				t.Errorf("left edge not painted at %v", left)
			}
		})
	}
}

func TestAnnotationCreationGestures(t *testing.T) {
	t.Run("rectangle", func(t *testing.T) {
		env, created, _, _ := newAnnotTestEnv(t, 0, 0)
		env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle)})
		from, to := env.window(annot.Point{X: 40, Y: 40}), env.window(annot.Point{X: 140, Y: 110})
		env.view.Press(from, 0)
		env.view.MoveTo(to)
		env.view.Release(to)
		if len(*created) != 1 {
			t.Fatalf("created %d annotations, want 1", len(*created))
		}
		a := (*created)[0]
		if a.Type != annot.Rectangle || a.Page != 0 || a.ID != "" {
			t.Fatalf("created annotation = %+v", a)
		}
		want := annot.Rect{Left: 40, Bottom: 40, Right: 140, Top: 110}
		if len(a.Geometry.Rects) != 1 || !approximately(a.Geometry.Rects[0], want, 4) {
			t.Fatalf("rect = %+v, want %+v", a.Geometry.Rects, want)
		}
		if len(env.v.annotList) != 1 || env.v.AnnotationState().Selected == "" {
			t.Fatalf("viewer did not show and select the created annotation: %+v", env.v.AnnotationState())
		}
	})
	t.Run("line and arrow", func(t *testing.T) {
		for _, tool := range []annot.Type{annot.Line, annot.Arrow} {
			env, created, _, _ := newAnnotTestEnv(t, 0, 0)
			env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: tool, Style: annot.DefaultStyle(tool)})
			from, to := env.window(annot.Point{X: 50, Y: 60}), env.window(annot.Point{X: 170, Y: 130})
			env.view.Press(from, 0)
			env.view.MoveTo(to)
			env.view.Release(to)
			if len(*created) != 1 {
				t.Fatalf("%s: created %d annotations, want 1", tool, len(*created))
			}
			a := (*created)[0]
			if a.Type != tool || a.Geometry.Start == nil || a.Geometry.End == nil {
				t.Fatalf("%s geometry = %+v", tool, a.Geometry)
			}
			if math.Abs(a.Geometry.Start.X-50) > 4 || math.Abs(a.Geometry.Start.Y-60) > 4 ||
				math.Abs(a.Geometry.End.X-170) > 4 || math.Abs(a.Geometry.End.Y-130) > 4 {
				t.Fatalf("%s endpoints = %+v %+v", tool, a.Geometry.Start, a.Geometry.End)
			}
		}
	})
	t.Run("text note", func(t *testing.T) {
		env, created, _, _ := newAnnotTestEnv(t, 0, 0)
		env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.TextNote, Style: annot.DefaultStyle(annot.TextNote)})
		at := env.window(annot.Point{X: 180, Y: 200})
		env.view.Press(at, 0)
		env.view.Release(at)
		if len(*created) != 1 {
			t.Fatalf("created %d annotations, want 1", len(*created))
		}
		a := (*created)[0]
		if a.Type != annot.TextNote || a.Geometry.Anchor == nil {
			t.Fatalf("created = %+v", a)
		}
		if math.Abs(a.Geometry.Anchor.X-180) > 4 || math.Abs(a.Geometry.Anchor.Y-200) > 4 {
			t.Fatalf("anchor = %+v", a.Geometry.Anchor)
		}
	})
	t.Run("ink", func(t *testing.T) {
		env, created, _, _ := newAnnotTestEnv(t, 0, 0)
		env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Ink, Style: annot.DefaultStyle(annot.Ink)})
		points := []annot.Point{{X: 40, Y: 200}, {X: 60, Y: 230}, {X: 90, Y: 220}, {X: 120, Y: 250}}
		env.view.Press(env.window(points[0]), 0)
		for _, p := range points[1:] {
			env.view.MoveTo(env.window(p))
		}
		env.view.Release(env.window(points[len(points)-1]))
		if len(*created) != 1 {
			t.Fatalf("created %d annotations, want 1", len(*created))
		}
		a := (*created)[0]
		if a.Type != annot.Ink || len(a.Geometry.Paths) != 1 || len(a.Geometry.Paths[0]) < 3 {
			t.Fatalf("ink paths = %+v", a.Geometry.Paths)
		}
		first, last := a.Geometry.Paths[0][0], a.Geometry.Paths[0][len(a.Geometry.Paths[0])-1]
		if math.Abs(first.X-40) > 4 || math.Abs(first.Y-200) > 4 || math.Abs(last.X-120) > 4 || math.Abs(last.Y-250) > 5 {
			t.Fatalf("ink endpoints = %+v %+v", first, last)
		}
	})
	t.Run("highlight over text", func(t *testing.T) {
		for _, tool := range []annot.Type{annot.Highlight, annot.Underline, annot.Strikeout} {
			env, created, _, _ := newAnnotTestEnv(t, 0, 0)
			env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: tool, Style: annot.DefaultStyle(tool)})
			// Select part of the "The next line" line: the first word.
			from, to := env.window(annot.Point{X: 56, Y: 327}), env.window(annot.Point{X: 120, Y: 327})
			env.view.Press(from, 0)
			env.view.MoveTo(to)
			env.view.Release(to)
			if len(*created) != 1 {
				t.Fatalf("%s: created %d annotations, want 1", tool, len(*created))
			}
			a := (*created)[0]
			if a.Type != tool || len(a.Geometry.Rects) == 0 {
				t.Fatalf("%s geometry = %+v", tool, a.Geometry)
			}
			bounds := a.Geometry.Bounds()
			if bounds.Left < 50 || bounds.Right > 140 || bounds.Bottom < 300 || bounds.Top > 345 {
				t.Fatalf("%s rects outside the selected text line: %+v", tool, a.Geometry.Rects)
			}
			if len(a.Geometry.Rects) != 1 {
				t.Fatalf("%s expected one merged line rect, got %+v", tool, a.Geometry.Rects)
			}
			if env.v.hasSelection {
				t.Fatalf("%s left the text selection active after creating", tool)
			}
		}
	})
	t.Run("markup across lines", func(t *testing.T) {
		env, created, _, _ := newAnnotTestEnv(t, 0, 0)
		env.v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Highlight, Style: annot.DefaultStyle(annot.Highlight)})
		from, to := env.window(annot.Point{X: 56, Y: 327}), env.window(annot.Point{X: 140, Y: 240})
		env.view.Press(from, 0)
		env.view.MoveTo(to)
		env.view.Release(to)
		if len(*created) != 1 {
			t.Fatalf("created %d annotations, want 1", len(*created))
		}
		if rects := (*created)[0].Geometry.Rects; len(rects) < 2 {
			t.Fatalf("cross-line selection should produce one rect per line, got %+v", rects)
		}
	})
}

func TestAnnotationSelectMoveResizeAndDelete(t *testing.T) {
	env, _, updated, deleted := newAnnotTestEnv(t, 0, 0)
	v := env.v
	selectedCalls := []string{}
	v.options.OnAnnotationSelect = func(id string) { selectedCalls = append(selectedCalls, id) }
	rect := annot.Rect{Left: 50, Bottom: 50, Right: 150, Top: 120}
	v.SetAnnotations([]annot.Annotation{{
		ID: "r1", Page: 0, Type: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle),
		Geometry: annot.Geometry{Rects: []annot.Rect{rect}},
	}})
	v.SetAnnotationMode(AnnotationMode{Active: true})

	// Click inside selects the rectangle.
	env.view.ClickAt(env.window(annot.Point{X: 100, Y: 85}))
	if v.AnnotationState().Selected != "r1" || len(selectedCalls) != 1 || selectedCalls[0] != "r1" {
		t.Fatalf("selection = %q, calls = %v", v.AnnotationState().Selected, selectedCalls)
	}

	// Drag the body moves it by the pointer delta.
	from, to := env.window(annot.Point{X: 100, Y: 85}), env.window(annot.Point{X: 120, Y: 95})
	env.view.Press(from, 0)
	env.view.MoveTo(to)
	env.view.Release(to)
	if len(*updated) != 1 {
		t.Fatalf("move produced %d updates, want 1", len(*updated))
	}
	moved := (*updated)[0]
	wantMoved := annot.Rect{Left: 70, Bottom: 60, Right: 170, Top: 130}
	if (*updated)[0].ID != "r1" || !approximately(moved.Geometry.Rects[0], wantMoved, 4) {
		t.Fatalf("moved rect = %+v, want %+v", moved.Geometry.Rects[0], wantMoved)
	}

	// Drag the top-right handle resizes around the opposite corner.
	cur := moved.Clone()
	cur.Geometry = annot.Geometry{Rects: []annot.Rect{wantMoved}}
	v.SetAnnotations([]annot.Annotation{cur})
	handle := env.window(annot.Point{X: 170, Y: 130})
	target := env.window(annot.Point{X: 200, Y: 160})
	env.view.Press(handle, 0)
	env.view.MoveTo(target)
	env.view.Release(target)
	if len(*updated) != 2 {
		t.Fatalf("resize produced %d updates, want 2", len(*updated))
	}
	resized := (*updated)[1]
	wantResized := annot.Rect{Left: 70, Bottom: 60, Right: 200, Top: 160}
	if !approximately(resized.Geometry.Rects[0], wantResized, 5) {
		t.Fatalf("resized rect = %+v, want %+v", resized.Geometry.Rects[0], wantResized)
	}

	// Escape deselects, a second Escape asks the application to leave the mode.
	exit := 0
	v.options.OnAnnotationExit = func() { exit++ }
	env.view.Key(0, ui.KeyEscape)
	if v.AnnotationState().Selected != "" {
		t.Fatalf("Escape did not clear the selection: %+v", v.AnnotationState())
	}
	env.view.Key(0, ui.KeyEscape)
	if exit != 1 {
		t.Fatalf("second Escape called exit %d times, want 1", exit)
	}

	// Delete removes the selected annotation.
	v.SelectAnnotation("r1")
	env.view.ClickAt(env.window(annot.Point{X: 100, Y: 100}))
	env.view.Key(0, ui.KeyDelete)
	if len(*deleted) != 1 || (*deleted)[0] != "r1" {
		t.Fatalf("deleted = %v", *deleted)
	}
	if len(v.annotList) != 0 {
		t.Fatalf("annotation remains after delete: %+v", v.annotList)
	}
}

func TestAnnotationDragCancelledLeavesNoChange(t *testing.T) {
	env, created, updated, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	rect := annot.Rect{Left: 50, Bottom: 50, Right: 150, Top: 120}
	v.SetAnnotations([]annot.Annotation{{
		ID: "r1", Page: 0, Type: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle),
		Geometry: annot.Geometry{Rects: []annot.Rect{rect}},
	}})
	v.SetAnnotationMode(AnnotationMode{Active: true})
	env.view.Press(env.window(annot.Point{X: 100, Y: 85}), 0)
	env.view.MoveTo(env.window(annot.Point{X: 140, Y: 100}))
	env.view.Key(0, ui.KeyEscape)
	if v.annotGesture != nil {
		t.Fatal("Escape did not cancel the move gesture")
	}
	if len(*updated) != 0 {
		t.Fatalf("cancelled move reported %d updates", len(*updated))
	}
	// A tiny shape drag is discarded rather than creating an empty annotation.
	v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle)})
	at := env.window(annot.Point{X: 60, Y: 200})
	env.view.Press(at, 0)
	env.view.MoveTo(ui.Point{X: at.X + 1, Y: at.Y + 1})
	env.view.Release(ui.Point{X: at.X + 1, Y: at.Y + 1})
	if len(*created) != 0 {
		t.Fatalf("tiny drag created %d annotations", len(*created))
	}
}

func TestAnnotationModeOffKeepsTextSelection(t *testing.T) {
	env, created, updated, deleted := newAnnotTestEnv(t, 0, 0)
	v := env.v
	// An annotation exists, but annotation mode is off.
	rect := annot.Rect{Left: 50, Bottom: 50, Right: 150, Top: 120}
	v.SetAnnotations([]annot.Annotation{{
		ID: "r1", Page: 0, Type: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle),
		Geometry: annot.Geometry{Rects: []annot.Rect{rect}},
	}})
	from, to := env.window(annot.Point{X: 56, Y: 327}), env.window(annot.Point{X: 140, Y: 240})
	env.view.Press(from, 0)
	env.view.MoveTo(to)
	env.view.Release(to)
	if !v.hasSelection {
		t.Fatal("text selection did not work while annotation mode is off")
	}
	if len(*created) != 0 || len(*updated) != 0 || len(*deleted) != 0 {
		t.Fatalf("reading input triggered annotation callbacks: %d %d %d", len(*created), len(*updated), len(*deleted))
	}
	if v.AnnotationState().Active {
		t.Fatal("viewer entered annotation mode on its own")
	}
}

func TestAnnotationHiddenAndSelectRevealsPage(t *testing.T) {
	env, _, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	base := env.view.Image()
	v.SetAnnotations([]annot.Annotation{{
		ID: "n1", Page: 0, Type: annot.TextNote, Style: annot.DefaultStyle(annot.TextNote),
		Geometry: annot.Geometry{Anchor: &annot.Point{X: 150, Y: 150}}, Content: "note",
	}})
	env.view.Frame()
	anchor := env.window(annot.Point{X: 150, Y: 150})
	// Sample the coloured corner of the icon, clear of its white text lines.
	icon := ui.Point{X: anchor.X - 5, Y: anchor.Y - 5}
	if env.view.Image().RGBAAt(int(icon.X), int(icon.Y)) == base.RGBAAt(int(icon.X), int(icon.Y)) {
		t.Fatal("text note icon was not painted at its anchor")
	}
	if v.AnnotationState().Count != 1 {
		t.Fatalf("count = %d", v.AnnotationState().Count)
	}
	// Selecting an annotation that is not visible reveals its page; the only
	// page is already visible, so the selection simply sticks.
	if !v.SelectAnnotation("n1") || v.AnnotationState().Selected != "n1" {
		t.Fatalf("SelectAnnotation failed: %+v", v.AnnotationState())
	}
	if v.SelectAnnotation("missing") {
		t.Fatal("SelectAnnotation accepted an unknown id")
	}
	// Hiding clears the selection and stops drawing the overlay.
	v.SetAnnotationsHidden(true)
	if !v.AnnotationState().Hidden || v.AnnotationState().Selected != "" {
		t.Fatalf("hidden state = %+v", v.AnnotationState())
	}
	env.view.Frame()
	if env.view.Image().RGBAAt(int(icon.X), int(icon.Y)) != base.RGBAAt(int(icon.X), int(icon.Y)) {
		t.Fatal("hiding annotations left the overlay painted")
	}
	v.SetAnnotationsHidden(false)
	env.view.Frame()
	if env.view.Image().RGBAAt(int(icon.X), int(icon.Y)) == base.RGBAAt(int(icon.X), int(icon.Y)) {
		t.Fatal("showing annotations again did not paint the overlay")
	}
}
