package main

import (
	"github.com/RungePei/GoGoPDF/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// panelKind is the content panel shown beside the icon rail. One panel shows
// at a time, and a second click on its icon hides it again.
//
// The session saves the value, so a new panel is appended at the end.
type panelKind uint8

const (
	panelNone panelKind = iota
	panelExplorer
	panelFind
	panelOutline
	panelThumbnails
	panelRecent
	panelAnnotations
)

const (
	// railWidth is the icon rail's width, padding included.
	railWidth = 68
	// panelTitleHeight is the height of a panel's title row.
	panelTitleHeight = 40
	// defaultPanelWidth is the width a panel opens at, and returns to when the
	// divider is double clicked.
	defaultPanelWidth = 300
	// panelMinWidth and panelMaxWidth bound the panel, so that it never takes
	// the reading area away.
	panelMinWidth = 240
	panelMaxWidth = 420
)

// setPanel opens kind, or hides the panel when it is already open. Switching
// panels retires the thumbnail list, whose element belongs to the panel that
// goes.
func (d *demo) setPanel(kind panelKind) {
	d.resetThumbnails()
	if d.panel.Peek() == kind {
		d.panel.Set(panelNone)
		return
	}
	d.panel.Set(kind)
	switch kind {
	case panelExplorer:
		d.loadOpenedFolders()
	case panelFind:
		if d.needsFind() {
			d.runFind()
		}
	case panelOutline:
		d.requestOutline()
	}
}

// rail is the fixed icon column at the window's left edge.
func (d *demo) rail() {
	ui.Column().
		Style(s.Width(railWidth), s.Height(s.Fill), s.Padding(space2, 0), s.Align(s.Center), s.Gap(space1),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).
		Hidden(d.sidebarHidden).
		Material(railGlass).
		Label(locales.NavigationBar()).
		Children(func() {
			d.railButton(panelExplorer, locales.Files(), iconFolder)
			d.railButton(panelRecent, locales.RecentFiles(), iconHistory)
			d.railButton(panelFind, locales.FindResults(), iconSearch)
			d.railButton(panelOutline, locales.DocumentOutline(), iconListTree)
			d.railButton(panelThumbnails, locales.PageThumbnails(), iconLayoutGrid)
			d.railButton(panelAnnotations, locales.Annotations(), iconAnnotations)
		})
}

// railButton is one icon of the rail, drawn pressed while its panel is open.
func (d *demo) railButton(kind panelKind, label string, name iconName) {
	active := func() bool { return d.panel.Get() == kind }
	ui.ButtonBase().
		Style(
			s.Width(44), s.Height(44), s.Padding(0), s.Radius(radiusItem), designTransition,
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.TextColor(s.Palette.Text)),
			s.When(active, s.TextColor(s.Palette.Accent)),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.When(active, s.Background(s.Palette.SurfacePressed)),
		).
		Label(label).Tooltip(label).Expanded(active).
		OnClick(func() { d.setPanel(kind) }).
		Children(func() { iconElement(name, iconNav) })
}

// panelView makes the open panel's content. DynamicOn keys on the panel so the
// content, and the lists in it, are made once per panel rather than on every
// state the panels read.
func (d *demo) panelView() {
	ui.DynamicOn(func() panelKind { return d.panel.Get() }, func(kind panelKind) {
		switch kind {
		case panelExplorer:
			d.explorerPanel()
		case panelRecent:
			d.recentPanel()
		case panelFind:
			d.findPanel()
		case panelOutline:
			d.outlinePanel()
		case panelThumbnails:
			d.thumbnailsPanel()
		case panelAnnotations:
			d.annotationsPanel()
		}
	})
}

