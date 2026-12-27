# The demo video

Films the real Linux app with made-up mail and puts captions and close-ups on it. The people, addresses and companies are
invented, and every address ends in `.example`.

| File | What it does |
|---|---|
| `mailbox.patch` | The made-up mailbox of Nora Lind, a designer. A change to `core/demo_mailbox.blood`, only for the build that fills the profile |
| `film.sh` | Fills a profile with that mailbox, then films the unchanged app in it |
| `scenes.py` | What the pointer and the keys do, scene by scene. Change this for another story |
| `take.py` | Moves the pointer, presses the keys and films, on a clock that runs slower than real time |
| `cut.py` | Captions, camera, pointer, title and end card |

```sh
apt-get install xdotool faketime dbus-x11 x11-xserver-utils && pip install python-xlib pillow numpy opencv-python-headless
git worktree add --detach /tmp/film HEAD && git -C /tmp/film apply "$PWD/proofs/video/mailbox.patch"
(cd /tmp/film/blood && blood pkg fetch && blood build scrittoapp.main -o /tmp/filler)
blood build scrittoapp.main -o /tmp/scrittoapp
proofs/video/film.sh /tmp/filler /tmp/scrittoapp /tmp/take 1      # rehearse: 1 minute, 8 frames a second
proofs/video/film.sh /tmp/filler /tmp/scrittoapp /tmp/take 8      # film: 9 minutes, 60 frames a second
python3 proofs/video/cut.py /tmp/take --stills /tmp/stills 5 20 40
python3 proofs/video/cut.py /tmp/take scritto.mp4                 # 4 minutes
```

- The places that `scenes.py` presses are in points of a 1200 × 675 window. After a change to a page, rehearse and look at the frames first.
- A software Vulkan driver sometimes shows a frame before it has finished drawing it, with plain grey where nothing is drawn yet.
  `take.py` looks for that and takes the frame again.
- `cut.py` needs a take of 60 frames a second, not a rehearsal.
- GitHub, Linear and Todoist are the real names of the services Scritto connects to. The work items in them are made up.
