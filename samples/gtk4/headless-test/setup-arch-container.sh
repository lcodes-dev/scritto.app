#!/bin/bash
# How the cloud test was set up (Arch container, no GPU). Run as root inside `archlinux:latest`.
set -e
pacman -Syu --noconfirm --needed base-devel rust gtk4 libadwaita webkitgtk-6.0 hyprland sway grim wtype \
  mesa vulkan-swrast vulkan-icd-loader noto-fonts noto-fonts-emoji cantarell-fonts git procps-ng time \
  libxkbcommon libxkbcommon-x11 wayland fontconfig freetype2 alsa-lib openssl zstd clang cmake pkgconf
setcap -r /usr/bin/sway            # containers refuse sway's cap_sys_nice
dbus-uuidgen --ensure=/etc/machine-id
id u >/dev/null 2>&1 || useradd -m u
install -d -o u -m 700 /run/user/1000
cp "$(dirname "$0")/sway.cfg" /home/u/sway.cfg
# Start a headless wlroots compositor (pixman = CPU renderer):
su u -c 'XDG_RUNTIME_DIR=/run/user/1000 WLR_BACKENDS=headless WLR_RENDERER=pixman WLR_LIBINPUT_NO_DEVICES=1 sway -c /home/u/sway.cfg &'
# Then: su u -c 'bash run-all.sh'  (expects the repo at /repo and env.sh at /env.sh)
