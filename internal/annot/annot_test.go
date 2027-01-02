package annot

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestColorParseAndHex(t *testing.T) {
	c, err := ParseColor("#FFD60A")
	if err != nil || c != Palette[0] {
		t.Fatalf("ParseColor(#FFD60A) = %+v, %v", c, err)
	}
	if got := c.Hex(); got != "#ffd60a" {
		t.Fatalf("Hex = %q", got)
	}
	c, err = ParseColor("#abc")
	if err != nil || c != (Color{R: 0xaa, G: 0xbb, B: 0xcc}) {
		t.Fatalf("ParseColor(#abc) = %+v, %v", c, err)
	}
	c, err = ParseColor("22c55e")
	if err != nil || c != Palette[1] {
		t.Fatalf("ParseColor(22c55e) = %+v, %v", c, err)
	}
	for _, bad := range []string{"", "#12", "#12345", "#gggggg", "red"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) succeeded, want error", bad)
		}
	}
}

func TestDefaultStyles(t *testing.T) {
	if s := DefaultStyle(Highlight); s.Opacity <= 0 || s.Opacity >= 1 || s.Color != Palette[0] {
		t.Fatalf("highlight default style = %+v", s)
	}
	if s := DefaultStyle(Underline); s.Width <= 0 || s.Opacity != 1 {
		t.Fatalf("underline default style = %+v", s)
	}
	for _, typ := range AllTypes {
		if !typ.Valid() {
			t.Errorf("%q invalid", typ)
		}
		s := DefaultStyle(typ)
		if s.Width < 0 || s.Opacity < 0 || s.Opacity > 1 {
			t.Errorf("%s default style out of range: %+v", typ, s)
		}
		a := Annotation{ID: "a", Page: 0, Type: typ, Style: s}
		switch {
		case typ.IsMarkup():
			a.Geometry.Rects = []Rect{{Left: 10, Bottom: 10, Right: 50, Top: 22}}
		case typ == Rectangle || typ == Ellipse:
			a.Geometry.Rects = []Rect{{Left: 10, Bottom: 10, Right: 50, Top: 40}}
		case typ == Line || typ == Arrow:
			a.Geometry.Start = &Point{X: 10, Y: 10}
			a.Geometry.End = &Point{X: 50, Y: 40}
		case typ == Ink:
			a.Geometry.Paths = [][]Point{{{X: 10, Y: 10}, {X: 20, Y: 22}, {X: 30, Y: 15}}}
		case typ == TextNote:
			a.Geometry.Anchor = &Point{X: 35, Y: 500}
		}
		if err := a.Validate(); err != nil {
			t.Errorf("%s default annotation invalid: %v", typ, err)
		}
	}
}

func TestValidateRejectsMalformed(t *testing.T) {
	base := func() Annotation {
		return Annotation{ID: "a", Page: 0, Type: Rectangle, Style: DefaultStyle(Rectangle),
			Geometry: Geometry{Rects: []Rect{{Left: 0, Bottom: 0, Right: 10, Top: 10}}}}
	}
	cases := []struct {
		name string
		edit func(*Annotation)
	}{
		{"empty id", func(a *Annotation) { a.ID = " " }},
		{"negative page", func(a *Annotation) { a.Page = -1 }},
		{"unknown type", func(a *Annotation) { a.Type = "stamp" }},
		{"markup without rects", func(a *Annotation) { a.Type = Highlight; a.Geometry = Geometry{} }},
		{"markup empty rect", func(a *Annotation) {
			a.Type = Underline
			a.Geometry = Geometry{Rects: []Rect{{Left: 5, Bottom: 0, Right: 5, Top: 10}}}
		}},
		{"rect with two rects", func(a *Annotation) {
			a.Geometry.Rects = append(a.Geometry.Rects, Rect{Left: 1, Bottom: 1, Right: 2, Top: 2})
		}},
		{"rect empty", func(a *Annotation) { a.Geometry.Rects = []Rect{{}} }},
		{"line missing end", func(a *Annotation) {
			a.Type = Line
			a.Geometry = Geometry{Start: &Point{X: 1, Y: 1}}
		}},
		{"arrow missing start", func(a *Annotation) {
			a.Type = Arrow
			a.Geometry = Geometry{End: &Point{X: 1, Y: 1}}
		}},
		{"ink single point", func(a *Annotation) {
			a.Type = Ink
			a.Geometry = Geometry{Paths: [][]Point{{{X: 1, Y: 1}}}}
		}},
		{"text note without anchor", func(a *Annotation) {
			a.Type = TextNote
			a.Geometry = Geometry{}
		}},
		{"opacity above one", func(a *Annotation) { a.Style.Opacity = 1.2 }},
		{"opacity negative", func(a *Annotation) { a.Style.Opacity = -0.1 }},
		{"negative width", func(a *Annotation) { a.Style.Width = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := base()
			tc.edit(&a)
			if err := a.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Validate() = %v, want ErrInvalid", err)
			}
		})
	}
	// Reversed rects are accepted for shapes because Normalized orders them.
	a := base()
	a.Geometry.Rects = []Rect{{Left: 10, Bottom: 10, Right: 0, Top: 0}}
	if err := a.Validate(); err != nil {
		t.Fatalf("reversed rect rejected: %v", err)
	}
}

