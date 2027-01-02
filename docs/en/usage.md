# Using GoGoPDF

[简体中文](../zh-CN/usage.md)

GoGoPDF is a standalone desktop PDF reader. The first launch after an
installation opens a bundled two-page sample in the application's language,
English or Simplified Chinese, and the sample does not open again after that.
Open another local file by double-clicking a PDF associated
with GoGoPDF, naming its path on the command line, dropping it on the window,
choosing it from the **Files** panel's action menu, or pressing `Cmd`+`O` on
macOS or `Ctrl`+`O` on Windows and Linux. A second launch hands its file to the
running window instead of opening another one, and brings that window to the
front.

## Run

From the repository root:

```sh
bash scripts/setup-pdfium.sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
go tool mygo dev
```

The PDFium worker must be built first. The application looks for it in the
executable directory, the working directory and `PATH`; `GOGOPDF_PDFIUM_WORKER`
points at another path. The [development guide](development.md) lists the
local checks.

## Reading

The tab strip is the window's title bar, with minimize, maximize and close at
its right end: drag its blank room to move the window, and double-click there
to maximize or restore it. It names the open documents without their `.pdf`
suffix. The GoGoPDF application icon sits at its left, and a new-tab button follows the last tab
and opens the file chooser. Opening another PDF opens it in a new tab; a file that is already
open is chosen instead. Hover a tab to see its close button, or press
`Delete` on the focused tab. Right-click a tab for **Close**, **Close
Others**, **Close All** and **Pin Tab**: a pinned tab is not closed by
**Close Others** or **Close All**. Drag a tab to move it in the strip.

**Split view.** Choose **Split view** on the toolbar to open a second reading
pane beside the page. Its **Choose document** button lists the open tabs; you
can also right-click a tab and choose **Open in Split View**. The pane scrolls,
zooms and selects text on its own. Drag the divider between the two panes to
resize them; double-click it to return to equal halves. The close button at the
pane's top right closes the pane; the button to its left hides the pane's
header, and the toolbar's **Show split pane header** button shows it again. The
toolbar and the sidebar follow the reading pane last clicked: its **Find**,
**Document outline** and **Page thumbnails** panels show that pane's document,
the **Recent files** and **Files** panels mark it, and the toolbar's page,
zoom, fit, page view and rotation controls show and change that pane's viewer.
Outline, thumbnail and find results are kept while you switch between panes,
and released when a document, its tab or the split pane closes. Closing the tab
the pane shows leaves it empty with **Choose document**.

At the toolbar's left end, above the navigation rail, a sidebar button hides
and shows the navigation sidebar. The rest of the toolbar groups page
navigation (previous page, the page field, the total page count and next
page), zoom (zoom out, the zoom percentage field and zoom in), the fit modes
(**Fit page** and **Fit width**), page views (**Single page**, **Two pages**
and **Three pages**), and a bordered group with the appearance switch
(**Switch to dark appearance** or **Switch to light appearance**) and
**Invert page colors**. After it come the icon-only **Rotate clockwise**,
**Split view**, split pane header toggle (shown while split view is open) and
settings buttons. Each view action has one button on the toolbar; hiding the toolbar row
uses the button at the right end of the tab strip. The page, zoom, fit, page
view and rotation controls follow the reading pane last clicked. Page numbers
are one-based. Enter a page number and press Enter to jump to it.

- **Zoom.** Use the minus and plus buttons, enter a percentage in the zoom
  field and press Enter to jump to it, use the pointer wheel with `Ctrl` or
  `Cmd`, or click the **Fit width** and **Fit page** toolbar buttons. Zoom is
  relative to the fit scale and is clamped between 50% and 400% unless the
  viewer was created with other limits; an entry outside that range clamps to
  the nearest limit, and an invalid entry restores the current zoom.
  **Rotate clockwise** turns the page view by 90 degrees.
- **Page view.** Choose **Single page**, **Two pages** or **Three pages** on
  the toolbar to show that many pages side by side in each row. A new
  document starts with one page per row.
