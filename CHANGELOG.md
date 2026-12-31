# Changelog

All notable changes to GoGoPDF are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Release notes for a
version are the `CHANGELOG.md` section of that version; the update window
shows them.

## [0.1.4]

### Changed

- Make the settings dialog taller by default.
- Prefix the About version with a `V`.

### Fixed

- Keep overlay glass dividers visible in the light theme.
- Bring the running window to the foreground when a later launch opens a file.
- Pin the installer target in the cached update download test so it passes on
  Linux runners.
- Verify the release tag against `mygo.json`, require the matching
  `CHANGELOG.md` section and reject update manifests with another version
  during packaging.

## [0.1.1]

### Fixed

- Build `pdfium-worker` with the Windows GUI subsystem so it no longer opens
  a console window when the app starts it.
- Verify the signed `SHA256SUMS` (`SHA256SUMS.sig`) and prefer signed update
  manifest notes before launching an update, and bound update check, response
  header and download timeouts.
- Use the accent style for the update window's Close button when no update
  action is offered.

### Changed

- Release builds sign `SHA256SUMS` and take draft release notes from the
  matching `CHANGELOG.md` section.

## [0.1.0]

### Added

- Read-only PDF viewing: continuous scrolling, pointer-centred zoom, fit
  modes, one/two/three pages per row, rotation and high-DPI rendering.
- Page navigation, bookmarks, text search with regular expressions, text
  selection, copying and links.
- In-memory PDFs and local files, password retries with optional remembering,
  and accessible page content where the document permits it.
- Navigation sidebar with files, recent files, outline and thumbnails; hiding
  pages from the reading view; split view with a second pane.
- Appearance, accent color, page color inversion and English/Simplified
  Chinese localization.
- Session restore, per-file reading positions and a sample document opened on
  the first launch after an installation.
- Online updates from GitHub releases with startup or daily checks and proxy
  support.
- Install packages for Linux (`.deb`, `.rpm`, `PKGBUILD`, archive), Windows
  (NSIS setup) and macOS (universal `.app` in a `.dmg`).

[0.1.4]: https://github.com/RungePei/GoGoPDF/releases/tag/v0.1.4
[0.1.1]: https://github.com/RungePei/GoGoPDF/releases/tag/v0.1.1
[0.1.0]: https://github.com/RungePei/GoGoPDF/releases/tag/v0.1.0