func TestGeometryBoundsTranslateAndTransform(t *testing.T) {
	g := Geometry{
		Rects: []Rect{{Left: 10, Bottom: 20, Right: 50, Top: 30}, {Left: 10, Bottom: 40, Right: 70, Top: 50}},
	}
	b := g.Bounds()
	want := Rect{Left: 10, Bottom: 20, Right: 70, Top: 50}
	if b != want {
		t.Fatalf("Bounds = %+v, want %+v", b, want)
	}
	moved := g.Translate(5, -3)
	if moved.Bounds() != (Rect{Left: 15, Bottom: 17, Right: 75, Top: 47}) {
		t.Fatalf("Translate bounds = %+v", moved.Bounds())
	}
	if g.Bounds() != want {
		t.Fatalf("Translate mutated receiver: %+v", g.Bounds())
	}
	// Scale by 2x horizontally and vertically around the target box.
	resized := g.TransformToBounds(Rect{Left: 0, Bottom: 0, Right: 120, Top: 60})
	if resized.Bounds() != (Rect{Left: 0, Bottom: 0, Right: 120, Top: 60}) {
		t.Fatalf("TransformToBounds = %+v", resized.Bounds())
	}
	// The gap between the two text lines is preserved proportionally.
	if r := resized.Rects[0]; !near(r.Left, 0, 1e-9) || !near(r.Right, 80, 1e-9) || !near(r.Bottom, 0, 1e-9) || !near(r.Top, 20, 1e-9) {
		t.Fatalf("first resized rect = %+v", r)
	}

	line := Geometry{Start: &Point{X: 10, Y: 10}, End: &Point{X: 30, Y: 20}}
	if got := line.Bounds(); got != (Rect{Left: 10, Bottom: 10, Right: 30, Top: 20}) {
		t.Fatalf("line bounds = %+v", got)
	}
	if got := line.Translate(-10, -10); *got.Start != (Point{0, 0}) || *got.End != (Point{20, 10}) {
		t.Fatalf("translated line = %+v", got)
	}
	ink := Geometry{Paths: [][]Point{{{X: 0, Y: 0}, {X: 10, Y: 5}}, {{X: 20, Y: 30}, {X: 25, Y: 35}}}}
	if got := ink.Bounds(); got != (Rect{Left: 0, Bottom: 0, Right: 25, Top: 35}) {
		t.Fatalf("ink bounds = %+v", got)
	}
}

