package main

import (
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// languageFollow is the language choice following the languages of the
// system, which is the default: the empty tag tells SetLocale to follow
// them again, and the languages the app is written in that match none of
// them show English.
const languageFollow = ""

// languageChoices are the language row's choices: following the system,
// then each language the app is written in, its own first.
func languageChoices() []string {
	return append([]string{languageFollow}, mygo.App.Languages()...)
}

// languageName names a language choice: the follow choice says so in the
// language the app shows, and each language shows its own name.
func languageName(tag string) string {
	if tag == languageFollow {
		return locales.FollowSystemLanguage()
	}
	return i18n.Autonym(tag)
}

// openSettings shows the settings dialog, its language row showing the
// language the app shows now, or that it follows the system's.
func (d *demo) openSettings() {
	d.language.Set(mygo.App.ChosenLocale())
	d.defaultPDF.Set(checkDefaultPDF())
	d.defaultPDFNote.Set("")
	d.defaultPDFNoteErr.Set(false)
	d.settingsTab.Set(settingsSectionPersonalization)
	// Open centered on the window at the size the user last dragged to.
	d.settingsX.Set(-1)
	d.settingsY.Set(-1)
	d.settings.Set(true)
}

// The sections the settings dialog's sidebar lists, in the order it shows
// them, and where each shows its rows in the right pane.
const (
	settingsSectionPersonalization = iota
	settingsSectionSystemIntegration
	settingsSectionUpdates
	settingsSectionNetwork
	settingsSectionAbout
)

// projectURL is the GitHub page of the project, shown in the About section.
const projectURL = "https://github.com/" + updateSourceRepo

// The settings dialog's metrics. Every control shares one height and corner
// radius so the rows read as one system. The sidebar is a compact navigation
// column with a small line icon per section; the right pane's content takes
// the pane's width. The body keeps one height per dialog size so switching
// sections never resizes the dialog, and each section's rows scroll inside it
// when they outgrow the room. The user can drag the panel's edges and corners
// between its minimum size and what fits inside settingsOuterMargin of the
// window.
const (
	settingsDefaultWidth      float32 = 720
	settingsDefaultBodyHeight float32 = 448
	settingsMinWidth          float32 = 560
	settingsMinBodyHeight     float32 = 240
	settingsOuterMargin       float32 = 24
	settingsSidebarWidth      float32 = 180
	settingsFooterHeight      float32 = 64
	settingsResizeEdge        float32 = 6
	settingsResizeCorner      float32 = 16
	// settingsBodyAndFooterExtra is the fixed chrome around and below the body
	// row: the footer bar, the divider above it and the panel's 1px top and
	// bottom borders.
	settingsBodyAndFooterExtra = settingsFooterHeight + 3
	settingsNavHeight          = 32
	settingsControlHeight      = 32
	settingsRowPadding         = 12
	settingsStatusDot          = 6
)

// The settings controls sit on the overlay material, which is lighter than
// the window background in the light theme and darker in the dark theme. The
// segmented track is recessed below the controls and the chosen segment rises
// above it, so selection reads by elevation in both themes instead of by a
// hardcoded tint. The sidebar's selected and hovered rows are faint washes
// mixed from the theme's text colour, so they stay quieter than the controls
// around them.
var (
	settingsTrackColor    = s.LightDark(lightPalette.hover, darkPalette.background)
	settingsSelectedColor = s.LightDark(lightPalette.panel, darkPalette.hover)
	settingsNavChecked    = s.LightDark(
		lightPalette.panel.Mix(lightPalette.textPrimary, 0.05),
		darkPalette.panel.Mix(darkPalette.textPrimary, 0.05),
	)
	settingsNavHover = s.LightDark(
		lightPalette.panel.Mix(lightPalette.textPrimary, 0.028),
		darkPalette.panel.Mix(darkPalette.textPrimary, 0.03),
	)

	settingsControlBase = s.Of(
		s.Height(settingsControlHeight), s.Radius(radiusControl), s.FontSize(fontBody),
	)
	settingsButtonStyle    = s.Of(settingsControlBase, s.Padding(0, space3))
	settingsSelectStyle    = s.Of(settingsControlBase, s.Width(176), s.Padding(0, space3), s.Justify(s.SpaceBetween))
	settingsInputStyle     = s.Of(settingsControlBase, s.Width(240), s.Padding(0, space3))
	settingsSegmentedStyle = s.Of(
		settingsControlBase, s.Padding(2), s.Gap(2),
		s.Background(settingsTrackColor), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	settingsSegmentItemStyle = s.Of(
		s.Padding(0, space3), s.Radius(radiusSmall),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.Checked(
			s.Background(settingsSelectedColor),
			s.TextColor(s.Palette.Text),
			s.FontWeight(s.Medium),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.10)}),
		),
	)
	settingsNoteStyle = s.Of(
		s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.35),
	)
	settingsRowTitleStyle = s.Of(
		s.FontSize(fontBody), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true),
	)
	settingsPageTitleStyle = s.Of(
		s.FontSize(fontHeading), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true),
	)
	settingsPageDescriptionStyle = s.Of(
		s.FontSize(fontBody), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.4),
	)
)

