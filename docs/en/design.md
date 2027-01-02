# GoGoPDF design

[简体中文](../zh-CN/design.md)

GoGoPDF is a standalone, read-only desktop PDF viewer for MyGo Native UI. The
application owns document display, navigation, file opening and window state.
See the [user guide](usage.md), the [roadmap](plan.md), and the architecture
decisions in [ADR 0001](adr/0001-go-pdfium-multi-threaded.md),
[ADR 0002](adr/0002-mygo-native-ui.md) and
[ADR 0003](adr/0003-path-backed-open.md).

## Packages

| Location | Responsibility |
| --- | --- |
| [`pdf`](../../pdf) | Viewer implementation: window-thread state, MyGo view and input, bitmap caches and worker scheduling |
| [`internal/annot`](../../internal/annot) | Annotation model, PDF-to-viewer coordinate mapping, per-document undo history, companion-file store and native-annotation mapping |
| [`internal/layout`](../../internal/layout) | Page size indexing, viewport geometry and reading positions |
| [`internal/render`](../../internal/render) | Shared page dimensions, raster keys, resolution limits and budgets |
| [`internal/pdfium`](../../internal/pdfium) | `go-pdfium` multi-threaded adapter: pool, handles, rasterization, text, metadata, page geometry and native annotations |
| [`cmd/pdfium-worker`](../../cmd/pdfium-worker) | Worker process entry: `worker.StartWorker(nil)` |
| [`app`](../../app) | Application shell: file opening, toolbar, navigation sidebar, search UI, annotation tools and settings |
| [`locales`](../../locales) | Message catalogs of the shell's text in English and Simplified Chinese, with the generated accessors |

`pdf` uses the internal packages. `internal/layout`, `internal/render` and
`internal/annot` have no UI or PDFium dependency.

## Visual system

The shell's design tokens live in [`app/design.go`](../../app/design.go) and
[`app/theme.go`](../../app/theme.go). `app/design.go` holds the light and dark
palettes (neutral surfaces, text and border colors), the accent presets
(blue `#4F7CFF` as the default, then violet `#7C5CFC`, teal `#0D9488`, green
`#16A34A`, orange `#D97706` and rose `#E11D48`), the 4-pixel spacing steps
(4, 8, 12, 16, 24 and 32), four corner radii (4, 6, 8 and 12), the type
sizes (12, 13, 15 and 18) and the Lucide line icons (18px in toolbars, 20px in
the navigation rail, 16px for small actions and settings navigation).
`readerChrome` maps the palette and the chosen accent preset into the
`ui.Theme` the viewer receives: `ui.Theme.WithAccent` derives the accent,
hover, pressed, accent-text, selection and focus roles from the preset, and
the selected surface mixes the panel with the accent (14% in the light
appearance, 34% in the dark). Components use `s.Palette.Accent` and
`s.Palette.SurfacePressed` rather than fixed accent colours, so an
appearance or accent change repaints every surface, text, border, icon,
selection and highlight.

`app/icons/` holds the SVG assets and `app/icons.go` is their registry.
Icons are 24×24 outline SVGs with a 2px round stroke that inherit the theme
text colour; components refer to them by name through `iconElement`. Icon
buttons have at least a 32×32px hit area and centre the icon. An icon uses
the secondary text colour at rest, stronger contrast on hover, the accent
when selected, lower opacity when disabled and a slight press feedback when
active. Context menus are built through one helper in `app/menus.go`: its
items are ordered in groups with separators, carry the same Lucide icons as
menu-item templates, mark destructive actions in the theme's danger colour
and disable actions that do not apply. Every label comes from the catalogs,
so a menu follows the shown language. The toolbar gathers related controls
in rounded bordered groups: page navigation, zoom, the fit modes (**Fit page**
and **Fit width**), the page views (**Single page**, **Two pages** and
**Three pages**), and a group with the appearance switch and the page colors
toggle. That group sits between the page views and **Rotate clockwise**. The
appearance switch shows a moon while the window is light and a sun while it is
dark and names the switch it makes; the page colors toggle is marked with the
accent while pages are inverted. Both are temporary window switches: they
change what the window and pages show for this run only, leave the app theme
and PDF theme settings, the settings rows and their kept values untouched,
and give way as soon as the settings choose a state again. **Rotate
clockwise**, **Split view**, the split pane header toggle shown while split
view is open, and the settings gear follow as icon-only buttons. Each view
action has one button on the toolbar; there are no View or More menus, and
hiding the toolbar row belongs to the tab strip button.

The split pane's header floats as a rounded card inset from the pane's top and
sides, using the surface fill and a border. Its document name is a single-line
semibold label, its **Choose document** menu is a flat ghost control, and its
hide and close buttons use the toolbar's icon-button style.

Translucent chrome is drawn with MyGo's in-window glass material
(`github.com/egoist/mygo/plugins/glass`): the tab strip uses a 24-pixel blur
and a translucent tint, the toolbar 18 pixels, the navigation rail 16 pixels,
and the settings dialog, password card and password-removal confirmation use
the overlay glass. The PDF page stays opaque and no material is painted over
it. With reduced transparency the material falls back to the theme's surface
color instead of blurring. Dividers inside an overlay glass panel use a
dedicated `overlayDividerColor` token: the glass surface replaces the panel's
opaque background, and in the light appearance the plain border colour is
almost identical to that surface, so it would disappear.

## Opening a document

The application keeps one instance: a later launch forwards its arguments to
the running instance and exits, and MyGo delivers the paths on the window thread
through `OnOpenFile`. Before those paths arrive, the `OnSecondInstance` handler
restores and focuses the running window: the second process has passed on its
right to the foreground, so a PDF double-clicked while GoGoPDF is behind other
windows or minimized opens in a window the user can see. A PDF dropped on the
window reaches its `OnFileDrop` listener when no element consumed the drop. The
command line, the file associations declared in [`mygo.json`](../../mygo.json), drag-and-drop, the
open dialog and the **Recent files** and **Files** panels' actions all open the
document through `openDocument`, which lists a PDF opened on its own; a PDF
chosen inside a folder tree opens through `openTreeDocument`, which does not
add a top-level Files panel row because the tree already lists it.

`openPath` opens the file on a background goroutine and hands the handle to the
window thread, which calls `LoadReaderAt` with a `pdf.LoadOptions`. The load
mode decides what a load does to the document on screen: `OpenDocument` clears
it before the new one is ready, while `RefreshDocument` keeps it until the
replacement succeeds. A request for the file already displayed refreshes it and
any other request opens a document, so a wrong password on the current file can
be retried without losing its pages. `pdf.ErrPassword` becomes a prompt rather
than an error: a card centered in the reading area asks for the password, keeps
the typed text after a failed attempt and offers to remember it. Once the
document opens, the app clears the password from its state.

