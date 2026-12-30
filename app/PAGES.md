# The app's pages

`screens` holds the pages, `scrittoapp` the program, which joins them to `core`. `--demo` shows a page with the example data of a
file in `demo/`; without it the app opens a profile.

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

A new profile has no mail. `tools/build-demo.sh OUT_FILE` builds the app with demo mail (`core/demo_mailbox.blood`),
which fills a new profile on its first start; `packaging/mac/build-local.sh OUT --demo` makes "Scritto Demo.app". Nothing of the demo mail is in the normal build, as Lorenzo asked. Without `--profile` the app uses the person's own folder ("Scritto" in Application Support, or `scritto` in `~/.config` on Linux).

## Look at every page, and compare with before a change

In `app/`:

```sh
blood build scrittoapp.main -o /tmp/scrittoapp
python3 scrittoapp/pictures.py /tmp/scrittoapp /tmp/before                  # before the change; add a word for only some pages
python3 scrittoapp/pictures.py /tmp/scrittoapp /tmp/after --with /tmp/before   # after it, with a new build
```

It draws each picture listed in `scrittoapp/pictures.txt`, light and dark. With `--with` it names those that differ, and saves the
earlier one (left) and the new one (right) in one picture. An unchanged page gives exactly the same picture.

## Check the keys

`python3 scrittoapp/check_keys.py /tmp/scrittoapp PROFILE` presses letters, Ctrl+Z and text in the window and looks in the database.
Keys of a dialog or a menu have to be declared inside it or its `window_cover`: `ui` leaves out those of what lies behind.
It takes 8 seconds. Emails in their own windows: `proofs/desktop/composers.sh`.

## Colors and text

- Blood mixes colors in linear light, so a see-through color comes out stronger than its numbers say. Mix it first with `tint` in
  `kit.blood`.
- A page gets what `core` hands out (`core.TodayScreen`, `core.TodoScreen`…).
- Under 720 points the sidebar and the bars show as icons (`is_narrow`).
- `--demo demo/11-settings/connections-signing-in.json` shows a sign-in in the browser with GitHub's code.

## Themes

Paper, Sage, Harbour and Lilac are the older palettes. Blood, Git and Cutout are newer, with letters and shapes of their own. `chosen_look` in
`core/storage/settings.blood` gives Paper to people who had Night or Clay, which are gone.

The Blood theme looks like blood-lang.org, on paper or on black, and only there `Palette.is_blood` is true. `blood_print.blood` has what they
are printed with: stamps with worn edges, hand-drawn lines, hatching, and pictures in dots (the ground, the balls that tick
off, the drop). `Palette.corner` and `Palette.caps` make corners square and titles capital, and `tab` takes the place of
grey choices. `Look.load_fonts` puts OpenMono and Anton in the window instead of Geist and Newsreader: `fonts/make_fonts.py`
gives them the same heights, so no layout changes. `blood_ink.blood` has the ring where the person presses and the drops
that fly off when something is done. They rest within a second, and the window is then not drawn again.
`--theme blood --dark` shows it on black. Until 28 December 2026 it was two themes, which `chosen_look` in `core/storage/settings.blood` still reads.

The Git theme looks like a terminal in orange, and only there `Palette.is_git` is true. On Overview the day is a graph (`git_graph.blood`): what is for now
hangs on the main line, and what has a later date, what has none (dashed) and what isn't read yet (full rounds) each have a branch
of their own. The branches are measured, not laid out, so rows and labels there have fixed heights (`GRAPH_ROW`, `GRAPH_LABEL`).
`git_frames.blood` has the frames with their title in the top line (`framed`, used by `panel` and `labelled_card`), the menu's columns, the accounts as a tree and the
status line at the bottom. Its letters are IBM Plex Sans and Mono. Our copies are changed, and the licence keeps the name "Plex"
for the originals, so they are called Git Sans and Git Mono.

In every theme, E on Overview archives the email under the pointer, as it does in the inbox. Up next shows one or two new senders,
but only one row with their number when there are more.

The Cutout theme looks like cut paper, and only there `Palette.is_cutout` is true. `paper_cuts.blood` has what
it is made of. `cut_edge` lays paper past a side of the open box in steps too small to see, and sheets, buttons, ribbons and the
arrow in the sidebar are made with it. Avatars, reminders and holes are shapes of curves (`cut_shape`), and the plants are SVG
pictures made when the theme first shows. Its main color is too light for text: use `Palette.strong` there. Its letters
are Figtree and Bricolage Grotesque.

Both size their marks to a box with `PaintRect.share`, which we added to `ui`.

"Match system" asks the computer in each turn of the window (`State.follow_computer`), on a Mac only: `is_dark` in `ui/desktop` has
no answer on Linux yet, where it stays light. What is open and being written takes the new colors and stays open.

The window's keys are in `shortcuts.blood`, and the back arrow in `places.blood`: it shows after something linked was
opened, and goes back to where that was.

Buttons without words have a hint (`hint.blood`): `button` gives it by itself, and `named` gives it
to anything else. See one with `--rest X,Y`, which works like `--hover` but without the wait.

## People offered in To, Cc and Bcc

`core/mail/writing/known_people.blood` finds them in the mail on this computer, once for each composer that opens; nothing is asked
elsewhere. First come those the person writes to, the most and most recently, then who writes to the person. Newsletters, notifications, spam,
no-reply addresses and blocked senders stay out. Enter, Tab or a click takes one, Up and Down go through them, Escape closes them.

## Headers and source of an email

The code button under each email opens them, and so does More for the newest one. `core/mail/reading/email_source.blood` reads them from the
saved file. Sender checks come only from headers that the person's own provider wrote (`trusted_results`), since a sender can add others.
Of a long email only the start shows; "Save as file" saves all of it as `.eml`. The texts are drawn by the email renderer, opened with
`Email.open_code`, which makes no links and folds no quotes.

## Pictures and files in GitHub and Jira items

`core/connections/item_attachments.blood` finds them:

- **Jira** lists an issue's files. They show under the description, and a press saves one in Downloads and opens it. Texts only
  name their pictures, so they are matched by file name; one whose name was changed in the text only shows in the list.
- **GitHub** has no list. Its HTML of a text (`body_html`) gives each picture an address that works for a few minutes and
  needs no token. Files and videos are found there too, and open in the browser: GitHub doesn't give them to apps.
- The text shows first, and the pictures come in with an errand (`LoadItemPictures`). They aren't kept with the saved copy.

Tried only with made-up servers.

## Logos of the services

GitHub, Jira, Linear and Todoist items show their service's logo (`service_marks.blood`). Before the words about a GitHub
item is the sign of a pull request or an issue; a requested review is a pull request. The logos' rules: `THIRD-PARTY-NOTICES.md`.
