package pdf

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Fit controls the base scale before applying the user's zoom multiplier.
type Fit uint8

const (
	FitWidth Fit = iota
	FitPage
)

// LoadMode determines whether a load replaces the document or refreshes it in place.
type LoadMode uint8

const (
	OpenDocument LoadMode = iota
	RefreshDocument
)

// Position is a reading position: a zero-based page, a fraction of its height
// and an offset in document points from that page's top or, with a fraction of
// 1, from its bottom. The zero value is the top of the document.
type Position struct {
	Page     int
	Fraction float32
	Edge     float32
}

// LoadOptions controls how a PDF is opened or refreshed.
type LoadOptions struct {
	Mode LoadMode
	// Password is the optional PDF password. Embedded NUL characters are invalid.
	Password string
	// Start is the reading position a new document opens at. The viewer plans
	// its first layout from it, so the target page is measured and rendered
	// first instead of the document scrolling there after the first page. The
	// zero value starts at the top, and a refresh keeps its position.
	Start Position
}

// RenderState describes the currently visible portion of the displayed document.
type RenderState uint8

const (
	RenderEmpty RenderState = iota
	RenderPending
	RenderRefining
	RenderReady
	RenderFailed
)

// State is a snapshot of the viewer. Page is one-based, or zero when empty.
// It reports the explicitly selected page until the vertical scroll offset changes,
// then follows the viewport center. Zoom and its bounds are multipliers of the
// current fit scale.
type State struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Page, PageCount     int
	Zoom                float32
	MinZoom, MaxZoom    float32
	Fit                 Fit
	Rotation            int
	PagesPerRow         int
	Find                FindState
	Loading             bool
	Render              RenderState
	Err                 error
	// Permissions is what the displayed document's security handler allows
	// this session. It is the zero value when no document is displayed.
	Permissions Permissions
}

// Options customizes zoom, link handling and the built-in menu labels.
type Options struct {
	// MinZoom and MaxZoom bound the multiplier of the current fit scale.
	// Zero selects 0.5 for MinZoom or 4 for MaxZoom. The range must include 1
	// and stay between 2^-24 and 8.
	MinZoom, MaxZoom float32
	// LibraryPath optionally overrides the pdfium-worker executable path.
	LibraryPath string
	// OnLink receives validated http, https and mailto URLs on the UI thread.
	OnLink func(string)
	// PageTone optionally chooses the tone rendered pages take for the window's
	// theme. It runs inside a UI binding, so it may read the application's
	// state signals and runs again when they change. When nil, pages follow the
	// appearance: the dark appearance tones them onto the theme background and
	// text, and the light appearance leaves them as drawn.
	PageTone func(theme *ui.Theme) PageTone
	Labels   Labels

	// Annotation callbacks receive annotation gestures on the UI thread while
	// annotation mode is active. They are nil when annotations are read-only.
	// OnAnnotationCreate is called with an annotation without an ID (the
	// application assigns it); OnAnnotationUpdate with the moved or resized
	// annotation; OnAnnotationDelete with the selected ID on Delete or
	// Backspace; OnAnnotationEdit on a double click of a text note;
	// OnAnnotationSelect when the selection changes by user input; and
	// OnAnnotationExit when Escape is pressed with nothing left to cancel or
	// deselect.
	OnAnnotationCreate func(annot.Annotation)
	OnAnnotationUpdate func(annot.Annotation)
	OnAnnotationDelete func(id string)
	OnAnnotationEdit   func(id string)
	OnAnnotationSelect func(id string)
	OnAnnotationExit   func()
}

// Labels contains optional overrides for English viewer labels.
type Labels struct {
	Document, Page, Copy, ZoomIn, ZoomOut, FitWidth, FitPage string
}

// currentLabels is the viewer's labels, read once as a menu or a semantic
// name is made. A viewer made by a test without NewViewer has the English
// defaults.
func (v *Viewer) currentLabels() Labels {
	if v.labels == nil {
		return Labels{}
	}
	return v.labels.Peek()
}