// settingsDialog is the modal settings panel: the section titles in a left
// sidebar, the selected section in the right pane under its page title, and a
// footer with the button that closes it. Every setting applies as soon as it
// changes; Done only dismisses the panel. Its edges and corners drag to
// resize the panel while its opposite edges stay where they were.
func (d *demo) settingsDialog() {
	ui.DialogBase(d.settings, func(back, panel ui.Element) {
		// Top-left alignment plus the panel's margins places it at exact window
		// coordinates, so dragging one edge never shifts the opposite one.
		back.Style(s.Align(s.Start), s.Justify(s.Start), s.Background(s.RGBA(0, 0, 0, 0.4)))
		panel.Style(
			s.Width(func() float32 { w, _, _, _ := d.settingsGeometry(); return w }),
			s.MarginLeft(func() float32 { _, _, left, _ := d.settingsGeometry(); return left }),
			s.MarginTop(func() float32 { _, _, _, top := d.settingsGeometry(); return top }),
			s.Padding(0), s.Gap(0), s.NoShrink(true),
			s.Radius(radiusPanel), s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.25)}),
		).Material(overlayGlass)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Stretch),
			s.Height(func() float32 { _, bodyH, _, _ := d.settingsGeometry(); return bodyH }),
		).Children(func() {
			d.settingsSidebar()
			ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
			d.settingsPane()
		})
		overlayDivider()
		d.settingsFooter()

		// Edge strips first and corners last so a corner's diagonal drag wins
		// where it overlaps an edge.
		d.settingsResizeHandle(0, -1, s.CursorResizeNS)
		d.settingsResizeHandle(0, 1, s.CursorResizeNS)
		d.settingsResizeHandle(-1, 0, s.CursorResizeEW)
		d.settingsResizeHandle(1, 0, s.CursorResizeEW)
		d.settingsResizeHandle(-1, -1, s.CursorResizeNWSE)
		d.settingsResizeHandle(1, 1, s.CursorResizeNWSE)
		d.settingsResizeHandle(1, -1, s.CursorResizeNESW)
		d.settingsResizeHandle(-1, 1, s.CursorResizeNESW)
	})
}

// settingsGeometry gives the panel's width, body height and top-left corner
// in window DIPs for the window's current size. Size and position stay inside
// settingsOuterMargin of the window, and a negative X or Y centers the panel
// on that axis.
func (d *demo) settingsGeometry() (w, bodyH, left, top float32) {
	size := ui.Current().Size().Get()
	maxW := max(float32(1), size.Width-2*settingsOuterMargin)
	maxBodyH := max(float32(1), size.Height-settingsBodyAndFooterExtra-2*settingsOuterMargin)
	w = min(max(d.settingsW.Get(), min(settingsMinWidth, maxW)), maxW)
	bodyH = min(max(d.settingsBodyH.Get(), min(settingsMinBodyHeight, maxBodyH)), maxBodyH)
	totalH := bodyH + settingsBodyAndFooterExtra

	left = d.settingsX.Get()
	if left < 0 {
		left = (size.Width - w) / 2
	} else {
		left = min(max(left, settingsOuterMargin), size.Width-settingsOuterMargin-w)
	}
	top = d.settingsY.Get()
	if top < 0 {
		top = (size.Height - totalH) / 2
	} else {
		top = min(max(top, settingsOuterMargin), size.Height-settingsOuterMargin-totalH)
	}
	return
}

