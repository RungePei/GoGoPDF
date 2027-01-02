package annot

import "fmt"

// Color is an RGB colour with 8-bit channels.
type Color struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

// Hex returns the colour as a lowercase #RRGGBB string.
func (c Color) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// Palette collects the default annotation colours in toolbar order.
var Palette = []Color{
	{R: 0xFF, G: 0xD6, B: 0x0A}, // yellow
	{R: 0x22, G: 0xC5, B: 0x5E}, // green
	{R: 0x3B, G: 0x82, B: 0xF6}, // blue
	{R: 0xEC, G: 0x48, B: 0x99}, // pink
	{R: 0x8B, G: 0x5C, B: 0xF6}, // purple
	{R: 0xEF, G: 0x44, B: 0x44}, // red
}

// ParseColor parses #RGB, #RRGGBB or RRGGBB into a Color.
func ParseColor(text string) (Color, error) {
	if len(text) > 0 && text[0] == '#' {
		text = text[1:]
	}
	if len(text) == 3 {
		text = string([]byte{text[0], text[0], text[1], text[1], text[2], text[2]})
	}
	if len(text) != 6 {
		return Color{}, fmt.Errorf("invalid colour %q: expected #RRGGBB", text)
	}
	var c Color
	if _, err := fmt.Sscanf(text, "%02x%02x%02x", &c.R, &c.G, &c.B); err != nil {
		return Color{}, fmt.Errorf("invalid colour %q: %v", text, err)
	}
	return c, nil
}

// DefaultColor returns the default colour for a type.
func DefaultColor(t Type) Color {
	switch t {
	case Highlight:
		return Palette[0]
	case Underline:
		return Palette[2]
	case Strikeout:
		return Palette[5]
	case TextNote:
		return Palette[0]
	case Rectangle, Ellipse, Line, Arrow, Ink:
		return Palette[5]
	default:
		return Palette[0]
	}
}

// DefaultStyle returns the default style for a type.
func DefaultStyle(t Type) Style {
	switch t {
	case Highlight:
		return Style{Color: DefaultColor(t), Opacity: 0.4, Width: 0}
	case Underline, Strikeout:
		return Style{Color: DefaultColor(t), Opacity: 1, Width: 1.5}
	case TextNote:
		return Style{Color: DefaultColor(t), Opacity: 1, Width: 0}
	case Ink:
		return Style{Color: DefaultColor(t), Opacity: 1, Width: 2}
	default:
		return Style{Color: DefaultColor(t), Opacity: 1, Width: 2}
	}
}

// OpacityRanges returns the allowed opacity range by type for UI controls.
func OpacityRange(t Type) (min, max float64) {
	if t == Highlight {
		return 0.15, 0.8
	}
	return 0.2, 1.0
}