// SetLabels changes the viewer's own menu and accessible labels, as a change
// of the application's language does. The labels live outside the shell's
// message catalogs, so the shell passes the ones of the language it shows.
// Call it on the window thread; a change reaches the menu the next time it
// opens, and the accessible names through their bindings.
func (v *Viewer) SetLabels(labels Labels) {
	if v.closed {
		return
	}
	if v.labels == nil {
		v.labels = ui.NewSignal(Labels{}).OwnedWrite()
	}
	v.labels.Set(labels)
}

// NewViewer binds a viewer to a window, including display changes and closure.
// It returns an error for an invalid zoom range. Call it and the viewer's
// operations on the window's UI thread, except [Viewer.Done].
func NewViewer(win *mygo.Window, options Options) (*Viewer, error) {
	if err := options.resolveZoomRange(); err != nil {
		return nil, err
	}
	v := newViewer(win.Update, func() (*engine, error) { return resourceEngine(options.LibraryPath) })
	v.options = options
	v.labels.Set(options.Labels)
	v.invalidate = win.Invalidate
	v.unbind = win.OnClosed(v.Close)
	// Start with the primary display scale for pre-mount loads; once mounted,
	// mountViewport follows Context.Scale and Context.Zoom reactively.
	v.setScale(mygo.Screen.PrimaryDisplay().ScaleFactor)
	return v, nil
}

const (
	defaultMinZoom, defaultMaxZoom = 0.5, 4
	minAllowedZoom, maxAllowedZoom = 1.0 / (1 << 24), 8
)

func (o *Options) resolveZoomRange() error {
	o.MinZoom = cmp.Or(o.MinZoom, defaultMinZoom)
	o.MaxZoom = cmp.Or(o.MaxZoom, defaultMaxZoom)
	// Large multipliers make small scroll deltas disappear in MyGo's float32 offsets.
	if !(o.MinZoom >= minAllowedZoom && o.MinZoom <= 1 && o.MaxZoom >= 1 && o.MaxZoom <= maxAllowedZoom) {
		return fmt.Errorf("invalid zoom range [%g, %g]: expected bounds between 2^-24 and %d containing 1", o.MinZoom, o.MaxZoom, maxAllowedZoom)
	}
	return nil
}

// LoadBytes schedules a PDF. The caller hands over an immutable byte slice.
// Refreshing a previously measured document waits for the viewer's current layout.
// Zero means the request was already canceled or the viewer was closed.
func (v *Viewer) LoadBytes(ctx context.Context, data []byte, mode LoadMode) uint64 {
	return v.LoadBytesWithOptions(ctx, data, LoadOptions{Mode: mode})
}

// LoadBytesWithOptions schedules a PDF from immutable bytes, with an optional password.
// It takes ownership of data under the same contract as LoadBytes.
func (v *Viewer) LoadBytesWithOptions(ctx context.Context, data []byte, options LoadOptions) uint64 {
	return v.load(ctx, &loadJob{data: data, password: options.Password, start: options.Start}, options.Mode)
}

// LoadReaderAt schedules a PDF from a local random-access source. The caller
// keeps the reader open and its contents stable until released closes, then
// closes it if needed. ReadAt should return promptly and avoid reentering the
// viewer. Canceling a completed load does not release its displayed source.
// The input size and page count limits also apply to this method.
// A rejected request returns zero and an already-closed channel.
func (v *Viewer) LoadReaderAt(ctx context.Context, reader io.ReaderAt, size int64, options LoadOptions) (generation uint64, released <-chan struct{}) {
	done := make(chan struct{})
	release := sync.OnceFunc(func() { close(done) })
	job := &loadJob{reader: reader, size: size, password: options.Password, release: release}
	job.start = options.Start
	return v.load(ctx, job, options.Mode), done
}

// LoadFile schedules a PDF that PDFium opens from a local path. Nothing is
// copied: the worker process hands the path to FPDF_LoadDocument, which reads
// the file itself and keeps its own handle until the load is replaced. The
// application owns that path and must keep it readable and unchanged while the
// document is displayed. The worker resolves the path against its own working
// directory, so callers should pass an absolute path.
// A path PDFium cannot open is reported through State.Err as ErrInvalidPDF, so
// a caller that also holds the bytes may fall back to LoadReaderAt.
func (v *Viewer) LoadFile(ctx context.Context, path string, options LoadOptions) uint64 {
	return v.load(ctx, &loadJob{path: path, password: options.Password, start: options.Start}, options.Mode)
}

