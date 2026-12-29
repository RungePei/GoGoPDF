package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The tab strip's button hides the toolbar row and shows it again, and the
// button names the action it performs.
func TestTabStripTogglesTheToolbarRow(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() {
		d.tabBar()
		ui.Show(func() bool { return !d.toolbarHidden.Get() }, d.toolbarRow)
	}, 900, 600)
	defer tt.Close()

	if !tt.HasText(locales.RotateClockwise()) {
		t.Fatalf("texts %q, want the toolbar with the rotate button", tt.Texts())
	}
	if err := tt.Click(locales.HideToolbar()); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(locales.RotateClockwise()) {
		t.Errorf("texts %q after hiding the toolbar, want no toolbar", tt.Texts())
	}
	if !tt.HasText(locales.ShowToolbar()) {
		t.Errorf("texts %q with the toolbar hidden, want the show button", tt.Texts())
	}

	if err := tt.Click(locales.ShowToolbar()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(locales.RotateClockwise()) {
		t.Errorf("texts %q after showing the toolbar, want the toolbar", tt.Texts())
	}
	if !tt.HasText(locales.HideToolbar()) {
		t.Errorf("texts %q with the toolbar shown, want the hide button", tt.Texts())
	}
}

// The fit modes and page views share a row in two groups, with the two fit
// buttons side by side and the three page-view buttons side by side.
func TestToolbarGroupsRelatedViewControls(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1})
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	at := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("toolbar control %q not found in %q", label, tt.Texts())
		}
		return r
	}
	fitPage, fitWidth := at(locales.FitPage()), at(locales.FitWidth())
	single, two, three := at(locales.PageViewSingle()), at(locales.PageViewTwo()), at(locales.PageViewThree())

	if gap := fitWidth.X - (fitPage.X + fitPage.W); gap < 0 || gap > 4 {
		t.Errorf("gap between fit page and fit width is %.1f px, want them in one group", gap)
	}
	for _, pair := range []struct {
		name string
		a, b ui.Rect
	}{
		{"single and two pages", single, two},
		{"two and three pages", two, three},
	} {
		if gap := pair.b.X - (pair.a.X + pair.a.W); gap < 0 || gap > 4 {
			t.Errorf("gap between %s is %.1f px, want them in one group", pair.name, gap)
		}
	}
	if gap := single.X - (fitWidth.X + fitWidth.W); gap < 6 {
		t.Errorf("gap between the fit and page view groups is %.1f px, want them separated", gap)
	}
}

// The three-page button shows three pages per row.
func TestToolbarThreePageButtonSetsThreePagesPerRow(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1})
	d.viewer = new(pdf.Viewer)
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	if err := tt.Click(locales.PageViewThree()); err != nil {
		t.Fatal(err)
	}
	if got := d.viewer.State().PagesPerRow; got != 3 {
		t.Errorf("pages per row = %d after the three-page button, want 3", got)
	}
}

// The split view button opens the pane and turns it off again; while the pane
// is open, a second toolbar button hides and shows its header.
func TestToolbarSplitViewControlsThePaneHeader(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1})
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	if tt.HasText(locales.HideSplitHeader()) || tt.HasText(locales.ShowSplitHeader()) {
		t.Fatal("toolbar offers a split header button while split view is closed")
	}
	if err := tt.Click(locales.SplitView()); err != nil {
		t.Fatal(err)
	}
	if !d.splitOn.Get() {
		t.Fatal("split view is closed after its toolbar button")
	}
	if !tt.HasText(locales.HideSplitHeader()) {
		t.Errorf("toolbar texts %q with split view open, want the hide header button", tt.Texts())
	}
	if err := tt.Click(locales.HideSplitHeader()); err != nil {
		t.Fatal(err)
	}
	if !d.splitHeaderHidden.Get() {
		t.Error("the split header is shown after the hide header button")
	}
	if !tt.HasText(locales.ShowSplitHeader()) {
		t.Errorf("toolbar texts %q with the split header hidden, want the show header button", tt.Texts())
	}
	if err := tt.Click(locales.ShowSplitHeader()); err != nil {
		t.Fatal(err)
	}
	if d.splitHeaderHidden.Get() {
		t.Error("the split header is hidden after the show header button")
	}
	if err := tt.Click(locales.SplitView()); err != nil {
		t.Fatal(err)
	}
	if d.splitOn.Get() {
		t.Error("split view is open after its toolbar button")
	}
	if tt.HasText(locales.HideSplitHeader()) || tt.HasText(locales.ShowSplitHeader()) {
		t.Errorf("toolbar texts %q after closing split view, want no split header button", tt.Texts())
	}
}