While a document loads, the reading area shows the opening message centered
over the pages. The message takes no room in the layout, so the sidebar and the
page do not move, and it disappears as soon as the viewer has the document.

## Document security

A password card is centered in the reading area while the document waits for its
password. `passwordOverlay` makes it inside the reading area's `ZStack` and
creates no element otherwise, so the pages below keep their pointer input. The
card carries the explanation, the failed-attempt line, the password field, the
**Remember password** check box and the **Unlock** and **Cancel** buttons. With
the check box set, a successful unlock stores the password in the platform
credential store through `mygo.Secrets`, keyed by the SHA-256 of the normalized
absolute path, so the file name does not travel in the key and a later open goes
straight in. A remembered password PDFium refuses is dropped and the card asks
again without reporting an attempt the user did not make; a platform without a
credential store remembers nothing. A different file starts with an empty field
and an unset check box.

PDFium reports the security handler revision and the user permissions when a
document opens. `internal/pdfium.Permissions` keeps both, `pdf.State` carries
them as `pdf.Permissions`, and the viewer clears them when no document is
displayed. The top bar of the reading area names what the open document
forbids, in a fixed order, and takes no room while every action is allowed.
Flags that only qualify another flag are folded into it, so a typical
restriction names a few actions instead of every bit: faithful-copy printing
says nothing once printing is denied outright, accessibility extraction reads
as copying, and annotations and form filling are one permission group. The bar
is muted rather than alarming, and a close button hides it for the document on
display; opening another document brings it back. The flags are the permissions
the file declares, which the password that opens it does not change, so the bar
and the viewer's own text restriction agree; a document without a security
handler shows no bar.

A PDF row in the **Recent files** or **Files** panel has a context menu whose
**Remove password…** entry asks for the password, rewrites the file without its
security handler and reopens it when it is the displayed document. PDFium saves the copy from the
bytes the app read, with `SaveFlagRemoveSecurity`, and the app writes it to a
temporary file in the same directory and replaces the original by rename, so a
failure part way leaves the original untouched. This is the only write the app
performs on a PDF; the viewer itself stays read-only. The **Files** panel also
shows **Forget password** while the credential store holds a password for that
path. Its presence follows `savedPasswords`, a set the app fills with one
asynchronous read per path so the window thread never waits on the store;
forgetting a password deletes the secret and lets the menu check again. The
**Recent files** panel never shows that entry, and its menu instead takes one
entry out of the list.

## Window, worker and PDFium lifetime

Each viewer belongs to one window. The UI thread owns the viewport, generations,
caches and callbacks. Layout and viewport placement submit demand for the
current viewport. Each loaded tab owns a viewer that keeps its document, so up
to eight tab viewers can hold open documents; the pool is sized for them plus
the replacement a refresh opens. A single process-wide
`go-pdfium/multi_threaded` pool starts `pdfium-worker` child processes
(`MinIdle: 1, MaxIdle: 2, MaxTotal: 10`, 30-second start timeout). An open
document calls `GetInstanceWithContext` for a `Pdfium` instance and holds it
until its handles are closed; handles never cross instances. `pdf.Shutdown`
closes the pool once at application exit. The worker is built with
`-tags pdfium_experimental` for permission and destination helpers.

The multi-threaded backend does not support the low-level `FPDF*` calls listed
in [AGENTS.md](../../AGENTS.md) (including `FPDF_RenderPage`,
`FPDF_RenderPageBitmap_Start` and the `FPDFAvail_*` family). Rendering uses
the convenience requests `RenderPageInDPI` and `RenderPageInPixels`; a tile is
a `requests.RenderPageCrop` rectangle in page points, and every response calls
`Cleanup`. Progressive rendering is not available in this mode.

`RenderPageInDPI` renders on an integer-DPI grid (`dpi/72` pixels per point),
while the viewer paints full pages and tiles onto the exact `key.Size` pixel
grid. Because rounded layout dimensions make those scales differ slightly,
copying pixels directly would stretch page content against PDF-space overlays
by a pixel or more towards the bottom of a page. `Render` therefore renders at
an integer DPI at least as dense as the target grid, compensates for PDFium's
integer crop rounding on tiles, and resamples with pixel-center-aligned
bilinear filtering to the exact target size.

`LoadFile` is the cheap open for a local document: only the path crosses the
RPC, and `FPDF_LoadDocument` reads the file and keeps its own handle in the
worker process, so no copy of the document enters the application heap or the
worker request. The application keeps the file readable and unchanged while the
document is displayed and passes an absolute path, because the worker resolves
it against its own working directory. A path PDFium cannot open fails with
`ErrInvalidPDF`, which lets a caller that also holds the bytes fall back to
`LoadReaderAt`. That method, and `OpenDocument` behind it, consumes an
`io.ReadSeeker` and reads it into memory, so `LoadReaderAt` reads its source
once per load and closes over it until the returned release channel closes.
`LoadBytes` keeps ownership of the caller's immutable slice. Page and text
handles are released before the document handle. `Close` is idempotent and
returns immediately; `Done` reports that the worker released the document.

## Page geometry and rendering

Byte-backed documents measure all page dimensions before opening. Reader- and
path-backed documents measure the opening viewport and estimate the rest until
a size is read. A segment tree tracks page extents and fit maxima. Explicit
navigation and visible pages get priority, then the neighbouring page is
measured and prefetched before the remaining scan. Updates retain the reading
anchor.

Zoom is a multiplier of the current fit scale. Defaults are 0.5 and 4; allowed
bounds are 2^-24 to 8 and the range must include 1. Invalid ranges are rejected
before binding to the window. Programme commands, gestures and PDF destinations
share the same zoom limits.

Page view lays pages side by side in rows: `Viewport.Columns` selects the
number, `Viewer.SetPagesPerRow` accepts 1 (the default), 2 or 3 and
`State.PagesPerRow` reports the choice. Each row uses an equal-width slot from
its widest page and the tallest page for its height. The fit scale divides the
viewport width among the columns, so a page's width adapts to the column count
and a row fits the viewport width. Page rectangles, hit
testing, visible ranges, scroll anchoring and raster demand follow whole rows.
Page view is part of the displayed document's view state: a new document
resets it to one, while a refresh and a tab's remembered place keep it.

