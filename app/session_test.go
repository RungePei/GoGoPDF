package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/RungePei/GoGoPDF/pdf"
)

func writeTestPDF(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A session written by one window restores into a fresh one: the tabs in
// their order, the chosen and pinned ones, their places, and the layout.
func TestSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	first := writeTestPDF(t, dir, "one.pdf")
	second := writeTestPDF(t, dir, "two.pdf")

	d := newDemo()
	d.tabs.Set([]tab{newTab(1, first), newTab(2, second), newTab(3, "")})
	d.active.Set(1)
	d.pinned.Add(2)
	d.places[1] = tabPlace{page: 3, fraction: 0.25, edge: -1.5, zoom: 1.5, fit: pdf.FitWidth, rotation: 1, pagesPerRow: 2}
	d.places[2] = tabPlace{page: 7, zoom: 2, fit: pdf.FitPage}
	d.panel.Set(panelOutline)
	d.panelWidth.Set(300)
	d.splitOn.Set(true)
	d.splitTab.Set(2)
	d.splitWidth.Set(40)
	d.splitHeaderHidden.Set(true)
	d.sidebarPane.Set(readerSplit)
	d.toolbarHidden.Set(true)
	d.sidebarHidden.Set(true)
	d.documents.Set([]string{first})
	d.openedItems.Set([]openedItem{{path: dir, isDir: true}, {path: first}})
	d.folderExpanded.Add(dir)

	s := d.sessionSnapshot()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back savedSession
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, s) {
		t.Errorf("session through JSON = %+v, want %+v", back, s)
	}

	e := newDemo()
	if !e.applySession(back) {
		t.Fatal("applySession did not restore the session")
	}
	// The sample tab is saved but never comes back through a session.
	got := e.tabs.Peek()
	if len(got) != 2 {
		t.Fatalf("restored %d tabs, want 2", len(got))
	}
	for i, want := range []string{first, second} {
		if got[i].path != want {
			t.Errorf("tab %d path = %q, want %q", i, got[i].path, want)
		}
	}
	if e.active.Peek() != 1 {
		t.Errorf("active = %d, want 1", e.active.Peek())
	}
	if !e.pinned.PeekHas(got[1].id) || e.pinned.PeekLen() != 1 {
		t.Errorf("pinned = %v, want only tab %d", e.pinned.PeekKeys(), got[1].id)
	}
	wantPlace := tabPlace{page: 3, fraction: 0.25, edge: -1.5, zoom: 1.5, fit: pdf.FitWidth, rotation: 1, pagesPerRow: 2}
	if place := e.places[got[0].id]; place != wantPlace {
		t.Errorf("place = %+v, want %+v", place, wantPlace)
	}
	if e.panel.Peek() != panelOutline || e.panelWidth.Peek() != 300 {
		t.Errorf("panel = %v width %v, want outline 300", e.panel.Peek(), e.panelWidth.Peek())
	}
	if !e.splitOn.Peek() || e.splitTab.Peek() != got[1].id || e.splitWidth.Peek() != 40 || !e.splitHeaderHidden.Peek() {
		t.Errorf("split = on:%v tab:%v width:%v hidden:%v, want on:%d 40 true", e.splitOn.Peek(), e.splitTab.Peek(), e.splitWidth.Peek(), e.splitHeaderHidden.Peek(), got[1].id)
	}
	if e.sidebarPane.Peek() != readerSplit {
		t.Errorf("sidebar pane = %v, want split", e.sidebarPane.Peek())
	}
	if !e.toolbarHidden.Peek() {
		t.Error("the hidden toolbar was not restored")
	}
	if !e.sidebarHidden.Peek() {
		t.Error("the hidden sidebar was not restored")
	}
	if got := e.openedItems.Peek(); len(got) != 2 || got[0].path != dir || !got[0].isDir || got[1].path != first || got[1].isDir {
		t.Errorf("opened items = %+v, want the folder %q then the PDF %q", got, dir, first)
	}
	if !e.folderExpanded.PeekHas(dir) {
		t.Errorf("expanded = %v, want %q", e.folderExpanded.PeekKeys(), dir)
	}
	if docs := e.documents.Peek(); len(docs) != 2 || docs[0] != first || docs[1] != second {
		t.Errorf("documents = %v, want [%s %s]", docs, first, second)
	}
}

