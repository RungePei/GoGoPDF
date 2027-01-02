package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

const (
	// annotationSaveDelay is how long an annotation change waits before the
	// companion file is written: dragging a slider or typing a comment
	// produces many changes in a row.
	annotationSaveDelay = 600 * time.Millisecond
	// annotationStylesPreference is the preferences key the per-type default
	// annotation styles are kept under.
	annotationStylesPreference = "annotation-styles"
	// annotationBarHeight is the annotation bar's row height: a control plus
	// its top and bottom padding, the floating chrome reserves this much room
	// while annotation mode is on.
	annotationBarHeight = toolbarHeight
)

// annotSession is the annotation state of one open tab. It owns the tab's
// annotation list and undo history, so tabs never share history, and the
// companion store state of the document the tab shows. All fields are read
// and written on the window thread.
type annotSession struct {
	tab       uint64
	path      string
	epoch     uint64
	started   bool
	pageCount int
	// viewerGens records the document generation each viewer showed when it
	// was last attached: a viewer showing a newer generation is loading the
	// tab's document again, and starts the session anew.
	viewerGens map[*pdf.Viewer]uint64

	ref      annot.DocumentRef
	doc      *annot.Document
	ready    bool
	storeErr error
	fpErr    error
	// fingerprintFile is a companion file that belongs to another version of
	// the PDF and waits for the user's keep-or-discard answer.
	fingerprintFile *annot.File

	geometries      map[int]annot.PageGeometry
	geomRequested   bool
	native          []annot.NativeAnnotation
	nativeRequested bool

	pendingSave bool
	saveTimer   *time.Timer
	saveErr     string
	notice      string
}

// canSave reports whether the session's annotations may be written to its
// companion file. The embedded sample has no path, a companion file that
// could not be read is left untouched, and a fingerprint mismatch waits for
// the user's answer.
func (s *annotSession) canSave() bool {
	return s != nil && s.path != "" && s.ready && s.doc != nil &&
		s.storeErr == nil && s.fpErr == nil && s.fingerprintFile == nil
}

// annotFingerprintAsk is the open prompt asking whether the annotations of a
// companion file saved for another version of the document are kept.
type annotFingerprintAsk struct {
	tab      uint64
	file     *annot.File
	resolved bool
}

// annotClearAllAsk is a pending request to delete all GoGoPDF annotations of
// one tab's document after a second confirmation. tab pins the target session
// in case the tab the sidebar follows changes while the prompt is open, and
// count is the number shown in the prompt when it opened.
type annotClearAllAsk struct {
	tab   uint64
	count int
}

// annotExportState is the outcome of exporting annotations as native PDF
// annotations into a copy: the report, or the error text.
type annotExportState struct {
	Destination string
	Report      pdf.NativeExportReport
	Err         string
}

// savedAnnotationStyles returns the default style of each annotation type:
// the domain defaults, replaced by the choices earlier runs stored.
func savedAnnotationStyles() map[annot.Type]annot.Style {
	styles := make(map[annot.Type]annot.Style, len(annot.AllTypes))
	for _, t := range annot.AllTypes {
		styles[t] = annot.DefaultStyle(t)
	}
	var stored map[annot.Type]annot.Style
	if !preferences.Get(annotationStylesPreference, &stored) {
		return styles
	}
	for t, st := range stored {
		if !t.Valid() || st.Color == (annot.Color{}) || st.Opacity < 0 || st.Opacity > 1 || st.Width < 0 {
			continue
		}
		styles[t] = st
	}
	return styles
}

// rememberAnnotationStyles keeps the per-type default styles for the next
// launches. Tests replace it to observe the choice without writing the
// user's preferences.
var rememberAnnotationStyles = func(styles map[annot.Type]annot.Style) {
	_ = preferences.Set(annotationStylesPreference, styles)
}

// saveAnnotationStyles keeps the per-type default styles for the next launches.
func (d *demo) saveAnnotationStyles() {
	if !d.annotInit {
		return
	}
	rememberAnnotationStyles(d.annotStyles)
}

// annotationTab resolves the tab a viewer's annotation callback belongs to:
// a tab's own viewer passes its id, the split viewer passes zero and follows
// the tab the split pane shows.
func (d *demo) annotationTab(tab uint64) uint64 {
	if tab == 0 {
		return d.splitTab.Peek()
	}
	return tab
}

// annotSessionFor returns the annotation session of a tab, or nil.
func (d *demo) annotSessionFor(tab uint64) *annotSession {
	if tab == 0 {
		return nil
	}
	return d.annotSessions[tab]
}

// annotSidebarSession is the annotation session of the tab the sidebar follows.
func (d *demo) annotSidebarSession() *annotSession {
	return d.annotSessionFor(d.sidebarTabID())
}

// annotAnyViewer returns the viewer that holds the document of a tab: the
// tab's own viewer when it has one, else the split viewer when the split pane
// shows the tab.
func (d *demo) annotAnyViewer(tab uint64) *pdf.Viewer {
	if tab == 0 {
		return nil
	}
	if v := d.viewers[tab]; v != nil {
		return v
	}
	if d.splitViewer != nil && d.splitTab.Peek() == tab {
		return d.splitViewer
	}
	return nil
}

