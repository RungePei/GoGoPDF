package main

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	controlSize = 32
	chromeInset = 12
	// toolbarHeight is the toolbar's row height: a control plus its top and
	// bottom padding. The floating chrome reserves this much room.
	toolbarHeight = controlSize + 12
	// sidebarToggleInset puts the sidebar toggle's icon on the same vertical
	// axis as the rail buttons below: the rail centers its buttons in
	// railWidth minus the 1px border, while the toolbar starts at chromeInset.
	sidebarToggleInset = float32(railWidth-1)/2 - (chromeInset + controlSize/2)
)

// toolbarRow is the toolbar between its divider lines, the row the tab strip
// button hides and shows.
func (d *demo) toolbarRow() {
	ui.Column().
		Style(s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).
		Material(toolbarGlass).
		Children(func() { d.toolbar() })
}

func (d *demo) toolbar() {
	ui.Toolbar(func() {
		// The sidebar toggle sits above the navigation rail, aligned with its
		// buttons, so it reads as the rail's own control.
		toolbarButton(d.sidebarToggleLabel, iconPanelLeft).
			Style(s.MarginStart(sidebarToggleInset)).
			OnClick(d.toggleSidebar)
		ui.Spacer()
		d.pageControls()
		d.zoomControls()
		d.fitControls()
		d.pageViewControls()
		// The appearance switch and the page colors button are temporary
		// window controls: they stay available without a document and leave
		// the settings untouched.
		toolbarGroup(func() {
			d.appearanceToggle()
			toolbarToggle(locales.InvertPDF(), iconContrast, func() bool { return d.pdfToneDark(ui.Current().Theme()) }).
				OnClick(d.togglePDFTone)
		})
		empty := func() bool { return d.sidebarState().Get().PageCount == 0 }
		toolbarToggle(locales.AnnotationMode(), iconAnnotations, func() bool { return d.annotOn.Get() }).
			Disabled(empty).
			OnClick(d.toggleAnnotationMode)
		toolbarButton(locales.RotateClockwise(), iconRotateCw).
			Disabled(empty).
			OnClick(func() { d.sidebarViewer().SetRotation(d.sidebarState().Peek().Rotation + 1) })
		toolbarToggle(locales.SplitView(), iconPanelRight, func() bool { return d.splitOn.Get() }).
			Disabled(func() bool { return empty() && !d.splitOn.Get() }).
			OnClick(d.toggleSplit)
		ui.Show(func() bool { return d.splitOn.Get() }, func() {
			ui.Show(func() bool { return !d.splitHeaderHidden.Get() }, func() {
				toolbarButton(locales.HideSplitHeader(), iconPanelTopClose).OnClick(d.toggleSplitHeader)
			}, func() {
				toolbarButton(locales.ShowSplitHeader(), iconPanelTopOpen).OnClick(d.toggleSplitHeader)
			})
		})
		// Settings stay available without a document: the language is the
		// window's, not the document's.
		toolbarButton(locales.Settings(), iconSettings).OnClick(d.openSettings)
	}).Label(locales.PdfControls()).Style(s.Width(s.Fill), s.Gap(space2), s.Padding(space1, chromeInset))
}

// appearanceToggle is the toolbar button switching the window between the
// light and dark appearances. Its name and icon describe the switch it makes:
// the sun while the window is dark and the moon while it is light.
func (d *demo) appearanceToggle() {
	label := func() string {
		if ui.Current().Theme().Dark {
			return locales.SwitchToLightAppearance()
		}
		return locales.SwitchToDarkAppearance()
	}
	ui.Button("").Label(label).Tooltip(label).
		Style(toolbarIconButtonStyle).
		OnClick(d.toggleAppearance).
		Children(func() {
			ui.Show(func() bool { return ui.Current().Theme().Dark }, func() {
				toolbarIcon(iconSun)
			}, func() {
				toolbarIcon(iconMoon)
			})
		})
}

