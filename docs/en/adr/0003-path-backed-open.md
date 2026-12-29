# ADR 0003: Open local documents by path

[简体中文](../../zh-CN/adr/0003-path-backed-open.md)

- Status: Accepted
- Date: 2026-12-25

## Context

Opening a large PDF took several seconds before the first page appeared. The
multi-threaded backend's `OpenDocument` consumes an `io.ReadSeeker` and copies
the whole document into memory, so the application read the file, the adapter
buffered it again and the bytes crossed the worker RPC. A 220 MB document paid
for multiple full copies before PDFium saw the first object.

Measured on Windows 11 with an Intel Core i7-8750H, Go 1.27.5 and the pinned
PDFium 8193 build. The document was a 230,692,461-byte PDF opened cold through
`GOGOPDF_MEASURE_PDF` in the headless 900 × 700 DIP, 2× workload. `first` is
the first visible bitmap and `sharp` the last one:

| Source | `read` | `first` | `sharp` |
| --- | --- | --- | --- |
| `reader` (`LoadReaderAt`) | 125 ms | 3.920 s | 4.133 s |
| `osfile` (file as `io.ReaderAt`) | 0 ms | 3.760 s | 3.940 s |
| `path` (`LoadFile`) | 0 ms | 0.212 s | 0.402 s |

## Decision

The viewer gains `LoadFile(ctx, path, options)`, the adapter gains
`Engine.OpenPath`, and a load job carries an optional `path`. A path job sends
`requests.OpenDocument{FilePath: &path}`; `go-pdfium` calls
`FPDF_LoadDocument`, so PDFium opens the file itself in the worker process,
keeps its own handle and reads objects lazily. Page sizes are measured lazily,
like a reader-backed load.

`OpenPath` validates the path before crossing the RPC: a missing path, a
non-regular file or an empty file fails with `ErrInvalidPDF`, an oversized one
with `ErrLimit`.

The application opens every document with `LoadFile` and falls back to
`LoadReaderAt` once per request when the path open fails with an error other
than `ErrPassword`. The worker resolves the path against its own working
directory, so a path it cannot represent must still open from the bytes the
application already holds. `ErrPassword` and a damaged document are not path
problems and do not retry.

## Alternatives

- Keep the reader-based open only. Rejected: the copy is the dominant cost for
  large documents and the first frame arrives about 18× later.
- Memory-map the file in the application and hand PDFium a custom reader.
  Rejected: the multi-threaded backend has no custom-file callback and copies
  the `io.ReadSeeker` anyway.
- Open by path in the application and keep feeding the worker bytes. Rejected:
  it keeps the copy on the RPC path, which is what the change removes.

## Consequences

- Only the path crosses the RPC. PDFium reads the file in the worker process,
  so the document never enters the application heap.
- The application must keep the file readable and unchanged while the document
  is displayed, and pass an absolute path.
- A path PDFium cannot open is reported through `State.Err` as `ErrInvalidPDF`,
  which is what makes the one-shot `LoadReaderAt` fallback possible.
- `LoadBytes` and `LoadReaderAt` keep their contracts, and a caller without a
  path still uses them.
- PDFium holds its own handle on Windows, so a process that must delete a
  document closes the viewer first. The path tests close each viewer before
  their temporary directory is removed.
