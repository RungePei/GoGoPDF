package main

import (
	"math"
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsTester opens the settings dialog in a window large enough for the
// whole panel and its backdrop.
func settingsTester(d *demo) *ui.Tester {
	d.settings.Set(true)
	return ui.NewTester(func() { d.settingsDialog() }, 780, 760)
}

// openSettingsSection picks a section in the settings dialog's sidebar.
func openSettingsSection(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// The settings dialog lists its section titles — including About — in a left
// sidebar in order, shows each section's rows in the right pane, and closes
// with only the Done button in its footer.
func TestSettingsDialogShowsFourSections(t *testing.T) {
	d := newDemo()
	previousVersion := currentVersion
	currentVersion = func() string { return "0.1.0" }
	defer func() { currentVersion = previousVersion }()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	d.updateProxy.Set(updateProxyManual)
	tt := settingsTester(d)
	defer tt.Close()

	// The sidebar lists the section titles top to bottom.
	lastY := float32(-1)
	for _, heading := range []string{
		locales.SettingsPersonalization(),
		locales.SettingsSystemIntegration(),
		locales.SettingsUpdates(),
		locales.SettingsNetwork(),
		locales.SettingsAbout(),
	} {
		rect, ok := tt.Find(heading)
		if !ok {
			t.Fatalf("no %q heading in %q", heading, tt.Texts())
		}
		if rect.Y <= lastY {
			t.Errorf("%q sits at y=%.0f, want below the previous title at y=%.0f", heading, rect.Y, lastY)
		}
		lastY = rect.Y
	}

	// Each section shows its page title above its explanation and rows, all
	// starting at the same left edge.
	page := func(section, title, description, firstRow string) {
		t.Helper()
		count := 0
		for _, text := range tt.Texts() {
			if text == title {
				count++
			}
		}
		if count != 2 {
			t.Errorf("%s: title %q appears %d times, want the sidebar title and the page title", section, title, count)
		}
		if !tt.HasExactText(description) {
			t.Errorf("%s texts %q, want the page explanation %q", section, tt.Texts(), description)
		}
		descRect, ok := tt.Find(description)
		if !ok {
			t.Fatalf("%s: no %q explanation", section, description)
		}
		rowRect, ok := tt.Find(firstRow)
		if !ok {
			t.Fatalf("%s: no %q row", section, firstRow)
		}
		if math.Abs(float64(descRect.X-rowRect.X)) > 1 {
			t.Errorf("%s: explanation starts at x=%.1f, row title at x=%.1f, want one left edge", section, descRect.X, rowRect.X)
		}
		if info, ok := tt.AccessByRole(ui.RoleRadio, title); ok {
			if info.Bounds.H < 31.5 || info.Bounds.H > 34.5 {
				t.Errorf("%s: sidebar item height = %.1f, want 32-34", title, info.Bounds.H)
			}
		} else {
			t.Errorf("%s: no sidebar radio item", title)
		}
	}

	// Personalization is the first section shown, and the version lives in
	// About rather than in the footer.
	page(
		"Personalization",
		locales.SettingsPersonalization(),
		locales.SettingsPersonalizationDescription(),
		locales.Language(),
	)
	for _, text := range []string{
		locales.Settings(),
		locales.Language(),
		locales.Appearance(),
		locales.FollowSystemLanguage(),
		locales.FollowSystem(),
		locales.Light(),
		locales.Dark(),
		locales.PdfFollowsAppColors(),
		locales.PdfThemeDescription(),
		locales.AccentColor(),
		locales.RestoreLastSession(),
		locales.RestoreLastSessionDescription(),
		locales.Done(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("settings dialog texts %q, want %q", tt.Texts(), text)
		}
	}
	if tt.HasText("0.1.0") {
		t.Errorf("settings dialog shows the version before About is chosen: %q", tt.Texts())
	}
	if tt.HasText("GoGoPDF 0.1.0") {
		t.Errorf("settings dialog keeps the version in the footer: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RolePopUpButton, locales.Language()); !ok {
		t.Errorf("no language select in %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.Done()); !ok {
		t.Errorf("no Done button in %q", tt.Texts())
	}

	// System integration holds the default PDF application row.
	openSettingsSection(t, tt, locales.SettingsSystemIntegration())
	page(
		"System integration",
		locales.SettingsSystemIntegration(),
		locales.SettingsSystemIntegrationDescription(),
		locales.DefaultPDF(),
	)
	for _, text := range []string{
		locales.DefaultPDF(),
		locales.DefaultPDFIsNotDefault(),
		locales.DefaultPDFSet(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("System integration texts %q, want %q", tt.Texts(), text)
		}
	}

	// Updates holds the automatic check and the manual check action.
	openSettingsSection(t, tt, locales.SettingsUpdates())
	page(
		"Updates",
		locales.SettingsUpdates(),
		locales.SettingsUpdatesDescription(),
		locales.UpdateCheck(),
	)
	for _, text := range []string{
		locales.UpdateCheck(),
		locales.UpdateCheckStartup(),
		locales.UpdateCheckDaily(),
		locales.CheckForUpdates(),
		locales.UpdateCheckNow(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("Updates texts %q, want %q", tt.Texts(), text)
		}
	}

	// Network holds the proxy choice and, for the manual choice, the address.
	openSettingsSection(t, tt, locales.SettingsNetwork())
	page(
		"Network",
		locales.SettingsNetwork(),
		locales.SettingsNetworkDescription(),
		locales.UpdateProxy(),
	)
	for _, text := range []string{
		locales.UpdateProxy(),
		locales.UpdateProxySystem(),
		locales.UpdateProxyManual(),
		locales.UpdateProxyAddress(),
		locales.UpdateProxyHint(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("Network texts %q, want %q", tt.Texts(), text)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, locales.UpdateProxyAddress()); !ok {
		t.Errorf("no proxy address field in %q", tt.Texts())
	}

	// About shows the version the app runs and the GitHub address.
	openSettingsSection(t, tt, locales.SettingsAbout())
	page(
		"About",
		locales.SettingsAbout(),
		locales.SettingsAboutDescription(),
		locales.AboutVersion(),
	)
	for _, text := range []string{
		locales.AboutVersion(),
		"V0.1.0",
		locales.AboutGitHub(),
		projectURL,
	} {
		if !tt.HasExactText(text) {
			t.Errorf("About texts %q, want %q", tt.Texts(), text)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleLink, projectURL); !ok {
		t.Errorf("no GitHub link in %q", tt.Texts())
	}
}

// Switching sections keeps the settings dialog the same size: the title and
// footer stay at the same height from the first section to the last.
func TestSettingsDialogKeepsSameSizeAcrossSections(t *testing.T) {
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	tt := settingsTester(d)
	defer tt.Close()
	titleBefore, ok := tt.Find(locales.Settings())
	if !ok {
		t.Fatal("no settings title")
	}
	doneBefore, ok := tt.Find(locales.Done())
	if !ok {
		t.Fatal("no Done button")
	}
	for _, section := range []string{
		locales.SettingsSystemIntegration(),
		locales.SettingsUpdates(),
		locales.SettingsNetwork(),
		locales.SettingsAbout(),
		locales.SettingsPersonalization(),
	} {
		openSettingsSection(t, tt, section)
		title, ok := tt.Find(locales.Settings())
		if !ok {
			t.Fatalf("%s: no settings title", section)
		}
		done, ok := tt.Find(locales.Done())
		if !ok {
			t.Fatalf("%s: no Done button", section)
		}
		if math.Abs(float64(title.Y-titleBefore.Y)) > 0.5 || math.Abs(float64(done.Y-doneBefore.Y)) > 0.5 {
			t.Errorf("%s: dialog moved title y=%.1f→%.1f, Done y=%.1f→%.1f, want no resize",
				section, titleBefore.Y, title.Y, doneBefore.Y, done.Y)
		}
	}
}

// The settings dialog keeps every section inside the default window with the
// longest statuses and notes shown; rows that outgrow a section's scroll view
// are scrolled rather than overflowing into the footer.
func TestSettingsDialogFitsDefaultWindow(t *testing.T) {
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	d.updateProxy.Set(updateProxyManual)
	d.updateProxyErr.Set(locales.UpdateProxyInvalid())
	d.updateLatest.Set("0.2.0")
	d.settings.Set(true)
	tt := ui.NewTester(func() { d.settingsDialog() }, 1040, 760)
	defer tt.Close()
	check := func(section string) {
		t.Helper()
		for _, a := range tt.AccessAll() {
			b := a.Bounds
			if b.X < 0 || b.Y < 0 || b.X+b.W > 1040 || b.Y+b.H > 760 {
				t.Errorf("%s: access node %q %v falls outside the default window", section, a.Name, b)
			}
		}
	}
	check("personalization")
	for _, section := range []string{
		locales.SettingsSystemIntegration(),
		locales.SettingsUpdates(),
		locales.SettingsNetwork(),
		locales.SettingsAbout(),
	} {
		openSettingsSection(t, tt, section)
		check(section)
	}
}

// dialogPanelRect returns the settings dialog panel's current bounds.
func dialogPanelRect(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDialog {
			return a.Bounds
		}
	}
	t.Fatal("no settings dialog panel in accessibility tree")
	return ui.Rect{}
}

// Dragging the settings dialog's edges and corners changes its width and body
// height, keeps the opposite edges in place, clamps to its limits and keeps
// the footer button reachable.
func TestSettingsDialogResizesByDraggingEdgesAndCorners(t *testing.T) {
	const winW, winH = 1200, 900
	d := newDemo()
	d.settings.Set(true)
	tt := ui.NewTester(func() { d.settingsDialog() }, winW, winH)
	defer tt.Close()

	r := dialogPanelRect(t, tt)
	if math.Abs(float64(r.W-settingsDefaultWidth)) > 1 {
		t.Fatalf("initial panel width = %.1f, want %.1f", r.W, settingsDefaultWidth)
	}
	if wantH := settingsDefaultBodyHeight + settingsBodyAndFooterExtra; math.Abs(float64(r.H-wantH)) > 1 {
		t.Fatalf("initial panel height = %.1f, want %.1f", r.H, wantH)
	}

	// Right edge widens the panel while its left edge stays put.
	from := ui.Point{X: r.X + r.W - settingsResizeEdge/2, Y: r.Y + 120}
	tt.PressButton(from, 0, 1)
	tt.MoveTo(ui.Point{X: from.X + 110, Y: from.Y})
	tt.Frame()
	tt.ReleaseButton(ui.Point{X: from.X + 110, Y: from.Y}, 0)
	tt.Frame()
	r2 := dialogPanelRect(t, tt)
	if math.Abs(float64(r2.W-(r.W+110))) > 1.5 {
		t.Errorf("after right-edge drag width = %.1f, want %.1f", r2.W, r.W+110)
	}
	if math.Abs(float64(r2.X-r.X)) > 1 {
		t.Errorf("after right-edge drag left x moved from %.1f to %.1f", r.X, r2.X)
	}

	// Bottom edge adds height while the top stays put.
	from = ui.Point{X: r2.X + r2.W/2, Y: r2.Y + r2.H - settingsResizeEdge/2}
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 70})
	r3 := dialogPanelRect(t, tt)
	if math.Abs(float64(r3.H-(r2.H+70))) > 1.5 {
		t.Errorf("after bottom-edge drag height = %.1f, want %.1f", r3.H, r2.H+70)
	}
	if math.Abs(float64(r3.Y-r2.Y)) > 1 {
		t.Errorf("after bottom-edge drag top y moved from %.1f to %.1f", r2.Y, r3.Y)
	}

	// Bottom-right corner changes both dimensions at once.
	corner := ui.Point{X: r3.X + r3.W - 4, Y: r3.Y + r3.H - 4}
	tt.Drag(corner, ui.Point{X: corner.X + 60, Y: corner.Y + 40})
	r4 := dialogPanelRect(t, tt)
	if math.Abs(float64(r4.W-(r3.W+60))) > 1.5 || math.Abs(float64(r4.H-(r3.H+40))) > 1.5 {
		t.Errorf("after bottom-right corner drag size = %.1fx%.1f, want %.1fx%.1f", r4.W, r4.H, r3.W+60, r3.H+40)
	}
	if math.Abs(float64(r4.X-r3.X)) > 1 || math.Abs(float64(r4.Y-r3.Y)) > 1 {
		t.Errorf("after bottom-right corner drag origin moved %v -> %v", r3, r4)
	}

	// Left edge moves the left edge only, keeping the right edge fixed.
	leftHandle := ui.Point{X: r4.X + settingsResizeEdge/2, Y: r4.Y + r4.H/2}
	tt.Drag(leftHandle, ui.Point{X: leftHandle.X + 50, Y: leftHandle.Y})
	r5 := dialogPanelRect(t, tt)
	if math.Abs(float64(r5.X-(r4.X+50))) > 1.5 || math.Abs(float64(r5.W-(r4.W-50))) > 1.5 {
		t.Errorf("after left-edge drag rect = %+v, want x=%.1f w=%.1f", r5, r4.X+50, r4.W-50)
	}

	// Pulling far past the minimum clamps to the minimum size, never inverting.
	tt.Drag(ui.Point{X: r5.X + settingsResizeEdge/2, Y: r5.Y + 100}, ui.Point{X: r5.X + 2000, Y: r5.Y + 100})
	r6 := dialogPanelRect(t, tt)
	if math.Abs(float64(r6.W-settingsMinWidth)) > 1 {
		t.Errorf("minimum-clamped width = %.1f, want %.1f", r6.W, settingsMinWidth)
	}

	// Pulling far past the bottom-right drags beyond the window, which clamps
	// the panel inside settingsOuterMargin of the window.
	tt.Drag(ui.Point{X: r6.X + r6.W - 4, Y: r6.Y + r6.H - 4}, ui.Point{X: winW + 500, Y: winH + 500})
	r7 := dialogPanelRect(t, tt)
	if r7.X < settingsOuterMargin-1 || r7.Y < settingsOuterMargin-1 ||
		r7.X+r7.W > winW-settingsOuterMargin+1 || r7.Y+r7.H > winH-settingsOuterMargin+1 {
		t.Errorf("max-clamped panel rect %v exceeds the window margins (%dx%d)", r7, winW, winH)
	}
	done, ok := tt.Find(locales.Done())
	if !ok {
		t.Fatal("no Done button after resizing")
	}
	if done.X < r7.X || done.X+done.W > r7.X+r7.W || done.Y+done.H > r7.Y+r7.H {
		t.Errorf("Done button rect %v is outside resized panel %v", done, r7)
	}

	// Shrinking the main window keeps the resized dialog inside it.
	tt.Resize(600, 480)
	r8 := dialogPanelRect(t, tt)
	if r8.X < 0 || r8.Y < 0 || r8.X+r8.W > 600+0.5 || r8.Y+r8.H > 480+0.5 {
		t.Errorf("panel rect %v falls outside resized 600x480 window", r8)
	}

	// Closing and opening again keeps the user's width and centers the dialog.
	// (Toggle the signals directly rather than openSettings, which talks to
	// the main application loop unavailable inside ui.NewTester.)
	d.settings.Set(false)
	tt.Frame()
	d.settingsX.Set(-1)
	d.settingsY.Set(-1)
	d.settings.Set(true)
	tt.Frame()
	reopened := dialogPanelRect(t, tt)
	wantW := min(d.settingsW.Peek(), float32(600)-2*settingsOuterMargin)
	if math.Abs(float64(reopened.W-wantW)) > 1 {
		t.Errorf("reopened width = %.1f, want last width %.1f clamped to window (%.1f)", reopened.W, d.settingsW.Peek(), wantW)
	}
	if math.Abs(float64(reopened.X)-(600-float64(reopened.W))/2) > 1.5 {
		t.Errorf("reopened dialog is not centered horizontally: x=%.1f, width=%.1f", reopened.X, reopened.W)
	}
}

// Choosing an accent swatch in the settings dialog selects it in the accent
// signal and leaves the other swatches unchecked.
func TestSettingsAccentSwatchesChooseOnePreset(t *testing.T) {
	d := newDemo()
	tt := settingsTester(d)
	defer tt.Close()
	if !tt.Checked(accentName(accentPresets[defaultAccent])) {
		t.Error("the default accent swatch is not checked before a choice")
	}
	chosen := accentIndex("teal")
	if err := tt.Click(accentName(accentPresets[chosen])); err != nil {
		t.Fatal(err)
	}
	if got := d.accent.Peek(); got != chosen {
		t.Errorf("accent signal = %d after choosing teal, want %d", got, chosen)
	}
	if !tt.Checked(accentName(accentPresets[chosen])) {
		t.Error("the teal swatch is not checked after choosing it")
	}
	if tt.Checked(accentName(accentPresets[defaultAccent])) {
		t.Error("the default swatch stayed checked after choosing teal")
	}
	for _, preset := range accentPresets {
		name := accentName(preset)
		if _, ok := tt.AccessByRole(ui.RoleRadio, name); !ok {
			t.Errorf("no %q accent swatch in %q", name, tt.Texts())
		}
	}
}

// The settings dialog offers the PDF theme switch; it is on by default, so
// pages follow the app. A temporary toolbar tone leaves the switch alone, and
// turning the switch off returns pages to normal and takes over from that
// tone.
func TestSettingsPDFThemeSwitchFollowsTheApp(t *testing.T) {
	d := newDemo()
	var remembered [][2]bool
	previous := rememberPDFTone
	rememberPDFTone = func(follow, dark bool) { remembered = append(remembered, [2]bool{follow, dark}) }
	defer func() { rememberPDFTone = previous }()

	d.pdfDark.Set(true)
	tt := settingsTester(d)
	defer tt.Close()
	if !tt.HasExactText(locales.PdfFollowsAppColors()) {
		t.Fatalf("settings dialog texts %q, want %q", tt.Texts(), locales.PdfFollowsAppColors())
	}
	if !tt.HasExactText(locales.PdfThemeDescription()) {
		t.Fatalf("settings dialog texts %q, want the PDF theme explanation %q", tt.Texts(), locales.PdfThemeDescription())
	}
	info, ok := tt.AccessByRole(ui.RoleSwitch, locales.PdfFollowsAppColors())
	if !ok {
		t.Fatalf("no %q switch in %q", locales.PdfFollowsAppColors(), tt.Texts())
	}
	if !info.Checked {
		t.Error("the PDF theme switch is off before a change, want it on by default")
	}
	if !d.pdfToneDark(ui.DarkTheme()) {
		t.Fatal("pages do not follow the dark appearance by default")
	}
	d.pdfTonePreview.Set(pdfTonePreviewDark)
	tt.Frame()
	if info, _ := tt.AccessByRole(ui.RoleSwitch, locales.PdfFollowsAppColors()); !info.Checked {
		t.Error("a temporary toolbar tone turned the PDF theme switch off")
	}

	if err := tt.Click(locales.PdfFollowsAppColors()); err != nil {
		t.Fatal(err)
	}
	if d.pdfFollow.Peek() {
		t.Error("pdfFollow stayed on after turning the switch off")
	}
	if d.pdfDark.Peek() {
		t.Error("pages stayed inverted after turning the switch off")
	}
	if got := d.pdfTonePreview.Peek(); got != pdfTonePreviewNone {
		t.Errorf("page tone preview = %d after the switch took over, want %d", got, pdfTonePreviewNone)
	}
	if tone := d.pageTone(ui.DarkTheme()); tone.Dark {
		t.Error("pages tone in the dark appearance while they do not follow the app")
	}
	if info, _ := tt.AccessByRole(ui.RoleSwitch, locales.PdfFollowsAppColors()); info.Checked {
		t.Error("the PDF theme switch is on after turning it off")
	}
	if len(remembered) != 1 || remembered[0] != [2]bool{false, false} {
		t.Errorf("remembered PDF tones = %v, want [[false false]]", remembered)
	}

	if err := tt.Click(locales.PdfFollowsAppColors()); err != nil {
		t.Fatal(err)
	}
	if !d.pdfFollow.Peek() {
		t.Error("pdfFollow stayed off after turning the switch on again")
	}
	if tone := d.pageTone(ui.DarkTheme()); !tone.Dark {
		t.Error("pages do not tone in the dark appearance after following is turned on again")
	}
	if len(remembered) != 2 || remembered[1] != [2]bool{true, false} {
		t.Errorf("remembered PDF tones = %v, want the last [true false]", remembered)
	}
}

// The Restore last session switch is on by default and sits above the footer;
// toggling it updates the signal, remembers the choice and clears the stored
// session when switched off.
func TestSettingsRestoreLastSessionSwitch(t *testing.T) {
	f := stubSessionStore(t)
	d := newDemo()
	// The default body height fits Personalization whole; shrink the dialog
	// so its rows outgrow the scroll viewport and scrolling stays covered.
	d.settingsBodyH.Set(400)
	tt := settingsTester(d)
	defer tt.Close()

	if !tt.HasExactText(locales.RestoreLastSession()) || !tt.HasExactText(locales.RestoreLastSessionDescription()) {
		t.Fatalf("settings dialog texts %q, want the session restore row and note", tt.Texts())
	}
	info, ok := tt.AccessByRole(ui.RoleSwitch, locales.RestoreLastSession())
	if !ok {
		t.Fatalf("no %q switch in %q", locales.RestoreLastSession(), tt.Texts())
	}
	if !info.Checked || !d.sessionRestore.Peek() {
		t.Error("the Restore last session switch is off by default, want on")
	}
	done, ok := tt.AccessByRole(ui.RoleButton, locales.Done())
	if !ok {
		t.Fatalf("no Done button in %q", tt.Texts())
	}
	var viewport ui.Rect
	foundViewport := false
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleScroll {
			viewport, foundViewport = a.Bounds, true
			break
		}
	}
	if !foundViewport {
		t.Fatal("settings rows are not inside a scroll view")
	}
	if bottom := viewport.Y + viewport.H; bottom > done.Bounds.Y {
		t.Errorf("scroll viewport bottom y=%.1f reaches the Done button at y=%.1f, want it above the footer",
			bottom, done.Bounds.Y)
	}

	// Scrolling down brings the last row's switch fully inside the scroll
	// viewport, where a user click reaches it. Bounds are clipped to what
	// shows, so an off-screen switch has zero width or height.
	before := info.Bounds.Y
	center := ui.Point{X: viewport.X + viewport.W/2, Y: viewport.Y + viewport.H/2}
	tt.Scroll(center, 0, 240)
	info, _ = tt.AccessByRole(ui.RoleSwitch, locales.RestoreLastSession())
	if info.Bounds.Y >= before {
		t.Errorf("scrolling down moved switch y from %.1f to %.1f, want it scrolled up into view", before, info.Bounds.Y)
	}
	if top, bottom := info.Bounds.Y, info.Bounds.Y+info.Bounds.H; info.Bounds.W == 0 || top < viewport.Y-1 || bottom > viewport.Y+viewport.H+1 {
		t.Errorf("after scrolling, switch box %v is not fully inside the scroll viewport %v", info.Bounds, viewport)
	}

	if err := tt.Click(locales.RestoreLastSession()); err != nil {
		t.Fatal(err)
	}
	if d.sessionRestore.Peek() {
		t.Error("sessionRestore stayed on after turning the switch off")
	}
	if info, _ := tt.AccessByRole(ui.RoleSwitch, locales.RestoreLastSession()); info.Checked {
		t.Error("the Restore last session switch is on after turning it off")
	}
	if len(f.remember) != 1 || f.remember[0] || f.clears != 1 {
		t.Errorf("after turning off: remembered=%v clears=%d, want [false] and 1 clear", f.remember, f.clears)
	}

	if err := tt.Click(locales.RestoreLastSession()); err != nil {
		t.Fatal(err)
	}
	if !d.sessionRestore.Peek() {
		t.Error("sessionRestore stayed off after turning the switch on again")
	}
	if len(f.remember) != 2 || !f.remember[1] || f.clears != 1 {
		t.Errorf("after turning back on: remembered=%v clears=%d, want [false true] and 1 clear", f.remember, f.clears)
	}
}

// The check-for-updates row reports the state of a check in place: checking,
// up to date, a newer version, or a failure, and its button asks for a check
// at once.
func TestSettingsUpdateStatusFeedback(t *testing.T) {
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsUpdates())
	if tt.HasExactText(locales.UpdateChecking()) || tt.HasExactText(locales.UpdateUpToDate()) {
		t.Errorf("settings dialog shows an update status before a check: %q", tt.Texts())
	}

	d.updateChecking.Set(true)
	tt.Frame()
	if !tt.HasExactText(locales.UpdateChecking()) {
		t.Errorf("settings dialog texts %q, want %q while checking", tt.Texts(), locales.UpdateChecking())
	}

	d.updateChecking.Set(false)
	d.updateNote.Set(locales.UpdateUpToDate())
	tt.Frame()
	if !tt.HasExactText(locales.UpdateUpToDate()) {
		t.Errorf("settings dialog texts %q, want %q up to date", tt.Texts(), locales.UpdateUpToDate())
	}
	if tt.HasExactText(locales.UpdateChecking()) {
		t.Errorf("settings dialog keeps the checking status: %q", tt.Texts())
	}

	d.updateLatest.Set("0.2.0")
	tt.Frame()
	if !tt.HasExactText(locales.UpdateAvailable("0.2.0")) {
		t.Errorf("settings dialog texts %q, want %q", tt.Texts(), locales.UpdateAvailable("0.2.0"))
	}
	if tt.HasExactText(locales.UpdateUpToDate()) {
		t.Errorf("settings dialog keeps the up-to-date status while a newer version is out: %q", tt.Texts())
	}

	d.updateLatest.Set("")
	d.updateNote.Set(locales.UpdateCheckFailed())
	tt.Frame()
	if !tt.HasExactText(locales.UpdateCheckFailed()) {
		t.Errorf("settings dialog texts %q, want %q", tt.Texts(), locales.UpdateCheckFailed())
	}

	if err := tt.Click(locales.UpdateCheckNow()); err != nil {
		t.Fatal(err)
	}
	if !d.updateOpen.Peek() {
		t.Error("Check now did not open the update window")
	}
}

// overlayDividerTester opens the settings dialog over the window's own
// background with the app's themes, the way the application stacks it: the
// overlay glass blurs and tints the dimmed window under the panel.
func overlayDividerTester(t *testing.T, dark bool) *ui.Tester {
	t.Helper()
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	d.settings.Set(true)
	light := readerChrome(ui.LightTheme(), accentPresets[defaultAccent])
	darkTheme := readerChrome(ui.DarkTheme(), accentPresets[defaultAccent])
	view := func() {
		ui.Current().SetThemes(&light, &darkTheme)
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			d.settingsDialog()
		})
	}
	return ui.NewTesterWith(view, 780, 760, ui.TesterOptions{Dark: dark})
}

