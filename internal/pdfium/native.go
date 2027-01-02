package pdfium

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// NativeExportItem is one annotation written into an exported PDF copy.
type NativeExportItem struct {
	ID      string     `json:"id"`
	Page    int        `json:"page"`
	Type    annot.Type `json:"type"`
	Subtype string     `json:"subtype"`
}

// NativeExportSkip is one annotation left out of an exported PDF copy and why.
type NativeExportSkip struct {
	ID     string     `json:"id"`
	Page   int        `json:"page"`
	Type   annot.Type `json:"type"`
	Reason string     `json:"reason"`
}

// NativeExportReport describes what ExportNativeAnnotations wrote and skipped.
type NativeExportReport struct {
	Destination string             `json:"destination"`
	Exported    []NativeExportItem `json:"exported,omitempty"`
	Skipped     []NativeExportSkip `json:"skipped,omitempty"`
	Warnings    []string           `json:"warnings,omitempty"`
}

// openPrivateCopy opens a second handle to the same source bytes so an
// operation can mutate annotation objects (for example clearing appearance
// streams to read their colour) without changing the displayed document.
// The caller closes the returned document with Engine.Close.
func (e *Engine) openPrivateCopy(ctx context.Context, doc *Document) (*Document, error) {
	if doc == nil {
		return nil, ErrInvalidPDF
	}
	var req *requests.OpenDocument
	switch {
	case doc.sourcePath != "":
		path := doc.sourcePath
		req = &requests.OpenDocument{FilePath: &path}
	case len(doc.sourceData) > 0:
		data := doc.sourceData
		req = &requests.OpenDocument{File: &data}
	default:
		return nil, fmt.Errorf("%w: document source is unavailable", ErrInvalidPDF)
	}
	inst, err := e.instance(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := inst.OpenDocument(req)
	if err != nil {
		inst.Close()
		return nil, fmt.Errorf("%w: cannot open a private document copy: %v", ErrInvalidPDF, err)
	}
	return &Document{ID: doc.ID, inst: inst, handle: resp.Document, Pages: doc.Pages, sourcePath: doc.sourcePath, sourceData: doc.sourceData}, nil
}

// ReadNativeAnnotations reads the annotations stored in the document itself.
// It opens a private copy of the document so clearing an appearance stream to
// read the annotation colour never changes the displayed document. Only page
// annotations are reported; popups and links are reported as not importable.
func (e *Engine) ReadNativeAnnotations(ctx context.Context, doc *Document) ([]annot.NativeAnnotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrInvalidPDF
	}
	private, err := e.openPrivateCopy(ctx, doc)
	if err != nil {
		return nil, err
	}
	defer e.Close(private)
	var out []annot.NativeAnnotation
	for pageIndex := 0; pageIndex < len(doc.Pages); pageIndex++ {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		page, err := e.loadPage(private, pageIndex)
		if err != nil {
			continue
		}
		pageRef := requests.Page{ByReference: &page}
		countResp, err := private.inst.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: pageRef})
		if err != nil {
			e.closePage(private, page)
			continue
		}
		for i := 0; i < countResp.Count; i++ {
			if err := ctx.Err(); err != nil {
				e.closePage(private, page)
				return out, err
			}
			annRef, err := private.inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: pageRef, Index: i})
			if err != nil || annRef.Annotation == "" {
				continue
			}
			n := e.readNativeAnnotation(private, pageIndex, i, annRef.Annotation)
			private.inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: annRef.Annotation})
			out = append(out, n)
		}
		e.closePage(private, page)
	}
	return out, nil
}

