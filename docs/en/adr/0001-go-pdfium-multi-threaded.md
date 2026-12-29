# ADR 0001: go-pdfium multi-threaded with CGO

[简体中文](../../zh-CN/adr/0001-go-pdfium-multi-threaded.md)

- Status: Accepted
- Date: 2026-12-23

## Context

GoGoPDF needs PDFium for parsing, rasterization, text and metadata. The
`github.com/klippa-app/go-pdfium` module ships three backends: in-process
`single_threaded`, an out-of-process `multi_threaded` worker, and a
WebAssembly build. PDFium is C code; a malformed document or a failed native
call can crash the process that runs it.

## Decision

Use `go-pdfium/multi_threaded` over CGO for every PDFium call. The worker is
the separate `cmd/pdfium-worker` executable and `main` calls
`worker.StartWorker(nil)`. One `multi_threaded.Init` pool is shared by the
process (`MinIdle: 1, MaxIdle: 2, MaxTotal: 10`, `StartTimeout: 30s`).
The worker is built with `-tags pdfium_experimental` for the permission and
destination helpers.

## Alternatives

- `single_threaded` executes PDFium in the UI process. A crash in PDFium
  takes the whole application down, so it cannot give the viewer a failure
  boundary. Rejected.
- The WebAssembly build avoids CGO but is about 2× slower and adds a large
  runtime. Rejected for an interactive reader.
- Spawning a PDFium process ourselves would duplicate the pooling, RPC and
  lifecycle work already provided by go-pdfium.

## Consequences

- A crash in the PDFium worker does not crash the UI process. The pool can
  start another worker.
- Every operation is a process round trip. Calls are serialized per pooled
  instance and handles never cross instances.
- `multi_threaded` reads the whole `io.ReadSeeker` into memory when opening,
  so a reader source is buffered for loading. The `LoadReaderAt`
  contract still borrows a stable source until its release channel closes.
- The backend does not support `FPDF_RenderPage`, the
  `FPDF_RenderPageBitmap_Start` family, `FPDFAvail_*` and the other calls
  listed in [AGENTS.md](../../../AGENTS.md). Rendering uses
  `RenderPageInDPI`/`RenderPageInPixels` with `RenderPageInDPI.Crop` for
  tiles, and every response is released with `Cleanup`.
- Progressive rendering is unavailable. The viewer renders the visible page
  at a fallback resolution and refines it instead.
- The worker executable must be deployed next to the app. `resolveWorker`
  looks in `Options.LibraryPath`, `GOGOPDF_PDFIUM_WORKER`, the executable
  directory, the working directory and `PATH`, under the file name of the
  platform (`pdfium-worker.exe` on Windows). Packaged builds ship it, and on
  Windows `pdfium.dll`, through the MyGo resource directory, which the app
  passes as `Options.LibraryPath`; the DLL then sits in the worker process's
  own directory. The app calls `pdf.Shutdown` once before exit to close the
  pool.