// The toolbar shows and changes the document of the reading pane last
// clicked, as the sidebar, Find and the outline panels do.
func TestToolbarFollowsTheActiveReadingPane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{PageCount: 2, Page: 1, Zoom: 1, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitPage, PagesPerRow: 1})
	d.splitStatus.Set(pdf.State{PageCount: 5, Page: 4, Zoom: 1.5, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitWidth, PagesPerRow: 2})
	d.syncToolbarEntries()
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	if !tt.HasText("/ 2") || !tt.HasText("100%") {
		t.Fatalf("toolbar texts %q with the main pane active, want the main pane's pages and zoom", tt.Texts())
	}

	d.setSidebarPane(readerSplit)
	tt.Frame()
	if got := d.pageEntry.Peek(); got != "4" {
		t.Errorf("page field %q after clicking the split pane, want its page 4", got)
	}
	if !tt.HasText("/ 5") || !tt.HasText("150%") {
		t.Errorf("toolbar texts %q with the split pane active, want its pages and zoom", tt.Texts())
	}

	d.splitChanged(pdf.State{PageCount: 5, Page: 5, Zoom: 1.5, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitWidth, PagesPerRow: 2})
	tt.Frame()
	if got := d.pageEntry.Peek(); got != "5" {
		t.Errorf("page field %q after the split pane turned its page, want 5", got)
	}

	// The page-view buttons act on the active split viewer, not the main one.
	d.viewer, d.splitViewer = new(pdf.Viewer), new(pdf.Viewer)
	if err := tt.Click(locales.PageViewThree()); err != nil {
		t.Fatal(err)
	}
	if got := d.splitViewer.State().PagesPerRow; got != 3 {
		t.Errorf("split pages per row = %d after the three-page button, want 3", got)
	}
	if got := d.viewer.State().PagesPerRow; got != 1 {
		t.Errorf("main pages per row = %d after the split pane's button, want 1", got)
	}

	d.viewer, d.splitViewer = nil, nil
	d.setSidebarPane(readerMain)
	tt.Frame()
	if got := d.pageEntry.Peek(); got != "1" {
		t.Errorf("page field %q after clicking the main pane, want its page 1", got)
	}
	if !tt.HasText("/ 2") || !tt.HasText("100%") {
		t.Errorf("toolbar texts %q with the main pane active again, want its pages and zoom", tt.Texts())
	}
}

// The zoom field takes a percentage, clamps it to the pane's zoom range and
// applies it when Enter is pressed; invalid entries restore the current zoom.
func TestToolbarZoomFieldAppliesTypedPercentage(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1, Zoom: 1, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitPage, PagesPerRow: 1})
	d.viewer = new(pdf.Viewer)
	d.syncToolbarEntries()
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	if err := tt.Focus(locales.ZoomLevel()); err != nil {
		t.Fatal(err)
	}
	// A loaded viewer reports the new zoom through OnChange; with an empty
	// viewer SetZoom is a no-op, so mirror that state update here.
	submit := func(text string, zoom float32) {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(text)
		tt.Key(0, ui.KeyEnter)
		st := d.status.Peek()
		st.Zoom = zoom
		d.status.Set(st)
		d.syncToolbarEntries()
	}
	for _, tc := range []struct {
		text, want string
		zoom       float32
	}{
		{"150", "150%", 1.5},
		{"500", "400%", 4},
		{"20", "50%", 0.5},
		{" 50 ", "50%", 0.5},
		{"400%", "400%", 4},
		{"125", "125%", 1.25},
	} {
		submit(tc.text, tc.zoom)
		if got := d.zoomEntry.Peek(); got != tc.want {
			t.Errorf("zoom field %q after entering %q, want %q", got, tc.text, tc.want)
		}
	}
	for _, text := range []string{"abc", ""} {
		submit(text, 1.25)
		if got := d.zoomEntry.Peek(); got != "125%" {
			t.Errorf("zoom field %q after rejecting %q, want 125%%", got, text)
		}
	}
}

