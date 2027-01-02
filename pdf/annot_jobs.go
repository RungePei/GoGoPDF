package pdf

import (
	"context"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/internal/pdfium"
)

// NativeExportReport aliases the native export report for callers of this
// package.
type (
	NativeExportReport = pdfium.NativeExportReport
	NativeExportItem   = pdfium.NativeExportItem
	NativeExportSkip   = pdfium.NativeExportSkip
)

// PageGeometriesResult is the coordinate frame of every page of a displayed
// document, read off the window thread.
type PageGeometriesResult struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Geometries          map[int]annot.PageGeometry
	Err                 error
}

// NativeAnnotationsResult lists the annotations stored in the displayed PDF
// document itself.
type NativeAnnotationsResult struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Annotations         []annot.NativeAnnotation
	Err                 error
}

// NativeExportResult reports what a native annotation export wrote and
// skipped, and where the exported copy was saved.
type NativeExportResult struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Report              pdfium.NativeExportReport
	Err                 error
}

type pageGeometriesJob struct {
	ctx    context.Context
	pages  int
	result PageGeometriesResult
	apply  func(PageGeometriesResult)
}

type nativeAnnotationsJob struct {
	ctx    context.Context
	result NativeAnnotationsResult
	apply  func(NativeAnnotationsResult)
}

type nativeExportJob struct {
	ctx         context.Context
	list        []annot.Annotation
	destination string
	result      NativeExportResult
	apply       func(NativeExportResult)
}

// markupRectRequest measures the rects of one markup annotation: indices are
// the rect's positions in the annotation's Geometry.Rects.
type markupRectRequest struct {
	id      string
	indices []int
	rects   []annot.Rect
}

type markupMetricsJob struct {
	ctx     context.Context
	request map[int][]markupRectRequest
	result  MarkupMetricsResult
	apply   func(MarkupMetricsResult)
}

// ReadPageGeometries computes the visible box and intrinsic rotation of every
// page and calls onResult on the window thread. A newer request, a load, Clear
// or Close retires the request before it. It returns zero when the viewer is
// closed, loading or without a document, the context is already canceled, or
// the callback is nil.
func (v *Viewer) ReadPageGeometries(ctx context.Context, onResult func(PageGeometriesResult)) uint64 {
	if v.closed || v.cancelLoad != nil || v.document == 0 || ctx.Err() != nil || onResult == nil {
		return 0
	}
	v.cancelPageGeometries()
	ctx, v.cancelGeometry = context.WithCancel(ctx)
	v.geometryID++
	job := &pageGeometriesJob{
		ctx: ctx, pages: len(v.pages), apply: onResult,
		result: PageGeometriesResult{RequestGeneration: v.geometryID, DisplayedGeneration: v.document},
	}
	w := v.worker
	w.mu.Lock()
	w.geometries = job
	w.mu.Unlock()
	w.signal()
	return v.geometryID
}

func (v *Viewer) cancelPageGeometries() {
	if v.cancelGeometry != nil {
		v.cancelGeometry()
		v.cancelGeometry = nil
	}
}

func (v *Viewer) readPageGeometries(e *engine, doc *document, job *pageGeometriesJob) {
	if job.ctx.Err() != nil || doc == nil || doc.ID != job.result.DisplayedGeneration {
		return
	}
	result := job.result
	result.Geometries = make(map[int]annot.PageGeometry, job.pages)
	for i := 0; i < job.pages; i++ {
		if job.ctx.Err() != nil {
			return
		}
		g, err := e.PageGeometry(job.ctx, doc, i)
		if err != nil {
			result.Err = err
			break
		}
		result.Geometries[i] = g
	}
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.geometryID != result.RequestGeneration || v.document != result.DisplayedGeneration {
			return false
		}
		if v.cancelGeometry != nil {
			v.cancelGeometry()
			v.cancelGeometry = nil
		}
		job.apply(result)
		return true
	})
}

// ReadNativeAnnotations reads the annotations stored in the PDF itself and
// calls onResult on the window thread. Reading never modifies the displayed
// document. A newer request, a load, Clear or Close retires the request.
func (v *Viewer) ReadNativeAnnotations(ctx context.Context, onResult func(NativeAnnotationsResult)) uint64 {
	if v.closed || v.cancelLoad != nil || v.document == 0 || ctx.Err() != nil || onResult == nil {
		return 0
	}
	v.cancelNativeRead()
	ctx, v.cancelNative = context.WithCancel(ctx)
	v.nativeID++
	job := &nativeAnnotationsJob{ctx: ctx, apply: onResult,
		result: NativeAnnotationsResult{RequestGeneration: v.nativeID, DisplayedGeneration: v.document}}
	w := v.worker
	w.mu.Lock()
	w.nativeRead = job
	w.mu.Unlock()
	w.signal()
	return v.nativeID
}

