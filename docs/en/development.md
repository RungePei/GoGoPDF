# Develop GoGoPDF

[简体中文](../zh-CN/development.md)

## Run the application and tests

Go 1.27.5 is required; MyGo is pinned in [`go.mod`](../../go.mod) and the PDFium
version is 8193.

| Command | What it does |
| --- | --- |
| `go tool mygo dev` | Runs the [GoGoPDF application](../../app) with live reload. |
| `GOFLAGS=-tags=mygo_nowebview go tool mygo build` | Packages the application with MyGo's native resources under `build/`. |
| `bash scripts/setup-pdfium.sh` | Checks for PDFium 8193 through `pkg-config`, or downloads and verifies it into `.pdfium/`. |

The worker must be built with the experimental PDFium build tag:

```sh
go build -tags pdfium_experimental -o build/pdfium-worker ./cmd/pdfium-worker
```

## Build install packages

Each platform builds its complete install packages from source. The scripts
prepare the pinned PDFium SDK with `scripts/setup-pdfium.sh`, build
`pdfium-worker` with CGO, stage it with the PDFium shared library under
`resources/<goos>-<goarch>/` and run `go tool mygo build` for the platform.
MyGo copies that directory into the package beside the executable (or under
`Contents/Resources` on macOS), where `Options.LibraryPath` points the app.
The `resources` entries of [`mygo.json`](../../mygo.json) ship in every
package too: `LICENSE` and `third_party/pdfium`, the latter under the base
name `pdfium/`.

| Platform | Command | Packages under `build/` |
| --- | --- | --- |
| Linux | `bash scripts/build-linux.sh [amd64\|arm64 ...]` | `linux-<arch>/`: `.deb`, `.rpm`, `PKGBUILD` and the `.tar.gz` archive with `install.sh` |
| Windows | `bash scripts/build-windows.sh [amd64\|arm64 ...] [flags]` | `windows-<arch>/`: `gogopdf-setup-<version>-<arch>.exe` and `install.ps1` |
| macOS | `bash scripts/build-macos.sh [flags]` | `darwin-universal/`: `GoGoPDF.app` and `gogopdf-<version>.dmg` |

Linux packages build on Linux (WSL counts) and default to the host
architecture. The amd64 worker needs gcc (`cc`, or `CC_amd64` such as
`x86_64-linux-gnu-gcc` on an arm64 host); arm64 needs
`aarch64-linux-gnu-gcc` or the compiler `CC_arm64` names. The worker links
with `-Wl,-rpath,$ORIGIN`, so it finds
`libpdfium.so` in `/opt/gogopdf` beside it after installation. The `linux`
block of `mygo.json` supplies the maintainer, comment, categories, the
`gogopdf` command and the package formats; the packages install the app in
`/opt/gogopdf`, the command in `/usr/bin/gogopdf`, and the desktop entry
`gogopdf.desktop`, which the default app row asks `xdg-mime` about.

Windows packages cross-build from a Unix host or MSYS2 and default to amd64.
amd64 needs MinGW-w64 (`x86_64-w64-mingw32-gcc`, `MINGW_PREFIX` or
`CC_amd64`). arm64 needs an `aarch64-w64-mingw32` compiler such as llvm-mingw
(`CC_arm64`, default `aarch64-w64-mingw32-clang`); the `Packages` workflow
installs llvm-mingw for it. MyGo makes the NSIS installer when `nsis` is on
`PATH`, or downloads it on Windows. The package ships `pdfium-worker.exe`
and `pdfium.dll` beside `GoGoPDF.exe`, where the worker process finds the
DLL. The worker is built with `-ldflags="-H=windowsgui"` so it uses the
Windows GUI subsystem and does not open a console window when the app starts
it. Extra flags go to the MyGo build, for example `-skip-installer`.

macOS builds on macOS only, because the disk image and codesigning need a
Mac. The script builds arm64 and amd64 workers with `clang -arch`, links
them with `-Wl,-rpath,@loader_path` so the worker loads `libpdfium.dylib`
from `Contents/Resources`, stages `resources/darwin-arm64/` and
`resources/darwin-amd64/`, and MyGo combines the two into universal binaries
and signs the app, the worker and the library. Signing is ad hoc by default;
`macos.signingIdentity` or `-sign` names a Developer ID, and MyGo's flags
such as `-skip-notarize` and `-skip-dmg` pass through.

[`.github/workflows/package.yml`](../../.github/workflows/package.yml) builds
and checks all packages on Linux, macOS and Windows runners: it verifies the
package layout, the worker's rpath, the universal macOS binaries and their
signatures, and starts the packaged worker in a PDFium integration test. A
`v*` tag uploads the packages, a merged `SHA256SUMS` and `SHA256SUMS.sig`
signed with `MYGO_UPDATER_PRIVATE_KEY` to a draft GitHub release; with that
secret the build also produces the signed update files and they are uploaded
too. The release notes come from that version's `CHANGELOG.md` section.

The application icon is `app/appicon.png`, a square 1024×1024 PNG declared by
`icon` in [`mygo.json`](../../mygo.json) and embedded by `app/appicon.go` for
the tab strip. MyGo derives the Windows `.ico`, the
macOS `.icns` and the Linux hicolor sizes from it, so keep the source square and
replace only that file.