func (v *Viewer) load(ctx context.Context, job *loadJob, mode LoadMode) uint64 {
	if v.closed || ctx.Err() != nil {
		job.releaseSource()
		return 0
	}
	v.stopLoad()
	v.cancelOutlineRequest()
	v.cancelFindAllRequest()
	v.cancelThumbnailRequest()
	v.clearFind()
	if mode != RefreshDocument {
		v.clearDocument()
	}
	ctx, v.cancelLoad = context.WithCancel(ctx)
	v.loadID++
	id, publish := v.loadID, v.publish
	v.loadErr = nil
	v.stopCancellation = context.AfterFunc(ctx, func() {
		publish(func() {
			if !v.closed && v.loadID == id && v.cancelLoad != nil {
				v.stopLoad()
				v.loadErr = ctx.Err()
				v.notify()
			}
		})
	})
	// A refresh keeps the position it shows, so a start belongs to new documents.
	if mode == RefreshDocument {
		job.start = Position{}
	}
	job.ctx, job.id, job.viewport = ctx, id, v.loadViewport(job.start)
	v.worker.submitLoad(job)
	v.redraw()
	return id
}

func (v *Viewer) stopLoad() {
	v.resolveRefresh(false)
	if v.cancelLoad != nil {
		v.stopCancellation()
		v.cancelLoad()
		v.worker.cancelQueuedLoad(v.loadID)
		v.cancelLoad, v.stopCancellation = nil, nil
	}
}

// State returns the current document, viewport, load and render status.
func (v *Viewer) State() State {
	s := State{RequestGeneration: v.loadID, DisplayedGeneration: v.document, PageCount: len(v.pages), Zoom: v.zoom, Fit: v.fit,
		MinZoom: v.minZoom(), MaxZoom: v.maxZoom(),
		Rotation: v.rotation, PagesPerRow: v.pageColumns(), Find: v.findState, Loading: v.cancelLoad != nil, Err: v.loadErr,
		Permissions: v.permissions}
	if len(v.pages) == 0 {
		return s
	}
	if s.Err == nil {
		s.Err = v.interactionErr
	}
	s.Page = v.currentPage() + 1
	s.Render = RenderReady
	first, last := v.visiblePages()
	demand := pageRasterDemand{}
	deferred := v.zoomGesture.active()
	for i := first; i <= last; i++ {
		if v.hiddenPage(i) {
			continue
		}
		entry := v.cache[i]
		if s.Err == nil && len(v.metadata) > 0 {
			s.Err = v.metadata[i].err
		}
		var rasterErr error
		if entry.err != nil || v.dimensionErrors[i] != nil {
			if demand.budget == 0 {
				demand = v.pageRasterDemand(first, last)
			}
			rasterErr = v.pageRasterError(i, demand)
		}
		if rasterErr != nil {
			s.Render = RenderFailed
			if s.Err == nil {
				s.Err = rasterErr
			}
		} else if entry.frame == nil && s.Render != RenderFailed {
			s.Render = RenderPending
		}
	}
	if !deferred {
		for _, key := range v.tileKeys {
			if entry := v.tiles[key]; entry.err != nil {
				s.Render = RenderFailed
				if s.Err == nil {
					s.Err = entry.err
				}
			}
		}
	}
	if s.Render == RenderReady && (deferred || v.visibleWorkPending()) {
		s.Render = RenderRefining
	}
	return s
}

// OnChange subscribes to coalesced UI-thread state changes.
// Call the returned unsubscribe function on the window's UI thread.
func (v *Viewer) OnChange(fn func(State)) func() {
	if v.closed || fn == nil {
		return func() {}
	}
	v.nextSubscriber++
	id := v.nextSubscriber
	if v.subscribers == nil {
		v.subscribers = make(map[uint64]func(State))
		v.lastState = v.State()
	}
	v.subscribers[id] = fn
	return func() { delete(v.subscribers, id) }
}