func TestHitTesting(t *testing.T) {
	rect := Annotation{ID: "r", Type: Rectangle, Style: DefaultStyle(Rectangle),
		Geometry: Geometry{Rects: []Rect{{Left: 10, Bottom: 10, Right: 50, Top: 30}}}}
	if !rect.Hit(Point{30, 20}, 0) || rect.Hit(Point{60, 20}, 0) || !rect.Hit(Point{52, 20}, 3) {
		t.Fatal("rect hit testing failed")
	}
	line := Annotation{ID: "l", Type: Line, Style: Style{Width: 2},
		Geometry: Geometry{Start: &Point{X: 0, Y: 0}, End: &Point{X: 100, Y: 100}}}
	if !line.Hit(Point{50, 51}, 0) || line.Hit(Point{50, 60}, 0) || !line.Hit(Point{50, 60}, 10) {
		t.Fatal("line hit testing failed")
	}
	ink := Annotation{ID: "i", Type: Ink, Style: Style{Width: 1},
		Geometry: Geometry{Paths: [][]Point{{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}}}}}
	if !ink.Hit(Point{5, 0.5}, 0) || !ink.Hit(Point{10, 8}, 0.6) || ink.Hit(Point{0, 10}, 0.5) {
		t.Fatal("ink hit testing failed")
	}
	note := Annotation{ID: "n", Type: TextNote, Style: DefaultStyle(TextNote),
		Geometry: Geometry{Anchor: &Point{X: 100, Y: 100}}}
	if !note.Hit(Point{103, 98}, 1) || !note.Hit(Point{112, 100}, 1) || note.Hit(Point{120, 100}, 1) {
		t.Fatal("text note hit testing failed")
	}
}

func TestCoordinateRoundTrip(t *testing.T) {
	geoms := []PageGeometry{
		{MinX: 0, MinY: 0, MaxX: 419.5, MaxY: 595.3, Rotation: 0},
		{MinX: 0, MinY: 0, MaxX: 419.5, MaxY: 595.3, Rotation: 1},
		{MinX: 0, MinY: 0, MaxX: 419.5, MaxY: 595.3, Rotation: 2},
		{MinX: 0, MinY: 0, MaxX: 419.5, MaxY: 595.3, Rotation: 3},
		// Crop box offset from the media box origin.
		{MinX: 36, MinY: 72, MaxX: 500, MaxY: 720, Rotation: 1},
		{MinX: -20, MinY: 10, MaxX: 300, MaxY: 400, Rotation: 3},
	}
	for _, g := range geoms {
		for _, p := range []Point{{g.MinX, g.MinY}, {g.MaxX, g.MaxY}, {g.MinX + 10, g.MinY + 10}, {120.5, 333.25}} {
			u, v := PDFToPage(p, g)
			if u < -1e-9 || u > 1+1e-9 || v < -1e-9 || v > 1+1e-9 {
				t.Fatalf("PDFToPage(%+v, %+v) = %v,%v outside page", p, g, u, v)
			}
			back := PageToPDF(u, v, g)
			if !near(back.X, p.X, 1e-9) || !near(back.Y, p.Y, 1e-9) {
				t.Fatalf("round trip %+v under %+v = %+v", p, g, back)
			}
		}
		// Points outside the crop box still round trip, possibly outside 0..1.
		outside := Point{0, 0}
		u, v := PDFToPage(outside, g)
		if back := PageToPDF(u, v, g); !near(back.X, outside.X, 1e-9) || !near(back.Y, outside.Y, 1e-9) {
			t.Fatalf("outside round trip %+v under %+v = %+v", outside, g, back)
		}
	}
	// Corner orientation checks for a plain page.
	plain := PageGeometry{MinX: 0, MinY: 0, MaxX: 100, MaxY: 200}
	if u, v := PDFToPage(Point{0, 0}, plain); u != 0 || v != 1 {
		t.Fatalf("bottom-left maps to %v,%v", u, v)
	}
	if u, v := PDFToPage(Point{100, 200}, plain); u != 1 || v != 0 {
		t.Fatalf("top-right maps to %v,%v", u, v)
	}
	// 90 degrees clockwise: the original top-left corner becomes top-right.
	rot := PageGeometry{MinX: 0, MinY: 0, MaxX: 100, MaxY: 200, Rotation: 1}
	if u, v := PDFToPage(Point{0, 200}, rot); !near(u, 1, 1e-9) || !near(v, 0, 1e-9) {
		t.Fatalf("rot90 top-left maps to %v,%v", u, v)
	}
	if w, h := rot.DisplaySize(); w != 200 || h != 100 {
		t.Fatalf("DisplaySize = %v,%v", w, h)
	}
}

