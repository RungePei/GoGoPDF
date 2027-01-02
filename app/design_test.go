package main

import (
	"strconv"
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The toolbar exposes every view action directly: the fit modes, the three
// page views, rotation, split view and the settings button.
func TestToolbarShowsViewControls(t *testing.T) {
	d := newDemo()
	d.status.Set(pdf.State{PageCount: 2, Page: 1})
	tt := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer tt.Close()

	for _, label := range []string{
		locales.FitPage(), locales.FitWidth(),
		locales.PageViewSingle(), locales.PageViewTwo(), locales.PageViewThree(),
		locales.RotateClockwise(), locales.SplitView(), locales.Settings(),
	} {
		if !tt.HasText(label) {
			t.Errorf("toolbar texts %q, want %q", tt.Texts(), label)
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
			t.Errorf("%s is not a toolbar button", label)
		}
	}
	if tt.HasText(locales.HideToolbar()) || tt.HasText(locales.ShowToolbar()) {
		t.Errorf("toolbar texts %q, want no toolbar toggle", tt.Texts())
	}
}

// The tab strip carries the application icon at its left and a new-tab
// button after the tabs.
func TestTabStripHasIconAndNewTab(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() { d.tabBar() }, 900, 600)
	defer tt.Close()

	if w, h := appIcon.Size(); w == 0 || h == 0 {
		t.Fatalf("application icon is %dx%d, want a decoded image", w, h)
	}
	for _, label := range []string{"GoGoPDF application icon", locales.NewTab()} {
		if !tt.HasText(label) {
			t.Errorf("tab strip texts %q, want %q", tt.Texts(), label)
		}
	}
}

// The new-tab button follows the last tab instead of sitting at the far right.
func TestTabStripNewTabFollowsTabs(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, "first.pdf"), newTab(2, "second.pdf")})
	tt := ui.NewTester(func() { d.tabBar() }, 900, 600)
	defer tt.Close()

	last, ok := tt.Find("second")
	if !ok {
		t.Fatalf("tab not found in %v", tt.Texts())
	}
	button, ok := tt.Find(locales.NewTab())
	if !ok {
		t.Fatalf("new-tab button not found in %v", tt.Texts())
	}
	if gap := button.X - (last.X + last.W); gap < -1 || gap > 16 {
		t.Errorf("new-tab button is %.1f px from the last tab, want it adjacent", gap)
	}
	if button.X > 500 {
		t.Errorf("new-tab button at x=%.1f looks pinned to the right edge", button.X)
	}
}

// Every name in the icon registry resolves to the same 24x24 Lucide canvas.
func TestIconRegistryHasLucideIcons(t *testing.T) {
	for _, name := range []iconName{
		iconChevronLeft, iconChevronRight, iconChevronDown, iconChevronUp,
		iconMinus, iconPlus, iconSearch, iconSliders, iconListTree, iconFolder,
		iconFolderOpen, iconLayoutGrid, iconFileText, iconX, iconPin, iconPanelLeft, iconPanelTop,
		iconPanelTopOpen, iconPanelTopClose, iconPanelRight,
		iconExpand, iconMoveHorizontal, iconSquare, iconColumns2, iconColumns3,
		iconRotateCw, iconHistory, iconSettings, iconTrash2, iconEye, iconEyeOff,
		iconKeyRound, iconArrowUp, iconArrowDown, iconSun, iconMoon, iconContrast,
		iconDownload, iconPackageCheck, iconMonitor, iconRefreshCw, iconGlobe,
		iconInfo,
		iconAnnotations, iconSelect, iconHighlight, iconUnderline, iconStrikeout,
		iconTextNote, iconCircle, iconLine, iconArrowUpRight, iconPencil,
		iconUndo, iconRedo, iconFileDown, iconFileUp,
	} {
		svg := icon(name)
		if w, h := svg.Size(); w != 24 || h != 24 {
			t.Errorf("icon %q is %.0fx%.0f, want 24x24", name, w, h)
		}
		if unsupported := svg.Unsupported(); len(unsupported) > 0 {
			t.Errorf("icon %q has unsupported SVG: %v", name, unsupported)
		}
	}
	if len(iconRegistry) != 57 {
		t.Errorf("icon registry has %d icons, want 57", len(iconRegistry))
	}
}