// A session saved before duplicate opens were dropped restores with only the
// latest entry of each document, in the order of those latest opens.
func TestSessionDropsDuplicateRecentDocuments(t *testing.T) {
	dir := t.TempDir()
	paper := writeTestPDF(t, dir, "paper.pdf")
	notes := writeTestPDF(t, dir, "notes.pdf")
	s := savedSession{
		Version:   sessionVersion,
		Tabs:      []savedTab{{Path: paper}},
		Documents: []string{paper, notes, paper, notes},
	}
	d := newDemo()
	if !d.applySession(s) {
		t.Fatal("applySession restored nothing")
	}
	want := []string{paper, notes}
	if got := d.documents.Peek(); !reflect.DeepEqual(got, want) {
		t.Errorf("documents = %q, want %q (latest entry of each)", got, want)
	}
}

// A session from before the Files panel listed every opened item has only its
// single root: it restores the opened documents as PDF rows above that
// folder's tree. A session saved now writes the opened items and no root.
func TestSessionMigratesLegacyRootToOpenedItems(t *testing.T) {
	dir := t.TempDir()
	paper := writeTestPDF(t, dir, "paper.pdf")
	legacy := savedSession{
		Version:   sessionVersion,
		Tabs:      []savedTab{{Path: paper}},
		Documents: []string{paper},
		Root:      dir,
		Expanded:  []string{dir},
	}
	e := newDemo()
	if !e.applySession(legacy) {
		t.Fatal("applySession restored nothing")
	}
	got := e.openedItems.Peek()
	want := []openedItem{{path: paper}, {path: dir, isDir: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("opened items = %+v, want %+v (documents above the legacy root tree)", got, want)
	}
	if !e.folderExpanded.PeekHas(dir) {
		t.Errorf("expanded = %v, want %q", e.folderExpanded.PeekKeys(), dir)
	}

	e2 := newDemo()
	e2.tabs.Set([]tab{newTab(1, paper)})
	e2.openedItems.Set(want)
	data, err := json.Marshal(e2.sessionSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["root"]; ok {
		t.Errorf("saved session = %s, want no legacy root field", data)
	}
	if _, ok := fields["opened"]; !ok {
		t.Errorf("saved session = %s, want the opened items", data)
	}
	var back savedSession
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Opened, []savedOpenedItem{{Path: paper}, {Path: dir, Dir: true}}) {
		t.Errorf("opened field = %+v, want the PDF then the folder", back.Opened)
	}
}

// A session saved before the sidebar toggle has no sidebarHidden field and
// restores the sidebar shown.
func TestSessionWithoutSidebarHiddenRestoresTheSidebar(t *testing.T) {
	dir := t.TempDir()
	paper := writeTestPDF(t, dir, "paper.pdf")
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, paper)})
	d.active.Set(0)
	data, err := json.Marshal(d.sessionSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"sidebarHidden"`)) {
		t.Errorf("session JSON %s writes the default sidebar state, want it omitted", data)
	}
	var back savedSession
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	e := newDemo()
	e.sidebarHidden.Set(true)
	if !e.applySession(back) {
		t.Fatal("applySession restored nothing")
	}
	if e.sidebarHidden.Peek() {
		t.Error("a session without sidebarHidden restored the sidebar hidden")
	}
}

// A split pane showing the first tab is still restored: index 0 is a value,
// not a missing field.
func TestSessionKeepsSplitTabAtFirstIndex(t *testing.T) {
	dir := t.TempDir()
	first := writeTestPDF(t, dir, "one.pdf")
	second := writeTestPDF(t, dir, "two.pdf")
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, first), newTab(2, second)})
	d.splitOn.Set(true)
	d.splitTab.Set(1)

	data, err := json.Marshal(d.sessionSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	var back savedSession
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	e := newDemo()
	if !e.applySession(back) {
		t.Fatal("applySession restored nothing")
	}
	if !e.splitOn.Peek() || e.splitTab.Peek() != e.tabs.Peek()[0].id {
		t.Errorf("split = on:%v tab:%v, want on and tab %d", e.splitOn.Peek(), e.splitTab.Peek(), e.tabs.Peek()[0].id)
	}
}

// A session saved with the Recent files panel open restores that panel. Its
// value follows the older panels, so their saved sessions still restore.
func TestSessionRestoresRecentFilesPanel(t *testing.T) {
	dir := t.TempDir()
	paper := writeTestPDF(t, dir, "paper.pdf")
	d := newDemo()
	if !d.applySession(savedSession{Version: sessionVersion, Tabs: []savedTab{{Path: paper}}, Panel: panelRecent}) {
		t.Fatal("applySession restored nothing")
	}
	if got := d.panel.Peek(); got != panelRecent {
		t.Errorf("panel = %v, want panelRecent", got)
	}
	if panelExplorer != 1 || panelFind != 2 || panelOutline != 3 || panelThumbnails != 4 {
		t.Errorf("existing panel values moved: explorer %d, find %d, outline %d, thumbnails %d",
			panelExplorer, panelFind, panelOutline, panelThumbnails)
	}
}

// A tab whose file is gone is dropped, and the chosen index follows the tab
// it named when that one is gone.
func TestSessionDropsTabsWhoseFileIsGone(t *testing.T) {
	dir := t.TempDir()
	alive := writeTestPDF(t, dir, "alive.pdf")
	gone := filepath.Join(dir, "gone.pdf")

	d := newDemo()
	s := savedSession{Version: sessionVersion, Active: 0, Tabs: []savedTab{
		{Path: gone, Pinned: true},
		{Path: alive},
		{Path: ""},
	}}
	if !d.applySession(s) {
		t.Fatal("applySession restored nothing")
	}
	// The gone file is dropped and so is the sample, which a session never
	// restores.
	got := d.tabs.Peek()
	if len(got) != 1 || got[0].path != alive {
		t.Fatalf("tabs = %+v, want the alive file alone", got)
	}
	if d.active.Peek() != 0 {
		t.Errorf("active = %d, want 0", d.active.Peek())
	}
	if d.pinned.PeekLen() != 0 {
		t.Errorf("pinned = %v, want none", d.pinned.PeekKeys())
	}
}

// The embedded sample takes no part in a restored session: it opened once on
// the first launch and is left out, alone or beside real tabs.
func TestSessionLeavesTheSampleOut(t *testing.T) {
	dir := t.TempDir()
	paper := writeTestPDF(t, dir, "paper.pdf")

	d := newDemo()
	s := savedSession{Version: sessionVersion, Active: 1, Tabs: []savedTab{
		{Path: paper},
		{Path: ""},
	}}
	if !d.applySession(s) {
		t.Fatal("applySession restored nothing")
	}
	got := d.tabs.Peek()
	if len(got) != 1 || got[0].path != paper {
		t.Fatalf("tabs = %+v, want the paper file alone", got)
	}
	// The chosen sample tab is gone, so the choice falls to what remains.
	if d.active.Peek() != 0 {
		t.Errorf("active = %d, want 0", d.active.Peek())
	}

	e := newDemo()
	if e.applySession(savedSession{Version: sessionVersion, Tabs: []savedTab{{Path: ""}}}) {
		t.Error("applySession restored a session with only the sample")
	}
}

// The sample opens on the first launch and never again: the first call opens
// it and writes the mark, and a later call adds nothing.
func TestSampleOpensOnlyOnce(t *testing.T) {
	shown := false
	oldShown, oldRemember := sampleShown, rememberSampleShown
	sampleShown = func() bool { return shown }
	rememberSampleShown = func() { shown = true }
	t.Cleanup(func() { sampleShown, rememberSampleShown = oldShown, oldRemember })

	d := newDemo()
	d.openSampleOnce()
	got := d.tabs.Peek()
	if len(got) != 1 || got[0].path != "" {
		t.Fatalf("tabs = %+v, want the sample alone on the first launch", got)
	}
	if !shown {
		t.Error("the first launch did not mark the sample shown")
	}
	d.openSampleOnce()
	if got := d.tabs.Peek(); len(got) != 1 {
		t.Fatalf("tabs = %+v, want the launch after that to add nothing", got)
	}
}

// An unknown session shape is ignored rather than guessed at.
func TestSessionIgnoresUnknownVersion(t *testing.T) {
	d := newDemo()
	if d.applySession(savedSession{Version: sessionVersion + 1, Tabs: []savedTab{{Path: ""}}}) {
		t.Error("applySession accepted an unknown version")
	}
	if d.applySession(savedSession{Tabs: nil}) {
		t.Error("applySession accepted an empty session")
	}
}

// sessionStoreFake replaces the session preference hooks for one test so no
// test touches the user's preferences file, and records what the shell wrote.
type sessionStoreFake struct {
	stored    savedSession
	hasStored bool
	reads     int
	writes    int
	clears    int
	remember  []bool
}

func stubSessionStore(t *testing.T) *sessionStoreFake {
	t.Helper()
	f := &sessionStoreFake{}
	prevRead, prevWrite, prevClear, prevRemember :=
		readSessionPreference, writeSessionPreference, clearSessionPreference, rememberSessionRestore
	readSessionPreference = func(s *savedSession) bool {
		f.reads++
		if !f.hasStored {
			return false
		}
		*s = f.stored
		return true
	}
	writeSessionPreference = func(s savedSession) error {
		f.writes++
		f.stored, f.hasStored = s, true
		return nil
	}
	clearSessionPreference = func() error {
		f.clears++
		f.hasStored = false
		return nil
	}
	rememberSessionRestore = func(on bool) {
		f.remember = append(f.remember, on)
	}
	t.Cleanup(func() {
		readSessionPreference, writeSessionPreference = prevRead, prevWrite
		clearSessionPreference, rememberSessionRestore = prevClear, prevRemember
	})
	return f
}

// The Restore last session setting is on by default; turning it off removes
// the stored session, stops closures from saving, and stops launches from
// restoring. Turning it back on saves again, without the old session.
func TestSessionRestoreSettingControlsSaveAndRestore(t *testing.T) {
	f := stubSessionStore(t)
	d := newDemo()
	if !d.sessionRestore.Peek() {
		t.Fatal("sessionRestore is off by default, want on")
	}

	d.tabs.Set([]tab{newTab(1, ""), newTab(2, writeTestPDF(t, t.TempDir(), "open.pdf"))})
	d.active.Set(1)
	d.saveSession()
	if f.writes != 1 || !f.hasStored {
		t.Fatalf("saveSession with the setting on: writes=%d hasStored=%v, want 1 write stored", f.writes, f.hasStored)
	}
	// Re-saving after the choice was turned on still works after a later off/on.
	d.setSessionRestore(false)
	if d.sessionRestore.Peek() {
		t.Error("sessionRestore stayed on after turning it off")
	}
	if f.clears != 1 || f.hasStored {
		t.Errorf("turning the setting off: clears=%d hasStored=%v, want 1 clear and no stored session", f.clears, f.hasStored)
	}
	d.saveSession()
	if f.writes != 1 {
		t.Errorf("saveSession while disabled wrote %d times total, want no new write", f.writes)
	}
	if len(f.remember) != 1 || f.remember[0] {
		t.Errorf("remembered choices = %v, want [false]", f.remember)
	}

	d.setSessionRestore(true)
	if !d.sessionRestore.Peek() {
		t.Error("sessionRestore stayed off after turning it back on")
	}
	d.saveSession()
	if f.writes != 2 {
		t.Errorf("saveSession after re-enabling wrote %d times total, want 2", f.writes)
	}
	if len(f.remember) != 2 || !f.remember[1] {
		t.Errorf("remembered choices = %v, want [false true]", f.remember)
	}

	// With a valid session in the store, a window with the setting off leaves
	// it unrestored, while the same store restores when the setting is on.
	// The session holds a real file: the sample never restores from one.
	f.stored = savedSession{Version: sessionVersion, Tabs: []savedTab{
		{Path: writeTestPDF(t, t.TempDir(), "kept.pdf")},
	}}
	f.hasStored = true
	e := newDemo()
	e.sessionRestore.Set(false)
	if e.restoreSession() {
		t.Error("restoreSession restored a session while the setting is off")
	}
	if f.reads != 0 {
		t.Errorf("restoreSession read preferences %d times while disabled, want 0", f.reads)
	}
	e.sessionRestore.Set(true)
	if !e.restoreSession() {
		t.Error("restoreSession did not restore an available session while enabled")
	}
}

// A tab place becomes the load start pdf.Position and back: the page is
// zero-based there, the point on the page is unchanged.
func TestPlaceStartIsTheSavedPoint(t *testing.T) {
	place := tabPlace{page: 4, fraction: 0.25, edge: -2}
	if got, want := placeStart(place), (pdf.Position{Page: 3, Fraction: 0.25, Edge: -2}); got != want {
		t.Errorf("placeStart = %+v, want %+v", got, want)
	}
	if got := placeStart(tabPlace{}); got != (pdf.Position{}) {
		t.Errorf("placeStart of the zero place = %+v, want zero", got)
	}
}