func TestViewTransformRoundTrip(t *testing.T) {
	page := PageGeometry{MinX: 10, MinY: 20, MaxX: 430, MaxY: 620, Rotation: 1}
	for _, viewRot := range []int{0, 1, 2, 3} {
		tr := ViewTransform{Page: page, Rotation: viewRot, Rect: ViewRect{X: 40, Y: 80, W: 300, H: 200}}
		for _, p := range []Point{{50, 60}, {400, 600}, {123.4, 456.7}} {
			x, y := PDFToScreen(p, tr)
			back := ScreenToPDF(x, y, tr)
			if !near(back.X, p.X, 1e-6) || !near(back.Y, p.Y, 1e-6) {
				t.Fatalf("screen round trip rot %d: %+v -> %v,%v -> %+v", viewRot, p, x, y, back)
			}
		}
		r := Rect{Left: 50, Bottom: 60, Right: 150, Top: 160}
		sr := RectToScreen(r, tr)
		if sr.W <= 0 || sr.H <= 0 {
			t.Fatalf("RectToScreen = %+v", sr)
		}
		// The screen rect must contain both corners of the PDF rect.
		a := ScreenToPDF(sr.X, sr.Y, tr)
		b := ScreenToPDF(sr.X+sr.W, sr.Y+sr.H, tr)
		if !near(a.X, r.Left, 1e-6) && !near(a.X, r.Right, 1e-6) {
			t.Fatalf("screen rect corner x = %v", a.X)
		}
		if !near(b.Y, r.Top, 1e-6) && !near(b.Y, r.Bottom, 1e-6) {
			t.Fatalf("screen rect corner y = %v", b.Y)
		}
		// The page is 420x600 pt and rotated 90 degrees intrinsically, so its
		// displayed height is 420 pt across 200 content pixels.
		ppp := PointsPerPixel(tr)
		if !near(ppp, 420.0/200.0, 1e-9) {
			t.Fatalf("PointsPerPixel = %v", ppp)
		}
	}
	if got := PointsPerPixel(ViewTransform{Rect: ViewRect{W: 0, H: 0}}); got != 1 {
		t.Fatalf("degenerate PointsPerPixel = %v", got)
	}
}

func TestHistoryMergeUndoRedoAndLimit(t *testing.T) {
	h := NewHistory(nil)
	if h.CanUndo() || h.CanRedo() {
		t.Fatal("new history has steps")
	}
	if _, ok := h.Undo(); ok {
		t.Fatal("Undo on empty history succeeded")
	}
	s1 := []Annotation{{ID: "a"}}
	s2 := []Annotation{{ID: "a"}, {ID: "b"}}
	h.Record(s1, "move:a")
	h.Record(s2, "move:a") // merges into the same step
	if cur := h.Current(); len(cur) != 2 {
		t.Fatalf("merged current = %+v", cur)
	}
	h.BreakMerge()
	s3 := []Annotation{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	h.Record(s3, "move:a") // new step after BreakMerge
	if cur, ok := h.Undo(); !ok || len(cur) != 2 {
		t.Fatalf("after Undo = %+v %v", cur, ok)
	}
	if cur, ok := h.Undo(); !ok || len(cur) != 0 {
		t.Fatalf("second Undo = %+v %v", cur, ok)
	}
	if h.CanUndo() {
		t.Fatal("history can undo past initial state")
	}
	if cur, ok := h.Redo(); !ok || len(cur) != 2 {
		t.Fatalf("Redo = %+v %v", cur, ok)
	}
	// Recording drops the redo branch.
	h.Record([]Annotation{{ID: "x"}}, "")
	if h.CanRedo() {
		t.Fatal("Record did not drop redo states")
	}
	// Copies returned and stored are independent.
	s := h.Current()
	s[0].ID = "mutated"
	if h.Current()[0].ID != "x" {
		t.Fatal("History aliases caller slice")
	}
	// Limit keeps the newest states.
	h2 := &History{limit: 3}
	h2.Reset(nil)
	for i := 0; i < 5; i++ {
		h2.Record([]Annotation{{ID: string(rune('a' + i))}}, "")
	}
	steps := 0
	for h2.CanUndo() {
		h2.Undo()
		steps++
	}
	if steps != 3 {
		t.Fatalf("history kept %d undo steps, want 3", steps)
	}
	if got := h2.Current(); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("oldest kept state = %+v, want b", got)
	}
	// Reset clears everything.
	h2.Reset([]Annotation{{ID: "z"}})
	if h2.CanUndo() || h2.CanRedo() || h2.Current()[0].ID != "z" {
		t.Fatal("Reset failed")
	}
}