// settingsResizeHandle places an invisible drag strip along one edge (dx or
// dy ±1, the other 0) or one corner (both ±1) of the settings panel. A drag
// moves only the edges the handle owns; the others stay fixed unless the
// window's margin or the panel's minimum size stops them.
func (d *demo) settingsResizeHandle(dx, dy int, cursor s.CursorShape) {
	attrs := []s.Attr{s.Position(s.Absolute), s.Cursor(cursor), s.ZIndex(20)}
	switch {
	case dx == 0 && dy != 0:
		// Top or bottom strip between the corners.
		attrs = append(attrs, s.Left(settingsResizeEdge), s.Right(settingsResizeEdge), s.Height(settingsResizeEdge))
		if dy < 0 {
			attrs = append(attrs, s.Top(0))
		} else {
			attrs = append(attrs, s.Bottom(0))
		}
	case dx != 0 && dy == 0:
		// Left or right strip between the corners.
		attrs = append(attrs, s.Top(settingsResizeEdge), s.Bottom(settingsResizeEdge), s.Width(settingsResizeEdge))
		if dx < 0 {
			attrs = append(attrs, s.Left(0))
		} else {
			attrs = append(attrs, s.Right(0))
		}
	default:
		// One corner square.
		attrs = append(attrs, s.Width(settingsResizeCorner), s.Height(settingsResizeCorner))
		if dx < 0 {
			attrs = append(attrs, s.Left(0))
		} else {
			attrs = append(attrs, s.Right(0))
		}
		if dy < 0 {
			attrs = append(attrs, s.Top(0))
		} else {
			attrs = append(attrs, s.Bottom(0))
		}
	}

	var (
		pressed             bool
		startWX, startWY    float32
		startW, startH      float32
		startLeft, startTop float32
	)
	ui.Box().Style(attrs...).AccessHidden(true).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			startW, startH, startLeft, startTop = d.settingsGeometry()
			startWX, startWY = ev.Window.X, ev.Window.Y
			pressed = true
			d.settingsX.Set(startLeft)
			d.settingsY.Set(startTop)
		case ui.PointerMove:
			if !pressed {
				return
			}
			size := ui.Current().Size().Peek()
			maxW := max(float32(1), size.Width-2*settingsOuterMargin)
			maxH := max(float32(1), size.Height-settingsBodyAndFooterExtra-2*settingsOuterMargin)
			minW, minH := min(settingsMinWidth, maxW), min(settingsMinBodyHeight, maxH)
			moveX, moveY := ev.Window.X-startWX, ev.Window.Y-startWY
			w, h, left, top := startW, startH, startLeft, startTop

			switch {
			case dx > 0:
				w = min(max(startW+moveX, minW), maxW, size.Width-settingsOuterMargin-startLeft)
			case dx < 0:
				// The right edge stays at startLeft+startW.
				right := startLeft + startW
				w = min(max(startW-moveX, minW), maxW, right-settingsOuterMargin)
				left = right - w
			}
			switch {
			case dy > 0:
				h = min(max(startH+moveY, minH), maxH, size.Height-settingsOuterMargin-settingsBodyAndFooterExtra-top)
			case dy < 0:
				// The panel's bottom stays at startTop+startH+footer.
				bottomBody := startTop + startH + settingsBodyAndFooterExtra
				h = min(max(startH-moveY, minH), maxH, bottomBody-settingsOuterMargin-settingsBodyAndFooterExtra)
				top = bottomBody - h - settingsBodyAndFooterExtra
			}
			d.settingsW.Set(w)
			d.settingsBodyH.Set(h)
			if dx != 0 {
				d.settingsX.Set(left)
			}
			if dy != 0 {
				d.settingsY.Set(top)
			}
		case ui.PointerRelease, ui.PointerCancel:
			pressed = false
		}
	})
}

