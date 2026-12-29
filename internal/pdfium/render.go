package pdfium

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"math"

	"github.com/RungePei/GoGoPDF/internal/render"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// Render rasterizes the page described by key with go-pdfium's high level
// RenderPageInDPI. Tiles use RenderPageInDPI.Crop in page points so a toolbar
// zoom does not force a full-page bitmap. PDFium renders the intrinsic page
// rotation; the viewer's additional quarter turns are applied to the pixels.
func (e *Engine) Render(ctx context.Context, doc *Document, key render.Key, background bool) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if key.Page < 0 || key.Page >= len(doc.Pages) {
		return nil, fmt.Errorf("%w: page %d out of range", ErrInvalidPDF, key.Page+1)
	}
	turns := ((key.Rotation % 4) + 4) % 4
	size := doc.Pages[key.Page]
	if size.Width <= 0 || size.Height <= 0 {
		// Reader-backed documents are sized lazily; doc.Pages stays zero.
		var err error
		size, err = e.readSize(doc, key.Page)
		if err != nil {
			return nil, err
		}
	}
	if size.Width <= 0 || size.Height <= 0 || key.Size.X <= 0 || key.Size.Y <= 0 {
		return nil, fmt.Errorf("%w: empty page geometry", ErrInvalidPDF)
	}

	// Pick an integer DPI whose full-page raster is at least the requested size.
	var targetWidth float64
	if turns%2 == 0 {
		targetWidth = float64(key.Size.X) / float64(size.Width)
	} else {
		targetWidth = float64(key.Size.X) / float64(size.Height)
	}
	dpi := int(math.Ceil(targetWidth * 72))
	if dpi < 1 {
		dpi = 1
	}

	if key.Tile.Empty() {
		full, err := e.renderPageInDPI(ctx, doc, key.Page, dpi, nil)
		if err != nil {
			return nil, err
		}
		full = rotateRGBA(full, turns)
		return fitExact(full, key.Size), nil
	}

	if turns == 0 {
		scale := float64(dpi) / 72
		crop := &requests.RenderPageCrop{
			X:      float64(key.Tile.Min.X) / scale,
			Y:      float64(key.Tile.Min.Y) / scale,
			Width:  float64(key.Tile.Dx()) / scale,
			Height: float64(key.Tile.Dy()) / scale,
		}
		tile, err := e.renderPageInDPI(ctx, doc, key.Page, dpi, crop)
		if err != nil {
			return nil, err
		}
		// Apply any sub-pixel pixel difference from the point rounding.
		return fitExact(tile, key.Tile.Size()), nil
	}

	// For viewer rotations, map the tile back into the unrotated page, crop
	// that region with RenderPageInDPI.Crop and rotate the small result.
	unrotW, unrotH := key.Size.Y, key.Size.X
	if turns%2 == 0 {
		unrotW, unrotH = key.Size.X, key.Size.Y
	}
	src := inverseRotateRect(key.Tile, unrotW, unrotH, turns)
	scale := float64(dpi) / 72
	crop := &requests.RenderPageCrop{
		X:      float64(src.Min.X) / scale,
		Y:      float64(src.Min.Y) / scale,
		Width:  float64(src.Dx()) / scale,
		Height: float64(src.Dy()) / scale,
	}
	part, err := e.renderPageInDPI(ctx, doc, key.Page, dpi, crop)
	if err != nil {
		return nil, err
	}
	part = rotateRGBA(part, turns)
	return fitExact(part, key.Tile.Size()), nil
}

func (e *Engine) renderPageInDPI(ctx context.Context, doc *Document, page int, dpi int, crop *requests.RenderPageCrop) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h := doc.handle
	resp, err := doc.inst.RenderPageInDPI(&requests.RenderPageInDPI{
		Page:        requests.Page{ByIndex: &requests.PageByIndex{Document: doc.handle, Index: page}},
		DPI:         dpi,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		Document:    &h,
		Crop:        crop,
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalidPDF, err)
	}
	img := resp.Result.Image
	if img == nil {
		if rendered := resp.Result.RenderedImage; rendered != nil {
			img = imageToRGBA(rendered)
		}
	}
	resp.Cleanup()
	if img == nil {
		return nil, fmt.Errorf("%w: empty page render", ErrInvalidPDF)
	}
	return img, nil
}

func imageToRGBA(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok {
		return rgba
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// fitExact returns an RGBA image of exactly size, cropping or zero-padding the
// top-left corner. Ceil rounding in go-pdfium can leave one extra pixel row.
func fitExact(src *image.RGBA, size image.Point) *image.RGBA {
	if src.Bounds().Dx() == size.X && src.Bounds().Dy() == size.Y {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	return dst
}

func rotateRGBA(src *image.RGBA, turns int) *image.RGBA {
	turns = ((turns % 4) + 4) % 4
	if turns == 0 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if turns == 2 {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetRGBA(x, y, src.RGBAAt(w-1-x, h-1-y))
			}
		}
		return dst
	}
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	if turns == 1 {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetRGBA(h-1-y, x, src.RGBAAt(x, y))
			}
		}
		return dst
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.SetRGBA(y, w-1-x, src.RGBAAt(x, y))
		}
	}
	return dst
}

// inverseRotateRect maps a rectangle in the rotated output back to the
// unrotated page pixel space.
func inverseRotateRect(r image.Rectangle, outW, outH, turns int) image.Rectangle {
	switch turns {
	case 1:
		return image.Rect(r.Min.Y, outW-r.Max.X, r.Max.Y, outW-r.Min.X)
	case 2:
		return image.Rect(outW-r.Max.X, outH-r.Max.Y, outW-r.Min.X, outH-r.Min.Y)
	case 3:
		return image.Rect(outH-r.Max.Y, r.Min.X, outH-r.Min.Y, r.Max.X)
	default:
		return r
	}
}
