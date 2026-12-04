source /env.sh
GP=/repo/.gpui-wt/samples/gpui/target/release/scritto-gpui
K() { wtype -k F13 -s 200 "$@"; }
gmem() { for p in $(pgrep -x scritto-gpui); do echo "$(awk '/^Pss:/{print int($2/1024)}' /proc/$p/smaps_rollup) MB PSS scritto-gpui"; done; }
rm -f /tmp/shots/gpui-*
for S in 1 1.25; do
  T=$(echo $S | tr -d .)
  scale $S
  pkill -x scritto-gpui; sleep 0.5
  $GP > /tmp/gpui.log 2>&1 & sleep 8; shot gpui-s$T-01-today; [ $S = 1.25 ] && { echo "-- idle"; gmem; }
  K -M ctrl 2 -m ctrl; sleep 2; shot gpui-s$T-02-inbox
  K -M ctrl k -m ctrl; sleep 1.5; K "Slow Ledger"; sleep 1.5; shot gpui-s$T-03-palette
  K -k Return; sleep 8; shot gpui-s$T-04-newsletter-html; [ $S = 1.25 ] && { echo "-- after HTML newsletter"; gmem; }
done
pkill -x scritto-gpui
grep -iE "vulkan|gpu|adapter|wayland|error|panic" /tmp/gpui.log | head -8
