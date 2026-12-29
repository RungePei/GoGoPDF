package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// The toolbar button at the left end hides the navigation rail and the panel
// beside it, gives their room to the reading area, and brings both back with
// the same panel open.
func TestToolbarTogglesTheSidebar(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 4, Page: 1})
	d.panel.Set(panelExplorer)
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf")})
	d.splitOn.Set(true)
	tt := ui.NewTester(d.view, 900, 700)
	defer tt.Close()

	rail, ok := tt.Find(locales.NavigationBar())
	if !ok {
		t.Fatalf("no navigation rail in %q", tt.Texts())
	}
	if !tt.HasText(locales.Files()) {
		t.Fatalf("panel texts %q, want the open Files panel", tt.Texts())
	}
	narrow, ok := tt.Find(locales.SplitViewPane())
	if !ok {
		t.Fatal("no split pane to measure the reading area")
	}

	if err := tt.Click(locales.HideSidebar()); err != nil {
		t.Fatal(err)
	}
	if !d.sidebarHidden.Peek() {
		t.Error("the sidebar is still shown after clicking Hide sidebar")
	}
	if _, ok := tt.Find(locales.NavigationBar()); ok {
		t.Error("the navigation rail stayed visible with the sidebar hidden")
	}
	if tt.HasText(locales.Files()) {
		t.Errorf("panel texts %q, want the Files panel hidden with the sidebar", tt.Texts())
	}
	if !tt.HasText(locales.ShowSidebar()) {
		t.Errorf("controls %q with the sidebar hidden, want Show sidebar", tt.Texts())
	}
	wide, ok := tt.Find(locales.SplitViewPane())
	if !ok {
		t.Fatal("the split pane disappeared with the sidebar")
	}
	if wide.W <= narrow.W {
		t.Errorf("split pane width %v with the sidebar hidden, want more than %v", wide.W, narrow.W)
	}

	if err := tt.Click(locales.ShowSidebar()); err != nil {
		t.Fatal(err)
	}
	if d.sidebarHidden.Peek() {
		t.Error("the sidebar stayed hidden after clicking Show sidebar")
	}
	if d.panel.Peek() != panelExplorer || d.panelWidth.Peek() != defaultPanelWidth {
		t.Errorf("panel = %v width %v after showing the sidebar, want Files at %v", d.panel.Peek(), d.panelWidth.Peek(), defaultPanelWidth)
	}
	restored, ok := tt.Find(locales.NavigationBar())
	if !ok {
		t.Fatal("the navigation rail did not come back")
	}
	if restored.W != rail.W {
		t.Errorf("restored rail width %v, want %v", restored.W, rail.W)
	}
	if !tt.HasText(locales.Files()) {
		t.Errorf("panel texts %q, want the Files panel back", tt.Texts())
	}
	if !tt.HasText(locales.HideSidebar()) {
		t.Errorf("controls %q with the sidebar shown, want Hide sidebar", tt.Texts())
	}
	if again, ok := tt.Find(locales.SplitViewPane()); !ok || again.W != narrow.W {
		t.Errorf("split pane width %v with the sidebar back, want %v", again.W, narrow.W)
	}
}

// The Find shortcut brings a hidden sidebar back before it opens and focuses
// the Find panel, so the shortcut never targets an invisible control.
func TestFindShortcutShowsAHiddenSidebar(t *testing.T) {
	d := newDemo()
	d.panel.Set(panelExplorer)
	tt := ui.NewTester(d.view, 900, 700)
	defer tt.Close()
	// The view clears the document state while it has no tab; give the Find
	// shortcut a displayed document to search.
	d.status.Set(pdf.State{PageCount: 4, Page: 1})
	tt.Frame()

	if err := tt.Click(locales.HideSidebar()); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyF)

	if d.sidebarHidden.Peek() {
		t.Error("the Find shortcut left the sidebar hidden")
	}
	if got := d.panel.Peek(); got != panelFind {
		t.Errorf("panel = %v after the Find shortcut, want Find", got)
	}
	if !tt.HasText(locales.Find()) {
		t.Errorf("panel texts %q, want the Find panel shown", tt.Texts())
	}
	if d.findField == nil || !d.findField.Focused() {
		t.Error("the Find shortcut did not put focus in the Find field")
	}
	if !tt.HasText(locales.HideSidebar()) {
		t.Errorf("controls %q after the Find shortcut, want Hide sidebar", tt.Texts())
	}
}
