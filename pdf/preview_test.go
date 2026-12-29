package pdf

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"
	"time"

	"github.com/RungePei/GoGoPDF/internal/layout"
	"github.com/RungePei/GoGoPDF/internal/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A scroll in progress must not spend rendering time on tiles that the next
// event will discard; only pages that have no bitmap at all get a preview.
func TestScrollDefersTilesUntilSettled(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	view.SetScale(2)
	v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool {
		return v.document != 0 && v.State().Render == RenderReady
	})
	v.SetZoom(2)
	view.Frame()
	if len(v.tileKeys) == 0 {
		t.Fatal("a zoomed page has no tiles to defer")
	}
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	before := v.scrollY
	for range 4 {
		view.Scroll(ui.Point{X: 450, Y: 350}, 0, 1000)
		if len(v.wanted) > 0 {
			break
		}
	}
	if v.scrollY == before {
		t.Fatalf("the scroll did not move the viewport: %v", v.scrollY)
	}
	if !v.scrollGesture.active() {
		t.Fatal("a user scroll did not start a scroll gesture")
	}
	if len(v.wanted) == 0 {
		t.Fatal("pages without bitmaps still need previews while scrolling")
	}
	for _, key := range v.wanted {
		if !key.Tile.Empty() {
			t.Fatalf("scrolling requested tile %v instead of a page preview", key)
		}
	}
	view.Advance(scrollSettleDelay + time.Millisecond)
	if v.scrollGesture.active() {
		t.Fatal("the scroll gesture did not settle")
	}
	if !slices.ContainsFunc(v.wanted, func(key rasterKey) bool { return !key.Tile.Empty() }) {
		t.Fatalf("the settled viewport did not request tiles: %v", v.wanted)
	}
}

func TestWorkerKeepsVisibleRasterWhenOnlyTilesChange(t *testing.T) {
	page := rasterKey{Document: 1, Page: 0, Size: image.Pt(1600, 1600)}
	tile := rasterKey{Document: 1, Page: 0, Size: image.Pt(1600, 1600), Tile: image.Rect(0, 0, 512, 512)}
	w := &worker{wake: make(chan struct{}, 1)}
	w.submitPages([]rasterKey{page}, rasterKey{}, 1, nil)
	task := w.next()
	if task.page != page || task.ctx == nil || task.background {
		t.Fatalf("expected the visible page raster to be in flight, got %+v", task)
	}
	w.submitPages([]rasterKey{tile, page}, rasterKey{}, 1, nil)
	if task.ctx.Err() != nil {
		t.Fatal("a changed tile list canceled the visible page raster")
	}
	w.submitPages([]rasterKey{tile}, rasterKey{}, 1, nil)
	if !errors.Is(task.ctx.Err(), context.Canceled) {
		t.Fatalf("a visible raster left the demand without being canceled: %v", task.ctx.Err())
	}
}

func TestEvictedPagePaintsRetainedPreview(t *testing.T) {
	v := &Viewer{
		width: 900, height: 700, zoom: 1, scale: 2, fit: FitPage, document: 1, gap: 12,
		cache: make(map[int]cachedPage), tiles: make(map[rasterKey]cachedPage),
		worker: &worker{wake: make(chan struct{}, 1)},
	}
	v.pages = []pageSize{{Width: 300, Height: 430}}
	v.layout = fitLayout(layout.NewGeometry(v.pages), v.viewport())
	view := ui.NewTester(func() { v.View() }, 900, 700)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.SetScale(2)
	view.Frame()
	key := v.layout.rasterKey(v.document, 0, render.FullPageResolution(v.scale))
	pixels := image.NewRGBA(image.Rectangle{Max: key.Region().Size()})
	blue := color.RGBA{B: 255, A: 255}
	draw.Draw(pixels, pixels.Bounds(), image.NewUniform(blue), image.Point{}, draw.Src)
	if !v.applyRasterResult(key, &pageFrame{key: key, pixels: pixels}, nil) {
		t.Fatalf("the visible page raster %v was not requested (wanted %v)", key, v.wanted)
	}
	if len(v.previews) == 0 || v.cache[0].frame == nil {
		t.Fatalf("frame=%t previews=%d after the page raster", v.cache[0].frame != nil, len(v.previews))
	}
	v.removePage(0)
	if v.cache[0].frame != nil {
		t.Fatal("the page frame was not evicted")
	}
	v.redraw()
	view.Frame()
	if got := view.Image().RGBAAt(2*450, 2*350); got != blue {
		t.Fatalf("evicted page paints %v, want the retained preview %v", got, blue)
	}
}

func TestPagePlaceholderPaintsWithoutImages(t *testing.T) {
	v := &Viewer{
		width: 900, height: 700, zoom: 1, scale: 2, document: 1, gap: 12,
		cache: make(map[int]cachedPage), tiles: make(map[rasterKey]cachedPage),
		worker: &worker{wake: make(chan struct{}, 1)},
	}
	v.pages = []pageSize{{Width: 300, Height: 430}}
	v.layout = fitLayout(layout.NewGeometry(v.pages), v.viewport())
	view := ui.NewTester(func() { v.View() }, 900, 700)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.SetScale(2)
	view.Frame()
	ref := ui.NewTester(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Background(s.Palette.Surface))
	}, 16, 16)
	t.Cleanup(func() { assertCleanTester(t, ref) })
	ref.Frame()
	want := ref.Image().RGBAAt(8, 8)
	if got := view.Image().RGBAAt(2*450, 2*350); got != want {
		t.Fatalf("a page without images paints %v, want the theme surface %v", got, want)
	}
}
