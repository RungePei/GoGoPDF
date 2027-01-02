package pdfium

import (
	"context"
	"fmt"
	"image"
	"math"

	"github.com/RungePei/GoGoPDF/internal/render"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// Render rasterizes the page described by key with go-pdfium's high level
// RenderPageInDPI. Tiles use RenderPageInDPI.Crop in page points so a toolbar
// zoom does not force a full-page bitmap. PDFium renders the intrinsic page
// rotation; the viewer's additional quarter turns are applied to the pixels.
//
// RenderPageInDPI renders on an integer-DPI pixel grid (dpi/72 pixels per
// point), whereas the viewer stretches both full-page bitmaps and tiles onto
// the exact key.Size grid (key.Size.X pixels across pageW points, key.Size.Y
// down pageH points). Because key.Size comes from rounded layout dimensions,
// the two scales never match exactly; copying or cropping pixels without
// resampling would stretch page content by up to a pixel per ~120 points
// relative to the PDF-space overlays (text selection, markup, annotations).
// The raster is therefore resampled from the exact source box onto the
// requested target pixel grid.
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
	pageW, pageH := float64(size.Width), float64(size.Height)

	// Unrotated page points per axis in target raster pixels: with an odd
	// quarter turn key.Size.X spans the unrotated height and key.Size.Y the
	// unrotated width. Render at an integer DPI at least as dense as the
	// target grid so resampling only downsamples slightly.
	scaleX, scaleY := float64(key.Size.X)/pageW, float64(key.Size.Y)/pageH
	if turns%2 != 0 {
		scaleX, scaleY = float64(key.Size.Y)/pageW, float64(key.Size.X)/pageH
	}
	dpi := int(math.Ceil(max(scaleX, scaleY) * 72))
	if dpi < 1 {
		dpi = 1
	}

	if key.Tile.Empty() {
		full, err := e.renderPageInDPI(ctx, doc, key.Page, dpi, nil)
		if err != nil {
			return nil, err
		}
		full = rotateRGBA(full, turns)
		return resampleRGBA(full, 0, 0, float64(full.Bounds().Dx()), float64(full.Bounds().Dy()), key.Size.X, key.Size.Y), nil
	}

	// Map the tile's corners in viewer-rotated raster space to the bounding
	// box they occupy on the unrotated page, in points from the top-left of
	// PDFium's rendered (intrinsically rotated) page.
	u0 := float64(key.Tile.Min.X) / float64(key.Size.X)
	u1 := float64(key.Tile.Max.X) / float64(key.Size.X)
	v0 := float64(key.Tile.Min.Y) / float64(key.Size.Y)
	v1 := float64(key.Tile.Max.Y) / float64(key.Size.Y)
	minU, minV, maxU, maxV := unrotatedNormBounds(u0, v0, u1, v1, turns)
	ptX0, ptX1 := minU*pageW, maxU*pageW
	ptY0, ptY1 := minV*pageH, maxV*pageH
	crop := &requests.RenderPageCrop{
		X:      ptX0,
		Y:      ptY0,
		Width:  ptX1 - ptX0,
		Height: ptY1 - ptY0,
	}
	part, err := e.renderPageInDPI(ctx, doc, key.Page, dpi, crop)
	if err != nil {
		return nil, err
	}

	// In go-pdfium a cropped render draws the full page into RenderWidth x
	// RenderHeight pixels (ceil of points times dpi/72) shifted by
	// -OffsetX/-OffsetY (round of crop origin times dpi/72). Recover that
	// exact offset inside part so the point rounding of the crop edges and
	// the ceil of the full-page pixel size do not shift tile content relative
	// to the full-page key.Size grid.
	s := float64(dpi) / 72
	rw, rh := math.Ceil(pageW*s), math.Ceil(pageH*s)
	offX, offY := math.Round(ptX0*s), math.Round(ptY0*s)
	sx0 := ptX0*(rw/pageW) - offX
	sx1 := ptX1*(rw/pageW) - offX
	sy0 := ptY0*(rh/pageH) - offY
	sy1 := ptY1*(rh/pageH) - offY

	if turns == 0 {
		return resampleRGBA(part, sx0, sy0, sx1, sy1, key.Tile.Dx(), key.Tile.Dy()), nil
	}
	pw, ph := float64(part.Bounds().Dx()), float64(part.Bounds().Dy())
	rotated := rotateRGBA(part, turns)
	var bx0, by0, bx1, by1 float64
	switch turns {
	case 1:
		bx0, by0, bx1, by1 = ph-sy1, sx0, ph-sy0, sx1
	case 2:
		bx0, by0, bx1, by1 = pw-sx1, ph-sy1, pw-sx0, ph-sy0
	default: // turns == 3
		bx0, by0, bx1, by1 = sy0, pw-sx1, sy1, pw-sx0
	}
	return resampleRGBA(rotated, bx0, by0, bx1, by1, key.Tile.Dx(), key.Tile.Dy()), nil
}

