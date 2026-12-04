source /env.sh
rm -f /tmp/shots/*
K() { wtype -k F13 -s 200 "$@"; }
for S in 1 1.25 1.5; do
  T=$(echo $S | tr -d .)
  scale $S
  start_app X=1;                                        shot gtk-s$T-01-today
  K -M ctrl 2 -m ctrl; sleep 1.5;                       shot gtk-s$T-02-inbox
  WAIT=7 start_app SCRITTO_PAGE=inbox SCRITTO_OPEN=m1;  shot gtk-s$T-03-email
  K -M ctrl r -m ctrl; sleep 1.5; K -M ctrl 1 -m ctrl; sleep 1.5; shot gtk-s$T-04-today-after-replied
done
scale 1.25
WAIT=7 start_app SCRITTO_DARK=1 SCRITTO_OPEN=m1; shot gtk-s125-05-email-dark
start_app SCRITTO_DARK=1; shot gtk-s125-06-today-dark
start_app X=1; K -M ctrl 2 -m ctrl; sleep 1; K -k Down; sleep 0.7; K -k Return; sleep 3; shot gtk-s125-07-keyboard-open
K -k Escape; sleep 1.5; shot gtk-s125-08-keyboard-esc
start_app X=1; env WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 SCRITTO_PAGE=inbox $APP >/dev/null 2>&1 & sleep 5; shot gtk-s125-09-tiled-half
pkill -x scritto-gtk; sleep 1
echo "== memory at scale 1.25, default GL renderer (llvmpipe) =="
start_app X=1; sleep 3; echo "-- idle Today"; mem
K -M ctrl 2 -m ctrl; sleep 1; K -k Return; sleep 5; echo "-- after opening HTML email"; mem
echo "== same with GSK_RENDERER=cairo (no GL) =="
start_app GSK_RENDERER=cairo; sleep 3; echo "-- idle Today"; mem
K -M ctrl 2 -m ctrl; sleep 1; K -k Return; sleep 5; echo "-- after opening HTML email"; mem
pkill -x scritto-gtk
