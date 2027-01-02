package pdfium

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

func testExportList() []annot.Annotation {
	pt := func(x, y float64) *annot.Point { return &annot.Point{X: x, Y: y} }
	return []annot.Annotation{
		{
			ID: "hl", Page: 0, Type: annot.Highlight, Content: "marked text",
			Geometry: annot.Geometry{Rects: []annot.Rect{
				{Left: 60, Bottom: 300, Right: 220, Top: 318},
				{Left: 60, Bottom: 240, Right: 160, Top: 258},
			}},
			Style: annot.Style{Color: annot.Palette[0], Opacity: 0.4},
		},
		{
			ID: "ul", Page: 0, Type: annot.Underline,
			Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 60, Bottom: 300, Right: 200, Top: 316}}},
			Style:    annot.Style{Color: annot.Palette[2], Opacity: 1, Width: 1.5},
		},
		{
			ID: "st", Page: 0, Type: annot.Strikeout,
			Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 60, Bottom: 230, Right: 190, Top: 248}}},
			Style:    annot.Style{Color: annot.Palette[5], Opacity: 1, Width: 1.5},
		},
		{
			ID: "note", Page: 0, Type: annot.TextNote, Content: "A note",
			Geometry: annot.Geometry{Anchor: pt(280, 380)},
			Style:    annot.Style{Color: annot.Palette[0], Opacity: 1},
		},
		{
			ID: "sq", Page: 0, Type: annot.Rectangle, Content: "box",
			Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 40, Bottom: 120, Right: 160, Top: 200}}},
			Style:    annot.Style{Color: annot.Palette[5], Opacity: 0.8, Width: 2},
		},
		{
			ID: "ci", Page: 0, Type: annot.Ellipse,
			Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 180, Bottom: 120, Right: 280, Top: 200}}},
			Style:    annot.Style{Color: annot.Palette[3], Opacity: 1, Width: 3},
		},
		{
			ID: "ink", Page: 0, Type: annot.Ink,
			Geometry: annot.Geometry{Paths: [][]annot.Point{
				{{X: 50, Y: 60}, {X: 80, Y: 90}, {X: 120, Y: 70}},
				{{X: 150, Y: 50}, {X: 190, Y: 80}},
			}},
			Style: annot.Style{Color: annot.Palette[4], Opacity: 1, Width: 2.5},
		},
	}
}

func approxRect(a, b annot.Rect, tol float64) bool {
	return math.Abs(a.Left-b.Left) <= tol && math.Abs(a.Bottom-b.Bottom) <= tol &&
		math.Abs(a.Right-b.Right) <= tol && math.Abs(a.Top-b.Top) <= tol
}

func approxColor(a, b annot.Color, tol float64) bool {
	return math.Abs(float64(a.R)-float64(b.R)) <= tol &&
		math.Abs(float64(a.G)-float64(b.G)) <= tol &&
		math.Abs(float64(a.B)-float64(b.B)) <= tol
}

