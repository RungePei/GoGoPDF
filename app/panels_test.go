package main

import (
	"slices"
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/ui"
)

// The Recent files panel lists every document opened in the session, not only
// the displayed one: every tab reads the same list.
func TestRecentFilesPanelListsEveryOpenDocument(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")})
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	for _, name := range []string{"paper.pdf", "notes.pdf"} {
		if !tt.HasText(name) {
			t.Errorf("panel texts %q, want the open document %q", tt.Texts(), name)
		}
	}
}

// The Recent files panel lists the most recently opened document first, while
// each row keeps the key of its path, so moving one document to the top does
// not change the keys of the other rows.
func TestRecentFilesPanelListsNewestFirst(t *testing.T) {
	paper, notes, draft := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf"), nativePath("C:/docs/draft.pdf")
	rows := buildRecentRows([]string{paper, notes, draft})
	var names []string
	for _, row := range rows {
		names = append(names, row.name)
	}
	want := []string{"draft.pdf", "notes.pdf", "paper.pdf"}
	if !slices.Equal(names, want) {
		t.Errorf("recent rows = %v, want %v (newest first)", names, want)
	}
	if rows[0].key != "\x00document\x00"+draft || rows[1].key != "\x00document\x00"+notes || rows[2].key != "\x00document\x00"+paper {
		t.Errorf("recent keys = %q, %q, %q, want keys taken from the path", rows[0].key, rows[1].key, rows[2].key)
	}

	d := newDemo()
	d.documents.Set([]string{paper, notes})
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	older, ok := tt.Find("paper.pdf")
	if !ok {
		t.Fatalf("panel texts %q, want paper.pdf", tt.Texts())
	}
	newer, ok := tt.Find("notes.pdf")
	if !ok {
		t.Fatalf("panel texts %q, want notes.pdf", tt.Texts())
	}
	if newer.Y >= older.Y {
		t.Errorf("notes.pdf at y=%.0f, paper.pdf at y=%.0f, want the newer document above the older one", newer.Y, older.Y)
	}
}

// A document opened more than once has a single row at its latest open, and
// the panel shows no duplicate of it.
func TestRecentFilesPanelKeepsOneEntryPerDocument(t *testing.T) {
	paper, notes := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")
	rows := buildRecentRows([]string{paper, notes, paper, notes, notes})
	var names []string
	for _, row := range rows {
		names = append(names, row.name)
	}
	if want := []string{"notes.pdf", "paper.pdf"}; !slices.Equal(names, want) {
		t.Errorf("recent rows = %v, want %v (one row per document, latest first)", names, want)
	}
	if rows[0].key != "\x00document\x00"+notes || rows[1].key != "\x00document\x00"+paper {
		t.Errorf("recent keys = %q, %q, want one path key per document", rows[0].key, rows[1].key)
	}

	d := newDemo()
	d.documents.Set([]string{paper, notes, paper})
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	count := 0
	for _, text := range tt.Texts() {
		if text == "paper.pdf" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("panel texts %q show paper.pdf %d times, want 1", tt.Texts(), count)
	}
}

// Choosing an open document's row chooses its tab.
func TestRecentFilesPanelChoosesAnOpenDocumentTab(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")})
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	if err := tt.Click("notes.pdf"); err != nil {
		t.Fatal(err)
	}
	if got := d.active.Get(); got != 1 {
		t.Errorf("active tab %d, want 1 after choosing notes.pdf", got)
	}
}

// Closing a tab keeps its document listed in the Recent files panel, and
// choosing the row opens the document in a new tab, moves its entry to the
// newest place without duplicating it, and lists the document on its own in
// the Files panel.
func TestRecentFilesPanelKeepsAClosedDocumentsRow(t *testing.T) {
	d := newDemo()
	paper, notes := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")
	d.documents.Set([]string{paper, notes})
	d.tabs.Set([]tab{newTab(1, paper), newTab(2, notes)})
	d.tabSeq = 2
	d.active.Set(0)
	d.closeTabAt(0)
	if got := len(d.tabs.Peek()); got != 1 {
		t.Fatalf("%d tabs after closing one, want 1", got)
	}
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	if !tt.HasText("paper.pdf") {
		t.Errorf("panel texts %q, want the closed tab's document to stay listed", tt.Texts())
	}
	if err := tt.Click("paper.pdf"); err != nil {
		t.Fatal(err)
	}
	tabs := d.tabs.Peek()
	if len(tabs) != 2 || tabs[0].path != notes || tabs[1].path != paper {
		t.Errorf("tabs %v after choosing the closed document, want %s then %s", tabs, notes, paper)
	}
	if got := d.active.Get(); got != 1 {
		t.Errorf("active tab %d, want 1 after reopening the closed document", got)
	}
	if got := d.documents.Peek(); len(got) != 2 || got[0] != notes || got[1] != paper {
		t.Errorf("documents = %q after reopening, want %q", got, []string{notes, paper})
	}
	if got := d.openedItems.Peek(); len(got) != 1 || got[0].path != paper || got[0].isDir {
		t.Errorf("opened items = %+v after reopening, want the PDF paper.pdf on its own", got)
	}
}