// The Recent files panel and the Files panel name themselves in their title
// rows and keep their contents apart: recent documents in one, the opened
// folder tree in the other.
func TestRecentFilesAndFilesPanelsKeepTheirContents(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf")})
	d.openedItems.Set([]openedItem{{path: nativePath("C:/docs"), isDir: true}})
	recent := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	if !recent.HasText(locales.RecentFiles()) {
		t.Errorf("Recent files panel texts %q, want its title", recent.Texts())
	}
	if !recent.HasText("paper.pdf") {
		t.Errorf("Recent files panel texts %q, want the session's document", recent.Texts())
	}
	recent.Close()
	files := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer files.Close()
	for _, label := range []string{locales.Files(), "docs"} {
		if !files.HasText(label) {
			t.Errorf("Files panel texts %q, want %q", files.Texts(), label)
		}
	}
	if files.HasText("paper.pdf") {
		t.Errorf("Files panel texts %q, want no recent document in the folder tree", files.Texts())
	}
}

// Narrow tabs keep room for at least the first character of their title: the
// hidden close button overlays the tab's right edge instead of taking 32px
// from the title, while still closing the tab once it is hovered.
func TestTabStripNarrowTabsShowTitleText(t *testing.T) {
	d := newDemo()
	var tabs []tab
	for i := 1; i <= 12; i++ {
		tabs = append(tabs, newTab(uint64(i), nativePath("C:/docs/中文文档标题")+strconv.Itoa(i)+`.pdf`))
	}
	d.tabs.Set(tabs)
	d.active.Set(0)
	tt := ui.NewTester(func() { d.tabBar() }, 900, 600)
	defer tt.Close()

	// A first CJK character plus the ellipsis must fit even in a pinned tab
	// at the minimum width; the close button must take no width from it.
	need := ui.ShapeText("中…", s.Of(s.SingleLine(true), s.FontSize(fontBody)), 1000).Width
	first, ok := tt.Find(tabs[1].name)
	if !ok {
		t.Fatalf("tab %q not found in %q", tabs[1].name, tt.Texts())
	}
	if first.W < tabMinWidth-1 {
		t.Errorf("narrow tab width = %.0f, want at least %d", first.W, tabMinWidth)
	}
	// Count the title's painted extent past the width of one character plus
	// an ellipsis: an ellipsis alone stops well before that mark.
	img := tt.Image()
	bg := img.RGBAAt(int(first.X)+3, int(first.Y)+int(first.H/2))
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	// space2 is the tab's horizontal padding; need is measured from the
	// first character of the title.
	minGlyphX := int(first.X + space2 + need)
	painted := false
	for y := int(first.Y) + 6; y < int(first.Y+first.H)-6 && !painted; y++ {
		for x := minGlyphX; x < int(first.X+first.W-space2); x++ {
			c := img.RGBAAt(x, y)
			if diff(c.R, bg.R)+diff(c.G, bg.G)+diff(c.B, bg.B) > 40 {
				painted = true
				break
			}
		}
	}
	if !painted {
		t.Errorf("narrow tab title paints no character past x=%d, want at least one character before the ellipsis", minGlyphX)
	}

	// Clicking the title at rest selects the tab; the hidden close button
	// does not intercept it.
	tt.ClickAt(ui.Point{X: first.X + 12, Y: first.Y + first.H/2})
	if got := d.active.Peek(); got != 1 {
		t.Errorf("active = %d after clicking a narrow tab's title, want 1", got)
	}
	if got := len(d.tabs.Peek()); got != len(tabs) {
		t.Fatalf("%d tabs after clicking the title, want %d", got, len(tabs))
	}

	// Hovering reveals the close button, whose 32x32 hit area still closes.
	// The button sits flush with the tab's inner right edge, inside its 1px
	// border.
	if err := tt.Hover(tabs[1].name); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(ui.Point{X: first.X + first.W - 1 - tabCloseSize/2, Y: first.Y + first.H/2})
	if got := len(d.tabs.Peek()); got != len(tabs)-1 {
		t.Errorf("%d tabs after clicking the close button, want %d", got, len(tabs)-1)
	}
}

// The toolbar's sidebar toggle shares the vertical axis of the navigation
// rail's buttons, so the two columns read as one control area.
func TestSidebarToggleAlignsWithRailButtons(t *testing.T) {
	d := newDemo()
	rail := ui.NewTester(func() { d.rail() }, railWidth, 400)
	defer rail.Close()
	toolbar := ui.NewTester(func() { d.toolbar() }, 900, 600)
	defer toolbar.Close()

	railButton, ok := rail.Find(locales.Files())
	if !ok {
		t.Fatalf("rail button not found in %q", rail.Texts())
	}
	toggle, ok := toolbar.Find(locales.HideSidebar())
	if !ok {
		t.Fatalf("sidebar toggle not found in %q", toolbar.Texts())
	}
	// Both icons are centered in their buttons.
	want := railButton.X + railButton.W/2
	got := toggle.X + toggle.W/2
	if diff := got - want; diff < -1 || diff > 1 {
		t.Errorf("sidebar toggle icon axis = %.1f, rail button axis = %.1f (diff %.1f)", got, want, diff)
	}
}