- **Navigation sidebar.** The icon rail at the left edge opens one panel at a
  time. The toolbar button above the rail hides the rail and the open panel
  together, giving the pages the full width; click it again to show them with
  the same panel open. **Files** lists every folder and PDF you open, in the
  order opened: each new item is added below the items already listed instead
  of replacing them. A folder shows as a tree of its folders and PDF files:
  select a folder to expand or fold it, and a PDF to open it in a new tab. A
  newly opened folder is expanded at first; opening another item keeps each
  folder's expansion as you left it. A PDF opened on its own is a row of its
  own, and choosing a folder or PDF in the tree keeps that single listing. The
  button beside the **Files** title opens a menu to choose a folder or a PDF
  file to open; a PDF chosen there is added below the items already listed and
  leaves the folder trees unchanged. Right-click a file or folder to open it,
  close its listing or show it in the file manager; a row inside a folder tree
  can also expand or fold and close its tab.
  **Close** takes the top-level item out of the panel without closing its tab,
  so the list stops growing, and **Move Up** and **Move Down** order those
  items. On a touch screen, hold a top-level row to lift it and drag it into
  place; on the desktop, drag the row. The rows of a folder's tree stay under
  their folder.
  **Recent files** lists each document opened in the session once, most recently
  opened first, including documents whose tab is closed, and the list is the
  same in every tab: select a row to choose its tab or reopen the document in
  a new tab. Opening a document adds an entry at the top of the list; opening
  it again moves that entry to the top instead of listing it twice, and nothing
  else changes the list. Right-click a row to remove that one entry; the
  title's trash button clears the whole list. Neither closes a tab or changes
  the Files panel, and the menu never offers **Forget password**.
  **Find** lists every match of a keyword in the document with the text around
  it: type a query and press Enter, then select a row to jump to that match. A
  status line under the field counts the matches while the scan runs and when
  it ends; the `Aa` button beside the field matches case and `.*` treats the
  query as a regular expression. Results arrive a page at a time, so a long
  document lists its first matches before the scan finishes, and the list
  keeps its place. Right-click a match to go to it.
  **Document outline** shows the PDF's bookmarks as a tree: select an entry to
  jump to its page, and the entry at the reading position is highlighted.
  Right-click an entry to jump to it or expand and fold its children.
  **Page thumbnails** shows every page as a preview with its number: select one
  to jump there, and the page in view is highlighted. Right-click a preview to
  jump to its page or **Hide page**, which takes that preview and the page
  itself out of the reading view; the **Hidden pages** button beside the title
  brings one or all of them back. The remaining pages keep their numbers, and
  the page controls skip hidden pages: previous, next and a typed page number
  land on the nearest page that is still shown.
  Hidden pages belong to the document shown: another document, a new load or a
  closed tab shows them all again. Right-click a panel's title row to hide the
  sidebar. Select the active icon again to hide the panel, and drag its edge to
  resize it.
- **Find.** Press `Cmd`+`F` or `Ctrl`+`F` to open the **Find** panel with
  focus in its field; a hidden sidebar comes back first. Enter runs the scan, which lists every match in the document instead of
  stepping through them one at a time. Only `Aa` matches case, and only `.*`
  treats the query as a regular expression; changing either option scans
  again. A document that forbids copying lists its matches without the
  surrounding text.
- **Selection and links.** Drag over page text to select it and press `Cmd`+`C`
  or `Ctrl`+`C` to copy, where the document permits copying. Click an internal
  link to jump within the document; web and email links open with the system
  handler. Right-click for the page context menu: copy the selection, zoom and
  fit the page. Its labels follow the language the application shows.
- **Passwords.** If a file is encrypted, a card in the middle of the reading
  area asks for the password and focuses the field; **Unlock** tries it. An
  incorrect password is reported above the field, which keeps its text so it can
  be corrected, and retrying the file on screen leaves its pages displayed. Set
  **Remember password** to open the same file without asking next time; a
  remembered password the file no longer accepts is forgotten. A failed or
  canceled load of another file leaves the current document on screen.
