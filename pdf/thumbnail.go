package pdf

import (
	"context"
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// Thumbnail pixel widths keep a preview large enough to read and small enough
// for a sidebar list, clamped after the display scale multiplies the DIP width.
const (
	minThumbnailWidth = 16
	maxThumbnailWidth = 1024
)

// ThumbnailResult is one page preview of the displayed document.
type ThumbnailResult struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	// Page is the one-based page number of the preview.
	Page int
	// Bitmap is nil when the request was retired or rendering failed.
	Bitmap *ui.Bitmap
	Err    error
}

// thumbnailJob renders one page preview off the window thread.
type thumbnailJob struct {
	ctx    context.Context
	page   int
	width  int
	tone   PageTone
	result ThumbnailResult
	apply  func(ThumbnailResult)
}

// ReadThumbnail schedules a preview of the one-based page at width DIPs and
// calls onResult on the window thread. One preview is rendered at a time: a
// newer request, a load, Clear or Close retires the request before it.
// It returns zero if the viewer is closed, loading or without a document, the
// page is out of range, the context is already canceled, or the callback is nil.
func (v *Viewer) ReadThumbnail(ctx context.Context, page, width int, onResult func(ThumbnailResult)) uint64 {
	if v.closed || v.cancelLoad != nil || v.document == 0 || ctx.Err() != nil || onResult == nil {
		return 0
	}
	if page < 1 || page > len(v.pages) || width <= 0 {
		return 0
	}
	widthPx := int(math.Round(float64(width) * v.scale))
	widthPx = max(minThumbnailWidth, min(maxThumbnailWidth, widthPx))
	v.cancelThumbnailRequest()
	ctx, v.cancelThumbnail = context.WithCancel(ctx)
	v.thumbnailID++
	job := &thumbnailJob{ctx: ctx, page: page - 1, width: widthPx, tone: v.tone, apply: onResult,
		result: ThumbnailResult{RequestGeneration: v.thumbnailID, DisplayedGeneration: v.document, Page: page}}
	w := v.worker
	w.mu.Lock()
	w.thumbnail = job
	w.mu.Unlock()
	w.signal()
	return v.thumbnailID
}

func (v *Viewer) cancelThumbnailRequest() {
	if v.cancelThumbnail != nil {
		v.cancelThumbnail()
		v.cancelThumbnail = nil
	}
}

func (v *Viewer) readThumbnail(e *engine, doc *document, job *thumbnailJob) {
	var pixels *image.RGBA
	var err error
	if doc != nil && doc.ID == job.result.DisplayedGeneration && job.ctx.Err() == nil {
		pixels, err = v.renderThumbnail(e, doc, job)
	}
	if job.ctx.Err() != nil {
		return
	}
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.thumbnailID != job.result.RequestGeneration || v.document != job.result.DisplayedGeneration {
			return false
		}
		v.cancelThumbnailRequest()
		job.result.Err = err
		if err == nil && pixels != nil {
			job.result.Bitmap = ui.NewBitmap(pixels)
		}
		job.apply(job.result)
		return true
	})
}

// renderThumbnail rasterizes one page at the requested pixel width in its
// intrinsic orientation, so the caller learns the page aspect with the preview.
func (v *Viewer) renderThumbnail(e *engine, doc *document, job *thumbnailJob) (*image.RGBA, error) {
	if job.page < 0 || job.page >= len(doc.Pages) {
		return nil, nil
	}
	size := doc.Pages[job.page]
	if size.Width <= 0 || size.Height <= 0 {
		// Reader-backed documents are sized lazily.
		var err error
		size, err = e.ReadPageSize(job.ctx, doc, job.page, true)
		if err != nil {
			return nil, err
		}
	}
	height := max(1, int(math.Round(float64(job.width)*float64(size.Height)/float64(size.Width))))
	key := rasterKey{Document: doc.ID, Page: job.page, Size: image.Pt(job.width, height), Dark: job.tone.Dark}
	frame, err := renderFrame(e, job.ctx, doc, key, false, job.tone)
	if err != nil || frame == nil {
		return nil, err
	}
	return frame.pixels, nil
}