func (e *Engine) readNativeAnnotation(doc *Document, page, index int, ref references.FPDF_ANNOTATION) annot.NativeAnnotation {
	n := annot.NativeAnnotation{Page: page, Index: index}
	subResp, err := doc.inst.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: ref})
	subtype := enums.FPDF_ANNOT_SUBTYPE_UNKNOWN
	if err == nil {
		subtype = subResp.Subtype
	}
	n.Subtype = nativeSubtypeName(subtype)

	if rectResp, err := doc.inst.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: ref}); err == nil {
		n.Geometry.Rects = []annot.Rect{rectFromFS(rectResp.Rect)}
	}
	if flags, err := doc.inst.FPDFAnnot_GetFlags(&requests.FPDFAnnot_GetFlags{Annotation: ref}); err == nil {
		n.Flags = uint(flags.Flags)
	}
	if content, err := doc.inst.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: ref, Key: "Contents"}); err == nil {
		n.Content = content.Value
	}
	if author, err := doc.inst.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: ref, Key: "T"}); err == nil {
		n.Author = author.Value
	}
	if ap, err := doc.inst.FPDFAnnot_GetAP(&requests.FPDFAnnot_GetAP{Annotation: ref, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL}); err == nil {
		n.HasAppearance = ap.Value != ""
	}

	typ, ok := annot.NativeType(n.Subtype)
	n.Type = typ
	if !ok {
		n.Reason = annot.NativeSkippedReason(n)
		return n
	}

	// Colour: an appearance stream makes PDFium refuse /C until the stream is
	// cleared, which is safe here because this is a private document copy.
	color, alpha, colorOK := e.readNativeColor(doc, ref, n.HasAppearance)
	style := annot.DefaultStyle(typ)
	if colorOK {
		style.Color = color
		if alpha > 0 {
			style.Opacity = float64(alpha) / 255
		} else {
			style.Opacity = 1
		}
	}
	if border, err := doc.inst.FPDFAnnot_GetBorder(&requests.FPDFAnnot_GetBorder{Annotation: ref}); err == nil && border.BorderWidth > 0 {
		style.Width = float64(border.BorderWidth)
	}
	n.Style = style

	rect := annot.Rect{}
	if len(n.Geometry.Rects) > 0 {
		rect = n.Geometry.Rects[0]
	}
	switch n.Type {
	case annot.Highlight, annot.Underline, annot.Strikeout:
		rects := e.readQuadPoints(doc, ref)
		if len(rects) > 0 {
			n.Geometry.Rects = rects
		}
	case annot.Rectangle, annot.Ellipse:
		// The single bounding rectangle already holds the shape.
	case annot.TextNote:
		anchor := annot.Point{X: (rect.Left + rect.Right) / 2, Y: (rect.Bottom + rect.Top) / 2}
		n.Geometry.Rects = nil
		n.Geometry.Anchor = &anchor
		if n.Content == "" {
			n.Content = ""
		}
	case annot.Line:
		if line, err := doc.inst.FPDFAnnot_GetLine(&requests.FPDFAnnot_GetLine{Annotation: ref}); err == nil {
			start := annot.Point{X: float64(line.Start.X), Y: float64(line.Start.Y)}
			end := annot.Point{X: float64(line.End.X), Y: float64(line.End.Y)}
			n.Geometry.Start, n.Geometry.End = &start, &end
		} else if n.Geometry.Rects[0].Width() > 0 || n.Geometry.Rects[0].Height() > 0 {
			// Keep the annotation usable even when /L is malformed: use the
			// rectangle diagonal.
			start := annot.Point{X: rect.Left, Y: rect.Bottom}
			end := annot.Point{X: rect.Right, Y: rect.Top}
			n.Geometry.Start, n.Geometry.End = &start, &end
		}
	case annot.Ink:
		n.Geometry.Rects = nil
		n.Geometry.Paths = e.readInkPaths(doc, ref)
	}

	// Validate the imported geometry through a temporary annotation.
	trial := annot.Annotation{ID: "pending", Page: page, Type: n.Type, Geometry: n.Geometry, Style: n.Style}
	if err := trial.Validate(); err != nil {
		n.Importable = false
		n.Reason = fmt.Sprintf("geometry is not supported: %v", err)
		return n
	}
	n.Importable = true
	return n
}

