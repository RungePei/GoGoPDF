package main

import (
	"log"
	"os"
	"slices"

	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/plugins/preferences"
)

const (
	// sessionPreference is the preferences key the window's last state is kept
	// under: the open tabs, the chosen one and the layout around them.
	sessionPreference = "session"
	// restoreSessionPreference is the preferences key for whether launches
	// restore the last session and closures save it. It is on while nothing
	// was kept.
	restoreSessionPreference = "restoreSession"
	// sessionVersion is the shape of a saved session. One written in another
	// shape is ignored instead of guessed at.
	sessionVersion = 1
	// samplePreference is the preferences key remembering that the window has
	// opened the embedded sample once. The sample opens only while the key is
	// absent, so it shows on the first launch after an installation and never
	// comes back, whatever later happens to the saved session.
	samplePreference = "sampleOpened"
)

// savedSessionRestore reports whether the app restores the last session at
// startup and saves it at close. The choice defaults to on.
func savedSessionRestore() bool {
	var stored bool
	if !preferences.Get(restoreSessionPreference, &stored) {
		return true
	}
	return stored
}

// Session persistence functions. Tests replace them to observe session reads,
// writes, removals and setting choices without touching the user's
// preferences file.
var (
	readSessionPreference = func(s *savedSession) bool {
		return preferences.Get(sessionPreference, s)
	}
	writeSessionPreference = func(s savedSession) error {
		return preferences.Set(sessionPreference, s)
	}
	clearSessionPreference = func() error {
		return preferences.Delete(sessionPreference)
	}
	rememberSessionRestore = func(on bool) {
		_ = preferences.Set(restoreSessionPreference, on)
	}
)

// savedSession is the window as it closed: the tabs in their order, the one
// that showed and the layout around them.
type savedSession struct {
	Version int        `json:"version"`
	Tabs    []savedTab `json:"tabs"`
	Active  int        `json:"active"`

	Panel             panelKind  `json:"panel"`
	PanelWidth        float32    `json:"panelWidth"`
	SidebarPane       readerPane `json:"sidebarPane"`
	Split             bool       `json:"split,omitempty"`
	SplitTab          int        `json:"splitTab"` // index into Tabs; -1 for none
	SplitWidth        float32    `json:"splitWidth,omitempty"`
	SplitHeaderHidden bool       `json:"splitHeaderHidden,omitempty"`
	ToolbarHidden     bool       `json:"toolbarHidden,omitempty"`
	SidebarHidden     bool       `json:"sidebarHidden,omitempty"`

	Documents []string `json:"documents,omitempty"`
	// Root is the single explored folder of a session saved before the Files
	// panel listed every opened item. It is read to migrate such a session
	// and never written again.
	Root     string            `json:"root,omitempty"`
	Expanded []string          `json:"expanded,omitempty"`
	Opened   []savedOpenedItem `json:"opened,omitempty"`
}

// savedOpenedItem is one item the Files panel listed: a folder whose tree was
// opened, or a PDF opened on its own.
type savedOpenedItem struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir,omitempty"`
}

// savedTab is one tab: its file (empty for the embedded sample), whether it
// was pinned, and where its document read.
type savedTab struct {
	Path   string     `json:"path"`
	Pinned bool       `json:"pinned,omitempty"`
	Place  savedPlace `json:"place"`
}

// savedPlace is the place a tab read at: the page and the point on it, and
// the view modes that shape its page layout.
type savedPlace struct {
	Page        int     `json:"page"`
	Fraction    float32 `json:"fraction,omitempty"`
	Edge        float32 `json:"edge,omitempty"`
	Zoom        float32 `json:"zoom"`
	Fit         pdf.Fit `json:"fit"`
	Rotation    int     `json:"rotation"`
	PagesPerRow int     `json:"pagesPerRow"`
}

