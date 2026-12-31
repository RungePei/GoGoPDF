# GoGoPDF development guidelines

GoGoPDF is a read-only desktop PDF viewer built with Go, MyGo Native UI and
PDFium. PDF rendering runs in a `go-pdfium` multi-threaded worker process. See
the [user guide](docs/en/usage.md), the [design](docs/en/design.md) and
the [roadmap](docs/en/plan.md).

## Project language

Write all project-authored material in English: source comments, Go
documentation, default UI text, command help, errors, logs, test messages,
configuration comments and commit messages. Keep English as the source
documentation language. Maintain `README.zh-CN.md` next to `README.md` and
mirror `docs/en/` under `docs/zh-CN/` with the same filenames. Link both
language versions near the top of each page and update a translation in the
same change as its English source.

## Principles

- Prefer the standard library and existing MyGo components. Add abstractions,
  options and dependencies only when a caller needs them.
- Update the design and agree on the direction before changing the viewer
  interface, input ownership, shutdown or refresh behavior, supported platforms
  or packaging. Fix deviations from a documented contract against that
  contract.
- The viewer loads PDF bytes, a local path or a local random-access source,
  displays pages and handles navigation. The application owns file monitoring,
  path authorization, persistence, export and external opening policy. The
  viewer is read-only.
- Keep behavior and Go documentation in sync. Verify changes through the
  application and keep application-specific types outside the viewer packages.

## Packages and code

- `pdf/` is the viewer implementation: MyGo view, input, UI-thread state, cache
  and worker scheduling. `internal/layout` computes page geometry and viewport
  offsets without UI or FFI dependencies. `internal/render` defines shared page
  dimensions, raster keys and budgets.
- `internal/pdfium` is the `go-pdfium` multi-threaded adapter: library
  loading, native handles, rasterization, text and metadata extraction.
  `cmd/pdfium-worker` is its worker process: `main` calls
  `worker.StartWorker(nil)` and does nothing else.
- `app/` is the GoGoPDF application shell. Core packages do not import
  the command or the application.
- Explain constraints and reasons in comments. Organize files by responsibility.
- Load the guidance a task needs from the MyGo CLI with `go tool mygo skills`;
  for MyGo UI or lifecycle work, run `go tool mygo skills get maintenance`. Read
  files before editing and keep changes scoped to the task. Check the pinned
  MyGo source with `go list -m -f '{{.Dir}}' github.com/egoist/mygo` and its
  `ui/doc.go` before relying on a UI API.

## Icon design system

