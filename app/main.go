package main

import (
	"context"
	_ "embed"
	"log"
	"strings"
	"time"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window opens the embedded sample once, on the first launch after an
// installation. Each language has its own copy, and the application's
// language chooses which one loads.
//
//go:embed sample-en.pdf
var sampleEnglish []byte

//go:embed sample-zh-Hans.pdf
var sampleChinese []byte

// sampleBytes is the sample in the language the application shows now.
// Chinese is decided by the same zh prefix viewerLabels uses; English is the
// source language and the default.
func sampleBytes() []byte {
	if strings.HasPrefix(strings.ToLower(mygo.App.Locale()), "zh") {
		return sampleChinese
	}
	return sampleEnglish
}

type demo struct {
	window         *mygo.Window
	viewer         *pdf.Viewer
	shownViewer    *ui.Signal[*pdf.Viewer]
	ctx            context.Context
	cancel         context.CancelFunc
	readID         uint64
	openCancel     context.CancelFunc
	openGeneration uint64
	openAttempt    openAttempt
	opening        bool
	outlineID      uint64

	// Split view: the second reading pane beside the viewer, the tab whose
	// document it shows, its viewer's last state and how much of the reading
	// area its pane takes.
	splitOn     *ui.Signal[bool]
	splitTab    *ui.Signal[uint64]
	splitStatus *ui.Signal[pdf.State]
	splitWidth  *ui.Signal[float32]
	splitViewer *pdf.Viewer
	splitCancel context.CancelFunc
	splitOpen   uint64
	// splitHeaderHidden hides the split pane's header row.
	splitHeaderHidden *ui.Signal[bool]
	// sidebarHidden hides the navigation rail with its buttons and the panel
	// beside it; the panel choice, width and content stay for when it returns.
	sidebarHidden *ui.Signal[bool]
	// sidebarPane is the reading pane the sidebar and toolbar follow: the
	// last one clicked.
	sidebarPane *ui.Signal[readerPane]
	// sidebarCache keeps the sidebar state of a pane across pane switches.
	sidebarCache map[readerPane]*sidebarCache

	// Open documents. Each tab that has been loaded owns a viewer and its
	// document. viewOrder is least recently shown first and is bounded by
	// maxCachedViewers.
	tabs         *ui.Signal[[]tab]
	active       *ui.Signal[int]
	pinned       *ui.Set[uint64]
	tabSeq       uint64
	openTab      uint64
	viewers      map[uint64]*pdf.Viewer
	viewCancels  map[uint64]context.CancelFunc
	viewAttempts map[uint64]openAttempt
	viewOrder    []uint64
	// places keeps where a tab's document reads while another tab is shown.
	// restoreFor names the tab the place in restore belongs to.
	places     map[uint64]tabPlace
	restore    tabPlace
	restoreFor uint64

	status        *ui.Signal[pdf.State]
	readErr       *ui.Signal[error]
	toolbarHidden *ui.Signal[bool]
	path          *ui.Signal[string]
	password      *ui.Signal[string]
	passwordTried *ui.Signal[bool]
	rememberPass  *ui.Signal[bool]
	autoPassword  bool
	// noticeClosed is the displayed document whose permission notice the user
	// closed, so the bar stays hidden until another document is opened.
	noticeClosed   *ui.Signal[uint64]
	loadState      *ui.Memo[loadStatusState]
	pageEntry      *ui.Signal[string]
	zoomEntry      *ui.Signal[string]
	findQuery      *ui.Signal[string]
	matchCase      *ui.Signal[bool]
	matchRegex     *ui.Signal[bool]
	outline        *ui.Signal[pdf.OutlineResult]
	outlineLoading *ui.Signal[bool]
	findResults    *ui.Signal[pdf.FindResults]
	findRows       *ui.Signal[[]*findRow]
	findActive     *ui.Signal[int]
	findAllID      uint64
	expanded       *ui.Set[string]
	outlineRows    *ui.Memo[[]outlineRow]
	pageField      *ui.TextInputElement
	zoomField      *ui.TextInputElement
	findField      *ui.TextInputElement

	// The settings dialog: whether it is open, the section its sidebar
	// shows, the size the user dragged it to (with X/Y < 0 centering it on
	// the window), and the language, appearance and accent it chooses.
	settings      *ui.Signal[bool]
	settingsTab   *ui.Signal[int]
	settingsW     *ui.Signal[float32]
	settingsBodyH *ui.Signal[float32]
	settingsX     *ui.Signal[float32]
	settingsY     *ui.Signal[float32]
	language      *ui.Signal[string]
	appearance    *ui.Signal[int]
	accent        *ui.Signal[int]
	// The update settings: the check strategy, the proxy the checks take
	// and the address of its manual choice with the note a bad one leaves.
	updateCheck    *ui.Signal[int]
	updateProxy    *ui.Signal[int]
	updateProxyURL *ui.Signal[string]
	updateProxyErr *ui.Signal[string]
	// The update window and what a check found: the newer version with its
	// notes and release page, and where its download stands.
	updateOpen     *ui.Signal[bool]
	updateChecking *ui.Signal[bool]
	updateLatest   *ui.Signal[string]
	updateNotes    *ui.Signal[string]
	updateURL      *ui.Signal[string]
	updateAsset    *ui.Signal[releaseAsset]
	updatePhase    *ui.Signal[int]
	updateProgress *ui.Signal[float64]
	updateNote     *ui.Signal[string]
	// The timer of the next automatic check, when the last one ran, the
	// install package a download left and the release's install.sh with the
	// copy of it downloaded for a Linux archive.
	updateTimer      *time.Timer
	updateLast       time.Time
	updateFile       string
	updateScript     releaseAsset
	updateScriptFile string
	// The PDF page tone: whether pages follow the app colors, and whether
	// they are inverted by hand while they do not.
	pdfFollow *ui.Signal[bool]
	pdfDark   *ui.Signal[bool]
	// Whether launches restore the last session and closures save it.
	sessionRestore *ui.Signal[bool]
	// Temporary toolbar choices: the appearance the window shows and the
	// page tone pages take while they differ from the settings. Their none
	// values let the settings decide.
	appearancePreview *ui.Signal[int]
	pdfTonePreview    *ui.Signal[int]

	// Whether GoGoPDF is the default PDF app, the note left by the last
	// attempt to make it one, and whether that note is an error.
	defaultPDF        *ui.Signal[defaultPDFState]
	defaultPDFNote    *ui.Signal[string]
	defaultPDFNoteErr *ui.Signal[bool]

	// Removing a password: the file the dialog asks about, the password it
	// starts with, and what the last attempt reported. savedPasswords names
	// the paths whose password the credential store holds, checked off the
	// window thread; passwordChecks keeps one check per path in flight.
	removeAsk      *ui.Signal[string]
	removePassword *ui.Signal[string]
	removeBusy     *ui.Signal[bool]
	removeErr      *ui.Signal[string]
	savedPasswords *ui.Set[string]
	passwordChecks map[string]bool

	// Where each displayed file was left: the store read from the preferences,
	// the position still waiting for its write, the timer that arms it and the
	// key of the file on screen.
	positions    map[string]savedReading
	pending      *pendingReading
	readingTimer *time.Timer
	readingFile  string

	// Sidebar state: the panel that shows, the items the Files panel lists,
	// the documents the Recent files panel lists, the read folders and the
	// page previews made for the thumbnail panel.
	panel          *ui.Signal[panelKind]
	panelWidth     *ui.Signal[float32]
	documents      *ui.Signal[[]string]
	recentRows     *ui.Memo[[]recentRow]
	openedItems    *ui.Signal[[]openedItem]
	folders        *ui.Signal[folderListing]
	folderExpanded *ui.Set[string]
	explorerRows   *ui.Memo[[]folderRow]
	thumbs         *ui.Signal[thumbSet]
	thumbList      *ui.ListElement[int, int]
	thumbPages     *ui.Memo[[]int]
	thumbBusy      bool
	thumbTried     map[int]bool
	thumbScrolled  bool
	// hiddenThumbs are the pages whose previews the thumbnails panel hides.
	// They belong to the document the sidebar follows, like the previews.
	hiddenThumbs *ui.Set[int]

	// Annotations: whether annotation mode is on and which tool is active,
	// whether the GoGoPDF overlay is hidden, the selected annotation, the
	// style controls and the per-type default styles they edit, the per-tab
	// sessions, the annotations panel's filters and rows, and the dialogs'
	// state.
	annotInit           bool
	closing             bool
	annotOn             *ui.Signal[bool]
	annotTool           *ui.Signal[string]
	annotHidden         *ui.Signal[bool]
	annotSelected       *ui.Signal[string]
	annotColor          *ui.Signal[annot.Color]
	annotOpacity        *ui.Signal[float64]
	annotAppliedColor   annot.Color
	annotAppliedOpacity float64
	annotStyles         map[annot.Type]annot.Style
	annotRev            *ui.Signal[uint64]
	annotRows           *ui.Memo[[]annotRow]
	annotFilterType     *ui.Signal[string]
	annotFilterColor    *ui.Signal[string]
	annotSearch         *ui.Signal[string]
	annotSearchField    *ui.TextInputElement
	annotSessions       map[uint64]*annotSession
	annotColorOpen      *ui.Signal[bool]
	annotColorHex       *ui.Signal[string]
	annotColorErr       *ui.Signal[string]
	annotEdit           *ui.Signal[string]
	annotEditText       *ui.Signal[string]
	annotEditTab        uint64
	annotFingerprint    *ui.Signal[*annotFingerprintAsk]
	annotClearAll       *ui.Signal[*annotClearAllAsk]
	annotExport         *ui.Signal[*annotExportState]
	annotExportBusy     *ui.Signal[bool]
	annotExporting      bool
}

func newDemo() *demo {
	return &demo{
		status:            ui.NewSignal(pdf.State{}),
		readErr:           ui.NewSignalFunc[error](nil, nil),
		toolbarHidden:     ui.NewSignal(false),
		path:              ui.NewSignal(""),
		password:          ui.NewSignal(""),
		passwordTried:     ui.NewSignal(false),
		rememberPass:      ui.NewSignal(false),
		noticeClosed:      ui.NewSignal[uint64](0),
		tabs:              ui.NewSignalFunc[[]tab](nil, nil),
		active:            ui.NewSignal(-1),
		pinned:            ui.NewSet[uint64](),
		shownViewer:       ui.NewSignal[*pdf.Viewer](nil),
		viewers:           map[uint64]*pdf.Viewer{},
		viewCancels:       map[uint64]context.CancelFunc{},
		viewAttempts:      map[uint64]openAttempt{},
		places:            map[uint64]tabPlace{},
		pageEntry:         ui.NewSignal(""),
		zoomEntry:         ui.NewSignal("0%"),
		findQuery:         ui.NewSignal(""),
		matchCase:         ui.NewSignal(false),
		matchRegex:        ui.NewSignal(false),
		outline:           ui.NewSignalFunc(pdf.OutlineResult{}, nil),
		outlineLoading:    ui.NewSignal(false),
		findResults:       ui.NewSignalFunc(pdf.FindResults{}, nil),
		findRows:          ui.NewSignalFunc[[]*findRow](nil, nil),
		findActive:        ui.NewSignal(-1),
		expanded:          ui.NewSet[string](),
		removeAsk:         ui.NewSignal(""),
		removePassword:    ui.NewSignal(""),
		removeBusy:        ui.NewSignal(false),
		removeErr:         ui.NewSignal(""),
		savedPasswords:    ui.NewSet[string](),
		panel:             ui.NewSignal(panelNone),
		panelWidth:        ui.NewSignal[float32](defaultPanelWidth),
		documents:         ui.NewSignalFunc[[]string](nil, nil),
		openedItems:       ui.NewSignalFunc[[]openedItem](nil, nil),
		folders:           ui.NewSignalFunc(folderListing{}, nil),
		folderExpanded:    ui.NewSet[string](),
		hiddenThumbs:      ui.NewSet[int](),
		thumbs:            ui.NewSignalFunc(thumbSet{}, nil),
		settings:          ui.NewSignal(false),
		settingsTab:       ui.NewSignal(settingsSectionPersonalization),
		settingsW:         ui.NewSignal(settingsDefaultWidth),
		settingsBodyH:     ui.NewSignal(settingsDefaultBodyHeight),
		settingsX:         ui.NewSignal(float32(-1)),
		settingsY:         ui.NewSignal(float32(-1)),
		language:          ui.NewSignal(""),
		appearance:        ui.NewSignal(appearanceSystem),
		accent:            ui.NewSignal(defaultAccent),
		updateCheck:       ui.NewSignal(updateCheckStartup),
		updateProxy:       ui.NewSignal(updateProxySystem),
		updateProxyURL:    ui.NewSignal(""),
		updateProxyErr:    ui.NewSignal(""),
		updateOpen:        ui.NewSignal(false),
		updateChecking:    ui.NewSignal(false),
		updateLatest:      ui.NewSignal(""),
		updateNotes:       ui.NewSignal(""),
		updateURL:         ui.NewSignal(""),
		updateAsset:       ui.NewSignal(releaseAsset{}),
		updatePhase:       ui.NewSignal(updatePhaseIdle),
		updateProgress:    ui.NewSignal[float64](0),
		updateNote:        ui.NewSignal(""),
		pdfFollow:         ui.NewSignal(true),
		pdfDark:           ui.NewSignal(false),
		sessionRestore:    ui.NewSignal(true),
		appearancePreview: ui.NewSignal(appearancePreviewNone),
		pdfTonePreview:    ui.NewSignal(pdfTonePreviewNone),
		defaultPDF:        ui.NewSignal(defaultPDFUnsupported),
		defaultPDFNote:    ui.NewSignal(""),
		defaultPDFNoteErr: ui.NewSignal(false),
		splitOn:           ui.NewSignal(false),
		splitTab:          ui.NewSignal[uint64](0),
		splitStatus:       ui.NewSignal(pdf.State{}),
		splitWidth:        ui.NewSignal[float32](splitShare),
		splitHeaderHidden: ui.NewSignal(false),
		sidebarHidden:     ui.NewSignal(false),
		sidebarPane:       ui.NewSignal(readerMain),
		sidebarCache:      map[readerPane]*sidebarCache{},
		annotOn:           ui.NewSignal(false),
		annotTool:         ui.NewSignal(""),
		annotHidden:       ui.NewSignal(false),
		annotSelected:     ui.NewSignal(""),
		annotColor:        ui.NewSignal(annot.DefaultColor(annot.Highlight)),
		annotOpacity:      ui.NewSignal(annot.DefaultStyle(annot.Highlight).Opacity),
		annotRev:          ui.NewSignal[uint64](0),
		annotFilterType:   ui.NewSignal(""),
		annotFilterColor:  ui.NewSignal(""),
		annotSearch:       ui.NewSignal(""),
		annotSessions:     map[uint64]*annotSession{},
		annotColorOpen:    ui.NewSignal(false),
		annotColorHex:     ui.NewSignal(""),
		annotColorErr:     ui.NewSignal(""),
		annotEdit:         ui.NewSignal(""),
		annotEditText:     ui.NewSignal(""),
		annotFingerprint:  ui.NewSignal[*annotFingerprintAsk](nil),
		annotClearAll:     ui.NewSignal[*annotClearAllAsk](nil),
		annotExport:       ui.NewSignal[*annotExportState](nil),
		annotExportBusy:   ui.NewSignal(false),
	}
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	d := newDemo()
	d.ctx, d.cancel = context.WithCancel(context.Background())
	// Register the extension and the file handler before Run so a PDF named on
	// the command line opens the way a double-clicked file does. A later launch
	// hands its arguments to this instance through the single instance lock;
	// the callback brings the window forward before the file joins a tab.
	mygo.App.SetOpenFileExtensions("pdf")
	mygo.App.OnOpenFile(d.openFromSystem)
	mygo.App.OnSecondInstance(d.secondInstance)
	mygo.App.WhenReady(d.start)
	err := mygo.App.Run()
	for _, viewer := range d.viewers {
		viewer.Close()
		<-viewer.Done()
	}
	if d.splitViewer != nil {
		d.splitViewer.Close()
		<-d.splitViewer.Done()
	}
	// The viewers released their documents above; closing the pool now stops
	// the pdfium-worker processes, which would otherwise outlive the app.
	if shutdownErr := pdf.Shutdown(); shutdownErr != nil {
		log.Printf("pdfium shutdown: %v", shutdownErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func (d *demo) start() {
	// Start in the appearance and accent the last run chose, or in the
	// system appearance and the default accent.
	d.appearance.Set(savedAppearance())
	mygo.Theme.SetSource(appearanceSources[d.appearance.Peek()])
	d.accent.Set(savedAccent())
	d.pdfFollow.Set(savedPDFFollow())
	d.pdfDark.Set(savedPDFDark())
	d.sessionRestore.Set(savedSessionRestore())
	// Start in the update settings the last run kept and hand the updater
	// the proxy they ask for before any check runs.
	d.updateCheck.Set(savedUpdateCheck())
	d.updateProxy.Set(savedUpdateProxy())
	d.updateProxyURL.Set(savedUpdateProxyURL())
	d.updateLast = savedUpdateLastCheck()
	d.applyUpdateProxy()
	// Start with the annotation styles the last run kept; the watchers of the
	// style controls ignore the initial values.
	d.annotStyles = savedAnnotationStyles()
	d.annotAppliedColor = d.annotColor.Peek()
	d.annotAppliedOpacity = d.annotOpacity.Peek()
	d.annotInit = true
	d.window = mygo.NewWindow(mygo.WindowOptions{
		Title: "GoGoPDF", Width: 1040, Height: 760, MinWidth: 720, MinHeight: 460,
		// The window keeps its normal bounds and maximized state under this
		// key, so the next launch reopens where this one closed.
		StateKey: "main",
		// The tab strip is the window's title bar: the window keeps its
		// controls, shadow, rounded corners and resizing edges, and the view
		// draws the row under the controls.
		TitleBarStyle:  mygo.TitleBarHidden,
		TitleBarHeight: tabHeight,
		Content:        ui.View(d.view),
	})
	// The position is read while the document is still displayed, so this runs
	// before the viewer registers its own close.
	d.window.OnClosed(d.closeReading)
	d.window.OnClosed(d.saveSession)
	d.window.OnClosed(d.stopUpdateCheck)
	d.window.OnClosed(d.closeAnnotations)
	d.window.OnClosed(d.cancel)
	d.window.OnFileDrop(d.fileDropped)

	splitViewer, err := pdf.NewViewer(d.window, d.viewerOptions(0))
	if err != nil {
		log.Fatal(err)
	}
	d.splitViewer = splitViewer
	d.splitViewer.OnChange(d.splitChanged)
	d.splitViewer.SetFit(pdf.FitPage)

	// The viewer's own menu labels live outside the shell's catalogs, so a
	// change of language hands every viewer the labels of the new language.
	mygo.App.OnLocaleChanged(func(string) {
		d.window.Update(func() {
			labels := viewerLabels()
			if d.splitViewer != nil {
				d.splitViewer.SetLabels(labels)
			}
			for _, viewer := range d.viewers {
				viewer.SetLabels(labels)
			}
		})
	})
	if !d.restoreSession() {
		d.openSampleOnce()
	}
	// The check the chosen strategy asks for starts once the window is up.
	d.scheduleUpdateCheck()
	d.primeSavedPasswords()
}

// viewerOptions are the options of a viewer, whether a tab's or the split
// viewer. They are the same for every viewer of the window; id is the tab a
// tab's viewer belongs to, zero for the split viewer, whose annotations
// follow the tab the split pane shows.
func (d *demo) viewerOptions(id uint64) pdf.Options {
	return pdf.Options{
		LibraryPath: resourceDir(),
		OnLink:      func(url string) { _ = mygo.Shell.OpenExternal(url) },
		PageTone:    d.pageTone,
		Labels:      viewerLabels(),
		OnAnnotationCreate: func(a annot.Annotation) {
			d.annotationCreated(id, a)
		},
		OnAnnotationUpdate: func(a annot.Annotation) {
			d.annotationUpdated(id, a)
		},
		OnAnnotationDelete: func(annotationID string) {
			d.annotationDeleted(id, annotationID)
		},
		OnAnnotationEdit: func(annotationID string) {
			d.annotationEditRequested(id, annotationID)
		},
		OnAnnotationSelect: func(annotationID string) {
			d.annotationSelected(id, annotationID)
		},
		OnAnnotationExit: d.annotationExit,
	}
}

// newTabViewer makes the viewer a tab owns while it is open. The viewer keeps
// its document and position, so returning to its tab does not load it again.
func (d *demo) newTabViewer(id uint64) *pdf.Viewer {
	viewer, err := pdf.NewViewer(d.window, d.viewerOptions(id))
	if err != nil {
		log.Fatal(err)
	}
	d.viewers[id] = viewer
	viewer.OnChange(func(state pdf.State) {
		if d.viewer == viewer {
			d.changed(state)
		}
	})
	return viewer
}

// resourceDir is the directory where a packaged app ships pdfium-worker and,
// on Windows, pdfium.dll. The engine treats it as a directory to search, so an
// installation without those files still falls back to the other locations.
func resourceDir() string {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return ""
	}
	return dir
}

func (d *demo) open() {
	if d.opening {
		return
	}
	d.opening = true
	window := d.window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: locales.OpenPDF(), Filters: []mygo.FileFilter{{Name: locales.PdfFilter(), Extensions: []string{"pdf"}}},
		})
		window.Update(func() {
			d.opening = false
			if d.ctx.Err() != nil {
				return
			}
			if err != nil {
				d.readErr.Set(err)
				return
			}
			if len(paths) == 0 {
				return
			}
			d.openDocument(paths[0])
		})
	}()
}

