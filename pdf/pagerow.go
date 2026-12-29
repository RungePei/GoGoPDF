package pdf

// MaxPagesPerRow is the largest number of pages shown side by side in one row.
const MaxPagesPerRow = 3

// pageColumns is the effective page view width. A zero value has the same
// meaning as the default, one page per row.
func (v *Viewer) pageColumns() int {
	return max(1, v.pagesPerRow)
}

// SetPagesPerRow sets how many pages are shown side by side in one row: 1
// (the default), 2 or 3. Other values are ignored. The change keeps the reading
// position: the page in the viewport center stays in the center, and an
// explicitly selected page stays selected. It is part of the displayed
// document's view state, like rotation.
func (v *Viewer) SetPagesPerRow(pages int) {
	if v.closed || pages < 1 || pages > MaxPagesPerRow || pages == v.pageColumns() {
		return
	}
	if len(v.pages) == 0 || v.layout.Geometry.Count() == 0 {
		v.pagesPerRow = pages
		v.redraw()
		return
	}
	anchor, selected := v.centerAnchor(), v.selectedPage()
	v.pagesPerRow = pages
	v.stopZoomGesture()
	v.layout = v.fitted(v.layout.Geometry)
	v.restoreCenter(anchor)
	v.navigation = pageNavigation{selected, v.scrollY}
	if nav := v.pendingNavigation; nav != nil {
		nav.x, nav.y = v.scrollX, v.scrollY
	}
	v.pointer = pointerDrag{}
	v.clearTiles()
	v.clearPreviews()
	v.setRasterDemand(nil, -1, 0, nil)
	v.redraw()
}