// annotViewersFor lists the viewers on screen that show a tab's document.
func (d *demo) annotViewersFor(tab uint64) []*pdf.Viewer {
	if tab == 0 {
		return nil
	}
	var out []*pdf.Viewer
	if v := d.viewers[tab]; v != nil && d.viewer == v {
		out = append(out, v)
	}
	if d.splitViewer != nil && d.splitOn.Peek() && d.splitTab.Peek() == tab {
		out = append(out, d.splitViewer)
	}
	return out
}

// allAnnotViewers lists every live viewer of the window, whether shown or not.
func (d *demo) allAnnotViewers() []*pdf.Viewer {
	out := make([]*pdf.Viewer, 0, len(d.viewers)+1)
	for _, v := range d.viewers {
		out = append(out, v)
	}
	if d.splitViewer != nil {
		out = append(out, d.splitViewer)
	}
	return out
}

// viewerTab is the tab a viewer shows, or zero.
func (d *demo) viewerTab(v *pdf.Viewer) uint64 {
	if v == nil {
		return 0
	}
	if v == d.splitViewer {
		return d.splitTab.Peek()
	}
	for id, tv := range d.viewers {
		if tv == v {
			return id
		}
	}
	return 0
}

// annotationsChanged follows a reading pane's document state and attaches the
// tab's annotation session to the pane's viewer when a document shows.
func (d *demo) annotationsChanged(pane readerPane, state pdf.State) {
	if state.DisplayedGeneration == 0 {
		return
	}
	var tab uint64
	var viewer *pdf.Viewer
	if pane == readerSplit {
		tab, viewer = d.splitTab.Peek(), d.splitViewer
	} else {
		tab, viewer = d.openTab, d.viewer
	}
	if tab == 0 || viewer == nil {
		return
	}
	d.annotAttach(tab, viewer, state)
}

// annotAttach makes sure the session of tab has started for the document
// viewer displays, and hands the viewer the session's annotations, geometry
// and the window's annotation mode.
func (d *demo) annotAttach(tab uint64, viewer *pdf.Viewer, state pdf.State) {
	t, i := d.tabByID(tab)
	if i < 0 {
		return
	}
	s := d.annotSessions[tab]
	if s == nil {
		s = &annotSession{
			tab: tab, path: t.path,
			ref:        annot.DocumentRef{Name: documentTitle(t.path)},
			viewerGens: map[*pdf.Viewer]uint64{},
		}
		d.annotSessions[tab] = s
	}
	if s.viewerGens == nil {
		s.viewerGens = map[*pdf.Viewer]uint64{}
	}
	gen := state.DisplayedGeneration
	prev, seen := s.viewerGens[viewer]
	fresh := !seen || prev != gen
	if fresh || (!s.started && !state.Loading) {
		// A viewer that shows a newer generation loaded the tab's document
		// again; a viewer seen for the first time shows the session's
		// document, which it receives below. A load in flight is waited for.
		if seen || !state.Loading {
			d.annotRestart(s, state)
		}
		s.viewerGens[viewer] = gen
	}
	// Push on every attach: a session may have prepared or changed its
	// annotations while this viewer's tab was hidden.
	d.annotPushViewer(viewer, s)
	if state.Loading || !s.started {
		return
	}
	d.annotRequestGeometry(s)
	d.annotRequestNative(s)
}

// annotRestart begins the annotation state of a freshly loaded document of
// the session's tab: pending saves are flushed first, then the companion file
// is read again for the document's fingerprint.
func (d *demo) annotRestart(s *annotSession, state pdf.State) {
	d.annotFlush(s)
	s.epoch++
	s.started = true
	s.pageCount = state.PageCount
	s.ref = annot.DocumentRef{Name: documentTitle(s.path), Pages: state.PageCount}
	s.doc = nil
	s.ready = false
	s.storeErr = nil
	s.fpErr = nil
	s.fingerprintFile = nil
	s.geometries = nil
	s.geomRequested = false
	s.native = nil
	s.nativeRequested = false
	s.pendingSave = false
	s.saveErr = ""
	s.notice = ""
	d.annotStart(s)
}

// annotStart computes the document's content fingerprint off the window
// thread and then prepares the session's annotation document.
func (d *demo) annotStart(s *annotSession) {
	epoch := s.epoch
	if s.path == "" {
		d.annotPrepare(s, epoch, annot.FingerprintBytes(sampleBytes()), nil)
		return
	}
	path, window := s.path, d.window
	if window == nil {
		fp, err := annot.FingerprintFile(path)
		d.annotPrepare(s, epoch, fp, err)
		return
	}
	tab := s.tab
	go func() {
		fp, err := annot.FingerprintFile(path)
		window.Update(func() {
			if d.annotSessions[tab] != s || s.epoch != epoch {
				return
			}
			d.annotPrepare(s, epoch, fp, err)
		})
	}()
}

