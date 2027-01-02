package pdfium

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// Markup line metrics come from the text placement, not the font's declared
// vertical extent: the baseline sits where the glyphs are drawn and the size
// is the em, whatever the character boxes claim.
func TestReadMarkupLineMetrics(t *testing.T) {
	engine := testEngine(t)
	data, err := os.ReadFile("../../app/sample-zh-Hans.pdf")
	if err != nil {
		t.Skip("sample not available")
	}
	doc, err := engine.OpenBytes(t.Context(), 1, data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(doc)
	// Rects over two text lines of the sample. The sample's first paragraph
	// sits on the baseline 443.77 at 11.5 points, the next on 428.21.
	rects := []annot.Rect{
		{Left: 48, Bottom: 442.5, Right: 152, Top: 453.7},
		{Left: 48, Bottom: 427, Right: 148, Top: 438.2},
		{Left: 200, Bottom: 100, Right: 210, Top: 110},
	}
	metrics, err := engine.ReadMarkupLineMetrics(t.Context(), doc, 0, rects)
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics) != len(rects) {
		t.Fatalf("metrics = %d entries, want %d", len(metrics), len(rects))
	}
	if math.Abs(metrics[0].Baseline-443.77) > 0.8 || math.Abs(metrics[0].Size-11.5) > 0.01 {
		t.Errorf("line 1 metric = %+v, want baseline 443.77 at size 11.5", metrics[0])
	}
	if math.Abs(metrics[1].Baseline-428.21) > 0.8 || math.Abs(metrics[1].Size-11.5) > 0.01 {
		t.Errorf("line 2 metric = %+v, want baseline 428.21 at size 11.5", metrics[1])
	}
	if metrics[2].Size != 0 || metrics[2].Baseline != 0 {
		t.Errorf("empty area metric = %+v, want the unknown zero metric", metrics[2])
	}
}

// Some PDFs pair a large Tf operand with a small text matrix (e.g. 209 Tf
// under a 0.05 Tm scale for a ~10.45 pt em). FPDFText_GetFontSize returns the
// unscaled 209, which would throw baseline-relative offsets off by tens of
// points; the effective em comes from the loose character box height. A rect
// whose centre lands on a space still gets that line's em.
func TestReadMarkupLineMetricsScaledTextMatrix(t *testing.T) {
	engine := testEngine(t)
	stream := "BT /F1 209 Tf 0.05 0 0 0.05 100 500 Tm [(Ab) 0 ( cd) 0 ( ef)] TJ ET"
	data := buildFontTestPDF(stream)
	doc, err := engine.OpenBytes(t.Context(), 1, data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(doc)

	// Effective em = 209 * 0.05 = 10.45 pt, baseline y = 500. The string
	// "Ab cd ef" spans roughly x = 100..134 with a space in the middle.
	rects := []annot.Rect{
		{Left: 100, Bottom: 498, Right: 134, Top: 509}, // wide line rect, centre near space/middle
		{Left: 100, Bottom: 498.5, Right: 109, Top: 508.5},
	}
	metrics, err := engine.ReadMarkupLineMetrics(t.Context(), doc, 0, rects)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range metrics {
		if math.Abs(m.Baseline-500) > 0.8 {
			t.Errorf("rect %d baseline = %.3f, want 500", i, m.Baseline)
		}
		if math.Abs(m.Size-10.45) > 0.3 {
			t.Errorf("rect %d size = %.3f, want effective em 10.45 (not raw Tf 209)", i, m.Size)
		}
	}
}

func buildFontTestPDF(stream string) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 700] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(b.String())
}
