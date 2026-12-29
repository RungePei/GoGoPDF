package main

import (
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

// The page tone preferences: whether PDF pages follow the app colors, and
// whether they are inverted by hand while they do not.
const (
	pdfFollowPreference = "pdfFollow"
	pdfDarkPreference   = "pdfDark"
)

// The temporary page tones the toolbar shows while its choice differs from
// the page tone settings.
const (
	pdfTonePreviewNone   = -1
	pdfTonePreviewNormal = 0
	pdfTonePreviewDark   = 1
)

// savedPDFFollow reports whether PDF pages follow the app colors. They follow
// them while nothing was kept.
func savedPDFFollow() bool {
	var stored bool
	if !preferences.Get(pdfFollowPreference, &stored) {
		return true
	}
	return stored
}

// savedPDFDark reports whether pages were inverted by hand. Pages start
// normal while nothing was kept.
func savedPDFDark() bool {
	var stored bool
	if !preferences.Get(pdfDarkPreference, &stored) {
		return false
	}
	return stored
}

// rememberPDFTone keeps the PDF page tone choices for the next launches. Tests
// replace it to observe the choices without writing the user's preferences.
var rememberPDFTone = func(follow, dark bool) {
	_ = preferences.Set(pdfFollowPreference, follow)
	_ = preferences.Set(pdfDarkPreference, dark)
}

// setPDFFollow applies whether PDF pages follow the app colors and keeps the
// choice. Turning following off returns pages to normal until the toolbar
// inverts them by hand. The settings choice takes over from any temporary
// toolbar tone.
func (d *demo) setPDFFollow(follow bool) {
	d.pdfFollow.Set(follow)
	if !follow {
		d.pdfDark.Set(false)
	}
	d.pdfTonePreview.Set(pdfTonePreviewNone)
	rememberPDFTone(follow, d.pdfDark.Peek())
}

// togglePDFTone temporarily flips the tone of PDF pages without changing the
// page tone settings or their kept values. Once the flip returns pages to the
// tone the settings choose, the temporary choice ends and the settings decide
// again.
func (d *demo) togglePDFTone() {
	theme := ui.Current().Theme()
	next := !d.pdfToneDark(theme)
	if next == d.settingsToneDark(theme) {
		d.pdfTonePreview.Set(pdfTonePreviewNone)
		return
	}
	if next {
		d.pdfTonePreview.Set(pdfTonePreviewDark)
	} else {
		d.pdfTonePreview.Set(pdfTonePreviewNormal)
	}
}

// settingsToneDark reports whether pages are toned by the page tone settings
// alone: they follow the theme's dark appearance while they follow the app,
// and take the manual inversion otherwise.
func (d *demo) settingsToneDark(theme *ui.Theme) bool {
	if d.pdfFollow.Get() {
		return theme != nil && theme.Dark
	}
	return d.pdfDark.Get()
}

// pdfToneDark reports whether pages are toned as shown: the toolbar's
// temporary tone decides while one is set, and the settings otherwise.
func (d *demo) pdfToneDark(theme *ui.Theme) bool {
	switch d.pdfTonePreview.Get() {
	case pdfTonePreviewDark:
		return true
	case pdfTonePreviewNormal:
		return false
	}
	return d.settingsToneDark(theme)
}

// darkPageTone is the dark tone pages take: the dark appearance's palette, so
// inverted pages read the same whatever appearance the window shows.
func darkPageTone() pdf.PageTone {
	return pdf.PageTone{Dark: true, Paper: darkPalette.background, Ink: darkPalette.textPrimary}
}

// pageTone picks the tone rendered pages take for the window's theme. The
// viewer calls it inside a UI binding, so the page tone signals and the theme
// are tracked and a change retones the pages.
func (d *demo) pageTone(theme *ui.Theme) pdf.PageTone {
	switch d.pdfTonePreview.Get() {
	case pdfTonePreviewDark:
		return darkPageTone()
	case pdfTonePreviewNormal:
		return pdf.PageTone{}
	}
	if d.pdfFollow.Get() {
		return pdf.ToneOf(theme)
	}
	if !d.pdfDark.Get() {
		return pdf.PageTone{}
	}
	return darkPageTone()
}