// toggleToolbar shows or hides the toolbar row under the tab strip. The tab
// strip stays, because it is the window's title bar: the window keeps its
// controls and a press on blank room still moves it.
func (d *demo) toggleToolbar() {
	// The page and zoom fields go away with the toolbar and are built again
	// as it returns, so they start from the active pane's displayed state.
	st := d.sidebarState().Peek()
	d.pageEntry.Set(pageLabel(st.Page))
	d.zoomEntry.Set(zoomLabel(st.Zoom))
	d.toolbarHidden.Set(!d.toolbarHidden.Peek())
}

// toggleSidebar hides or shows the navigation sidebar: the rail and its buttons
// and the panel beside it. The open panel, its width and its content are kept,
// so showing the sidebar again returns it as it was.
func (d *demo) toggleSidebar() {
	d.sidebarHidden.Set(!d.sidebarHidden.Peek())
}

// chromeHeight is the room the floating tab strip and toolbar take above the
// window's content. It follows the title bar's height because the window
// controls live there, and drops the toolbar's room while the row is hidden.
func (d *demo) chromeHeight() float32 {
	height := max(ui.Current().TitleBar().Get().Height, float32(tabHeight))
	if !d.toolbarHidden.Get() {
		height += toolbarHeight
		if d.annotOn.Get() {
			height += annotationBarHeight
		}
	}
	return height
}

