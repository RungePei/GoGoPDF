// Package layout computes page geometry without UI or PDFium dependencies.
package layout

import (
	"sort"

	"github.com/RungePei/GoGoPDF/internal/render"
)

// Geometry indexes page dimensions and their cumulative extents.
// Incremental geometries share measurements when copied.
type Geometry struct {
	sizes           []render.PageSize
	heights, widths []float64
	widest, tallest float32
	lazy            *sizeIndex
}

func NewGeometry(sizes []render.PageSize) Geometry {
	if len(sizes) == 0 {
		return Geometry{}
	}
	g := Geometry{sizes: sizes, heights: make([]float64, len(sizes)+1), widths: make([]float64, len(sizes)+1)}
	for i, size := range sizes {
		g.widest = max(g.widest, size.Width)
		g.tallest = max(g.tallest, size.Height)
		g.heights[i+1] = g.heights[i] + float64(size.Height)
		g.widths[i+1] = g.widths[i] + float64(size.Width)
	}
	return g
}

func NewIncrementalGeometry(count int, estimate render.PageSize) Geometry {
	index := newSizeIndex(count, estimate)
	return Geometry{sizes: index.sizes, lazy: index}
}

func (g Geometry) Count() int { return len(g.sizes) }

func (g Geometry) Incremental() bool { return g.lazy != nil }

func (g Geometry) Exact(page int) bool {
	return g.lazy == nil || g.sizes[page].Width > 0
}

func (g Geometry) Measured() int {
	if g.lazy == nil {
		return g.Count()
	}
	return g.lazy.nodes[1].count
}

func (g Geometry) Size(page int) render.PageSize {
	if g.Exact(page) {
		return g.sizes[page]
	}
	return g.lazy.estimate
}

// SetSize adds a measurement to an incremental geometry.
func (g Geometry) SetSize(page int, size render.PageSize) {
	g.lazy.set(page, size)
}

func (g Geometry) prefix(end int, odd bool) float64 {
	if g.lazy != nil {
		return g.lazy.prefix(end, odd)
	}
	if odd {
		return g.widths[end]
	}
	return g.heights[end]
}

type Viewport struct {
	Width, Height, Zoom, Gap float32
	Rotation                 int
	FitPage                  bool
	Columns                  int
}

type Layout struct {
	Geometry      Geometry
	Scale         float64
	Width, Height float32
	Rotation      int
	Columns       int
	gap           float64
	// rowPrefix holds the unscaled cumulative height of each row and rowWidths
	// the widest page of each row, for a layout of more than one column.
	rowPrefix []float64
	rowWidths []float64
	// The fields below are set only for a layout with hidden pages. shown
	// lists the real page indices that take space, in display order; before[i]
	// counts the shown pages among the first i real pages; prefix is their
	// unscaled cumulative extent in the reading direction. The geometry keeps
	// indexing every real page, so callers still pass real page indices.
	shown  []int
	before []int
	prefix []float64
}

type Rect struct{ X, Y, W, H float32 }

type Position struct {
	Page     int
	Fraction float32
	Edge     float32
}

func (g Geometry) Fit(vp Viewport) Layout {
	if g.Count() == 0 {
		return Layout{}
	}
	width, height, gap := float64(vp.Width), float64(vp.Height), float64(vp.Gap)
	odd := vp.Rotation%2 != 0
	columns := max(1, vp.Columns)
	if columns > 1 {
		return g.fitColumns(vp, columns)
	}
	widest, tallest := g.widest, g.tallest
	if g.lazy != nil {
		totals := g.lazy.aggregate(1, g.Count())
		widest, tallest = totals.widest, totals.tallest
	}
	if odd {
		widest, tallest = tallest, widest
	}
	scale := max(1, width-2*gap) / float64(widest)
	if vp.FitPage && height > 0 {
		scale = min(scale, max(1, height-2*gap)/float64(tallest))
	}
	scale *= float64(vp.Zoom)
	return Layout{Geometry: g, Scale: scale, gap: gap, Rotation: vp.Rotation,
		Columns: columns,
		Width:   float32(max(width, float64(widest)*scale+2*gap)),
		Height:  float32(g.prefix(g.Count(), odd)*scale + float64(g.Count()+1)*gap)}
}

