# ADR 0003：按路径打开本地文档

[English](../../en/adr/0003-path-backed-open.md)

- 状态：已采纳
- 日期：2026-12-25

## 背景

打开大型 PDF 时，第一页出现前要等数秒。多线程后端的 `OpenDocument` 接收
`io.ReadSeeker` 并把整个文档复制到内存，因此应用先读文件、适配层再缓冲一次，字节还要经过
worker 的 RPC。一个 220 MB 的文档在 PDFium 读到第一个对象之前已经付出了多次完整复制。

测量环境为 Windows 11、Intel Core i7-8750H、Go 1.27.5 和固定的 PDFium 8193 构建。文档是
230,692,461 字节的 PDF，在无头 900 × 700 DIP、2× 工作负载下通过 `GOGOPDF_MEASURE_PDF`
冷打开。`first` 是第一个可见位图，`sharp` 是最后一个：

| 数据源 | `read` | `first` | `sharp` |
| --- | --- | --- | --- |
| `reader`（`LoadReaderAt`） | 125 ms | 3.920 s | 4.133 s |
| `osfile`（文件作为 `io.ReaderAt`） | 0 ms | 3.760 s | 3.940 s |
| `path`（`LoadFile`） | 0 ms | 0.212 s | 0.402 s |

## 决定

阅读器新增 `LoadFile(ctx, path, options)`，适配层新增 `Engine.OpenPath`，加载任务携带可选的
`path`。路径任务发送 `requests.OpenDocument{FilePath: &path}`，`go-pdfium` 调用
`FPDF_LoadDocument`，于是 PDFium 在 worker 进程中自行打开文件、持有自己的句柄并按需惰性读取
对象。页面尺寸像随机访问文档一样惰性测量。

`OpenPath` 在跨越 RPC 之前校验路径：路径不存在、不是普通文件或文件为空以 `ErrInvalidPDF`
失败，超过上限以 `ErrLimit` 失败。

应用改用 `LoadFile` 打开每个文档，并在路径打开以 `ErrPassword` 以外的错误失败时，每个请求
回退一次到 `LoadReaderAt`。worker 按自己的工作目录解析路径，因此它无法表示的路径必须仍能从
应用已持有的字节打开。`ErrPassword` 和损坏的文档不是路径问题，不回退。

## 理由

- 只保留随机访问打开。已否决：复制是大文档的主要开销，首帧晚约 18 倍。
- 在应用中内存映射文件，并把自定义读取器交给 PDFium。已否决：多线程后端没有自定义文件
  回调，并且仍然会复制 `io.ReadSeeker`。
- 在应用中按路径打开，继续向 worker 送入字节。已否决：复制仍留在 RPC 路径上，而这正是本次
  改动要移除的。

## 后果

- 只有路径跨越 RPC。PDFium 在 worker 进程中读取文件，文档不会进入应用堆。
- 应用必须在文档显示期间保持文件可读且不变，并传递绝对路径。
- PDFium 无法打开的路径通过 `State.Err` 报告为 `ErrInvalidPDF`，这使一次性回退到
  `LoadReaderAt` 成为可能。
- `LoadBytes` 和 `LoadReaderAt` 保留原有契约，没有路径的调用方仍使用它们。
- 在 Windows 上 PDFium 持有自己的文件句柄，因此需要删除文档的进程要先关闭阅读器。路径测试
  在删除临时目录前会先关闭各自的阅读器。