The viewer updates layout and preserves the pointer anchor as continuous zoom
arrives. It paints cached page bitmaps and requests previews for missing
visible pages. At or below 100% zoom a preview renders at the display's device
resolution, so a prefetched or scrolled-in page is already sharp and the later
refinement has nothing to upgrade; above 100% zoom a whole page stays at its
page-points scale because its device size grows with the square of the zoom.
Previews are limited to 2,000,000 pixels. Whole-page bitmaps are limited by the
24 MiB bitmap budget and a 4,000,000-pixel page limit; the metadata budget is
8 MiB. Tiles
use a cache budget that scales with the viewport's device-pixel area from a
40 MiB floor to a 128 MiB cap, and one tile is one `RenderPageInDPI.Crop`
request. Uniform opaque tiles are painted as solid fills without a texture.
While the user scrolls, tiles and sharp refinements wait for the scroll to
settle; visible pages with no bitmap ask only for a whole-page preview, and a
visible page render in flight survives a change of its tile list. An evicted
page bitmap leaves a small retained preview within an 8 MiB preview budget to
stand in until the page renders again, and a page with neither bitmap nor
preview paints a theme surface placeholder.
The viewer tones each rendered page when the application's `Options.PageTone`
returns a dark tone: its luminance is inverted onto the tone's paper and ink
colors, so white paper reads as the surface color and dark ink as the text
color. Without a callback the viewer follows the window appearance through
`pdf.ToneOf`, which tones pages in the dark appearance onto the theme
background and text. The callback runs inside a UI binding, so the
application's tone controls retone the pages when they change. The tone is part
of the raster key, so a change of tone requests new rasters and retires the
cached pages, tiles, previews and thumbnails of the other tone.
Visible pages take priority over prefetch; a canceled prefetch does not block
visible work. Layout, selection, links, destinations and search highlights
share page coordinates. Viewer rotation is relative to the intrinsic page
orientation and uses clockwise quarter turns; a new document resets it and a
refresh preserves it.

## Annotations

GoGoPDF keeps its annotations in its own model and draws them in an overlay
over the pages; the PDF file is never modified except when the user asks for an
exported copy. The application owns the annotation list, selection, undo
history and persistence. The viewer displays the list, turns pointer input into
annotation gestures while annotation mode is on and paints the overlay.

**Domain model.** `internal/annot` has no UI or PDFium dependency. An
`Annotation` has an ID, a zero-based page, one of nine types (`Highlight`,
`Underline`, `Strikeout`, `TextNote`, `Rectangle`, `Ellipse`, `Line`, `Arrow`,
`Ink`), `Geometry`, `Style` (RGB colour, opacity, width), `Content` and
timestamps. Text markup uses one rectangle per text line; shapes use one
rectangle; line and arrow use endpoints; ink uses one or more point paths; a
text note uses an anchor point. `Validate` rejects empty or malformed geometry,
`Hit` performs hit testing in PDF space and `Clone` deep-copies. The six
palette colours are yellow, green, blue, pink, purple and red; each type has a
default colour and style, and the opacity range is 0.15–0.8 for highlights and
0.2–1.0 for every other type. Changing a type's default style in the toolbar
updates the default kept in the preferences key `annotation-styles`.

**Coordinates.** Annotation geometry is stored only in PDF page user space
(points, origin at the page's bottom-left, unrotated). `PageGeometry` records a
page's visible box and intrinsic rotation: `internal/pdfium` reads the visible
box from `FPDF_GetPageBoundingBox`, falling back to the media box, and the
intrinsic `/Rotate` as clockwise quarter turns. `PDFToPage` and `PageToPDF`
map user space to the unrotated page frame and back; the viewer's own rotation
is applied on top as a quarter turn, and the layout converts page points to
content pixels. Pointer input travels the reverse path. Stored coordinates
therefore never depend on zoom, rotation, DPI, window size or page layout, so
zooming, rotating or changing the page view and window size cannot move an
annotation. Text markup gets its rectangles from PDFium character boxes
(`FPDFText_GetCharBox`, also in unrotated user space), merging characters on a
line into one rectangle and keeping one rectangle per line across a multi-line
selection. A markup drag may start in the narrow gap between two glyphs of a
line, where the nearest glyph on that line anchors the selection. Underlines
and strikeouts draw relative to the line's baseline and effective font size,
read off the text's placement (`FPDFText_GetCharOrigin`, and
`FPDFText_GetFontSize` multiplied by the vertical scale of `FPDFText_GetMatrix`,
fetched per markup rect on the worker; space-like characters with degenerate
boxes borrow the size of a nearby glyph on the same baseline): some embedded
fonts misreport their vertical extent or scale their glyphs through the text
matrix, which shifts their character boxes or `Tf` size away from the drawn
glyphs, while the placement stays put. Without a measurement the line falls back to
the rect fractions, and because both endpoints map from one PDF-space
horizontal, a rotated view draws the line along the glyphs.

**Viewer.** `pdf` keeps the displayed annotations as a copy of the list the
application passes to `SetAnnotations` and repaints the overlay when its
revision or page geometry changes. Only visible pages and their neighbours
paint. `AnnotationMode{Active, Tool, Style}` switches input ownership between
reading and annotations: while annotation mode is off, pointer input selects
text and follows links as before; while it is on, the viewer creates, moves,
resizes or deletes annotations and reports gestures through the `Options`
callbacks (`OnAnnotationCreate`, `OnAnnotationUpdate`, `OnAnnotationDelete`,
`OnAnnotationEdit`, `OnAnnotationSelect` and `OnAnnotationExit`); the
application assigns IDs, records history and persists. `Escape` cancels an
active gesture, then clears the selection, then asks the application to leave
the active tool and the mode. Pushing a new default `Style` for the same active
tool keeps the current selection and gesture, so picking a colour while an
annotation is selected updates both that annotation and the next one drawn;
`Delete` or `Backspace` removes the selection and
a double click on a text note asks for its editor. Pressing a spot away from a
selected annotation clears it; with a creation tool still active the press
also drops the previous selection so a click without a drag creates nothing
and a drag starts the next annotation. The application flushes pending
companion writes when a selection is dropped (`OnAnnotationSelect("")`). Hiding the overlay clears
the selection and stops painting GoGoPDF annotations; native PDF annotations
belong to the rendered page bitmap and stay visible. The page raster carries
`FPDF_RENDER_FLAG_ANNOT`, so an overlay is drawn above it without altering the
document.

**Asynchronous reads and exports.** `ReadPageGeometries`,
`ReadNativeAnnotations` and `ExportNativeAnnotations` run in the PDFium worker
and deliver their result on the window thread. A newer request of the same
kind, a document load, `Clear` or `Close` retires an earlier request; the
callback runs only while the request generation and displayed document
generation still match. The application attaches each tab's annotation session
to the document generation shown by its viewer, and requests the page geometry
and native annotations once per document generation.

