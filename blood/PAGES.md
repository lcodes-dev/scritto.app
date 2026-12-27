# The app's pages

`screens` holds the pages, `scrittoapp` the program. The pages show demo data for now: what the Go app's window held
when each picture in `reference/go-app/` was taken.

## Compare with the Go app

In `blood/`:

```sh
blood build scrittoapp.main -o /tmp/scrittoapp
python3 scrittoapp/compare.py /tmp/scrittoapp /tmp/out [overview ...] [--sheets]
```

It draws each picture listed in `scrittoapp/pictures.txt`, light and dark, and prints how much differs. `--sheets`
saves the Go app (left) and ours (right) in one picture. Look at those too: a shifted row can be a small number.

## What always differs

- **Text is up to 1% wider or narrower.** On Linux the Go app rounds every letter's width. Blood uses the font's own widths, which is right.
- **Edges of text and icons are a little lighter or darker,** because Blood mixes colors in linear light.

For the same reason, a see-through color comes out stronger than in the Go app. Mix it first with `tint` in `kit.blood`.

## Take the demo data again

`go/screens/blood_demo_test.go` writes it while the Go app's reference pictures are taken. In `go/screens`:

```sh
SCRITTO_REFERENCE=/tmp/reference SCRITTO_BLOOD_DEMO=/tmp/demo SCRITTO_BLOOD_NOW=2026-12-23T12:01:00Z \
  go test -run TestTakeReferenceScreenshots .
```

Then copy `/tmp/demo` to `blood/demo`.

## Pages

| Page | State |
|---|---|
| Overview | Matches in light and dark (proof 5): 0.7 to 2.4% of the pixels differ, all from the two causes above |
| Inbox, Later, bundles, spam, one account, saved archive | Match in light and dark: 0.4 to 3.7% differ. Missing: senders' logos in avatars, hints on buttons without words |
| New senders | Matches in light and dark: 0.4 to 1.5% differ |
| Notes | Matches in light and dark: 0.4 to 1.5% differ. The open note is written in with the text editor |
| Composer | Matches in light and dark: 0.5 to 1.3% differ |