// FitHidden lays out only the pages that hidden does not mark. A hidden page
// keeps its index in the geometry but takes no space and has a zero rectangle,
// so positions, anchors and visible ranges still use real page indices. With
// no hidden page this is exactly Fit.
func (g Geometry) FitHidden(vp Viewport, hidden []bool) Layout {
	count := g.Count()
	if count == 0 {
		return Layout{}
	}
	any := false
	for i := 0; i < count && i < len(hidden); i++ {
		if hidden[i] {
			any = true
			break
		}
	}
	if !any {
		return g.Fit(vp)
	}
	width, height, gap := float64(vp.Width), float64(vp.Height), float64(vp.Gap)
	odd := vp.Rotation%2 != 0
	columns := max(1, vp.Columns)
	shown := make([]int, 0, count)
	before := make([]int, count+1)
	prefix := []float64{0}
	var widest, tallest float32
	for i := 0; i < count; i++ {
		before[i] = len(shown)
		if i < len(hidden) && hidden[i] {
			continue
		}
		size := g.Size(i)
		widest = max(widest, size.Width)
		tallest = max(tallest, size.Height)
		shown = append(shown, i)
		extent := float64(size.Height)
		if odd {
			extent = float64(size.Width)
		}
		prefix = append(prefix, prefix[len(prefix)-1]+extent)
	}
	before[count] = len(shown)
	if odd {
		widest, tallest = tallest, widest
	}
	l := Layout{Geometry: g, gap: gap, Rotation: vp.Rotation, Columns: columns,
		shown: shown, before: before, prefix: prefix}
	n := len(shown)
	if n == 0 {
		l.Scale = float64(vp.Zoom)
		return l
	}
	if columns > 1 {
		rows := (n + columns - 1) / columns
		rowWidths := make([]float64, rows)
		rowPrefix := make([]float64, rows+1)
		var contentWidth float64
		for row := 0; row < rows; row++ {
			start := row * columns
			end := min(start+columns, n)
			var rowWidth, rowHeight float64
			for slot := start; slot < end; slot++ {
				size := g.Size(shown[slot])
				w, h := float64(size.Width), float64(size.Height)
				if odd {
					w, h = h, w
				}
				rowWidth = max(rowWidth, w)
				rowHeight = max(rowHeight, h)
			}
			rowWidths[row] = rowWidth
			rowPrefix[row+1] = rowPrefix[row] + rowHeight
			contentWidth = max(contentWidth, float64(end-start)*rowWidth+float64(end-start-1)*gap)
		}
		scale := max(1, width-2*gap) / contentWidth
		if vp.FitPage && height > 0 {
			scale = min(scale, max(1, height-2*gap)/float64(tallest))
		}
		l.Scale = scale * float64(vp.Zoom)
		l.rowPrefix, l.rowWidths = rowPrefix, rowWidths
		l.Width = float32(max(width, contentWidth*l.Scale+2*gap))
		l.Height = float32(rowPrefix[rows]*l.Scale + float64(rows+1)*gap)
		return l
	}
	scale := max(1, width-2*gap) / float64(widest)
	if vp.FitPage && height > 0 {
		scale = min(scale, max(1, height-2*gap)/float64(tallest))
	}
	l.Scale = scale * float64(vp.Zoom)
	l.Width = float32(max(width, float64(widest)*l.Scale+2*gap))
	l.Height = float32(prefix[n]*l.Scale + float64(n+1)*gap)
	return l
}

