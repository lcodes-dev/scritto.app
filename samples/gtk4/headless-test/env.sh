export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 GDK_BACKEND=wayland
export SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock 2>/dev/null | head -1)
APP=/repo/samples/gtk4/target/release/scritto-gtk
start_app() { pkill -x scritto-gtk; pkill -f "^/usr/lib/webkitgtk"; sleep 0.5; env WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 "$@" dbus-run-session $APP >/tmp/app.log 2>&1 & sleep ${WAIT:-4}; }
scale() { swaymsg -q "output HEADLESS-1 resolution 1920x1080 scale $1"; sleep 1; }
shot() { grim /tmp/shots/$1.png; }
mem() { # PSS in MB per process, plus total
  for p in $(pgrep -f "^(/repo/samples/gtk4/target/release/scritto-gtk|/usr/lib/webkitgtk)"); do echo "$(awk '/^Pss:/{print int($2/1024)}' /proc/$p/smaps_rollup) MB $(cat /proc/$p/comm)"; done | sort -rn | awk '{s+=$1; print} END{print s " MB total (PSS)"}'
}