- **Restrictions and removing a password.** Once a password-protected PDF
  opens, a bar above the pages names what its permissions withhold, such as
  copying text or printing; a file without encryption shows no bar. Dismiss it
  with its close button when it is in the way; it returns for the next
  document. Right-click a PDF in the **Files** or **Recent files** panel and
  choose **Remove password…** to rewrite it without encryption: GoGoPDF asks
  for its password, then replaces the file in place. The **Files** panel also
  offers **Forget password**, but only while a password for that file is saved
  in the credential store; choosing it deletes the saved password.
- **Resume.** A file opens where you last left it: the application keeps one
  position per file, keyed by its path, and restores it the next time the file
  is opened. The 200 most recently read files are kept, and a file without a
  stored position opens at its top.
- **Session restore.** The next launch reopens the window as you left it: the
  tabs in their order with the chosen tab, pinned tabs and each tab's reading
  place, the sidebar panel and its width, the split view, hidden-toolbar mode,
  hidden-sidebar mode, the Recent files list, the folders and PDFs listed in
  the Files panel, and the window's size and position. A tab whose file is
  gone is left out, and the sample is never restored from a session. If
  nothing is left, the window starts empty: the sample opened only on the
  first launch after an installation. Turning off **Restore
  last session** in Settings → Personalization skips restoring the session on
  launch and stops saving it on close (the window's own size and position still
  follow the system window state).
- **Chrome.** The button at the right end of the tab strip, before the window
  controls, hides the toolbar row under the strip and shows it again;
  `Cmd`+`P` / `Ctrl`+`P` does the same. The tab strip, the navigation sidebar
  and the reading area stay, so the pages get the room the row took, and the
  button reads **Show toolbar** while the row is away. Hiding the toolbar also
  hides its sidebar button.
- **Day and night and page colors.** The toolbar's appearance button shows a
  moon while the window is light and a sun while it is dark; pressing it
  switches the window to the opposite appearance for the current run only,
  without changing the **App theme** setting or the choice kept for the next
  launches. **Invert page colors** switches PDF pages between their normal and
  inverted colors in the same temporary way, without changing the **PDF theme**
  setting. Both switches last for the current run until the settings choose a
  state again or GoGoPDF restarts.
- **Settings.** The gear button at the toolbar's right end opens the settings
  dialog, a compact modal window split into a left sidebar of section titles —
  **Personalization**, **System integration**, **Updates**, **Network** and
  **About** — each with a small line icon, and a right pane showing the selected
  section under its page title and short explanation; clicking a title or
  moving among them with the arrow keys switches the pane. Each row keeps its
  title and, where useful, a smaller note or status indicator on the left and
  its control on the right; the controls share one height and rounded shape,
  and every change applies at once and is kept for the next launches. Dragging
  any edge or corner of the dialog resizes it: the opposite edges stay put,
  settings rows widen with the panel, and the size is remembered for as long
  as the app runs while rows scroll when the panel is made shorter. The
  footer holds only the accent **Done** button at the right, which closes the
  dialog.
  **Personalization** holds **Language**, **App theme**, **PDF theme**,
  **Accent color** and **Restore last session**. **Language** chooses the language the application shows:
  its first choice, **Follow system**, is the default and follows the system's
  languages, showing English where none of them is one the app is written in;
  the other choices are the languages it is written in, English and Simplified
  Chinese, each listed by its own name. The choice reaches the toolbar, the
  panels, the Find panel, the context menus, the page's own context menu and the
  dialogs at once. **App theme** lays its three choices out flat: **Follow
  system** follows the desktop's light or dark appearance, while **Light** and
  **Dark** force a light or dark window; the choice also ends any temporary
  toolbar appearance, and the system's appearance is used until one is chosen.
  **PDF theme** is a switch, on by default, that only controls whether PDF pages
  follow the app theme: in the dark appearance the viewer tones the pages too,
  so the page background becomes the window background and the text turns
  light. Turning the switch off keeps pages in their normal colors whatever the
  app theme and leaves inversion to the toolbar's **Invert page colors**
  button. **Accent color** offers six round swatches: blue (the default),
  violet, teal, green, orange and rose. The chosen swatch shows an accent ring
  around its colour dot; choosing one recolours selected controls, highlights,
  text selections and focus rings at once. **Restore last session** is a switch,
  on by default, that reopens the previous tabs and layout at launch and saves
  them when the window closes. Turning it off clears the saved session, does not
  save the current state on close, and opens the sample on the next plain launch.
  **System integration** holds **Default PDF application**, whose status
  indicator reads **Not set** or **Set as default app**. **Set as default**
  asks the system for the choice and shows only while GoGoPDF is not the
  default. On Windows the button opens the Default apps page of Settings for
  GoGoPDF, where the user confirms it, and reopening the dialog shows the new
  state; after installation GoGoPDF is also listed under **Open with** for a
  PDF file. The System integration section is hidden on platforms without a
  default app setting.
  **Updates** holds **Automatic update checks**, with **At startup** and
  **Every day**, and **Check for updates**, whose **Check now** button opens the
  update window and checks at once (see **Updates** below). The row's status
  indicator says when a check is running, when the app is up to date, the newer
  version found, or that a check failed.
  **Network** holds **Update proxy**: **Follow system** uses the system's proxy
  settings, and **Manual** reveals a **Proxy address** row, where an address
  such as `http://127.0.0.1:7890` is typed. Its hint names the accepted HTTP,
  HTTPS and SOCKS5 formats, and an address that does not parse shows a danger
  note and is not used. **About** shows the version the app runs prefixed with
  `V` and the project's GitHub address, which opens in the browser when
  clicked. The settings button works without an open document.

