package pdf

import (
	"cmp"
	"math"
	"time"

	"github.com/RungePei/GoGoPDF/internal/layout"
	"github.com/egoist/mygo/ui"
)

const (
	// Leave a little more than one 60 Hz input interval for the next gesture event.
	zoomSettleDelay = 18 * time.Millisecond
	// During a long continuous zoom, allow one bounded whole-page preview upgrade
	// once the target resolution diverges substantially from the cached bitmap.
	zoomMidPreviewInterval = 90 * time.Millisecond
	zoomMidPreviewMinRatio = 1.6
	// scrollSettleDelay keeps the cheap scroll-time demand until the viewport has
	// been still for a while, so continuous scrolling cannot churn tile requests.
	scrollSettleDelay = 120 * time.Millisecond
)

// scrollGesture records that the viewport is moving under user input. While it
// is active the viewer requests only whole-page previews for visible pages that
// have no bitmap, because tiles and refinements would be replaced by the next
// scroll event before they arrive.
type scrollGesture struct{ until time.Time }

func (g scrollGesture) active() bool { return !g.until.IsZero() }

type zoomGesture struct {
	until         time.Time
	lastPreviewAt time.Time
	midPreview    rasterKey
	x, y          float32
	settled       bool
	fromScroll    bool
}

func (g zoomGesture) active() bool { return !g.until.IsZero() && !g.settled }

func (v *Viewer) minZoom() float32 { return cmp.Or(v.options.MinZoom, defaultMinZoom) }
func (v *Viewer) maxZoom() float32 { return cmp.Or(v.options.MaxZoom, defaultMaxZoom) }

func (v *Viewer) clampZoom(zoom float32) float32 {
	return max(v.minZoom(), min(v.maxZoom(), zoom))
}

type pageLayout struct {
	layout.Layout
	// dark marks the page tone its raster keys select.
	dark bool
}

func fitLayout(g layout.Geometry, vp layout.Viewport) pageLayout {
	return fitHiddenLayout(g, vp, nil)
}

// fitHiddenLayout fits a geometry while leaving out the pages hidden marks.
func fitHiddenLayout(g layout.Geometry, vp layout.Viewport, hidden []bool) pageLayout {
	return pageLayout{Layout: g.FitHidden(vp, hidden)}
}

// fitted lays the document out for the viewer's viewport and page tone.
func (v *Viewer) fitted(g layout.Geometry) pageLayout {
	return v.fitViewport(g, v.viewport())
}

// fitViewport is fit for a viewport other than the viewer's own, as a zoom
// gesture preview uses.
func (v *Viewer) fitViewport(g layout.Geometry, vp layout.Viewport) pageLayout {
	l := fitHiddenLayout(g, vp, v.hiddenSlice())
	l.dark = v.tone.Dark
	return l
}

func (v *Viewer) viewport() layout.Viewport {
	return layout.Viewport{
		Width: v.width, Height: v.height, Zoom: v.zoom, Gap: v.gap, FitPage: v.fit == FitPage, Rotation: v.rotation,
		Columns: v.pageColumns(),
	}
}

func (l pageLayout) page(index int) ui.Rect {
	return ui.Rect(l.Page(index))
}

// A page can be selected even when the viewport cannot scroll far enough to center it.
type pageNavigation struct {
	page int
	y    float32
}

func (v *Viewer) setScroll(x, y float32) {
	v.scrollX, v.scrollY = x, y
	v.scrollPending = true
	if v.scrollState != nil {
		v.scrollState.ScrollTo(x, y)
	}
}

func (v *Viewer) navigateTo(page int, y float32) {
	y = max(0, min(y, v.layout.Height-v.height))
	v.setScroll(v.scrollX, y)
	v.navigation = pageNavigation{page: page, y: y}
}

func (v *Viewer) selectedPage() int {
	if v.scrollY == v.navigation.y {
		return v.navigation.page
	}
	return 0
}

func (v *Viewer) anchor() layout.Position {
	if v.scrollY == 0 {
		return layout.Position{Page: -1}
	}
	return v.layout.Anchor(v.scrollY)
}

// Position returns the reading position at the top of the viewport, and the
// zero value while the document sits at its top.
func (v *Viewer) Position() Position {
	anchor := v.anchor()
	if anchor.Page < 0 {
		return Position{}
	}
	return Position{Page: anchor.Page, Fraction: anchor.Fraction, Edge: anchor.Edge}
}

// loadAnchor is the anchor a load plans from: the requested start while the
// view has not scrolled away from it, and the current anchor otherwise, so a
// scrolled viewport keeps what the reader moved to.
func (v *Viewer) loadAnchor(start Position) layout.Position {
	if start != (Position{}) && v.scrollY == 0 {
		return layout.Position{Page: max(0, start.Page), Fraction: start.Fraction, Edge: start.Edge}
	}
	return v.anchor()
}

func (v *Viewer) measure(width, height, gap float32) bool {
	if width <= 0 || height <= 0 {
		return false
	}
	changed := !v.measured || v.width != width || v.height != height || v.gap != gap
	if changed {
		anchor := v.anchor()
		v.measured, v.width, v.height, v.gap = true, width, height, gap
		v.layout = v.fitted(v.layout.Geometry)
		v.setScroll(min(v.scrollX, max(0, v.layout.Width-width)), max(0, min(v.layout.Offset(anchor), v.layout.Height-height)))
	}
	return changed
}

func (v *Viewer) setZoom(zoom, x, y float32) bool {
	zoom = v.clampZoom(zoom)
	if zoom == v.zoom || math.IsNaN(float64(zoom)) || len(v.pages) == 0 {
		return false
	}
	anchor := v.layout.Anchor(v.scrollY + y)
	if page := v.layout.PageAt(v.scrollX+x, v.scrollY+y); page >= 0 {
		anchor.Page = page
	}
	index := max(0, anchor.Page)
	page := v.layout.page(index)
	fraction := (v.scrollX + x - page.X) / page.W
	v.zoom = zoom
	v.layout = v.fitted(v.layout.Geometry)
	page = v.layout.page(index)
	v.setScroll(
		max(0, min(page.X+fraction*page.W-x, v.layout.Width-v.width)),
		max(0, min(v.layout.Offset(anchor)-y, v.layout.Height-v.height)),
	)
	return true
}

func (v *Viewer) visiblePages() (first, last int) {
	return v.layout.VisiblePages(v.scrollY, v.height)
}

// beginScrollGesture marks the viewport as scrolling and re-arms the settle
// timer, so a burst of scroll events extends one gesture instead of many.
func (v *Viewer) beginScrollGesture() {
	if v.ctx == nil || v.closed {
		return
	}
	v.scrollGesture = scrollGesture{until: v.ctx.Now().Add(scrollSettleDelay)}
	v.scheduleScrollSettle()
}

func (v *Viewer) scheduleScrollSettle() {
	if v.cancelScroll != nil {
		v.cancelScroll()
		v.cancelScroll = nil
	}
	if v.ctx == nil || !v.scrollGesture.active() {
		return
	}
	remaining := max(0, v.scrollGesture.until.Sub(v.ctx.Now()))
	v.cancelScroll = v.ctx.After(remaining, func() {
		v.cancelScroll = nil
		if v.scrollGesture.active() && !v.scrollGesture.until.After(v.ctx.Now()) {
			v.stopScrollGesture()
			v.redraw()
		}
	})
}

func (v *Viewer) stopScrollGesture() {
	if v.cancelScroll != nil {
		v.cancelScroll()
		v.cancelScroll = nil
	}
	v.scrollGesture = scrollGesture{}
}