func TestDocumentOperationsAndUndo(t *testing.T) {
	d := NewDocument(nil)
	clock := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	d.now = func() time.Time { clock = clock.Add(time.Second); return clock }

	rect := Annotation{Page: 0, Type: Rectangle, Style: DefaultStyle(Rectangle),
		Geometry: Geometry{Rects: []Rect{{Left: 10, Bottom: 10, Right: 50, Top: 40}}}}
	added, err := d.Add(rect)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if added.ID == "" || added.CreatedAt.IsZero() || added.UpdatedAt.IsZero() {
		t.Fatalf("Add did not stamp annotation: %+v", added)
	}
	if !d.Dirty() || d.Count() != 1 || !d.CanUndo() {
		t.Fatal("Add did not record state")
	}
	if _, err := d.Add(added); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate Add = %v, want ErrInvalid", err)
	}
	// Invalid annotation is rejected without recording.
	bad := rect
	bad.Type = "bogus"
	if _, err := d.Add(bad); err == nil || d.Count() != 1 {
		t.Fatal("invalid Add accepted")
	}

	// Continuous drag merges into one undo step.
	d.Translate(added.ID, 1, 0, "move:"+added.ID)
	d.Translate(added.ID, 1, 0, "move:"+added.ID)
	d.Translate(added.ID, 1, 0, "move:"+added.ID)
	d.BreakMerge()
	got, _ := d.Get(added.ID)
	if got.Geometry.Rects[0].Left != 13 {
		t.Fatalf("translated rect = %+v", got.Geometry.Rects[0])
	}
	// Resize and style and content each add a step.
	if _, ok := d.Transform(added.ID, Rect{Left: 0, Bottom: 0, Right: 100, Top: 80}, "resize:"+added.ID); !ok {
		t.Fatal("Transform failed")
	}
	d.BreakMerge()
	if _, ok := d.SetStyle(added.ID, Style{Color: Palette[2], Opacity: 1, Width: 3}, "style:"+added.ID); !ok {
		t.Fatal("SetStyle failed")
	}
	d.BreakMerge()
	if _, ok := d.SetContent(added.ID, "note"); !ok {
		t.Fatal("SetContent failed")
	}
	if _, ok := d.SetStyle(added.ID, Style{Opacity: 5}, ""); ok {
		t.Fatal("invalid style accepted")
	}

	// Undo all the way back to the empty state, then redo.
	steps := 0
	for d.Undo() {
		steps++
	}
	if steps != 5 {
		t.Fatalf("undo steps = %d, want 5 (add, drag, resize, style, content)", steps)
	}
	if d.Count() != 0 {
		t.Fatalf("undo to empty left %d annotations", d.Count())
	}
	for d.Redo() {
	}
	if d.Count() != 1 {
		t.Fatal("redo did not restore annotation")
	}
	final, _ := d.Get(added.ID)
	if final.Content != "note" || final.Style.Width != 3 || final.Geometry.Bounds() != (Rect{Left: 0, Bottom: 0, Right: 100, Top: 80}) {
		t.Fatalf("redo final = %+v", final)
	}

	if !d.Delete(added.ID) || d.Count() != 0 || d.Delete(added.ID) {
		t.Fatal("Delete failed")
	}
	if !d.Undo() || d.Count() != 1 {
		t.Fatal("Undo delete failed")
	}

	// Dirty flag clears on save, sets again on edit.
	d.MarkSaved()
	if d.Dirty() {
		t.Fatal("MarkSaved did not clear dirty")
	}
	d.Translate(added.ID, 1, 1, "")
	if !d.Dirty() {
		t.Fatal("edit did not set dirty")
	}

	// Update keeps creation time and validates.
	cur, _ := d.Get(added.ID)
	cur.Content = "edited"
	cur.CreatedAt = time.Time{}
	if err := d.Update(cur); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, _ = d.Get(added.ID)
	if got.Content != "edited" || !got.CreatedAt.Equal(added.CreatedAt) {
		t.Fatalf("Update result = %+v", got)
	}
	if err := d.Update(Annotation{ID: "missing", Type: Rectangle}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update missing = %v", err)
	}

	// Page filter and snapshots are independent copies.
	if n := len(d.Page(0)); n != 1 {
		t.Fatalf("Page(0) = %d", n)
	}
	if n := len(d.Page(1)); n != 0 {
		t.Fatalf("Page(1) = %d", n)
	}
	snap := d.File(DocumentRef{Fingerprint: "sha256:x", Pages: 3})
	snap.Annotations[0].Content = "changed"
	if again, _ := d.Get(added.ID); again.Content != "edited" {
		t.Fatal("File snapshot aliases document state")
	}

	// Replace resets history and dirty state.
	d.Replace([]Annotation{added})
	if d.Dirty() || d.CanUndo() || d.Count() != 1 {
		t.Fatal("Replace did not reset session")
	}
}