func (d *demo) view() {
	c := ui.Current()
	d.outlineRows = ui.NewMemoFunc(func() []outlineRow {
		return d.buildOutlineRows(d.outline.Get().Entries, "", 0)
	}, nil)
	d.newRecentRows()
	d.newExplorerRows()
	d.newAnnotRows()
	ui.Watch(d.activeTabID, func(id, prev uint64) { d.showTab(id) })
	// One snapshot of what the status area and the password card show: both
	// depend on the load state, and the card must agree with the prompt.
	d.loadState = ui.NewMemo(func() loadStatusState {
		return loadStatusSnapshot(d.readErr.Get(), d.status.Get(), d.path.Get(), d.passwordTried.Get())
	})
	ui.Shortcut(ui.Cmd, ui.KeyP, d.toggleToolbar)
	ui.Shortcut(ui.Cmd, ui.KeyO, d.open)
	ui.Shortcut(ui.Cmd, ui.KeyF, d.openFind)
	ui.Shortcut(ui.Cmd, ui.KeyZ, d.annotationUndoShortcut)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, d.annotationRedoShortcut)
	ui.Shortcut(ui.Cmd, ui.KeyY, d.annotationRedoShortcut)
	ui.Shortcut(0, ui.KeyEscape, d.annotationEscapeShortcut)
	// The style controls are signals so the slider and swatches bind to them;
	// their watchers apply user changes and ignore the programmatic syncs.
	ui.Watch(d.annotColor.Get, func(c, _ annot.Color) { d.annotColorChanged(c) })
	ui.Watch(d.annotOpacity.Get, func(v, _ float64) { d.annotOpacityChanged(v) })
	ui.Watch(d.annotFingerprint.Get, func(ask, prev *annotFingerprintAsk) {
		if ask == nil && prev != nil && !prev.resolved {
			d.annotationFingerprintDismissed(prev)
		}
	})

	accent := accentAt(d.accent.Peek())
	light := readerChrome(ui.LightTheme(), accent)
	dark := readerChrome(ui.DarkTheme(), accent)
	c.SetThemes(&light, &dark)
	// Choosing another accent rebuilds both themes from its preset, so every
	// accent-tinted surface, icon and selection repaints, and keeps the
	// choice for the next launches. The first run of the watch sees the
	// accent the themes above were built with and does nothing.
	appliedAccent := d.accent.Peek()
	ui.Watch(d.accent.Get, func(choice, _ int) {
		if choice == appliedAccent {
			return
		}
		appliedAccent = choice
		accent := accentAt(choice)
		light := readerChrome(ui.LightTheme(), accent)
		dark := readerChrome(ui.DarkTheme(), accent)
		c.SetThemes(&light, &dark)
		rememberAccent(choice)
	})
	// Page previews carry the page tone they were rendered in, so a change of
	// that tone, by the appearance or the page tone controls, retires them
	// like a change of document does.
	ui.Watch(func() bool { return d.pdfToneDark(c.Theme()) }, func(isDark, wasDark bool) {
		if isDark == wasDark {
			return
		}
		d.thumbs.Set(nil)
		d.thumbTried = nil
		d.thumbBusy = false
	})
	canvas := s.LightDark(
		light.Background.Mix(light.Text, 0.055),
		dark.Background.Mix(dark.Text, 0.055),
	)

	ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// The chrome floats over the top of the window: leave the room it
			// takes above the panes, following the toolbar's visibility.
			ui.DynamicOn(d.chromeHeight, func(height float32) {
				ui.Box().Style(s.Height(height))
			})
			// The rail is fixed at the left edge; the panel opens beside it, so the
			// split measures the panel, not the rail, and the reader takes the rest.
			// A Row centers its children across its direction by default: stretch
			// them, or the split's height would follow its content instead of the
			// reader area and the page would be fitted to a shorter viewport.
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				d.rail()
				ui.Split(d.panelWidth, d.panelView, func() {
					d.readingArea(canvas)
				}).
					Reset(defaultPanelWidth).
					Collapsed(func() bool {
						return d.sidebarHidden.Get() || d.panel.Get() == panelNone
					}).
					LimitsFunc(func(room float32) ui.SplitLimits {
						return ui.SplitLimits{
							FirstMin:  panelMinWidth,
							FirstMax:  max(panelMinWidth, min(panelMaxWidth, room*0.4)),
							SecondMin: 240,
						}
					}).
					Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
			})
			d.removeDialog()
		})
		// The tab strip and the toolbar float over the top of the window and
		// paint their translucent acrylic material over what passes below.
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.ZIndex(10)).Children(func() {
			d.tabBar()
			ui.Show(func() bool { return !d.toolbarHidden.Get() }, d.toolbarRow)
			ui.Show(func() bool { return !d.toolbarHidden.Get() && d.annotOn.Get() }, d.annotationBar)
		})
	})
	d.settingsDialog()
	d.updateDialog()
	d.annotationEditDialog()
	d.annotationColorDialog()
	d.annotationExportDialog()
	d.annotationFingerprintDialog()
	d.annotationClearAllDialog()
}
