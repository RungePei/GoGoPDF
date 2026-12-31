# 开发 GoGoPDF

[English](../en/development.md)

## 运行应用与测试

需要 Go 1.27.5；MyGo 锁定在 [`go.mod`](../../go.mod) 中，PDFium 版本为 8193。

| 命令 | 作用 |
| --- | --- |
| `go tool mygo dev` | 以热重载运行 [GoGoPDF 应用](../../app)。 |
| `GOFLAGS=-tags=mygo_nowebview go tool mygo build` | 用 MyGo 原生资源在 `build/` 下打包应用。 |
| `bash scripts/setup-pdfium.sh` | 检查 `pkg-config` 提供的 PDFium 8193，或下载并校验到 `.pdfium/`。 |

worker 必须使用 PDFium 实验性标签构建：

```sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
```

## 构建安装包

每个平台都从源码构建完整的安装包。脚本用 `scripts/setup-pdfium.sh` 准备固定的 PDFium
SDK，用 CGO 构建 `pdfium-worker`，把它和 PDFium 共享库放到
`resources/<goos>-<goarch>/`，再为该平台运行 `go tool mygo build`。MyGo 会把这个目录装进
包内可执行文件旁（macOS 在 `Contents/Resources`），也就是 `Options.LibraryPath` 指向应用
的位置。[`mygo.json`](../../mygo.json) 的 `resources` 条目也会随每个包分发：`LICENSE` 和
`third_party/pdfium`，后者以目录名 `pdfium/` 安装。

| 平台 | 命令 | `build/` 下的包 |
| --- | --- | --- |
| Linux | `bash scripts/build-linux.sh [amd64\|arm64 ...]` | `linux-<arch>/`：`.deb`、`.rpm`、`PKGBUILD` 以及带 `install.sh` 的 `.tar.gz` 压缩包 |
| Windows | `bash scripts/build-windows.sh [amd64\|arm64 ...] [参数]` | `windows-<arch>/`：`gogopdf-setup-<version>-<arch>.exe` 和 `install.ps1` |
| macOS | `bash scripts/build-macos.sh [参数]` | `darwin-universal/`：`GoGoPDF.app` 和 `gogopdf-<version>.dmg` |

Linux 包在 Linux 上构建（WSL 也可），默认构建主机架构。amd64 worker 需要 gcc（`cc`，在
arm64 主机上交叉构建时用 `CC_amd64` 指定如 `x86_64-linux-gnu-gcc`）；arm64 需要
`aarch64-linux-gnu-gcc` 或 `CC_arm64` 指定的编译器。worker 带
`-Wl,-rpath,$ORIGIN` 链接，安装后在 `/opt/gogopdf` 中从同目录找到 `libpdfium.so`。
`mygo.json` 的 `linux` 段提供维护者、说明、分类、`gogopdf` 命令和包格式；包把应用装到
`/opt/gogopdf`，命令链接到 `/usr/bin/gogopdf`，桌面条目为 `gogopdf.desktop`，默认应用行会向
`xdg-mime` 查询它。

Windows 包在 Unix 主机或 MSYS2 上交叉构建，默认 amd64。amd64 需要 MinGW-w64
（`x86_64-w64-mingw32-gcc`、`MINGW_PREFIX` 或 `CC_amd64`）。arm64 需要
`aarch64-w64-mingw32` 编译器，例如 llvm-mingw 提供的工具（`CC_arm64`，默认
`aarch64-w64-mingw32-clang`）；`Packages` 工作流会为它安装 llvm-mingw。`PATH` 中有 `nsis`
时 MyGo 用它制作 NSIS 安装包，否则在 Windows 上下载。安装包把 `pdfium-worker.exe` 和
`pdfium.dll` 装在 `GoGoPDF.exe` 旁边，worker 进程从那里加载 DLL。worker 带
`-ldflags="-H=windowsgui"` 构建，使用 Windows GUI 子系统，应用启动它时不会弹出控制台窗口。
多余参数会传给 MyGo 构建，例如 `-skip-installer`。

macOS 包只在 macOS 上构建，因为磁盘映像和代码签名需要 Mac。脚本用 `clang -arch` 构建
arm64 和 amd64 两个 worker，带 `-Wl,-rpath,@loader_path` 链接，使 worker 从
`Contents/Resources` 加载 `libpdfium.dylib`，并把它们暂存到 `resources/darwin-arm64/` 和
`resources/darwin-amd64/`；MyGo 会把两者合并为通用二进制，并为应用、worker 和库签名。默认
使用 ad-hoc 签名；`macos.signingIdentity` 或 `-sign` 指定 Developer ID，MyGo 的
`-skip-notarize`、`-skip-dmg` 等参数也会透传。

[`.github/workflows/package.yml`](../../.github/workflows/package.yml) 在 Linux、macOS 和
Windows 运行器上构建并检查所有安装包：验证包内布局、worker 的 rpath、macOS 通用二进制及
其签名，并用包内的 worker 运行 PDFium 集成测试。推送 `v*` 标签时，它会把安装包和合并的
`SHA256SUMS` 以及用 `MYGO_UPDATER_PRIVATE_KEY` 签名的 `SHA256SUMS.sig` 上传到 GitHub 草稿发布；
设置该密钥时，构建还会生成已签名的更新文件并一并上传。发布说明取自该版本的 `CHANGELOG.md`
章节。

应用图标是 `app/appicon.png`，由 [`mygo.json`](../../mygo.json) 的 `icon` 声明，并由
`app/appicon.go` 内嵌供标签条使用，是正方形 1024×1024 PNG。MyGo 据此生成 Windows `.ico`、
macOS `.icns` 和 Linux hicolor 尺寸，所以请保持源图为正方形，并且只替换这一个文件。