// annotPrepare loads the companion file of the session's document under its
// fingerprint and starts the session's annotation document.
func (d *demo) annotPrepare(s *annotSession, epoch uint64, fp string, fpErr error) {
	if d.annotSessions[s.tab] != s || s.epoch != epoch {
		return
	}
	if fpErr != nil {
		s.fpErr = fpErr
		s.doc = annot.NewDocument(nil)
		s.ready = true
		d.annotPush(s)
		d.annotBump()
		return
	}
	s.ref.Fingerprint = fp
	if s.path == "" {
		s.doc = annot.NewDocument(nil)
		s.ready = true
		d.annotPush(s)
		d.annotBump()
		return
	}
	file, err := annot.Load(s.path, fp)
	switch {
	case err == nil:
		s.doc = annot.NewDocument(file.Annotations)
	case errors.Is(err, os.ErrNotExist):
		s.doc = d.recoverAnnotations(s, fp)
	case errors.Is(err, annot.ErrFingerprint) && file != nil:
		// The companion file belongs to another version of the PDF: ask
		// before using or replacing it.
		s.doc = annot.NewDocument(nil)
		s.fingerprintFile = file
	default:
		// A corrupt file, one from a newer version or one that cannot be
		// read is left untouched; annotations of this session are not saved
		// over it.
		s.storeErr = err
		s.doc = annot.NewDocument(nil)
	}
	s.ready = true
	d.annotPush(s)
	d.annotBump()
	if s.pendingSave {
		d.annotFlush(s)
	}
	if s.fingerprintFile != nil {
		d.annotationShowFingerprintPrompt()
	}
	d.annotRequestNative(s)
}

// recoverAnnotations looks for the annotations of a PDF that was moved or
// renamed: a companion file in the same folder that carries the document's
// fingerprint belongs to it. When one is found its annotations load and are
// saved at the PDF's new path.
func (d *demo) recoverAnnotations(s *annotSession, fp string) *annot.Document {
	found, err := annot.FindByFingerprint(filepath.Dir(s.path), fp)
	if err != nil {
		return annot.NewDocument(nil)
	}
	file, err := annot.LoadFrom(found, fp)
	if err != nil {
		return annot.NewDocument(nil)
	}
	s.pendingSave = true
	s.notice = locales.AnnotationRestored(filepath.Base(found))
	return annot.NewDocument(file.Annotations)
}

// annotationShowFingerprintPrompt opens the keep-or-discard prompt for the
// first session whose companion file belongs to another version, unless a
// prompt is open already.
func (d *demo) annotationShowFingerprintPrompt() {
	if d.annotFingerprint.Peek() != nil {
		return
	}
	tabs := make([]uint64, 0, len(d.annotSessions))
	for tab := range d.annotSessions {
		tabs = append(tabs, tab)
	}
	// Visit tabs in opening order, so the prompt is deterministic.
	for _, t := range d.tabs.Peek() {
		if !slices.Contains(tabs, t.id) {
			continue
		}
		if s := d.annotSessions[t.id]; s != nil && s.fingerprintFile != nil {
			d.annotFingerprint.Set(&annotFingerprintAsk{tab: t.id, file: s.fingerprintFile})
			return
		}
	}
}

// annotationResolveFingerprint answers the fingerprint prompt: keep loads the
// companion's annotations and saves them under the current fingerprint,
// discard starts the document with no annotations.
func (d *demo) annotationResolveFingerprint(ask *annotFingerprintAsk, keep bool) {
	if ask == nil || ask.resolved {
		return
	}
	ask.resolved = true
	s := d.annotSessions[ask.tab]
	if s != nil && s.fingerprintFile == ask.file {
		s.fingerprintFile = nil
		if keep && s.doc != nil && ask.file != nil {
			s.doc.Replace(ask.file.Annotations)
			s.pendingSave = true
			d.annotChanged(s)
		} else {
			d.annotBump()
		}
	}
	if d.annotFingerprint.Peek() == ask {
		d.annotFingerprint.Set(nil)
	}
	d.annotationShowFingerprintPrompt()
}

// annotationFingerprintDismissed treats closing the prompt without a choice
// as discarding the annotations of the other version.
func (d *demo) annotationFingerprintDismissed(ask *annotFingerprintAsk) {
	if ask == nil || ask.resolved {
		return
	}
	d.annotationResolveFingerprint(ask, false)
}

// annotRequestGeometry reads the coordinate frame of every page of the
// session's document once and hands it to the viewers that show it.
func (d *demo) annotRequestGeometry(s *annotSession) {
	if s == nil || s.geomRequested {
		return
	}
	viewer := d.annotAnyViewer(s.tab)
	if viewer == nil {
		return
	}
	epoch := s.epoch
	id := viewer.ReadPageGeometries(d.ctx, func(res pdf.PageGeometriesResult) {
		if d.annotSessions[s.tab] != s || s.epoch != epoch {
			return
		}
		s.geomRequested = true
		if res.Err != nil {
			return
		}
		s.geometries = res.Geometries
		for _, v := range d.annotViewersFor(s.tab) {
			v.SetPageGeometries(res.Geometries)
		}
		d.annotPush(s)
		d.annotBump()
	})
	if id != 0 {
		s.geomRequested = true
	}
}