func TestDocumentClearIsOneUndoStep(t *testing.T) {
	d := NewDocument(nil)
	if d.Clear() {
		t.Fatal("Clear on an empty document reported removals")
	}
	if d.Dirty() || d.CanUndo() || d.Count() != 0 {
		t.Fatalf("Clear on an empty document changed state: dirty=%v canUndo=%v count=%d", d.Dirty(), d.CanUndo(), d.Count())
	}

	a, err := d.Add(Annotation{
		Page: 0, Type: Rectangle, Style: DefaultStyle(Rectangle),
		Geometry: Geometry{Rects: []Rect{{Left: 10, Bottom: 10, Right: 50, Top: 40}}},
	})
	if err != nil {
		t.Fatalf("Add rectangle: %v", err)
	}
	if _, err := d.Add(Annotation{
		Page: 1, Type: Highlight, Style: DefaultStyle(Highlight), Content: "keep me",
		Geometry: Geometry{Rects: []Rect{{Left: 20, Bottom: 100, Right: 90, Top: 116}}},
	}); err != nil {
		t.Fatalf("Add highlight: %v", err)
	}
	d.MarkSaved()

	if !d.Clear() {
		t.Fatal("Clear on a non-empty document reported no removal")
	}
	if d.Count() != 0 || len(d.List()) != 0 || !d.Dirty() || !d.CanUndo() {
		t.Fatalf("after Clear: count=%d list=%v dirty=%v canUndo=%v", d.Count(), d.List(), d.Dirty(), d.CanUndo())
	}
	// A second Clear adds no extra undo step, so one Undo restores both items.
	if d.Clear() {
		t.Fatal("second Clear on an empty document reported removals")
	}
	if !d.Undo() {
		t.Fatal("Undo after Clear failed")
	}
	if d.Count() != 2 {
		t.Fatalf("Undo after Clear restored %d annotations, want 2", d.Count())
	}
	if _, ok := d.Get(a.ID); !ok {
		t.Fatal("Undo after Clear did not restore the first annotation")
	}
	if !d.Redo() || d.Count() != 0 {
		t.Fatalf("Redo after Clear: count=%d want 0", d.Count())
	}
}

