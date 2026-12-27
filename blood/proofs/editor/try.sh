#!/bin/bash
# Types into the real editor window with real keys and the mouse, on a virtual screen, and checks the text it saves.
# Usage, from the blood folder: proofs/editor/try.sh APP OUTPUT_FOLDER [--dark]
# Needs Xvfb, xdotool, xclip, xprop, setxkbmap and ImageMagick.
app=$1; out=$2; shift 2
mkdir -p "$out"
screen=$((100 + RANDOM % 400))
export DISPLAY=:$screen
Xvfb $DISPLAY -screen 0 1300x1000x24 -noreset >/dev/null 2>&1 & server=$!
trap 'kill -9 $window_app $server 2>/dev/null' EXIT
sleep 1
setxkbmap us -variant intl
# Twice the pixels, as on a Mac.
xprop -root -f RESOURCE_MANAGER 8s -set RESOURCE_MANAGER $'Xft.dpi:\t192\n'
saved=$out/text.html
rm -f "$saved"
"$app" --save "$saved" "$@" >/dev/null 2>"$out/log.txt" & window_app=$!
sleep 1.5
window=$(xdotool search --name '^Editor$' | tail -1)
xdotool windowfocus "$window"
words() { xdotool type --delay 12 "$1"; }
keys() { xdotool key --delay 12 "$@"; }
click() { xdotool mousemove "$1" "$2" click "${3:-1}"; sleep .1; }
picture() { sleep .3; import -window "$window" "$out/$1.png"; }
failed=0
has() { sleep .15; if grep -qF -- "$2" "$saved"; then echo "ok    $1"; else echo "WRONG $1"; cat "$saved"; echo; failed=1; fi; }

click 300 300
words 'Hi Anna,'; keys Return
words 'on '; keys ctrl+b; words 'Friday'; keys ctrl+b; words ' we go to Genova.'; keys Return
has 'bold from the keyboard' '<p>on <b>Friday</b> we go to Genova.</p>'
keys ctrl+shift+8; words 'train tickets'; keys Return; words 'picnic'; keys Return Return
has 'a list, left with Enter' '<ul><li>train tickets</li><li>picnic</li></ul><p><br></p>'
keys ctrl+shift+l; words 'book the hotel'; keys Return; words 'tell pap'; keys dead_grave a; keys Return Return
has 'tasks, and an accent from two keys' '<input type="checkbox" disabled> tell papà</li>'
words 'Perch'; keys dead_acute e; words ' no'; keys question Return
printf 'pasted line one\npasted line two' | xclip -selection clipboard -i >/dev/null 2>&1
keys ctrl+v
has 'paste from another app' '<p>Perché no?</p><p>pasted line one</p><p>pasted line two</p>'
# The box of the first task: a third line of 21 points in, at two pixels a point.
click 66 238
has 'a click checks a task' '<input type="checkbox" checked disabled> book the hotel</li>'
picture written
cp "$saved" "$out/whole.html"
keys ctrl+z ctrl+z
has 'undo takes the check and the paste back' '<input type="checkbox" disabled> tell papà</li></ul><p>Perché no?</p><p><br></p>'
keys ctrl+shift+z ctrl+shift+z; sleep .2
if cmp -s "$saved" "$out/whole.html"; then echo 'ok    redo gives them back'; else echo 'WRONG redo'; failed=1; fi
# Double click on "Genova" and drag over two lines, then format, copy and paste inside of the app.
xdotool mousemove 350 113 click --repeat 2 --delay 60 1; sleep .1; keys ctrl+i
has 'a double click selects a word' 'we go to <i>Genova</i>.'
xdotool mousemove 48 113 mousedown 1 mousemove 100 130 mousemove 246 155 mouseup 1
picture selected
keys ctrl+c ctrl+End Return ctrl+v
has 'copy inside of the app keeps the formatting' '<p>pasted line two</p><p>on <b>Friday</b> we go to <i>Genova</i>.</p><ul><li>train tickets</li></ul>'
picture pasted
[ -s "$out/log.txt" ] && cat "$out/log.txt"
exit $failed
