package render

import (
	"image"
	"math"
)

const (
	BitmapBudget   = 24 << 20
	TileBudget     = 40 << 20
	MaxTileBudget  = 128 << 20
	MetadataBudget = 8 << 20
	PreviewBudget  = 8 << 20
	PageMetadata   = 1 << 20
	maxPagePixels  = 4_000_000
	// maxPreviewPixels bounds a preview bitmap at 8 MiB, which keeps a native
	// resolution preview affordable on 2x displays for common page sizes.
	maxPreviewPixels = 2_000_000
	maxSide          = 4096
)

// TileCacheBudget returns the tile cache budget for a viewport of width x height
// DIPs at raster scale. Small viewports keep the baseline TileBudget floor, while
// large high-DPI windows scale up to MaxTileBudget so tiles stay at native
// display resolution instead of downsampling.
func TileCacheBudget(width, height float32, scale float64) int {
	w, h := float64(width), float64(height)
	if !(w > 0 && h > 0 && scale > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) || math.IsInf(scale, 0) {
		return TileBudget
	}
	want := w * h * scale * scale * 4 * 2.5
	if want >= float64(MaxTileBudget) {
		return MaxTileBudget
	}
	if want <= float64(TileBudget) {
		return TileBudget
	}
	return int(math.Ceil(want))
}

// PageSize holds the page dimensions in PDF points before viewer rotation.
type PageSize struct{ Width, Height float32 }

// Key identifies a raster for one document generation.
type Key struct {
	Document uint64
	Page     int
	Rotation int
	Size     image.Point
	Tile     image.Rectangle
	// Dark marks a raster toned for the dark appearance. Page pixels follow
	// the window's appearance, so it is part of the raster's identity.
	Dark bool
}

func (key Key) Region() image.Rectangle {
	if key.Tile.Empty() {
		return image.Rectangle{Max: key.Size}
	}
	return key.Tile
}

// VisibleBitmapBudget reserves part of the whole-page cache for prefetching.
const VisibleBitmapBudget = BitmapBudget * 3 / 4

// PageResolution sets the scale and pixel limit for a whole-page bitmap.
type PageResolution struct {
	scale      float64
	pixelLimit int
}

// FullPageResolution applies a display scale and the whole-page pixel limit.
func FullPageResolution(scale float64) PageResolution {
	return PageResolution{scale: scale, pixelLimit: maxPagePixels}
}

// PreviewResolution sets a prefetched or stand-in page's scale in the display
// scale the raster will be shown at. At or below 100% zoom the preview renders
// at native device resolution, so a page that arrives from prefetch or scroll
// is already sharp; the whole-page refinement then finds nothing to upgrade.
// Above 100% zoom a whole page at device resolution grows with the square of
// the zoom, so the preview keeps the page-points scale it had before and the
// refinement replaces it after the gesture settles. The pixel limit still
// bounds the bitmap either way.
func PreviewResolution(zoom float32, scale float64) PageResolution {
	rasterScale := min(scale, 1/float64(zoom))
	if zoom <= 1 {
		rasterScale = scale
	}
	return PageResolution{scale: rasterScale, pixelLimit: maxPreviewPixels}
}

// FallbackResolution also limits a preview to its share of the visible-page budget.
func FallbackResolution(zoom float32, scale float64, budgetBytes int) PageResolution {
	resolution := PreviewResolution(zoom, scale)
	// Allow half the page budget for an existing RGBA bitmap during replacement.
	resolution.pixelLimit = min(resolution.pixelLimit, budgetBytes/8)
	return resolution
}

// Size returns the raster dimensions for a fitted page.
func (resolution PageResolution) Size(width, height float32) image.Point {
	return rasterSize(float64(width)*resolution.scale, float64(height)*resolution.scale, resolution.pixelLimit)
}

func rasterSize(width, height float64, pixelLimit int) image.Point {
	factor := min(1, maxSide/max(width, height), math.Sqrt(float64(pixelLimit)/(width*height)))
	w := max(1, int(math.Round(width*factor)))
	h := max(1, int(math.Round(height*factor)))
	if w*h > pixelLimit {
		if w > h {
			w = max(1, pixelLimit/h)
		} else {
			h = max(1, pixelLimit/w)
		}
	}
	return image.Pt(w, h)
}
