package main

import (
	"slices"
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// A top-level row of the Files panel closes its listing without closing the
// tab that shows its document, and takes that tree's expansion with it.
func TestFilesMenuClosesOnlyTheOpenedItem(t *testing.T) {
	d := newDemo()
	docs := nativePath("C:/docs")
	d.openedItems.Set([]openedItem{{path: docs, isDir: true}, {path: nativePath("C:/other/paper.pdf")}})
	d.folderExpanded.Add(docs)
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		docs: {{name: "notes.pdf", path: docs + nativePath("/notes.pdf")}},
	}})
	d.tabs.Set([]tab{newTab(1, docs+nativePath("/notes.pdf"))})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer checkMenuTester(t, tt)
	if err := tt.RightClick("docs"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{locales.Collapse("docs"), locales.Close(), locales.MoveUp(), locales.MoveDown()} {
		if !slices.Contains(tt.Menu(), label) {
			t.Errorf("folder menu %q, want %q", tt.Menu(), label)
		}
	}
	if err := tt.ChooseMenuItem(locales.Close()); err != nil {
		t.Fatal(err)
	}
	if got := d.openedItems.Peek(); len(got) != 1 || got[0].path != nativePath("C:/other/paper.pdf") {
		t.Errorf("opened items = %+v, want only paper.pdf", got)
	}
	if d.folderExpanded.PeekHas(docs) {
		t.Error("closed folder kept its expansion state")
	}
	if got := d.tabs.Peek(); len(got) != 1 {
		t.Errorf("tabs = %+v after closing a listing, want the open tab kept", got)
	}
}

// A row inside a folder tree has no Close, Move Up or Move Down: those belong
// to the opened item that roots the tree.
func TestFilesTreeRowMenuKeepsTheTreeWhole(t *testing.T) {
	d := newDemo()
	docs := nativePath("C:/docs")
	d.openedItems.Set([]openedItem{{path: docs, isDir: true}})
	d.folderExpanded.Add(docs)
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		docs: {{name: "notes.pdf", path: docs + nativePath("/notes.pdf")}},
	}})
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer checkMenuTester(t, tt)
	if err := tt.RightClick("notes.pdf"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{locales.Close(), locales.MoveUp(), locales.MoveDown()} {
		if slices.Contains(tt.Menu(), label) {
			t.Errorf("tree row menu %q, want no %q", tt.Menu(), label)
		}
	}
	if !slices.Contains(tt.Menu(), locales.RemovePasswordMenu()) {
		t.Errorf("tree row menu %q, want the password action", tt.Menu())
	}
	tt.CloseMenu()
	before := slices.Clone(d.openedItems.Peek())
	d.reorderExplorer([]int{1}, 0)
	if got := d.openedItems.Peek(); !slices.Equal(got, before) {
		t.Errorf("dragging a tree row changed the opened items to %+v", got)
	}
}

// Forget password is offered by the Files panel only while a password for that
// path is held in the credential store; forgetting it hides the item again.
func TestFilesMenuForgetPasswordOnlyWhileSaved(t *testing.T) {
	d := newDemo()
	path := nativePath("C:/docs/paper.pdf")
	d.openedItems.Set([]openedItem{{path: path}})
	d.savedPasswords.Add(path)
	tt := ui.NewTester(func() { d.newExplorerRows(); d.explorerPanel() }, 260, 400)
	defer checkMenuTester(t, tt)
	if err := tt.RightClick("paper.pdf"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), locales.ForgetPassword()) {
		t.Fatalf("menu %q, want Forget password while a password is saved", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.ForgetPassword()); err != nil {
		t.Fatal(err)
	}
	if d.savedPasswords.PeekHas(path) {
		t.Error("forgetting kept the saved password in the menu's state")
	}
	if err := tt.RightClick("paper.pdf"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), locales.ForgetPassword()) {
		t.Errorf("menu %q, want no Forget password after forgetting it", tt.Menu())
	}
}

// The Recent files panel's menu removes a single row and never offers the
// Files panel's password actions; its title button empties the whole list.
func TestRecentMenuRemovesOneRowAndClearsTheList(t *testing.T) {
	d := newDemo()
	paper, notes := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")
	d.documents.Set([]string{paper, notes})
	d.savedPasswords.Add(paper) // a saved password must not leak into this menu
	tt := ui.NewTester(func() { d.newRecentRows(); d.recentPanel() }, 260, 400)
	defer checkMenuTester(t, tt)
	if err := tt.RightClick("paper.pdf"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), locales.ForgetPassword()) {
		t.Errorf("recent menu %q, want no Forget password", tt.Menu())
	}
	if !slices.Contains(tt.Menu(), locales.RemoveFromRecent()) {
		t.Errorf("recent menu %q, want Remove from Recent Files", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.RemoveFromRecent()); err != nil {
		t.Fatal(err)
	}
	if got := d.documents.Peek(); len(got) != 1 || got[0] != notes {
		t.Errorf("documents = %q after removing one row, want %q", got, []string{notes})
	}
	if err := tt.Click(locales.ClearRecentFiles()); err != nil {
		t.Fatal(err)
	}
	if got := d.documents.Peek(); len(got) != 0 {
		t.Errorf("documents = %q after clearing, want none", got)
	}
	if !tt.HasText(locales.NoFileOpened()) {
		t.Errorf("panel texts %q, want the empty state", tt.Texts())
	}
}