**Native PDF annotations.** `internal/pdfium` reads the annotations stored in
the PDF from a private second handle to the same source, so reading a colour
from an annotation with an appearance stream (which requires clearing that
stream in PDFium) never changes the displayed document. Every page annotation
is reported with its subtype, rectangle, colour, opacity, border width,
content, author and importability. Subtypes GoGoPDF does not model, such as
`Link`, `FreeText`, `Stamp`, `Polygon`, `PolyLine`, `Squiggly`, `Caret` and
`Popup`, are reported as not importable with a reason. Export opens a private
copy, adds the supported types as native annotations (highlight, underline,
strikeout, text note as `Text`, rectangle as `Square`, ellipse as `Circle`,
ink as `Ink`), clears and writes the copy with `FPDF_SaveAsCopy` without an
incremental update, and returns a report of exported items, skipped items and
warnings; the displayed document and the original file are not modified.
PDFium cannot create native `Line` annotations and PDF has no `Arrow` subtype,
so `Line` and `Arrow` are skipped and listed in the report with their reason
instead of being approximated with another subtype. Existing native annotations
stay read-only in GoGoPDF: editing an annotation that relies on an appearance
stream does not refresh its rendering in the multi-threaded worker, so the
application imports a native annotation into its own model before it can edit
it.

**Companion store.** Annotations are saved next to the PDF in a companion file
named `<pdf path>.GoGoPDF.json` (`example.pdf` uses
`example.pdf.GoGoPDF.json`). The file is JSON with `version` (currently 1),
`document` (`fingerprint`, `name`, `pages`, `size`), `annotations` and
`savedAt`; the fingerprint is a SHA-256 of the PDF bytes. Writes are atomic
(temporary file, then rename) and leave the PDF untouched. Changes are debounced
by 600 ms and flushed when a tab or the window closes; each tab owns its own
session, document and history, so tabs never share undo steps. On open, the
application computes the PDF's fingerprint off the window thread and loads the
companion file only when its fingerprint matches. A companion file saved for
another version of the PDF opens a keep-or-discard prompt; keeping loads its
annotations under the current fingerprint and saves them again, discarding
leaves the old file untouched until the session saves. When a PDF is moved or
renamed within its folder, a companion file carrying its fingerprint is found
by scanning the folder, loaded and saved at the new path. A corrupt companion
file or one written by a newer store version is reported in the annotations
panel and left untouched: the session does not save over it. The embedded
sample has no path and never writes a companion file.

**Shell.** A toolbar toggle turns annotation mode on and off; while it is on, a
second toolbar row above the pages centres the select tool, the nine creation
tools, the six palette swatches, the custom-colour dialog button, the opacity
slider of the target type's remembered default style, the undo and redo
buttons and, at the row's end, the switch hiding the overlay. The
**Annotations** panel in the navigation rail has a search field, type and
colour filters, annotations grouped under page headings with go-to, edit and
delete actions, a section of native PDF annotations with per-item and
import-all actions, and an export action that asks for the destination of an
annotated copy and shows the export report or error. The edit dialog changes
the annotation's comment and opens by itself for a newly placed text note; for
non-note types it labels and describes the field as a PDF comment (`Content`,
exported to `/Contents`) because that text is never painted into the page
bitmap. Pressing outside the edit dialog panel saves the typed comment and
clears the selection frame (`panel.OnPressOutside` runs after `DialogFor` has
dismissed the dialog, so `Escape` and the **Cancel** button still discard, and
the in-panel **Save** button never triggers it, and `annotEditTab` is read at
press time rather than captured before `openAnnotationEdit` sets it). The
panel title's `panelFrame` action is a `iconTrash2` `iconButton` disabled when
the sidebar session has no loaded GoGoPDF annotations; it opens a `DialogFor`
over `annotClearAll` (`*annotClearAllAsk`, pinning `tab` and `count` so the
confirmation always applies to the session that opened it and closes if that
tab is dropped). Confirming calls `Document.Clear`, which empties the list as
one undoable history step (unlike `Replace`, which resets history), closes any
open comment editor of that tab without saving, clears the selection through
`annotClearSelection`, runs `annotChanged` and immediately flushes with
`annotFlush`. Native PDF annotations are untouched, and Escape, an outside
press or Cancel only nil the signal. In reading mode or the select tool, resting the pointer on an
annotation with non-empty trimmed `Content` shows it in a native follow-pointer
`Tooltip` anchored to a small hover-only child box placed over the annotation's
page-local screen rect (presses still resolve to the page `Box`, moves still
reach its `OnPointerMove` through `track`, and `Hidden` is toggled directly
before `Place` so the anchor is hit-testable in the same event turn). Creation
tools, active gestures, hidden overlays, page exit and annotation or mode
changes suppress or clear it. The
custom-colour dialog accepts `#RGB` or `#RRGGBB`, and the fingerprint prompt
asks whether to keep or discard annotations of another document version.
`Cmd`/`Ctrl`+`Z`, `Cmd`/`Ctrl`+`Shift`+`Z` and `Ctrl`+`Y` undo and redo the
annotations of the tab the sidebar follows, leaving a focused text field its
own keys. A window `Escape` shortcut clears the selection, leaves the creation
tool and then leaves annotation mode when the focus is outside the viewer;
dialogs, flyouts and focused text fields keep the key. Native annotations that
cannot be imported show their reason in the shell's language. Dialogs and
controls follow the shell's styles, themes, Lucide icons and message catalogs.

## Navigation and accessibility

The application's navigation sidebar is an icon rail at the window's left edge
with the files, recent files, find, document outline and page thumbnails
entries. One panel shows at a time beside the rail, and a second click on the
active icon hides it. The panel is a split pane with bounded limits, so the
reading area keeps the room. The sidebar and the toolbar follow the reading
pane last clicked: a click in a pane gives it the sidebar, whose outline,
thumbnail and find panels, and the navigation they perform, use that pane's
document and state, and makes the toolbar's page navigation, zoom, fit, page
view and rotation controls show and change that pane's viewer. The document
marked in the Recent files and Files panels follows that pane too, while their
lists are shared by every tab. Moving the pointer over a pane does not switch
it. The rail, the toolbar and the panel are outside both reading panes, so
using them keeps that choice, and closing the split pane gives it back to the
main pane. The outline, thumbnail and find panels follow the
displayed generation of the document the sidebar follows and reset when that
document changes. Each reading pane caches its outline, page thumbnails and
find results, with its find query and match options: switching back shows them
without reading the document again. A new document, closing its tab or closing
the split pane frees the cache. The toolbar's first button, at its left end
above the rail, hides the navigation sidebar (the rail with its buttons and
the open panel) and shows it again. With the sidebar hidden the reading area
takes the full width; showing it brings back the same panel, its width and its
state. The button belongs to the toolbar, so hiding the toolbar hides it too.
`Cmd`+`F` on macOS or `Ctrl`+`F` on Windows and Linux opens the Find panel and
puts focus in its field, showing a hidden sidebar first; the panel is the
application's only find control.

