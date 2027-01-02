package pdfium

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/render"
)

// linesTestPDF builds a 595 x 842 pt page with two thin horizontal bars at
// known user-space y positions (200 and 780) and a vertical bar at x = 50..54.
func linesTestPDF() []byte {
	stream := "0 0 0 rg 50 198 495 4 re f 50 778 495 4 re f 50 50 4 740 re f"
	return buildSimplePDF("0 0 595 842", stream)
}

func buildSimplePDF(mediaBox, stream string) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [%s] /Resources << >> /Contents 4 0 R >>", mediaBox),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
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

// darkCentroid1D returns the weighted centroid of dark pixels in the samples
// (x, y, darkness) where darkness = 255 - mean(R,G,B). Only pixels darker than
// 200 (darkness > 55) contribute.
func darkCentroid1D(samples [][3]float64) (float64, bool) {
	var sum, weight float64
	for _, s := range samples {
		d := s[2]
		if d < 55 {
			continue
		}
		sum += s[0] * d
		weight += d
	}
	if weight == 0 {
		return 0, false
	}
	return sum / weight, true
}

func darknessAt(img *image.RGBA, x, y int) float64 {
	c := img.RGBAAt(x, y)
	return 255 - (float64(c.R)+float64(c.G)+float64(c.B))/3
}

// TestRenderMatchesTargetGrid checks that full-page and tile rasters place
// page content at the exact key.Size pixel grid the viewer paints onto, rather
// than on RenderPageInDPI's integer-DPI grid. An integer-DPI mismatch shifts
// the lower bar by ~7.5 px on a 1183 px tall page.
func TestRenderMatchesTargetGrid(t *testing.T) {
	engine := testEngine(t)
	doc, err := engine.OpenBytes(t.Context(), 1, linesTestPDF(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(doc)

	size := image.Pt(837, 1183) // scale 1.4057 px/pt; integer DPI would pick 102 -> 1.4167
	expectedLowerY := (842.0 - 200.0) / 842.0 * float64(size.Y)
	expectedUpperY := (842.0 - 780.0) / 842.0 * float64(size.Y)

	full, err := engine.Render(t.Context(), doc, render.Key{Document: 1, Page: 0, Size: size}, false)
	if err != nil {
		t.Fatal(err)
	}
	if full.Bounds().Dx() != size.X || full.Bounds().Dy() != size.Y {
		t.Fatalf("full size = %v, want %v", full.Bounds().Size(), size)
	}
	findRow := func(img *image.RGBA, x, approxY int, halfWin int) float64 {
		var samples [][3]float64
		for y := approxY - halfWin; y <= approxY+halfWin; y++ {
			samples = append(samples, [3]float64{float64(y), 0, darknessAt(img, x, y)})
		}
		c, ok := darkCentroid1D(samples)
		if !ok {
			t.Fatalf("no dark bar found around y=%d", approxY)
		}
		return c
	}
	if got := findRow(full, 400, int(math.Round(expectedLowerY)), 20); math.Abs(got-expectedLowerY) > 1.2 {
		t.Errorf("full lower bar centre y = %.2f, want %.2f (off by %.2f px)", got, expectedLowerY, got-expectedLowerY)
	}
	if got := findRow(full, 400, int(math.Round(expectedUpperY)), 20); math.Abs(got-expectedUpperY) > 1.2 {
		t.Errorf("full upper bar centre y = %.2f, want %.2f (off by %.2f px)", got, expectedUpperY, got-expectedUpperY)
	}

	// Tiles of the same key.Size grid must land on the same positions and
	// agree with the full-page raster without seams.
	tileRect := image.Rect(120, 700, 632, 1212)
	tile, err := engine.Render(t.Context(), doc, render.Key{Document: 1, Page: 0, Size: size, Tile: tileRect}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := findRow(tile, 280, int(math.Round(expectedLowerY-float64(tileRect.Min.Y))), 15); math.Abs(got+float64(tileRect.Min.Y)-expectedLowerY) > 1.2 {
		t.Errorf("tile lower bar global centre y = %.2f, want %.2f", got+float64(tileRect.Min.Y), expectedLowerY)
	}
	compareWithFull(t, full, tile, tileRect)

	// Adjacent tiles along an arbitrary boundary must not shift against each
	// other relative to key.Size either.
	rightTileRect := image.Rect(tileRect.Max.X, tileRect.Min.Y, tileRect.Max.X+512, tileRect.Max.Y)
	rightTile, err := engine.Render(t.Context(), doc, render.Key{Document: 1, Page: 0, Size: size, Tile: rightTileRect}, false)
	if err != nil {
		t.Fatal(err)
	}
	compareWithFull(t, full, rightTile, rightTileRect)

	// Viewer quarter-turn rotation keeps the mapping aligned with RotatePagePoint.
	rotSize := image.Pt(1183, 837)
	rotFull, err := engine.Render(t.Context(), doc, render.Key{Document: 1, Page: 0, Rotation: 1, Size: rotSize}, false)
	if err != nil {
		t.Fatal(err)
	}
	// PDF y = 200 is at unrotated v = 0.76247 from top; after 90 deg CW u' = 1 - v.
	expectedX := (1 - (842.0-200.0)/842.0) * float64(rotSize.X)
	var samples [][3]float64
	for x := int(expectedX) - 20; x <= int(expectedX)+20; x++ {
		samples = append(samples, [3]float64{float64(x), 0, darknessAt(rotFull, x, 400)})
	}
	cx, ok := darkCentroid1D(samples)
	if !ok || math.Abs(cx-expectedX) > 1.5 {
		t.Errorf("rotated bar centre x = %.2f (found=%v), want %.2f", cx, ok, expectedX)
	}
	rotTileRect := image.Rect(250, 100, 762, 612)
	rotTile, err := engine.Render(t.Context(), doc, render.Key{Document: 1, Page: 0, Rotation: 1, Size: rotSize, Tile: rotTileRect}, false)
	if err != nil {
		t.Fatal(err)
	}
	compareWithFull(t, rotFull, rotTile, rotTileRect)
}

func compareWithFull(t *testing.T, full, part *image.RGBA, r image.Rectangle) {
	t.Helper()
	// Compare interior pixels away from tile edges so crop rounding cannot
	// masquerade as a seam, and away from expected edges inside the page.
	var total float64
	count := 0
	for y := 4; y < part.Bounds().Dy()-4; y++ {
		for x := 4; x < part.Bounds().Dx()-4; x++ {
			fx, fy := r.Min.X+x, r.Min.Y+y
			if fx < 4 || fy < 4 || fx >= full.Bounds().Dx()-4 || fy >= full.Bounds().Dy()-4 {
				continue
			}
			total += math.Abs(darknessAt(part, x, y) - darknessAt(full, fx, fy))
			count++
		}
	}
	if count == 0 {
		t.Fatal("no overlapping pixels to compare")
	}
	if mean := total / float64(count); mean > 4 {
		t.Errorf("tile %v differs from full-page raster by mean %.2f darkness", r, mean)
	}
}

func TestRenderCancellationBeforeWork(t *testing.T) {
	engine := testEngine(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := engine.Render(ctx, nil, render.Key{}, false); err == nil {
		t.Fatal("cancelled context should fail before touching the document")
	}
}