Windows 安装程序自己的 NSIS 钩子位于
[`packaging/windows/installer.nsh`](../../packaging/windows/installer.nsh)，由
[`mygo.json`](../../mygo.json) 的 `windows.installerInclude` 指定。它们为 Windows 的默认应用页
和**打开方式**中的名称注册 GoGoPDF；见[设计](design.md#设置与语言)。

提交变化前运行以下检查：

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool mygo vet .
GOGOPDF_REQUIRE_INTEGRATION=1 go test -count=1 ./...
GOGOPDF_REQUIRE_INTEGRATION=1 go test -race -count=1 ./...
```

测试默认在仓库
根的 `build/pdfium-worker` 查找 worker，Windows 上为 `build/pdfium-worker.exe`，也可以用
`GOGOPDF_PDFIUM_WORKER` 指定路径。设置 `GOGOPDF_REQUIRE_INTEGRATION=1` 后，缺失
worker 或 PDFium 库会直接失败而不是跳过。测试二进制在 `TestMain` 中关闭共享
worker 池，其启动的 `pdfium-worker` 进程随测试一起退出。

运行指定的集成测试：

```sh
GOGOPDF_REQUIRE_INTEGRATION=1 go test -count=1 ./pdf -run '^TestPasswordRetryAndExtractionPermissions$'
```

如果 `pkg-config --exists pdfium` 没有报告版本 8193，`scripts/setup-pdfium.sh` 会下载已固定
的 `chromium/8193` 压缩包、校对其 SHA-256，并写入 `.pdfium/pdfium.pc` 和 `.pdfium/env.sh`；
执行 `source env.sh` 可把该目录加入 `PKG_CONFIG_PATH`。CGO 构建使用同一个 `pdfium`
pkg-config 名称。

用 [Typst](https://typst.app/) 重新生成随附的示例：

```sh
typst compile --ignore-system-fonts app/sample-en.typ app/sample-en.pdf
typst compile --font-path "C:\Windows\Fonts" app/sample-zh-Hans.typ app/sample-zh-Hans.pdf
```

英文示例使用 Typst 自带的字体。中文示例需要系统中的 CJK 字体：把 `--font-path`
指向存放该字体的目录（例如上面的 Windows 字体目录，macOS 为
`/System/Library/Fonts`，Linux 为 `/usr/share/fonts`），Typst 会把它内嵌到写出的
PDF 中。请保持 `sample-en.typ` 与 `sample-zh-Hans.typ` 同步；应用按自己的语言
打开其中之一。

加密 fixture 的生成步骤见 [`pdf/testdata/README.md`](../../pdf/testdata/README.md)。

## 约定

提交前运行上面的检查。修改导航、输入或渲染后，请实际操作应用并说明测试过的平台。
组件边界见[设计](design.md)，仓库约定见 [`AGENTS.md`](../../AGENTS.md)。提交使用英文
Conventional Commits。

## 发布更新

应用检查 [`mygo.json`](../../mygo.json) 的 `updates` 所指仓库在 GitHub 上的最新发布，并下载
其中的安装包。`go tool mygo keygen` 在用户配置目录的 `mygo/update-keys` 下写出密钥对并打印
应写入 `mygo.json` 的公钥；私钥 `mygo-update.key` 不入库，应保存在密码管理器和 CI 的
`MYGO_UPDATER_PRIVATE_KEY` 密钥中。它给 `mygo build` 写在安装包旁的更新文件签名。

把私钥交给 `go tool mygo build`，构建出的更新文件即被签名；加上 `-upload` 会把安装包、压缩包、
增量包和各平台清单写到 GitHub 的草稿发布（`GH_TOKEN` 或 `GITHUB_TOKEN` 用于认证）：

```sh
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" go tool mygo build
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" go tool mygo build -upload
```

发布草稿后，已安装的应用就会检查它。标签取 `v` 加版本号，如 `version` 为 `0.2.0` 时用
`v0.2.0`，并在 `CHANGELOG.md` 中写好该版本的一节：`Packages` 工作流会把它作为发布说明，
更新窗口则展示已签名的平台更新清单中的说明。标签版本与 `mygo.json` 的 `version` 不一致，
或该版本的 `CHANGELOG.md` 一节缺失、为空时，工作流会在构建前直接失败；上传的更新清单版本
与标签不一致也会被拒绝。工作流还会通过
[`scripts/sign-checksums.go`](../../scripts/sign-checksums.go) 用 `MYGO_UPDATER_PRIVATE_KEY`
对 `SHA256SUMS` 签名并上传 `SHA256SUMS.sig`，已安装的应用在安装前会验证它；只有两个文件都
齐全时才可发布。检查不带凭据读取发布，因此仓库在更新发布后应公开；环境中的 `GH_TOKEN` 或
`GITHUB_TOKEN` 可在开发期间读取私有仓库。仓库私有时请带令牌验证更新窗口，公开后再从安装包
验证。

## 更新 PDFium 资源

版本固定信息在 `scripts/setup-pdfium.sh`：`version=8193`，以及每个目标（`linux-x64`、
`linux-arm64`、`windows-x64`、`windows-arm64`、`mac-x64`、`mac-arm64`、`mac-universal`）
的压缩包及其 SHA-256；`host` 目标由 `uname` 推导。修改后请在干净的 `.pdfium/` 上运行
`bash scripts/setup-pdfium.sh`，确认 `pkg-config --modversion pdfium` 报告新版本且上面的检查
通过。许可声明在
[`third_party/pdfium/`](../../third_party/pdfium/README.md)，需与 SDK 版本一起更新
`third_party/pdfium/LICENSE`。
