package pdf

import (
	"container/list"
	"image"
	"math"

	"github.com/RungePei/GoGoPDF/internal/render"
	"github.com/egoist/mygo/ui"
)

// previewSide bounds the longest side of a retained page preview.
const previewSide = 256

// pagePreview is a downsampled copy of a rendered page kept outside the
// whole-page bitmap budget. It stands in for a page whose bitmap was evicted or
// never arrived, so scrolling back does not start from a hole.
type pagePreview struct {
	document uint64
	rotation int
	size     image.Point
	bitmap   *ui.Bitmap
	bytes    int
	recency  *list.Element
}

func (v *Viewer) rememberPreview(frame *pageFrame) {
	if frame.solid || frame.pixels == nil || !frame.key.Tile.Empty() {
		return
	}
	size := previewSize(frame.key.Region().Size())
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	if v.previews == nil {
		v.previews = make(map[int]pagePreview)
	}
	page := frame.key.Page
	if old, ok := v.previews[page]; ok {
		v.previewOrder.Remove(old.recency)
		v.previewBytes -= old.bytes
	}
	pixels := downsample(frame.pixels, size)
	entry := pagePreview{
		document: frame.key.Document,
		rotation: frame.key.Rotation,
		size:     frame.key.Size,
		bitmap:   ui.NewBitmap(pixels),
		bytes:    len(pixels.Pix),
	}
	entry.recency = v.previewOrder.PushFront(page)
	v.previews[page] = entry
	v.previewBytes += entry.bytes
	v.trimPreviews()
}

// preview returns the retained stand-in for a page, or nil when it belongs to
// another document or rotation.
func (v *Viewer) preview(page int) *ui.Bitmap {
	entry, ok := v.previews[page]
	if !ok || entry.document != v.document || entry.rotation != v.rotation {
		return nil
	}
	return entry.bitmap
}

func (v *Viewer) trimPreviews() {
	for v.previewBytes > render.PreviewBudget && v.previewOrder.Len() > 0 {
		back := v.previewOrder.Back()
		page := back.Value.(int)
		entry := v.previews[page]
		v.previewOrder.Remove(back)
		delete(v.previews, page)
		v.previewBytes -= entry.bytes
	}
}

func (v *Viewer) clearPreviews() {
	clear(v.previews)
	v.previewOrder.Init()
	v.previewBytes = 0
}

func previewSize(size image.Point) image.Point {
	longest := max(size.X, size.Y)
	if longest <= previewSide {
		return size
	}
	factor := float64(previewSide) / float64(longest)
	return image.Pt(
		max(1, int(math.Round(float64(size.X)*factor))),
		max(1, int(math.Round(float64(size.Y)*factor))),
	)
}

// downsample copies src into a size image by point sampling. A stand-in only has
// to show the page's shape and content, so the cheapest filter is enough.
func downsample(src *image.RGBA, size image.Point) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: size})
	bounds := src.Bounds()
	for y := range size.Y {
		sy := bounds.Min.Y + y*bounds.Dy()/size.Y
		row := dst.PixOffset(0, y)
		for x := range size.X {
			sx := bounds.Min.X + x*bounds.Dx()/size.X
			at := src.PixOffset(sx, sy)
			copy(dst.Pix[row+4*x:row+4*x+4], src.Pix[at:at+4])
		}
	}
	return dst
}