// The rules between the settings rows stay visible on the overlay glass in
// both appearances. The glass surface is close to the opaque panel's border
// colour in the light appearance, which made the rules disappear there; the
// glass divider must stand out from the panel surface by a clear margin in
// both themes.
func TestSettingsRowDividersVisibleInBothThemes(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
	}{
		{"light", false},
		{"dark", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := overlayDividerTester(t, tc.dark)
			defer tt.Close()
			lang, ok := tt.Find(locales.Language())
			if !ok {
				t.Fatalf("no Language row in %q", tt.Texts())
			}
			appearance, ok := tt.Find(locales.Appearance())
			if !ok {
				t.Fatalf("no Appearance row in %q", tt.Texts())
			}
			img := tt.Image()
			// Sample a column between the row titles and the controls, where
			// the only ink between the two rows is their divider.
			x := int(lang.X) + 120
			top, bottom := int(lang.Y+lang.H)+2, int(appearance.Y)-2
			if bottom-top < 4 {
				t.Fatalf("rows leave no gap to sample: Language ends at %.0f, Appearance starts at %.0f", lang.Y+lang.H, appearance.Y)
			}
			bg := img.RGBAAt(x, top)
			peak := 0
			for y := top; y <= bottom; y++ {
				c := img.RGBAAt(x, y)
				peak = max(peak, absDiff(c.R, bg.R), absDiff(c.G, bg.G), absDiff(c.B, bg.B))
			}
			if peak < 12 {
				t.Errorf("row divider differs from the glass surface by only %d levels (Language %v, Appearance %v), want at least 12", peak, lang, appearance)
			}
		})
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
