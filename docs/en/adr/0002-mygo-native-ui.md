# ADR 0002: MyGo native UI, not a WebView

[简体中文](../../zh-CN/adr/0002-mygo-native-ui.md)

- Status: Accepted
- Date: 2026-12-23

## Context

The reader needs windows, a toolbar, a sidebar, a scrolling reading area, a
search overlay, a status bar and dialogs. The options are HTML/CSS/JavaScript
in a WebView, or MyGo's native `ui` toolkit.

## Decision

GoGoPDF uses MyGo native UI (`github.com/egoist/mygo/ui`) throughout and no
WebView. `mygo.json` sets `"linux": { "webview": false }`; the project has no
HTML, JavaScript or `ui.WebView`.

## Rationale

- Native UI avoids the WebView process, memory and startup cost, which suits
  a lightweight PDF reader.
- MyGo provides controls, fonts, themes, keyboard focus and accessibility in
  one place, and `ui.NewTester` makes interaction testable without a window.
- The app needs no frontend toolchain: one Go build and release.
- Where custom drawing is necessary, it uses `ui.Painter` and handles
  `Repaint` itself.

## Consequences

- Toolbars, trees, inputs, menus and dialogs use the native `ui` components.
  Theme values come from MyGo's theme; colours are not hardcoded.
- There is no HTML DOM or JavaScript to reuse; complex layouts are declared
  in the Go view.
- `linux.webview: false` makes Linux packages depend only on GTK instead of
  requiring WebKitGTK.
- UI regressions use `ui.NewTester` (including an empty `Untracked()` and
  `StaticEffects()`), and real-window checks where possible.