func (e *Engine) readNativeColor(doc *Document, ref references.FPDF_ANNOTATION, hasAppearance bool) (annot.Color, uint, bool) {
	inst := doc.inst
	if hasAppearance {
		// Ignore the result: some annotations have no AP and clearing is a
		// no-op, and this handle belongs to a private document copy.
		inst.FPDFAnnot_SetAP(&requests.FPDFAnnot_SetAP{Annotation: ref, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL, Value: nil})
	}
	col, err := inst.FPDFAnnot_GetColor(&requests.FPDFAnnot_GetColor{Annotation: ref, ColorType: enums.FPDFANNOT_COLORTYPE_Color})
	if err != nil {
		return annot.Color{}, 0, false
	}
	return annot.Color{R: clampByte(col.R), G: clampByte(col.G), B: clampByte(col.B)}, uint(col.A), true
}

func clampByte(v uint) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func (e *Engine) readQuadPoints(doc *Document, ref references.FPDF_ANNOTATION) []annot.Rect {
	countResp, err := doc.inst.FPDFAnnot_CountAttachmentPoints(&requests.FPDFAnnot_CountAttachmentPoints{Annotation: ref})
	if err != nil || countResp.Count == 0 {
		return nil
	}
	var rects []annot.Rect
	for i := uint64(0); i < countResp.Count; i++ {
		quad, err := doc.inst.FPDFAnnot_GetAttachmentPoints(&requests.FPDFAnnot_GetAttachmentPoints{Annotation: ref, Index: i})
		if err != nil {
			continue
		}
		q := quad.QuadPoints
		left := math.Min(math.Min(float64(q.X1), float64(q.X2)), math.Min(float64(q.X3), float64(q.X4)))
		right := math.Max(math.Max(float64(q.X1), float64(q.X2)), math.Max(float64(q.X3), float64(q.X4)))
		bottom := math.Min(math.Min(float64(q.Y1), float64(q.Y2)), math.Min(float64(q.Y3), float64(q.Y4)))
		top := math.Max(math.Max(float64(q.Y1), float64(q.Y2)), math.Max(float64(q.Y3), float64(q.Y4)))
		r := annot.Rect{Left: left, Bottom: bottom, Right: right, Top: top}
		if r.Width() > 0 && r.Height() > 0 {
			rects = append(rects, r)
		}
	}
	return rects
}

func (e *Engine) readInkPaths(doc *Document, ref references.FPDF_ANNOTATION) [][]annot.Point {
	countResp, err := doc.inst.FPDFAnnot_GetInkListCount(&requests.FPDFAnnot_GetInkListCount{Annotation: ref})
	if err != nil || countResp.Count == 0 {
		return nil
	}
	var paths [][]annot.Point
	for i := uint64(0); i < countResp.Count; i++ {
		pathResp, err := doc.inst.FPDFAnnot_GetInkListPath(&requests.FPDFAnnot_GetInkListPath{Annotation: ref, Index: i})
		if err != nil || len(pathResp.Path) < 2 {
			continue
		}
		pts := make([]annot.Point, len(pathResp.Path))
		for j, p := range pathResp.Path {
			pts[j] = annot.Point{X: float64(p.X), Y: float64(p.Y)}
		}
		paths = append(paths, pts)
	}
	return paths
}

func rectFromFS(r structs.FPDF_FS_RECTF) annot.Rect {
	return annot.Rect{
		Left:   math.Min(float64(r.Left), float64(r.Right)),
		Bottom: math.Min(float64(r.Bottom), float64(r.Top)),
		Right:  math.Max(float64(r.Left), float64(r.Right)),
		Top:    math.Max(float64(r.Bottom), float64(r.Top)),
	}
}