func (g Geometry) fitColumns(vp Viewport, columns int) Layout {
	width, height, gap := float64(vp.Width), float64(vp.Height), float64(vp.Gap)
	odd := vp.Rotation%2 != 0
	tallest := g.tallest
	if g.lazy != nil {
		totals := g.lazy.aggregate(1, g.Count())
		tallest = totals.tallest
		if odd {
			tallest = totals.widest
		}
	} else if odd {
		tallest = g.widest
	}
	count := g.Count()
	rows := (count + columns - 1) / columns
	rowWidths := make([]float64, rows)
	rowPrefix := make([]float64, rows+1)
	var contentWidth float64
	for row := 0; row < rows; row++ {
		start := row * columns
		end := min(start+columns, count)
		var rowWidth, rowHeight float64
		for i := start; i < end; i++ {
			size := g.Size(i)
			w, h := float64(size.Width), float64(size.Height)
			if odd {
				w, h = h, w
			}
			rowWidth = max(rowWidth, w)
			rowHeight = max(rowHeight, h)
		}
		rowWidths[row] = rowWidth
		rowPrefix[row+1] = rowPrefix[row] + rowHeight
		contentWidth = max(contentWidth, float64(end-start)*rowWidth+float64(end-start-1)*gap)
	}
	// Divide the viewport width among the columns so a page view row fits
	// without a horizontal scrollbar. The page width adapts to the column
	// count; rows still share one fit scale and stay aligned.
	scale := max(1, width-2*gap) / contentWidth
	if vp.FitPage && height > 0 {
		scale = min(scale, max(1, height-2*gap)/float64(tallest))
	}
	scale *= float64(vp.Zoom)
	return Layout{Geometry: g, Scale: scale, gap: gap, Rotation: vp.Rotation, Columns: columns,
		rowPrefix: rowPrefix, rowWidths: rowWidths,
		Width:  float32(max(width, contentWidth*scale+2*gap)),
		Height: float32(rowPrefix[rows]*scale + float64(rows+1)*gap)}
}

// hiddenLayout reports whether the layout leaves some pages out.
func (l Layout) hiddenLayout() bool { return l.shown != nil }

// slot is the position of a real page among the shown pages, or -1 when the
// page is hidden or out of range.
func (l Layout) slot(index int) int {
	if index < 0 || index >= len(l.before)-1 {
		return -1
	}
	slot := l.before[index]
	if slot >= len(l.shown) || l.shown[slot] != index {
		return -1
	}
	return slot
}

// slotOf maps a real page to the shown position it falls at. A hidden page
// takes the position of the next shown page, so its top and bottom coincide.
func (l Layout) slotOf(index int) int {
	if index < 0 || index >= len(l.before) || len(l.shown) == 0 {
		return -1
	}
	return min(l.before[index], len(l.shown)-1)
}

func (l Layout) shownTop(slot int) float64 {
	if l.Columns > 1 {
		return l.rowTop(slot / l.Columns)
	}
	return l.prefix[slot]*l.Scale + float64(slot+1)*l.gap
}

func (l Layout) shownBottom(slot int) float64 {
	if l.Columns > 1 {
		return l.rowBottom(slot / l.Columns)
	}
	return l.prefix[slot+1]*l.Scale + float64(slot+1)*l.gap
}

func (l Layout) firstShown(y float32) int {
	n := len(l.shown)
	if n == 0 {
		return -1
	}
	return min(n-1, sort.Search(n, func(slot int) bool {
		return l.shownBottom(slot) > float64(y)
	}))
}

func (l Layout) Size(index int) render.PageSize {
	size := l.Geometry.Size(index)
	if l.Rotation%2 != 0 {
		size.Width, size.Height = size.Height, size.Width
	}
	return size
}

func (l Layout) rowLen(row int) int {
	if l.hiddenLayout() {
		return min(l.Columns, len(l.shown)-row*l.Columns)
	}
	return min(l.Columns, l.Geometry.Count()-row*l.Columns)
}

func (l Layout) rowTop(row int) float64 {
	return l.rowPrefix[row]*l.Scale + float64(row+1)*l.gap
}

func (l Layout) rowBottom(row int) float64 {
	return l.rowPrefix[row+1]*l.Scale + float64(row+1)*l.gap
}

