package pdf

import (
	"bytes"
	"image"

	"github.com/RungePei/GoGoPDF/internal/pdfium"
	"github.com/RungePei/GoGoPDF/internal/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MaxPDFBytes is the maximum size of a PDF passed to a viewer load method.
const MaxPDFBytes = pdfium.MaxPDFBytes

var (
	// ErrUnsupported indicates an unsupported platform or a feature missing from PDFium.
	ErrUnsupported = pdfium.ErrUnsupported
	// ErrLibrary indicates that the viewer could not locate or load PDFium.
	ErrLibrary = pdfium.ErrLibrary
	// ErrInvalidPDF indicates that the input could not be loaded as a PDF.
	ErrInvalidPDF = pdfium.ErrInvalidPDF
	// ErrPassword indicates that a required password is missing or incorrect.
	// Use [errors.Is] to detect it and retry with [LoadOptions.Password].
	ErrPassword = pdfium.ErrPassword
	// ErrNotProtected indicates that a document has no security handler.
	ErrNotProtected = pdfium.ErrNotProtected
	// ErrLimit indicates that a PDF exceeds the input size or page count limit.
	ErrLimit = pdfium.ErrLimit
)

type (
	engine      = pdfium.Engine
	document    = pdfium.Document
	pageSize    = render.PageSize
	pageLink    = pdfium.Link
	geometry    = pdfium.Geometry
	textPoint   = pdfium.TextPoint
	textRange   = pdfium.TextRange
	rasterKey   = render.Key
	Permissions = pdfium.Permissions
)

type pageFrame struct {
	key        rasterKey
	bitmap     *ui.Bitmap
	pixels     *image.RGBA
	solid      bool
	solidColor s.Color
}

// detectSolidRGBA reports whether every pixel in pix shares the same opaque RGBA
// value. Matching tiles are painted as solid fills without allocating a GPU
// texture or consuming tile cache bytes.
func detectSolidRGBA(pix []byte) (s.Color, bool) {
	if len(pix) < 4 || len(pix)%4 != 0 || pix[3] != 0xff {
		return s.Color{}, false
	}
	// Compare at a 32-byte stride so SIMD memequal loads stay aligned on arm64 and amd64.
	stride := min(32, len(pix))
	for i := 4; i < stride; i += 4 {
		if pix[i] != pix[0] || pix[i+1] != pix[1] || pix[i+2] != pix[2] || pix[i+3] != pix[3] {
			return s.Color{}, false
		}
	}
	if len(pix) > stride && !bytes.Equal(pix[stride:], pix[:len(pix)-stride]) {
		return s.Color{}, false
	}
	return s.RGB(pix[0], pix[1], pix[2]), true
}

func resourceEngine(path string) (*engine, error) {
	return pdfium.LoadEngine(path)
}

// Shutdown closes the shared PDFium worker pool. Call it once before the
// application exits; a later load starts a new pool.
func Shutdown() error { return pdfium.Shutdown() }
