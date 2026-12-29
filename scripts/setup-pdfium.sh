#!/usr/bin/env bash
# Prepare the pinned PDFium SDK used by CGO builds and integration tests.
#
# Without an argument it prepares the SDK of the host. Pass a target to
# prepare the SDK of another platform: linux-x64, linux-arm64, windows-x64,
# windows-arm64, mac-x64, mac-arm64 or mac-universal. The scripts/build-*.sh
# scripts use those targets to link pdfium-worker against the right SDK.
set -euo pipefail

version=8193
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

target="${1:-host}"
if [ "$target" = host ]; then
  case "$(uname -s)-$(uname -m)" in
    Linux-x86_64 | Linux-amd64)
      target=linux-x64
      ;;
    Linux-aarch64 | Linux-arm64)
      target=linux-arm64
      ;;
    Darwin-arm64)
      target=mac-arm64
      ;;
    Darwin-x86_64)
      target=mac-x64
      ;;
    MINGW*-x86_64 | MSYS*-x86_64 | CYGWIN*-x86_64)
      target=windows-x64
      ;;
    *)
      echo "No pinned PDFium archive for $(uname -s)-$(uname -m); install PDFium $version and provide a pdfium.pc file." >&2
      exit 1
      ;;
  esac
fi

case "$target" in
  linux-x64)
    asset=pdfium-linux-x64.tgz
    sha256=36c4e0662cd8189e43a67632dc39ed895ff80d68d51213058f17cc2d186845d3
    ;;
  linux-arm64)
    asset=pdfium-linux-arm64.tgz
    sha256=b1277515589da87eff56325f56cbd2cf1c7e5a0cf9ab5ef82af46f3690d36792
    ;;
  windows-x64)
    asset=pdfium-win-x64.tgz
    sha256=7af887b8d1644395b5b2f536c67e58c8901e6cd5d3ae78b6d1aa94e6cb92017f
    ;;
  windows-arm64)
    asset=pdfium-win-arm64.tgz
    sha256=dc7a249524db527c22bf31158e9ff02374396ed2da6783d85dae7073e92d198e
    ;;
  mac-x64)
    asset=pdfium-mac-x64.tgz
    sha256=01d8ffa1fb48a26ce0a397a10f2e2190be2dafeac66342521e57c9752a4e7cf0
    ;;
  mac-arm64)
    asset=pdfium-mac-arm64.tgz
    sha256=c300f2e27aa33b08d68ca0170491a0d99197eea932f63b817d57745d0ab22ca0
    ;;
  mac-universal)
    asset=pdfium-mac-univ.tgz
    sha256=e40e96682bb8bd022dcde0847a7dda10520ad10c69cf9c664c0db16377d95b61
    ;;
  *)
    echo "Unknown PDFium target $target; use linux-x64, linux-arm64, windows-x64, windows-arm64, mac-x64, mac-arm64 or mac-universal." >&2
    exit 1
    ;;
esac

# The host SDK keeps its flat .pdfium/ location; other targets get a directory
# of their own so a cross-build never shadows the host libraries.
if [ "$target" = linux-x64 ]; then
  default_dest="$root/.pdfium"
else
  default_dest="$root/.pdfium/$target"
fi
dest="${PDFIUM_DIR:-$default_dest}"

# Native Windows toolchains read the pkg-config file with Windows paths: cc
# and ld take -I and -L paths as written, without MSYS's path conversion.
case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN*) pc_prefix="$(cygpath -m "$dest")" ;;
  *) pc_prefix="$dest" ;;
esac

write_pc() {
  cat > "$dest/pdfium.pc" <<EOF
prefix=$pc_prefix
exec_prefix=\${prefix}
libdir=\${prefix}/lib
includedir=\${prefix}/include

Name: PDFium
Description: PDFium
Version: $version
Requires:

Libs: -L\${libdir} -lpdfium
Cflags: -I\${includedir}
EOF
}

if [ "$target" = linux-x64 ] && pkg-config --exists pdfium 2>/dev/null && [ "$(pkg-config --modversion pdfium)" = "$version" ]; then
  echo "Using PDFium $version from pkg-config."
  exit 0
fi

# An earlier run already extracted and checked the SDK into dest.
if [ -f "$dest/pdfium.pc" ] && grep -qx "BUILD=$version" "$dest/VERSION" 2>/dev/null &&
  PKG_CONFIG_LIBDIR="$dest" PKG_CONFIG_PATH= pkg-config --modversion pdfium 2>/dev/null | grep -qx "$version"; then
  write_pc
  echo "Using prepared PDFium $version ($target) in $dest."
  exit 0
fi

mkdir -p "$dest"
archive="$dest/$asset"
if [ ! -f "$archive" ]; then
  curl --fail --location --retry 3 --output "$archive" \
    "https://github.com/bblanchon/pdfium-binaries/releases/download/chromium/$version/$asset"
fi

# macOS ships a BSD sha256sum that lacks GNU's --check/--status options;
# use Perl's shasum there and GNU coreutils elsewhere.
if [ "$(uname -s)" = Darwin ]; then
  echo "$sha256  $archive" | shasum -a 256 -c -s
else
  echo "$sha256  $archive" | sha256sum --check --status
fi
tar -xzf "$archive" -C "$dest"
rm -f "$archive"

case "$target" in
  windows-*)
    # GNU ld resolves -lpdfium to libpdfium.dll.a, while the archive carries the
    # MSVC import library under its own name.
    [ -f "$dest/lib/libpdfium.dll.a" ] || cp "$dest/lib/pdfium.dll.lib" "$dest/lib/libpdfium.dll.a"
    ;;
esac

write_pc

cat > "$dest/env.sh" <<EOF
export PKG_CONFIG_PATH="$dest\${PKG_CONFIG_PATH:+:\$PKG_CONFIG_PATH}"
EOF

# A prepared SDK is checked on its own: an inherited PKG_CONFIG_PATH may name
# another checkout's SDK or use another platform's path syntax.
PKG_CONFIG_LIBDIR="$dest" PKG_CONFIG_PATH= pkg-config --modversion pdfium | grep -qx "$version"
echo "PDFium $version ($target) extracted to $dest. Run: . $dest/env.sh"
