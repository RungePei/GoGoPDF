package pdfium

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/klippa-app/go-pdfium/requests"
)

// geometryPDF builds a small document whose pages cover the page-box cases
// annotations depend on: a crop box offset from the media box, every intrinsic
// rotation, and a plain page.
func geometryPDF() []byte {
	stream := "BT /F1 12 Tf 120 220 Td (Hello Crop) Tj ET\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 4 /Kids [5 0 R 6 0 R 7 0 R 8 0 R] >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 500] /CropBox [50 60 350 460] /Rotate 90 /Resources << /Font << /F1 3 0 R >> >> /Contents 4 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 500] /Rotate 180 /Resources << /Font << /F1 3 0 R >> >> /Contents 4 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 500] /CropBox [100 100 300 450] /Rotate 270 /Resources << /Font << /F1 3 0 R >> >> /Contents 4 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 3 0 R >> >> /Contents 4 0 R >>",
	}
	var pdf strings.Builder
	pdf.WriteString("%PDF-1.7\n")
	positions := make([]int, len(objects))
	for i, object := range objects {
		positions[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range positions {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(pdf.String())
}

func TestPageGeometryCropAndRotation(t *testing.T) {
	engine := testEngine(t)
	doc, err := engine.OpenBytes(t.Context(), 1, geometryPDF(), "")
	if err != nil {
		t.Fatalf("open synthetic PDF: %v", err)
	}
	defer engine.Close(doc)

	want := []annot.PageGeometry{
		{MinX: 50, MinY: 60, MaxX: 350, MaxY: 460, Rotation: 1},
		{MinX: 0, MinY: 0, MaxX: 400, MaxY: 500, Rotation: 2},
		{MinX: 100, MinY: 100, MaxX: 300, MaxY: 450, Rotation: 3},
		{MinX: 0, MinY: 0, MaxX: 300, MaxY: 400, Rotation: 0},
	}
	for index, expected := range want {
		got, err := engine.PageGeometry(t.Context(), doc, index)
		if err != nil {
			t.Fatalf("page %d geometry: %v", index, err)
		}
		if got != expected {
			t.Errorf("page %d geometry = %+v, want %+v", index, got, expected)
		}
		// DisplaySize must agree with the page size the viewer works with.
		size, err := engine.ReadPageSize(t.Context(), doc, index, false)
		if err != nil {
			t.Fatalf("page %d size: %v", index, err)
		}
		width, height := got.DisplaySize()
		if math.Abs(float64(size.Width)-width) > 0.01 || math.Abs(float64(size.Height)-height) > 0.01 {
			t.Errorf("page %d display size = %vx%v, PDFium page size = %vx%v", index, width, height, size.Width, size.Height)
		}
	}
	if _, err := engine.PageGeometry(t.Context(), doc, 99); err == nil {
		t.Error("out-of-range page geometry succeeded")
	}
}

// TestPageGeometryMatchesPDFiumDeviceMapping checks that mapping character
// boxes through annot.PageGeometry and PDFToPage lands where PDFium's own
// FPDF_PageToDevice puts them, for crop boxes and every page rotation. This is
// the mapping annotation storage relies on.
func TestPageGeometryMatchesPDFiumDeviceMapping(t *testing.T) {
	engine := testEngine(t)
	doc, err := engine.OpenBytes(t.Context(), 2, geometryPDF(), "")
	if err != nil {
		t.Fatalf("open synthetic PDF: %v", err)
	}
	defer engine.Close(doc)

	for index := range 4 {
		geometry, err := engine.PageGeometry(t.Context(), doc, index)
		if err != nil {
			t.Fatalf("page %d geometry: %v", index, err)
		}
		page, err := engine.loadPage(doc, index)
		if err != nil {
			t.Fatalf("page %d load: %v", index, err)
		}
		text, err := engine.loadText(doc, page)
		if err != nil {
			engine.closePage(doc, page)
			t.Fatalf("page %d text: %v", index, err)
		}
		count := engine.charCount(doc, text)
		if count == 0 {
			t.Fatalf("page %d has no characters", index)
		}
		checked := 0
		for i := 0; i < count; i++ {
			box, err := doc.inst.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: text, Index: i})
			if err != nil {
				continue
			}
			if box.Left == box.Right || box.Top == box.Bottom {
				continue // whitespace or control character
			}
			want := engine.normalizedRect(doc, page, box.Left, box.Top, box.Right, box.Bottom)
			if want.W <= 0 || want.H <= 0 {
				continue
			}
			u1, v1 := annot.PDFToPage(annot.Point{X: box.Left, Y: box.Bottom}, geometry)
			u2, v2 := annot.PDFToPage(annot.Point{X: box.Right, Y: box.Top}, geometry)
			gotX, gotY := math.Min(u1, u2), math.Min(v1, v2)
			gotW, gotH := math.Abs(u2-u1), math.Abs(v2-v1)
			const tol = 0.002
			if math.Abs(gotX-float64(want.X)) > tol || math.Abs(gotY-float64(want.Y)) > tol ||
				math.Abs(gotW-float64(want.W)) > tol || math.Abs(gotH-float64(want.H)) > tol {
				t.Fatalf("page %d char %d: mapped rect (%v,%v,%v,%v), PDFium device rect (%v,%v,%v,%v) under %+v",
					index, i, gotX, gotY, gotW, gotH, want.X, want.Y, want.W, want.H, geometry)
			}
			checked++
		}
		engine.closeText(doc, text)
		engine.closePage(doc, page)
		if checked == 0 {
			t.Fatalf("page %d: no character mapped", index)
		}
	}
}

func TestPageGeometrySampleDocument(t *testing.T) {
	engine := testEngine(t)
	data := fixture(t, "../../app/sample-en.pdf")
	doc, err := engine.OpenBytes(t.Context(), 3, data, "")
	if err != nil {
		t.Fatalf("open sample: %v", err)
	}
	defer engine.Close(doc)
	geometry, err := engine.PageGeometry(t.Context(), doc, 0)
	if err != nil {
		t.Fatalf("sample geometry: %v", err)
	}
	if !geometry.Valid() {
		t.Fatalf("sample geometry invalid: %+v", geometry)
	}
	width, height := geometry.DisplaySize()
	size, err := engine.ReadPageSize(t.Context(), doc, 0, false)
	if err != nil {
		t.Fatalf("sample size: %v", err)
	}
	if math.Abs(float64(size.Width)-width) > 0.05 || math.Abs(float64(size.Height)-height) > 0.05 {
		t.Errorf("sample display size = %vx%v, PDFium page size = %vx%v", width, height, size.Width, size.Height)
	}
}