// annotRequestNative reads the annotations stored in the PDF itself once for
// the displayed document, for the annotations panel's native section.
func (d *demo) annotRequestNative(s *annotSession) {
	if s == nil || !s.ready || s.nativeRequested {
		return
	}
	viewer := d.annotAnyViewer(s.tab)
	if viewer == nil {
		return
	}
	epoch := s.epoch
	id := viewer.ReadNativeAnnotations(d.ctx, func(res pdf.NativeAnnotationsResult) {
		if d.annotSessions[s.tab] != s || s.epoch != epoch {
			return
		}
		s.nativeRequested = true
		if res.Err != nil {
			return
		}
		s.native = res.Annotations
		d.annotBump()
	})
	if id != 0 {
		s.nativeRequested = true
	}
}

// annotMode is the viewer annotation mode of the window: annotation mode is
// one window-wide switch, and the active creation tool brings its type's
// default style.
func (d *demo) annotMode() pdf.AnnotationMode {
	mode := pdf.AnnotationMode{Active: d.annotOn.Peek()}
	if !mode.Active {
		return mode
	}
	if t := annot.Type(d.annotTool.Peek()); t.Valid() {
		mode.Tool = t
		mode.Style = d.annotStyles[t]
	}
	return mode
}

// annotPush hands a session's annotations to every viewer on screen that
// shows its tab.
func (d *demo) annotPush(s *annotSession) {
	if s == nil || !s.ready || s.doc == nil {
		return
	}
	list := s.doc.List()
	for _, v := range d.annotViewersFor(s.tab) {
		v.SetAnnotations(list)
	}
}

// annotPushViewer hands a session's geometry, annotations, the window's mode
// and hidden state to one viewer.
func (d *demo) annotPushViewer(v *pdf.Viewer, s *annotSession) {
	if v == nil {
		return
	}
	if s != nil && s.ready && s.doc != nil {
		if len(s.geometries) > 0 {
			v.SetPageGeometries(s.geometries)
		}
		v.SetAnnotations(s.doc.List())
	}
	v.SetAnnotationMode(d.annotMode())
	v.SetAnnotationsHidden(d.annotHidden.Peek())
}

// annotPushMode hands the window's annotation mode and hidden state to every
// live viewer.
func (d *demo) annotPushMode() {
	mode, hidden := d.annotMode(), d.annotHidden.Peek()
	for _, v := range d.allAnnotViewers() {
		v.SetAnnotationMode(mode)
		v.SetAnnotationsHidden(hidden)
	}
}

// annotChanged publishes a session's changed annotations to the viewers, the
// panels and the companion store's debounced save.
func (d *demo) annotChanged(s *annotSession) {
	if s == nil {
		return
	}
	d.annotPush(s)
	d.annotBump()
	d.annotScheduleSave(s)
}

// annotBump signals that the annotation state the panels show has changed and
// keeps the selection in step with the viewer the sidebar follows.
func (d *demo) annotBump() {
	d.annotRev.Set(d.annotRev.Peek() + 1)
	d.annotSyncSelection()
}

// annotSyncSelection copies the sidebar viewer's current selection into the
// selection signal and refreshes the style controls.
func (d *demo) annotSyncSelection() {
	v := d.sidebarViewer()
	selected := ""
	if v != nil {
		selected = v.AnnotationState().Selected
	}
	if d.annotSelected.Peek() != selected {
		d.annotSelected.Set(selected)
		d.annotSyncStyleControls()
	}
}

// annotScheduleSave arms the debounced write of a session's companion file.
func (d *demo) annotScheduleSave(s *annotSession) {
	if s == nil || !s.canSave() || s.doc == nil || (!s.doc.Dirty() && !s.pendingSave) {
		return
	}
	window := d.window
	if window == nil || d.ctx == nil {
		d.annotFlush(s)
		return
	}
	if s.saveTimer != nil {
		s.saveTimer.Reset(annotationSaveDelay)
		return
	}
	tab := s.tab
	s.saveTimer = time.AfterFunc(annotationSaveDelay, func() {
		if d.ctx.Err() != nil {
			return
		}
		window.Update(func() {
			if d.ctx.Err() != nil {
				return
			}
			d.annotFlush(d.annotSessions[tab])
		})
	})
}

// annotFlush writes a session's pending companion file now, or the change it
// holds since the last save. The write is atomic and leaves the PDF untouched.
func (d *demo) annotFlush(s *annotSession) {
	if s == nil {
		return
	}
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	if !s.canSave() {
		s.pendingSave = false
		return
	}
	if s.doc == nil || (!s.doc.Dirty() && !s.pendingSave) {
		return
	}
	s.pendingSave = false
	file := s.doc.File(s.ref)
	if err := annot.Save(s.path, &file); err != nil {
		s.saveErr = err.Error()
	} else {
		s.saveErr = ""
		s.doc.MarkSaved()
	}
	if !d.closing {
		d.annotBump()
	}
}

