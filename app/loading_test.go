package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/ui"
)

// Loading is shown over the reading area: the status row above it must not
// show the message, which would move the sidebar and the page while a
// document loads.
func TestLoadStatusRowDoesNotShowOpeningMessage(t *testing.T) {
	d := newDemo()
	loading := ui.NewSignal(true)
	d.loadState = ui.NewMemo(func() loadStatusState { return loadStatusState{loading: loading.Get()} })
	tt := ui.NewTester(func() { d.loadStatus() }, 400, 40)
	defer tt.Close()
	if tt.HasText(locales.OpeningPDF()) {
		t.Errorf("loadStatus() shows %q; loading belongs in the reading area", locales.OpeningPDF())
	}
}

// The loading overlay appears over the reading area while a document loads
// and goes away when loading ends.
func TestLoadingOverlayShowsAndHidesWithLoading(t *testing.T) {
	d := newDemo()
	loading := ui.NewSignal(true)
	d.loadState = ui.NewMemo(func() loadStatusState { return loadStatusState{loading: loading.Get()} })
	tt := ui.NewTester(func() { d.loadingOverlay() }, 400, 300)
	defer tt.Close()
	if !tt.HasText(locales.OpeningPDF()) {
		t.Fatalf("loading overlay texts %q, want %q while loading", tt.Texts(), locales.OpeningPDF())
	}
	loading.Set(false)
	tt.Frame()
	if tt.HasText(locales.OpeningPDF()) {
		t.Errorf("loading overlay texts %q after loading, want it gone", tt.Texts())
	}
}