func TestExportAndReadNativeAnnotations(t *testing.T) {
	engine := testEngine(t)
	original := geometryPDF()
	dir := t.TempDir()
	originalPath := filepath.Join(dir, "original.pdf")
	if err := os.WriteFile(originalPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := engine.OpenPath(t.Context(), 1, originalPath, "")
	if err != nil {
		t.Fatalf("open PDF by path: %v", err)
	}
	defer engine.Close(doc)

	list := testExportList()
	line := annot.Annotation{ID: "line", Page: 0, Type: annot.Line, Geometry: annot.Geometry{Start: &annot.Point{X: 10, Y: 10}, End: &annot.Point{X: 100, Y: 100}}, Style: annot.DefaultStyle(annot.Line)}
	arrow := annot.Annotation{ID: "arrow", Page: 0, Type: annot.Arrow, Geometry: annot.Geometry{Start: &annot.Point{X: 10, Y: 10}, End: &annot.Point{X: 100, Y: 100}}, Style: annot.DefaultStyle(annot.Arrow)}
	exportList := append(append([]annot.Annotation{}, list...), line, arrow)

	dest := filepath.Join(dir, "annotated.pdf")
	report, err := engine.ExportNativeAnnotations(t.Context(), doc, exportList, dest)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(report.Exported) != len(list) {
		t.Fatalf("exported %d annotations, want %d; skipped=%+v warnings=%v", len(report.Exported), len(list), report.Skipped, report.Warnings)
	}
	if len(report.Warnings) > 0 {
		t.Errorf("export warnings: %v", report.Warnings)
	}
	if len(report.Skipped) != 2 || report.Skipped[0].ID != "line" || report.Skipped[1].ID != "arrow" {
		t.Fatalf("skipped = %+v, want line and arrow", report.Skipped)
	}
	for _, skip := range report.Skipped {
		if skip.Reason == "" {
			t.Errorf("skipped %s has no reason", skip.ID)
		}
	}

	// The original file must not change.
	after, err := os.ReadFile(originalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatal("export modified the original PDF")
	}

	// Read the exported copy back.
	exported, err := engine.OpenPath(t.Context(), 2, dest, "")
	if err != nil {
		t.Fatalf("open exported PDF: %v", err)
	}
	defer engine.Close(exported)
	native, err := engine.ReadNativeAnnotations(t.Context(), exported)
	if err != nil {
		t.Fatalf("read native annotations: %v", err)
	}
	byType := map[annot.Type]annot.NativeAnnotation{}
	for _, n := range native {
		if n.Page != 0 {
			continue
		}
		if n.Importable {
			byType[n.Type] = n
		}
	}
	for _, want := range list {
		got, ok := byType[want.Type]
		if !ok {
			t.Errorf("exported %s not read back; native=%+v", want.Type, native)
			continue
		}
		if !approxColor(got.Style.Color, want.Style.Color, 3) {
			t.Errorf("%s colour = %+v, want %+v", want.Type, got.Style.Color, want.Style.Color)
		}
		if math.Abs(got.Style.Opacity-want.Style.Opacity) > 0.05 {
			t.Errorf("%s opacity = %v, want %v", want.Type, got.Style.Opacity, want.Style.Opacity)
		}
		if got.Content != want.Content {
			t.Errorf("%s content = %q, want %q", want.Type, got.Content, want.Content)
		}
		switch want.Type {
		case annot.Highlight:
			if len(got.Geometry.Rects) != 2 || !approxRect(got.Geometry.Rects[0], want.Geometry.Rects[0], 2) || !approxRect(got.Geometry.Rects[1], want.Geometry.Rects[1], 2) {
				t.Errorf("highlight rects = %+v, want %+v", got.Geometry.Rects, want.Geometry.Rects)
			}
		case annot.Underline, annot.Strikeout, annot.Rectangle, annot.Ellipse:
			if len(got.Geometry.Rects) != 1 || !approxRect(got.Geometry.Rects[0], want.Geometry.Rects[0], 2) {
				t.Errorf("%s rects = %+v, want %+v", want.Type, got.Geometry.Rects, want.Geometry.Rects)
			}
		case annot.TextNote:
			if got.Geometry.Anchor == nil || math.Abs(got.Geometry.Anchor.X-want.Geometry.Anchor.X) > 2 || math.Abs(got.Geometry.Anchor.Y-want.Geometry.Anchor.Y) > 2 {
				t.Errorf("text note anchor = %+v, want %+v", got.Geometry.Anchor, want.Geometry.Anchor)
			}
		case annot.Ink:
			if len(got.Geometry.Paths) != 2 {
				t.Errorf("ink paths = %d, want 2: %+v", len(got.Geometry.Paths), got.Geometry.Paths)
			} else {
				for i, path := range want.Geometry.Paths {
					if len(got.Geometry.Paths[i]) != len(path) {
						t.Errorf("ink path %d has %d points, want %d", i, len(got.Geometry.Paths[i]), len(path))
					}
				}
			}
		}
	}
}

func TestReadNativeAnnotationsReportsUnsupportedKinds(t *testing.T) {
	// The Link subtype is stored by PDFium itself and must be reported as not
	// importable instead of being dropped silently or misread.
	pdf := buildLinkPDF()
	engine := testEngine(t)
	doc, err := engine.OpenBytes(t.Context(), 3, pdf, "")
	if err != nil {
		t.Fatalf("open link PDF: %v", err)
	}
	defer engine.Close(doc)
	native, err := engine.ReadNativeAnnotations(t.Context(), doc)
	if err != nil {
		t.Fatalf("read native: %v", err)
	}
	found := false
	for _, n := range native {
		if n.Subtype == "Link" {
			found = true
			if n.Importable || n.Reason == "" {
				t.Errorf("link annotation = %+v, want non-importable with a reason", n)
			}
		}
	}
	if !found {
		t.Fatalf("no link annotation reported: %+v", native)
	}
}

// buildLinkPDF makes a one-page document with one link annotation.
func buildLinkPDF() []byte {
	return []byte(`%PDF-1.7
1 0 obj
<< /Type /Catalog /Pages 2 0 R >>
endobj
2 0 obj
<< /Type /Pages /Count 1 /Kids [3 0 R] >>
endobj
3 0 obj
<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Annots [4 0 R] >>
endobj
4 0 obj
<< /Type /Annot /Subtype /Link /Rect [20 20 120 60] /Border [0 0 1] /A << /S /URI /URI (https://example.com) >> >>
endobj
xref
0 5
0000000000 65535 f 
0000000009 00000 n 
0000000058 00000 n 
0000000110 00000 n 
0000000188 00000 n 
trailer
<< /Size 5 /Root 1 0 R >>
startxref
312
%%EOF
`)
}