// An opened folder is the root row of its tree: its name shows, and its
// entries are listed under it while it is expanded.
func TestExplorerPanelRootsTheTreeAtItsFolder(t *testing.T) {
	d := newDemo()
	root := nativePath("C:/docs")
	d.openedItems.Set([]openedItem{{path: root, isDir: true}})
	d.folderExpanded.Add(root)
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		root: {{name: "paper.pdf", path: root + nativePath("/paper.pdf")}},
	}})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	if !tt.HasText("docs") {
		t.Errorf("panel texts %q, want the opened folder as its root row", tt.Texts())
	}
	if !tt.HasText("paper.pdf") {
		t.Errorf("panel texts %q, want the entry under the expanded root", tt.Texts())
	}
}

// The Files panel appends every opened folder and every PDF opened on its own
// below the items already there, so opening another item never replaces the
// earlier ones, and each folder keeps its own expansion state.
func TestExplorerPanelListsOpenedItemsInOpeningOrder(t *testing.T) {
	d := newDemo()
	docs, papers := nativePath("C:/docs"), nativePath("C:/papers")
	d.openedItems.Set([]openedItem{
		{path: docs, isDir: true},
		{path: nativePath("C:/docs/paper.pdf")},
		{path: papers, isDir: true},
	})
	d.folderExpanded.Add(docs)
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		docs: {
			{name: "notes.pdf", path: nativePath("C:/docs/notes.pdf")},
			{name: "sub", path: nativePath("C:/docs/sub"), isDir: true},
		},
		papers: {{name: "draft.pdf", path: nativePath("C:/papers/draft.pdf")}},
	}})

	rows := d.buildExplorerRows(d.folders.Peek(), d.openedItems.Peek())
	var names []string
	for _, row := range rows {
		names = append(names, row.name)
	}
	want := []string{"docs", "notes.pdf", "sub", "paper.pdf", "papers"}
	if !slices.Equal(names, want) {
		t.Errorf("explorer rows = %v, want %v (opening order, expanded tree under its root)", names, want)
	}

	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	for _, name := range []string{"docs", "notes.pdf", "sub", "paper.pdf", "papers"} {
		if !tt.HasText(name) {
			t.Errorf("panel texts %q, want opened item %q", tt.Texts(), name)
		}
	}
	if tt.HasText("draft.pdf") {
		t.Errorf("panel texts %q, want a folded folder's entries hidden", tt.Texts())
	}
}

// Two overlapping folder trees and a PDF listed both inside a tree and on its
// own give every row a distinct key.
func TestExplorerRowsKeepKeysUniqueAcrossOverlappingItems(t *testing.T) {
	d := newDemo()
	docs := nativePath("C:/docs")
	d.openedItems.Set([]openedItem{
		{path: docs, isDir: true},
		{path: docs + nativePath("/sub"), isDir: true},
		{path: docs + nativePath("/notes.pdf")},
	})
	d.folderExpanded.Add(docs)
	d.folderExpanded.Add(docs + nativePath("/sub"))
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		docs: {
			{name: "sub", path: docs + nativePath("/sub"), isDir: true},
			{name: "notes.pdf", path: docs + nativePath("/notes.pdf")},
		},
		docs + nativePath("/sub"): {{name: "deep.pdf", path: docs + nativePath("/sub/deep.pdf")}, {name: "notes.pdf", path: docs + nativePath("/sub/notes.pdf")}},
	}})
	seen := map[string]bool{}
	for _, row := range d.buildExplorerRows(d.folders.Peek(), d.openedItems.Peek()) {
		if row.key == "" {
			t.Errorf("row %q has an empty key", row.name)
		}
		if seen[row.key] {
			t.Errorf("row key %q repeats", row.key)
		}
		seen[row.key] = true
	}
}

// With no opened item the Files panel says so, and a document listed only in
// the Recent files panel does not replace that hint.
func TestExplorerPanelReportsNoOpenedItems(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf")})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	if !tt.HasText(locales.NoOpenedItems()) {
		t.Errorf("panel texts %q, want the empty state", tt.Texts())
	}
	if tt.HasText("paper.pdf") {
		t.Errorf("panel texts %q, want recent documents in the Recent files panel only", tt.Texts())
	}
}

