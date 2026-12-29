package pdf

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func rgbOf(c style.Color) [3]uint8 {
	return [3]uint8{c.R, c.G, c.B}
}

func TestPageToneFollowsTheTheme(t *testing.T) {
	if tone := ToneOf(ui.LightTheme()); tone.Dark {
		t.Fatal("the light theme must leave page pixels as drawn")
	}
	tone := ToneOf(ui.DarkTheme())
	if !tone.Dark || tone.Paper == tone.Ink {
		t.Fatalf("dark theme tone = %+v, want distinct paper and ink", tone)
	}
	if tone := ToneOf(nil); tone.Dark {
		t.Fatal("a nil theme must leave page pixels as drawn")
	}
}

func TestApplyPageToneInvertsLuminance(t *testing.T) {
	tone := ToneOf(ui.DarkTheme())
	pixels := &image.RGBA{
		Pix: []byte{
			255, 255, 255, 255, // paper
			0, 0, 0, 255, // ink
			0, 0, 0, 0, // transparent padding
			200, 10, 10, 255, // a colored pixel
		},
		Stride: 16,
		Rect:   image.Rect(0, 0, 4, 1),
	}
	before := append([]byte(nil), pixels.Pix...)
	applyPageTone(pixels, tone)
	at := func(i int) [3]uint8 {
		return [3]uint8{pixels.Pix[i*4], pixels.Pix[i*4+1], pixels.Pix[i*4+2]}
	}
	if got, want := pageLuminance(at(0)), pageLuminance(rgbOf(tone.Paper)); got < want-1 || got > want+1 {
		t.Errorf("white paper luminance %d, want the theme paper %d", got, want)
	}
	if got, want := pageLuminance(at(1)), pageLuminance(rgbOf(tone.Ink)); got < want-1 || got > want+1 {
		t.Errorf("black ink luminance %d, want the theme ink %d", got, want)
	}
	if got := at(2); got != [3]uint8{0, 0, 0} {
		t.Errorf("transparent padding changed to %v", got)
	}
	original := pageLuminance([3]uint8{before[12], before[13], before[14]})
	if got := pageLuminance(at(3)); got <= original {
		t.Errorf("colored pixel luminance %d did not rise from %d", got, original)
	}
	if pixels.Pix[15] != 255 {
		t.Error("alpha changed")
	}

	plain := &image.RGBA{Pix: append([]byte(nil), before...), Stride: 16, Rect: image.Rect(0, 0, 4, 1)}
	applyPageTone(plain, PageTone{})
	if string(plain.Pix) != string(before) {
		t.Error("the zero tone must leave pixels untouched")
	}
}

func TestDarkAppearanceRetonesRenderedPages(t *testing.T) {
	v, view, updates := newTestView(t, 420, 700)
	id := v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool {
		return v.document == id && v.cache[0].frame != nil && len(v.wanted) == 0
	})
	light := v.cache[0].frame
	if light.key.Dark {
		t.Fatal("a light-appearance raster is marked dark")
	}
	page := v.layout.page(0)
	corner := image.Pt(int(page.X+page.W*0.8), int(page.Y+page.H/2))
	if got := view.Image().RGBAAt(corner.X, corner.Y); got.R < 250 || got.G < 250 || got.B < 250 {
		t.Fatalf("the light appearance no longer paints white paper: %v", got)
	}

	view.SetDark(true)
	if !v.tone.Dark {
		t.Fatal("the dark appearance did not set the page tone")
	}
	await(t, updates, view, func() bool {
		return v.cache[0].frame != nil && v.cache[0].frame != light && v.cache[0].frame.key.Dark
	})
	if v.storeRasterResult(light.key, light, nil) {
		t.Fatal("a raster of the old tone was accepted after the appearance changed")
	}
	if got := view.Image().RGBAAt(corner.X, corner.Y); pageLuminance([3]uint8{got.R, got.G, got.B}) > 128 {
		t.Errorf("the page still paints white paper in the dark appearance: %v", got)
	}
}

