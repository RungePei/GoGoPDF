package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// folderEntry is one folder or PDF file of the file explorer.
type folderEntry struct {
	name  string
	path  string
	isDir bool
}

// openedItem is one item the Files panel lists: a folder whose tree the panel
// shows, or a PDF opened on its own. Items stay in the order they were opened,
// so a new one is listed below the items already there.
type openedItem struct {
	path  string
	isDir bool
}

// folderRow is one row of the Files panel's list: a folder that expands or
// folds, a PDF file that opens in the viewer, or an error of a folder that
// could not be read. topLevel marks a PDF opened on its own rather than listed
// inside a folder tree; root marks either kind of opened item, whose row can be
// closed and dragged to another place in the list.
type folderRow struct {
	key      string
	name     string
	path     string
	isDir    bool
	topLevel bool
	root     bool
	depth    int
	err      string
}

// folderListing holds the directories the explorer has read, by path, and the
// error of a directory it could not read.
type folderListing struct {
	entries map[string][]folderEntry
	errs    map[string]error
}

// readFolder lists the folders and PDF files of dir, folders first and then
// by name. Other files and hidden entries are left out.
func readFolder(dir string) ([]folderEntry, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]folderEntry, 0, len(items))
	for _, item := range items {
		name := item.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		if item.IsDir() {
			entries = append(entries, folderEntry{name: name, path: path, isDir: true})
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".pdf") {
			continue
		}
		entries = append(entries, folderEntry{name: name, path: path})
	}
	slices.SortStableFunc(entries, func(a, b folderEntry) int {
		if a.isDir != b.isDir {
			if a.isDir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	return entries, nil
}

// buildExplorerRows is the Files panel's list: the opened items in the order
// they were opened. A folder is the root row of its own tree, followed by its
// entries while it is expanded, and a PDF opened on its own is a top-level
// row. Every tab shares the panel, so the list is the same whichever document
// is displayed.
//
// Each tree prefixes the keys of its rows with its own path, so two trees that
// overlap (a folder opened together with one of its subfolders) and a PDF
// listed both inside a tree and on its own never share a key.
func (d *demo) buildExplorerRows(listing folderListing, items []openedItem) []folderRow {
	var rows []folderRow
	for i, item := range items {
		if !item.isDir {
			rows = append(rows, folderRow{
				key:      "\x00opened\x00" + strconv.Itoa(i),
				name:     documentTitle(item.path),
				path:     item.path,
				topLevel: true,
				root:     true,
			})
			continue
		}
		rows = append(rows, d.buildFolderRows(listing, item.path)...)
	}
	return rows
}

// buildFolderRows flattens one opened folder's tree: the folder itself is the
// tree's root row, followed by the entries it holds while it is expanded and
// the entries of every folder the user expanded.
func (d *demo) buildFolderRows(listing folderListing, root string) []folderRow {
	rows := []folderRow{{key: "\x00folder\x00" + root, name: folderTitle(root), path: root, isDir: true, root: true}}
	if !d.folderExpanded.Has(root) {
		return rows
	}
	return append(rows, d.folderEntries(listing, root, root, 1)...)
}

// folderEntries flattens the entries of dir at depth in the tree whose root is
// scope, following the folders the user expanded.
func (d *demo) folderEntries(listing folderListing, scope, dir string, depth int) []folderRow {
	if err := listing.errs[dir]; err != nil {
		return []folderRow{{key: "\x00error\x00" + scope + "\x00" + dir, err: err.Error(), depth: depth}}
	}
	var rows []folderRow
	for _, entry := range listing.entries[dir] {
		rows = append(rows, folderRow{
			key:  "\x00entry\x00" + scope + "\x00" + entry.path,
			name: entry.name, path: entry.path, isDir: entry.isDir, depth: depth,
		})
		if entry.isDir && d.folderExpanded.Has(entry.path) {
			rows = append(rows, d.folderEntries(listing, scope, entry.path, depth+1)...)
		}
	}
	return rows
}

// folderTitle is the name the tree's root row shows for dir.
func folderTitle(dir string) string {
	if name := filepath.Base(dir); name != "" && name != "." && name != string(filepath.Separator) {
		return name
	}
	return dir
}

// appendOpenedItem returns items with item appended below the items already
// there, unless an item for the same path is listed: a listed item keeps its
// place, so opening it again neither moves nor duplicates it.
func appendOpenedItem(items []openedItem, item openedItem) []openedItem {
	for _, listed := range items {
		if listed.path == item.path {
			return items
		}
	}
	return append(slices.Clone(items), item)
}

// openedItemIndex is the place of path among the Files panel's opened items,
// -1 when it is not listed on its own or as a tree's root.
func (d *demo) openedItemIndex(path string) int {
	return slices.IndexFunc(d.openedItems.Peek(), func(item openedItem) bool { return item.path == path })
}

// closeOpenedItem takes one opened item out of the Files panel. Closing a
// folder also drops the expansion of the folders its tree alone held; an
// overlapping tree that is still listed keeps the folders it had open.
// The read listings stay cached, as they do when a tree is folded.
func (d *demo) closeOpenedItem(path string) {
	items := d.openedItems.Peek()
	i := slices.IndexFunc(items, func(item openedItem) bool { return item.path == path })
	if i < 0 {
		return
	}
	if !items[i].isDir {
		d.openedItems.Set(slices.Delete(slices.Clone(items), i, i+1))
		return
	}
	for _, key := range d.folderExpanded.PeekKeys() {
		inTree := key == path || strings.HasPrefix(key, path+string(filepath.Separator))
		if !inTree {
			continue
		}
		shared := false
		for j, other := range items {
			if j == i || !other.isDir {
				continue
			}
			if key == other.path || strings.HasPrefix(key, other.path+string(filepath.Separator)) {
				shared = true
				break
			}
		}
		if !shared {
			d.folderExpanded.Delete(key)
		}
	}
	d.openedItems.Set(slices.Delete(slices.Clone(items), i, i+1))
}

// moveOpenedItem puts the item at from before the item at to, or at the end
// for to == len(items). It is what a dragged root row or a Move Up / Move Down
// menu item asks for.
func (d *demo) moveOpenedItem(from, to int) {
	items := d.openedItems.Peek()
	if from < 0 || from >= len(items) || to < 0 || to > len(items) || from == to || from+1 == to {
		return
	}
	d.openedItems.Set(ui.MoveItems(items, []int{from}, to))
}

// reorderExplorer moves one dragged root row to the root boundary at to in the
// flattened list. The list is a forest of trees, so only whole opened items
// move and a drop inside a tree lands at its next root.
func (d *demo) reorderExplorer(rows []int, to int) {
	if len(rows) != 1 {
		return
	}
	flat := d.buildExplorerRows(d.folders.Peek(), d.openedItems.Peek())
	if rows[0] < 0 || rows[0] >= len(flat) || !flat[rows[0]].root {
		return
	}
	items := map[int]int{}
	roots := 0
	for i, row := range flat {
		if row.root {
			items[i] = roots
			roots++
		}
	}
	from, ok := items[rows[0]]
	if !ok {
		return
	}
	target := roots
	for i := to; i < len(flat); i++ {
		if at, ok := items[i]; ok {
			target = at
			break
		}
	}
	d.moveOpenedItem(from, target)
}

// openFolder lists dir in the Files panel as an expanded tree root, below the
// items already there, and reads it. A folder already listed keeps its place
// and expands; the folders the other trees have open stay open.
func (d *demo) openFolder(dir string) {
	if dir == "" {
		return
	}
	items := d.openedItems.Peek()
	if next := appendOpenedItem(items, openedItem{path: dir, isDir: true}); len(next) != len(items) {
		d.openedItems.Set(next)
	}
	if !d.folderExpanded.Has(dir) {
		d.folderExpanded.Add(dir)
	}
	d.loadFolder(dir)
}

// loadOpenedFolders reads every opened folder whose listing the explorer does
// not hold yet, and every expanded folder, so a restored tree shows the
// entries of the folders the user had expanded.
func (d *demo) loadOpenedFolders() {
	for _, item := range d.openedItems.Peek() {
		if item.isDir {
			d.loadFolder(item.path)
		}
	}
	for _, dir := range d.folderExpanded.PeekKeys() {
		d.loadFolder(dir)
	}
}

// rememberOpenedPDF lists a PDF opened on its own as a top-level row of the
// Files panel, below the items already there. A PDF already listed keeps its
// row.
func (d *demo) rememberOpenedPDF(path string) {
	items := d.openedItems.Peek()
	if next := appendOpenedItem(items, openedItem{path: path}); len(next) != len(items) {
		d.openedItems.Set(next)
	}
}

// loadFolder reads dir in the background unless the explorer has read it.
func (d *demo) loadFolder(dir string) {
	listing := d.folders.Peek()
	if _, ok := listing.entries[dir]; ok {
		return
	}
	if _, ok := listing.errs[dir]; ok {
		return
	}
	window := d.window
	go func() {
		entries, err := readFolder(dir)
		window.Update(func() {
			if d.ctx.Err() != nil {
				return
			}
			current := d.folders.Peek()
			read := maps.Clone(current.entries)
			if read == nil {
				read = make(map[string][]folderEntry)
			}
			failed := maps.Clone(current.errs)
			if failed == nil {
				failed = make(map[string]error)
			}
			if err != nil {
				failed[dir] = err
			} else {
				// An empty slice still marks dir as read.
				read[dir] = entries
				delete(failed, dir)
			}
			d.folders.Set(folderListing{entries: read, errs: failed})
		})
	}()
}

// chooseFolder asks for a folder to explore, as the Files panel's action.
func (d *demo) chooseFolder() {
	d.choosePath(mygo.OpenDialogOptions{Title: locales.OpenFolder(), Directory: true}, d.openFolder)
}

// choosePDF asks for a PDF file to show. It adds the document as a top-level
// row of the Files panel, below the items already there, and leaves every
// opened folder tree as it is.
func (d *demo) choosePDF() {
	d.choosePath(
		mygo.OpenDialogOptions{
			Title:   locales.OpenPDF(),
			Filters: []mygo.FileFilter{{Name: locales.PdfFilter(), Extensions: []string{"pdf"}}},
		},
		func(path string) { d.openDocument(path) },
	)
}

// choosePath asks the user for a path and runs choose with it on the window
// thread. A dialog or read error is reported where an open error is.
func (d *demo) choosePath(options mygo.OpenDialogOptions, choose func(string)) {
	window := d.window
	options.Parent = window
	options.ButtonLabel = locales.Open()
	go func() {
		paths, err := mygo.Dialog.Open(options)
		window.Update(func() {
			if d.ctx.Err() != nil {
				return
			}
			if err != nil {
				d.readErr.Set(err)
				return
			}
			if len(paths) > 0 {
				choose(paths[0])
			}
		})
	}()
}