- Use Lucide Icons (https://lucide.dev) only. Do not mix in another icon
  library, emoji or hand-drawn symbols. Icons are outline SVGs on a 24×24
  canvas with a 2px stroke, round caps and round joins, and use the current
  theme's text colour by default. Do not add gradients, shadows or colour
  fills to ordinary icons.
- Sizes: 18px in toolbars, 20px in the navigation rail, 16px for small
  actions. Every icon button has at least a 32×32px hit area and centres its
  icon.
- States: secondary text colour at rest, stronger contrast on hover, the
  accent when selected, lower opacity when disabled, slight press feedback
  when active.
- `app/icons/` holds the SVG assets and `app/icons.go` is the icon registry.
  Components refer to icons by name through `iconElement`; do not draw or
  embed icons in components. When Lucide lacks a suitable icon, pick a close
  semantic match first, and only then design a custom 24×24 outline SVG in
  the same style.
- Check for mixed icon styles, stroke or size drift, vertical alignment with
  text, clarity in both themes and sharpness at different display scales.

## PDFium worker rules

- PDFium is accessed only through `go-pdfium/multi_threaded`. Do not use the
  in-process or single-threaded implementations in this project.
- The multi-threaded worker does not support these calls: `FPDFBitmap_CreateEx`,
  `FSDK_SetUnSpObjProcessHandler`, `FSDK_SetTimeFunction`,
  `FSDK_SetLocaltimeFunction`, `FPDF_RenderPage`,
  `FPDF_RenderPageBitmapWithColorScheme_Start`, `FPDF_RenderPageBitmap_Start`,
  `FPDF_RenderPage_Continue`, `FPDF_RenderPage_Close`,
  `FPDFDOC_InitFormFillEnvironment` and `FPDFAvail_*`. They return
  `unsupported method on multi-threaded usage`.
- Render with the high-level convenience methods: `RenderPageInDPI`,
  `RenderPageInPixels`, `RenderPagesInDPI`. Use `requests.RenderPageInDPI.Crop`
  for tile and partial-page renders and call `resp.Cleanup()`. Progressive
  rendering is unavailable in this mode and is not part of the design.
- One `multi_threaded.Init` pool is shared per process: `MinIdle: 1,
  MaxIdle: 2, MaxTotal: 10`, `StartTimeout: 30s`, `BinPath` from
  `resolveWorker` (`Options.LibraryPath`, `GOGOPDF_PDFIUM_WORKER`, executable
  directory, working directory, `PATH`). An instance comes from
  `GetInstanceWithContext` with a 30 s timeout and must be `Close`d after the
  operation. Native handles never cross instances. Call `pdf.Shutdown` once
  before the application exits.
- The worker is built with `-tags pdfium_experimental`. The permission and
  destination helpers used by the adapter (`FPDF_GetDocUserPermissions`,
  `FPDFDest_GetView`, `FPDFText_GetLooseCharBox`, `FPDFText_GetCharAngle`,
  `FPDF_GetPageBoundingBox`, `FPDFPageObj_GetIsActive`) exist only with that
  tag.
- Opening by path avoids the copy: `LoadFile` sends only the path and
  `FPDF_LoadDocument` reads the file in the worker process, which keeps its own
  handle, so the application must keep the file readable and unchanged while
  the document is displayed. A path PDFium cannot open fails with
  `ErrInvalidPDF` so a caller holding the bytes can fall back to
  `LoadReaderAt`. The byte and reader paths still copy the whole document into
  memory, because the multi-threaded `OpenDocument` consumes an
  `io.ReadSeeker`; the original `io.ReaderAt` contract still applies to
  `LoadReaderAt`.

## Lifecycle and rendering

- Read and write UI state on the window thread. Pass snapshots to workers and
  publish results through `Window.Update` or `Context.Post`. Keep UI state in
  signals or retained viewer fields; never call `ui.Current()` off the window
  thread.
- `LoadBytes` takes ownership of immutable input. `LoadReaderAt` borrows a
  stable source: the application keeps it readable until the returned release
  channel closes. `LoadFile` borrows the file at its path under the same
  readable-and-unchanged rule, and takes an absolute path because the worker
  resolves it in its own process. Release page and text handles before the
  document handle. All PDFium calls are serialized by the pool.
- Check cancellation before starting a load. Before applying a result check
  the request generation, document generation and current viewport demand.
  Prepare the visible pages for a refresh, then replace layout and images
  together. A failed or canceled refresh retains the displayed document.
- Deliver `OnChange` after committing viewer state. Callback code may clear,
  close or reload the viewer. `Close` is idempotent and returns immediately.
  `Done` signals that the worker has released the document.
- Use MyGo native components and theme values; do not hardcode colors. Run
  slow I/O and native rendering in the background. When changing scheduling
  or caching, verify visible-page priority, cancellation and memory budgets.

## Verification and delivery

Keep tests that prevent specific regressions in generation handling,
cancellation, reentrancy, resource disposal and multi-page refresh. Drive
asynchronous tests with controlled results or state signals. For reproducible
regressions, verify that the test fails against the old behavior. Check visual
changes and input with `ui.NewTester` or real windows, and report the
platforms exercised.

For formatting, vet and native integration checks, run the commands in the
[development guide](docs/en/development.md). Use `go tool mygo dev` to exercise
the application and `gofmt -w <file>` to format edited Go files. The guide lists
the local commands and the release procedure.

For FFI or packaging changes, verify the affected ABI, library checksums,
license notices and installed resource paths. Check document links and
punctuation. Use English Conventional Commits. Commit, push and publish only
with explicit authorization.

Tests must not depend on the host operating system. Any behavior that varies by
platform (`runtime.GOOS`, asset selection, paths, executable names, fonts or
defaults) must have the platform pinned through its test seam (for example
`installerTarget`) or be skipped on non-matching hosts with an explicit reason;
cover platform branches with table-driven cases instead of relying on the
developer's machine. CI runs the test suite on Linux while local development is
usually on Windows, so a local green run is not sufficient verification for
platform-sensitive changes: run the tests in a Linux environment or wait for
the CI result before merging.

A failing CI run blocks the release. A release tag must be `v` plus the
`mygo.json` `version`, and `CHANGELOG.md` must contain that version's non-empty
section; update both in a release preparation commit before tagging. Tag only a
commit whose CI is green, and publish a Release only after every workflow
triggered by the pushed tag has completed successfully. If a pushed tag's CI
fails, fix the cause in a new commit and a new tag; never move or reuse the old
tag and never publish the Release while any run is failing, cancelled, skipped
or missing.