// settingsPane is the dialog's right column: the selected section's title,
// short explanation and rows, filling the pane and aligned to a shared left
// edge.
func (d *demo) settingsPane() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(space6), s.Align(s.Start)).Children(func() {
		ui.Show(func() bool { return d.settingsTab.Get() == settingsSectionPersonalization }, func() {
			settingsPage(
				func() string { return locales.SettingsPersonalization() },
				func() string { return locales.SettingsPersonalizationDescription() },
				d.personalizationRows,
			)
		})
		ui.Show(func() bool { return d.settingsTab.Get() == settingsSectionSystemIntegration }, func() {
			settingsPage(
				func() string { return locales.SettingsSystemIntegration() },
				func() string { return locales.SettingsSystemIntegrationDescription() },
				d.systemIntegrationRows,
			)
		})
		ui.Show(func() bool { return d.settingsTab.Get() == settingsSectionUpdates }, func() {
			settingsPage(
				func() string { return locales.SettingsUpdates() },
				func() string { return locales.SettingsUpdatesDescription() },
				d.updatesRows,
			)
		})
		ui.Show(func() bool { return d.settingsTab.Get() == settingsSectionNetwork }, func() {
			settingsPage(
				func() string { return locales.SettingsNetwork() },
				func() string { return locales.SettingsNetworkDescription() },
				d.networkRows,
			)
		})
		ui.Show(func() bool { return d.settingsTab.Get() == settingsSectionAbout }, func() {
			settingsPage(
				func() string { return locales.SettingsAbout() },
				func() string { return locales.SettingsAboutDescription() },
				d.aboutRows,
			)
		})
	})
}

// settingsPage lays one section out in the right pane: a title with its short
// explanation fixed above, then the section's rows at one shared width in a
// scroll view that grows to the room the fixed-height body leaves and scrolls
// with a scrollbar when the rows outgrow it.
func settingsPage(title, description func() string, rows func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(space4)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(space1)).Children(func() {
			ui.Text(title).Style(settingsPageTitleStyle)
			ui.Text(description).Style(settingsPageDescriptionStyle)
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(rows)
		})
	})
}

// settingsSidebar is the dialog's left column: the Settings title over the
// section titles, which act as the navigation of the dialog. A platform with
// no default PDF application setting leaves its section out.
func (d *demo) settingsSidebar() {
	ui.Column().Style(
		s.Width(settingsSidebarWidth), s.NoShrink(true), s.Padding(space6, space3, space6, space3), s.Gap(space4),
	).Children(func() {
		ui.Text(locales.Settings).Style(
			s.FontSize(fontTitle), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true),
		)
		ui.RadioGroup(func() {
			d.settingsNavItem(settingsSectionPersonalization, iconSliders, func() string { return locales.SettingsPersonalization() })
			ui.Show(func() bool { return d.defaultPDF.Get() != defaultPDFUnsupported }, func() {
				d.settingsNavItem(settingsSectionSystemIntegration, iconMonitor, func() string { return locales.SettingsSystemIntegration() })
			})
			d.settingsNavItem(settingsSectionUpdates, iconRefreshCw, func() string { return locales.SettingsUpdates() })
			d.settingsNavItem(settingsSectionNetwork, iconGlobe, func() string { return locales.SettingsNetwork() })
			d.settingsNavItem(settingsSectionAbout, iconInfo, func() string { return locales.SettingsAbout() })
		}).Label(locales.Settings()).Style(s.Width(s.Fill), s.Gap(2))
	})
}

// settingsNavItem is one section title in the sidebar: a radio row with a
// small line icon, its label, a faint hover wash and a quiet selected surface.
func (d *demo) settingsNavItem(section int, icon iconName, label func() string) {
	ui.RadioBase(d.settingsTab, section).
		Label(label).
		Style(
			s.Width(s.Fill), s.Height(settingsNavHeight), s.Padding(0, space2),
			s.Radius(radiusControl), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(space2),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(settingsNavHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Opacity(0.8)),
			s.Checked(
				s.Background(settingsNavChecked),
				s.TextColor(s.Palette.Text),
				s.FontWeight(s.Medium),
			),
			designTransition,
		).
		Children(func() {
			iconElement(icon, iconAction)
			ui.Text(label).Style(s.FontSize(fontBody), s.SingleLine(true))
		})
}

