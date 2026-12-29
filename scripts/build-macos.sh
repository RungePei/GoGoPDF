#!/usr/bin/env bash
# Build the complete GoGoPDF package for macOS: a universal GoGoPDF.app and
# its disk image, for Apple Silicon and Intel Macs in one app.
#
# Usage: bash scripts/build-macos.sh [mygo build flags]
#
# The script runs on macOS, where the disk image and codesigning work. It
# builds pdfium-worker for arm64 and amd64, links each with its rpath set to
# @loader_path so it loads libpdfium.dylib from Contents/Resources beside it,
# stages both under resources/darwin-<arch>/ and lets MyGo combine them into
# universal binaries. MyGo signs the app, the worker and the library with
# macos.signingIdentity (ad hoc with "-", the default), or with -sign.
# Extra flags go to `go tool mygo build`, for example -skip-notarize.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

if [ "$(uname -s)" != Darwin ]; then
  echo "macOS packages build on macOS: the disk image and codesigning need a Mac." >&2
  exit 1
fi

bash scripts/setup-pdfium.sh mac-universal
sdk="${PDFIUM_DIR:-$root/.pdfium/mac-universal}"
if [ ! -f "$sdk/pdfium.pc" ]; then
  echo "PDFium SDK missing at $sdk; run scripts/setup-pdfium.sh mac-universal." >&2
  exit 1
fi
libdir="$sdk/lib"

for arch in arm64 amd64; do
  stage="resources/darwin-$arch"
  rm -rf "$stage"
  mkdir -p "$stage"
  # Go calls the Intel architecture amd64; clang expects x86_64.
  cc_arch="$arch"
  if [ "$arch" = amd64 ]; then
    cc_arch=x86_64
  fi
  # The rpath stays @loader_path: dyld resolves it against the worker's
  # directory in Contents/Resources, wherever the app is installed.
  GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 \
    CC="clang -arch $cc_arch" \
    PKG_CONFIG_LIBDIR="$sdk" PKG_CONFIG_PATH= \
    go build -tags pdfium_experimental \
    -ldflags '-extldflags=-Wl,-rpath,@loader_path' \
    -o "$stage/pdfium-worker" ./cmd/pdfium-worker
  cp "$libdir/libpdfium.dylib" "$stage/libpdfium.dylib"
done

# MyGo defaults CGO_ENABLED=0 unless it is already set, which would exclude
# defaultpdf_darwin.go and its Launch Services calls from the app build.
CGO_ENABLED=1 go tool mygo build -platform darwin/universal "$@"

echo "macOS universal package in $root/build/darwin-universal"
