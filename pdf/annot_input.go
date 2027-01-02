package pdf

import (
	"math"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/internal/pdfium"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// annotGestureKind identifies the annotation gesture in progress on a page.
type annotGestureKind uint8

const (
	gestureMove annotGestureKind = iota
	gestureResize
	gestureShape
	gesturePoint
	gestureInk
	gestureMarkup
)

// annotGesture holds one pointer gesture on a page: a move or resize of an
// existing annotation, a shape or ink being drawn, a text note being placed,
// or a text selection that becomes a markup annotation. The gesture's preview
// is painted in place of the stored annotation until the release commits it
// through the application's callback.
type annotGesture struct {
	kind     annotGestureKind
	page     int
	tool     annot.Type
	startX   float32
	startY   float32
	lastX    float32
	lastY    float32
	startPDF annot.Point
	original annot.Annotation
	preview  annot.Annotation
	handle   int
	fixed    annot.Point
	moved    bool
	path     []annot.Point
}

// updateShape rebuilds a rectangle, ellipse, line or arrow preview from the
// gesture start to current.
func (g *annotGesture) updateShape(current annot.Point) {
	switch g.tool {
	case annot.Rectangle, annot.Ellipse:
		r := annot.Rect{
			Left:   min(g.startPDF.X, current.X),
			Bottom: min(g.startPDF.Y, current.Y),
			Right:  max(g.startPDF.X, current.X),
			Top:    max(g.startPDF.Y, current.Y),
		}
		g.preview.Geometry = annot.Geometry{Rects: []annot.Rect{r}}
	case annot.Line, annot.Arrow:
		start, end := g.startPDF, current
		g.preview.Geometry = annot.Geometry{Start: &start, End: &end}
	}
}

// onAnnotPointer handles page pointer input while annotation mode is active.
func (v *Viewer) onAnnotPointer(doc uint64, page int, ev ui.PointerEvent) {
	if doc != v.document || v.annotHidden {
		return
	}
	bounds := v.layout.page(page)
	tr, ok := v.annotView(page, bounds, true)
	if !ok {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		v.cancelAnnotationGesture()
		v.annotPress(page, ev, tr)
	case ui.PointerMove:
		if v.annotGesture == nil || ev.Button != 0 {
			return
		}
		v.annotMove(page, ev, tr)
	case ui.PointerRelease:
		if v.annotGesture == nil || ev.Button != 0 {
			return
		}
		v.annotRelease(page, ev, tr)
	case ui.PointerCancel:
		if v.annotGesture != nil {
			v.cancelAnnotationGesture()
			v.redraw()
		}
	}
}

func (v *Viewer) annotPress(page int, ev ui.PointerEvent, tr annot.ViewTransform) {
	v.annotRev++
	pdfPoint := annot.ScreenToPDF(float64(ev.X), float64(ev.Y), tr)
	tool := v.annotMode.Tool
	if tool == "" {
		// A corner handle of the selected annotation starts a resize first, so
		// handles stay reachable when they overlap another annotation.
		if sel, exists := v.annotationByID(v.annotSelected); exists && sel.Page == page {
			if corner, on := v.annotationHandleAt(sel, tr, ev.X, ev.Y); on {
				b := sel.Geometry.Bounds()
				corners := annotationCorners(b)
				v.annotGesture = &annotGesture{
					kind: gestureResize, page: page, handle: corner, original: sel, preview: sel,
					startX: ev.X, startY: ev.Y, startPDF: pdfPoint,
					fixed: corners[(corner+2)%4],
				}
				v.redraw()
				return
			}
		}
		hit, found := v.annotationAt(page, pdfPoint, tr)
		if !found {
			v.setAnnotationSelected("")
			v.redraw()
			return
		}
		v.setAnnotationSelected(hit.ID)
		if ev.Clicks >= 2 && hit.Type == annot.TextNote {
			if callback := v.options.OnAnnotationEdit; callback != nil {
				callback(hit.ID)
			}
			v.redraw()
			return
		}
		v.annotGesture = &annotGesture{
			kind: gestureMove, page: page, original: hit, preview: hit,
			startX: ev.X, startY: ev.Y, startPDF: pdfPoint,
		}
		v.redraw()
		return
	}
	if v.annotSelected != "" {
		// The last created annotation stays selected while its creation tool is
		// still active. A press elsewhere finishes that selection: a click with
		// no drag leaves no outer frame, and a drag starts the next annotation
		// without two boxes on the page.
		v.setAnnotationSelected("")
	}
	switch {
	case tool.IsMarkup():
		g := &annotGesture{kind: gestureMarkup, page: page, tool: tool, startX: ev.X, startY: ev.Y}
		v.annotGesture = g
		v.hasSelection = false
		if data := v.metadata[page].data; data != nil {
			point := rotatedPoint(pdfium.Point{X: float32(float64(ev.X) / tr.Rect.W), Y: float32(float64(ev.Y) / tr.Rect.H)}, -v.rotation)
			index := characterNear(data, point.X, point.Y)
			v.pointer = pointerDrag{down: true, x: ev.X, y: ev.Y, start: textPoint{Page: page, Index: index}, link: -1}
		}
		v.redraw()
	case tool == annot.TextNote:
		anchor := pdfPoint
		v.annotGesture = &annotGesture{
			kind: gesturePoint, page: page, tool: tool, startX: ev.X, startY: ev.Y, startPDF: pdfPoint,
			preview: annot.Annotation{
				Page: page, Type: tool, Style: v.annotMode.Style,
				Geometry: annot.Geometry{Anchor: &anchor},
			},
		}
		v.redraw()
	case tool == annot.Ink:
		g := &annotGesture{
			kind: gestureInk, page: page, tool: tool,
			startX: ev.X, startY: ev.Y, lastX: ev.X, lastY: ev.Y, startPDF: pdfPoint,
			path: []annot.Point{pdfPoint},
		}
		g.preview = annot.Annotation{Page: page, Type: tool, Style: v.annotMode.Style}
		v.setInkPreview(g)
		v.annotGesture = g
		v.redraw()
	default:
		g := &annotGesture{kind: gestureShape, page: page, tool: tool, startX: ev.X, startY: ev.Y, startPDF: pdfPoint}
		g.preview = annot.Annotation{Page: page, Type: tool, Style: v.annotMode.Style}
		g.updateShape(pdfPoint)
		v.annotGesture = g
		v.redraw()
	}
}

func (v *Viewer) setInkPreview(g *annotGesture) {
	g.preview.Geometry = annot.Geometry{Paths: [][]annot.Point{append([]annot.Point(nil), g.path...)}}
}

func (v *Viewer) annotMove(page int, ev ui.PointerEvent, tr annot.ViewTransform) {
	g := v.annotGesture
	if g == nil || g.page != page {
		return
	}
	v.annotRev++
	pdfPoint := annot.ScreenToPDF(float64(ev.X), float64(ev.Y), tr)
	switch g.kind {
	case gestureMove:
		if !g.moved && math.Hypot(float64(ev.X-g.startX), float64(ev.Y-g.startY)) < 3 {
			return
		}
		g.moved = true
		g.preview = g.original.Clone()
		g.preview.Geometry = g.original.Geometry.Translate(pdfPoint.X-g.startPDF.X, pdfPoint.Y-g.startPDF.Y)
		v.redraw()
	case gestureResize:
		if !g.moved && math.Hypot(float64(ev.X-g.startX), float64(ev.Y-g.startY)) < 2 {
			return
		}
		g.moved = true
		target := annot.Rect{
			Left:   min(g.fixed.X, pdfPoint.X),
			Bottom: min(g.fixed.Y, pdfPoint.Y),
			Right:  max(g.fixed.X, pdfPoint.X),
			Top:    max(g.fixed.Y, pdfPoint.Y),
		}
		// Keep the resized shape at least two points wide and tall.
		const minExtent = 2.0
		if target.Width() < minExtent {
			if target.Left == g.fixed.X {
				target.Right = target.Left + minExtent
			} else {
				target.Left = target.Right - minExtent
			}
		}
		if target.Height() < minExtent {
			if target.Bottom == g.fixed.Y {
				target.Top = target.Bottom + minExtent
			} else {
				target.Bottom = target.Top - minExtent
			}
		}
		g.preview = g.original.Clone()
		g.preview.Geometry = g.original.Geometry.TransformToBounds(target)
		v.redraw()
	case gestureShape:
		if !g.moved && math.Hypot(float64(ev.X-g.startX), float64(ev.Y-g.startY)) >= 3 {
			g.moved = true
		}
		g.updateShape(pdfPoint)
		v.redraw()
	case gestureInk:
		if math.Hypot(float64(ev.X-g.lastX), float64(ev.Y-g.lastY)) < 1.5 {
			return
		}
		g.path = append(g.path, pdfPoint)
		g.lastX, g.lastY = ev.X, ev.Y
		g.moved = true
		v.setInkPreview(g)
		v.redraw()
	case gestureMarkup:
		v.extendSelectionOnPage(page, ev.X, ev.Y)
		v.redraw()
	}
}

func (v *Viewer) annotRelease(page int, ev ui.PointerEvent, tr annot.ViewTransform) {
	g := v.annotGesture
	if g == nil || g.page != page {
		return
	}
	v.annotRev++
	pdfPoint := annot.ScreenToPDF(float64(ev.X), float64(ev.Y), tr)
	switch g.kind {
	case gestureMove, gestureResize:
		// Apply the final pointer position before committing.
		if g.moved {
			v.annotMove(page, ev, tr)
		}
		preview := g.preview
		v.annotGesture = nil
		if g.moved && preview.ValidateContent() == nil {
			if callback := v.options.OnAnnotationUpdate; callback != nil {
				callback(preview.Clone())
			}
		}
		v.redraw()
	case gestureShape:
		g.updateShape(pdfPoint)
		preview := g.preview
		valid := g.moved && preview.ValidateContent() == nil
		v.annotGesture = nil
		if valid {
			if callback := v.options.OnAnnotationCreate; callback != nil {
				callback(preview.Clone())
			}
		}
		v.redraw()
	case gesturePoint:
		preview := g.preview
		v.annotGesture = nil
		if math.Hypot(float64(ev.X-g.startX), float64(ev.Y-g.startY)) <= 5 && preview.ValidateContent() == nil {
			if callback := v.options.OnAnnotationCreate; callback != nil {
				callback(preview.Clone())
			}
		}
		v.redraw()
	case gestureInk:
		if math.Hypot(float64(ev.X-g.lastX), float64(ev.Y-g.lastY)) >= 0.5 {
			g.path = append(g.path, pdfPoint)
			g.moved = true
		}
		v.setInkPreview(g)
		preview := g.preview
		valid := g.moved && len(g.path) >= 2 && preview.ValidateContent() == nil
		v.annotGesture = nil
		if valid {
			if callback := v.options.OnAnnotationCreate; callback != nil {
				callback(preview.Clone())
			}
		}
		v.redraw()
	case gestureMarkup:
		rects := v.selectionToRects(page)
		v.hasSelection = false
		v.pointer = pointerDrag{}
		preview := annot.Annotation{Page: page, Type: g.tool, Style: v.annotMode.Style, Geometry: annot.Geometry{Rects: rects}}
		v.annotGesture = nil
		if len(rects) > 0 && preview.ValidateContent() == nil {
			if callback := v.options.OnAnnotationCreate; callback != nil {
				callback(preview.Clone())
			}
		}
		v.redraw()
	}
}

// characterNear is characterAt with a fallback for pressing in the narrow gaps
// between glyphs of a line, such as kerning between two letters: a glyph box
// that contains the point wins, otherwise the nearest glyph anchors the drag
// when it lies within about 12 points sideways or 16 points vertically (in
// normalised page units). A press out in the margins stays empty.
func characterNear(data *geometry, x, y float32) int {
	if index := characterAt(data, x, y, false); index >= 0 {
		return index
	}
	index := characterAt(data, x, y, true)
	if index < 0 || index >= len(data.Chars) {
		return -1
	}
	box := data.Chars[index]
	dx := max(box.X-x, x-box.X-box.W, 0)
	dy := max(box.Y-y, y-box.Y-box.H, 0)
	const slack = 0.02
	if dx <= slack && dy <= slack && (dx == 0 || dy == 0) {
		return index
	}
	return -1
}

// extendSelectionOnPage extends a markup tool's drag over text on the gesture
// page only, so one annotation never spans pages.
func (v *Viewer) extendSelectionOnPage(page int, xPos, yPos float32) {
	drag := &v.pointer
	if !drag.moved && math.Hypot(float64(xPos-drag.x), float64(yPos-drag.y)) < 3 {
		return
	}
	drag.moved = true
	if drag.start.Index < 0 {
		return
	}
	data := v.metadata[page].data
	if data == nil {
		return
	}
	r := v.layout.page(page)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	point := rotatedPoint(pdfium.Point{X: xPos / r.W, Y: yPos / r.H}, -v.rotation)
	index := characterAt(data, point.X, point.Y, true)
	if index < 0 {
		return
	}
	first, last := drag.start, textPoint{Page: page, Index: index}
	if first.Index > last.Index {
		first, last = last, first
	}
	v.selection, v.hasSelection = textRange{First: first, Last: last}, true
}

// selectionToRects converts the selected characters of page into line
// rectangles in PDF user space, merging neighbouring characters of the same
// line the way the selection highlight does.
func (v *Viewer) selectionToRects(page int) []annot.Rect {
	if !v.hasSelection || page < v.selection.First.Page || page > v.selection.Last.Page {
		return nil
	}
	data := v.metadata[page].data
	if data == nil {
		return nil
	}
	geometry, ok := v.annotGeom[page]
	if !ok || !geometry.Valid() {
		return nil
	}
	start, end := 0, len(data.Chars)
	if page == v.selection.First.Page {
		start = min(v.selection.First.Index, end)
	}
	if page == v.selection.Last.Page {
		end = min(end, v.selection.Last.Index+1)
	}
	if start >= end {
		return nil
	}
	canonical := ui.Rect{X: 0, Y: 0, W: 1, H: 1}
	var rects []annot.Rect
	var line, previous ui.Rect
	var wasVertical bool
	flush := func() {
		if line.W <= 0 || line.H <= 0 {
			line = ui.Rect{}
			return
		}
		a := annot.PageToPDF(float64(line.X), float64(line.Y), geometry)
		b := annot.PageToPDF(float64(line.X+line.W), float64(line.Y+line.H), geometry)
		r := annot.Rect{Left: min(a.X, b.X), Bottom: min(a.Y, b.Y), Right: max(a.X, b.X), Top: max(a.Y, b.Y)}
		if r.Width() > 0 && r.Height() > 0 {
			rects = append(rects, r)
		}
		line = ui.Rect{}
	}
	for i := max(0, start); i < end && i < len(data.Chars); i++ {
		rect, vertical := ui.Rect(data.Chars[i]), false
		if i < len(data.Selection) {
			box := data.Selection[i]
			rect, vertical = ui.Rect(box.Rect), box.Vertical
		}
		if rect.W <= 0 || rect.H <= 0 {
			continue
		}
		if line.W > 0 && vertical == wasVertical && sameSelectionLine(previous, rect, canonical, vertical) {
			x, y := min(line.X, rect.X), min(line.Y, rect.Y)
			line = ui.Rect{X: x, Y: y, W: max(line.X+line.W, rect.X+rect.W) - x, H: max(line.Y+line.H, rect.Y+rect.H) - y}
		} else {
			flush()
			line = rect
		}
		previous, wasVertical = rect, vertical
	}
	flush()
	return rects
}

// annotKey handles annotation keys while annotation mode is active. It
// returns true when the key was consumed.
func (v *Viewer) annotKey(ev ui.KeyEvent) bool {
	if !v.annotMode.Active {
		return false
	}
	if ev.Mods&^(ui.Cmd|ui.Ctrl|ui.Shift) != 0 {
		return false
	}
	switch ev.Key {
	case ui.KeyEscape:
		if v.annotGesture != nil {
			v.cancelAnnotationGesture()
			v.redraw()
			return true
		}
		if v.annotSelected != "" {
			v.setAnnotationSelected("")
			v.redraw()
			return true
		}
		if callback := v.options.OnAnnotationExit; callback != nil {
			callback()
			return true
		}
		return false
	case ui.KeyDelete, ui.KeyBackspace:
		if id := v.annotSelected; id != "" && v.annotGesture == nil {
			if callback := v.options.OnAnnotationDelete; callback != nil {
				callback(id)
				return true
			}
		}
	}
	return false
}

// annotCursor sets the pointer shape over a page in annotation mode.
func (v *Viewer) annotCursor(doc uint64, page int, cursor *ui.Signal[s.CursorShape], x, y float32) {
	if doc != v.document || cursor == nil {
		return
	}
	if !v.annotMode.Active || v.annotHidden {
		cursor.Set(0)
		return
	}
	bounds := v.layout.page(page)
	tr, ok := v.annotView(page, bounds, true)
	if !ok {
		cursor.Set(0)
		return
	}
	if v.annotMode.Tool != "" {
		cursor.Set(s.CursorCrosshair)
		return
	}
	if sel, exists := v.annotationByID(v.annotSelected); exists && sel.Page == page {
		if _, on := v.annotationHandleAt(sel, tr, x, y); on {
			if r, ok := v.annotationScreenRect(sel, tr); ok {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				if (x-cx)*(y-cy) > 0 {
					cursor.Set(s.CursorResizeNWSE)
				} else {
					cursor.Set(s.CursorResizeNESW)
				}
			} else {
				cursor.Set(s.CursorResizeNWSE)
			}
			return
		}
	}
	pdfPoint := annot.ScreenToPDF(float64(x), float64(y), tr)
	if _, hit := v.annotationAt(page, pdfPoint, tr); hit {
		cursor.Set(s.CursorMove)
		return
	}
	cursor.Set(s.CursorDefault)
}