// findPanel is the Find panel: a field for the query and its match options,
// above a line of progress and every match of the displayed document with the
// text around it.
func (d *demo) findPanel() {
	d.panelFrame(locales.Find(), nil, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6), s.Gap(6)).Children(func() {
			disabled := func() bool {
				st := d.sidebarState().Get()
				return st.PageCount == 0 || st.Loading
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				d.findField = ui.SearchField(d.findQuery).
					Placeholder(locales.FindInDocument()).
					OnSubmit(d.runFind).
					OnChange(d.findQueryChanged)
				d.findField.Label(locales.FindText()).Style(s.Grow(1), s.MinWidth(0)).
					AutoFocus().
					Disabled(disabled)
				ui.Toggle(d.matchCase, "Aa").
					Label(locales.MatchCase()).Tooltip(locales.MatchCase()).
					Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0), s.FontSize(11)).
					Disabled(disabled).
					OnChange(d.findOptionsChanged)
				ui.Toggle(d.matchRegex, ".*").
					Label(locales.UseRegularExpression()).Tooltip(locales.UseRegularExpression()).
					Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0), s.FontSize(11)).
					Disabled(disabled).
					OnChange(d.findOptionsChanged)
			})
			d.findStatusView()
			d.findResultsView()
		})
	})
}

// explorerPanel is the Files panel: every item opened in the session, in the
// order opened, with the displayed document marked. A folder shows its tree of
// folders and PDF files, and a PDF opened on its own is a top-level row. Every
// tab shares the panel.
func (d *demo) explorerPanel() {
	d.panelFrame(locales.Files(), func() {
		iconButton(locales.OpenFolderOrPDF(), iconFolderOpen).PopoverMenuButton(d.explorerMenu)
	}, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6)).Children(func() {
			ui.Show(func() bool { return len(d.openedItems.Get()) == 0 }, func() {
				ui.Text(locales.NoOpenedItems()).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted))
			}, func() {
				ui.List(d.explorerRows, func(row folderRow) string { return row.key }, func(row folderRow, listRow ui.ListRow) {
					d.folderRow(row, listRow)
				}).Reorder(d.reorderExplorer).Style(s.Grow(1))
			})
		})
	})
}

// newExplorerRows makes the memo of the Files panel's rows: the folders and
// PDFs opened in the session, in the order opened. Every tab shares the panel.
func (d *demo) newExplorerRows() {
	d.explorerRows = ui.NewMemoFunc(func() []folderRow {
		return d.buildExplorerRows(d.folders.Get(), d.openedItems.Get())
	}, nil)
}

// explorerMenu is the Files panel's action menu: a folder to explore, or a
// PDF file to show in the viewer.
func (d *demo) explorerMenu(menu *ui.Menu) {
	menu.Item(locales.OpenFolderMenu()).OnClick(d.chooseFolder)
	menu.Item(locales.OpenPDFMenu()).OnClick(d.choosePDF)
}

// folderRow draws one row of the Files panel: a folder that expands or folds,
// an error of a folder that could not be read, or a PDF file that opens in
// the viewer.
func (d *demo) folderRow(row folderRow, listRow ui.ListRow) {
	// Only an opened item's root row can be dragged: the rows of its tree
	// belong to the folder and must stay under it.
	if !row.root {
		listRow.Element().DragFrom(nil)
	}
	if row.err != "" {
		ui.Text(row.err).Style(s.Padding(8), s.TextColor(s.Palette.Danger), s.FontSize(12))
		return
	}
	toggle := func() {
		if d.folderExpanded.Has(row.path) {
			d.folderExpanded.Delete(row.path)
			return
		}
		d.folderExpanded.Add(row.path)
		d.loadFolder(row.path)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(space1), s.PaddingStart(float32(min(row.depth, 5))*space3)).Children(func() {
		if row.isDir {
			isOpen := func() bool { return d.folderExpanded.Has(row.path) }
			label := func() string {
				if isOpen() {
					return locales.Collapse(row.name)
				}
				return locales.Expand(row.name)
			}
			ui.ButtonBase().Style(s.Width(controlSize), s.Height(controlSize)).
				Label(label).Tooltip(label).Expanded(isOpen).
				OnClick(toggle).
				Children(func() {
					ui.Show(isOpen, func() { iconElement(iconChevronDown, iconAction) }, func() { iconElement(iconChevronRight, iconAction) })
				})
			ui.ButtonBase().Style(rowButtonStyle(func() bool { return false })...).
				Label(row.name).Tooltip(row.name).
				OnClick(toggle).
				ContextMenu(func(m *ui.Menu) { d.folderMenu(m, row, toggle) }).
				Children(func() {
					iconElement(iconFolder, iconAction)
					ui.Text(row.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.PaddingStart(6))
				})
			return
		}
		source := docFilesTree
		if row.topLevel {
			source = docFilesTop
		}
		d.documentButton(row.name, row.path, source, -1)
	})
}

