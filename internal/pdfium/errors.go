// Package pdfium is the GoGoPDF adapter over go-pdfium's multi_threaded
// worker pool. It is a rewrite (not a copy) of the mygo-pdf in-process bridge:
// every PDFium call goes through a worker process.
package pdfium

import "errors"

// MaxPDFBytes is the maximum size of a PDF accepted by the viewer loaders.
const MaxPDFBytes = 256 << 20

const maxPages = 100_000

var (
	// ErrUnsupported indicates that a feature is missing from PDFium.
	ErrUnsupported = errors.New("unsupported PDF feature")
	// ErrLibrary indicates that the viewer could not locate or load PDFium.
	ErrLibrary = errors.New("cannot load PDFium")
	// ErrInvalidPDF indicates that the input could not be loaded as a PDF.
	ErrInvalidPDF = errors.New("invalid PDF")
	// ErrPassword indicates that a required password is missing or incorrect.
	ErrPassword = errors.New("PDF requires a password")
	// ErrNotProtected indicates that a document was expected to have a
	// security handler and has none.
	ErrNotProtected = errors.New("PDF is not password protected")
	// ErrLimit indicates that a PDF exceeds the input size or page count limit.
	ErrLimit = errors.New("PDF exceeds resource limits")
)
