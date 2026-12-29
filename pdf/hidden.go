package pdf

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// hiddenPage reports whether the zero-based page index is hidden.
func (v *Viewer) hiddenPage(page int) bool {
	return v.hidden[page]
}

// hiddenSlice is the hidden set as a slice indexed by real page index. A nil
// slice means no page is hidden, which keeps the ordinary layout path.
func (v *Viewer) hiddenSlice() []bool {
	if len(v.hidden) == 0 {
		return nil
	}
	hidden := make([]bool, len(v.pages))
	for page := range v.hidden {
		if page >= 0 && page < len(hidden) {
			hidden[page] = true
		}
	}
	return hidden
}

// encodeHidden makes the hidden set comparable, so a loadViewport can carry
// it and the worker can detect a viewport change while a load is queued.
func encodeHidden(hidden map[int]bool, count int) string {
	if len(hidden) == 0 {
		return ""
	}
	pages := make([]int, 0, len(hidden))
	for page := range hidden {
		if page >= 0 && page < count {
			pages = append(pages, page)
		}
	}
	slices.Sort(pages)
	var b strings.Builder
	for i, page := range pages {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(page))
	}
	return b.String()
}

func decodeHidden(encoded string, count int) []bool {
	if encoded == "" {
		return nil
	}
	hidden := make([]bool, count)
	for _, part := range strings.Split(encoded, ",") {
		page, err := strconv.Atoi(part)
		if err == nil && page >= 0 && page < count {
			hidden[page] = true
		}
	}
	return hidden
}

// sameHidden reports whether hidden names exactly the pages of next.
func sameHidden(hidden map[int]bool, next []int, count int) bool {
	if len(hidden) != len(next) {
		return false
	}
	want := make(map[int]bool, len(next))
	for _, page := range next {
		if page >= 1 && page <= count {
			want[page-1] = true
		}
	}
	return maps.Equal(hidden, want)
}

// SetHiddenPages takes the one-based pages out of the reading view. The
// document, its page count and the page numbers that remain do not change: a
// hidden page takes no space in the layout, is not rendered and cannot be
// navigated to, while its index still refers to the same PDF page. An empty
// list shows every page again. Call it on the window's UI thread; a set that
// is already displayed does nothing.
func (v *Viewer) SetHiddenPages(pages []int) {
	if v.closed || sameHidden(v.hidden, pages, len(v.pages)) {
		return
	}
	hidden := make(map[int]bool, len(pages))
	for _, page := range pages {
		if page >= 1 && page <= len(v.pages) {
			hidden[page-1] = true
		}
	}
	if len(hidden) == 0 {
		hidden = nil
	}
	anchor := v.anchor()
	v.hidden = hidden
	v.layout = v.fitted(v.layout.Geometry)
	v.setScroll(
		min(v.scrollX, max(0, v.layout.Width-v.width)),
		max(0, min(v.layout.Offset(anchor), v.layout.Height-v.height)),
	)
	v.navigation = pageNavigation{}
	v.stopZoomGesture()
	v.stopScrollGesture()
	v.forgetHiddenWork()
	v.redraw()
}

// nearestShown returns the real index of the shown page closest to page, or
// -1 when every page is hidden. A tie prefers the earlier page, like the
// current-page calculation does.
func (v *Viewer) nearestShown(page int) int {
	count := len(v.pages)
	if page < 0 || page >= count {
		return -1
	}
	for d := 0; d < count; d++ {
		if before := page - d; before >= 0 && !v.hiddenPage(before) {
			return before
		}
		if after := page + d; after < count && !v.hiddenPage(after) {
			return after
		}
	}
	return -1
}

// GoToShownPage selects the one-based page, or the nearest shown page when the
// requested one is hidden. Page numbers keep referring to the real PDF pages,
// so a hidden page cannot be selected; navigation lands on its neighbour.
// It returns false only for an invalid page or a document with no shown page.
func (v *Viewer) GoToShownPage(page int) bool {
	if v == nil || page < 1 || page > len(v.pages) {
		return false
	}
	nearest := v.nearestShown(page - 1)
	return nearest >= 0 && v.GoToPage(nearest+1)
}

// HasPreviousPage reports whether a shown page precedes the current one.
func (v *Viewer) HasPreviousPage() bool {
	if v == nil {
		return false
	}
	for page := v.currentPage() - 1; page >= 0; page-- {
		if !v.hiddenPage(page) {
			return true
		}
	}
	return false
}

// GoToPreviousPage selects the nearest shown page before the current one.
func (v *Viewer) GoToPreviousPage() bool {
	if v == nil {
		return false
	}
	for page := v.currentPage() - 1; page >= 0; page-- {
		if !v.hiddenPage(page) {
			return v.GoToPage(page + 1)
		}
	}
	return false
}

// HasNextPage reports whether a shown page follows the current one.
func (v *Viewer) HasNextPage() bool {
	if v == nil {
		return false
	}
	for page := v.currentPage() + 1; page < len(v.pages); page++ {
		if !v.hiddenPage(page) {
			return true
		}
	}
	return false
}

// GoToNextPage selects the nearest shown page after the current one.
func (v *Viewer) GoToNextPage() bool {
	if v == nil {
		return false
	}
	for page := v.currentPage() + 1; page < len(v.pages); page++ {
		if !v.hiddenPage(page) {
			return v.GoToPage(page + 1)
		}
	}
	return false
}

// HiddenPages returns the one-based hidden pages in order.
func (v *Viewer) HiddenPages() []int {
	pages := make([]int, 0, len(v.hidden))
	for page := range v.hidden {
		pages = append(pages, page+1)
	}
	slices.Sort(pages)
	return pages
}

// forgetHiddenWork drops the queued and cached work of the hidden pages, so
// they cannot be painted again before the next placement.
func (v *Viewer) forgetHiddenWork() {
	v.setRasterDemand(nil, -1, 0, nil)
	v.clearTiles()
	for page := range v.hidden {
		v.removePage(page)
		delete(v.metadata, page)
		delete(v.previews, page)
		delete(v.dimensionErrors, page)
	}
	if v.pageNodes != nil {
		for key, node := range v.pageNodes {
			if v.hiddenPage(key.page) {
				node.el.Remove()
				delete(v.pageNodes, key)
			}
		}
	}
	v.tileRev++
}