// unrotatedNormBounds returns the axis-aligned bounding box, in normalized
// unrotated page coordinates (0..1 from the left and top), of the rectangle
// given by two normalized corners in viewer-rotated coordinates.
func unrotatedNormBounds(u0, v0, u1, v1 float64, turns int) (minU, minV, maxU, maxV float64) {
	corners := [4][2]float64{{u0, v0}, {u1, v0}, {u1, v1}, {u0, v1}}
	minU, minV = math.Inf(1), math.Inf(1)
	maxU, maxV = math.Inf(-1), math.Inf(-1)
	for _, c := range corners {
		u, v := c[0], c[1]
		switch turns {
		case 1: // forward: (u', v') = (1-v, u)
			u, v = v, 1-u
		case 2:
			u, v = 1-u, 1-v
		case 3: // forward: (u', v') = (v, 1-u)
			u, v = 1-v, u
		}
		minU, minV = math.Min(minU, u), math.Min(minV, v)
		maxU, maxV = math.Max(maxU, u), math.Max(maxV, v)
	}
	return minU, minV, maxU, maxV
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

// resampleRGBA resamples the continuous source box [x0,x1] x [y0,y1] of src
// into a w x h RGBA image. Pixel (i, j) of src covers [i, i+1] x [j, j+1] and
// destination pixel (x, y) samples the centre of its target interval at
// (x+0.5)/w, so an exact 1:1 box maps pixels bit-identically and a scaled box
// has no half-pixel or cumulative position shift. Bilinear weights are
// quantized to 8 bits for speed.
func resampleRGBA(src *image.RGBA, x0, y0, x1, y1 float64, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if src == nil || w <= 0 || h <= 0 || src.Bounds().Dx() == 0 || src.Bounds().Dy() == 0 {
		return dst
	}
	sb := src.Bounds()
	maxSX, maxSY := sb.Dx()-1, sb.Dy()-1
	sxScale, syScale := (x1-x0)/float64(w), (y1-y0)/float64(h)

	// Per-column source indices and 8-bit fractional weights computed once.
	x0Idx := make([]int, w)
	x1Idx := make([]int, w)
	txw := make([]int, w)
	for x := 0; x < w; x++ {
		fx := x0 + (float64(x)+0.5)*sxScale - 0.5
		ix := int(math.Floor(fx))
		t := int(math.Round((fx - float64(ix)) * 256))
		if t >= 256 {
			ix++
			t = 0
		}
		x0Idx[x] = min(max(ix, 0), maxSX) + sb.Min.X
		x1Idx[x] = min(max(ix+1, 0), maxSX) + sb.Min.X
		txw[x] = t
	}

	for y := 0; y < h; y++ {
		fy := y0 + (float64(y)+0.5)*syScale - 0.5
		iy := int(math.Floor(fy))
		ty := int(math.Round((fy - float64(iy)) * 256))
		if ty >= 256 {
			iy++
			ty = 0
		}
		y0i := min(max(iy, 0), maxSY) + sb.Min.Y
		y1i := min(max(iy+1, 0), maxSY) + sb.Min.Y
		row0 := y0i * src.Stride
		row1 := y1i * src.Stride
		dstRow := y * dst.Stride
		for x := 0; x < w; x++ {
			i00 := row0 + x0Idx[x]*4
			i10 := row0 + x1Idx[x]*4
			i01 := row1 + x0Idx[x]*4
			i11 := row1 + x1Idx[x]*4
			tx := txw[x]
			w00 := (256 - tx) * (256 - ty)
			w10 := tx * (256 - ty)
			w01 := (256 - tx) * ty
			w11 := tx * ty
			out := dstRow + x*4
			for c := 0; c < 4; c++ {
				sum := w00*int(src.Pix[i00+c]) + w10*int(src.Pix[i10+c]) +
					w01*int(src.Pix[i01+c]) + w11*int(src.Pix[i11+c])
				dst.Pix[out+c] = uint8((sum + 32768) >> 16)
			}
		}
	}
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
