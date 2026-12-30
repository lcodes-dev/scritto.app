#!/usr/bin/env bash
# Installs everything needed to build the Blood port on a fresh Linux x86-64
# machine, such as a Claude cloud session. No Mac needed. Safe to run again.
#
#   app/tools/setup-linux.sh           install, then run the checks
#   app/tools/setup-linux.sh --check   only run the checks
#
# Every download is pinned to a version and a SHA-256. To move to a newer
# Blood, change the BLOOD_* and INSTALLER_* values, smoke/workspace.blood and mise.toml together. After a change of
# WGPU_VERSION, run make_wgpu_notices.py.
set -euo pipefail

BLOOD_VERSION=0.0.28
INSTALLER_SHA256=29e42b571c5a519500dd65a94a285d20ade25f9a953f78c935f139309b526251
BLOOD_COMMIT=c3b7430d145ebedb7248e0b92a86780d14c8c211 # what the v0.0.28 tag points to
BLOOD_ARCHIVE_SHA256=6722f48ec0407017595c0539682077132385607710f1657e3766884a6483365b
WGPU_VERSION=v29.0.1.1
WGPU_SHA256=95a4d90c071005a98d03eab348beaa6b07e16eb00d1dcdb9f8348f75eb97ec5a

# Blood only lets a fetched package, such as ui, use headers from the system folders.
WGPU_DIR=/usr/local
# Blood's source: its packages, guides, examples and coding skill.
BLOOD_SRC=$HOME/.blood/src/v$BLOOD_VERSION
WGPU_STAMP=$WGPU_DIR/lib/libwgpu_native.sha256
PACKAGES=(clang-19 lld-19 pkg-config unzip libwayland-dev libfreetype-dev
  libharfbuzz-dev libfontconfig-dev libxkbcommon-dev libxcb1-dev
  libxcb-randr0-dev libvulkan1 mesa-vulkan-drivers
  fonts-inter fonts-dejavu-core fonts-dejavu-mono fonts-noto-color-emoji fonts-noto-cjk
  libdbus-1-dev patchelf squashfs-tools)

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

die() { echo "setup-linux: $*" >&2; exit 1; }

[ "$(uname -sm)" = "Linux x86_64" ] || die "this script is for Linux x86-64; on macOS run Blood's own installer"
SUDO=
[ "$(id -u)" = 0 ] || SUDO=sudo
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

fetch() { # url sha256 file
  curl -fsSL --proto '=https' --retry 3 -o "$3" "$1"
  echo "$2  $3" | sha256sum -c --quiet - || die "checksum mismatch: $1"
}

install_packages() {
  dpkg -s "${PACKAGES[@]}" >/dev/null 2>&1 && return
  # An unrelated apt source that is unreachable must not stop the setup.
  $SUDO apt-get update -qq || true
  $SUDO env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${PACKAGES[@]}" >/dev/null
}

install_blood() {
  local dir=$HOME/.blood/toolchains/v$BLOOD_VERSION
  if [ ! -x "$dir/blood" ]; then
    fetch "https://raw.githubusercontent.com/anomalyco/blood/v$BLOOD_VERSION/tools/install/install.sh" \
      "$INSTALLER_SHA256" "$TMP/install.sh"
    sh "$TMP/install.sh" --version "$BLOOD_VERSION" >/dev/null
  fi
  [ "$(cat "$dir/.archive-sha256")" = "$BLOOD_ARCHIVE_SHA256" ] || die "unexpected Blood archive in $dir"
}

install_source() {
  if [ ! -d "$BLOOD_SRC" ]; then
    mkdir -p "$(dirname "$BLOOD_SRC")"
    GIT_LFS_SKIP_SMUDGE=1 git -c advice.detachedHead=false clone -q --depth 1 --branch "v$BLOOD_VERSION" \
      https://github.com/anomalyco/blood "$TMP/src"
    mv "$TMP/src" "$BLOOD_SRC"
  fi
  [ "$(git -C "$BLOOD_SRC" rev-parse HEAD)" = "$BLOOD_COMMIT" ] || die "unexpected Blood source in $BLOOD_SRC"
}

download_wgpu() {
  [ "$(cat "$WGPU_STAMP" 2>/dev/null)" = "$WGPU_SHA256" ] && return
  fetch "https://github.com/gfx-rs/wgpu-native/releases/download/$WGPU_VERSION/wgpu-linux-x86_64-release.zip" \
    "$WGPU_SHA256" "$TMP/wgpu.zip"
}

install_wrappers() {
  if [ -f "$TMP/wgpu.zip" ]; then
    $SUDO unzip -qo "$TMP/wgpu.zip" 'include/*' lib/libwgpu_native.so -d "$WGPU_DIR"
    $SUDO ldconfig
    echo "$WGPU_SHA256" | $SUDO tee "$WGPU_STAMP" >/dev/null
  fi
  # lld: ui names its Linux libraries in a way only lld reads, and GNU ld fails on Blood's tests.
  # The define makes a missing wgpu-native a build error instead of an app that can't draw.
  $SUDO tee /usr/local/bin/blood-cc >/dev/null <<CC
#!/bin/sh
exec clang-19 -fuse-ld=lld -DUI_LINUX_HAS_WGPU=1 "\$@"
CC
  # On PATH in every shell, with the compiler above unless BLOOD_CC says otherwise.
  $SUDO tee /usr/local/bin/blood >/dev/null <<'BLOOD'
#!/bin/sh
export BLOOD_CC="${BLOOD_CC:-/usr/local/bin/blood-cc}"
exec "$HOME/.blood/bin/blood" "$@"
BLOOD
  $SUDO chmod 755 /usr/local/bin/blood-cc /usr/local/bin/blood
}

check() {
  export PATH=/usr/local/bin:$PATH
  blood --version
  cp -R "$HERE/smoke" "$TMP/smoke"
  mkdir "$TMP/smoke/pkg"
  cp -R "$BLOOD_SRC"/pkg/{abi,color,gpu,motion,ui,verify} "$TMP/smoke/pkg/"
  cd "$TMP/smoke"
  blood test app
  blood build smoke.main -o ./smoke
  ./smoke --headless-render "$TMP/smoke.png" --frames 2
  [ "$(head -c 8 "$TMP/smoke.png" | od -An -tx1 | tr -d ' \n')" = 89504e470d0a1a0a ] || die "the ui library did not render a PNG"
  if [ -n "${SMOKE_PNG:-}" ]; then cp "$TMP/smoke.png" "$SMOKE_PNG"; fi
  echo "Blood is ready: it compiles, tests and renders a window to a PNG."
}

if [ "${1:-}" != --check ]; then
  # These don't depend on each other. Each wait stops the script if its job failed.
  install_packages & packages=$!
  install_blood & blood=$!
  install_source & source=$!
  download_wgpu & wgpu=$!
  wait "$blood"; wait "$source"; wait "$wgpu"; wait "$packages"
  install_wrappers
  "$HERE/build-openssl.sh"
fi
check