// sessionSnapshot describes the window as it is now, for the next launch.
func (d *demo) sessionSnapshot() savedSession {
	var opened []savedOpenedItem
	for _, item := range d.openedItems.Peek() {
		opened = append(opened, savedOpenedItem{Path: item.path, Dir: item.isDir})
	}
	s := savedSession{
		Version:           sessionVersion,
		Active:            d.active.Peek(),
		Panel:             d.panel.Peek(),
		PanelWidth:        d.panelWidth.Peek(),
		SidebarPane:       d.sidebarPane.Peek(),
		Split:             d.splitOn.Peek(),
		SplitTab:          -1,
		SplitWidth:        d.splitWidth.Peek(),
		SplitHeaderHidden: d.splitHeaderHidden.Peek(),
		ToolbarHidden:     d.toolbarHidden.Peek(),
		SidebarHidden:     d.sidebarHidden.Peek(),
		Documents:         slices.Clone(d.documents.Peek()),
		Expanded:          d.folderExpanded.PeekKeys(),
		Opened:            opened,
	}
	for i, t := range d.tabs.Peek() {
		place := d.places[t.id]
		s.Tabs = append(s.Tabs, savedTab{
			Path:   t.path,
			Pinned: d.pinned.PeekHas(t.id),
			Place: savedPlace{
				Page:        place.page,
				Fraction:    place.fraction,
				Edge:        place.edge,
				Zoom:        place.zoom,
				Fit:         place.fit,
				Rotation:    place.rotation,
				PagesPerRow: place.pagesPerRow,
			},
		})
		if d.splitTab.Peek() == t.id {
			s.SplitTab = i
		}
	}
	return s
}

// applySession puts a saved session's tabs and layout into a fresh window and
// reports whether it restored any tab. Tabs whose file is gone are left out,
// and so is the embedded sample: it opened once on the first launch after an
// installation and does not come back through a session. The chosen index
// follows the tab it named or the first that remains.
func (d *demo) applySession(s savedSession) bool {
	if s.Version != sessionVersion || len(s.Tabs) == 0 {
		return false
	}
	tabs := make([]tab, 0, len(s.Tabs))
	newIndex := make([]int, len(s.Tabs))
	seen := map[string]bool{}
	for i, st := range s.Tabs {
		newIndex[i] = -1
		if st.Path == "" {
			continue
		}
		if info, err := os.Stat(st.Path); err != nil || info.IsDir() {
			continue
		}
		if seen[st.Path] {
			continue
		}
		seen[st.Path] = true
		d.tabSeq++
		t := newTab(d.tabSeq, st.Path)
		newIndex[i] = len(tabs)
		tabs = append(tabs, t)
		d.places[t.id] = tabPlace{
			page: st.Place.Page, fraction: st.Place.Fraction, edge: st.Place.Edge,
			zoom: st.Place.Zoom, fit: st.Place.Fit, rotation: st.Place.Rotation, pagesPerRow: st.Place.PagesPerRow,
		}
		if st.Pinned {
			d.pinned.Add(t.id)
		}
	}
	if len(tabs) == 0 {
		return false
	}
	d.tabs.Set(tabs)

	active := s.Active
	if active < 0 || active >= len(newIndex) || newIndex[active] < 0 {
		active = -1
		for i := range newIndex {
			if newIndex[i] >= 0 {
				active = i
				break
			}
		}
	}
	if active < 0 {
		return false
	}
	d.active.Set(newIndex[active])

	split := false
	if s.Split && s.SplitTab >= 0 && s.SplitTab < len(newIndex) && newIndex[s.SplitTab] >= 0 {
		split = true
		d.splitTab.Set(tabs[newIndex[s.SplitTab]].id)
		d.splitOn.Set(true)
		d.loadSplit()
	}
	if s.PanelWidth >= panelMinWidth && s.PanelWidth <= panelMaxWidth {
		d.panelWidth.Set(s.PanelWidth)
	}
	if s.Panel <= panelAnnotations {
		d.panel.Set(s.Panel)
	}
	if s.SplitWidth > 0 && s.SplitWidth < 100 {
		d.splitWidth.Set(s.SplitWidth)
	}
	d.splitHeaderHidden.Set(s.SplitHeaderHidden)
	d.toolbarHidden.Set(s.ToolbarHidden)
	d.sidebarHidden.Set(s.SidebarHidden)
	if split && s.SidebarPane == readerSplit {
		d.sidebarPane.Set(readerSplit)
	}
	// Sessions saved before duplicate opens were dropped can still hold the
	// same path more than once; keep only its latest entry on restore.
	docs := uniqueDocuments(s.Documents)
	for _, t := range tabs {
		if t.path != "" && !slices.Contains(docs, t.path) {
			docs = append(docs, t.path)
		}
	}
	d.documents.Set(docs)
	// The Files panel lists the opened items in opening order. A session saved
	// before the panel listed every item has only its single explored folder,
	// migrated as its opened documents above that folder's tree, the order the
	// older Files panel showed.
	var opened []openedItem
	if len(s.Opened) > 0 {
		for _, item := range s.Opened {
			if item.Path != "" {
				opened = appendOpenedItem(opened, openedItem{path: item.Path, isDir: item.Dir})
			}
		}
	} else {
		for _, path := range docs {
			if path != "" {
				opened = appendOpenedItem(opened, openedItem{path: path})
			}
		}
		if s.Root != "" {
			opened = appendOpenedItem(opened, openedItem{path: s.Root, isDir: true})
		}
	}
	d.openedItems.Set(opened)
	d.folderExpanded.Clear()
	for _, dir := range s.Expanded {
		if dir != "" {
			d.folderExpanded.Add(dir)
		}
	}
	return true
}