func TestDarkAppearanceFromLoadUsesTone(t *testing.T) {
	v, view, updates := newTestView(t, 420, 700)
	view.SetDark(true)
	id := v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool {
		return v.document == id && v.cache[0].frame != nil && len(v.wanted) == 0
	})
	if !v.cache[0].frame.key.Dark {
		t.Fatal("a document first shown in the dark appearance requested a light raster")
	}
	if !v.layout.dark {
		t.Fatal("the layout lost the dark page tone while measuring the document")
	}
	page := v.layout.page(0)
	corner := image.Pt(int(page.X+page.W*0.8), int(page.Y+page.H/2))
	if got := view.Image().RGBAAt(corner.X, corner.Y); pageLuminance([3]uint8{got.R, got.G, got.B}) > 128 {
		t.Errorf("the page renders white paper when the dark appearance is on at load: %v", got)
	}
}

// newToneTestView is newTestView with an application-chosen page tone.
func newToneTestView(t *testing.T, width, height float32, tone func(*ui.Theme) PageTone) (*Viewer, *ui.Tester, <-chan func()) {
	t.Helper()
	updates := make(chan func(), 12)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	t.Cleanup(func() { closeTestViewer(v, updates) })
	v.options.PageTone = tone
	view := ui.NewTester(func() { v.View() }, width, height)
	t.Cleanup(func() { assertCleanTester(t, view) })
	view.Frame()
	return v, view, updates
}

// The application's page tone overrides the window appearance: pages tone on
// demand in a light window, and return to normal when the choice changes.
func TestPageToneOptionOverridesTheme(t *testing.T) {
	invert := ui.NewSignal(true)
	darkTone := PageTone{Dark: true, Paper: style.Hex("#18191D"), Ink: style.Hex("#E5E7EB")}
	v, view, updates := newToneTestView(t, 420, 700, func(theme *ui.Theme) PageTone {
		if invert.Get() {
			return darkTone
		}
		return ToneOf(theme)
	})
	id := v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool {
		return v.document == id && v.cache[0].frame != nil && len(v.wanted) == 0
	})
	if !v.tone.Dark || v.tone != darkTone {
		t.Fatalf("tone = %+v in a light window, want the application's dark tone", v.tone)
	}
	tinted := v.cache[0].frame
	if !tinted.key.Dark {
		t.Fatal("a page toned on demand is marked with the light raster key")
	}
	page := v.layout.page(0)
	corner := image.Pt(int(page.X+page.W*0.8), int(page.Y+page.H/2))
	if got := view.Image().RGBAAt(corner.X, corner.Y); pageLuminance([3]uint8{got.R, got.G, got.B}) > 128 {
		t.Errorf("the page still paints white paper while toned on demand: %v", got)
	}

	invert.Set(false)
	view.Frame()
	await(t, updates, view, func() bool {
		return v.cache[0].frame != nil && v.cache[0].frame != tinted && !v.cache[0].frame.key.Dark
	})
	if v.tone.Dark {
		t.Fatal("the page tone stayed on after the application turned it off")
	}
	if v.storeRasterResult(tinted.key, tinted, nil) {
		t.Fatal("a raster of the old tone was accepted after the application changed the tone")
	}
	if got := view.Image().RGBAAt(corner.X, corner.Y); got.R < 250 || got.G < 250 || got.B < 250 {
		t.Errorf("the page no longer paints white paper after the tone turned off: %v", got)
	}
}

// The application's page tone can leave pages as drawn in a dark window.
func TestPageToneOptionLeavesDarkPagesNormal(t *testing.T) {
	v, view, updates := newToneTestView(t, 420, 700, func(*ui.Theme) PageTone {
		return PageTone{}
	})
	view.SetDark(true)
	id := v.LoadBytes(t.Context(), samplePDF(2), OpenDocument)
	await(t, updates, view, func() bool {
		return v.document == id && v.cache[0].frame != nil && len(v.wanted) == 0
	})
	if v.tone.Dark || v.layout.dark || v.cache[0].frame.key.Dark {
		t.Fatal("pages were toned in a dark window although the application kept them normal")
	}
	page := v.layout.page(0)
	corner := image.Pt(int(page.X+page.W*0.8), int(page.Y+page.H/2))
	if got := view.Image().RGBAAt(corner.X, corner.Y); got.R < 250 || got.G < 250 || got.B < 250 {
		t.Errorf("the page lost its white paper in a dark window: %v", got)
	}
}