// The zoom field follows the active reading pane and stays editable while it
// has the focus, restoring the current zoom when the reader leaves it.
func TestToolbarZoomFieldFollowsActivePane(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	d.status.Set(pdf.State{PageCount: 2, Page: 1, Zoom: 1, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitPage, PagesPerRow: 1})
	d.splitStatus.Set(pdf.State{PageCount: 5, Page: 4, Zoom: 1.5, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitWidth, PagesPerRow: 2})
	d.syncToolbarEntries()
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	if got := d.zoomEntry.Peek(); got != "100%" {
		t.Fatalf("zoom field %q with the main pane active, want 100%%", got)
	}
	d.setSidebarPane(readerSplit)
	tt.Frame()
	if got := d.zoomEntry.Peek(); got != "150%" {
		t.Fatalf("zoom field %q after selecting the split pane, want 150%%", got)
	}
	if err := tt.Focus(locales.ZoomLevel()); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("250")
	d.splitChanged(pdf.State{PageCount: 5, Page: 4, Zoom: 1.75, MinZoom: 0.5, MaxZoom: 4, Fit: pdf.FitWidth, PagesPerRow: 2})
	tt.Frame()
	if got := d.zoomEntry.Peek(); got != "250" {
		t.Errorf("zoom field %q while editing after a pane update, want 250", got)
	}
	if err := tt.Focus(locales.ZoomOut()); err != nil {
		t.Fatal(err)
	}
	if got := d.zoomEntry.Peek(); got != "175%" {
		t.Errorf("zoom field %q after leaving the field, want 175%%", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("untracked signal reads %v, want none", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Errorf("static effects %v, want none", got)
	}
}

// Without a document the rotate and split view buttons wait for one, while
// the settings button stays usable.
func TestToolbarDisablesDocumentActionsWithoutDocument(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	for _, label := range []string{locales.RotateClockwise(), locales.SplitView()} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("%s is not a toolbar button", label)
		}
		if !info.Disabled {
			t.Errorf("%s is enabled without a document", label)
		}
	}
	settings, ok := tt.AccessByRole(ui.RoleButton, locales.Settings())
	if !ok {
		t.Fatal("settings is not a toolbar button")
	}
	if settings.Disabled {
		t.Error("settings is disabled without a document")
	}
}

// The toolbar appearance button temporarily switches the window between the
// light and dark appearances. It names the switch it makes and leaves the
// appearance setting, its kept value and the settings row untouched.
func TestToolbarAppearanceButtonSwitchesDayAndNight(t *testing.T) {
	d := newDemo()
	var remembered []int
	var applied []mygo.ThemeSource
	previous, previousSource := rememberAppearance, setAppearanceSource
	rememberAppearance = func(choice int) { remembered = append(remembered, choice) }
	setAppearanceSource = func(source mygo.ThemeSource) { applied = append(applied, source) }
	defer func() { rememberAppearance, setAppearanceSource = previous, previousSource }()

	d.appearance.Set(appearanceLight)
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()
	if !tt.HasText(locales.SwitchToDarkAppearance()) {
		t.Fatalf("toolbar texts %q in a light window, want the switch to dark", tt.Texts())
	}
	if err := tt.Click(locales.SwitchToDarkAppearance()); err != nil {
		t.Fatal(err)
	}
	if got := d.appearance.Peek(); got != appearanceLight {
		t.Errorf("appearance setting = %d after the toolbar switch, want it left at %d", got, appearanceLight)
	}
	if got := d.appearancePreview.Peek(); got != appearanceDark {
		t.Errorf("appearance preview = %d after switching to dark, want %d", got, appearanceDark)
	}

	tt.SetDark(true)
	tt.Frame()
	if !tt.HasText(locales.SwitchToLightAppearance()) {
		t.Fatalf("toolbar texts %q in a dark window, want the switch to light", tt.Texts())
	}
	if err := tt.Click(locales.SwitchToLightAppearance()); err != nil {
		t.Fatal(err)
	}
	if got := d.appearance.Peek(); got != appearanceLight {
		t.Errorf("appearance setting = %d after switching back to light, want it left at %d", got, appearanceLight)
	}
	if got := d.appearancePreview.Peek(); got != appearancePreviewNone {
		t.Errorf("appearance preview = %d after returning to the chosen appearance, want %d", got, appearancePreviewNone)
	}
	if len(remembered) != 0 {
		t.Errorf("remembered appearances = %v, want the toolbar to keep none", remembered)
	}
	if len(applied) != 2 || applied[0] != mygo.ThemeDark || applied[1] != mygo.ThemeLight {
		t.Errorf("applied appearance sources = %v, want [%s %s]", applied, mygo.ThemeDark, mygo.ThemeLight)
	}
}