// folderMenu is the menu of a folder row: expanding or folding it, closing or
// moving the opened item it roots, and showing it in the file manager.
func (d *demo) folderMenu(m *ui.Menu, row folderRow, toggle func()) {
	expanded := d.folderExpanded.PeekHas(row.path)
	addMenu(m,
		[]menuAction{{
			label: func() string {
				if expanded {
					return locales.Collapse(row.name)
				}
				return locales.Expand(row.name)
			}(),
			icon: func() iconName {
				if expanded {
					return iconChevronUp
				}
				return iconChevronDown
			}(),
			run: toggle,
		}},
		d.itemOrderActions(row.root, row.path),
		[]menuAction{d.showInFolderAction(row.path)},
	)
}

// itemOrderActions are the menu items closing and moving one top-level item
// of the Files panel. A row inside a folder tree has none of them.
func (d *demo) itemOrderActions(root bool, path string) []menuAction {
	if !root {
		return nil
	}
	i := d.openedItemIndex(path)
	last := len(d.openedItems.Peek()) - 1
	return []menuAction{
		{label: locales.Close(), icon: iconX, run: func() { d.closeOpenedItem(path) }, danger: true},
		{label: locales.MoveUp(), icon: iconArrowUp, disabled: i <= 0, run: func() { d.moveOpenedItem(i, i-1) }},
		{label: locales.MoveDown(), icon: iconArrowDown, disabled: i < 0 || i >= last, run: func() { d.moveOpenedItem(i, i+2) }},
	}
}

// rowButtonStyle is the shared look of the sidebar's list rows: folder
// toggles and PDF document buttons. current marks the selected row.
func rowButtonStyle(current func() bool) []s.Attr {
	return []s.Attr{
		s.Grow(1), s.MinWidth(0), s.Height(controlSize), s.PaddingX(6), s.Justify(s.Start),
		s.Radius(radiusItem),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.When(current, s.Background(s.Palette.SurfacePressed)),
		designTransition,
	}
}

// documentSource is which sidebar list a PDF row belongs to. The Files panel's
// menu owns the password actions and its own list's order; the Recent files
// panel's menu only takes rows out of that list.
type documentSource uint8

const (
	docRecent documentSource = iota
	docFilesTop
	docFilesTree
)

// documentButton is a PDF row of the sidebar's lists: the Recent files panel
// and the Files panel, both its folder trees and its top-level PDF rows.
// Choosing a document a tab already holds shows that tab; choosing any other
// document opens it. A PDF opened on its own also lists it in the Files panel,
// while a PDF inside a folder tree is already listed there. A row is marked
// while its PDF is the document the sidebar follows. After its tab closes, the
// file stays listed without being marked, and choosing it opens a new tab.
// index is the row's place in the Recent files list, or -1 elsewhere.
func (d *demo) documentButton(name, path string, source documentSource, index int) ui.Element {
	current := func() bool {
		shown, ok := d.sidebarDocumentPath()
		return ok && shown == path
	}
	standalone := source != docFilesTree
	return ui.ButtonBase().Style(rowButtonStyle(current)...).
		Label(name).Tooltip(name).
		OnClick(func() { d.openListedDocument(path, standalone) }).
		ContextMenu(func(m *ui.Menu) { d.documentMenu(m, path, source, index) }).
		Children(func() {
			iconElement(iconFileText, iconAction).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(name).Style(
				s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontBody),
				s.FontWeight(func() s.Weight {
					if current() {
						return s.Semibold
					}
					return s.Regular
				}),
			)
		})
}