The Windows installer's own NSIS hooks live in
[`packaging/windows/installer.nsh`](../../packaging/windows/installer.nsh) and
are named by `windows.installerInclude` in [`mygo.json`](../../mygo.json). They
register GoGoPDF for the Windows Default apps page and its **Open with** name;
see [design](design.md#settings-and-languages).

Run the following checks before submitting changes:

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool mygo vet .
GOGOPDF_REQUIRE_INTEGRATION=1 go test -count=1 ./...
GOGOPDF_REQUIRE_INTEGRATION=1 go test -race -count=1 ./...
```

Tests look for the worker at `build/pdfium-worker` relative to the repository
root, or `build/pdfium-worker.exe` on Windows, and fall back to
`GOGOPDF_PDFIUM_WORKER`. The `GOGOPDF_REQUIRE_INTEGRATION=1` environment
variable makes a missing worker or PDFium library a failure rather than a skip.
The test binaries close the shared worker pool in `TestMain`, so the
`pdfium-worker` processes they started exit with them.

For a focused integration run:

```sh
GOGOPDF_REQUIRE_INTEGRATION=1 go test -count=1 ./pdf -run '^TestPasswordRetryAndExtractionPermissions$'
```

`scripts/setup-pdfium.sh` prepares PDFium when `pkg-config --exists pdfium`
does not already report version 8193. It downloads the pinned
`chromium/8193` archive, checks its SHA-256 and writes `.pdfium/pdfium.pc`
and `.pdfium/env.sh`; source `env.sh` to add that directory to
`PKG_CONFIG_PATH`. The CGO build uses the same `pdfium` pkg-config name.

To regenerate the bundled samples with [Typst](https://typst.app/), run:

```sh
typst compile --ignore-system-fonts app/sample-en.typ app/sample-en.pdf
typst compile --font-path "C:\Windows\Fonts" app/sample-zh-Hans.typ app/sample-zh-Hans.pdf
```

The English sample uses the fonts Typst bundles. The Chinese sample needs a
CJK font from the system: pass `--font-path` a directory that holds one, such
as the Windows font directory above (`/System/Library/Fonts` on macOS or
`/usr/share/fonts` on Linux), and Typst embeds it into the PDF it
writes. Keep `sample-en.typ` and `sample-zh-Hans.typ` in sync; the
application opens the one its language names.

The encrypted fixtures have a separate regeneration procedure in
[`pdf/testdata/README.md`](../../pdf/testdata/README.md).

## Conventions

Run the checks above before submitting changes. For changes in navigation, input
or rendering, exercise the application and note the platforms tested.
See [design](design.md) for component boundaries and [`AGENTS.md`](../../AGENTS.md)
for repository conventions. Commit with English Conventional Commits.

## Publish updates

The app checks the newest GitHub release of the repository the `updates`
block of [`mygo.json`](../../mygo.json) names and downloads its install
package. `go tool mygo keygen` writes the key pair under `mygo/update-keys`
in the user's configuration directory and prints the public key that goes in
`mygo.json`; the secret, `mygo-update.key`, stays out of the repository, in a
password manager and in the `MYGO_UPDATER_PRIVATE_KEY` secret of CI. It
signs the update files `mygo build` writes beside the installers.

Give `go tool mygo build` that secret so the build's update files are signed,
and `-upload` to write the installers, archives, deltas and per-platform
manifests to a draft release on GitHub (`GH_TOKEN` or `GITHUB_TOKEN`
authenticates it):

```sh
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" go tool mygo build
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" go tool mygo build -upload
```

Publishing the draft makes it the release installed apps check. Tag it `v`
and the version, as `v0.2.0` for `version` `0.2.0`, and write that version's
section in `CHANGELOG.md`: the `Packages` workflow uses it as the release
notes, and the update window shows the notes of the signed platform update
manifest. The workflow fails before building when the tag version differs from
`mygo.json`'s `version` or that `CHANGELOG.md` section is missing or empty,
and it rejects uploaded update manifests whose version differs from the tag.
The workflow also signs `SHA256SUMS` with `MYGO_UPDATER_PRIVATE_KEY`
through [`scripts/sign-checksums.go`](../../scripts/sign-checksums.go) and
uploads `SHA256SUMS.sig`, which installed apps verify before installing any
package; publish a release only once both files are present. A check reads
the release without credentials, so the repository is public once updates
ship; `GH_TOKEN` or `GITHUB_TOKEN` in the environment reads a private one
while the app is in development. Exercise the update window from a run with
that token while the repository is private, and from an installed package
once it is public.

## Update PDFium assets

The pin lives in `scripts/setup-pdfium.sh`: `version=8193` and, for each
target (`linux-x64`, `linux-arm64`, `windows-x64`, `windows-arm64`,
`mac-x64`, `mac-arm64`, `mac-universal`), the archive and its SHA-256; the
`host` target follows `uname`. After updating them, run `bash
scripts/setup-pdfium.sh` from a clean `.pdfium/` and verify that `pkg-config
--modversion pdfium` reports the new version and that the checks above pass.
License notices live under
[`third_party/pdfium/`](../../third_party/pdfium/README.md); bring them and
`third_party/pdfium/LICENSE` in sync with the SDK release.