## Annotations

The **Annotate** toolbar button turns annotation mode on and off. While it is
on, a second bar below the toolbar centres the annotation tools, the colours
and opacity, the undo and redo buttons and the switch that hides the
annotation overlay; the bar is hidden together with the toolbar row.
Annotations are drawn over the pages in GoGoPDF and saved next to the PDF; the
PDF itself is not changed unless you export a copy.

- **Creating annotations.** Choose a tool on the annotation bar and use it on
  a page:
  - **Highlight**, **Underline** and **Strike out** mark text: drag across the
    text, or across several lines, and each text line gets its own part of the
    markup.
  - **Note** places a text note: click where the note should sit and its editor
    opens for typing the comment.
  - **Rectangle** and **Ellipse** draw a shape by dragging from one corner to
    the opposite corner; **Line** and **Arrow** draw from the start point to
    the end point; **Ink** draws freehand as you drag.
  - **Select** is the pointer for choosing and editing existing annotations.
    With annotation mode off, the mouse keeps selecting text and following
    links as usual.
- **Editing on the page.** Click an annotation to select it. Drag its body to
  move it, drag a corner or end handle to resize it, and press `Delete` or
  `Backspace` to remove it. Double-click a text note, or use the **Edit
  annotation** action in the panel, to change its comment. For types other
  than **Note**, the dialog labels this field **PDF comment** with an
  explanation below it: the text is never drawn on the page. It is the line
  under the type name in the sidebar card, appears in a tooltip when the
  pointer rests on the annotation in reading mode or with **Select** (creation
  tools and active drags suppress it), and is exported as the native PDF
  `/Contents` comment. **Note** keeps its own note wording. Clicking a spot
  that is not an annotation clears the selection frame and its handles and
  saves any pending changes to the companion file at once. This also works
  while a creation tool is still active after drawing an annotation: a plain
  click elsewhere only clears its frame and saves, without drawing a new
  annotation (a drag starts a new one). In the edit dialog, clicking outside
  the dialog saves the comment like **Save**, closes the dialog and clears the
  selection frame; `Escape` and **Cancel** close it without saving. `Escape` cancels a
  drag in progress, then clears the selection; a further `Escape` leaves the
  active creation tool for **Select**, and another leaves annotation mode.
  The window takes `Escape` wherever the focus is, except in dialogs and text
  fields.