func (l Layout) Page(index int) Rect {
	if l.hiddenLayout() {
		slot := l.slot(index)
		if slot < 0 {
			return Rect{}
		}
		size := l.Size(index)
		width := float32(float64(size.Width) * l.Scale)
		height := float32(float64(size.Height) * l.Scale)
		if l.Columns > 1 {
			row := slot / l.Columns
			s := float32(l.rowWidths[row] * l.Scale)
			gap := float32(l.gap)
			span := l.rowLen(row)
			rowWidth := float32(span)*s + float32(span-1)*gap
			left := (l.Width - rowWidth) / 2
			return Rect{
				X: left + float32(slot%l.Columns)*(s+gap) + (s-width)/2,
				Y: float32(l.rowTop(row)),
				W: width, H: height,
			}
		}
		return Rect{X: (l.Width - width) / 2, Y: float32(l.shownTop(slot)), W: width, H: height}
	}
	size := l.Size(index)
	width := float32(float64(size.Width) * l.Scale)
	height := float32(float64(size.Height) * l.Scale)
	if l.Columns > 1 {
		row := index / l.Columns
		slot := float32(l.rowWidths[row] * l.Scale)
		gap := float32(l.gap)
		span := l.rowLen(row)
		rowWidth := float32(span)*slot + float32(span-1)*gap
		left := (l.Width - rowWidth) / 2
		return Rect{
			X: left + float32(index%l.Columns)*(slot+gap) + (slot-width)/2,
			Y: float32(l.rowTop(row)),
			W: width, H: height,
		}
	}
	return Rect{X: (l.Width - width) / 2, Y: float32(l.Top(index)), W: width, H: float32(float64(size.Height) * l.Scale)}
}

func (l Layout) Top(index int) float64 {
	if l.hiddenLayout() {
		slot := l.slotOf(index)
		if slot < 0 {
			return 0
		}
		return l.shownTop(slot)
	}
	if l.Columns > 1 {
		return l.rowTop(index / l.Columns)
	}
	return l.Geometry.prefix(index, l.Rotation%2 != 0)*l.Scale + float64(index+1)*l.gap
}

func (l Layout) Bottom(index int) float64 {
	if l.hiddenLayout() {
		slot := l.slot(index)
		if slot < 0 {
			return l.Top(index)
		}
		return l.shownBottom(slot)
	}
	if l.Columns > 1 {
		return l.rowBottom(index / l.Columns)
	}
	return l.Geometry.prefix(index+1, l.Rotation%2 != 0)*l.Scale + float64(index+1)*l.gap
}

func (l Layout) FirstPage(y float32) int {
	if l.hiddenLayout() {
		if len(l.shown) == 0 {
			return -1
		}
		if l.Columns > 1 {
			return l.shown[min(len(l.shown)-1, l.firstRow(y)*l.Columns)]
		}
		return l.shown[l.firstShown(y)]
	}
	if l.Columns > 1 {
		return l.firstRow(y) * l.Columns
	}
	if g := l.Geometry.lazy; g != nil {
		return g.firstPage(float64(y), l.Scale, l.gap, l.Rotation%2 != 0)
	}
	count := l.Geometry.Count()
	return min(count-1, sort.Search(count, func(i int) bool {
		return l.Bottom(i) > float64(y)
	}))
}

func (l Layout) firstRow(y float32) int {
	count := l.Geometry.Count()
	if l.hiddenLayout() {
		count = len(l.shown)
	}
	rows := (count + l.Columns - 1) / l.Columns
	if rows == 0 {
		return 0
	}
	return min(rows-1, sort.Search(rows, func(row int) bool {
		return l.rowBottom(row) > float64(y)
	}))
}

// PageAt returns the page whose rectangle contains the point, or -1 when the
// point is in a gap or outside the layout.
func (l Layout) PageAt(x, y float32) int {
	if l.hiddenLayout() {
		n := len(l.shown)
		if n == 0 {
			return -1
		}
		first := l.firstShown(y)
		if l.Columns > 1 {
			first = min(n-1, l.firstRow(y)*l.Columns)
		}
		last := min(first+max(1, l.Columns), n)
		for slot := first; slot < last; slot++ {
			r := l.Page(l.shown[slot])
			if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
				return l.shown[slot]
			}
		}
		return -1
	}
	count := l.Geometry.Count()
	if count == 0 {
		return -1
	}
	first := l.FirstPage(y)
	last := min(first+max(1, l.Columns), count)
	for i := first; i < last; i++ {
		r := l.Page(i)
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return i
		}
	}
	return -1
}