func (v *Viewer) notify() {
	if len(v.subscribers) == 0 || v.notificationQueued || v.State() == v.lastState {
		return
	}
	v.notificationQueued = true
	v.publish(func() {
		v.notificationQueued = false
		if v.closed || len(v.subscribers) == 0 {
			return
		}
		s := v.State()
		if s == v.lastState {
			return
		}
		v.lastState = s
		for id := range v.subscribers {
			if v.closed || v.State() != s {
				break
			}
			v.subscribers[id](s)
		}
	})
}

// GoToPage selects a one-based page and scrolls toward its top as far as the layout permits.
// An unmeasured target is selected after its dimensions are available.
// It returns false for an invalid page. Deferred navigation errors appear in State.Err.
func (v *Viewer) GoToPage(page int) bool {
	if page < 1 || page > len(v.pages) || v.hiddenPage(page-1) {
		return false
	}
	v.navigateToWhenSized(page-1, func() {
		y := float32(0)
		if page > 1 {
			y = v.layout.page(page - 1).Y
		}
		v.navigateTo(page, y)
	})
	return true
}

// SetZoom sets the multiplier relative to the current fit mode, anchored at the
// viewport center and clamped to the viewer's zoom range.
func (v *Viewer) SetZoom(zoom float32) {
	if math.IsNaN(float64(zoom)) || len(v.pages) == 0 {
		return
	}
	v.zoomCentered(zoom)
	v.redraw()
}

// SetFit changes the fit mode and restores its base scale.
func (v *Viewer) SetFit(fit Fit) {
	if v.closed || fit > FitPage || v.fit == fit && v.zoom == 1 && !v.zoomGesture.active() {
		return
	}
	v.stopZoomGesture()
	anchor := v.anchor()
	v.fit, v.zoom = fit, 1
	v.layout = v.fitted(v.layout.Geometry)
	v.setScroll(min(v.scrollX, max(0, v.layout.Width-v.width)), min(v.layout.Offset(anchor), max(0, v.layout.Height-v.height)))
	v.redraw()
}

func (v *Viewer) syncView() {
	if v.hasDocument != nil {
		v.hasDocument.Set(len(v.pages) > 0)
	}
	if v.contentW != nil {
		v.contentW.Set(v.layout.Width)
	}
	if v.contentH != nil {
		v.contentH.Set(v.layout.Height)
	}
	if v.mounted && !v.placing && v.contentEl.Valid() {
		v.contentEl.Relayout()
	}
}

func (v *Viewer) redraw() {
	v.syncView()
	if !v.placing && v.invalidate != nil {
		v.invalidate()
	}
	v.notify()
}

func (v *Viewer) currentPage() int {
	if page := v.selectedPage(); page > 0 {
		return v.shownPage(page - 1)
	}
	x, y := v.scrollX+v.width/2, v.scrollY+v.height/2
	if page := v.layout.PageAt(x, y); page >= 0 {
		return v.shownPage(page)
	}
	page := v.layout.FirstPage(y)
	if page > 0 && float64(y) < v.layout.Top(page) {
		if float64(y)-v.layout.Bottom(page-1) <= v.layout.Top(page)-float64(y) {
			page = max(0, page-v.pageColumns())
		}
	}
	return v.shownPage(page)
}

// shownPage keeps the reported current page on a page the reading view shows.
// A hidden layout can otherwise name a hidden page when the viewport sits in
// the gap a hidden page left behind.
func (v *Viewer) shownPage(page int) int {
	if !v.hiddenPage(page) {
		return page
	}
	if nearest := v.nearestShown(page); nearest >= 0 {
		return nearest
	}
	return page
}

func (v *Viewer) visibleWorkPending() bool {
	first, last := v.visiblePages()
	return slices.ContainsFunc(v.wanted, func(key rasterKey) bool {
		return !v.hiddenPage(key.Page) && key.Page >= first && key.Page <= last &&
			v.cache[key.Page].failed != key && v.tiles[key].failed != key
	})
}