- **Colours and opacity.** The six swatches are yellow, green, blue, pink,
  purple and red; the plus button next to them opens a dialog for a custom
  `#RGB` or `#RRGGBB` colour. The controls hold the remembered default of the
  target type — the selected annotation's type when there is one, otherwise
  the active tool — rather than the selected annotation's own style, so a
  chosen colour and opacity stay put while other annotations are selected. A
  change updates the selected annotation and the remembered default together,
  and the defaults are kept for the next launches. Highlights range from 15%
  to 80% opacity; the other types from 20% to 100%.
- **Undo and redo.** The annotation bar's **Undo** and **Redo** buttons, or
  `Cmd`+`Z` / `Ctrl`+`Z`, `Cmd`+`Shift`+`Z` / `Ctrl`+`Shift`+`Z` and `Ctrl`+`Y`,
  undo and redo the annotations of the tab the sidebar follows. Each tab has
  its own history, consecutive changes of one slider or drag merge into one
  step, and a focused text field keeps these keys for its own undo and redo.
- **Annotations panel.** The **Annotations** entry on the navigation rail
  lists the document's annotations under a heading per page. Type the words to
  look for in the search field, or filter by type or colour. Click a row to
  centre the annotation in the reading pane and select it; the edit and delete
  buttons, or the row's context menu, edit or remove it. If the filters hide
  every annotation, the panel says so; with no annotations it shows the empty
  hint. The trash button at the right of the panel's title bar (**Delete all
  annotations**) asks for confirmation showing how many GoGoPDF annotations
  will be removed. **Cancel**, `Escape` or clicking outside the dialog closes
  it without deleting; **Delete all** removes every GoGoPDF annotation of the
  document, clears the selection, and immediately writes the change to the
  companion file. Annotations embedded in the PDF itself are not affected, and
  the deletion is one undo step you can revert with **Undo** during the session.
  The button is disabled when the document has no GoGoPDF annotations. The eye
  button on the annotation bar hides the GoGoPDF overlay from the pages and
  shows it again.
- **Annotations stored in the PDF.** The panel's **Annotations in the PDF**
  section lists annotations that the PDF file already carries. Supported ones
  (highlight, underline, strikeout, text note, rectangle, ellipse, line, ink)
  can be imported one by one or with **Import all**; the others, such as links,
  stamps or free text, are listed with the reason they cannot be imported.
  Existing PDF annotations stay read-only in GoGoPDF; import one to edit it.
- **Exporting a PDF copy.** **Export PDF copy…** asks for the destination of a
  new PDF file with the annotations written as native PDF annotations. The
  original PDF is left unchanged. The report that follows names the copy,
  counts the exported annotations, lists any annotation that could not be
  exported with its reason, and shows warnings. Highlight, underline,
  strikeout, text note, rectangle, ellipse and ink are exported; **Line** and
  **Arrow** are not, because PDFium cannot create a native line annotation and
  PDF has no arrow annotation subtype, and they are listed in the report.
- **Saving and restoring.** Annotations are saved in a companion file next to
  the PDF, named after it with `.GoGoPDF.json` added (`example.pdf` saves in
  `example.pdf.GoGoPDF.json`); changes are written shortly after they are made
  and when the tab or window closes. Opening the same PDF again restores its
  annotations. If the PDF is moved or renamed within its folder, its companion
  file is found by the document's fingerprint and saved at the new path. If the
  PDF's content changed, a prompt asks whether to keep the annotations saved
  for the other version or discard them. If the companion file is damaged or
  was written by a newer GoGoPDF, the panel says so and the file is left
  untouched while annotations are not saved. The bundled sample is never saved.

## Updates

When a newer version is out on GitHub, an upgrade button appears at the right
end of the tab strip. It opens the update window, which names the version the
app runs and the newest one and shows the release notes. **Download
installer** downloads the install package with its progress in the window,
and **Download in background** behind it; once the package is downloaded, the
window's **Install** button and the tab strip's button run it, and where the
installer replaces GoGoPDF's files the app quits in its way. A release with
no package for the system offers its release page instead.

## Limits

A document may be up to 256 MiB and 100,000 pages. Reading a large document
is virtual: pages are measured and rendered as they come into view.
