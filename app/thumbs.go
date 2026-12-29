package main

import (
	"maps"
	"slices"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// thumbWidth is the width of a page preview in DIPs, before the display scale
// multiplies it: as wide as a panel allows, small enough to render many.
const thumbWidth = 148

// thumbSet holds the page previews of the displayed document, by one-based
// page number. The panel follows the set, so a new preview replaces it rather
// than changing it where it is held.
type thumbSet map[int]*ui.Bitmap

// resetThumbnails retires the previews and the list that showed them, so the
// panel starts from the pages of the document it opens for. The list belongs
// to the panel that goes: the element it was made in is about to be replaced.
// The hidden pages belong to the document, so switching panels keeps them.
func (d *demo) resetThumbnails() {
	d.thumbs.Set(nil)
	d.thumbList = nil
	d.thumbPages = nil
	d.thumbBusy = false
	d.thumbTried = nil
	d.thumbScrolled = false
}

// applyHiddenPages hands the hidden pages to the viewer the sidebar follows,
// so the reading area leaves out the same pages as the thumbnails panel. The
// viewer keeps its own set, which survives a click on another pane.
func (d *demo) applyHiddenPages() {
	if v := d.sidebarViewer(); v != nil {
		pages := d.hiddenThumbs.PeekKeys()
		slices.Sort(pages)
		v.SetHiddenPages(pages)
	}
}

// thumbnailsPanel is the page preview panel: every page of the displayed
// document, with its number. Its title action lists the hidden pages.
func (d *demo) thumbnailsPanel() {
	d.panelFrame(locales.Thumbnails(), func() {
		iconButton(locales.HiddenPages(), iconEye).PopoverMenuButton(d.hiddenThumbMenu)
	}, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6)).Children(func() {
			ui.Show(func() bool { return d.sidebarState().Get().PageCount > 0 }, d.thumbnailList, func() {
				ui.Text(locales.NoPages()).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

// hiddenThumbMenu is the title action's menu: each hidden page brings its
// preview back, or every one of them at once.
func (d *demo) hiddenThumbMenu(m *ui.Menu) {
	pages := d.hiddenThumbs.Keys()
	slices.Sort(pages)
	if len(pages) == 0 {
		addMenu(m, []menuAction{{label: locales.NoHiddenPages(), disabled: true, run: func() {}}})
		return
	}
	var entries []menuAction
	for _, page := range pages {
		entries = append(entries, menuAction{
			label: locales.Page(page), icon: iconEye,
			run: func() {
				d.hiddenThumbs.Delete(page)
				d.applyHiddenPages()
			},
		})
	}
	addMenu(m, entries, []menuAction{{
		label: locales.UnhideAllPages(), icon: iconEye, run: d.unhideAllPages,
	}})
}

// unhideAllPages shows every page's preview and its reading view again.
func (d *demo) unhideAllPages() {
	d.hiddenThumbs.Clear()
	d.applyHiddenPages()
}

// thumbnailList lists the pages that are not hidden, renders the previews the
// panel shows a page at a time, and keeps the current page in view.
func (d *demo) thumbnailList() {
	d.thumbPages = ui.NewMemoFunc(func() []int {
		hidden := d.hiddenThumbs.Keys()
		count := d.sidebarState().Get().PageCount
		list := make([]int, 0, count)
		for page := 1; page <= count; page++ {
			if !slices.Contains(hidden, page) {
				list = append(list, page)
			}
		}
		return list
	}, nil)
	d.thumbList = ui.List(d.thumbPages, func(page int) int { return page }, func(page int, _ ui.ListRow) {
		d.thumbnailRow(page)
	}).Style(s.Grow(1))
	ui.AfterFrame(d.afterThumbnailFrame)
	ui.Watch(func() int { return d.sidebarState().Get().Page }, func(page, prev int) {
		if page != prev && page > 0 && d.thumbScrolled && d.thumbList != nil && d.thumbList.Valid() {
			if i := slices.Index(d.thumbPages.Peek(), page); i >= 0 {
				d.thumbList.ScrollTo(i, s.Center)
			}
		}
	})
}

// afterThumbnailFrame shows the current page when the panel opens, then keeps
// the previews of the pages in view rendered, one render at a time.
func (d *demo) afterThumbnailFrame() {
	list := d.thumbList
	if list == nil || !list.Valid() || d.thumbPages == nil {
		return
	}
	first, last := list.Visible()
	if last <= first {
		return
	}
	pages := d.thumbPages.Peek()
	if !d.thumbScrolled {
		if page := d.sidebarState().Peek().Page; page > 0 {
			if i := slices.Index(pages, page); i >= 0 {
				list.ScrollTo(i, s.Center)
			}
		}
		d.thumbScrolled = true
		return
	}
	if d.thumbBusy {
		return
	}
	previews := d.thumbs.Peek()
	for i := first; i < last && i < len(pages); i++ {
		if page := pages[i]; previews[page] == nil && !d.thumbTried[page] {
			d.requestThumbnail(page)
			return
		}
	}
}

// requestThumbnail renders one page preview and keeps it once it lands. A page
// is asked for once: a preview that failed stays out until the panel reopens.
func (d *demo) requestThumbnail(page int) {
	if d.thumbBusy || d.thumbTried[page] {
		return
	}
	pane := d.sidebarPane.Peek()
	id := d.sidebarViewer().ReadThumbnail(d.ctx, page, thumbWidth, func(result pdf.ThumbnailResult) {
		if d.sidebarPane.Peek() != pane || result.DisplayedGeneration != d.sidebarState().Peek().DisplayedGeneration {
			return
		}
		d.thumbBusy = false
		if result.Bitmap == nil {
			return
		}
		previews := maps.Clone(d.thumbs.Peek())
		if previews == nil {
			previews = make(thumbSet)
		}
		previews[result.Page] = result.Bitmap
		d.thumbs.Set(previews)
	})
	if id == 0 {
		return
	}
	if d.thumbTried == nil {
		d.thumbTried = make(map[int]bool)
	}
	d.thumbTried[page] = true
	d.thumbBusy = true
}

// thumbnailRow is one page's preview, marked while the reader shows the page.
// Its menu hides the preview or jumps to the page, and brings hidden pages
// back when it holds any.
func (d *demo) thumbnailRow(page int) {
	c := ui.Current()
	current := func() bool { return d.sidebarState().Get().Page == page }
	ui.ButtonBase().
		Style(
			s.Direction(s.Vertical), s.Width(s.Fill), s.Padding(8), s.Gap(4),
			s.Radius(radiusItem), designTransition,
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.When(current, s.Background(s.Palette.SurfacePressed)),
		).
		Label(locales.Page(page)).
		OnClick(func() { d.sidebarViewer().GoToPage(page) }).
		ContextMenu(func(m *ui.Menu) {
			var restore menuAction
			if d.hiddenThumbs.PeekLen() > 0 {
				restore = menuAction{label: locales.UnhideAllPages(), icon: iconEye, run: d.unhideAllPages}
			}
			addMenu(m,
				[]menuAction{
					{label: locales.GoToPage(), icon: iconChevronRight, run: func() { d.sidebarViewer().GoToPage(page) }},
					{label: locales.HidePage(), icon: iconEyeOff, danger: true, run: func() {
						d.hiddenThumbs.Add(page)
						d.applyHiddenPages()
					}},
				},
				[]menuAction{restore},
			)
		}).
		Children(func() {
			ui.Image(func() ui.ImageSource { return d.thumbs.Get()[page] }).
				Fit(ui.Contain).
				Style(s.Width(s.Fill), s.MinHeight(thumbWidth/2), s.Radius(func() float32 { return c.Theme().Radius }))
			ui.Textf("%d", page).Style(s.FontSize(12), s.TextColor(func() s.Color {
				if current() {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			}))
		})
}
