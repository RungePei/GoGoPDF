package pdfium

import (
	"context"
	"math"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// LineMetric is the drawing baseline and font size of one markup line. Both
// come from the text's placement in the content stream: some embedded fonts
// misreport their vertical extent, which makes the boxes the markup rects are
// built from sit above or below the glyphs, while the placement stays put.
type LineMetric struct {
	// Baseline is the y of the character's origin in PDF user space, the line
	// the glyphs sit on.
	Baseline float64
	// Size is the character's effective em size in page points after the text
	// matrix scaling (Tf font size times the vertical scale of FPDFText_GetMatrix),
	// not the raw Tf operand (which FPDFText_GetFontSize returns unscaled:
	// content streams that pair a large Tf with a scaled Tm can report 209
	// for glyphs with a 10.45 point em).
	Size float64
}

// ReadMarkupLineMetrics reads, for every rect, the baseline and effective em
// size of a character on the rect's line near the rect's centre. The rects are
// the axis-aligned boxes markup annotations store, in PDF user space. A centre
// that finds no character, or one without usable metrics, yields a zero metric
// that callers treat as unknown and fall back from.
func (e *Engine) ReadMarkupLineMetrics(ctx context.Context, doc *Document, index int, rects []annot.Rect) ([]LineMetric, error) {
	if len(rects) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return nil, err
	}
	defer e.closePage(doc, page)
	text, err := e.loadText(doc, page)
	if err != nil {
		return nil, err
	}
	defer e.closeText(doc, text)
	count := 0
	if resp, err := doc.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: text}); err == nil {
		count = int(resp.Count)
	}
	metrics := make([]LineMetric, len(rects))
	for i, r := range rects {
		if i%64 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		width, height := r.Right-r.Left, r.Top-r.Bottom
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
		found, err := doc.inst.FPDFText_GetCharIndexAtPos(&requests.FPDFText_GetCharIndexAtPos{
			TextPage: text,
			X:        (r.Left + r.Right) / 2,
			Y:        (r.Bottom + r.Top) / 2,
			// The centre can sit between two glyphs or, with misreported
			// boxes, off the glyphs; a half-rect tolerance still finds the
			// line's characters and never reaches the neighbouring line.
			XTolerance: width / 2,
			YTolerance: height,
		})
		if err != nil || found.CharIndex < 0 {
			continue
		}
		idx := found.CharIndex
		origin, err := doc.inst.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: text, Index: idx})
		if err != nil {
			continue
		}
		baseline := float64(origin.Y)
		m := LineMetric{Baseline: baseline, Size: effectiveEmSize(doc, text, count, idx, baseline)}
		if m.Size <= 0 {
			if size, err := doc.inst.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: text, Index: idx}); err == nil && size.FontSize > 0 {
				m.Size = size.FontSize
			}
		}
		if m.Size > 0 {
			metrics[i] = m
		}
	}
	return metrics, nil
}

// effectiveEmSize computes the scaled em size as Tf font size times the
// vertical scale of the character's effective matrix. A space or control
// glyph reports a placeholder font size and an empty box, so candidates with
// empty boxes are skipped and neighbouring characters on the same baseline
// are checked before giving up.
func effectiveEmSize(doc *Document, text references.FPDF_TEXTPAGE, count, idx int, baseline float64) float64 {
	sizeAt := func(i int) float64 {
		loose, err := doc.inst.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: text, Index: i})
		if err != nil || float64(loose.Rect.Top)-float64(loose.Rect.Bottom) < 0.1 {
			return 0
		}
		fontSize, err := doc.inst.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: text, Index: i})
		if err != nil || fontSize.FontSize <= 0 {
			return 0
		}
		m, err := doc.inst.FPDFText_GetMatrix(&requests.FPDFText_GetMatrix{TextPage: text, Index: i})
		if err != nil {
			return fontSize.FontSize
		}
		a, b, c, d := float64(m.Matrix.A), float64(m.Matrix.B), float64(m.Matrix.C), float64(m.Matrix.D)
		sy := math.Hypot(c, d)
		if sy <= 0 {
			sy = math.Hypot(a, b)
		}
		if sy <= 0 {
			return 0
		}
		return fontSize.FontSize * sy
	}
	if s := sizeAt(idx); s > 0 {
		return s
	}
	const span = 32
	for d := 1; d <= span; d++ {
		for _, j := range [2]int{idx - d, idx + d} {
			if j < 0 || (count > 0 && j >= count) {
				continue
			}
			orig, err := doc.inst.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: text, Index: j})
			if err != nil || math.Abs(float64(orig.Y)-baseline) > 0.75 {
				continue
			}
			if s := sizeAt(j); s > 0 {
				return s
			}
		}
	}
	return 0
}