// dropAnnotations flushes and forgets the annotation session of a closed tab.
func (d *demo) dropAnnotations(tab uint64) {
	s := d.annotSessions[tab]
	if s == nil {
		return
	}
	d.annotFlush(s)
	delete(d.annotSessions, tab)
	if d.annotEditTab == tab {
		d.annotEdit.Set("")
	}
	if ask := d.annotClearAll.Peek(); ask != nil && ask.tab == tab {
		d.annotClearAll.Set(nil)
	}
	if ask := d.annotFingerprint.Peek(); ask != nil && ask.tab == tab {
		ask.resolved = true
		d.annotFingerprint.Set(nil)
		d.annotationShowFingerprintPrompt()
	}
	d.annotBump()
}

// closeAnnotations writes every pending companion file as the window closes.
func (d *demo) closeAnnotations() {
	d.closing = true
	for _, s := range d.annotSessions {
		d.annotFlush(s)
	}
}

// toggleAnnotationMode turns annotation mode on or off.
func (d *demo) toggleAnnotationMode() {
	d.setAnnotMode(!d.annotOn.Peek())
}

// setAnnotMode switches annotation mode. Leaving it drops the creation tool
// and the selection, so pointer input edits text and follows links again.
func (d *demo) setAnnotMode(on bool) {
	if d.annotOn.Peek() == on {
		return
	}
	d.annotOn.Set(on)
	if !on {
		d.annotTool.Set("")
	}
	d.annotSelected.Set("")
	for _, v := range d.allAnnotViewers() {
		v.SelectAnnotation("")
	}
	d.annotSyncStyleControls()
	d.annotPushMode()
	d.annotBump()
}

// chooseAnnotationTool selects the creation tool, or the select tool when
// tool is empty, and turns annotation mode on for a creation tool.
func (d *demo) chooseAnnotationTool(tool string) {
	if tool != "" && !annot.Type(tool).Valid() {
		return
	}
	if tool != "" && !d.annotOn.Peek() {
		d.annotOn.Set(true)
	}
	d.annotTool.Set(tool)
	d.annotSelected.Set("")
	for _, v := range d.allAnnotViewers() {
		v.SelectAnnotation("")
	}
	d.annotSyncStyleControls()
	d.annotPushMode()
	d.annotBump()
}

// annotationExit leaves the active creation tool for the select tool, and the
// select tool for reading mode.
func (d *demo) annotationExit() {
	if d.annotTool.Peek() != "" {
		d.chooseAnnotationTool("")
		return
	}
	d.setAnnotMode(false)
}

// annotationEscapeShortcut runs the Escape key when the focus is outside the
// viewer: a focused viewer, a dialog and a flyout take Escape themselves.
func (d *demo) annotationEscapeShortcut() {
	if !d.annotOn.Peek() || d.annotationTextInputFocused() {
		return
	}
	if d.annotEdit.Peek() != "" || d.annotColorOpen.Peek() || d.annotExport.Peek() != nil || d.annotFingerprint.Peek() != nil {
		return
	}
	if d.annotSelected.Peek() != "" {
		d.annotClearSelection()
		return
	}
	d.annotationExit()
}

// annotClearSelection drops the annotation selection and returns the style
// controls to the active tool's default style.
func (d *demo) annotClearSelection() {
	d.annotSelected.Set("")
	for _, v := range d.allAnnotViewers() {
		v.SelectAnnotation("")
	}
	d.annotSyncStyleControls()
	d.annotBump()
}

// annotationCreated stores a new annotation drawn by a viewer and selects it.
func (d *demo) annotationCreated(tab uint64, a annot.Annotation) {
	s := d.annotSessionFor(d.annotationTab(tab))
	if s == nil || s.doc == nil {
		return
	}
	added, err := s.doc.Add(a)
	if err != nil {
		return
	}
	d.annotChanged(s)
	d.annotSelect(s.tab, added.ID)
	if added.Type == annot.TextNote {
		// A new note exists to be written: open its editor right away.
		d.openAnnotationEdit(s.tab, added.ID)
	}
}

// annotationUpdated stores an annotation moved or resized by a viewer.
func (d *demo) annotationUpdated(tab uint64, a annot.Annotation) {
	s := d.annotSessionFor(d.annotationTab(tab))
	if s == nil || s.doc == nil {
		return
	}
	if err := s.doc.Update(a); err != nil {
		// Put the stored state back over the viewer's preview.
		d.annotPush(s)
		return
	}
	d.annotChanged(s)
}

// annotationDeleted removes the annotation a viewer's Delete key asked for.
func (d *demo) annotationDeleted(tab uint64, id string) {
	d.annotationDelete(d.annotationTab(tab), id)
}

// annotationDelete removes one annotation of a tab.
func (d *demo) annotationDelete(tab uint64, id string) {
	s := d.annotSessionFor(tab)
	if s == nil || s.doc == nil {
		return
	}
	if s.doc.Delete(id) {
		d.annotChanged(s)
	}
}

// annotationClearAllDisabled reports whether the annotations panel has no
// loaded GoGoPDF annotations that its delete-all button could remove. It reads
// the signals of the tab the sidebar follows and annotRev so reactive
// bindings re-evaluate whenever the session's count changes.
func (d *demo) annotationClearAllDisabled() bool {
	_ = d.annotRev.Get()
	_ = d.active.Get()
	_ = d.splitTab.Get()
	_ = d.sidebarPane.Get()
	sess := d.annotSidebarSession()
	return sess == nil || sess.doc == nil || !sess.ready || sess.doc.Count() == 0
}

