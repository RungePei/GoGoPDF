package pdfium

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/RungePei/GoGoPDF/internal/render"
	gopdfium "github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// Document is an open PDF document and its measured page sizes. It belongs to
// the single Engine instance that opened it; all its handles stay on that
// worker instance until Close.
type Document struct {
	ID    uint64
	Pages []render.PageSize

	inst   gopdfium.Pdfium
	handle references.FPDF_DOCUMENT

	// Permissions is what the security handler allows this session, read
	// when the document opens.
	Permissions Permissions

	copyAllowed bool
	accessible  bool

	release func()

	contentAreas map[int]Rect

	// sourcePath or sourceData identify the original bytes of the document so
	// read-only operations that must not touch the displayed document (native
	// annotation reading and export) can open a private copy.
	sourcePath string
	sourceData []byte
}

// OpenBytes opens data as a PDF. The worker copies the bytes while the call
// runs, so the caller may reuse the slice afterwards.
func (e *Engine) OpenBytes(ctx context.Context, id uint64, data []byte, password string) (*Document, error) {
	if len(data) == 0 {
		return nil, ErrInvalidPDF
	}
	if len(data) > MaxPDFBytes {
		return nil, ErrLimit
	}
	if strings.ContainsRune(password, 0) {
		return nil, fmt.Errorf("%w: password contains NUL", ErrInvalidPDF)
	}
	doc, err := e.open(ctx, id, &requests.OpenDocument{File: &data}, password, false)
	if err != nil {
		return nil, err
	}
	doc.sourceData = data
	return doc, nil
}

// OpenPath opens a PDF that PDFium reads from path itself (FPDF_LoadDocument).
// Nothing is copied: the bytes stay out of the Go heap and out of the worker
// RPC, which is what makes large documents cheap to open. The file must stay
// readable and unchanged until Close, because PDFium keeps its own handle and
// reads objects lazily. A path PDFium cannot open fails with ErrInvalidPDF, so
// a caller that also holds the bytes may fall back to OpenReader.
func (e *Engine) OpenPath(ctx context.Context, id uint64, path, password string) (*Document, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPDF, err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, fmt.Errorf("%w: %s is not a readable PDF file", ErrInvalidPDF, path)
	}
	if info.Size() > MaxPDFBytes {
		return nil, ErrLimit
	}
	if strings.ContainsRune(password, 0) {
		return nil, fmt.Errorf("%w: password contains NUL", ErrInvalidPDF)
	}
	// Lazy page sizes: ReadPageSize measures pages as the viewport demands them.
	doc, err := e.open(ctx, id, &requests.OpenDocument{FilePath: &path}, password, true)
	if err != nil {
		return nil, err
	}
	doc.sourcePath = path
	return doc, nil
}

// OpenReader opens a PDF from an io.ReaderAt. go-pdfium's multi_threaded
// OpenDocument only accepts an io.ReadSeeker, so the reader is copied into
// memory the same way go-pdfium reads a FileReader.
func (e *Engine) OpenReader(ctx context.Context, id uint64, reader io.ReaderAt, size int64, password string, release func()) (*Document, error) {
	if reader == nil || size <= 0 {
		if release != nil {
			release()
		}
		return nil, ErrInvalidPDF
	}
	if size > MaxPDFBytes {
		if release != nil {
			release()
		}
		return nil, ErrLimit
	}
	if strings.ContainsRune(password, 0) {
		if release != nil {
			release()
		}
		return nil, fmt.Errorf("%w: password contains NUL", ErrInvalidPDF)
	}
	data, err := readAllReaderAt(reader, size)
	if err != nil {
		if release != nil {
			release()
		}
		return nil, err
	}
	doc, err := e.open(ctx, id, &requests.OpenDocument{File: &data}, password, true)
	if err != nil {
		if release != nil {
			release()
		}
		return nil, err
	}
	doc.release = release
	doc.sourceData = data
	return doc, nil
}

