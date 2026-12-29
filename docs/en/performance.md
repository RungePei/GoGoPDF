# GoGoPDF performance

[简体中文](../zh-CN/performance.md)

## Baseline measurements

A baseline is recorded below for one machine and one document. Re-measure on
the target before comparing changes; do not reuse these numbers on another
machine or PDFium build.

Measured on 2026-12-25 on Windows 11 with an Intel Core i7-8750H, Go 1.27.5 and
the pinned PDFium 8193 build. The document was a 230,692,461-byte PDF opened
cold at the default 900 × 700 DIP viewport and 2× raster scale. Times are
milliseconds from the load call: `read` is up-front acquisition, `first` the
first visible bitmap, `viewport` the complete visible viewport and `sharp` the
last visible bitmap at sharp scale.

| `GOGOPDF_MEASURE_SOURCE` | `read` | `first` | `viewport` | `sharp` |
| --- | --- | --- | --- | --- |
| `reader` | 125 | 3920 | 3920 | 4133 |
| `osfile` | 0 | 3760 | 3760 | 3940 |
| `path` | 0 | 212 | 212 | 402 |

The application opens documents by path and falls back to the reader-based
open, so the last row is what a user sees for this document.

The opt-in headless workload lives in
[`pdf/performance_test.go`](../../pdf/performance_test.go). It uses a 900 × 700
DIP viewport at 2× raster scale and reports timings in nanoseconds. The
fixtures are `ordinary`, `mixed`, `scan`, `long` and `long-mixed`.

## Run the benchmarks

Run these commands from the repository root on the target desktop. Keep other
builds and tests idle during comparisons.

```sh
bash scripts/setup-pdfium.sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
go test -c -o /tmp/gogopdf-performance.test ./pdf
(
  cd pdf
  GOGOPDF_REQUIRE_INTEGRATION=1 GOGOPDF_MEASURE=open \
    /usr/bin/time -v /tmp/gogopdf-performance.test -test.v \
    -test.run '^TestViewerPerformance$/^ordinary$'
)
go test -run '^$' -bench '^BenchmarkZoom10000Pages$' -benchmem -count=5 ./pdf
```

Choose `ordinary`, `mixed`, `scan`, `long` or `long-mixed` in the test filter.
`GOGOPDF_MEASURE_SOURCE` selects the open: unset opens the fixture bytes with
`LoadBytes`, `reader` uses `LoadReaderAt` over the file's bytes, `osfile` hands
the open `*os.File` to `LoadReaderAt` as an `io.ReaderAt`, and `path` uses
`LoadFile`. `osfile` and `path` need `GOGOPDF_MEASURE_PDF`, which replaces the
fixtures with one `external` subtest for a real document:

```sh
GOGOPDF_REQUIRE_INTEGRATION=1 GOGOPDF_MEASURE=open \
  GOGOPDF_MEASURE_PDF=/path/to/document.pdf GOGOPDF_MEASURE_SOURCE=path \
  go test -count=1 -v ./pdf -run '^TestViewerPerformance$/^external$'
```

Set `GOGOPDF_MEASURE=gesture` to wait for sharp content after each pinch or scroll,
`GOGOPDF_MEASURE=burst` to send 12 successive pinch events about 8 ms apart and
wait for the final sharp frame, or `GOGOPDF_MEASURE=native` to time PDFium's
custom open and page count. Use `/usr/bin/time -l` instead of `-v` on macOS.
Windows has no `/usr/bin/time`; run the test command without it.
Repeat cold opens in fresh processes and use the same inputs, hardware and
toolchain when comparing results.

`BenchmarkZoom10000Pages` in
[`pdf/viewport_test.go`](../../pdf/viewport_test.go) measures allocation cost
for zoom changes on a 10,000-page document. Keep its allocations per
operation and the bitmap/tile budgets under review alongside timing results.