The tab strip is the window's title bar: the window hides the system title bar
and keeps its controls, which sit at the strip's right end, so the strip and
the title bar take one row. At the strip's left is the GoGoPDF application
icon at 24 pixels. A press on the strip's blank
room moves the window and a double click there maximizes or restores it, as
on the system title bar. The strip is the application's list of open
documents. A new-tab button follows the last tab and opens the document
chooser. An unfocused tab keeps its own surface and border so it still reads
as a tab; the chosen tab raises the text contrast and font weight and uses
the accent border.
A button at the strip's right end, before the window controls, hides the
toolbar row under the strip and shows it again; `Cmd`+`P` or `Ctrl`+`P` does the
same. Hiding the row leaves the strip, the navigation sidebar and the reading
area in place, and the button reads **Show toolbar** while the row is away.
A tab shows the file name without its `.pdf` suffix and, while the pointer is
over it, a close button on its right that takes no room as it hides. Its
context menu closes the tab, the others or all of them, or pins it: a pinned
tab is not closed by **Close Others** or **Close All**. Dragging a tab moves
it in the strip. Each loaded tab has its own viewer and keeps its document
loaded, so choosing a tab switches the displayed viewer without loading or
rendering the page again: its page, zoom, fit, rotation and page view stay as they were.
Up to eight viewers are kept for open tabs; a tab shown after its viewer was
evicted loads again, and a closed tab loses its viewer. The document's
outline, thumbnails and search state follow the displayed generation. Opening
a PDF that is already open chooses its tab instead of loading it again.

**Split view.** The **Split view** toolbar button opens a second reading pane
beside the active tab's viewer, and the tab context menu's **Open in Split
View** opens the pane on that tab. Each pane has its own `pdf.Viewer`, so
its scroll position, zoom, fit, rotation and text selection are its own. The
second pane has a floating header card naming its document, a chooser listing the open
tabs, a button that hides the header and a close button; while no document is
chosen it shows a prompt and the chooser. While split view is open, the toolbar
offers a button that reads **Hide split pane header** or **Show split pane
header** according to the header's state. The pane is a `ui.SplitPercent` whose
divider can be dragged, with at
least 240 pixels for each pane, and double-clicked to return to half of the
reading area. The reading position still follows the active tab; the toolbar
controls and the sidebar panels follow the reading pane last clicked.
Closing the tab the split pane shows empties the pane but
leaves it open; closing the pane forgets the document it showed and shows its
header again. The permission notice and the password card belong to the main
pane: the split pane reports a document that needs a password as text.

The **Recent files** panel is the same whichever tab is displayed: it lists
each document opened in the session once, most recently opened first, including
one whose tab has been closed, and choosing a row chooses that tab or opens a new
one. Opening a document adds an entry at the top of the list; opening it again
moves its only entry to the top instead of adding a second one, and nothing else
changes the list. A row's context menu removes that entry from the list, and the
title's trash button clears the list; both leave the tabs and the Files panel
alone. Neither menu offers a password action. While the list is empty the panel
says that no file is opened yet.
The **Files** panel is the opened-item explorer, also the same whichever tab is
displayed. It lists the folders opened in the session, each as a tree of its
folders and PDF files, and the PDFs opened on their own, in the order opened: a
new item is appended below the items already listed and never replaces an
earlier one. A folder opened from the action menu is expanded by default, and a
folder already listed keeps its place and expands where it is; opening another
item leaves the expansion state of the earlier trees as it was. A PDF opened on
its own from the action menu, the open dialog, a drop or the system is a
top-level row; a PDF already listed on its own keeps its single row, and a PDF
chosen inside a tree opens without adding a second row. Each tree reads one
folder at a time on a background goroutine and publishes its listing through
`Window.Update`; it shows folders and PDF files, keeps what it has read and
expands a folder when asked, so a deep tree costs one directory read per open
node. Row keys are namespaced by the top-level item, so overlapping trees and a
PDF listed both in a tree and on its own never collide. While the panel lists
nothing it says that no files or folders are opened yet. A row's context menu
opens, expands or folds, shows the item in the file manager, closes its tab
and, for a top-level item, closes the listing or moves it up and down. Only
those root rows take the list's `Reorder`, which on a touch screen lifts a row
after a long press; nested rows have their drag disabled, and the reorder
callback snaps a drop inside a tree to the next root. Closing a folder drops
the expansion of the folders its tree alone held, so an overlapping tree keeps
its own state. Context menus on the panel's title row hide the sidebar.

The page thumbnails render at a fixed width one page at a time: the viewer's
`ReadThumbnail` renders the requested page, carries the request and displayed
generations, and drops a result that belongs to another document. The panel
asks only for previews of visible rows, keeps the delivered bitmaps, and
scrolls to the page in view. A row's menu hides that page's preview or jumps
to it; `hiddenThumbs` is the set of hidden pages that the list's memo reads,
so hiding a page changes the list without rebuilding the panel. The title's
**Hidden pages** menu brings one or all of them back. The shell hands the set
to the pane's viewer with `Viewer.SetHiddenPages`, so the same page leaves the
reading view: `layout.Geometry.FitHidden` fits only the shown pages while all
positions, anchors, visible ranges and page numbers still refer to real page
indices. A hidden page takes no space, has an empty rectangle, is not placed,
rasterized or navigated to, and loses its cached rasters, tiles and metadata;
the page count and the numbering of the pages that remain do not change. The
toolbar's previous/next buttons and the page field use `HasPreviousPage`,
`GoToPreviousPage`, `HasNextPage`, `GoToNextPage` and `GoToShownPage` to skip
hidden pages and land on the nearest shown one, while `GoToMatch` and
`GoToOutline` reject a hidden target. The
viewer keeps its own set, which a refresh carries in the comparable load
viewport and a new document drops. The set, like the previews, belongs to the
displayed generation: it follows the pane's sidebar cache, and a new document,
a closed tab or a closed split pane shows every page again.