// Choosing an appearance in the settings dialog takes over from a temporary
// toolbar appearance and is kept.
func TestSettingsAppearanceTakesOverFromToolbarPreview(t *testing.T) {
	d := newDemo()
	var remembered []int
	var applied []mygo.ThemeSource
	previous, previousSource := rememberAppearance, setAppearanceSource
	rememberAppearance = func(choice int) { remembered = append(remembered, choice) }
	setAppearanceSource = func(source mygo.ThemeSource) { applied = append(applied, source) }
	defer func() { rememberAppearance, setAppearanceSource = previous, previousSource }()

	d.appearance.Set(appearanceSystem)
	d.appearancePreview.Set(appearanceDark)
	d.setAppearance(appearanceLight)
	if got := d.appearancePreview.Peek(); got != appearancePreviewNone {
		t.Errorf("appearance preview = %d after a settings choice, want %d", got, appearancePreviewNone)
	}
	if len(applied) != 1 || applied[0] != mygo.ThemeLight {
		t.Errorf("applied appearance sources = %v, want [%s]", applied, mygo.ThemeLight)
	}
	if len(remembered) != 1 || remembered[0] != appearanceLight {
		t.Errorf("remembered appearances = %v, want [%d]", remembered, appearanceLight)
	}
}

// The toolbar page colors button temporarily flips the tone PDF pages render
// in. It leaves the PDF colors setting, the manual inversion and their kept
// values untouched; pressing it again once the flipped tone matches the
// settings hands the pages back to the settings.
func TestToolbarPageColorsButtonInvertsPDF(t *testing.T) {
	d := newDemo()
	var remembered [][2]bool
	previous := rememberPDFTone
	rememberPDFTone = func(follow, dark bool) { remembered = append(remembered, [2]bool{follow, dark}) }
	defer func() { rememberPDFTone = previous }()

	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()
	if tone := d.pageTone(ui.LightTheme()); tone.Dark {
		t.Fatal("pages tone in a light window before a press")
	}
	if err := tt.Click(locales.InvertPDF()); err != nil {
		t.Fatal(err)
	}
	if !d.pdfFollow.Peek() || d.pdfDark.Peek() {
		t.Errorf("page tone settings follow = %v, dark = %v after the toolbar press, want them untouched", d.pdfFollow.Peek(), d.pdfDark.Peek())
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewDark {
		t.Errorf("page tone preview = %d after inverting in a light window, want %d", got, pdfTonePreviewDark)
	}
	if tone := d.pageTone(ui.LightTheme()); !tone.Dark {
		t.Error("pages do not tone in a light window after the page colors button")
	}
	if tone := d.pageTone(ui.DarkTheme()); !tone.Dark {
		t.Error("pages do not tone in a dark window after the page colors button")
	}

	if err := tt.Click(locales.InvertPDF()); err != nil {
		t.Fatal(err)
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewNone {
		t.Errorf("page tone preview = %d after restoring colors, want %d", got, pdfTonePreviewNone)
	}
	if tone := d.pageTone(ui.LightTheme()); tone.Dark {
		t.Error("pages still tone after restoring colors")
	}
	if !d.pdfFollow.Peek() || d.pdfDark.Peek() {
		t.Errorf("page tone settings follow = %v, dark = %v after restoring colors, want them untouched", d.pdfFollow.Peek(), d.pdfDark.Peek())
	}

	// In a dark window the following setting shows inverted pages; a press
	// shows them normal for as long as the window stays dark, and a second
	// press hands them back to the following setting.
	tt.SetDark(true)
	tt.Frame()
	if tone := d.pageTone(ui.DarkTheme()); !tone.Dark {
		t.Fatal("pages do not follow the dark appearance by default")
	}
	if err := tt.Click(locales.InvertPDF()); err != nil {
		t.Fatal(err)
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewNormal {
		t.Errorf("page tone preview = %d after turning inversion off, want %d", got, pdfTonePreviewNormal)
	}
	if tone := d.pageTone(ui.DarkTheme()); tone.Dark {
		t.Error("pages still tone in a dark window after turning inversion off")
	}
	if err := tt.Click(locales.InvertPDF()); err != nil {
		t.Fatal(err)
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewNone {
		t.Errorf("page tone preview = %d after restoring the dark tone, want %d", got, pdfTonePreviewNone)
	}
	if tone := d.pageTone(ui.DarkTheme()); !tone.Dark {
		t.Error("pages do not tone in a dark window after restoring the tone")
	}

	// With pages not following the app and inverted by hand, a press shows
	// them normal and leaves both settings alone.
	d.pdfFollow.Set(false)
	d.pdfDark.Set(true)
	if err := tt.Click(locales.InvertPDF()); err != nil {
		t.Fatal(err)
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewNormal {
		t.Errorf("page tone preview = %d after turning manual inversion off, want %d", got, pdfTonePreviewNormal)
	}
	if d.pdfFollow.Peek() || !d.pdfDark.Peek() {
		t.Errorf("page tone settings follow = %v, dark = %v after the toolbar press, want them untouched", d.pdfFollow.Peek(), d.pdfDark.Peek())
	}
	if tone := d.pageTone(ui.DarkTheme()); tone.Dark {
		t.Error("pages still tone after the toolbar turned manual inversion off")
	}
	if len(remembered) != 0 {
		t.Errorf("remembered PDF tones = %v, want the toolbar to keep none", remembered)
	}
}

// The appearance switch and the page colors button share one bordered group
// right of the page view buttons and left of rotate; the controls do not
// overlap at the tested window width.
func TestToolbarPlacesAppearanceAndPageColorButtons(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1})
	tt := ui.NewTester(func() { d.toolbar() }, 960, 100)
	defer tt.Close()
	at := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("toolbar control %q not found in %q", label, tt.Texts())
		}
		return r
	}
	three := at(locales.PageViewThree())
	appearance := at(locales.SwitchToDarkAppearance())
	invert := at(locales.InvertPDF())
	rotate := at(locales.RotateClockwise())
	settings := at(locales.Settings())

	if !(three.X < appearance.X && appearance.X < invert.X && invert.X < rotate.X && rotate.X < settings.X) {
		t.Errorf("toolbar order is three pages x=%.1f, appearance x=%.1f, invert x=%.1f, rotate x=%.1f, settings x=%.1f", three.X, appearance.X, invert.X, rotate.X, settings.X)
	}
	if gap := appearance.X - (three.X + three.W); gap < 6 {
		t.Errorf("gap between page views and the appearance group is %.1f px, want the group separated", gap)
	}
	if gap := invert.X - (appearance.X + appearance.W); gap < 0 || gap > 4 {
		t.Errorf("gap between appearance and page colors is %.1f px, want them in one group", gap)
	}
	if gap := rotate.X - (invert.X + invert.W); gap < 6 {
		t.Errorf("gap between the appearance group and rotate is %.1f px, want the group separated", gap)
	}

	narrow := ui.NewTester(func() { d.toolbar() }, 720, 100)
	defer narrow.Close()
	if !narrow.HasText("More") {
		t.Errorf("narrow toolbar texts %q, want the overflow menu for controls that do not fit", narrow.Texts())
	}
}