func nativeSubtypeName(subtype enums.FPDF_ANNOTATION_SUBTYPE) string {
	switch subtype {
	case enums.FPDF_ANNOT_SUBTYPE_TEXT:
		return "Text"
	case enums.FPDF_ANNOT_SUBTYPE_LINK:
		return "Link"
	case enums.FPDF_ANNOT_SUBTYPE_FREETEXT:
		return "FreeText"
	case enums.FPDF_ANNOT_SUBTYPE_LINE:
		return "Line"
	case enums.FPDF_ANNOT_SUBTYPE_SQUARE:
		return "Square"
	case enums.FPDF_ANNOT_SUBTYPE_CIRCLE:
		return "Circle"
	case enums.FPDF_ANNOT_SUBTYPE_POLYGON:
		return "Polygon"
	case enums.FPDF_ANNOT_SUBTYPE_POLYLINE:
		return "PolyLine"
	case enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT:
		return "Highlight"
	case enums.FPDF_ANNOT_SUBTYPE_UNDERLINE:
		return "Underline"
	case enums.FPDF_ANNOT_SUBTYPE_SQUIGGLY:
		return "Squiggly"
	case enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT:
		return "Strikeout"
	case enums.FPDF_ANNOT_SUBTYPE_STAMP:
		return "Stamp"
	case enums.FPDF_ANNOT_SUBTYPE_CARET:
		return "Caret"
	case enums.FPDF_ANNOT_SUBTYPE_INK:
		return "Ink"
	case enums.FPDF_ANNOT_SUBTYPE_POPUP:
		return "Popup"
	case enums.FPDF_ANNOT_SUBTYPE_FILEATTACHMENT:
		return "FileAttachment"
	case enums.FPDF_ANNOT_SUBTYPE_SOUND:
		return "Sound"
	case enums.FPDF_ANNOT_SUBTYPE_MOVIE:
		return "Movie"
	case enums.FPDF_ANNOT_SUBTYPE_WIDGET:
		return "Widget"
	case enums.FPDF_ANNOT_SUBTYPE_SCREEN:
		return "Screen"
	case enums.FPDF_ANNOT_SUBTYPE_PRINTERMARK:
		return "PrinterMark"
	case enums.FPDF_ANNOT_SUBTYPE_TRAPNET:
		return "TrapNet"
	case enums.FPDF_ANNOT_SUBTYPE_WATERMARK:
		return "Watermark"
	case enums.FPDF_ANNOT_SUBTYPE_THREED:
		return "3D"
	case enums.FPDF_ANNOT_SUBTYPE_RICHMEDIA:
		return "RichMedia"
	case enums.FPDF_ANNOT_SUBTYPE_XFAWIDGET:
		return "XFAWidget"
	case enums.FPDF_ANNOT_SUBTYPE_REDACT:
		return "Redact"
	default:
		return "Unknown"
	}
}

func nativeSubtypeEnum(name string) (enums.FPDF_ANNOTATION_SUBTYPE, bool) {
	switch name {
	case "Text":
		return enums.FPDF_ANNOT_SUBTYPE_TEXT, true
	case "Square":
		return enums.FPDF_ANNOT_SUBTYPE_SQUARE, true
	case "Circle":
		return enums.FPDF_ANNOT_SUBTYPE_CIRCLE, true
	case "Highlight":
		return enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT, true
	case "Underline":
		return enums.FPDF_ANNOT_SUBTYPE_UNDERLINE, true
	case "Strikeout":
		return enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT, true
	case "Ink":
		return enums.FPDF_ANNOT_SUBTYPE_INK, true
	default:
		return enums.FPDF_ANNOT_SUBTYPE_UNKNOWN, false
	}
}

