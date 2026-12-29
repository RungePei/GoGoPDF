#!/usr/bin/env bash
# Build the complete GoGoPDF packages for Linux: the Debian package, the RPM
# package, the PKGBUILD for Arch Linux and the archive with install.sh.
#
# Usage: bash scripts/build-linux.sh [amd64|arm64 ...] [mygo build flags]
#
# The script runs on Linux and builds the host architecture when none is
# named. arm64 can be cross-built with aarch64-linux-gnu-gcc, or the compiler
# CC_arm64 names; CC_amd64 names the amd64 one. The packages ship
# pdfium-worker and libpdfium.so beside the gogopdf executable under
# /opt/gogopdf, with the worker's rpath set to $ORIGIN so it finds the
# library next to it. Extra flags go to `go tool mygo build`.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

if [ "$(uname -s)" != Linux ]; then
  echo "Linux packages build on Linux; run this script on Linux or WSL." >&2
  exit 1
fi

host_arch="$(uname -m)"
case "$host_arch" in
  x86_64 | amd64) host_arch=amd64 ;;
  aarch64 | arm64) host_arch=arm64 ;;
esac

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
  archs=("$host_arch")
fi
if [ -n "${PDFIUM_DIR:-}" ] && [ "${#archs[@]}" -gt 1 ]; then
  echo "PDFIUM_DIR names one SDK; leave it unset to build several architectures." >&2
  exit 1
fi

compiler() {
  local arch="$1" override="" candidate=""
  case "$arch" in
    amd64) override="${CC_amd64:-}" ;;
    arm64) override="${CC_arm64:-}" ;;
  esac
  if [ -n "$override" ]; then
    if command -v "$override" >/dev/null 2>&1; then
      echo "$override"
      return
    fi
    echo "No Linux $arch C compiler at $override." >&2
    exit 1
  fi
  if [ "$arch" = "$host_arch" ]; then
    candidate="${CC:-cc}"
    if command -v "$candidate" >/dev/null 2>&1; then
      echo "$candidate"
      return
    fi
    echo "No C compiler at $candidate; install gcc or set CC." >&2
    exit 1
  fi
  # Cross-builds only accept a compiler for the target architecture: the host
  # gcc would link code for the wrong machine.
  if [ "$arch" = arm64 ]; then
    for candidate in aarch64-linux-gnu-gcc; do
      if command -v "$candidate" >/dev/null 2>&1; then
        echo "$candidate"
        return
      fi
    done
    echo "No Linux arm64 C compiler; install aarch64-linux-gnu-gcc or set CC_arm64." >&2
  else
    for candidate in x86_64-linux-gnu-gcc; do
      if command -v "$candidate" >/dev/null 2>&1; then
        echo "$candidate"
        return
      fi
    done
    echo "No Linux amd64 C compiler; install x86_64-linux-gnu-gcc or set CC_amd64." >&2
  fi
  exit 1
}

platforms=()
for arch in "${archs[@]}"; do
  case "$arch" in
    amd64) pdfium_target=linux-x64 ;;
    arm64) pdfium_target=linux-arm64 ;;
  esac
  cc="$(compiler "$arch")"
  bash scripts/setup-pdfium.sh "$pdfium_target"
  if [ "$pdfium_target" = linux-x64 ]; then
    default_sdk="$root/.pdfium"
  else
    default_sdk="$root/.pdfium/$pdfium_target"
  fi
  sdk="${PDFIUM_DIR:-$default_sdk}"

  # A prepared SDK of our own takes precedence; otherwise the system's
  # pkg-config pdfium 8193 serves the linux-x64 build.
  if [ -f "$sdk/pdfium.pc" ]; then
    pkg_env=(PKG_CONFIG_LIBDIR="$sdk" PKG_CONFIG_PATH=)
  else
    pkg_env=(PKG_CONFIG_PATH=)
    if ! env "${pkg_env[@]}" pkg-config --exists pdfium 2>/dev/null || [ "$(env "${pkg_env[@]}" pkg-config --modversion pdfium)" != 8193 ]; then
      echo "PDFium 8193 is neither in $sdk nor in pkg-config; run scripts/setup-pdfium.sh $pdfium_target or install PDFium 8193." >&2
      exit 1
    fi
  fi
  libdir="$(env "${pkg_env[@]}" pkg-config --variable=libdir pdfium)"

  stage="resources/linux-$arch"
  rm -rf "$stage"
  mkdir -p "$stage"
  # $ORIGIN stays unexpanded so the worker finds libpdfium.so in its own
  # directory after installation, whatever directory that is.
  env GOOS=linux GOARCH="$arch" CGO_ENABLED=1 CC="$cc" "${pkg_env[@]}" \
    go build -tags pdfium_experimental \
    -ldflags '-extldflags=-Wl,-rpath,$ORIGIN' \
    -o "$stage/pdfium-worker" ./cmd/pdfium-worker
  cp "$libdir/libpdfium.so" "$stage/libpdfium.so"
  platforms+=("linux/$arch")
done

joined="$(IFS=,; echo "${platforms[*]}")"
go tool mygo build -platform "$joined" "${mygo_args[@]}"

for arch in "${archs[@]}"; do
  echo "Linux $arch packages in $root/build/linux-$arch"
done
