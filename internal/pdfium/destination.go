package pdfium

import (
	"context"
	"math"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

type DestinationMode uint8

const (
	DestinationUnknown DestinationMode = iota
	DestinationXYZ
	DestinationFit
	DestinationFitH
	DestinationFitV
	DestinationFitR
	DestinationFitB
	DestinationFitBH
	DestinationFitBV
)

// Destination stores positions and bounds in normalized, rotated page coordinates.
type Destination struct {
	Mode       DestinationMode
	Area       Rect
	Position   Point
	HasX, HasY bool
	Scale      float32
}

func (e *Engine) destination(ctx context.Context, doc *Document, index int, dest references.FPDF_DEST) Destination {
	view, err := doc.inst.FPDFDest_GetView(&requests.FPDFDest_GetView{Dest: dest})
	if err != nil {
		return Destination{}
	}
	mode := int(view.DestView)
	if mode == 0 || mode > int(DestinationFitBV) {
		return Destination{}
	}
	result := Destination{Mode: DestinationMode(mode), Area: Rect{W: 1, H: 1}}
	if result.Mode == DestinationFit {
		return result
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return result
	}
	defer e.closePage(doc, page)
	boundsResp, err := doc.inst.FPDF_GetPageBoundingBox(&requests.FPDF_GetPageBoundingBox{Page: requests.Page{ByReference: &page}})
	if err != nil {
		return result
	}
	b := boundsResp.Rect
	bounds := pdfRect{left: b.Left, top: b.Top, right: b.Right, bottom: b.Bottom}
	params := view.Params
	count := len(params)
	var x, y float32
	var hasX, hasY bool
	switch result.Mode {
	case DestinationXYZ:
		loc, err := doc.inst.FPDFDest_GetLocationInPage(&requests.FPDFDest_GetLocationInPage{Dest: dest})
		if err == nil {
			if loc.X != nil {
				x, hasX = *loc.X, true
			}
			if loc.Y != nil {
				y, hasY = *loc.Y, true
			}
			if loc.Zoom != nil && finite(*loc.Zoom) && *loc.Zoom > 0 {
				result.Scale = *loc.Zoom
			}
		}
	case DestinationFitR:
		if count >= 4 && finite(params[0]) && finite(params[1]) && finite(params[2]) && finite(params[3]) &&
			params[0] < params[2] && params[1] < params[3] {
			if area := e.normalizedRect(doc, page, float64(params[0]), float64(params[3]), float64(params[2]), float64(params[1])); area.W > 0 && area.H > 0 {
				result.Area = area
			}
		}
	case DestinationFitH, DestinationFitBH:
		if count > 0 {
			y, hasY = params[0], true
		}
	case DestinationFitV, DestinationFitBV:
		if count > 0 {
			x, hasX = params[0], true
		}
	}
	if result.Mode >= DestinationFitB {
		result.Area = e.contentArea(ctx, doc, index, page)
	}
	result.Position, result.HasX, result.HasY = e.destinationPosition(doc, page, bounds, x, y, hasX && finite(x), hasY && finite(y))
	return result
}

func (e *Engine) destinationPosition(doc *Document, page references.FPDF_PAGE, bounds pdfRect, x, y float32, hasX, hasY bool) (Point, bool, bool) {
	if !hasX && !hasY {
		return Point{}, false, false
	}
	// Crop and rotation can swap which screen axis a PDF coordinate affects.
	x, y = min(bounds.right, max(bounds.left, x)), min(bounds.top, max(bounds.bottom, y))
	if !hasX {
		x = bounds.left
	}
	if !hasY {
		y = bounds.top
	}
	const extent = 1 << 16
	dx, dy, ok := e.pageToDevice(doc, page, float64(x), float64(y))
	x1, y1, ok1 := e.pageToDevice(doc, page, float64(bounds.left), float64(bounds.top))
	x2, y2, ok2 := e.pageToDevice(doc, page, float64(bounds.right), float64(bounds.top))
	if !ok || !ok1 || !ok2 {
		return Point{}, false, false
	}
	if x1 == x2 {
		hasX, hasY = hasY, hasX
	}
	dx = max(0, min(extent, dx))
	dy = max(0, min(extent, dy))
	_ = y1
	_ = y2
	return Point{X: float32(dx) / extent, Y: float32(dy) / extent}, hasX, hasY
}

func finite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func (e *Engine) contentArea(ctx context.Context, doc *Document, index int, page references.FPDF_PAGE) Rect {
	if area, ok := doc.contentAreas[index]; ok {
		return area
	}
	area := e.measureContentArea(ctx, doc, page)
	if len(doc.contentAreas) < 128 && ctx.Err() == nil {
		if doc.contentAreas == nil {
			doc.contentAreas = make(map[int]Rect)
		}
		doc.contentAreas[index] = area
	}
	return area
}

func (e *Engine) measureContentArea(ctx context.Context, doc *Document, page references.FPDF_PAGE) Rect {
	fallback := Rect{W: 1, H: 1}
	countResp, err := doc.inst.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: requests.Page{ByReference: &page}})
	if err != nil {
		return fallback
	}
	count := countResp.Count
	if count <= 0 || count > 4096 {
		return fallback
	}
	left, bottom := float32(math.Inf(1)), float32(math.Inf(1))
	right, top := -left, -bottom
	for index := 0; index < count; index++ {
		if ctx.Err() != nil {
			return fallback
		}
		objectResp, err := doc.inst.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: requests.Page{ByReference: &page}, Index: index})
		if err != nil || objectResp.PageObject == "" {
			return fallback
		}
		object := objectResp.PageObject
		if activeResp, err := doc.inst.FPDFPageObj_GetIsActive(&requests.FPDFPageObj_GetIsActive{PageObject: object}); err == nil && !activeResp.Active {
			continue
		}
		boundsResp, err := doc.inst.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: object})
		if err != nil {
			return fallback
		}
		l, b, r, t := boundsResp.Left, boundsResp.Bottom, boundsResp.Right, boundsResp.Top
		if !finite(l) || !finite(b) || !finite(r) || !finite(t) {
			return fallback
		}
		left, bottom, right, top = min(left, l), min(bottom, b), max(right, r), max(top, t)
	}
	if !finite(left) || left >= right || bottom >= top {
		return fallback
	}
	area := e.normalizedRect(doc, page, float64(left), float64(top), float64(right), float64(bottom))
	if area.W <= 0 || area.H <= 0 {
		return fallback
	}
	return area
}

var _ = enums.FPDF_PDFDEST_VIEW_XYZ