// personalizationRows holds the choices that shape the app's appearance,
// language and session restore.
func (d *demo) personalizationRows() {
	settingsRows(
		func() {
			settingsRow(func() string { return locales.Language() }, nil, func() {
				// The select writes the choice into language: the follow choice
				// writes "", which turns to the system's languages again, and a
				// language writes its tag; SetLocale shows it at once and keeps
				// it for the next launches.
				ui.SelectNamed(d.language, languageChoices(), languageName).
					Label(locales.Language()).
					OnChange(func() { mygo.App.SetLocale(d.language.Peek()) }).
					Style(settingsSelectStyle)
			})
		},
		func() {
			settingsRow(func() string { return locales.Appearance() }, nil, func() {
				// Each segment names an app theme choice and writes its index into
				// appearance; setAppearance shows it at once and keeps it.
				settingsSegmented(d.appearance, locales.FollowSystem(), locales.Light(), locales.Dark()).
					Label(locales.Appearance()).
					OnChange(func() { d.setAppearance(d.appearance.Peek()) })
			})
		},
		func() {
			settingsRow(func() string { return locales.PdfFollowsAppColors() }, func() {
				ui.Text(func() string { return locales.PdfThemeDescription() }).Style(settingsNoteStyle)
			}, func() {
				// The switch writes the choice into pdfFollow; setPDFFollow applies
				// it at once: pages follow the app theme, or return to normal and
				// take their inversion from the toolbar. It stays independent of
				// the app theme row above.
				ui.Row().Style(s.Height(settingsControlHeight), s.Align(s.Center)).Children(func() {
					ui.Switch(d.pdfFollow, "").Label(locales.PdfFollowsAppColors()).
						OnChange(func() { d.setPDFFollow(d.pdfFollow.Peek()) })
				})
			})
		},
		func() {
			settingsRow(func() string { return locales.AccentColor() }, nil, d.accentRow)
		},
		func() {
			settingsRow(func() string { return locales.RestoreLastSession() }, func() {
				ui.Text(func() string { return locales.RestoreLastSessionDescription() }).Style(settingsNoteStyle)
			}, func() {
				// The switch writes the choice into sessionRestore;
				// setSessionRestore keeps it and, when turning it off, removes
				// the session already saved. restoreSession and saveSession
				// read the signal on launch and window close.
				ui.Row().Style(s.Height(settingsControlHeight), s.Align(s.Center)).Children(func() {
					ui.Switch(d.sessionRestore, "").Label(locales.RestoreLastSession()).
						OnChange(func() { d.setSessionRestore(d.sessionRestore.Peek()) })
				})
			})
		},
	)
}

// systemIntegrationRows hold the actions that tie the app to the system, each
// with its state shown beside its title.
func (d *demo) systemIntegrationRows() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		settingsRow(func() string { return locales.DefaultPDF() }, func() {
			settingsStatus(d.defaultPDFStatusText, d.defaultPDFStatusColor)
		}, func() {
			ui.Show(func() bool { return d.defaultPDF.Get() != defaultPDFIsDefault }, func() {
				ui.Button(locales.DefaultPDFSet()).Style(settingsButtonStyle).OnClick(d.chooseDefaultPDF)
			})
		})
		ui.Show(func() bool { return d.defaultPDFNote.Get() != "" }, func() {
			ui.Text(d.defaultPDFNote).Style(
				settingsNoteStyle, s.Padding(0, 0, space3, 0),
				s.TextColor(func() s.Color {
					if d.defaultPDFNoteErr.Get() {
						return s.Palette.Danger
					}
					return s.Palette.TextMuted
				}),
			)
		})
	})
}

// updatesRows hold the automatic update check and the action that checks at
// once, with the status of the last or running check under its title.
func (d *demo) updatesRows() {
	settingsRows(
		func() {
			settingsRow(func() string { return locales.UpdateCheck() }, nil, func() {
				// Each segment names a check strategy and writes its index into
				// updateCheck; setUpdateCheck keeps the choice and arms the
				// schedule the strategy asks for.
				settingsSegmented(d.updateCheck, locales.UpdateCheckStartup(), locales.UpdateCheckDaily()).
					Label(locales.UpdateCheck()).
					OnChange(func() { d.setUpdateCheck(d.updateCheck.Peek()) })
			})
		},
		func() {
			settingsRow(func() string { return locales.CheckForUpdates() }, func() {
				ui.Show(func() bool { return d.updateStatusText() != "" }, func() {
					settingsStatus(d.updateStatusText, d.updateStatusColor)
				})
			}, func() {
				ui.Button(locales.UpdateCheckNow()).Style(settingsButtonStyle).OnClick(d.checkUpdateNow)
			})
		},
	)
}

