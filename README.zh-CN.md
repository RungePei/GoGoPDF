# GoGoPDF

[English](README.md)

GoGoPDF 是一个用 Go、MyGo 原生 UI 和 PDFium 构建的原生、只读桌面 PDF 阅读器。打开本地 PDF
或随附示例，然后导航、搜索和复制文本。刷新文档时会保留当前阅读位置。

![GoGoPDF 在深色外观下显示示例文档](docs/images/viewer-dark.png)

![GoGoPDF 在浅色外观下显示示例文档](docs/images/viewer-light.png)

- 连续滚动、以指针为中心的缩放、适应模式、页面视图（每行一页、双页或三页）和高质量高分屏渲染。
- 页码导航、书签、文本搜索、旋转、文本选择、复制和链接。
- 批注工具：高亮、下划线、删除线、文本备注、图形、直线、箭头和自由绘制墨迹，带批注面板、
  按标签独立的撤销重做、颜色与透明度、伴随文件保存，以及导出带原生 PDF 批注的 PDF 副本。
- 支持内存中的 PDF 与本地文件，支持重试密码，并在 PDF 允许时提供辅助功能文本。
- 在线更新：从 GitHub 发布获取新版本，启动时或每日检查，走系统代理或手动配置的代理。

## 运行 GoGoPDF

在当前代码目录运行：

```sh
bash scripts/setup-pdfium.sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
go tool mygo dev
```

安装后的首次启动会按应用语言打开随附的两页示例文档。通过**文件**面板标题右侧的菜单可以选择本地文件。选择
标签栏右端的按钮可以隐藏和显示工具栏行；在 macOS 按 `Cmd`+`P`，在 Windows 和 Linux 按
`Ctrl`+`P` 作用相同。

## 安装包

从源码构建会为每个桌面平台生成安装包：

| 平台 | 命令 | 打包结果 |
| --- | --- | --- |
| Linux | `bash scripts/build-linux.sh` | 适用于 amd64 和 arm64 的 `.deb`、`.rpm`、`PKGBUILD` 以及带 `install.sh` 的 `.tar.gz` |
| Windows | `bash scripts/build-windows.sh` | 适用于 amd64 和 arm64 的 NSIS 安装程序 `.exe` |
| macOS | `bash scripts/build-macos.sh` | 通用 `GoGoPDF.app`，装在 `.dmg` 磁盘映像中 |

[开发指南](docs/zh-CN/development.md#构建安装包)列出了所需工具链、额外参数和包内内容。

## 环境要求

| 组件 | 要求 |
| --- | --- |
| 工具链 | Go 1.27.5 以及 [`go.mod`](go.mod) 锁定的 MyGo 模块 |
| PDFium | chromium/8193，通过 `pkg-config` 的 `pdfium` 名称发现；`scripts/setup-pdfium.sh` 可准备任一受支持目标的本地副本 |
| 桌面 | Linux（已验证目标）、Windows 和 macOS；每个平台都有打包脚本和 CI 打包任务 |

PDFium worker 是独立的可执行文件。先使用
`go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker`
构建，再运行 `go tool mygo dev`。在 Windows 上需额外添加
`-ldflags="-H=windowsgui"`，避免 worker 弹出控制台窗口。可以用
`Options.LibraryPath` 或 `GOGOPDF_PDFIUM_WORKER` 指定另一个 worker 路径。

## 文档

- [使用指南](docs/zh-CN/usage.md)：控件、快捷键和限制。
- [开发指南](docs/zh-CN/development.md)：测试与构建。
- [设计](docs/zh-CN/design.md)、[性能](docs/zh-CN/performance.md)和[路线图](docs/zh-CN/plan.md)。
- [English documentation](docs/en/design.md)。

## 许可

[MIT](LICENSE)。PDFium 及第三方许可声明见
[third_party/pdfium](third_party/pdfium/README.md)。界面图标来自
[Lucide](https://lucide.dev)，采用 [ISC 许可](app/icons/LICENSE)。