The Find panel lists every match of a query in the displayed document. The
viewer's `FindAll` scans one page per worker step, hands each snapshot to the
window thread and stops at 500 matches, reporting the list as truncated. A
snapshot carries only the matches of the pages scanned since the previous one,
with `First` giving the index of its first entry in the whole scan, so the panel
appends rows without rebuilding the list and keeps its scroll position while the
scan runs. A snapshot also carries the request and displayed generations, so a
newer scan, a load, `Clear` or `Close` retires the request and drops what it
delivers. `FindOptions` selects case-sensitive matching, which passes PDFium's
`MATCHCASE` flag, or a Go regular expression, which runs over up to 50,000
characters of the page text and maps the matched UTF-16 text indices back to the
character indices that select the match's rectangles. Each match carries the
text before and after it, collapsed to one line, only where the document permits
copying; otherwise the list shows the page alone. `GoToMatch` navigates to a row
and highlights it through the ordinary search highlight. A status line under
the field counts the matches as they arrive and when the scan ends, and `Aa`
(match case) and `.*` (regular expression) buttons beside the field set the
next scan's options. `Viewer.Find` remains the viewer's single next-or-previous
match.

Internal destinations support `XYZ`, `Fit`, `FitH`, `FitV`, `FitR`, `FitB`,
`FitBH` and `FitBV`. Destination zoom follows the viewer zoom limits. Outline
entries are scoped to the viewer and displayed generation. Search navigates to
one match at a time, wraps around the document, and starts again after or
before the current match for a repeated query. New loads cancel outline, search
and scan work. Navigation to an unmeasured page waits for its size. A failed
size read is reported through `State.Err`; a failed search is reported through
`State.Find.Err` and clears the active match.

Visible pages expose their page number, up to 8 KiB of accessible text per page
where permitted, and focusable links. Keyboard and assistive activation share
the pointer link routing. Text extraction follows PDFium's ordering and
permission flags; search highlights keep ordinary copying subject to those
permissions. Internal links use the viewer's own destination path; external
links are limited to `http`, `https` and `mailto` URLs and go through
`Options.OnLink`.

## Settings and languages

The application is written in English and Simplified Chinese. Its own text
lives in the message catalogs under [`locales`](../../locales): `en.json` is the
source language and carries each message's metadata, `zh-Hans.json` carries the
translations, and `go tool mygo generate` writes `catalog_gen.go`, the typed
accessors the shell calls. `mygo.json` names the catalog directory and source
language, and `go tool mygo i18n check` reports catalogs that disagree. A
message said in a view body follows the shown language in place, so switching
language keeps the view's state and focus, and MyGo's own controls and menus
switch with it.

The settings dialog is a modal layer split into two columns: a compact
180-pixel left sidebar and a right pane. The sidebar lists the **Settings**
title over the five section titles — **Personalization**, **System
integration**, **Updates**, **Network** and **About** — each with a small
16-pixel Lucide line icon. The section titles are a `ui.RadioGroup` of 32-pixel
rows styled as a navigation list, so a click or the arrow keys switch the pane;
a vertical rule separates the two columns. The pane shows the selected
section's page title (18px semibold) with a short secondary explanation — from
the catalog's `settings…Description` messages — above its rows. The title,
explanation and rows share one left edge and fill the pane's width inside its
24-pixel padding. Rows are separated by light rules
rather than cards, and each row pads 12 pixels above and below: its 13px medium
title and optional 12px muted note or status indicator sit on the left, taking
the room the control does not, and its control sits on the right, with both
sides centered as a whole. Every control shares one height, corner radius and
horizontal padding through the `settingsControlBase` tokens in
`app/settings.go`; segmented controls draw their track and chosen segment from
the `settingsTrackColor` and `settingsSelectedColor` light/dark tokens, while
the sidebar's hover and selected washes mix the theme's text colour into the
panel at a few percent. The body keeps one height per dialog size so switching
sections never resizes the dialog, and its footer holds only the
accent **Done** button at the right. Each section's page title and short
explanation stay fixed above a `ui.ScrollView` holding its rows; rows keep their
natural height (`NoShrink`) and scroll with a scrollbar when a section's rows
outgrow the view, clipped to the scroll viewport rather than overlapping the
footer. The dialog is a `ui.DialogBase` whose panel width, body height and
top-left margins come from `d.settingsGeometry` reading the `settingsW`,
`settingsBodyH`, `settingsX` and `settingsY` signals. Invisible strips and
squares along the four edges and four corners drag to resize between
`settingsMinWidth` (560) / `settingsMinBodyHeight` (240) and what fits inside
`settingsOuterMargin` (24) of the window, moving only the dragged edges so the
opposite ones stay put; the right pane's rows widen with the panel. The size
last dragged to is kept in memory for the app's run, and `openSettings` resets
X/Y to center the dialog on each open (a negative X or Y centers on that axis),
clamped to a window that shrank. The **About** section shows the version the app
runs (`currentVersion`) and the project's GitHub address
(`https://github.com/RungePei/GoGoPDF`) as a `ui.Link` that opens in the
browser. Every setting applies and is kept as it changes, so **Done** only
closes the dialog; the dialog opens at 720 pixels wide with a 448-pixel body,
fits a 760-pixel window and scrolls its rows when needed. The
**Language** row
of Personalization lists **Follow system**
first, which is the default, and then the catalog languages by their autonyms
through `ui.SelectNamed` over `languageChoices()`; `languageName` names each
choice, saying the follow choice in the shown language and each language by its
autonym. The chosen value goes to `mygo.App.SetLocale`, which applies it at once
and keeps it for the next launches, and whose empty tag follows the user's
languages again. `openSettings` fills the row from `mygo.App.ChosenLocale`, which
is empty while the app follows the system, so the row shows the choice the next
launch keeps rather than the language the system resolves to now. MyGo matches
the user's languages against the catalog languages and falls back to the source
language, so a system language the app is not written in shows English.

The **App theme** row lays its three choices out flat through `ui.Segmented`: it
follows the system's appearance, or forces a light or dark one. The choice goes
to `mygo.Theme.SetSource`, so the palette and the parts MyGo draws itself, as
the title bars and menus of Windows, switch together, and it is kept under the
`appearance` key of `preferences` in the application's user data. Without a
stored choice the window follows the system. The toolbar's appearance switch
calls the same theme source with a temporary explicit light or dark choice: it
flips what the window shows for this run, writes no preference and leaves the
appearance setting and its row as chosen. The temporary choice ends when it
matches the chosen appearance again or when the settings dialog chooses an
appearance, which takes over at once.