func (d *demo) pageControls() {
	c := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Radius(func() float32 { return c.Theme().Radius }), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		toolbarButton(locales.PreviousPage(), iconChevronLeft).
			Disabled(func() bool { return !d.sidebarViewer().HasPreviousPage() }).
			OnClick(func() { d.sidebarViewer().GoToPreviousPage() })
		d.pageField = ui.TextInput(d.pageEntry).
			Keyboard(ui.KeyboardNumber).
			OnSubmit(func() {
				page, err := strconv.Atoi(d.pageEntry.Peek())
				if err != nil || !d.sidebarViewer().GoToShownPage(page) {
					d.pageEntry.Set(pageLabel(d.sidebarState().Peek().Page))
				}
			})
		d.pageField.Label(locales.PageNumber()).
			Style(s.Width(48), s.Height(controlSize-2), s.PaddingX(2), s.BorderWidth(0), s.Background(s.Transparent), s.TextAlign(s.Center)).
			FocusRing(true).FocusRingOffset(-2).
			Disabled(func() bool { return d.sidebarState().Get().Page == 0 }).
			OnFocus(func(focused bool) {
				if !focused {
					d.pageEntry.Set(pageLabel(d.sidebarState().Peek().Page))
				}
			})
		ui.Text(func() string { return fmt.Sprintf("/ %d", d.sidebarState().Get().PageCount) }).
			Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.PaddingEnd(4))
		toolbarButton(locales.NextPage(), iconChevronRight).
			Disabled(func() bool { return !d.sidebarViewer().HasNextPage() }).
			OnClick(func() { d.sidebarViewer().GoToNextPage() })
	})
}

func (d *demo) zoomControls() {
	c := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Radius(func() float32 { return c.Theme().Radius }), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		toolbarButton(locales.ZoomOut(), iconMinus).
			Disabled(func() bool {
				st := d.sidebarState().Get()
				return st.Page == 0 || st.Zoom <= st.MinZoom
			}).
			OnClick(func() { d.sidebarViewer().SetZoom(d.sidebarState().Peek().Zoom / 1.25) })
		d.zoomField = ui.TextInput(d.zoomEntry).
			Keyboard(ui.KeyboardNumber).
			OnSubmit(func() {
				st := d.sidebarState().Peek()
				minPercent := int(math.Round(float64(cmp.Or(st.MinZoom, 0.5)) * 100))
				maxPercent := int(math.Round(float64(cmp.Or(st.MaxZoom, 4)) * 100))
				text := strings.TrimSuffix(strings.TrimSpace(d.zoomEntry.Peek()), "%")
				percent, err := strconv.Atoi(text)
				if err != nil {
					d.zoomEntry.Set(zoomLabel(st.Zoom))
					return
				}
				zoom := float32(min(max(percent, minPercent), maxPercent)) / 100
				d.sidebarViewer().SetZoom(zoom)
				d.zoomEntry.Set(zoomLabel(zoom))
			})
		d.zoomField.Label(locales.ZoomLevel()).
			Style(s.Width(48), s.Height(controlSize-2), s.PaddingX(2), s.BorderWidth(0), s.Background(s.Transparent), s.TextAlign(s.Center)).
			FocusRing(true).FocusRingOffset(-2).
			Disabled(func() bool { return d.sidebarState().Get().Page == 0 }).
			OnFocus(func(focused bool) {
				if !focused {
					d.zoomEntry.Set(zoomLabel(d.sidebarState().Peek().Zoom))
				}
			})
		toolbarButton(locales.ZoomIn(), iconPlus).
			Disabled(func() bool {
				st := d.sidebarState().Get()
				return st.Page == 0 || st.Zoom >= st.MaxZoom
			}).
			OnClick(func() { d.sidebarViewer().SetZoom(d.sidebarState().Peek().Zoom * 1.25) })
	})
}

