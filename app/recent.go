package main

import (
	"slices"

	"github.com/RungePei/GoGoPDF/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// recentRow is one row of the Recent files panel: a document opened in the
// session. index is its place in the opening order, which the row's menu uses
// to take that one entry out of the list.
type recentRow struct {
	key   string
	name  string
	path  string
	index int
}

// uniqueDocuments returns the opened documents in opening order with earlier
// duplicates removed, so each path appears once at its most recent open.
func uniqueDocuments(documents []string) []string {
	out := make([]string, 0, len(documents))
	seen := make(map[string]bool, len(documents))
	for i := len(documents) - 1; i >= 0; i-- {
		path := documents[i]
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	slices.Reverse(out)
	return out
}

// buildRecentRows lists each document opened in the session once, most
// recently opened first. The path keys the row, so reopening a document moves
// its existing row to the top without changing the keys of the other rows.
func buildRecentRows(documents []string) []recentRow {
	unique := uniqueDocuments(documents)
	rows := make([]recentRow, 0, len(unique))
	for i := len(unique) - 1; i >= 0; i-- {
		path := unique[i]
		rows = append(rows, recentRow{
			key:   "\x00document\x00" + path,
			name:  documentTitle(path),
			path:  path,
			index: i,
		})
	}
	return rows
}

// newRecentRows makes the memo of the Recent files panel's rows: the
// documents opened in the session once each, most recently opened first. The
// rows follow the opened documents rather than the tab strip, so closing a tab
// keeps its row.
func (d *demo) newRecentRows() {
	d.recentRows = ui.NewMemoFunc(func() []recentRow {
		return buildRecentRows(d.documents.Get())
	}, nil)
}

// recentRow draws one recent document as the shared PDF row. Choosing a
// recent document opens it on its own, so a document whose row the Files
// panel does not list yet joins that panel too.
func (d *demo) recentRow(row recentRow) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		d.documentButton(row.name, row.path, docRecent, row.index)
	})
}

// removeRecentAt takes the entry at index out of the Recent files list. It
// changes only the list: an open tab and the Files panel keep their entries.
func (d *demo) removeRecentAt(index int) {
	documents := d.documents.Peek()
	if index < 0 || index >= len(documents) {
		return
	}
	d.documents.Set(slices.Delete(slices.Clone(documents), index, index+1))
}

// clearRecent empties the Recent files list, as the panel's title button does.
func (d *demo) clearRecent() {
	if len(d.documents.Peek()) > 0 {
		d.documents.Set(nil)
	}
}

// recentPanel is the Recent files panel: each document opened in the
// session once, most recently opened first, with the displayed document marked.
// Every tab shares the panel, and a document stays listed after its tab
// closes. Its title button empties the list.
func (d *demo) recentPanel() {
	d.panelFrame(locales.RecentFiles(), func() {
		iconButton(locales.ClearRecentFiles(), iconTrash2).
			Disabled(func() bool { return len(d.recentRows.Get()) == 0 }).
			OnClick(d.clearRecent)
	}, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6)).Children(func() {
			ui.Show(func() bool { return len(d.recentRows.Get()) == 0 }, func() {
				ui.Text(locales.NoFileOpened()).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted))
			}, func() {
				ui.List(d.recentRows, func(row recentRow) string { return row.key }, func(row recentRow, _ ui.ListRow) {
					d.recentRow(row)
				}).Style(s.Grow(1))
			})
		})
	})
}
