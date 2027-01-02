# GoGoPDF

[简体中文](README.zh-CN.md)

GoGoPDF is a native, read-only desktop PDF viewer built with Go, MyGo Native
UI and PDFium. Open a local PDF or try the bundled sample, then navigate,
search and copy text. Reading position is preserved while a refreshed
document renders.

![GoGoPDF displaying the sample document in the dark appearance](docs/images/viewer-dark.png)

![GoGoPDF displaying the sample document in the light appearance](docs/images/viewer-light.png)

- Continuous scrolling, pointer-centred zoom, fit modes, page view (one, two
  or three pages per row) and high-DPI rendering.
- Page navigation, bookmarks, text search, rotation, text selection, copying
  and links.
- Annotation tools: highlight, underline, strikeout, text notes, shapes,
  lines, arrows and freehand ink, with an annotations panel, per-tab undo and
  redo, colours and opacity, companion-file saving and export to a PDF copy
  with native PDF annotations.
- In-memory PDFs and local files, password retries and accessible page content
  where the PDF permits it.
- Online updates from GitHub releases, checked at startup or daily, through
  the system's proxy or one the user types in.

## Run GoGoPDF

From this checkout:

```sh
bash scripts/setup-pdfium.sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
go tool mygo dev
```

The first launch after an installation opens a bundled two-page sample in the
application's language. Use the **Files** panel's action menu to try a local
file. The button at the right end of the tab strip hides the
toolbar row and shows it again; press `Cmd`+`P` on macOS or `Ctrl`+`P` on
Windows and Linux for the same.

## Install packages

Building from source produces an install package for each desktop:

| Platform | Command | Packaged as |
| --- | --- | --- |
| Linux | `bash scripts/build-linux.sh` | `.deb`, `.rpm`, `PKGBUILD` and `.tar.gz` with `install.sh`, for amd64 and arm64 |
| Windows | `bash scripts/build-windows.sh` | NSIS setup `.exe`, for amd64 and arm64 |
| macOS | `bash scripts/build-macos.sh` | universal `GoGoPDF.app` in a `.dmg` |

The [development guide](docs/en/development.md#build-install-packages) lists the
toolchains, extra flags and the packages' contents.

## Requirements

| Component | Requirement |
| --- | --- |
| Toolchain | Go 1.27.5 and the MyGo module pinned in [`go.mod`](go.mod) |
| PDFium | chromium/8193, discovered through `pkg-config` name `pdfium`; `scripts/setup-pdfium.sh` prepares a local copy for any supported target |
| Desktop | Linux (the verified target), Windows and macOS; each has a package script and a CI packaging job |

The PDFium worker is a separate executable. Build it with
`go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker`
before running `go tool mygo dev`. On Windows, add `-ldflags="-H=windowsgui"`
so the worker does not open a console window. Set
`Options.LibraryPath` or `GOGOPDF_PDFIUM_WORKER` to use another worker path.

## Documentation

- [User guide](docs/en/usage.md) for controls, shortcuts and limits.
- [Development guide](docs/en/development.md) for tests and builds.
- [Design](docs/en/design.md), [performance](docs/en/performance.md) and
  [roadmap](docs/en/plan.md).
- [中文文档](docs/zh-CN/design.md).

## License

[MIT](LICENSE). PDFium and third-party notices are in
[third_party/pdfium](third_party/pdfium/README.md). The interface icons are
[Lucide](https://lucide.dev) icons, [ISC-licensed](app/icons/LICENSE).
