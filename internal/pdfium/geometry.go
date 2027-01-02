package pdfium

import (
	"context"
	"fmt"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// PageGeometry returns the coordinate frame of page index: the visible page
// box in PDF page user space (PDFium's page bounding box, which is the crop
// box when the page sets one and the media box otherwise) and the page's
// intrinsic /Rotate in clockwise quarter turns. Annotations store their
// geometry in this unrotated user space, so the geometry is what maps between
// saved coordinates and the viewer.
func (e *Engine) PageGeometry(ctx context.Context, doc *Document, index int) (annot.PageGeometry, error) {
	if err := ctx.Err(); err != nil {
		return annot.PageGeometry{}, err
	}
	if doc == nil {
		return annot.PageGeometry{}, ErrInvalidPDF
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return annot.PageGeometry{}, fmt.Errorf("%w: cannot read page %d: %v", ErrInvalidPDF, index+1, err)
	}
	defer e.closePage(doc, page)
	g, err := e.pageGeometry(doc, page)
	if err != nil {
		return annot.PageGeometry{}, fmt.Errorf("%w: cannot read geometry of page %d: %v", ErrInvalidPDF, index+1, err)
	}
	return g, nil
}

func (e *Engine) pageGeometry(doc *Document, page references.FPDF_PAGE) (annot.PageGeometry, error) {
	var g annot.PageGeometry
	// The bounding box is the visible page area. It can fail or come back
	// empty for malformed pages; the media box is the fallback.
	if resp, err := doc.inst.FPDF_GetPageBoundingBox(&requests.FPDF_GetPageBoundingBox{Page: requests.Page{ByReference: &page}}); err == nil {
		r := resp.Rect
		g = annot.PageGeometry{MinX: float64(r.Left), MinY: float64(r.Bottom), MaxX: float64(r.Right), MaxY: float64(r.Top)}.Normalized()
	}
	if !g.Valid() {
		resp, err := doc.inst.FPDFPage_GetMediaBox(&requests.FPDFPage_GetMediaBox{Page: requests.Page{ByReference: &page}})
		if err != nil {
			return annot.PageGeometry{}, err
		}
		g = annot.PageGeometry{MinX: float64(resp.Left), MinY: float64(resp.Bottom), MaxX: float64(resp.Right), MaxY: float64(resp.Top)}.Normalized()
		if !g.Valid() {
			return annot.PageGeometry{}, fmt.Errorf("empty page box")
		}
	}
	// FPDF_PAGE_ROTATION already counts clockwise quarter turns (0..3).
	if r, err := doc.inst.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: requests.Page{ByReference: &page}}); err == nil {
		g.Rotation = int(r.PageRotation) & 3
	}
	return g, nil
}