// askAnnotationClearAll opens the second-confirmation prompt for deleting all
// GoGoPDF annotations of the session the sidebar follows.
func (d *demo) askAnnotationClearAll() {
	if d.annotationClearAllDisabled() {
		return
	}
	sess := d.annotSidebarSession()
	d.annotClearAll.Set(&annotClearAllAsk{tab: sess.tab, count: sess.doc.Count()})
}

// confirmAnnotationClearAll deletes all GoGoPDF annotations of the asked
// session as one undo step, closes any comment editor of that tab without
// saving, clears the selection and writes the companion file immediately.
// Native annotations embedded in the PDF itself are never part of this list.
func (d *demo) confirmAnnotationClearAll() {
	ask := d.annotClearAll.Peek()
	if ask == nil {
		return
	}
	d.annotClearAll.Set(nil)
	s := d.annotSessionFor(ask.tab)
	if s == nil || s.doc == nil || !s.doc.Clear() {
		return
	}
	if d.annotEditTab == s.tab {
		d.annotEdit.Set("")
	}
	d.annotClearSelection()
	d.annotChanged(s)
	d.annotFlush(s)
}

// annotationEditRequested opens the comment editor of an annotation, from a
// text note's double click or the annotations panel.
func (d *demo) annotationEditRequested(tab uint64, id string) {
	d.openAnnotationEdit(d.annotationTab(tab), id)
}

// openAnnotationEdit shows the comment editor of an annotation.
func (d *demo) openAnnotationEdit(tab uint64, id string) {
	s := d.annotSessionFor(tab)
	if s == nil || s.doc == nil {
		return
	}
	a, ok := s.doc.Get(id)
	if !ok {
		return
	}
	d.annotEditTab = tab
	d.annotEditText.Set(a.Content)
	d.annotEdit.Set(id)
}

// saveAnnotationEdit stores the comment typed in the editor and closes it.
func (d *demo) saveAnnotationEdit(id string) {
	d.saveAnnotationEditFor(d.annotEditTab, id)
}

// saveAnnotationEditFor commits the comment of an editor opened for tab and
// id, then drops the selection frame and flushes the companion save.
func (d *demo) saveAnnotationEditFor(tab uint64, id string) {
	d.annotEdit.Set("")
	s := d.annotSessionFor(tab)
	if s != nil && s.doc != nil {
		if _, ok := s.doc.SetContent(id, d.annotEditText.Peek()); ok {
			d.annotChanged(s)
		}
	}
	d.annotClearSelection()
	d.annotFlush(s)
}

// annotationSelected follows a viewer's selection change. Dropping the
// selection finishes the edit, so pending changes are saved immediately.
func (d *demo) annotationSelected(tab uint64, id string) {
	d.annotSelected.Set(id)
	d.annotSyncStyleControls()
	if id == "" {
		d.annotFlush(d.annotSessionFor(d.annotationTab(tab)))
	}
}

// annotSelect selects an annotation on the viewer of the sidebar's pane when
// it shows the tab, else on the first viewer that does.
func (d *demo) annotSelect(tab uint64, id string) bool {
	if v := d.sidebarViewer(); v != nil && d.viewerTab(v) == tab {
		if v.SelectAnnotation(id) {
			d.annotSelected.Set(id)
			d.annotSyncStyleControls()
			return true
		}
	}
	for _, v := range d.annotViewersFor(tab) {
		if v.SelectAnnotation(id) {
			d.annotSelected.Set(id)
			d.annotSyncStyleControls()
			return true
		}
	}
	return false
}

// annotReveal selects an annotation on the viewer of the sidebar's pane and
// centres it in the viewport, else picks the first viewer that shows the tab.
func (d *demo) annotReveal(tab uint64, id string) bool {
	if v := d.sidebarViewer(); v != nil && d.viewerTab(v) == tab {
		if v.RevealAnnotation(id) {
			d.annotSelected.Set(id)
			d.annotSyncStyleControls()
			return true
		}
	}
	for _, v := range d.annotViewersFor(tab) {
		if v.RevealAnnotation(id) {
			d.annotSelected.Set(id)
			d.annotSyncStyleControls()
			return true
		}
	}
	return false
}

// annotationGoTo reveals an annotation of the tab in the sidebar's pane,
// centred in the viewport, and selects it.
func (d *demo) annotationGoTo(tab uint64, id string) {
	if s := d.annotSessionFor(tab); s == nil || s.doc == nil {
		return
	}
	d.annotReveal(tab, id)
}

// annotationUndo undoes the last change of the tab the sidebar follows.
func (d *demo) annotationUndo() {
	s := d.annotSidebarSession()
	if s == nil || s.doc == nil || !s.doc.CanUndo() {
		return
	}
	if s.doc.Undo() {
		d.annotationHistoryApplied(s)
	}
}

