# The app's pages

`screens` holds the pages, `scrittoapp` the program, which joins them to `core`. `--demo` shows what the Go app's window held
when each picture in `reference/go-app/` was taken; without it the app opens a profile.

## How the pages and `core` are joined

A page draws `State` and changes it, and never touches the database. Between two frames `scrittoapp` does the rest:

- `State.heard` holds what the person did. `Desk.hear` in `scrittoapp/presses` saves it with `core`.
- What is typed in something open is saved after a pause of 0.6 seconds, or at once when it closes: `State.edited` says what is
  open, and `Desk.save_edits` saves what changed.
- After a change, by the person or the background loops, `Desk.read` in `reading.blood` reads the page again.
  `screens/window/showing.blood` puts it in the window and keeps what the person is typing, the find field and the selection.
- What takes long (signing in, services, remote pictures) is an `Errand`, done by one of four tasks. Its `Answer` comes back to
  `answers.blood`.

To add something: a message in `screens`, an arm in `scrittoapp/presses` and, when it takes long, an errand.

## Try it on a made-up mailbox

`desk_tests.blood` runs all of this against the fake servers. To look at it, give a profile that isn't the person's and a file
for its key, and take pictures after some steps:

```sh
scrittoapp --profile /tmp/profile --key-file /tmp/key --click 60,150 --picture /tmp/inbox.png
```

A new profile starts with the trial and has no mail. `tools/build-demo.sh OUT_FILE` builds the app with demo mail (`core/demo_mailbox.blood`),
which fills a new profile on its first start; `packaging/mac/build-local.sh OUT --demo` makes "Scritto Demo.app". Nothing of the demo mail is in the normal build, as Lorenzo asked. Without `--profile` the app uses the person's own folder ("Scritto" in Application Support, or `scritto` in `~/.config` on Linux). It never opens the Go app's.

## Compare with the Go app

In `blood/`:

```sh
blood build scrittoapp.main -o /tmp/scrittoapp
python3 scrittoapp/compare.py /tmp/scrittoapp /tmp/out [overview ...] [--sheets]
```

It draws each picture listed in `scrittoapp/pictures.txt`, light and dark, and prints how much differs. `--sheets`
saves the Go app (left) and ours (right) in one picture. Look at those too: a shifted row can be a small number.

## Check the keys

`python3 scrittoapp/check_keys.py /tmp/scrittoapp PROFILE` presses letters, Ctrl+Z and text in the window and looks in the database, as the Go app's
window tests do. It takes 8 seconds. Emails in their own windows: `proofs/desktop/composers.sh`.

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
The Go app doesn't say what an imported item is in its service, so add that again: `sourceKind`, `kind` and `serviceKind`, as in the files now.

## Types

A page gets what `core` hands out (`core.TodayScreen`, `core.TodoScreen`…).

## Pages

| Page | State |
|---|---|
| Overview | Matches in light and dark (proof 5): 0.7 to 2.4% of the pixels differ, all from the two causes above |
| Inbox, Later, bundles, spam, one account, saved archive | Match in light and dark: 0.4 to 4.6% differ. Ours has a third button, Sent, and calls accounts by the names the person gave them |
| New senders | Matches in light and dark: 0.4 to 1.5% differ |
| Notes | Matches in light and dark: 0.4 to 1.5% differ. The open note is written in with the text editor |
| Composer | Matches in light and dark: 0.5 to 1.3% differ. Ours shows the signature under the text, and a button that chooses it, once there is one. Each email has a window of its own; when it is closed unfinished, the sidebar offers it: "Keep writing" |
| Conversation | Matches in light and dark, but for the email itself (below). The reply box is written in with the text editor. "Link an issue" has two lines for each issue, so long titles no longer overlap |
| To-do | Matches in light and dark: 0.5 to 1.4% differ |
| GitHub, Jira and Linear items | Match in light and dark: 0.9 to 2.4% differ. The Go app has no pictures of choosing a Jira step, a saved copy or signing in again |
| Calendar | Matches in light and dark: 0.6 to 1.9% differ. Opening an event keeps the week where it was: the Go app jumps to midnight, so the pictures scroll there first |
| Settings, Connections, Claude Code and Codex, rules, blocked senders, adding an account | Match in light and dark: 0.4 to 2.3% differ, but for the settings themselves (3 to 8%): ours have a card with the signatures, and an account opens in its place with its name and addresses, which the Go app has on a page of their own. No Go picture shows a sign-in in the browser with GitHub's code (`browser_sign_in.blood`), so it follows the Go code: see it with `--demo demo/11-settings/connections-signing-in.json` |
| First start, licence | Match in light and dark, but for the start of the trial. Lorenzo chose that ours opens at once: the trial starts by itself, a button with the days left opens the licence page, and only the end of the trial blocks the window. The Go app first asks to start the trial, so its pictures `licence-first-start` and `licence-wrong-key` aren't compared. Ours has no "Try with demo mail" either |
| Command palette | Matches in light and dark: 1.7 to 2.8% differ. In an open conversation it lists what can be done with it first; the Go app's picture was taken before those rows came |
| Themes | Overview, inbox and a conversation match in the four of the Go app that are here too, Paper, Sage, Harbour and Lilac: 1.7 to 3.0% differ. Night and Clay are gone: `chosen_look` in `core/storage/settings.blood` gives Paper to who had them. Blood, Git and Cutout are only here |
| Window sizes | Match at 1680 and 900 points: 0.6 to 3.7% differ. Under 720 points ours is better on purpose: the Go app cuts its bars off there, ours shows the sidebar and the bars as icons (`is_narrow`) |

