package pdf

import (
	"testing"

	"github.com/RungePei/GoGoPDF/internal/pdfium"
)

// characterNear accepts a press inside a glyph box or in the narrow gap beside
// one on the same line, and rejects a press out in the empty margins.
func TestCharacterNearAnchorsGapPresses(t *testing.T) {
	data := &geometry{Chars: []pdfium.Rect{
		{X: 0.10, Y: 0.20, W: 0.020, H: 0.020},
		{X: 0.125, Y: 0.20, W: 0.020, H: 0.020},
		{X: 0.40, Y: 0.60, W: 0.020, H: 0.020},
	}}
	cases := []struct {
		name string
		x, y float32
		want int
	}{
		{"inside first glyph", 0.105, 0.205, 0},
		{"inside second glyph", 0.130, 0.210, 1},
		{"kerning gap of the first line", 0.1235, 0.210, 1},
		{"gap beside the last glyph of a line", 0.148, 0.210, 1},
		{"above a glyph on the same column", 0.105, 0.195, 0},
		{"empty area between lines and columns", 0.30, 0.45, -1},
		{"far left margin", 0.02, 0.21, -1},
		{"far right margin", 0.90, 0.21, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := characterNear(data, tc.x, tc.y); got != tc.want {
				t.Errorf("characterNear(%v, %v) = %d, want %d", tc.x, tc.y, got, tc.want)
			}
		})
	}
	if got := characterNear(&geometry{}, 0.5, 0.5); got != -1 {
		t.Errorf("characterNear on an empty page = %d, want -1", got)
	}
}