// networkRows hold the updater's proxy choice and, while it is manual, the
// address field with its hint or validation note.
func (d *demo) networkRows() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		settingsRow(func() string { return locales.UpdateProxy() }, nil, func() {
			// Each segment names a proxy choice and writes its index into
			// updateProxy; setUpdateProxy keeps it and hands the updater the
			// client the choice asks for at once.
			settingsSegmented(d.updateProxy, locales.UpdateProxySystem(), locales.UpdateProxyManual()).
				Label(locales.UpdateProxy()).
				OnChange(func() { d.setUpdateProxy(d.updateProxy.Peek()) })
		})
		// The address only matters for the manual choice, so the field is left
		// out entirely while the proxy follows the system.
		ui.Show(func() bool { return d.updateProxy.Get() == updateProxyManual }, func() {
			overlayDivider()
			settingsRow(func() string { return locales.UpdateProxyAddress() }, func() {
				ui.Text(d.proxyNoteText).Style(settingsNoteStyle, s.TextColor(d.proxyNoteColor))
			}, func() {
				// The input writes the typed text into updateProxyURL;
				// setUpdateProxyURL checks it is a proxy address, applies the
				// ones that parse and shows the note beside the title while one
				// does not. Its width keeps an IP address and a port, as
				// http://255.255.255.255:65535, on one line.
				ui.TextInput(d.updateProxyURL).
					Placeholder("http://host:port").
					Label(locales.UpdateProxyAddress()).
					OnChange(func() { d.setUpdateProxyURL() }).
					Style(settingsInputStyle)
			})
		})
	})
}

// aboutRows show the version the app runs and the GitHub address of the
// project, which opens in the browser.
func (d *demo) aboutRows() {
	settingsRows(
		func() {
			settingsRow(func() string { return locales.AboutVersion() }, nil, func() {
				ui.Text(aboutVersionText).Style(s.FontSize(fontBody), s.TextColor(s.Palette.Text))
			})
		},
		func() {
			settingsRow(func() string { return locales.AboutGitHub() }, nil, func() {
				ui.Link(projectURL, projectURL).Style(s.FontSize(fontBody))
			})
		},
	)
}

// aboutVersionText is the version the app runs with a V prefix, or a dash
// while the platform reports none.
func aboutVersionText() string {
	if version := currentVersion(); version != "" {
		return "V" + version
	}
	return "—"
}

// settingsFooter holds the Done button at the right. Done only closes the
// dialog because each setting is already applied and kept as it changes.
func (d *demo) settingsFooter() {
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsFooterHeight), s.NoShrink(true), s.Padding(space4, space6), s.Justify(s.End), s.Gap(space3)).Children(func() {
		ui.PrimaryButton(locales.Done()).Style(settingsButtonStyle).OnClick(func() { d.settings.Set(false) })
	})
}

// settingsRows stacks setting rows in one column with a low-contrast rule
// between neighbours.
func settingsRows(rows ...func()) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for i, row := range rows {
			if i > 0 {
				overlayDivider()
			}
			row()
		}
	})
}

// settingsRow lays one setting out: its title and optional note on the left,
// taking the room the control does not, and the control on the right. Both
// sides stay centered as a whole, including a row whose note makes the left
// block taller than its control.
func settingsRow(title func() string, note func(), control func()) {
	// Rows keep their natural height when their section scrolls; shrinking
	// them would squeeze multi-line notes instead of scrolling to them.
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.MinHeight(settingsControlHeight),
		s.Padding(settingsRowPadding, 0), s.Align(s.Center), s.Gap(space4),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(settingsRowTitleStyle)
			if note != nil {
				note()
			}
		})
		if control != nil {
			control()
		}
	})
}

// settingsSegmented makes a segmented control in the dialog's shared look:
// the same height, track and selected segment as every other segmented row.
func settingsSegmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	seg := ui.Segmented(selected, labels...)
	seg.Style(settingsSegmentedStyle)
	for i := range labels {
		seg.Choice(i).Style(settingsSegmentItemStyle)
	}
	return seg
}

// settingsStatus lays a status indicator out: a small tone dot before the
// status text, as under the default PDF and update rows.
func settingsStatus(text func() string, color func() s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
		ui.Box().Style(
			s.Width(settingsStatusDot), s.Height(settingsStatusDot), s.Radius(settingsStatusDot/2),
			s.NoShrink(true), s.Background(color),
		)
		ui.Text(text).Style(settingsNoteStyle, s.SingleLine(true))
	})
}

