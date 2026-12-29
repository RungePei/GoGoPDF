# GoGoPDF 性能

[English](../en/performance.md)

## 基线测量

下表记录了一台机器和一个文档的基线。比较改动前请在目标机器上重新测量，不要在其他
机器或 PDFium 构建上沿用这些数字。

测量于 2026-12-25，环境为 Windows 11、Intel Core i7-8750H、Go 1.27.5 和固定的
PDFium 8193 构建。文档是 230,692,461 字节的 PDF，在默认 900 × 700 DIP 视口、2×
栅格缩放下冷打开。时间单位为毫秒，从调用加载开始计算：`read` 是前置读取，`first` 是
第一个可见位图，`viewport` 是完整的可见视口，`sharp` 是最后一个清晰位图。

| `GOGOPDF_MEASURE_SOURCE` | `read` | `first` | `viewport` | `sharp` |
| --- | --- | --- | --- | --- |
| `reader` | 125 | 3920 | 3920 | 4133 |
| `osfile` | 0 | 3760 | 3760 | 3940 |
| `path` | 0 | 212 | 212 | 402 |

应用按路径打开文档、以随机访问打开作为回退，因此最后一行是用户在这个文档上看到的打开
耗时。

可选的头less 工作负载位于 [`pdf/performance_test.go`](../../pdf/performance_test.go)。
它使用 900 × 700 DIP、2× 栅格缩放的视口，报告的时间单位为纳秒。fixture 包括
`ordinary`、`mixed`、`scan`、`long` 和 `long-mixed`。

## 运行基准测试

在目标桌面的仓库根目录运行下列命令。比较时让其他构建和测试保持空闲。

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

在测试过滤器中选 `ordinary`、`mixed`、`scan`、`long` 或 `long-mixed`。
`GOGOPDF_MEASURE_SOURCE` 选择打开方式：不设置时用 `LoadBytes` 打开内置 fixture 字节，
`reader` 用文件字节之上的 `LoadReaderAt`，`osfile` 把打开的 `*os.File` 作为
`io.ReaderAt` 交给 `LoadReaderAt`，`path` 使用 `LoadFile`。`osfile` 和 `path` 需要
`GOGOPDF_MEASURE_PDF`，它用一个 `external` 子测试替代内置 fixture 来测量真实文档：

```sh
GOGOPDF_REQUIRE_INTEGRATION=1 GOGOPDF_MEASURE=open \
  GOGOPDF_MEASURE_PDF=/path/to/document.pdf GOGOPDF_MEASURE_SOURCE=path \
  go test -count=1 -v ./pdf -run '^TestViewerPerformance$/^external$'
```

设置 `GOGOPDF_MEASURE=gesture` 会在每次捏合或滚动后等待清晰内容，设置
`GOGOPDF_MEASURE=burst` 会以约 8 ms 间隔连续发送 12 次捏合事件并等待最后一个清晰
帧，设置 `GOGOPDF_MEASURE=native` 单独计时 PDFium 的自定义打开和页数统计。macOS 上
请使用 `/usr/bin/time -l` 而不是 `-v`。比较时在全新进程中重复冷打开，并使用相同的
输入、硬件和工具链。

[`pdf/viewport_test.go`](../../pdf/viewport_test.go) 中的 `BenchmarkZoom10000Pages`
测量 10,000 页文档缩放操作的分配开销。请把它的每次操作分配量以及位图/分块预算与时间
结果一起检查。
