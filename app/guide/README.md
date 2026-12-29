# The guide to the app

A page that shows the app's window with parts to click on. Each part opens a diagram of how it works, how it was built,
the tradeoffs and the code to read. It is an artifact, private to Lorenzo:
https://claude.ai/artifact/CSF9a81poKLLfL2Uq3Dw6f. Publish a new build to that one, from a folder that isn't under `/tmp`.

```sh
node app/guide/build.mjs /tmp/guide     # needs Node 18 or newer, and nothing else
```

This writes `index.html` and the pictures next to it, which are what is published. The code in the page is read from the
sources each time, so building again brings it up to date. The build stops when a function that the guide shows is gone, when
an arrow crosses a box, or when a text doesn't fit.

- `content/`: what the guide says. `screens.mjs` has the pictures and the places to click, `map.mjs` the tab "Under the window",
  and the other files the parts. A step's `a` names its arrows: `from>to`, with `:v` to leave a box up or down and `:z` to
  leave and enter at the sides.
- `diagrams.mjs`: draws the diagrams as SVG.
- `page.html`, `page.css`, `page.js`: the page around it. Its colours are those of the theme Paper.
- `pictures/`: each page of the app in light and dark.

## Take the pictures again

Build the app with `tools/build-demo.sh` and open it once on a new profile, which it fills with demo mail. Then take each page from a
copy of it, but the first start and the end of the trial with a build that has them (`LICENCE_PUBLIC_KEY`):

```sh
scrittoapp --profile COPY --key-file KEY [--dark] --wait 0.8 --click 100,150 --picture inbox.png
```

The clicks are in the window's points, 1280 by 860. Save them as `pictures/NAME-light.webp` and `NAME-dark.webp`, 2560 pixels
wide. The composer has a window of its own, so `composer_picture.py` puts it in front of the inbox. When something moved in a
page, change its place in `content/screens.mjs`.
