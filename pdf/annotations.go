package pdf

import (
	"math"
	"strings"

	"github.com/RungePei/GoGoPDF/internal/annot"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AnnotationMode configures how the viewer displays and edits annotations.
// When Active is false the viewer keeps its read-only reading input: drags
// select text and clicks open links. When Active is true pointer input on a
// page edits annotations instead, and the page's text is not selectable for
// copying until the mode is left.
type AnnotationMode struct {
	Active bool
	// Tool is the annotation creation tool. The zero value selects, moves and
	// resizes existing annotations.
	Tool annot.Type
	// Style is applied to newly created annotations.
	Style annot.Style
}

// AnnotationState describes the annotation interaction state of a viewer.
type AnnotationState struct {
	Active   bool
	Tool     annot.Type
	Style    annot.Style
	Selected string
	Hovered  string
	Hidden   bool
	Count    int
}

// SetAnnotations replaces the annotation overlay drawn over the pages. The
// viewer keeps deep copies and never modifies the caller's list; the
// application owns the annotations and calls SetAnnotations again after every
// change. It is safe to call on every change, including on each keystroke.
func (v *Viewer) SetAnnotations(list []annot.Annotation) {
	if v.closed {
		return
	}
	copied := make([]annot.Annotation, len(list))
	for i, a := range list {
		copied[i] = a.Clone()
	}
	v.annotList = copied
	// Drop cached baselines of annotations that are gone; entries of changed
	// annotations stay but no longer match their rects, so they re-request.
	for id := range v.annotMetrics {
		if !v.hasAnnotation(id) {
			delete(v.annotMetrics, id)
		}
	}
	if v.annotSelected != "" && !v.hasAnnotation(v.annotSelected) {
		v.annotSelected = ""
	}
	if v.annotGesture != nil && v.annotGesture.preview.ID != "" && !v.hasAnnotation(v.annotGesture.preview.ID) {
		v.annotGesture = nil
	}
	v.clearAnnotationTooltips()
	v.annotRev++
	v.requestMarkupMetrics()
	v.redraw()
}

// SetPageGeometries supplies the coordinate frame of the pages (visible box
// and intrinsic rotation), computed by the application. Annotations of a page
// without geometry are neither drawn nor editable.
func (v *Viewer) SetPageGeometries(geoms map[int]annot.PageGeometry) {
	if v.closed {
		return
	}
	if len(geoms) == 0 {
		v.annotGeom = nil
	} else {
		v.annotGeom = make(map[int]annot.PageGeometry, len(geoms))
		for page, g := range geoms {
			v.annotGeom[page] = g.Normalized()
		}
	}
	v.annotRev++
	v.redraw()
}

// SetAnnotationMode changes the annotation tool and whether pointer input
// edits annotations. Switching the tool or toggling annotation input cancels
// an unfinished gesture and clears the selection; updating only the default
// style keeps both so restyling a selected annotation does not deselect it.
func (v *Viewer) SetAnnotationMode(mode AnnotationMode) {
	if v.closed || v.annotMode == mode {
		return
	}
	prev := v.annotMode
	v.annotMode = mode
	if prev.Active != mode.Active || prev.Tool != mode.Tool {
		v.annotGesture = nil
		if !mode.Active || mode.Tool != "" {
			v.annotSelected = ""
			v.annotHover = ""
			v.hasSelection = false
			v.pointer = pointerDrag{}
		}
	}
	v.clearAnnotationTooltips()
	v.annotRev++
	v.redraw()
}

// AnnotationState returns the viewer's annotation interaction state.
func (v *Viewer) AnnotationState() AnnotationState {
	return AnnotationState{
		Active:   v.annotMode.Active,
		Tool:     v.annotMode.Tool,
		Style:    v.annotMode.Style,
		Selected: v.annotSelected,
		Hovered:  v.annotHover,
		Hidden:   v.annotHidden,
		Count:    len(v.annotList),
	}
}

// SetAnnotationsHidden hides or shows the GoGoPDF annotation overlay without
// removing annotations. Native PDF annotations are part of the page bitmap and
// stay visible.
func (v *Viewer) SetAnnotationsHidden(hidden bool) {
	if v.closed || v.annotHidden == hidden {
		return
	}
	v.annotHidden = hidden
	if hidden {
		v.annotGesture = nil
		v.annotSelected = ""
		v.annotHover = ""
	}
	v.clearAnnotationTooltips()
	v.annotRev++
	v.redraw()
}

// SelectAnnotation selects the annotation with id and reveals its page when it
// is not visible. An empty id clears the selection. It returns false for an
// unknown id.
func (v *Viewer) SelectAnnotation(id string) bool {
	if id == "" {
		v.setAnnotationSelected("")
		return true
	}
	a, ok := v.annotationByID(id)
	if !ok {
		return false
	}
	v.setAnnotationSelected(id)
	first, last := v.visiblePages()
	if a.Page < first || a.Page > last {
		if a.Page >= 0 && a.Page < len(v.pages) && !v.hiddenPage(a.Page) {
			v.GoToPage(a.Page + 1)
		}
	}
	v.redraw()
	return true
}

// RevealAnnotation selects the annotation with id and centres it in the
// viewport, revealing its page first when needed. It returns false for an
// unknown or hidden annotation. Deferred navigation errors appear in
// State.Err.
func (v *Viewer) RevealAnnotation(id string) bool {
	if v.closed || id == "" {
		return false
	}
	a, ok := v.annotationByID(id)
	if !ok || a.Page < 0 || a.Page >= len(v.pages) || v.hiddenPage(a.Page) {
		return false
	}
	v.setAnnotationSelected(id)
	v.navigateToWhenSized(a.Page, func() { v.revealAnnotation(a) })
	v.redraw()
	return true
}

// revealAnnotation scrolls the viewport so the annotation sits at its centre
// as far as the layout permits. It runs once the target page's dimensions are
// known, because the scroll offsets need the page's placed size.
func (v *Viewer) revealAnnotation(a annot.Annotation) {
	page := v.layout.page(a.Page)
	p, ok := annotationCenterPDF(a)
	if !ok {
		v.navigateTo(a.Page+1, page.Y)
		return
	}
	if g := v.annotGeom[a.Page]; g.Valid() {
		u, frac := annot.PDFToPage(p, g)
		u, frac = annot.RotatePagePoint(u, frac, v.rotation)
		x := page.X + float32(u)*page.W - v.width/2
		y := page.Y + float32(frac)*page.H - v.height/2
		v.setScroll(max(0, min(x, v.layout.Width-v.width)), v.scrollY)
		v.navigateTo(a.Page+1, y)
		return
	}
	// Without the page geometry the point cannot be placed; the page itself
	// is still revealed.
	v.navigateTo(a.Page+1, page.Y)
}

// annotationCenterPDF returns the centre of an annotation in PDF user space.
func annotationCenterPDF(a annot.Annotation) (annot.Point, bool) {
	if a.Type == annot.TextNote {
		if a.Geometry.Anchor == nil {
			return annot.Point{}, false
		}
		return *a.Geometry.Anchor, true
	}
	b := a.Geometry.Bounds()
	if b.Width() <= 0 && b.Height() <= 0 {
		return annot.Point{}, false
	}
	return annot.Point{X: (b.Left + b.Right) / 2, Y: (b.Bottom + b.Top) / 2}, true
}

func (v *Viewer) hasAnnotation(id string) bool {
	_, ok := v.annotationByID(id)
	return ok
}

func (v *Viewer) annotationByID(id string) (annot.Annotation, bool) {
	if id == "" {
		return annot.Annotation{}, false
	}
	for i := range v.annotList {
		if v.annotList[i].ID == id {
			return v.annotList[i], true
		}
	}
	return annot.Annotation{}, false
}

// setAnnotationSelected updates the selection and tells the application when
// the user changed it.
func (v *Viewer) setAnnotationSelected(id string) {
	if v.annotSelected == id {
		return
	}
	v.annotSelected = id
	v.annotRev++
	if callback := v.options.OnAnnotationSelect; callback != nil {
		callback(id)
	}
}

// cancelAnnotationGesture drops the gesture in progress and its preview.
func (v *Viewer) cancelAnnotationGesture() {
	if v.annotGesture == nil {
		return
	}
	v.annotGesture = nil
	v.annotRev++
	v.hasSelection = false
	v.pointer = pointerDrag{}
}

// annotView returns the PDF-to-pixel transform of a page. local is true for
// pointer coordinates inside the page element, false for painting coordinates
// that carry the page's layout position.
func (v *Viewer) annotView(page int, bounds ui.Rect, local bool) (annot.ViewTransform, bool) {
	g, ok := v.annotGeom[page]
	if !ok || !g.Valid() || bounds.W <= 0 || bounds.H <= 0 {
		return annot.ViewTransform{}, false
	}
	r := annot.ViewRect{X: float64(bounds.X), Y: float64(bounds.Y), W: float64(bounds.W), H: float64(bounds.H)}
	if local {
		r.X, r.Y = 0, 0
	}
	return annot.ViewTransform{Page: g, Rotation: v.rotation, Rect: r}, true
}

// annotationAt returns the topmost annotation of page under a PDF point.
func (v *Viewer) annotationAt(page int, p annot.Point, tr annot.ViewTransform) (annot.Annotation, bool) {
	tol := 5 * annot.PointsPerPixel(tr)
	for i := len(v.annotList) - 1; i >= 0; i-- {
		a := v.annotList[i]
		if a.Page != page {
			continue
		}
		if a.Hit(p, tol) {
			return a, true
		}
	}
	return annot.Annotation{}, false
}

// updateAnnotationTooltip anchors page's native tooltip over the annotation
// under page-local (x, y) when that annotation carries a comment. Comment
// text lives in Annotation.Content (PDF /Contents) and is never painted into
// the page bitmap, so hovering is where readers see it without opening the
// sidebar or the editor. Creation tools and gestures suppress it so drawing
// over an existing comment is not interrupted by a bubble.
func (v *Viewer) updateAnnotationTooltip(doc uint64, page int, x, y float32) {
	node := v.pageNodes[pageNodeKey{doc, page}]
	if node == nil || !node.tipEl.Valid() || doc != v.document || v.closed {
		return
	}
	if v.annotHidden || v.annotGesture != nil || (v.annotMode.Active && v.annotMode.Tool != "") {
		clearPageAnnotationTooltip(node)
		return
	}
	bounds := v.layout.page(page)
	tr, ok := v.annotView(page, bounds, true)
	if !ok || bounds.W <= 0 || bounds.H <= 0 {
		clearPageAnnotationTooltip(node)
		return
	}
	pdfPoint := annot.ScreenToPDF(float64(x), float64(y), tr)
	a, hit := v.annotationAt(page, pdfPoint, tr)
	if !hit || strings.TrimSpace(a.Content) == "" {
		clearPageAnnotationTooltip(node)
		return
	}
	// Include the pointer in the anchor even when annotationAt's tolerance
	// matched a point just outside the annotation rect, so hover moves onto
	// the anchor and MyGo's native tooltip timer starts on it.
	r := ui.Rect{X: x - 1, Y: y - 1, W: 2, H: 2}
	if sr, ok := v.annotationScreenRect(a, tr); ok {
		x0, y0 := min(r.X, sr.X), min(r.Y, sr.Y)
		x1, y1 := max(r.X+r.W, sr.X+sr.W), max(r.Y+r.H, sr.Y+sr.H)
		r = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	r = r.Intersect(ui.Rect{W: bounds.W, H: bounds.H})
	text := strings.TrimSpace(a.Content)
	if node.tipText.Peek() != text {
		node.tipText.Set(text)
	}
	node.tipOn = true
	node.tipEl.Hidden(false)
	node.tipEl.Place(r.X, r.Y, r.W, r.H)
}

func clearPageAnnotationTooltip(node *pageNode) {
	if node == nil {
		return
	}
	if node.tipOn {
		node.tipOn = false
		if node.tipEl.Valid() {
			node.tipEl.Hidden(true)
		}
	}
	if node.tipText.Peek() != "" {
		node.tipText.Set("")
	}
}

// clearAnnotationTooltips hides any visible annotation tooltip, for example
// when annotations change under a stationary pointer.
func (v *Viewer) clearAnnotationTooltips() {
	for _, node := range v.pageNodes {
		clearPageAnnotationTooltip(node)
	}
}

// annotationScreenRect returns the pixel rectangle an annotation covers, used
// for selection outlines and resize handles.
func (v *Viewer) annotationScreenRect(a annot.Annotation, tr annot.ViewTransform) (ui.Rect, bool) {
	if a.Type == annot.TextNote {
		if a.Geometry.Anchor == nil {
			return ui.Rect{}, false
		}
		x, y := annot.PDFToScreen(*a.Geometry.Anchor, tr)
		const size = 18.0
		return ui.Rect{X: float32(x - size/2), Y: float32(y - size/2), W: size, H: size}, true
	}
	b := a.Geometry.Bounds()
	if b.Width() <= 0 && b.Height() <= 0 {
		return ui.Rect{}, false
	}
	r := annot.RectToScreen(b, tr)
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}, r.W > 0 || r.H > 0
}

// annotationCorners returns the four corners of an annotation's PDF bounds in
// PDF order: 0 bottom-left, 1 bottom-right, 2 top-right, 3 top-left.
func annotationCorners(b annot.Rect) [4]annot.Point {
	return [4]annot.Point{
		{X: b.Left, Y: b.Bottom},
		{X: b.Right, Y: b.Bottom},
		{X: b.Right, Y: b.Top},
		{X: b.Left, Y: b.Top},
	}
}

// annotationHandleAt reports which corner handle of a lies within 9 pixels of
// (x, y) in page-local coordinates.
func (v *Viewer) annotationHandleAt(a annot.Annotation, tr annot.ViewTransform, x, y float32) (int, bool) {
	if a.Type == annot.TextNote {
		return 0, false
	}
	b := a.Geometry.Bounds()
	corners := annotationCorners(b)
	best, bestDist := -1, 9.0
	for i, c := range corners {
		sx, sy := annot.PDFToScreen(c, tr)
		d := math.Hypot(sx-float64(x), sy-float64(y))
		if d <= bestDist {
			best, bestDist = i, d
		}
	}
	return best, best >= 0
}

// annotationScreenBounds returns the screen-space bounding box of PDF bounds.
func annotationScreenBounds(b annot.Rect, tr annot.ViewTransform) ui.Rect {
	r := annot.RectToScreen(b, tr)
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

// annotationColor converts a stored colour and opacity into a MyGo colour.
func annotationColor(c annot.Color, alpha float32) s.Color {
	return s.RGBA(c.R, c.G, c.B, float32(clamp01(float64(alpha))))
}

func clamp01(v float64) float64 { return max(0, min(1, v)) }

// resetAnnotationState forgets everything shown for the previous document:
// its annotations, page geometries, mode and gesture. The application pushes
// the new document's state after the load reports it.
func (v *Viewer) resetAnnotationState() {
	v.annotList = nil
	v.annotGeom = nil
	v.annotMode = AnnotationMode{}
	v.annotSelected = ""
	v.annotHover = ""
	v.annotHidden = false
	v.annotGesture = nil
	v.annotMetrics = nil
	v.clearAnnotationTooltips()
	v.cancelAnnotationJobs()
	v.annotRev++
}
