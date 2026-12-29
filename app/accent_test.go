package main

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The accent presets are distinct opaque colours, the first of them the
// default blue the app has always used.
func TestAccentPresetsOfferDistinctColours(t *testing.T) {
	if len(accentPresets) < 4 {
		t.Fatalf("accent presets = %d, want several to choose from", len(accentPresets))
	}
	if got, want := accentAt(defaultAccent).color, s.Hex("#4F7CFF"); got != want {
		t.Errorf("default accent = %+v, want %+v", got, want)
	}
	if got, want := accentPresets[0].id, "blue"; got != want {
		t.Errorf("default accent id = %q, want %q", got, want)
	}
	seenID := map[string]bool{}
	seenColor := map[s.Color]bool{}
	seenName := map[string]bool{}
	for i, preset := range accentPresets {
		if preset.id == "" {
			t.Errorf("preset %d has no id", i)
		}
		if seenID[preset.id] {
			t.Errorf("accent id %q is listed twice", preset.id)
		}
		seenID[preset.id] = true
		if !preset.color.IsSet() || preset.color.A != 255 {
			t.Errorf("accent %q = %+v, want an opaque colour", preset.id, preset.color)
		}
		if seenColor[preset.color] {
			t.Errorf("accent %q repeats colour %+v", preset.id, preset.color)
		}
		seenColor[preset.color] = true
		name := accentName(preset)
		if name == "" {
			t.Errorf("accent %q has no name", preset.id)
		}
		if seenName[name] {
			t.Errorf("accent name %q is used twice", name)
		}
		seenName[name] = true
	}
	if got := accentAt(-1); got != accentPresets[defaultAccent] {
		t.Errorf("accent at -1 = %+v, want the default", got)
	}
	if got := accentAt(len(accentPresets)); got != accentPresets[defaultAccent] {
		t.Errorf("accent past the end = %+v, want the default", got)
	}
}

// A stored accent id finds its preset, and one that names no preset falls
// back to the default.
func TestAccentIndexResolvesStoredIDs(t *testing.T) {
	for i, preset := range accentPresets {
		if got := accentIndex(preset.id); got != i {
			t.Errorf("accentIndex(%q) = %d, want %d", preset.id, got, i)
		}
	}
	for _, id := range []string{"", "unknown"} {
		if got := accentIndex(id); got != defaultAccent {
			t.Errorf("accentIndex(%q) = %d, want the default %d", id, got, defaultAccent)
		}
	}
}

// Every accent role follows the chosen preset in both appearances: the
// accent and its hover and pressed shades, the text on it, the selection and
// focus colours and the selected surface tinted over the panel.
func TestReaderChromeDerivesEveryAccentRoleFromThePreset(t *testing.T) {
	for _, preset := range accentPresets {
		for _, system := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
			theme := readerChrome(system, preset)
			if theme.Accent != preset.color {
				t.Errorf("%s accent (dark %v) = %+v, want %+v", preset.id, system.Dark, theme.Accent, preset.color)
			}
			if theme.AccentHover == preset.color || theme.AccentPressed == preset.color || theme.AccentHover == theme.AccentPressed {
				t.Errorf("%s (dark %v) accent shades do not differ: hover %+v, pressed %+v, accent %+v",
					preset.id, system.Dark, theme.AccentHover, theme.AccentPressed, theme.Accent)
			}
			if !theme.AccentText.IsSet() || theme.AccentText.A != 255 {
				t.Errorf("%s (dark %v) accent text = %+v, want an opaque colour", preset.id, system.Dark, theme.AccentText)
			}
			if theme.Selection.R != preset.color.R || theme.Selection.G != preset.color.G ||
				theme.Selection.B != preset.color.B || theme.Selection.A == 0 || theme.Selection.A == 255 {
				t.Errorf("%s (dark %v) selection = %+v, want a translucent tint of the accent", preset.id, system.Dark, theme.Selection)
			}
			if theme.Focus.A == 0 || theme.Focus.A == 255 {
				t.Errorf("%s (dark %v) focus = %+v, want a translucent accent ring", preset.id, system.Dark, theme.Focus)
			}
			palette := lightPalette
			if system.Dark {
				palette = darkPalette
			}
			if theme.SurfacePressed == palette.panel || theme.SurfacePressed == palette.hover {
				t.Errorf("%s (dark %v) selected surface %+v is not tinted from the panel %+v",
					preset.id, system.Dark, theme.SurfacePressed, palette.panel)
			}
		}
	}
	// The light default keeps the blue selection tint the design used before
	// accents were selectable.
	blue := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	if want := s.Hex("#E6EDFF"); blue.SurfacePressed != want {
		t.Errorf("default light selected surface = %+v, want %+v", blue.SurfacePressed, want)
	}
	violet := readerChrome(ui.LightTheme(), accentPresets[accentIndex("violet")])
	if blue.SurfacePressed == violet.SurfacePressed || blue.Selection == violet.Selection {
		t.Error("a different accent leaves the selected surface and selection on the default blue")
	}
}

// Choosing an accent in the settings dialog writes it into the accent
// signal and rebuilds the window's themes from it, so a palette-bound colour
// follows the choice at once; the choice is the one kept for the next run.
func TestChoosingAnAccentAppliesItToTheWindowTheme(t *testing.T) {
	d := newDemo()
	remembered := []int{}
	previous := rememberAccent
	rememberAccent = func(choice int) { remembered = append(remembered, choice) }
	defer func() { rememberAccent = previous }()

	probe := func() string {
		accent := ui.Current().Theme().Accent
		return fmt.Sprintf("accent #%02x%02x%02x", accent.R, accent.G, accent.B)
	}
	tt := ui.NewTester(func() {
		ui.Text(probe)
		d.view()
	}, 900, 700)
	defer tt.Close()
	if !tt.HasText("accent #4f7cff") {
		t.Fatalf("texts %q, want the default blue accent", tt.Texts())
	}

	d.settings.Set(true)
	tt.Frame()
	chosen := accentIndex("violet")
	if err := tt.Click(accentName(accentPresets[chosen])); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := d.accent.Peek(); got != chosen {
		t.Errorf("accent signal = %d after choosing violet, want %d", got, chosen)
	}
	if !tt.HasText("accent #7c5cfc") {
		t.Errorf("texts %q after choosing violet, want the violet accent in the theme", tt.Texts())
	}
	if len(remembered) != 1 || remembered[0] != chosen {
		t.Errorf("remembered accents = %v, want [%d]", remembered, chosen)
	}
	if !tt.Checked(accentName(accentPresets[chosen])) {
		t.Error("the violet swatch is not checked after choosing it")
	}
	if tt.Checked(accentName(accentPresets[defaultAccent])) {
		t.Error("the blue swatch stayed checked after choosing violet")
	}
}