// Dragging a root row moves the opened item it belongs to; a drop in the
// middle of a tree lands at the next root. Move Up and Move Down agree.
func TestFilesRootRowsReorderTheOpenedItems(t *testing.T) {
	d := newDemo()
	docs, papers := nativePath("C:/docs"), nativePath("C:/papers")
	paper := nativePath("C:/other/paper.pdf")
	d.openedItems.Set([]openedItem{{path: docs, isDir: true}, {path: papers, isDir: true}, {path: paper}})
	d.folderExpanded.Add(docs)
	d.folders.Set(folderListing{entries: map[string][]folderEntry{
		docs: {{name: "notes.pdf", path: docs + nativePath("/notes.pdf")}},
	}})
	flat := d.buildExplorerRows(d.folders.Peek(), d.openedItems.Peek())
	rootDocs := slices.IndexFunc(flat, func(r folderRow) bool { return r.path == docs && r.root })
	rootPaper := slices.IndexFunc(flat, func(r folderRow) bool { return r.path == paper && r.root })
	if rootDocs < 0 || rootPaper < 0 {
		t.Fatalf("explorer rows %+v, want the roots", flat)
	}
	d.reorderExplorer([]int{rootPaper}, rootDocs)
	want := []openedItem{{path: paper}, {path: docs, isDir: true}, {path: papers, isDir: true}}
	if got := d.openedItems.Peek(); !slices.Equal(got, want) {
		t.Fatalf("opened items = %+v after reordering, want %+v", got, want)
	}
	d.moveOpenedItem(0, 2)
	want = []openedItem{{path: docs, isDir: true}, {path: paper}, {path: papers, isDir: true}}
	if got := d.openedItems.Peek(); !slices.Equal(got, want) {
		t.Errorf("opened items = %+v after Move Down, want %+v", got, want)
	}
}

// Hiding a thumbnail takes its page out of the list's memo and the title
// action's menu brings the hidden page back.
func TestThumbnailMenuHidesAndUnhidesAPage(t *testing.T) {
	d := newDemo()
	// A viewer without a worker refuses thumbnail requests, so the panel
	// exercises its own list without rendering previews.
	d.viewer = &pdf.Viewer{}
	d.status.Set(pdf.State{PageCount: 3, DisplayedGeneration: 1})
	tt := ui.NewTester(func() { d.thumbnailsPanel() }, 260, 400)
	defer checkMenuTester(t, tt)
	if got := d.thumbPages.Peek(); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("thumbnail pages = %v, want 1, 2, 3", got)
	}
	if err := tt.RightClick(locales.Page(2)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.HidePage()); err != nil {
		t.Fatal(err)
	}
	if got := d.thumbPages.Peek(); !slices.Equal(got, []int{1, 3}) {
		t.Errorf("thumbnail pages = %v after hiding page 2, want 1, 3", got)
	}
	if !d.hiddenThumbs.PeekHas(2) {
		t.Error("hidden pages do not hold page 2")
	}
	if err := tt.Click(locales.HiddenPages()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(locales.Page(2)) {
		t.Errorf("hidden pages menu texts %q, want page 2", tt.Texts())
	}
	if err := tt.Click(locales.UnhideAllPages()); err != nil {
		t.Fatal(err)
	}
	if d.hiddenThumbs.PeekLen() != 0 {
		t.Error("unhiding all kept hidden pages")
	}
	if got := d.thumbPages.Peek(); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("thumbnail pages = %v after unhiding, want 1, 2, 3", got)
	}
}

// The tab menu keeps its actions after they moved into the message catalogs.
func TestTabMenuUsesCatalogLabels(t *testing.T) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, nativePath("C:/docs/paper.pdf")), newTab(2, nativePath("C:/docs/notes.pdf"))})
	d.active.Set(0)
	tt := ui.NewTester(func() { d.tabBar() }, 700, 60)
	defer checkMenuTester(t, tt)
	if err := tt.RightClick("paper"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{locales.Close(), locales.CloseOthers(), locales.CloseAll(), locales.PinTab(), locales.OpenInSplitView()} {
		if !slices.Contains(tt.Menu(), label) {
			t.Errorf("tab menu %q, want %q", tt.Menu(), label)
		}
	}
	if err := tt.ChooseMenuItem(locales.PinTab()); err != nil {
		t.Fatal(err)
	}
	if !d.pinned.PeekHas(1) {
		t.Error("Pin Tab did not pin the tab")
	}
}

// checkMenuTester closes a tester after checking that no signal was read
// outside a binding and that no effect ran without following a signal.
func checkMenuTester(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned signal writes: %v", w)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
	tt.Close()
}
