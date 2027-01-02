package pdf

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// TestReadPageGeometriesJob checks that the viewer reports the coordinate
// frame of every page for the displayed document and retires older requests.
func TestReadPageGeometriesJob(t *testing.T) {
	v, view, updates := newTestView(t, 500, 700)
	id := v.LoadBytes(t.Context(), annotationTestPDF(90), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })

	// A canceled context and a nil callback do not start a request.
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := v.ReadPageGeometries(canceled, func(PageGeometriesResult) {}); got != 0 {
		t.Fatalf("canceled request returned %d, want 0", got)
	}
	if got := v.ReadPageGeometries(t.Context(), nil); got != 0 {
		t.Fatalf("nil callback returned %d, want 0", got)
	}

	// A second request replaces the first before either result is delivered.
	olderCalls := 0
	var result PageGeometriesResult
	firstID := v.ReadPageGeometries(t.Context(), func(PageGeometriesResult) { olderCalls++ })
	request := v.ReadPageGeometries(t.Context(), func(r PageGeometriesResult) {
		olderCalls++
		result = r
	})
	if firstID == 0 || request <= firstID {
		t.Fatalf("request ids = %d, %d", firstID, request)
	}
	await(t, updates, view, func() bool { return olderCalls > 0 })
	if olderCalls != 1 || result.RequestGeneration != request || result.DisplayedGeneration != id {
		t.Fatalf("delivered %d results, last %+v; want only request %d", olderCalls, result, request)
	}
	if result.Err != nil {
		t.Fatalf("geometry error: %v", result.Err)
	}
	g, ok := result.Geometries[0]
	if !ok || len(result.Geometries) != 1 {
		t.Fatalf("geometries = %+v, want page 0", result.Geometries)
	}
	want := annot.PageGeometry{MinX: 0, MinY: 0, MaxX: 300, MaxY: 430, Rotation: 1}
	if g != want {
		t.Fatalf("page geometry = %+v, want %+v", g, want)
	}
}

// TestReadNativeAnnotationsJob checks that the viewer reports annotations
// stored in the PDF itself and that unsupported kinds come back marked.
func TestReadNativeAnnotationsJob(t *testing.T) {
	v, view, updates := newTestView(t, 500, 700)
	id := v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })

	olderCalls := 0
	var result NativeAnnotationsResult
	firstID := v.ReadNativeAnnotations(t.Context(), func(NativeAnnotationsResult) { olderCalls++ })
	request := v.ReadNativeAnnotations(t.Context(), func(r NativeAnnotationsResult) {
		olderCalls++
		result = r
	})
	if firstID == 0 || request <= firstID {
		t.Fatalf("request ids = %d, %d", firstID, request)
	}
	await(t, updates, view, func() bool { return olderCalls > 0 })
	if olderCalls != 1 || result.RequestGeneration != request || result.DisplayedGeneration != id {
		t.Fatalf("delivered %d results, last %+v; want only request %d", olderCalls, result, request)
	}
	if result.Err != nil {
		t.Fatalf("native read error: %v", result.Err)
	}
	if len(result.Annotations) != 2 {
		t.Fatalf("got %d native annotations, want the two links: %+v", len(result.Annotations), result.Annotations)
	}
	for _, n := range result.Annotations {
		if n.Subtype != "Link" || n.Importable || n.Reason == "" {
			t.Errorf("native annotation = %+v, want a non-importable link with a reason", n)
		}
	}
}

// TestExportNativeAnnotationsJob checks that exporting runs off the window
// thread, writes the copy, reports skipped types and leaves displayed
// annotations untouched.
func TestExportNativeAnnotationsJob(t *testing.T) {
	v, view, updates := newTestView(t, 500, 700)
	id := v.LoadBytes(t.Context(), annotationTestPDF(0), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	displayed := annot.Annotation{
		ID: "kept", Page: 0, Type: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle),
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 20, Bottom: 20, Right: 120, Top: 90}}},
	}
	v.SetAnnotations([]annot.Annotation{displayed})
	view.Frame()

	dest := filepath.Join(t.TempDir(), "annotated.pdf")
	list := []annot.Annotation{
		{
			ID: "hl", Page: 0, Type: annot.Highlight, Content: "marked",
			Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 50, Bottom: 300, Right: 180, Top: 318}}},
			Style:    annot.Style{Color: annot.Palette[0], Opacity: 0.4},
		},
		{
			ID: "line", Page: 0, Type: annot.Line,
			Geometry: annot.Geometry{Start: &annot.Point{X: 20, Y: 20}, End: &annot.Point{X: 120, Y: 100}},
			Style:    annot.DefaultStyle(annot.Line),
		},
		{
			ID: "arrow", Page: 0, Type: annot.Arrow,
			Geometry: annot.Geometry{Start: &annot.Point{X: 30, Y: 30}, End: &annot.Point{X: 150, Y: 110}},
			Style:    annot.DefaultStyle(annot.Arrow),
		},
	}
	var result NativeExportResult
	request := v.ExportNativeAnnotations(t.Context(), list, dest, func(r NativeExportResult) { result = r })
	if request == 0 {
		t.Fatal("export request was not started")
	}
	await(t, updates, view, func() bool { return result.RequestGeneration != 0 || result.Err != nil })
	if result.RequestGeneration != request || result.DisplayedGeneration != id {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Err != nil {
		t.Fatalf("export error: %v", result.Err)
	}
	report := result.Report
	if report.Destination != dest || len(report.Exported) != 1 || report.Exported[0].ID != "hl" {
		t.Fatalf("export report = %+v, want only the highlight exported", report)
	}
	if len(report.Skipped) != 2 || report.Skipped[0].Type != annot.Line || report.Skipped[1].Type != annot.Arrow {
		t.Fatalf("skipped = %+v, want line and arrow", report.Skipped)
	}
	for _, skip := range report.Skipped {
		if skip.Reason == "" {
			t.Errorf("skipped %s has no reason", skip.ID)
		}
	}
	info, err := os.Stat(dest)
	if err != nil || info.Size() == 0 {
		t.Fatalf("exported copy missing: %v", err)
	}
	if got := v.annotListCopy(); len(got) != 1 || got[0].ID != displayed.ID {
		t.Fatalf("displayed annotations changed by export: %+v", got)
	}
}