// The Recent files panel says that nothing is opened yet while it lists no
// document.
func TestRecentFilesPanelReportsTheEmptyState(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	if !tt.HasText(locales.NoFileOpened()) {
		t.Errorf("panel texts %q, want the empty state", tt.Texts())
	}
}

// A listed document is shown without the empty-state hint.
func TestRecentFilesPanelListsADocumentWithoutAHint(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf")})
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer tt.Close()
	for _, text := range tt.Texts() {
		if text == locales.NoFileOpened() {
			t.Errorf("panel texts %q, want no empty state beside a listed document", tt.Texts())
		}
	}
}

// The Files panel lists the opened folder's tree and PDFs opened on their own;
// a document recorded only in the Recent files panel is not repeated there.
func TestFilesPanelDoesNotListRecentOnlyDocuments(t *testing.T) {
	d := newDemo()
	d.documents.Set([]string{nativePath("C:/docs/paper.pdf")})
	d.openedItems.Set([]openedItem{{path: nativePath("C:/docs"), isDir: true}})
	d.folderExpanded.Add(nativePath("C:/docs"))
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		nativePath("C:/docs"): {{name: "notes.pdf", path: nativePath("C:/docs/notes.pdf")}},
	}})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	if tt.HasText("paper.pdf") {
		t.Errorf("Files panel texts %q, want only the opened folder's tree", tt.Texts())
	}
	if !tt.HasText("notes.pdf") {
		t.Errorf("Files panel texts %q, want the folder tree's PDF", tt.Texts())
	}
}

// Choosing a PDF inside an opened folder's tree opens it and lists it in the
// Recent files panel, without adding a top-level row beside the tree.
func TestExplorerTreeDocumentOpensWithoutATopLevelRow(t *testing.T) {
	d := newDemo()
	d.openedItems.Set([]openedItem{{path: nativePath("C:/docs"), isDir: true}})
	d.folderExpanded.Add(nativePath("C:/docs"))
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		nativePath("C:/docs"): {{name: "notes.pdf", path: nativePath("C:/docs/notes.pdf")}},
	}})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	if err := tt.Click("notes.pdf"); err != nil {
		t.Fatal(err)
	}
	if got := d.documents.Peek(); len(got) != 1 || got[0] != nativePath("C:/docs/notes.pdf") {
		t.Errorf("documents = %q, want the tree's PDF listed in Recent files once", got)
	}
	if got := d.tabs.Peek(); len(got) != 1 || got[0].path != nativePath("C:/docs/notes.pdf") {
		t.Errorf("tabs = %+v, want the tree's PDF opened", got)
	}
	if got := d.openedItems.Peek(); len(got) != 1 || got[0].path != nativePath("C:/docs") || !got[0].isDir {
		t.Errorf("opened items = %+v, want only the opened folder tree", got)
	}
}

// Choosing a top-level PDF row opens its tab and keeps its single row below
// the other opened items.
func TestExplorerTopLevelPDFRowOpensWithoutARepeatedRow(t *testing.T) {
	d := newDemo()
	d.openedItems.Set([]openedItem{
		{path: nativePath("C:/docs"), isDir: true},
		{path: nativePath("C:/other/paper.pdf")},
	})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer tt.Close()
	if err := tt.Click("paper.pdf"); err != nil {
		t.Fatal(err)
	}
	if got := d.tabs.Peek(); len(got) != 1 || got[0].path != nativePath("C:/other/paper.pdf") {
		t.Errorf("tabs = %+v, want paper.pdf opened", got)
	}
	if got := d.openedItems.Peek(); len(got) != 2 || got[0].path != nativePath("C:/docs") || got[1].path != nativePath("C:/other/paper.pdf") {
		t.Errorf("opened items = %+v, want the folder and the single paper.pdf row", got)
	}
}

// The rail has a button for each panel, including Recent files, and clicking
// it opens that panel and a second click hides it.
func TestRailTogglesRecentFilesPanel(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() { d.rail() }, 68, 400)
	defer tt.Close()
	for _, label := range []string{locales.Files(), locales.RecentFiles()} {
		if !tt.HasText(label) {
			t.Errorf("rail texts %q, want %q", tt.Texts(), label)
		}
	}
	if err := tt.Click(locales.RecentFiles()); err != nil {
		t.Fatal(err)
	}
	if got := d.panel.Peek(); got != panelRecent {
		t.Errorf("panel = %v after clicking Recent files, want panelRecent", got)
	}
	if err := tt.Click(locales.RecentFiles()); err != nil {
		t.Fatal(err)
	}
	if got := d.panel.Peek(); got != panelNone {
		t.Errorf("panel = %v after clicking Recent files again, want panelNone", got)
	}
}