// annotationRedo redoes the last undone change of the tab the sidebar follows.
func (d *demo) annotationRedo() {
	s := d.annotSidebarSession()
	if s == nil || s.doc == nil || !s.doc.CanRedo() {
		return
	}
	if s.doc.Redo() {
		d.annotationHistoryApplied(s)
	}
}

// annotationTextInputFocused reports whether a text field of the shell has
// the focus, so the undo and redo shortcuts leave those keys to the field.
func (d *demo) annotationTextInputFocused() bool {
	for _, f := range []*ui.TextInputElement{d.pageField, d.zoomField, d.findField, d.annotSearchField} {
		if f != nil && f.Focused() {
			return true
		}
	}
	return false
}

// annotationUndoShortcut is the window's undo shortcut: it leaves text fields
// their own undo.
func (d *demo) annotationUndoShortcut() {
	if d.annotationTextInputFocused() {
		return
	}
	d.annotationUndo()
}

// annotationRedoShortcut is the window's redo shortcut: it leaves text fields
// their own redo.
func (d *demo) annotationRedoShortcut() {
	if d.annotationTextInputFocused() {
		return
	}
	d.annotationRedo()
}

// annotationHistoryApplied publishes a document after undo or redo. A
// selection of an annotation the step removed is cleared.
func (d *demo) annotationHistoryApplied(s *annotSession) {
	if id := d.annotSelected.Peek(); id != "" && s.doc != nil {
		if _, ok := s.doc.Get(id); !ok {
			d.annotSelected.Set("")
		}
	}
	d.annotChanged(s)
}

// annotSelectedAnnotation returns the selected annotation of the tab the
// sidebar follows. It reads the selection with Get so a render binding that
// asks for the style target follows selection changes.
func (d *demo) annotSelectedAnnotation() (annot.Annotation, *annotSession, bool) {
	id := d.annotSelected.Get()
	if id == "" {
		return annot.Annotation{}, nil, false
	}
	s := d.annotSidebarSession()
	if s == nil || s.doc == nil {
		return annot.Annotation{}, nil, false
	}
	a, ok := s.doc.Get(id)
	return a, s, ok
}

// annotStyleTarget is what the style controls edit: the selected annotation,
// or the default style of the active creation tool. typ is empty when there
// is neither.
func (d *demo) annotStyleTarget() (typ annot.Type, s *annotSession, id string) {
	if a, sess, ok := d.annotSelectedAnnotation(); ok {
		return a.Type, sess, a.ID
	}
	if t := annot.Type(d.annotTool.Get()); t.Valid() {
		return t, nil, ""
	}
	return "", nil, ""
}

// annotSyncStyleControls shows the remembered default style of the style
// target's type in the colour and opacity controls without treating the
// change as user input. The controls hold the type's default rather than the
// selected annotation's own style, so a chosen colour and opacity stay put
// while other annotations are selected; changing them still applies to the
// selection and to the remembered default together.
func (d *demo) annotSyncStyleControls() {
	typ, _, _ := d.annotStyleTarget()
	if !typ.Valid() {
		return
	}
	st := d.annotStyles[typ]
	lo, hi := annot.OpacityRange(typ)
	st.Opacity = min(max(st.Opacity, lo), hi)
	d.annotAppliedColor = st.Color
	d.annotAppliedOpacity = st.Opacity
	d.annotColor.Set(st.Color)
	d.annotOpacity.Set(st.Opacity)
}

// annotationChooseColor applies a colour picked from a swatch or the custom
// colour dialog.
func (d *demo) annotationChooseColor(c annot.Color) {
	d.annotColor.Set(c)
	d.annotColorChanged(c)
}

// annotColorChanged applies the colour the controls hold: to the selected
// annotation and to the default style of its type.
func (d *demo) annotColorChanged(c annot.Color) {
	if !d.annotInit || c == d.annotAppliedColor {
		return
	}
	typ, s, id := d.annotStyleTarget()
	d.annotAppliedColor = c
	if !typ.Valid() {
		return
	}
	d.annotApplyStyle(typ, s, id, "", func(st *annot.Style) { st.Color = c })
}

// annotOpacityChanged applies the opacity the slider holds. Consecutive
// changes of the same annotation merge into one undo step.
func (d *demo) annotOpacityChanged(v float64) {
	if !d.annotInit || v == d.annotAppliedOpacity {
		return
	}
	typ, s, id := d.annotStyleTarget()
	d.annotAppliedOpacity = v
	if !typ.Valid() {
		return
	}
	merge := ""
	if id != "" {
		merge = "opacity:" + id
	}
	d.annotApplyStyle(typ, s, id, merge, func(st *annot.Style) { st.Opacity = v })
}

// annotApplyStyle changes the default style of a type and, when an annotation
// is selected, that annotation's style too.
func (d *demo) annotApplyStyle(typ annot.Type, s *annotSession, id, mergeKey string, mutate func(*annot.Style)) {
	def := d.annotStyles[typ]
	mutate(&def)
	d.annotStyles[typ] = def
	d.saveAnnotationStyles()
	// Always push the updated default to the viewer's creation style, even
	// when a selected annotation also changes: creating an annotation selects
	// it, and skipping the push left the next drawing in the previous colour.
	d.annotPushMode()
	if id != "" && s != nil && s.doc != nil {
		if a, ok := s.doc.Get(id); ok {
			st := a.Style
			mutate(&st)
			if _, ok := s.doc.SetStyle(id, st, mergeKey); ok {
				d.annotChanged(s)
				return
			}
		}
	}
	d.annotBump()
}

