package main

import "github.com/egoist/mygo/ui"

// accentTint is how much accent colour the selected and pressed surfaces
// carry over the light or dark panel, so every selected row, tab, rail
// button and toolbar toggle follows the chosen accent.
const (
	accentTintLight float32 = 0.14
	accentTintDark  float32 = 0.34
)

// readerChrome applies the app's design tokens to a system theme and the
// chosen accent. The neutral surfaces and the type and radius scales are the
// same in both appearances; only the palette changes, while the accent
// roles and the selected surface derive from the accent preset.
func readerChrome(system *ui.Theme, accent accentPreset) ui.Theme {
	// WithAccent derives the accent's hover, pressed, text, selection and
	// focus colours for the system theme's appearance, so every accent role
	// follows the chosen preset through one rule.
	theme := *system.WithAccent(accent.color)
	palette, tint := lightPalette, accentTintLight
	if system.Dark {
		palette, tint = darkPalette, accentTintDark
	}
	theme.Background = palette.background
	theme.Surface = palette.panel
	theme.SurfaceHover = palette.hover
	theme.SurfacePressed = palette.panel.Mix(accent.color, tint)
	theme.Border = palette.border
	theme.Text = palette.textPrimary
	theme.TextMuted = palette.textSecondary
	theme.InactiveAccent = palette.textMuted
	theme.Radius, theme.FontSize, theme.Spacing = radiusControl, fontBody, space1
	return theme
}