Under the app theme row, **PDF theme** is a `ui.Switch` over the window's
`pdfFollow` signal, with a note saying it only makes PDF pages follow the app
theme and is independent of the app theme above. It is on by default; while it
is on, pages are toned
in the dark appearance and left as drawn in the light one. Turning it off returns
the manual `pdfDark` choice to normal, so pages show their normal colors whatever
the appearance; the switch and the manual choice are kept under the `pdfFollow`
and `pdfDark` keys of `preferences`. The toolbar's **Invert page colors** button
temporarily flips the tone pages show without changing the switch, the manual
choice, their kept values or the settings row; once the flipped tone matches the
one the settings choose, the temporary tone ends and the settings decide again.
Choosing either setting in the dialog also ends the temporary tone and takes
over.

The accent row offers the six presets as one `ui.RadioGroup` of round colour
swatches. Each swatch is a `ui.RadioBase` whose label and tooltip name its
colour, with a dot filled in the preset colour and an accent ring around the
dot while chosen; the arrow keys move among the swatches and the chosen one is the
group's Tab stop. Choosing one writes its index into the window's `accent`
signal; the view rebuilds both the light and dark themes from that preset and
calls `SetThemes`, so the rail's active icon, toolbar toggles, the chosen
tab's border, selected rows, primary buttons, toggles, focus rings, text
selection and find highlights change together. The choice is kept as the
preset id under the `accent` key of `preferences`, and the first preset, blue,
is used while none was stored or the stored id names no preset.

Below accent color, **Restore last session** is a `ui.Switch` over the window's
`sessionRestore` signal with a short note. It is on by default; the choice is
kept under the `restoreSession` key of `preferences` (`savedSessionRestore`).
`setSessionRestore` writes the signal and persists the choice; turning it off
also deletes the stored `session` key so re-enabling later cannot restore a
stale session.

The settings button, a gear at the toolbar's right end, stays enabled without
a document because the language, appearance, accent and page colors belong to
the window, not the document. The viewer's own labels (`pdf.Labels`) stay
outside the catalogs: the viewer does not depend on the shell, and the shell
passes them in `pdf.Options.Labels` at each viewer's creation and through
`Viewer.SetLabels` when the language changes. English is the viewer's default;
for a Chinese locale the shell passes its own Chinese label set, which lives in
the application. The page's context menu and
accessible page names follow a label signal, so switching language reaches
them at once.

