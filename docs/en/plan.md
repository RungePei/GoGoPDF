# GoGoPDF roadmap

[简体中文](../zh-CN/plan.md)

## Status

- [x] Go module, docs, ADRs and repository conventions
- [x] go-pdfium multi-threaded worker and PDFium setup
- [x] Document loading and page rendering
- [x] Navigation, zoom and rotation
- [x] Outline, search and text selection
- [x] Per-file reading positions
- [x] Native application UI with toolbar, sidebar and theming
- [x] Opening PDFs from the operating system, the command line and drag-and-drop
- [x] Viewer and native UI regression tests
- [ ] Native verification on Windows and macOS
- [ ] Packaging and installer verification
- [x] Recorded performance baseline
- [x] Online updates from GitHub with startup or daily checks and a proxy setting
- [x] Annotations: highlight, underline, strikeout, text notes, shapes, lines,
  arrows and ink; annotations panel; per-tab undo and redo; companion-file
  storage; import and export of native PDF annotations

## Before v1.0

- **Finish native verification.** Exercise keyboard, mouse, clipboard, DPI
  changes and shutdown on the supported desktops. Verify pinch, modifier-wheel
  and keyboard zoom. Record screen-reader results for page labels, permitted
  text and link activation.
- **Verify packaging.** Build from an empty cache and check unpacking, the
  `pdfium-worker` executable and startup after installation. Record native
  results separately from cross-builds.
- **Complete regression coverage.** Check Chinese and right-to-left text,
  mixed page sizes, cropped pages and complex scans alongside the existing
  refresh, cancellation and password tests.
- **Verify performance.** Record a baseline with the [performance
  measurements](performance.md) and repeat the headless workloads under the
  same conditions. Check visible-page priority, bitmap and tile budgets, and
  measure native window timing and GPU memory separately from process RSS.
