package main

import (
	"errors"
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// Turning the split view off forgets the document its pane showed: opening it
// again starts with the empty prompt and a chooser.
func TestToggleSplitClosesThePaneAndForgetsItsDocument(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)

	d.toggleSplit()
	if d.splitOn.Get() {
		t.Fatal("the split view is still open after turning it off")
	}
	if got := d.splitTab.Get(); got != 0 {
		t.Errorf("split tab %d after turning the split view off, want 0", got)
	}

	d.toggleSplit()
	if !d.splitOn.Get() {
		t.Fatal("the split view is closed after turning it on")
	}
	if got := d.splitTab.Get(); got != 0 {
		t.Errorf("split tab %d after turning the split view on again, want the empty prompt", got)
	}
}

// Closing the tab the split pane shows empties the pane but leaves it open.
func TestClosingTheSplitTabEmptiesTheSplitPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf")), newTab(3, nativePath("C:/docs/book.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)

	d.closeTabAt(1)
	if !d.splitOn.Get() {
		t.Error("closing the split pane's tab closed the pane")
	}
	if got := d.splitTab.Get(); got != 0 {
		t.Errorf("split tab %d after its tab closed, want 0", got)
	}
}

// Closing another tab leaves the split pane's document alone.
func TestClosingAnotherTabKeepsTheSplitDocument(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)

	d.closeTabAt(0)
	if got := d.splitTab.Get(); got != 2 {
		t.Errorf("split tab %d after closing another tab, want 2", got)
	}
}

// Closing all the closable tabs empties the split pane when its tab is gone.
func TestClosingAllEmptiesTheSplitPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)

	d.closeAll()
	if got := d.splitTab.Get(); got != 0 {
		t.Errorf("split tab %d after closing all tabs, want 0", got)
	}
	if !d.splitOn.Get() {
		t.Error("closing all tabs closed the split pane")
	}
}

// Before a document is chosen the split pane shows the prompt and the chooser
// that lists the open tabs.
func TestSplitPaneChoosesAnOpenDocument(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	theme := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	tt := ui.NewTester(func() { d.splitPane(theme.Background) }, 420, 500)
	defer tt.Close()

	if !tt.HasText(locales.SplitViewHint()) {
		t.Errorf("split pane texts %q, want the empty prompt", tt.Texts())
	}
	if err := tt.Click(locales.SplitChooseDocument()); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); len(menu) != 2 {
		t.Errorf("split chooser menu %q, want the two open tabs", menu)
	}
	if err := tt.ChooseMenuItem("notes"); err != nil {
		t.Fatal(err)
	}
	if got := d.splitTab.Get(); got != 2 {
		t.Errorf("split tab %d after choosing notes, want 2", got)
	}
}

// While the split pane shows a document its title is its tab's name.
func TestSplitPaneTitlesTheChosenDocument(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitTab.Set(2)
	theme := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	tt := ui.NewTester(func() { d.splitPane(theme.Background) }, 420, 500)
	defer tt.Close()

	if !tt.HasText("notes") {
		t.Errorf("split pane texts %q, want the chosen document's name", tt.Texts())
	}
	if tt.HasText(locales.SplitViewHint()) {
		t.Error("the split pane still shows its empty prompt beside a document")
	}
}

// The split pane explains a load it is waiting on, a missing password and a
// failed load.
func TestSplitMessage(t *testing.T) {
	if got := splitMessage(pdf.State{}); got != "" {
		t.Errorf("message %q for a shown document, want none", got)
	}
	if got := splitMessage(pdf.State{Loading: true}); got != locales.OpeningPDF() {
		t.Errorf("message %q while loading, want %q", got, locales.OpeningPDF())
	}
	if got := splitMessage(pdf.State{Err: pdf.ErrPassword}); got != locales.SplitViewPasswordHint() {
		t.Errorf("message %q for a password, want %q", got, locales.SplitViewPasswordHint())
	}
	if got := splitMessage(pdf.State{Err: errors.New("broken document")}); got != "broken document" {
		t.Errorf("message %q for a failed load, want its error", got)
	}
}

// The split pane's header has a button that hides the whole header, and closing
// the pane brings it back.
func TestSplitPaneHeaderCanBeHidden(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	theme := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	tt := ui.NewTester(func() { d.splitPane(theme.Background) }, 420, 500)
	defer tt.Close()

	if err := tt.Click(locales.HideSplitHeader()); err != nil {
		t.Fatal(err)
	}
	if !d.splitHeaderHidden.Get() {
		t.Error("the split header is still shown after its hide button")
	}
	if tt.HasText("notes") || tt.HasText(locales.SplitChooseDocument()) {
		t.Errorf("split pane texts %q after hiding its header, want none", tt.Texts())
	}

	d.closeSplit()
	if d.splitHeaderHidden.Get() {
		t.Error("closing the split view left its header hidden")
	}
}