// openListedDocument is the click of a PDF row in either sidebar list.
func (d *demo) openListedDocument(path string, standalone bool) {
	if d.pathIndex(path) >= 0 {
		d.openPath(path, "")
		return
	}
	if standalone {
		d.openDocument(path)
		return
	}
	d.openTreeDocument(path)
}

// documentMenu is the menu of a PDF row. Only the Files panel checks the
// credential store and offers to forget a saved password, so the Recent files
// panel never shows that entry; its own action removes the row instead.
func (d *demo) documentMenu(m *ui.Menu, path string, source documentSource, index int) {
	if source != docRecent {
		d.checkSavedPassword(path)
	}
	open := []menuAction{
		{label: locales.OpenDocument(), icon: iconFileText, run: func() { d.openListedDocument(path, source != docFilesTree) }},
		d.showInFolderAction(path),
	}
	var list []menuAction
	switch source {
	case docRecent:
		list = append(list, menuAction{
			label: locales.RemoveFromRecent(), icon: iconTrash2, danger: true,
			run: func() { d.removeRecentAt(index) },
		})
	case docFilesTop, docFilesTree:
		if i := d.pathIndex(path); i >= 0 {
			id := d.tabs.Peek()[i].id
			list = append(list, menuAction{label: locales.CloseTab(), icon: iconX, run: func() { d.closeTabID(id) }})
		}
		list = append(list, d.itemOrderActions(source == docFilesTop, path)...)
	}
	security := []menuAction{
		{label: locales.RemovePasswordMenu(), icon: iconKeyRound,
			disabled: d.removeBusy.Peek(), run: func() { d.askRemovePassword(path) }},
	}
	if source != docRecent && d.savedPasswords.Has(path) {
		security = append(security, menuAction{
			label: locales.ForgetPassword(), icon: iconKeyRound,
			run: func() { d.forgetSavedPassword(path) },
		})
	}
	addMenu(m, open, list, security)
}

// outlinePanel is the document outline: the bookmarks of the displayed
// document, as a tree, with the section at the reading position marked.
func (d *demo) outlinePanel() {
	d.panelFrame(locales.Outline(), nil, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				switch {
				case d.outlineLoading.Get():
					ui.Text(locales.ReadingOutline()).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted))
				case d.outline.Get().Err != nil:
					ui.Text(func() string {
						if err := d.outline.Get().Err; err != nil {
							return err.Error()
						}
						return ""
					}).Style(s.Padding(8), s.TextColor(s.Palette.Danger), s.FontSize(12))
				case len(d.outline.Get().Entries) == 0:
					ui.Text(locales.NoOutline()).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted))
				default:
					ui.Show(func() bool { return d.outline.Get().Truncated }, func() {
						ui.Text(locales.OutlineIncomplete()).Style(s.PaddingX(8), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
					})
					ui.List(d.outlineRows, func(row outlineRow) string { return row.key }, func(row outlineRow, _ ui.ListRow) {
						d.outlineRow(row)
					}).Style(s.Grow(1))
				}
			})
		})
	})
}

// panelFrame is a panel's frame: a title row with an optional action, above
// the body the caller fills.
func (d *demo) panelFrame(title string, action func(), body func()) {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).
		Material(railGlass).
		Label(title).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(panelTitleHeight), s.PaddingX(chromeInset), s.Align(s.Center), s.Gap(4)).
				ContextMenu(func(m *ui.Menu) {
					addMenu(m, []menuAction{{
						label: locales.HideSidebar(), icon: iconPanelLeft, run: d.toggleSidebar,
					}})
				}).
				Children(func() {
					ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontTitle), s.FontWeight(s.Semibold))
					if action != nil {
						action()
					}
				})
			ui.Divider()
			body()
		})
}

// iconButton is a small icon-only button, as a panel's title action. It keeps
// the 32-pixel minimum hit area.
func iconButton(label string, name iconName) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).
		Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0), designTransition,
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.TextColor(s.Palette.Text)),
			s.Pressed(s.Opacity(0.75))).
		Children(func() { iconElement(name, iconAction) })
}
