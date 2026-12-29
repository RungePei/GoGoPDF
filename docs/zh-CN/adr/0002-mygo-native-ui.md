# ADR 0002：用 MyGo 原生 UI，不用 WebView

[English](../../en/adr/0002-mygo-native-ui.md)

- 状态：已采纳
- 日期：2026-12-23

## 背景

阅读器需要窗口、工具栏、侧栏、滚动阅读区、搜索浮层、状态栏和对话框。可选方案有两种：在
WebView 中用 HTML/CSS/JavaScript 写界面，或使用 MyGo 自带的原生 `ui` 工具包。

## 决定

GoGoPDF 的界面全部用 MyGo 原生 UI（`github.com/egoist/mygo/ui`）实现，不使用 WebView。
`mygo.json` 设置 `"linux": { "webview": false }`，项目不包含 HTML、JavaScript 或
`ui.WebView`。

## 理由

- 原生 UI 没有 WebView 的进程、内存和启动开销，适合轻量的 PDF 阅读器。
- 控件、字体、主题、键盘焦点和可访问性由 MyGo 统一处理，`ui.NewTester` 可以无窗口验证
  交互。
- 应用不需要构建前端工具链，单一 Go 构建和发布即可。
- 需要自绘时只在必要时使用 `ui.Painter`，并自行处理 `Repaint`。

## 后果

- 所有控件（工具栏、树、输入框、菜单和对话框）使用 `ui` 提供的原生组件。主题值来自
  MyGo 的 theme，不硬编码颜色。
- 没有 HTML DOM 或 JavaScript 代码可以借用；复杂布局在 Go 视图中声明。
- `linux.webview: false` 使 Linux 打包只依赖 GTK，不要求安装 WebKitGTK。
- UI 回归使用 `ui.NewTester`（包括 `Untracked()` 与 `StaticEffects()` 为空），并尽量在
  真实窗口上操作验证。