// ExportNativeAnnotations writes a copy of the document to destination with
// the supported annotations added as native PDF annotations. The displayed
// document and the original file are never modified: a private copy of the
// source is opened, annotated and saved. Line and Arrow annotations cannot be
// created by PDFium and are listed in the report's Skipped slice instead of
// being approximated with another subtype.
func (e *Engine) ExportNativeAnnotations(ctx context.Context, doc *Document, list []annot.Annotation, destination string) (NativeExportReport, error) {
	report := NativeExportReport{Destination: destination}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if doc == nil {
		return report, ErrInvalidPDF
	}
	if strings.TrimSpace(destination) == "" {
		return report, fmt.Errorf("%w: empty destination", ErrInvalidPDF)
	}
	private, err := e.openPrivateCopy(ctx, doc)
	if err != nil {
		return report, err
	}
	defer e.Close(private)

	byPage := map[int][]annot.Annotation{}
	for _, a := range list {
		if a.Page < 0 || a.Page >= len(doc.Pages) {
			report.Skipped = append(report.Skipped, NativeExportSkip{ID: a.ID, Page: a.Page, Type: a.Type, Reason: "page is out of range"})
			continue
		}
		if _, ok := annot.NativeSubtype(a.Type); !ok {
			reason := "PDFium cannot create native annotations of this type"
			if a.Type == annot.Line {
				reason = "PDFium cannot create native Line annotations"
			} else if a.Type == annot.Arrow {
				reason = "Arrow annotations have no PDF annotation subtype"
			}
			report.Skipped = append(report.Skipped, NativeExportSkip{ID: a.ID, Page: a.Page, Type: a.Type, Reason: reason})
			continue
		}
		byPage[a.Page] = append(byPage[a.Page], a)
	}
	pages := make([]int, 0, len(byPage))
	for page := range byPage {
		pages = append(pages, page)
	}
	sort.Ints(pages)
	for _, pageIndex := range pages {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		page, err := e.loadPage(private, pageIndex)
		if err != nil {
			for _, a := range byPage[pageIndex] {
				report.Skipped = append(report.Skipped, NativeExportSkip{ID: a.ID, Page: a.Page, Type: a.Type, Reason: fmt.Sprintf("cannot load page: %v", err)})
			}
			continue
		}
		for _, a := range byPage[pageIndex] {
			subtypeName, _ := annot.NativeSubtype(a.Type)
			subtype, ok := nativeSubtypeEnum(subtypeName)
			if !ok {
				report.Skipped = append(report.Skipped, NativeExportSkip{ID: a.ID, Page: a.Page, Type: a.Type, Reason: "subtype is not supported for creation"})
				continue
			}
			item, warnings, err := e.addNativeAnnotation(private, pageRef(page), subtype, a)
			report.Warnings = append(report.Warnings, warnings...)
			if err != nil {
				report.Skipped = append(report.Skipped, NativeExportSkip{ID: a.ID, Page: a.Page, Type: a.Type, Reason: err.Error()})
				continue
			}
			item.ID, item.Page, item.Type, item.Subtype = a.ID, a.Page, a.Type, subtypeName
			report.Exported = append(report.Exported, item)
		}
		e.closePage(private, page)
	}
	if len(report.Exported) == 0 {
		// Still save a copy so the user gets the document; report the skips.
	}
	dest := destination
	if _, err := private.inst.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: private.handle, Flags: requests.SaveFlagNoIncremental, FilePath: &dest}); err != nil {
		return report, fmt.Errorf("%w: cannot save exported copy: %v", ErrInvalidPDF, err)
	}
	return report, nil
}

func pageRef(page references.FPDF_PAGE) requests.Page {
	return requests.Page{ByReference: &page}
}

