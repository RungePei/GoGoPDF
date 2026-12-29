# ADR 0001：go-pdfium 多线程 CGO

[English](../../en/adr/0001-go-pdfium-multi-threaded.md)

- 状态：已采纳
- 日期：2026-12-23

## 背景

GoGoPDF 需要 PDFium 进行解析、栅格化、文本和元数据提取。
`github.com/klippa-app/go-pdfium` 提供三种后端：进程内 `single_threaded`、带独立 worker
进程的 `multi_threaded`，以及 WebAssembly 构建。PDFium 是 C 代码；畸形文档或原生调用失败
可能让执行它的进程崩溃。

## 决定

所有 PDFium 调用使用 CGO 之上的 `go-pdfium/multi_threaded`。worker 是独立的
`cmd/pdfium-worker` 可执行文件，其 `main` 只调用 `worker.StartWorker(nil)`。进程共享一个
`multi_threaded.Init` 池（`MinIdle: 1, MaxIdle: 2, MaxTotal: 10`，`StartTimeout: 30s`）。
worker 用 `-tags pdfium_experimental` 构建，以启用权限和跳转辅助函数。

## 备选方案

- `single_threaded` 在 UI 进程内执行 PDFium。PDFium 崩溃会带崩整个应用，无法给阅读器提供
  故障隔离边界。放弃。
- WebAssembly 构建不需要 CGO，但约慢 2 倍，并引入较大的运行时。对交互式阅读器不合适。
  放弃。
- 自己启动 PDFium 进程会重复 go-pdfium 已提供的池化、RPC 和生命周期工作。

## 后果

- PDFium worker 崩溃不会导致 UI 进程崩溃，池可以启动新的 worker。
- 每次操作是一次进程往返。每个池实例的调用串行执行，句柄不跨实例。
- `multi_threaded` 打开时会读取整个 `io.ReadSeeker` 到内存，因此源文件在加载时会被缓冲。
   `LoadReaderAt` 契约仍是借用直到释放通道关闭的稳定数据源。
- 后端不支持 `FPDF_RenderPage`、`FPDF_RenderPageBitmap_Start` 系列、`FPDFAvail_*` 及
  [AGENTS.md](../../../AGENTS.md) 列出的其余调用。渲染使用
  `RenderPageInDPI`/`RenderPageInPixels`，分块用 `RenderPageInDPI.Crop`，每个响应都要
  `Cleanup`。
- 不可用渐进式渲染；阅读器先以回退分辨率渲染可见页再细化。
- worker 可执行文件必须与应用一起部署。`resolveWorker` 依次查找
  `Options.LibraryPath`、`GOGOPDF_PDFIUM_WORKER`、可执行文件目录、工作目录和 `PATH`，
  文件名随平台变化（Windows 上是 `pdfium-worker.exe`）。打包版本通过 MyGo 资源目录随附
  该文件，Windows 上还包括 `pdfium.dll`；应用把资源目录作为 `Options.LibraryPath` 传入，
  DLL 因此位于 worker 进程自己的目录中。应用退出前调用一次 `pdf.Shutdown` 关闭池。
