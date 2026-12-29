package pdf

import (
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PageTone is the surface tone rendered pages are mapped onto: the page's
// white becomes Paper and its black becomes Ink, inverting luminance while
// keeping hue. The colors are concrete, as [ui.Theme.Resolve] returns them.
// The zero value leaves pages as the document draws them.
type PageTone struct {
	Dark       bool
	Paper, Ink style.Color
}

// ToneOf returns the page tone of theme: the dark appearance maps page white
// onto the theme background and page black onto the theme text, so the page
// follows the window instead of keeping a white sheet on a dark canvas. A
// light or nil theme leaves pages as the document draws them.
func ToneOf(theme *ui.Theme) PageTone {
	if theme == nil || !theme.Dark {
		return PageTone{}
	}
	return PageTone{Dark: true, Paper: theme.Resolve(theme.Background), Ink: theme.Resolve(theme.Text)}
}

func pageLuminance(c [3]uint8) int {
	return (2126*int(c[0]) + 7152*int(c[1]) + 722*int(c[2]) + 5000) / 10000
}

// applyPageTone rewrites a rendered page for a dark tone in place. It inverts
// luminance while keeping hue: a pixel's luminance moves from the page's own
// black to white scale onto the tone's ink to paper scale, so the page's white
// paper becomes the tone's paper color and its black the ink color.
func applyPageTone(pixels *image.RGBA, tone PageTone) {
	if !tone.Dark {
		return
	}
	paper := pageLuminance([3]uint8{tone.Paper.R, tone.Paper.G, tone.Paper.B})
	ink := pageLuminance([3]uint8{tone.Ink.R, tone.Ink.G, tone.Ink.B})
	span := ink - paper
	pix := pixels.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		r, g, b := int(pix[i]), int(pix[i+1]), int(pix[i+2])
		y := (2126*r + 7152*g + 722*b + 5000) / 10000
		if y == 0 {
			pix[i], pix[i+1], pix[i+2] = tone.Ink.R, tone.Ink.G, tone.Ink.B
			continue
		}
		target := paper + (255-y)*span/255
		if target < 0 {
			target = 0
		}
		pix[i] = scaledChannel(r, target, y)
		pix[i+1] = scaledChannel(g, target, y)
		pix[i+2] = scaledChannel(b, target, y)
	}
}

func scaledChannel(c, target, y int) uint8 {
	v := (c*target + y/2) / y
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// setTone applies the page tone the viewer renders pages in. The tone is part
// of every raster key, so a change retires every cached raster: cached pages
// are dropped instead of showing the other tone until the new ones arrive.
func (v *Viewer) setTone(tone PageTone) bool {
	if v.tone == tone {
		return false
	}
	v.tone = tone
	v.layout.dark = tone.Dark
	if v.worker != nil {
		v.worker.setTone(tone)
	}
	if len(v.pages) == 0 {
		return false
	}
	v.stopZoomGesture()
	v.clearTiles()
	v.clearPreviews()
	for page := range v.cache {
		v.removePage(page)
	}
	v.recency.Init()
	v.cacheSize = 0
	v.setRasterDemand(nil, -1, 0, nil)
	return true
}

// pageTone returns the page tone for the window's theme: the application's
// own decision when [Options.PageTone] is set, and otherwise the tone of the
// theme itself, which tones pages only in the dark appearance.
func (v *Viewer) pageTone(theme *ui.Theme) PageTone {
	if v.options.PageTone != nil {
		return v.options.PageTone(theme)
	}
	return ToneOf(theme)
}
