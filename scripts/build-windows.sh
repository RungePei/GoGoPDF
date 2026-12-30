#!/usr/bin/env bash
# Build the complete GoGoPDF packages for Windows from a Unix host or MSYS2.
#
# Usage: bash scripts/build-windows.sh [amd64|arm64 ...] [mygo build flags]
#
# The packages ship pdfium-worker.exe and pdfium.dll beside GoGoPDF.exe, where
# MyGo installs resources/windows-<arch> and where Windows loads the DLL for
# the worker process. The script builds amd64 when no architecture is named.
# amd64 needs MinGW-w64 (x86_64-w64-mingw32-gcc, or MINGW_PREFIX); arm64
# needs an aarch64-w64-mingw32 compiler such as llvm-mingw (CC_arm64 names
# one). Extra flags not naming an architecture go to `go tool mygo build`,
# for example -skip-installer.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

archs=()
mygo_args=()
for arg in "$@"; do
  case "$arg" in
    amd64 | arm64) archs+=("$arg") ;;
    -*) mygo_args+=("$arg") ;;
    *)
      echo "Unknown argument $arg; use amd64, arm64 or flags of mygo build." >&2
      exit 2
      ;;
  esac
done
if [ "${#archs[@]}" -eq 0 ]; then
  archs=(amd64)
fi
if [ -n "${PDFIUM_DIR:-}" ] && [ "${#archs[@]}" -gt 1 ]; then
  echo "PDFIUM_DIR names one SDK; leave it unset to build several architectures." >&2
  exit 1
fi

compiler() {
  case "$1" in
    amd64)
      local prefix="${MINGW_PREFIX:-x86_64-w64-mingw32-}"
      local override="${CC_amd64:-${prefix}gcc}"
      if command -v "$override" >/dev/null 2>&1; then
        echo "$override"
        return
      fi
      echo "No Windows amd64 C compiler at $override; install MinGW-w64 (x86_64-w64-mingw32-gcc), set MINGW_PREFIX or CC_amd64." >&2
      ;;
    arm64)
      if [ -n "${CC_arm64:-}" ]; then
        if command -v "$CC_arm64" >/dev/null 2>&1; then
          echo "$CC_arm64"
          return
        fi
        echo "No Windows arm64 C compiler at $CC_arm64." >&2
      else
        local candidate
        for candidate in aarch64-w64-mingw32-clang aarch64-w64-mingw32-gcc; do
          if command -v "$candidate" >/dev/null 2>&1; then
            echo "$candidate"
            return
          fi
        done
        echo "No Windows arm64 C compiler; install llvm-mingw (aarch64-w64-mingw32-clang) or set CC_arm64." >&2
      fi
      ;;
  esac
  exit 1
}

platforms=()
for arch in "${archs[@]}"; do
  cc="$(compiler "$arch")"
  case "$arch" in
    amd64) pdfium_target=windows-x64 ;;
    arm64) pdfium_target=windows-arm64 ;;
  esac
  bash scripts/setup-pdfium.sh "$pdfium_target"
  sdk="${PDFIUM_DIR:-$root/.pdfium/$pdfium_target}"

  stage="resources/windows-$arch"
  rm -rf "$stage"
  mkdir -p "$stage"
  # -H=windowsgui sets the PE GUI subsystem so Windows does not allocate a
  # console window when the app starts this worker. The plugin handshake and
  # RPC still work: go-plugin uses the child's pipes and a local TCP address.
  GOOS=windows GOARCH="$arch" CGO_ENABLED=1 \
    CC="$cc" \
    PKG_CONFIG_LIBDIR="$sdk" PKG_CONFIG_PATH= \
    go build -tags pdfium_experimental -ldflags="-H=windowsgui" \
    -o "$stage/pdfium-worker.exe" ./cmd/pdfium-worker
  cp "$sdk/bin/pdfium.dll" "$stage/pdfium.dll"
  platforms+=("windows/$arch")
done

joined="$(IFS=,; echo "${platforms[*]}")"
go tool mygo build -platform "$joined" "${mygo_args[@]}"

for arch in "${archs[@]}"; do
  echo "Windows $arch package in $root/build/windows-$arch"
done