// fitControls are the two fit modes: fit page and fit width. Each is a
// toggle, marked while the reader fits pages that way.
func (d *demo) fitControls() {
	empty := func() bool { return d.sidebarState().Get().PageCount == 0 }
	toolbarGroup(func() {
		toolbarToggle(locales.FitPage(), iconExpand, func() bool { return d.sidebarState().Get().Fit == pdf.FitPage }).
			Disabled(empty).OnClick(func() { d.sidebarViewer().SetFit(pdf.FitPage) })
		toolbarToggle(locales.FitWidth(), iconMoveHorizontal, func() bool { return d.sidebarState().Get().Fit == pdf.FitWidth }).
			Disabled(empty).OnClick(func() { d.sidebarViewer().SetFit(pdf.FitWidth) })
	})
}

// pageViewControls choose how many pages share a row: one, two or three. Each
// is a toggle, marked while the reader shows that many pages per row.
func (d *demo) pageViewControls() {
	empty := func() bool { return d.sidebarState().Get().PageCount == 0 }
	toolbarGroup(func() {
		toolbarToggle(locales.PageViewSingle(), iconSquare, func() bool { return d.sidebarState().Get().PagesPerRow == 1 }).
			Disabled(empty).OnClick(func() { d.sidebarViewer().SetPagesPerRow(1) })
		toolbarToggle(locales.PageViewTwo(), iconColumns2, func() bool { return d.sidebarState().Get().PagesPerRow == 2 }).
			Disabled(empty).OnClick(func() { d.sidebarViewer().SetPagesPerRow(2) })
		toolbarToggle(locales.PageViewThree(), iconColumns3, func() bool { return d.sidebarState().Get().PagesPerRow == 3 }).
			Disabled(empty).OnClick(func() { d.sidebarViewer().SetPagesPerRow(3) })
	})
}

// toolbarGroup sets a related set of toolbar controls apart in a rounded
// bordered container, so each logical group reads as one unit.
func toolbarGroup(fn func()) {
	c := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Radius(func() float32 { return c.Theme().Radius }),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(fn)
}

// toolbarToggleLabel names the tab strip button for the toolbar row it hides
// or shows, so the button reads as the action it performs.
func (d *demo) toolbarToggleLabel() string {
	if d.toolbarHidden.Get() {
		return locales.ShowToolbar()
	}
	return locales.HideToolbar()
}

// sidebarToggleLabel names the toolbar button for the sidebar it hides or
// shows, so the button reads as the action it performs.
func (d *demo) sidebarToggleLabel() string {
	if d.sidebarHidden.Get() {
		return locales.ShowSidebar()
	}
	return locales.HideSidebar()
}

// toolbarIconButtonStyle is the look of the icon-only toolbar buttons that
// are plain actions, such as the sidebar toggle and the appearance switch.
var toolbarIconButtonStyle = s.Of(
	s.Width(controlSize), s.Height(controlSize), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0),
	designTransition,
	s.TextColor(s.Palette.TextMuted),
	s.Hover(s.TextColor(s.Palette.Text)),
	s.Pressed(s.Opacity(0.75)),
	s.Disabled(s.Opacity(0.4)),
)

// toolbarButton is an icon-only toolbar control. Its label may be a plain
// string or a function, so a control whose action changes keeps its name and
// tooltip current.
func toolbarButton[V ui.StringValue](label V, name iconName) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).
		Style(toolbarIconButtonStyle).
		Children(func() { toolbarIcon(name) })
}

// toolbarToggle is a toolbar button that shows the state it sets: its icon
// takes the accent colour and its face the active surface while active.
func toolbarToggle(label string, name iconName, active func() bool) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).
		Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0), designTransition,
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.TextColor(s.Palette.Accent)),
			s.Pressed(s.Opacity(0.75)),
			s.When(active, s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent)),
			s.Disabled(s.Opacity(0.4))).
		Children(func() { toolbarIcon(name) })
}

// toolbarIcon is the standard toolbar icon: 18 pixels from the registry.
func toolbarIcon(name iconName) ui.Element {
	return iconElement(name, iconToolbar)
}