// defaultPDFStatusText and defaultPDFStatusColor describe whether GoGoPDF
// opens PDF files, shown beside the default PDF row's title.
func (d *demo) defaultPDFStatusText() string {
	if d.defaultPDF.Get() == defaultPDFIsDefault {
		return locales.DefaultPDFIsDefault()
	}
	return locales.DefaultPDFIsNotDefault()
}

func (d *demo) defaultPDFStatusColor() s.Color {
	if d.defaultPDF.Get() == defaultPDFIsDefault {
		return s.Palette.Success
	}
	return s.Palette.TextMuted
}

// updateStatus reports what the update row says about the last or running
// check and the colour of its indicator dot. It stays empty until a check has
// run in this session, so the row shows no status line at rest.
func (d *demo) updateStatus() (string, s.Color) {
	if d.updateChecking.Get() {
		return locales.UpdateChecking(), s.Palette.Accent
	}
	if version := d.updateLatest.Get(); version != "" {
		return locales.UpdateAvailable(version), s.Palette.Accent
	}
	note := d.updateNote.Get()
	switch note {
	case "":
		return "", s.Palette.TextMuted
	case locales.UpdateCheckFailed():
		return note, s.Palette.Danger
	default:
		return note, s.Palette.Success
	}
}

func (d *demo) updateStatusText() string {
	text, _ := d.updateStatus()
	return text
}

func (d *demo) updateStatusColor() s.Color {
	_, color := d.updateStatus()
	return color
}

// proxyNoteText and proxyNoteColor show the validation note while the typed
// proxy address is wrong, and the accepted formats otherwise.
func (d *demo) proxyNoteText() string {
	if note := d.updateProxyErr.Get(); note != "" {
		return note
	}
	return locales.UpdateProxyHint()
}

func (d *demo) proxyNoteColor() s.Color {
	if d.updateProxyErr.Get() != "" {
		return s.Palette.Danger
	}
	return s.Palette.TextMuted
}

// The accent swatches are round targets with a dot of the preset colour in
// the middle: 32 pixels for the hit area, 20 for the dot.
const (
	accentSwatchSize float32 = 32
	accentSwatchDot  float32 = 20
)

// accentRow lays the accent presets out as a row of colour swatches in one
// radio group. Choosing a swatch writes its index into accent; the view
// rebuilds the themes from that preset and keeps the choice.
func (d *demo) accentRow() {
	ui.RadioGroup(func() {
		for i := range accentPresets {
			d.accentSwatch(i)
		}
	}).
		Label(locales.AccentColor()).
		Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(space1))
}

// accentSwatch is one accent preset as a radio button: its colour dot at
// rest, a hover wash, and an accent ring around the dot while chosen. Its
// label names the colour for assistive technology and its tooltip shows the
// name on hover.
func (d *demo) accentSwatch(choice int) {
	preset := accentAt(choice)
	label := func() string { return accentName(preset) }
	ui.RadioBase(d.accent, choice).
		Label(label).Tooltip(label).
		Style(
			s.Width(accentSwatchSize), s.Height(accentSwatchSize), s.Padding(0),
			s.Radius(accentSwatchSize/2), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.BorderWidth(2), s.BorderColor(s.Transparent),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Opacity(0.75)),
			s.Checked(s.BorderColor(s.Palette.Accent)),
			designTransition,
		).
		Children(func() {
			ui.Box().
				Style(s.Width(accentSwatchDot), s.Height(accentSwatchDot), s.Radius(accentSwatchDot/2),
					s.Background(preset.color)).
				AccessHidden(true)
		})
}

// chooseDefaultPDF asks the system to make GoGoPDF the default PDF app and
// records what the request did: the platform either changes the setting, or
// opens the page where the user chooses it.
func (d *demo) chooseDefaultPDF() {
	if err := requestDefaultPDF(); err != nil {
		d.defaultPDFNoteErr.Set(true)
		d.defaultPDFNote.Set(locales.DefaultPDFFailed())
		return
	}
	d.defaultPDFNoteErr.Set(false)
	d.defaultPDF.Set(checkDefaultPDF())
	if d.defaultPDF.Peek() == defaultPDFIsDefault {
		d.defaultPDFNote.Set("")
		return
	}
	d.defaultPDFNote.Set(locales.DefaultPDFChooseInSettings())
}
