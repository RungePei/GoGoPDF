package pdf

import (
	"context"
	"math"
	"testing"
	"time"
)

// TestReadThumbnailRejectsInvalidRequests covers the checks that keep a
// preview request from reaching the worker, so an empty viewer, a stale page
// or a canceled caller cannot schedule rendering.
func TestReadThumbnailRejectsInvalidRequests(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	id := v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	rejected := func(ThumbnailResult) { t.Error("a rejected request delivered a preview") }
	for _, tc := range []struct {
		name  string
		page  int
		width int
		on    func(ThumbnailResult)
	}{
		{name: "no callback", page: 1, width: 80},
		{name: "zero width", page: 1, width: 0, on: rejected},
		{name: "page zero", page: 0, width: 80, on: rejected},
		{name: "page past the end", page: 4, width: 80, on: rejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := v.ReadThumbnail(t.Context(), tc.page, tc.width, tc.on); got != 0 {
				t.Fatalf("request returned generation %d, want 0", got)
			}
		})
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := v.ReadThumbnail(canceled, 1, 80, rejected); got != 0 {
		t.Fatalf("canceled request returned generation %d, want 0", got)
	}
	v.Clear()
	view.Frame()
	if got := v.ReadThumbnail(t.Context(), 1, 80, rejected); got != 0 {
		t.Fatalf("request without a document returned generation %d, want 0", got)
	}
}

// TestReadThumbnailSupersedesPendingPreview covers the generation guard: a
// newer request retires the pending one, so only the last preview a reader
// asked for is delivered, at the page's aspect.
func TestReadThumbnailSupersedesPendingPreview(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	id := v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })

	var first ThumbnailResult
	var firstCalls int
	var second ThumbnailResult
	var secondCalls int
	request := v.ReadThumbnail(t.Context(), 1, 80, func(r ThumbnailResult) { firstCalls++; first = r })
	next := v.ReadThumbnail(t.Context(), 2, 80, func(r ThumbnailResult) { secondCalls++; second = r })
	if request == 0 || next != request+1 {
		t.Fatalf("generations = %d and %d, want consecutive non-zero ones", request, next)
	}
	await(t, updates, view, func() bool { return secondCalls > 0 })
	if firstCalls != 0 {
		t.Errorf("a superseded preview was delivered: %+v", first)
	}
	if second.RequestGeneration != next || second.DisplayedGeneration != id || second.Page != 2 || second.Err != nil {
		t.Fatalf("unexpected preview result: %+v", second)
	}
	if second.Bitmap == nil {
		t.Fatal("the preview has no bitmap")
	}
	width := max(minThumbnailWidth, min(maxThumbnailWidth, int(math.Round(80*v.scale))))
	height := max(1, int(math.Round(float64(width)*430/300)))
	if w, h := second.Bitmap.Size(); w != width || h != height {
		t.Errorf("preview size = %dx%d, want %dx%d", w, h, width, height)
	}
}

// TestReadThumbnailConsumesDeliveredPreview covers that the worker takes a
// preview job off its queue: after delivery the retired job stays consumed,
// so the worker idles for new work instead of running the canceled preview
// again in a loop.
func TestReadThumbnailConsumesDeliveredPreview(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	id := v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })

	var delivered ThumbnailResult
	var calls int
	v.ReadThumbnail(t.Context(), 1, 80, func(r ThumbnailResult) { calls++; delivered = r })
	await(t, updates, view, func() bool { return calls > 0 })
	if delivered.RequestGeneration == 0 || delivered.Err != nil || delivered.Bitmap == nil {
		t.Fatalf("unexpected preview result: generation %d, err %v, bitmap %v", delivered.RequestGeneration, delivered.Err, delivered.Bitmap != nil)
	}
	v.worker.mu.Lock()
	queued := v.worker.thumbnail
	v.worker.mu.Unlock()
	if queued != nil {
		t.Fatal("the worker kept a delivered preview queued")
	}
}

// TestReadThumbnailDropsPreviewOfClearedDocument covers the document guard: a
// preview that arrives after the document went away is not delivered.
func TestReadThumbnailDropsPreviewOfClearedDocument(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	id := v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })

	var delivered int
	v.ReadThumbnail(t.Context(), 3, 80, func(ThumbnailResult) { delivered++ })
	v.Clear()
	view.Frame()
	quiet := time.After(300 * time.Millisecond)
drain:
	for {
		select {
		case apply := <-updates:
			apply()
			view.Frame()
		case <-quiet:
			break drain
		}
	}
	if delivered != 0 {
		t.Fatal("a preview of the cleared document was delivered")
	}
}
