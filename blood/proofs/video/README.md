# The demo videos

Films the real Linux app with made-up mail, and puts headings, close-ups and measured times on it. The people, addresses and
companies are invented, and every address ends in `.example`. These scripts make the
last, technical video of 35 seconds. The ones before it are in dd2d3ed (the first one) and 92394b8 (51 and 25 seconds).

| File | What it does |
|---|---|
| `mailbox.patch` | The made-up mailbox of Nora Lind, a designer: 20,000 emails. One is an HTML email with pictures and files. A change to `core/demo_mailbox.blood` that also turns on `HAS_DEMO_MAIL`, only for the build that fills the profile |
| `services.py` | Stands in for GitHub and Jira, so that the app imports, comments, merges and completes for real, with nobody's account |
| `fill.sh` | Fills a profile with that mailbox |
| `film.sh` | Films the app in a copy of the profile |
| `scroll.patch` | Makes a notch of the wheel one point instead of 24, so that the film scrolls as smoothly as a touchpad. The only change to the filmed app |
| `scenes.py` | What the pointer and the keys do, scene by scene. Change this for another story |
| `take.py` | Moves the pointer, presses the keys and films, on a clock that runs slower than real time |
| `measure.patch`, `times.py` | A build that prints how long each turn of its loop takes, and what is read from that: `times.json`, which `cut.py` shows |
| `startup.py` | How long the app takes from its start to its first frame, and its memory |
| `cut.py` | Headings, times, camera, pointer, title and end card |
| `stage.sh` | What `fill.sh` and `film.sh` share: the screen, the stand-ins and the app's clock |

```sh
apt-get install xdotool faketime dbus-x11 x11-xserver-utils && pip install python-xlib pillow numpy opencv-python-headless
git worktree add --detach /tmp/filler-tree HEAD && git -C /tmp/filler-tree apply "$PWD/proofs/video/mailbox.patch"
git worktree add --detach /tmp/film-tree HEAD && git -C /tmp/film-tree apply "$PWD/proofs/video/scroll.patch"
git worktree add --detach /tmp/measured-tree HEAD && git -C /tmp/measured-tree apply "$PWD/proofs/video/scroll.patch" "$PWD/proofs/video/measure.patch"
(cd /tmp/filler-tree/blood && blood pkg fetch && blood build scrittoapp.main -o /tmp/filler)
(cd /tmp/measured-tree/blood && blood pkg fetch && blood build scrittoapp.main --release -o /tmp/measured)
(cd /tmp/film-tree/blood && blood pkg fetch && blood build scrittoapp.main --release -o /tmp/scrittoapp)
proofs/video/fill.sh /tmp/filler /tmp/filled                                 # under 2 minutes
MEASURE=1 proofs/video/film.sh /tmp/filled /tmp/measured /tmp/times1 1       # 1 minute, films nothing. Three times, then:
python3 proofs/video/times.py /tmp/times1.txt /tmp/times2.txt /tmp/times3.txt
python3 proofs/video/startup.py /tmp/filled /tmp/measured
proofs/video/film.sh /tmp/filled /tmp/scrittoapp /tmp/take 1                 # rehearse: 1 minute, 8 frames a second
proofs/video/film.sh /tmp/filled /tmp/scrittoapp /tmp/take 12                # film: 10 minutes, 60 frames a second
python3 proofs/video/cut.py /tmp/take --stills /tmp/stills 5 20 40
python3 proofs/video/cut.py /tmp/take scritto.mp4                            # 3 minutes
```

- The film can't show speed, because its clock was slowed. The times on the screen come from the runs with `MEASURE=1`: full speed, no filming.
  They leave out drawing, which a computer without a GPU does on its processor, and the video says so.
- Clicks: the pointer glides, rests 0.6 seconds, then presses, so that people can follow. Lorenzo asked for that.
- The places that `scenes.py` presses are in points of a 1200 × 675 window. After a change to a page, rehearse and look at the frames first.
- A software Vulkan driver sometimes shows a frame before it has finished drawing it, with plain grey where nothing is drawn yet.
  `take.py` looks for that and takes the frame again, or repeats the one before when it stays so.
- The app crashes at its start (SIGILL) when that driver's cache comes from another processor: delete `~/.cache/mesa_shader_cache`.
- `cut.py` needs a take of 60 frames a second, not a rehearsal.
- Scritto only talks to servers with a certificate it can check. `stage.sh` makes one, and shows it to the app alone, in a mount of its own.