The **Default PDF application** row in System integration is shown where the
platform has a default application choice; the System integration title is
left out of the sidebar where it does not. On Windows the app reads the user's choice for `.pdf` from the
registry (`UserChoiceLatest` or `UserChoice` under Explorer's `FileExts\.pdf`):
the ProgID `com.gogopdf.viewer.pdf` that MyGo's installer writes for the file
association declared in `mygo.json` means GoGoPDF is the default. On macOS
`defaultpdf_darwin.go` asks Launch Services for the handler of
`com.adobe.pdf`, and on Linux `defaultpdf_linux.go` asks `xdg-mime` for the
`gogopdf.desktop` entry. A status indicator under the title reports the state
as **Not set** with a neutral dot or **Set as default app** with a success dot,
and the row offers the **Set as default** button only while GoGoPDF is not the
default. Windows does not let an application set its
own default handler: the button opens the Default apps page of Settings at
GoGoPDF's registered entry (`ms-settings:defaultapps?registeredAppUser=GoGoPDF`)
through `ShellExecute`; macOS and Linux change the handler directly. A note
beneath the row says when the system settings were opened to finish the choice
or when they could not be opened. `openSettings` reads the state each time the
dialog opens.

The Windows installer's additions live in
[`packaging/windows/installer.nsh`](../../packaging/windows/installer.nsh),
named by `windows.installerInclude` in `mygo.json`, so MyGo includes it after
MUI2. Its `customInstall` macro writes the per-user
`Software\GoGoPDF\Capabilities` key, the `Software\RegisteredApplications`
entry and the ProgID's `FriendlyAppName`, which make GoGoPDF appear in
**Default apps** and in the **Open with** dialog. MyGo's file-association
template already writes the `.pdf` class and its `OpenWithProgids` entry.
`customUnInstall` removes the entries again.

## Online updates

The application checks the newest release of its GitHub repository — the
`RungePei/GoGoPDF` source `updateSourceRepo` names in
[`app/update.go`](../../app/update.go) — and downloads the release's install
package to install it. `mygo build -upload` publishes the installers and the
signed update files of a release there (see the [development
guide](development.md#publish-updates)); a check reads the release through
the GitHub API and compares its tag with the running version by
`mygo.CompareUpdateVersions`. A draft or a prerelease is never the API's
"latest" release, so it is never offered. A check reads the source without
credentials, so a repository of updates an installed app checks is public;
`GH_TOKEN` or `GITHUB_TOKEN` in the environment raises the API's rate limit
and reads a private one while the app is in development.

A check authenticates a release before offering it. The `Packages` workflow
signs `SHA256SUMS` with the Ed25519 key of `updates.publicKey` in
[`mygo.json`](../../mygo.json) and uploads `SHA256SUMS.sig` beside it. The
signature binds the checksums' SHA-256 digest to the release version; the app
verifies it before attaching each asset's signed digest, and refuses any
release that has no valid signature or no checksum for the chosen installer.
`fetchInstaller` hashes the bytes as it downloads, checks cached files against
the same digest, and deletes a file that does not match, so an unsigned or
tampered package is never launched. The update window shows the notes of the
signed platform update manifest (`update-<target>.json`) where available and
falls back to GitHub's release body otherwise. Check requests time out after
30 seconds and downloads after 10 minutes, with a 30-second response-header
timeout, so a stalled connection cannot hold a check open indefinitely.

The package a check offers is the one the release built for the running
system and architecture: `gogopdf-setup-<version>-<arch>.exe` on Windows,
the universal `.dmg` on macOS and, on Linux, the `.deb` or `.rpm` package of
the distribution's family (Debian, Ubuntu and their derivatives take `.deb`;
Fedora, RHEL, openSUSE and theirs take `.rpm`), else the `.tar.gz` archive
that `install.sh` installs. The family comes from the `ID` and `ID_LIKE`
fields of `/etc/os-release`. A package named for another architecture is
never taken for this one, and a release with no package for the system shows
a note and opens its release page instead of downloading.

A check that finds a newer version puts the tab strip's update button at the
row's right end, before the toolbar toggle. Its download icon opens the
update window, and once the install package is downloaded its package icon
runs that package instead. The window names the version the app runs and the
newest one and scrolls the release's notes below them. **Download installer**
downloads the package in front of the progress bar and **Download in
background** behind the window. **Close**, filled with the app's accent,
closes the window when it offers no update action (up to date, checking,
failed or downloading); beside a download or install action, **Later** closes
it as a secondary button so the row keeps one primary action. The
download lands in the `updates` folder of the user's data, and a package an
earlier run downloaded stands for its version again while its file is there;
a Linux archive also needs the `install.sh` beside it. **Install** runs the
package: the Windows installer replaces the application's files and the
Linux archive's `install.sh` replaces the user's copy, so the application
quits in its way; a `.deb`, `.rpm` or `.dmg` the system opens leaves it
running. The **Check for updates** row in Updates has a **Check now** button
that opens the update window and checks at once, and a status indicator under
its title reports a check in progress, that the app is up to date, the newer
version found, or a failed check; the window's own lines say that the app is
up to date or that a check or a download failed.

The **Automatic update checks** row chooses between the two strategies the
application schedules itself in `app/update.go`: **At startup** runs one check
about ten seconds after the window opens, once per launch, and **Every day**
runs one a day after the last successful check, soon after launch while that
day is past and within the hour again after a failed one. A check runs off the
window thread and changes nothing while no newer version is out.

Checks and downloads reach GitHub through the proxy the **Update proxy** row
of Network chooses: the proxy of the system's settings, which `netproxy`
follows, or one the user types in under **Proxy address**, which is shown only
while the manual choice is active. A typed address must be a proxy URL Go's
transport speaks — `http`, `https` or `socks5` with a host, as
`http://127.0.0.1:7890` — and the note beside its title names the accepted
formats, changing to a danger-coloured message and leaving the client as it was
while the address does not parse. The choice hands the checks their HTTP
client at once: a transport from `netproxy.Transport().Clone()` with its
`Proxy` pointed at the typed address alone for the manual choice, so the
typed address wins over the environment and the system's answer. The check
strategy, the proxy choice, the typed address, the time of the last check
and the downloaded package are kept under the `updateCheck`, `updateProxy`,
`updateProxyURL`, `updateLastCheck` and `updateDownload` keys of
`preferences`.

## Reading positions

`Viewer.Position` reports where the document is being read, and
`LoadOptions.Start` opens a new document there. A `Position` holds a zero-based
page, a fraction of its height and an offset in points from that page's top or,
with a fraction of 1, from its bottom; the zero value is the top of the
document. A load plans its first layout from the start, so the target page is
measured and rendered first instead of the document scrolling there after its
first page. A start belongs to a document that has not been read yet: a refresh
ignores it and keeps the position it shows, and a viewport the reader has
scrolled keeps its own anchor.

The application keeps one position per file under the `reading-positions` key
of `preferences` in the application's user data, and opens each file where the
last run left it. An entry is keyed by the file's absolute cleaned path, so
different spellings of one path share one entry, and holds the position with
the time it was reported. The store holds the 200 most recently read files and
retires the oldest entries first. Positions come from the viewer's state
changes while the document is displayed and are written 400 ms after the last
change, so scrolling does not write on every step; the position is flushed at
once when another document replaces the displayed one or the window closes. The
sample the window opens on the first launch after an installation has no path
and is not remembered.

## Session restore

The window keeps its tabs, chosen tab and layout under the `session` key of
`preferences` in the application's user data, and the next launch restores
them: the tabs in order with their pinned state and reading place (page,
point on the page, zoom, fit, rotation and page view), the chosen tab, the
sidebar panel and its width, the split view's document, width and header
state, the reading pane the sidebar follows, hidden-toolbar mode, hidden-sidebar
mode, the Recent files panel's documents, the Files panel's opened items and the
expanded folders. A session saved before the Files panel listed every opened
item has only one explored folder; it restores as that folder's tree below its
opened documents' PDF rows. A tab whose file no longer exists is dropped, and a
chosen tab that is dropped gives the choice to the first tab that remains. The
sample's tab is dropped too: a session never brings the sample back. If nothing
restores, the window opens the embedded sample once, in the application's
language, and marks it under the `sampleOpened` key of the same preferences, so
the sample shows only on the first launch after an installation; every later
launch without a restorable session starts with an empty window. The session is
written when the window closes, before its viewers close. Both steps are gated
by the `restoreSession` preference (the `sessionRestore` signal, default true):
while it is off, `restoreSession` skips reading `session` and `saveSession`
skips writing it, so a plain launch starts with an empty window. The window's
own bounds and maximized state come
from the window state MyGo keeps under the `main` key of the same directory.

The Find panel's query and options, the password field and the
remove-password dialog, the hidden page previews, open menus and transient
dialogs are not restored.

## Native resources

The PDFium SDK comes from `pkg-config` (`pdfium`, version 8193) as a CGO build
dependency of `go-pdfium`. [`scripts/setup-pdfium.sh`](../../scripts/setup-pdfium.sh)
downloads the pinned chromium/8193 archive with its SHA-256 check, extracts it
under `.pdfium/` and sets `PKG_CONFIG_PATH`; its targets (`linux-x64`,
`linux-arm64`, `windows-x64`, `windows-arm64`, `mac-x64`, `mac-arm64` and
`mac-universal`) prepare the SDK each platform's package links against.
[`scripts/build-linux.sh`](../../scripts/build-linux.sh),
[`scripts/build-windows.sh`](../../scripts/build-windows.sh) and
[`scripts/build-macos.sh`](../../scripts/build-macos.sh) build `pdfium-worker`
with CGO and stage it with `libpdfium.so`, `pdfium.dll` or
`libpdfium.dylib` under `resources/<goos>-<goarch>/`, which MyGo installs
beside the executable or in `Contents/Resources`. The Linux worker links
with `-Wl,-rpath,$ORIGIN` and the macOS worker with
`-Wl,-rpath,@loader_path`, so each finds the PDFium library in its own
directory after installation; on Windows `pdfium.dll` sits beside
`pdfium-worker.exe`, and the worker is built with `-ldflags="-H=windowsgui"`
so starting it from the GUI app does not allocate a console window.
MyGo lipos the arm64 and amd64 macOS workers and the universal
`libpdfium.dylib` into the universal app and signs them with it.
`internal/pdfium.resolveWorker` locates the worker executable, named
`pdfium-worker.exe` on Windows, from `Options.LibraryPath`,
`GOGOPDF_PDFIUM_WORKER`, the executable directory, the working directory or
`PATH`; the app passes the MyGo resource directory as `Options.LibraryPath`.
The `resources` entries of `mygo.json` ship `LICENSE` and the PDFium notices
(`third_party/pdfium`, installed as `pdfium/`) in every package, and
third-party notices are in
[third_party/pdfium](../../third_party/pdfium/README.md).
