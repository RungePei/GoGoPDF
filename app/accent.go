package main

import (
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/plugins/preferences"
)

// accentPreference is the preferences key the chosen accent is kept under.
const accentPreference = "accent"

// defaultAccent is the preset shown while none was kept or the stored value
// names no preset.
const defaultAccent = 0

// accentAt returns the preset at choice, or the default preset when choice
// is outside the presets.
func accentAt(choice int) accentPreset {
	if choice < 0 || choice >= len(accentPresets) {
		return accentPresets[defaultAccent]
	}
	return accentPresets[choice]
}

// accentIndex returns the place of the preset id, or defaultAccent when id
// names none.
func accentIndex(id string) int {
	for i, preset := range accentPresets {
		if preset.id == id {
			return i
		}
	}
	return defaultAccent
}

// savedAccent is the accent the last run kept, the default while none was
// kept or the stored value names no preset.
func savedAccent() int {
	var stored string
	if !preferences.Get(accentPreference, &stored) {
		return defaultAccent
	}
	return accentIndex(stored)
}

// rememberAccent keeps the accent choice for the next launches. Tests
// replace it to observe the choice without writing the user's preferences.
var rememberAccent = func(choice int) {
	_ = preferences.Set(accentPreference, accentAt(choice).id)
}

// accentName names the preset in the language the app shows.
func accentName(preset accentPreset) string {
	switch preset.id {
	case "blue":
		return locales.AccentBlue()
	case "violet":
		return locales.AccentViolet()
	case "teal":
		return locales.AccentTeal()
	case "green":
		return locales.AccentGreen()
	case "orange":
		return locales.AccentOrange()
	case "rose":
		return locales.AccentRose()
	}
	return preset.id
}
