package pdf

import (
	"context"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/internal/pdfium"
)

// The drawing baselines of markup annotation rects. Underlines and strikeouts
// are drawn relative to the line's baseline and font size, read from the
// text's placement in the content stream. The character boxes markup rects
// are built from come from the font's declared vertical extent, which some
// embedded fonts misreport: their boxes sit above or below the glyphs and the
// rect fractions drawn without metrics land off the text.

// annotLineMetrics caches, per rect index, the rect a baseline was read for
// and the metric itself. A rect that has moved re-requests its own metrics.
type annotLineMetrics struct {
	rects   map[int]annot.Rect
	metrics map[int]pdfium.LineMetric
}

// markupLineMetric is one delivered measurement, paired with the rect it was
// read for so a stale delivery cannot attach to a moved rect.
type markupLineMetric struct {
	Rect annot.Rect
	Line pdfium.LineMetric
}

// MarkupMetricsResult carries the delivered measurements per annotation id.
type MarkupMetricsResult struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Lines               map[string]map[int]markupLineMetric
	Err                 error
}

// markupMetricsDelivered stores the measurements whose rect still matches the
// annotation's current rects, and repaints the overlay.
func (v *Viewer) markupMetricsDelivered(result MarkupMetricsResult) {
	if v.annotMetrics == nil {
		v.annotMetrics = map[string]*annotLineMetrics{}
	}
	for id, lines := range result.Lines {
		a, ok := v.annotationByID(id)
		if !ok {
			continue
		}
		saved := v.annotMetrics[id]
		if saved == nil {
			saved = &annotLineMetrics{rects: map[int]annot.Rect{}, metrics: map[int]pdfium.LineMetric{}}
			v.annotMetrics[id] = saved
		}
		for i, m := range lines {
			if i < len(a.Geometry.Rects) && a.Geometry.Rects[i] == m.Rect {
				saved.rects[i] = m.Rect
				saved.metrics[i] = m.Line
			}
		}
	}
	v.annotRev++
	v.redraw()
}

// requestMarkupMetrics starts one worker request measuring every markup rect
// whose metrics are missing or stale. Lines keep the rect-fraction fallback
// until their measurement arrives; a rect whose read found nothing counts as
// measured, so it is not requested again.
func (v *Viewer) requestMarkupMetrics() {
	if v.closed || v.cancelLoad != nil || v.document == 0 {
		return
	}
	request := map[int][]markupRectRequest{}
	for _, a := range v.annotList {
		if a.Type != annot.Underline && a.Type != annot.Strikeout {
			continue
		}
		saved := v.annotMetrics[a.ID]
		req := markupRectRequest{id: a.ID}
		for i, r := range a.Geometry.Rects {
			if saved != nil && saved.rects[i] == r {
				if _, measured := saved.metrics[i]; measured {
					continue
				}
			}
			req.indices = append(req.indices, i)
			req.rects = append(req.rects, r)
		}
		if len(req.indices) == 0 {
			continue
		}
		request[a.Page] = append(request[a.Page], req)
	}
	if len(request) == 0 {
		return
	}
	v.cancelMarkupMetrics()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancelMarkup = cancel
	v.markupID++
	job := &markupMetricsJob{ctx: ctx, request: request, apply: v.markupMetricsDelivered,
		result: MarkupMetricsResult{RequestGeneration: v.markupID, DisplayedGeneration: v.document}}
	w := v.worker
	w.mu.Lock()
	w.markupMetrics = job
	w.mu.Unlock()
	w.signal()
}

func (v *Viewer) cancelMarkupMetrics() {
	if v.cancelMarkup != nil {
		v.cancelMarkup()
		v.cancelMarkup = nil
	}
}

// markupLineY returns the PDF-space y the markup line of rect i is drawn at.
func (v *Viewer) markupLineY(id string, i int, r annot.Rect, t annot.Type) float64 {
	if saved := v.annotMetrics[id]; saved != nil && saved.rects[i] == r {
		if m := saved.metrics[i]; m.Size > 0 {
			// CJK ideographs span roughly -0.08 to +0.82 em around the
			// baseline and Latin lowercase up to the x-height, so the middle
			// of the glyphs sits near a third of the em above it and an
			// underline just below.
			if t == annot.Underline {
				return m.Baseline - 0.15*m.Size
			}
			return m.Baseline + 0.34*m.Size
		}
	}
	if t == annot.Underline {
		return r.Bottom
	}
	return (r.Bottom + r.Top) / 2
}

// measuredMarkupRects reports whether the annotation id has a usable baseline
// for every rect, used by tests.
func (v *Viewer) measuredMarkupRects(id string) bool {
	saved := v.annotMetrics[id]
	if saved == nil {
		return false
	}
	a, ok := v.annotationByID(id)
	if !ok {
		return false
	}
	for i := range a.Geometry.Rects {
		if _, measured := saved.metrics[i]; !measured {
			return false
		}
	}
	return len(a.Geometry.Rects) > 0
}
