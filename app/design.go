package main

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The design system's scales. Keep every app-level colour, spacing, radius
// and text size on these tokens instead of defining new ones in components.
const (
	space1 float32 = 4
	space2 float32 = 8
	space3 float32 = 12
	space4 float32 = 16
	space6 float32 = 24
	space8 float32 = 32

	radiusSmall   float32 = 4
	radiusControl float32 = 6
	radiusItem    float32 = 8
	radiusPanel   float32 = 12

	fontBody      float32 = 13
	fontSecondary float32 = 12
	fontTitle     float32 = 15
	fontHeading   float32 = 18

	iconToolbar float32 = 18
	iconNav     float32 = 20
	iconAction  float32 = 16
)

// Motion is deliberately short: enough to explain a state change without
// making the interface wait for it.
const motionDuration = 150 * time.Millisecond

// designTransition fades and eases the colour a state changes. It is put on
// every regularly interactive control (tabs, rail buttons, list rows).
var designTransition = ui.Animate(&ui.Transition{Animation: ui.Animation{
	Duration: motionDuration,
	Ease:     ui.EaseOut,
}})

// appPalette is the colour system for one appearance. The two sets below are
// the source for readerChrome and the few style-level colour helpers.
type appPalette struct {
	background    style.Color
	sidebar       style.Color
	panel         style.Color
	hover         style.Color
	textPrimary   style.Color
	textSecondary style.Color
	textMuted     style.Color
	border        style.Color
}

var (
	lightPalette = appPalette{
		background:    style.Hex("#F5F6F8"),
		sidebar:       style.Hex("#FFFFFF"),
		panel:         style.Hex("#FFFFFF"),
		hover:         style.Hex("#F0F2F5"),
		textPrimary:   style.Hex("#20232B"),
		textSecondary: style.Hex("#737987"),
		textMuted:     style.Hex("#9AA0AA"),
		border:        style.Hex("#E7E9EE"),
	}
	darkPalette = appPalette{
		background:    style.Hex("#18191D"),
		sidebar:       style.Hex("#202127"),
		panel:         style.Hex("#24262D"),
		hover:         style.Hex("#30333D"),
		textPrimary:   style.Hex("#E5E7EB"),
		textSecondary: style.Hex("#9298A5"),
		textMuted:     style.Hex("#666D7A"),
		border:        style.Hex("#30323A"),
	}
)

// accentPreset is one accent colour the settings offer. Every accent role
// in the interface (the theme's accent, selection and focus colours and the
// selected surfaces derived from them) comes from the chosen preset.
type accentPreset struct {
	id    string
	color style.Color
}

// accentPresets are the accent colours the settings offer, in the order the
// swatches show them. The first is the default, so an unset or unknown
// stored choice keeps the app's blue accent.
var accentPresets = [...]accentPreset{
	{id: "blue", color: style.Hex("#4F7CFF")},
	{id: "violet", color: style.Hex("#7C5CFC")},
	{id: "teal", color: style.Hex("#0D9488")},
	{id: "green", color: style.Hex("#16A34A")},
	{id: "orange", color: style.Hex("#D97706")},
	{id: "rose", color: style.Hex("#E11D48")},
}

// Theme-level light/dark surfaces. Most components take these from
// style.Palette; the handful whose colour is not a ui.Theme role (the rail,
// the faintest secondary text) read them directly.
var (
	designSidebarBG   = style.LightDark(lightPalette.sidebar, darkPalette.sidebar)
	designTextMuted   = style.LightDark(lightPalette.textMuted, darkPalette.textMuted)
	designTextPrimary = style.LightDark(lightPalette.textPrimary, darkPalette.textPrimary)
)

// Acrylic is the restrained Fluent-style material for chrome that sits over
// content: a backdrop blur followed by a light colour wash. Glass surfaces
// are limited to the tab strip, toolbar, navigation rail and transient
// overlays; the PDF page itself stays fully opaque.
type acrylic struct {
	blur float32
	tint style.Color
}

// PaintMaterial draws the blur first and the tint over it. When the desktop
// asks for reduced transparency the surface becomes a plain theme colour, so
// the interface stays readable on platforms without backdrop blur.
func (a acrylic) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if p.Preferences().ReduceTransparency {
		p.FillRadii(box, radii, p.Theme().Surface)
		return
	}
	glass.Blur{Radius: a.blur}.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, a.tint)
}

// The chrome's acrylic tokens. Tint alpha is the opacity suggested by the
// design brief: tab strip 82%, toolbar 86%, rail 92%, overlays 80%.
var (
	tabGlass = acrylic{
		blur: 24,
		tint: style.LightDark(style.RGBA(245, 246, 248, 0.82), style.RGBA(24, 25, 29, 0.82)),
	}
	toolbarGlass = acrylic{
		blur: 18,
		tint: style.LightDark(style.RGBA(255, 255, 255, 0.86), style.RGBA(32, 33, 39, 0.86)),
	}
	railGlass = acrylic{
		blur: 16,
		tint: style.LightDark(style.RGBA(255, 255, 255, 0.92), style.RGBA(32, 33, 39, 0.92)),
	}
	overlayGlass = acrylic{
		blur: 24,
		tint: style.LightDark(style.RGBA(255, 255, 255, 0.80), style.RGBA(32, 33, 39, 0.80)),
	}
)

// overlayDividerColor is the rule colour for dividers drawn on overlay glass.
// The material replaces the panel's opaque background: in the light
// appearance the white tint over the dimmed window lands near #E8E9E9, which
// is almost exactly the border colour tuned for an opaque white panel, so
// those rules vanish. Mixing some text colour into the border keeps the rule
// as faint against the glass as the plain border is in the dark appearance.
var overlayDividerColor = style.LightDark(
	lightPalette.border.Mix(lightPalette.textPrimary, 0.10),
	darkPalette.border,
)

// overlayDivider separates parts of an overlay glass panel with a hairline
// that stays visible against the material in both appearances.
func overlayDivider() ui.Element {
	return ui.Divider().Style(style.Background(overlayDividerColor))
}