func TestStoreRoundTripAtomicAndErrors(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "example.pdf")
	pdfData := []byte("%PDF-1.7 example")
	if err := os.WriteFile(pdfPath, pdfData, 0o644); err != nil {
		t.Fatal(err)
	}
	fp, err := FingerprintFile(pdfPath)
	if err != nil {
		t.Fatal(err)
	}
	if fp != FingerprintBytes(pdfData) || !strings.HasPrefix(fp, "sha256:") {
		t.Fatalf("fingerprint = %q", fp)
	}

	now := time.Now().UTC().Truncate(time.Second)
	list := []Annotation{
		{ID: "a-1", Page: 0, Type: Highlight, Style: DefaultStyle(Highlight),
			Geometry: Geometry{Rects: []Rect{{Left: 10, Bottom: 500, Right: 120, Top: 514}}}, Content: "hello", CreatedAt: now, UpdatedAt: now},
		{ID: "a-2", Page: 2, Type: Arrow, Style: DefaultStyle(Arrow),
			Geometry: Geometry{Start: &Point{X: 5, Y: 5}, End: &Point{X: 50, Y: 60}}, CreatedAt: now, UpdatedAt: now},
		{ID: "a-3", Page: 1, Type: Ink, Style: DefaultStyle(Ink),
			Geometry: Geometry{Paths: [][]Point{{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 9, Y: 8}}}}, CreatedAt: now, UpdatedAt: now},
		{ID: "a-4", Page: 0, Type: TextNote, Style: DefaultStyle(TextNote),
			Geometry: Geometry{Anchor: &Point{X: 300, Y: 400}}, Content: "note", CreatedAt: now, UpdatedAt: now},
	}
	f := &File{Document: DocumentRef{Fingerprint: fp, Name: "example.pdf", Pages: 3, Size: int64(len(pdfData))}, Annotations: list}
	if err := Save(pdfPath, f); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if f.Version != 0 {
		t.Fatal("Save mutated the caller's file record")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory contains %d entries, want pdf + companion only", len(entries))
	}
	raw, err := os.ReadFile(CompanionPath(pdfPath))
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "document", "annotations", "savedAt"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("companion JSON missing %q", key)
		}
	}
	if version, _ := decoded["version"].(float64); int(version) != StoreVersion {
		t.Errorf("version = %v", decoded["version"])
	}

	loaded, err := Load(pdfPath, fp)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.Annotations) != len(list) {
		t.Fatalf("loaded %d annotations, want %d", len(loaded.Annotations), len(list))
	}
	for i := range list {
		if loaded.Annotations[i].ID != list[i].ID || loaded.Annotations[i].Type != list[i].Type ||
			loaded.Annotations[i].Content != list[i].Content ||
			!near(loaded.Annotations[i].Geometry.Bounds().Left, list[i].Geometry.Bounds().Left, 1e-9) {
			t.Errorf("annotation %d mismatch: %+v vs %+v", i, loaded.Annotations[i], list[i])
		}
	}
	// Full geometry survives the round trip (paths and endpoints).
	if got := loaded.Annotations[1].Geometry; got.Start == nil || got.End == nil || *got.End != (Point{50, 60}) {
		t.Errorf("arrow geometry = %+v", got)
	}
	if got := loaded.Annotations[2].Geometry.Paths; len(got) != 1 || len(got[0]) != 3 || got[0][2] != (Point{9, 8}) {
		t.Errorf("ink geometry = %+v", got)
	}

	// Fingerprint mismatch returns the file so the caller can offer to keep it.
	other, err := Load(pdfPath, "sha256:other")
	if !errors.Is(err, ErrFingerprint) || other == nil || len(other.Annotations) != len(list) {
		t.Fatalf("Load mismatch = %v, file %+v", err, other)
	}
	// Loading a missing companion reports the OS error.
	if _, err := Load(filepath.Join(dir, "missing.pdf"), fp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load missing = %v", err)
	}
	// Explicit-path load (after moving the PDF, the companion is still at its old path).
	copied := filepath.Join(dir, "renamed.pdf")
	if err := os.WriteFile(copied, pdfData, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(copied, fp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("renamed PDF should not see the old companion: %v", err)
	}
	if got, err := LoadFrom(CompanionPath(pdfPath), fp); err != nil || len(got.Annotations) != len(list) {
		t.Fatalf("LoadFrom = %+v, %v", got, err)
	}
}