// toggleAnnotationsHidden hides or shows the GoGoPDF annotation overlay of
// every viewer. Native PDF annotations belong to the page bitmap and stay.
func (d *demo) toggleAnnotationsHidden() {
	d.annotHidden.Set(!d.annotHidden.Peek())
	if d.annotHidden.Peek() {
		d.annotSelected.Set("")
	}
	d.annotPushMode()
	d.annotBump()
}

// importNativeAnnotation turns one importable annotation of the PDF into a
// GoGoPDF annotation of the tab.
func (d *demo) importNativeAnnotation(tab uint64, n annot.NativeAnnotation) {
	s := d.annotSessionFor(tab)
	if s == nil || s.doc == nil {
		return
	}
	a, err := n.ToAnnotation()
	if err != nil {
		return
	}
	if _, err := s.doc.Add(a); err != nil {
		return
	}
	d.annotChanged(s)
}

// importAllNative imports every importable annotation of the PDF and reports
// how many it imported.
func (d *demo) importAllNative(tab uint64) {
	s := d.annotSessionFor(tab)
	if s == nil || s.doc == nil {
		return
	}
	count := 0
	for _, n := range s.native {
		if !n.Importable {
			continue
		}
		a, err := n.ToAnnotation()
		if err != nil {
			continue
		}
		if _, err := s.doc.Add(a); err == nil {
			count++
		}
	}
	if count == 0 {
		return
	}
	s.notice = locales.AnnotationImported(count)
	d.annotChanged(s)
}

// exportAnnotations asks for the destination of a PDF copy that carries the
// annotations as native PDF annotations.
func (d *demo) exportAnnotations() {
	if d.annotExporting {
		return
	}
	s := d.annotSidebarSession()
	if s == nil || s.doc == nil || !s.ready {
		return
	}
	d.annotExporting = true
	window := d.window
	defaultName := exportDefaultName(s.path)
	go func() {
		destination, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: window, Title: locales.AnnotationExport(), DefaultPath: defaultName,
			Filters: []mygo.FileFilter{{Name: locales.PdfFilter(), Extensions: []string{"pdf"}}},
		})
		window.Update(func() {
			d.annotExporting = false
			if d.ctx.Err() != nil {
				return
			}
			if err != nil {
				d.annotExport.Set(&annotExportState{Err: err.Error()})
				return
			}
			if destination == "" {
				return
			}
			if current := d.annotSessions[s.tab]; current != s {
				return
			}
			d.startAnnotationExport(s, destination)
		})
	}()
}

// exportDefaultName is the file name offered for an exported PDF copy:
// example.pdf suggests example-annotated.pdf.
func exportDefaultName(path string) string {
	name := documentTitle(path)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = "document"
	}
	return base + "-annotated.pdf"
}

// startAnnotationExport runs the native export in the viewer's worker and
// shows the report when it finishes.
func (d *demo) startAnnotationExport(s *annotSession, destination string) {
	viewer := d.annotAnyViewer(s.tab)
	if viewer == nil || s.doc == nil {
		d.annotExport.Set(&annotExportState{Destination: destination, Err: locales.AnnotationExportUnavailable()})
		return
	}
	d.annotExportBusy.Set(true)
	id := viewer.ExportNativeAnnotations(d.ctx, s.doc.List(), destination, func(res pdf.NativeExportResult) {
		d.annotExportBusy.Set(false)
		if res.Err != nil {
			d.annotExport.Set(&annotExportState{Destination: destination, Err: res.Err.Error()})
			return
		}
		report := res.Report
		if report.Destination == "" {
			report.Destination = destination
		}
		d.annotExport.Set(&annotExportState{Destination: report.Destination, Report: report})
	})
	if id == 0 {
		d.annotExportBusy.Set(false)
		d.annotExport.Set(&annotExportState{Destination: destination, Err: locales.AnnotationExportUnavailable()})
	}
}

// annotationOpenColorDialog opens the custom colour dialog on the colour the
// controls hold now.
func (d *demo) annotationOpenColorDialog() {
	d.annotColorHex.Set(d.annotColor.Peek().Hex())
	d.annotColorErr.Set("")
	d.annotColorOpen.Set(true)
}

// applyAnnotationColor parses the hex colour of the custom colour dialog and
// applies it.
func (d *demo) applyAnnotationColor() {
	c, err := annot.ParseColor(strings.TrimSpace(d.annotColorHex.Peek()))
	if err != nil {
		d.annotColorErr.Set(locales.AnnotationInvalidColor())
		return
	}
	d.annotColorErr.Set("")
	d.annotColorOpen.Set(false)
	d.annotColor.Set(c)
	d.annotColorChanged(c)
}