// readAllReaderAt reads exactly size bytes. A ReadAt that reports io.EOF after
// delivering only part of the remaining data is a short read, like PDFium's
// own file callback treats it.
func readAllReaderAt(reader io.ReaderAt, size int64) ([]byte, error) {
	data := make([]byte, size)
	offset := int64(0)
	for offset < size {
		n, err := reader.ReadAt(data[offset:], offset)
		if n > 0 {
			offset += int64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				if offset == size {
					return data, nil
				}
				return nil, fmt.Errorf("%w: read PDF at byte %d: %v", io.ErrUnexpectedEOF, offset, err)
			}
			return nil, fmt.Errorf("read PDF at byte %d: %w", offset, err)
		}
		if n == 0 {
			return nil, fmt.Errorf("%w: read PDF at byte %d", io.ErrUnexpectedEOF, offset)
		}
	}
	return data, nil
}

func (e *Engine) open(ctx context.Context, id uint64, req *requests.OpenDocument, password string, lazy bool) (*Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inst, err := e.instance(ctx)
	if err != nil {
		return nil, err
	}
	if password != "" {
		req.Password = &password
	}
	resp, err := inst.OpenDocument(req)
	if err != nil {
		inst.Close()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if isPasswordError(err) || errors.Is(err, pdfiumerrors.ErrPassword) {
			return nil, fmt.Errorf("%w: %v", ErrPassword, err)
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalidPDF, err)
	}
	doc := &Document{ID: id, inst: inst, handle: resp.Document}
	if err := e.readPages(ctx, doc, lazy); err != nil {
		e.Close(doc)
		return nil, err
	}
	readPermissions(doc)
	return doc, nil
}

func (e *Engine) readPages(ctx context.Context, doc *Document, lazy bool) error {
	countResp, err := doc.inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.handle})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPDF, err)
	}
	count := countResp.PageCount
	if count <= 0 {
		return fmt.Errorf("%w: no pages", ErrInvalidPDF)
	}
	if count > maxPages {
		return fmt.Errorf("%w: %d pages", ErrLimit, count)
	}
	doc.Pages = make([]render.PageSize, count)
	if lazy {
		// Reader-backed documents are sized on demand (see ReadPageSize);
		// an all-zero slice marks the incremental geometry path.
		return nil
	}
	for i := range doc.Pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		size, err := e.readSize(doc, i)
		if err != nil {
			return err
		}
		doc.Pages[i] = size
	}
	return nil
}

func (e *Engine) readSize(doc *Document, index int) (render.PageSize, error) {
	resp, err := doc.inst.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: doc.handle, Index: index})
	if err != nil {
		return render.PageSize{}, fmt.Errorf("%w: cannot read dimensions of page %d: %v", ErrInvalidPDF, index+1, err)
	}
	size := render.PageSize{Width: float32(resp.Width), Height: float32(resp.Height)}
	if !validSize(size.Width) || !validSize(size.Height) {
		return render.PageSize{}, fmt.Errorf("%w: cannot read dimensions of page %d", ErrInvalidPDF, index+1)
	}
	return size, nil
}

func validSize(size float32) bool {
	return size >= 0.01 && size <= 1_000_000
}

// ReadPageSize measures one page, used for incremental page-size indexes.
func (e *Engine) ReadPageSize(ctx context.Context, doc *Document, index int, background bool) (render.PageSize, error) {
	if err := ctx.Err(); err != nil {
		return render.PageSize{}, err
	}
	if index < 0 || index >= len(doc.Pages) {
		return render.PageSize{}, fmt.Errorf("%w: page %d out of range", ErrInvalidPDF, index+1)
	}
	return e.readSize(doc, index)
}

// Close releases the document handle and returns its worker instance to the
// pool. It is nil-safe: the viewer's worker goroutine defers e.Close(doc)
// before an engine exists.
func (e *Engine) Close(doc *Document) {
	if e == nil || doc == nil {
		return
	}
	if doc.handle != "" && doc.inst != nil {
		doc.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.handle})
	}
	if doc.inst != nil {
		doc.inst.Close()
	}
	if doc.release != nil {
		doc.release()
		doc.release = nil
	}
	doc.handle = ""
	doc.inst = nil
	doc.Pages = nil
}