// restoreSession opens the tabs and layout the last run saved. It reports
// whether there was a session to restore; a first run, a session without a
// restorable tab and a launch with session restore turned off reach the
// sample branch, which opens the embedded sample once and never again (see
// openSampleOnce). Every opened folder tree is read, without expanding a
// tree the user had folded.
func (d *demo) restoreSession() bool {
	if !d.sessionRestore.Peek() {
		return false
	}
	var s savedSession
	if !readSessionPreference(&s) || !d.applySession(s) {
		return false
	}
	d.loadOpenedFolders()
	return true
}

// sampleShown and rememberSampleShown read and write the mark that this
// installation has opened the sample once. They are variables so tests can
// stand in for the preferences store.
var (
	sampleShown = func() bool {
		var shown bool
		return preferences.Get(samplePreference, &shown) && shown
	}
	rememberSampleShown = func() {
		if err := preferences.Set(samplePreference, true); err != nil {
			log.Printf("GoGoPDF: remember the sample: %v", err)
		}
	}
)

// openSampleOnce opens the embedded sample and records that it has been
// shown. It runs when no session was restored: on the first launch after an
// installation the mark is absent and the sample opens; every later launch
// finds the mark and starts with an empty window instead.
func (d *demo) openSampleOnce() {
	if sampleShown() {
		return
	}
	d.openPath("", "")
	rememberSampleShown()
}

// saveSession keeps the window's tabs, chosen tab and layout for the next
// launch, unless session restore is turned off. It runs on the window thread
// while the viewer still shows its document, so the shown tab's place is taken
// from the view itself.
func (d *demo) saveSession() {
	if !d.sessionRestore.Peek() {
		return
	}
	if d.viewer != nil && d.openTab != 0 {
		if state := d.viewer.State(); state.DisplayedGeneration != 0 && state.DisplayedGeneration == d.openGeneration {
			d.rememberTabPlace(state)
		}
	}
	if err := writeSessionPreference(d.sessionSnapshot()); err != nil {
		log.Printf("GoGoPDF: save session: %v", err)
	}
}

// setSessionRestore applies whether launches restore the last session and
// closures save it, and keeps the choice. Turning it off also removes any
// session already saved so re-enabling later cannot restore a stale one.
func (d *demo) setSessionRestore(on bool) {
	d.sessionRestore.Set(on)
	rememberSessionRestore(on)
	if !on {
		if err := clearSessionPreference(); err != nil {
			log.Printf("GoGoPDF: clear session: %v", err)
		}
	}
}

// placeStart is where a load starts for a tab's saved place: the page, made
// zero-based for pdf.Position, and the point on it.
func placeStart(place tabPlace) pdf.Position {
	if place.page < 1 {
		return pdf.Position{}
	}
	return pdf.Position{Page: place.page - 1, Fraction: place.fraction, Edge: place.edge}
}