func (v *Viewer) cancelNativeRead() {
	if v.cancelNative != nil {
		v.cancelNative()
		v.cancelNative = nil
	}
}

func (v *Viewer) readNativeAnnotations(e *engine, doc *document, job *nativeAnnotationsJob) {
	if job.ctx.Err() != nil {
		return
	}
	result := job.result
	if doc == nil || doc.ID != result.DisplayedGeneration {
		return
	}
	read, err := e.ReadNativeAnnotations(job.ctx, doc)
	if job.ctx.Err() != nil {
		return
	}
	result.Annotations, result.Err = read, err
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.nativeID != result.RequestGeneration || v.document != result.DisplayedGeneration {
			return false
		}
		if v.cancelNative != nil {
			v.cancelNative()
			v.cancelNative = nil
		}
		job.apply(result)
		return true
	})
}

// ExportNativeAnnotations writes a copy of the displayed document with the
// supported annotations added as native PDF annotations to destination and
// calls onResult on the window thread. The displayed document and the
// original file are not modified. A newer request, a load, Clear or Close
// retires the request.
func (v *Viewer) ExportNativeAnnotations(ctx context.Context, list []annot.Annotation, destination string, onResult func(NativeExportResult)) uint64 {
	if v.closed || v.cancelLoad != nil || v.document == 0 || ctx.Err() != nil || onResult == nil {
		return 0
	}
	v.cancelNativeExport()
	ctx, v.cancelExport = context.WithCancel(ctx)
	v.exportID++
	copied := make([]annot.Annotation, len(list))
	for i, a := range list {
		copied[i] = a.Clone()
	}
	job := &nativeExportJob{ctx: ctx, list: copied, destination: destination, apply: onResult,
		result: NativeExportResult{RequestGeneration: v.exportID, DisplayedGeneration: v.document}}
	w := v.worker
	w.mu.Lock()
	w.nativeExport = job
	w.mu.Unlock()
	w.signal()
	return v.exportID
}

func (v *Viewer) cancelNativeExport() {
	if v.cancelExport != nil {
		v.cancelExport()
		v.cancelExport = nil
	}
}

func (v *Viewer) readNativeExport(e *engine, doc *document, job *nativeExportJob) {
	if job.ctx.Err() != nil {
		return
	}
	result := job.result
	if doc == nil || doc.ID != result.DisplayedGeneration {
		return
	}
	report, err := e.ExportNativeAnnotations(job.ctx, doc, job.list, job.destination)
	if job.ctx.Err() != nil {
		return
	}
	result.Report, result.Err = report, err
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.exportID != result.RequestGeneration || v.document != result.DisplayedGeneration {
			return false
		}
		if v.cancelExport != nil {
			v.cancelExport()
			v.cancelExport = nil
		}
		job.apply(result)
		return true
	})
}

func (v *Viewer) cancelAnnotationJobs() {
	v.cancelPageGeometries()
	v.cancelNativeRead()
	v.cancelNativeExport()
	v.cancelMarkupMetrics()
}

// readMarkupMetrics reads the drawing baselines of the requested markup rects
// off the worker. Every page is one engine call; a page whose read fails
// leaves its rects unmeasured, so their lines keep the fallback position.
func (v *Viewer) readMarkupMetrics(e *engine, doc *document, job *markupMetricsJob) {
	if job.ctx.Err() != nil || doc == nil || doc.ID != job.result.DisplayedGeneration {
		return
	}
	result := job.result
	result.Lines = make(map[string]map[int]markupLineMetric)
	for page, requests := range job.request {
		if job.ctx.Err() != nil {
			return
		}
		flat := make([]annot.Rect, 0, 8)
		for _, req := range requests {
			flat = append(flat, req.rects...)
		}
		metrics, err := e.ReadMarkupLineMetrics(job.ctx, doc, page, flat)
		if job.ctx.Err() != nil {
			return
		}
		if err != nil {
			result.Err = err
			break
		}
		at := 0
		for _, req := range requests {
			for k, index := range req.indices {
				lines := result.Lines[req.id]
				if lines == nil {
					lines = map[int]markupLineMetric{}
					result.Lines[req.id] = lines
				}
				lines[index] = markupLineMetric{Rect: req.rects[k], Line: metrics[at+k]}
			}
			at += len(req.indices)
		}
	}
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.markupID != result.RequestGeneration || v.document != result.DisplayedGeneration {
			return false
		}
		if v.cancelMarkup != nil {
			v.cancelMarkup()
			v.cancelMarkup = nil
		}
		job.apply(result)
		return true
	})
}