func TestStoreCorruptAndVersionHandling(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp, _ := FingerprintFile(pdfPath)
	companion := CompanionPath(pdfPath)
	valid := []Annotation{{ID: "a-1", Page: 0, Type: Rectangle, Style: DefaultStyle(Rectangle),
		Geometry: Geometry{Rects: []Rect{{Left: 1, Bottom: 1, Right: 5, Top: 5}}}}}

	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(companion, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	good, err := json.Marshal(File{Version: StoreVersion, Document: DocumentRef{Fingerprint: fp}, Annotations: valid})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		content string
		want    error
	}{
		{"malformed JSON", "{not json", ErrCorrupt},
		{"empty file", "", ErrCorrupt},
		{"missing version", `{"document":{"fingerprint":"` + fp + `"},"annotations":[]}`, ErrCorrupt},
		{"future version", `{"version":99,"document":{"fingerprint":"` + fp + `"},"annotations":[]}`, ErrUnsupportedVersion},
		{"missing fingerprint", `{"version":1,"document":{},"annotations":[]}`, ErrCorrupt},
		{"invalid annotation", `{"version":1,"document":{"fingerprint":"` + fp + `"},"annotations":[{"id":"x","page":0,"type":"ellipse","geometry":{}}]}`, ErrCorrupt},
		{"duplicate ids", `{"version":1,"document":{"fingerprint":"` + fp + `"},"annotations":[{"id":"x","page":0,"type":"rectangle","geometry":{"rects":[{"left":0,"bottom":0,"right":2,"top":2}]}},{"id":"x","page":1,"type":"rectangle","geometry":{"rects":[{"left":0,"bottom":0,"right":2,"top":2}]}}]}`, ErrCorrupt},
		{"unknown type", `{"version":1,"document":{"fingerprint":"` + fp + `"},"annotations":[{"id":"x","page":0,"type":"stamp","geometry":{}}]}`, ErrCorrupt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			write(tc.content)
			_, err := Load(pdfPath, fp)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Load = %v, want %v", err, tc.want)
			}
		})
	}

	// Save refuses invalid annotations and leaves the previous file intact.
	write(string(good))
	badList := &File{Document: DocumentRef{Fingerprint: fp}, Annotations: []Annotation{{ID: "bad", Page: -1, Type: Rectangle}}}
	if err := Save(pdfPath, badList); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Save invalid = %v, want ErrInvalid", err)
	}
	if got, err := Read(companion); err != nil || len(got.Annotations) != 1 {
		t.Fatalf("previous companion damaged by refused save: %+v, %v", got, err)
	}
	// Empty annotation list is valid and saved as an empty array.
	if err := Save(pdfPath, &File{Document: DocumentRef{Fingerprint: fp}}); err != nil {
		t.Fatalf("Save empty: %v", err)
	}
	raw, _ := os.ReadFile(companion)
	if !strings.Contains(string(raw), `"annotations": []`) {
		t.Fatalf("empty list not saved as []: %s", raw)
	}
	if got, err := Load(pdfPath, fp); err != nil || len(got.Annotations) != 0 {
		t.Fatalf("Load empty = %+v, %v", got, err)
	}
}

func TestFindByFingerprintRecoversRenamedPDF(t *testing.T) {
	dir := t.TempDir()
	oldPDF := filepath.Join(dir, "old-name.pdf")
	data := []byte("%PDF-1.7 moved document")
	if err := os.WriteFile(oldPDF, data, 0o644); err != nil {
		t.Fatal(err)
	}
	fp := FingerprintBytes(data)
	f := &File{Document: DocumentRef{Fingerprint: fp},
		Annotations: []Annotation{{ID: "a-1", Page: 0, Type: Rectangle, Style: DefaultStyle(Rectangle),
			Geometry: Geometry{Rects: []Rect{{Left: 1, Bottom: 1, Right: 5, Top: 5}}}}}}
	if err := Save(oldPDF, f); err != nil {
		t.Fatal(err)
	}
	companion := CompanionPath(oldPDF)
	// The PDF is renamed inside the same directory; the companion keeps the
	// old name and becomes an orphan.
	renamed := filepath.Join(dir, "new-name.pdf")
	if err := os.Rename(oldPDF, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(renamed, fp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("renamed PDF should not have a companion yet: %v", err)
	}
	got, err := FindByFingerprint(dir, fp)
	if err != nil || got != companion {
		t.Fatalf("FindByFingerprint = %q, %v; want %q", got, err, companion)
	}
	loaded, err := LoadFrom(got, fp)
	if err != nil || len(loaded.Annotations) != 1 {
		t.Fatalf("LoadFrom orphan = %+v, %v", loaded, err)
	}
	// A second PDF with different content does not match the fingerprint.
	other := filepath.Join(dir, "other.pdf")
	if err := os.WriteFile(other, []byte("%PDF other"), 0o644); err != nil {
		t.Fatal(err)
	}
	otherFP, _ := FingerprintFile(other)
	if _, err := FindByFingerprint(dir, otherFP); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FindByFingerprint unknown = %v, want ErrNotFound", err)
	}
	// Corrupt companions are ignored while searching.
	if err := os.WriteFile(filepath.Join(dir, "aaa.pdf.GoGoPDF.json"), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := FindByFingerprint(dir, fp); err != nil || got != companion {
		t.Fatalf("FindByFingerprint with corrupt neighbour = %q, %v", got, err)
	}
	if _, err := FindByFingerprint(dir, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FindByFingerprint empty fingerprint = %v", err)
	}
}

func TestNewIDUnique(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		id := NewID()
		if !strings.HasPrefix(id, "a-") || len(id) != 26 {
			t.Fatalf("NewID = %q", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}
