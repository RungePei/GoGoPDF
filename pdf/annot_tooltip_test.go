package pdf

import (
	"testing"
	"time"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/egoist/mygo/ui"
)

// A comment stored in Annotation.Content is not painted into the page; the
// viewer shows it as a native hover tooltip anchored over the annotation,
// without taking the page's press or move input from it.
func TestAnnotationCommentHoverTooltip(t *testing.T) {
	env, _, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	const comment = "Review this conclusion"
	withComment := annot.Annotation{
		ID: "hl-comment", Page: 0, Type: annot.Highlight, Content: comment,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 50, Bottom: 300, Right: 180, Top: 325}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	}
	plain := annot.Annotation{
		ID: "hl-plain", Page: 0, Type: annot.Highlight,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 50, Bottom: 230, Right: 180, Top: 255}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	}
	v.SetAnnotations([]annot.Annotation{withComment, plain})
	env.view.Frame()

	key := pageNodeKey{v.document, 0}
	node := v.pageNodes[key]
	if node == nil || !node.tipEl.Valid() {
		t.Fatal("page node has no tooltip anchor")
	}
	winAt := func(p annot.Point) ui.Point {
		page, ok := env.view.Find("Page 1")
		if !ok {
			t.Fatal("page 1 not found")
		}
		tr, ok := v.annotView(0, page, false)
		if !ok {
			t.Fatal("page 1 transform unavailable")
		}
		x, y := annot.PDFToScreen(p, tr)
		return ui.Point{X: float32(x), Y: float32(y)}
	}
	inComment := winAt(annot.Point{X: 100, Y: 312})
	inPlain := winAt(annot.Point{X: 100, Y: 242})

	// Hovering a comment-bearing annotation shows its text after the native
	// tooltip delay, not before it.
	env.view.MoveTo(inComment)
	if !node.tipOn || node.tipText.Peek() != comment {
		t.Fatalf("tooltip state over comment = on:%v text:%q", node.tipOn, node.tipText.Peek())
	}
	if env.view.HasText(comment) {
		t.Fatalf("tooltip appeared before its delay")
	}
	env.view.Advance(700 * time.Millisecond)
	if !env.view.HasText(comment) {
		t.Fatalf("tooltip not shown after delay; texts = %q", env.view.Texts())
	}

	// Moving around inside the same annotation keeps the bubble open.
	env.view.MoveTo(winAt(annot.Point{X: 112, Y: 312}))
	if !node.tipOn || !env.view.HasText(comment) {
		t.Fatalf("tooltip closed while moving inside the same annotation")
	}

	// Moving onto an annotation without a comment hides it and shows nothing.
	env.view.MoveTo(inPlain)
	if node.tipOn || node.tipText.Peek() != "" {
		t.Fatalf("tooltip anchor stayed active over a commentless annotation")
	}
	env.view.Advance(700 * time.Millisecond)
	if env.view.HasText(comment) {
		t.Fatalf("comment tooltip still visible over a commentless annotation")
	}

	// A pointer just outside the annotation rect but inside annotationAt's
	// hit tolerance still lands on the tooltip anchor and shows the tooltip.
	env.view.MoveTo(winAt(annot.Point{X: 115, Y: 327}))
	if !node.tipOn {
		t.Fatal("pointer within hit tolerance above rect did not match annotation")
	}
	env.view.Advance(700 * time.Millisecond)
	if !env.view.HasText(comment) {
		t.Fatal("tooltip not shown when pointer is just outside the annotation rect")
	}

	// Hiding annotations removes a visible tooltip immediately.
	env.view.MoveTo(inComment)
	env.view.Advance(700 * time.Millisecond)
	if !env.view.HasText(comment) {
		t.Fatal("tooltip did not reappear after returning to the comment annotation")
	}
	v.SetAnnotationsHidden(true)
	env.view.Frame()
	if node.tipOn || env.view.HasText(comment) {
		t.Fatal("tooltip survived hiding annotations")
	}
	v.SetAnnotationsHidden(false)

	// A creation tool suppresses comment tooltips so drawing over a comment
	// is not interrupted; the select tool allows them.
	v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Highlight})
	env.view.MoveTo(inComment)
	if node.tipOn {
		t.Fatal("tooltip shown while a creation tool is active")
	}
	v.SetAnnotationMode(AnnotationMode{Active: true})

	// Pressing and dragging over the anchor still reaches the page and moves
	// the annotation (pointer input is not swallowed by the anchor).
	before := v.annotList[0].Geometry.Rects[0]
	press := winAt(annot.Point{X: 90, Y: 312})
	env.view.PressButton(press, 0, 1)
	for step := 1; step <= 4; step++ {
		env.view.MoveTo(ui.Point{X: press.X + float32(step*5), Y: press.Y})
	}
	env.view.ReleaseButton(ui.Point{X: press.X + 20, Y: press.Y}, 0)
	if v.annotGesture != nil {
		t.Fatal("annotation gesture stuck after release")
	}
	after := v.annotList[0].Geometry.Rects[0]
	if after.Left <= before.Left+2 {
		t.Fatalf("dragging over tooltip anchor did not move annotation: left %v -> %v", before.Left, after.Left)
	}
}

// Text selection in reading mode still starts over an annotation whose
// comment tooltip anchor is present under the pointer.
func TestAnnotationTooltipDoesNotBlockTextSelection(t *testing.T) {
	env, _, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	v.SetAnnotations([]annot.Annotation{{
		ID: "hl-comment", Page: 0, Type: annot.Highlight, Content: "Keep selection working",
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 45, Bottom: 308, Right: 220, Top: 342}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	}})
	env.view.Frame()

	data := v.metadata[0].data
	if data == nil || len(data.Chars) < 5 {
		t.Fatal("page text geometry unavailable")
	}
	page, ok := env.view.Find("Page 1")
	if !ok {
		t.Fatal("page 1 not found")
	}
	charCenter := func(i int) ui.Point {
		c := data.Chars[i]
		return ui.Point{X: page.X + float32(c.X+c.W/2)*page.W, Y: page.Y + float32(c.Y+c.H/2)*page.H}
	}
	from, to := charCenter(0), charCenter(6)
	env.view.MoveTo(from)
	env.view.Frame()
	if node := v.pageNodes[pageNodeKey{v.document, 0}]; node == nil || !node.tipOn {
		t.Fatal("precondition: tooltip anchor is not under the pointer")
	}
	env.view.PressButton(from, 0, 1)
	mid := ui.Point{X: (from.X + to.X) / 2, Y: from.Y}
	env.view.MoveTo(mid)
	env.view.MoveTo(to)
	env.view.ReleaseButton(to, 0)
	if !v.hasSelection {
		t.Fatal("reading-mode text selection did not start over tooltip anchor")
	}
}
