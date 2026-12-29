package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

// The appearance choices the settings row lays out, in the order it lists
// them: the system's light or dark appearance, then a light and a dark window.
const (
	appearanceSystem = iota
	appearanceLight
	appearanceDark
)

var appearanceSources = [...]mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

// appearancePreference is the preferences key the chosen appearance is kept
// under.
const appearancePreference = "appearance"

// savedAppearance is the appearance the last run kept, the system's while
// none was kept or the stored value names no choice.
func savedAppearance() int {
	var stored string
	if !preferences.Get(appearancePreference, &stored) {
		return appearanceSystem
	}
	for i, source := range appearanceSources {
		if string(source) == stored {
			return i
		}
	}
	return appearanceSystem
}

// rememberAppearance keeps the appearance choice for the next launches. Tests
// replace it to observe the choice without writing the user's preferences.
var rememberAppearance = func(choice int) {
	_ = preferences.Set(appearancePreference, string(appearanceSources[choice]))
}

// setAppearanceSource applies the chosen appearance to the window and to the
// parts MyGo draws itself, as the title bars and menus of Windows. Tests
// replace it to apply a choice without MyGo's application loop.
var setAppearanceSource = func(source mygo.ThemeSource) {
	mygo.Theme.SetSource(source)
}

// appearancePreviewNone marks that no temporary toolbar appearance is shown,
// so the appearance setting decides.
const appearancePreviewNone = -1

// setAppearance shows the appearance setting's choice at once and keeps it for
// the next launches. The settings choice takes over from any temporary toolbar
// appearance.
func (d *demo) setAppearance(choice int) {
	if choice < 0 || choice >= len(appearanceSources) {
		choice = appearanceSystem
	}
	d.appearancePreview.Set(appearancePreviewNone)
	setAppearanceSource(appearanceSources[choice])
	rememberAppearance(choice)
}

// toggleAppearance temporarily switches the window to the opposite of the
// appearance it shows. The choice lasts for this run only: it leaves the
// appearance setting, its kept value and the settings row untouched, and when
// it matches the chosen appearance again the setting decides once more.
func (d *demo) toggleAppearance() {
	choice := appearanceDark
	if ui.Current().Theme().Dark {
		choice = appearanceLight
	}
	if d.appearance.Peek() == choice {
		d.appearancePreview.Set(appearancePreviewNone)
		setAppearanceSource(appearanceSources[d.appearance.Peek()])
		return
	}
	d.appearancePreview.Set(choice)
	setAppearanceSource(appearanceSources[choice])
}