The Blood theme looks like blood-lang.org, on paper or on black, and only there `Palette.is_blood` is true. `blood_print.blood` has what they
are printed with: stamps with worn edges, hand-drawn lines, hatching, and pictures in dots (the ground, the balls that tick
off, the drop). `Palette.corner` and `Palette.caps` make corners square and titles capital, and `tab` takes the place of
grey choices. `Look.load_fonts` puts OpenMono and Anton in the window instead of Geist and Newsreader: `fonts/make_fonts.py`
gives them the same heights, so no layout changes. `blood_ink.blood` has the ring where the person presses and the drops
that fly off when something is done. They rest within a second, and the window is then not drawn again.
`--theme blood --dark` shows it on black. Until 28 December 2026 it was two themes, which `chosen_look` in `core/storage/settings.blood` still reads.

The Git theme looks like a terminal in orange. It follows `design/theme-git/11-git-f2-*.png`, and `13-git-a2b-*.png` for the
accounts in the sidebar; only there `Palette.is_git` is true. On Overview the day is a graph (`git_graph.blood`): what is for now
hangs on the main line, and what has a later date, what has none (dashed) and what isn't read yet (full rounds) each have a branch
of their own. The branches are measured, not laid out, so rows and labels there have fixed heights (`GRAPH_ROW`, `GRAPH_LABEL`).
`git_frames.blood` has the frames with their title in the top line (`framed`, used by `panel` and `labelled_card`), the menu's columns, the accounts as a tree and the
status line at the bottom. Its letters are IBM Plex Sans and Mono. Our copies are changed, and the licence keeps the name "Plex"
for the originals, so they are called Git Sans and Git Mono.

In every theme, E on Overview archives the email under the pointer, as it does in the inbox. Up next shows one or two new senders,
but only one row with their number when there are more. The Go app shows three and then a row for the rest.

The Cutout theme follows `design/theme-cutout/2-cutout-*.png`, and only there `Palette.is_cutout` is true. `paper_cuts.blood` has what
it is made of. `cut_edge` lays paper past a side of the open box in steps too small to see, and sheets, buttons, ribbons and the
arrow in the sidebar are made with it. Avatars, reminders and holes are shapes of curves (`cut_shape`), and the plants are SVG
pictures made when the theme first shows. Its main color is too light for text: use `Palette.strong` there. Its letters
are Figtree and Bricolage Grotesque.

Both size their marks to a box with `PaintRect.share`, which we added to `ui`.

"Match system" asks the computer in each turn of the window (`State.follow_computer`), on a Mac only: `is_dark` in `ui/desktop` has
no answer on Linux yet, where it stays light. What is open and being written takes the new colors and stays open.

The window's keys are in `shortcuts.blood`, and the back arrow in `places.blood`: it shows after something linked was
opened, and goes back to where that was. No Go picture shows it, so its look comes from the Go code.

Buttons without words have a hint, like the Go app's (`hint.blood`): `button` gives it by itself, and `named` gives it
to anything else. See one with `--rest X,Y`, which works like `--hover` but without the wait.

## Pictures and files in GitHub and Jira items

Only the Blood app shows them (`core/connections/item_attachments.blood`):

- **Jira** lists an issue's files. They show under the description, and a press saves one in Downloads and opens it. Texts only
  name their pictures, so they are matched by file name; one whose name was changed in the text only shows in the list.
- **GitHub** has no list. Its HTML of a text (`body_html`) gives each picture an address that works for a few minutes and
  needs no token. Files and videos are found there too, and open in the browser: GitHub doesn't give them to apps.
- The text shows first, and the pictures come in with an errand (`LoadItemPictures`). They aren't kept with the saved copy.

Tried only with made-up servers.

## Logos of the services

GitHub, Jira, Linear and Todoist items show their service's logo, where the Go app has a letter (`service_marks.blood`). Before the words about a GitHub
item is the sign of a pull request or an issue; a requested review is a pull request. The logos' rules: `design/service-icons/README.md`.

## Emails in the Go app's pictures

The tester that took the Go app's pictures can't show the web view emails are in. It shows their words without line
breaks, tables or colors, and an empty line under them. Compare the email itself with `EMAIL-RENDERER.md` instead, and
only look at what is around it here. A passage something was made from has a line of color under it, as in the web view.