func (l Layout) Anchor(y float32) Position {
	if l.hiddenLayout() {
		return l.hiddenAnchor(y)
	}
	if l.Geometry.Count() == 0 {
		return Position{Page: -1}
	}
	index := l.FirstPage(y)
	position := float64(y)
	top, bottom := l.Top(index), l.Bottom(index)
	if position < top {
		if index > 0 {
			previous := l.Bottom(index - 1)
			if position-previous <= top-position {
				return Position{Page: index - 1, Fraction: 1, Edge: float32(position - previous)}
			}
		}
		return Position{Page: index, Edge: float32(position - top)}
	}
	if position >= bottom {
		return Position{Page: index, Fraction: 1, Edge: float32(position - bottom)}
	}
	return Position{Page: index, Fraction: float32((position - top) / (bottom - top))}
}

// hiddenAnchor anchors on a shown page, so a gap around hidden pages never
// names one of them.
func (l Layout) hiddenAnchor(y float32) Position {
	if len(l.shown) == 0 {
		return Position{Page: -1}
	}
	var slot int
	if l.Columns > 1 {
		slot = min(len(l.shown)-1, l.firstRow(y)*l.Columns)
	} else {
		slot = l.firstShown(y)
	}
	index := l.shown[slot]
	position := float64(y)
	top, bottom := l.Top(index), l.Bottom(index)
	if position < top {
		if slot > 0 {
			previousIndex := l.shown[slot-1]
			if l.Columns > 1 {
				previousIndex = l.shown[max(0, (slot/l.Columns-1)*l.Columns)]
			}
			previous := l.Bottom(previousIndex)
			if position-previous <= top-position {
				return Position{Page: previousIndex, Fraction: 1, Edge: float32(position - previous)}
			}
		}
		return Position{Page: index, Edge: float32(position - top)}
	}
	if position >= bottom {
		return Position{Page: index, Fraction: 1, Edge: float32(position - bottom)}
	}
	return Position{Page: index, Fraction: float32((position - top) / (bottom - top))}
}

func (l Layout) Offset(anchor Position) float32 {
	if anchor.Page < 0 {
		return 0
	}
	if l.hiddenLayout() {
		slot := l.slotOf(anchor.Page)
		if slot < 0 {
			return 0
		}
		top, bottom := l.shownTop(slot), l.shownBottom(slot)
		return float32(top + float64(anchor.Fraction)*(bottom-top) + float64(anchor.Edge))
	}
	if l.Geometry.Count() == 0 {
		return 0
	}
	index := min(anchor.Page, l.Geometry.Count()-1)
	top := l.Top(index)
	return float32(top + float64(anchor.Fraction)*(l.Bottom(index)-top) + float64(anchor.Edge))
}

func (l Layout) VisiblePages(y, height float32) (first, last int) {
	if l.hiddenLayout() {
		if len(l.shown) == 0 {
			return 0, -1
		}
		if l.Columns > 1 {
			firstRow := l.firstRow(y)
			lastRow := l.firstRow(y + height)
			if lastRow > firstRow && l.rowTop(lastRow) >= float64(y)+float64(height) {
				lastRow--
			}
			firstSlot := min(len(l.shown)-1, firstRow*l.Columns)
			lastSlot := min((lastRow+1)*l.Columns, len(l.shown)) - 1
			return l.shown[firstSlot], l.shown[lastSlot]
		}
		firstSlot := l.firstShown(y)
		lastSlot := l.firstShown(y + height)
		if lastSlot > firstSlot && l.shownTop(lastSlot) >= float64(y)+float64(height) {
			lastSlot--
		}
		return l.shown[firstSlot], l.shown[lastSlot]
	}
	if l.Columns > 1 {
		firstRow := l.firstRow(y)
		lastRow := l.firstRow(y + height)
		if lastRow > firstRow && l.rowTop(lastRow) >= float64(y)+float64(height) {
			lastRow--
		}
		return firstRow * l.Columns, min((lastRow+1)*l.Columns, l.Geometry.Count()) - 1
	}
	first = l.FirstPage(y)
	last = l.FirstPage(y + height)
	if last > first && l.Top(last) >= float64(y)+float64(height) {
		last--
	}
	return first, last
}