// addNativeAnnotation creates one native annotation on page and fills its
// geometry, colour and contents. Warnings describe non-fatal limitations.
func (e *Engine) addNativeAnnotation(doc *Document, page requests.Page, subtype enums.FPDF_ANNOTATION_SUBTYPE, a annot.Annotation) (NativeExportItem, []string, error) {
	var warnings []string
	created, err := doc.inst.FPDFPage_CreateAnnot(&requests.FPDFPage_CreateAnnot{Page: page, Subtype: subtype})
	if err != nil || created.Annotation == "" {
		return NativeExportItem{}, warnings, fmt.Errorf("PDFium could not create the annotation: %v", err)
	}
	ref := created.Annotation
	rect := annotationExportRect(a)
	if rect.Width() <= 0 || rect.Height() <= 0 {
		return NativeExportItem{}, warnings, fmt.Errorf("annotation has an empty bounds")
	}
	if _, err := doc.inst.FPDFAnnot_SetRect(&requests.FPDFAnnot_SetRect{Annotation: ref, Rect: structs.FPDF_FS_RECTF{
		Left: float32(rect.Left), Top: float32(rect.Top), Right: float32(rect.Right), Bottom: float32(rect.Bottom),
	}}); err != nil {
		return NativeExportItem{}, warnings, fmt.Errorf("cannot set the annotation rectangle: %v", err)
	}
	opacity := uint(math.Round(clamp01(a.Style.Opacity) * 255))
	if _, err := doc.inst.FPDFAnnot_SetColor(&requests.FPDFAnnot_SetColor{
		Annotation: ref, ColorType: enums.FPDFANNOT_COLORTYPE_Color,
		R: uint(a.Style.Color.R), G: uint(a.Style.Color.G), B: uint(a.Style.Color.B), A: opacity,
	}); err != nil {
		warnings = append(warnings, fmt.Sprintf("%s: colour could not be applied: %v", a.ID, err))
	}
	if a.Content != "" {
		if _, err := doc.inst.FPDFAnnot_SetStringValue(&requests.FPDFAnnot_SetStringValue{Annotation: ref, Key: "Contents", Value: a.Content}); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: contents could not be applied: %v", a.ID, err))
		}
	}
	if a.Style.Width > 0 && a.Type != annot.Highlight && a.Type != annot.TextNote {
		if _, err := doc.inst.FPDFAnnot_SetBorder(&requests.FPDFAnnot_SetBorder{Annotation: ref, BorderWidth: float32(a.Style.Width)}); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: border width could not be applied: %v", a.ID, err))
		}
	}
	switch a.Type {
	case annot.Highlight, annot.Underline, annot.Strikeout:
		for _, r := range a.Geometry.Rects {
			r = r.Normalized()
			quad := structs.FPDF_FS_QUADPOINTSF{
				X1: float32(r.Left), Y1: float32(r.Top),
				X2: float32(r.Right), Y2: float32(r.Top),
				X3: float32(r.Left), Y3: float32(r.Bottom),
				X4: float32(r.Right), Y4: float32(r.Bottom),
			}
			if _, err := doc.inst.FPDFAnnot_AppendAttachmentPoints(&requests.FPDFAnnot_AppendAttachmentPoints{Annotation: ref, AttachmentPoints: quad}); err != nil {
				return NativeExportItem{}, warnings, fmt.Errorf("cannot set text markup quad points: %v", err)
			}
		}
	case annot.Ink:
		for _, path := range a.Geometry.Paths {
			if len(path) < 2 {
				continue
			}
			points := make([]structs.FPDF_FS_POINTF, len(path))
			for i, p := range path {
				points[i] = structs.FPDF_FS_POINTF{X: float32(p.X), Y: float32(p.Y)}
			}
			if _, err := doc.inst.FPDFAnnot_AddInkStroke(&requests.FPDFAnnot_AddInkStroke{Annotation: ref, Points: points}); err != nil {
				return NativeExportItem{}, warnings, fmt.Errorf("cannot add ink stroke: %v", err)
			}
		}
	case annot.TextNote:
		if _, err := doc.inst.FPDFAnnot_SetStringValue(&requests.FPDFAnnot_SetStringValue{Annotation: ref, Key: "Name", Value: "Comment"}); err != nil {
			// Optional appearance hint; the annotation stays valid without it.
		}
	}
	return NativeExportItem{}, warnings, nil
}

func annotationExportRect(a annot.Annotation) annot.Rect {
	if a.Type == annot.TextNote && a.Geometry.Anchor != nil {
		const size = 20.0
		return annot.Rect{
			Left: a.Geometry.Anchor.X - size/2, Right: a.Geometry.Anchor.X + size/2,
			Bottom: a.Geometry.Anchor.Y - size/2, Top: a.Geometry.Anchor.Y + size/2,
		}.Normalized()
	}
	return a.Geometry.Bounds().Normalized()
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 1
	}
	return math.Max(0, math.Min(1, v))
}
