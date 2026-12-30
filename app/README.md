# The Scritto app

Scritto for Mac and Linux, in [Blood](https://blood-lang.org). It keeps the person's mail, calendars, to-dos and notes on
their own computer. It started as a port of a Go app, which is on the `go` branch.

- [PAGES.md](PAGES.md): how the pages and the data are joined, how to look at a page, the themes.
- [EMAIL-RENDERER.md](EMAIL-RENDERER.md): how emails are drawn.
- [guide/README.md](guide/README.md): a clickable guide to each part, with diagrams and tradeoffs.
- [packaging/README.md](packaging/README.md): the downloads, how the app updates itself, and how to make a release.
- [ui/README.md](ui/README.md): our copy of Blood's `ui`, and what we changed.
- [proofs/desktop/README.md](proofs/desktop/README.md): dialogs, notifications, passwords, the clipboard and dropped files.

## The packages

| Package | What it is |
|---|---|
| `scrittoapp`, `scrittomcp` | The two programs: the app, and the bridge that Claude Code and Codex start. The Mac app has a third, in Swift, for Apple Intelligence: `packaging/mac/apple-draft.swift` |
| `scrittorelease` | Signs the list of releases, for updates. Not in the app |
| `screens` | The pages |
| `core` | Everything behind the window: database, mail, calendars, to-dos, notes, connections, licence, MCP server |
| `emailpage`, `emailview` | Reads, cleans and lays out an email; shows it in the window |
| `richtext`, `richtextview` | The text editor; its drawing and input |
| `imap`, `smtp`, `caldav`, `mailmessage` | The protocols, and reading and writing messages |
| `connection`, `web`, `openssl` | Sockets and TLS for mail; HTTPS; the layer over OpenSSL |
| `unigram`, `onnx` | Split text into tokens and run the model that sorts mail into bundles |
| `native` | SQLite and `iconv` |
| `ui` | Our copy of Blood's window library |
| `answers`, `fakeservers`, `demo`, `proofs` | Only for tests: answers of the Go app, made-up servers, example data for each page, programs that try a part with real keys or servers |

## Choices

- **OpenSSL 3.5** is compiled into the app and used for every connection, the password file and the licence check. Blood's own
  TLS is unaudited and accepts bad certificates. OpenSSL 3.5 gets fixes until April 2030, and each security fix needs a new
  Scritto.
  - `tools/build-openssl.sh` builds it from source with a checked SHA-256, for the computer it runs on.
  - The computer's own list says whom to trust, and on the Mac also whom to refuse. TLS 1.2 works only with forward secrecy.
  - A mail server on the same computer, such as Proton Mail Bridge, is reached without TLS. `scritto-mcp` only talks to the
    Scritto on the same computer, over plain HTTP.
- **SQLite is the C library,** because Blood's own SQLite lacks things our schema uses. The first 36 migrations are those of the
  Go app.
- **Emails are drawn by our own renderer,** on the Mac too.
- **The bundle model isn't in the repository.** The app downloads it. `tools/make_bundle_model.py` makes a small one with random
  weights for the tests.
- **Apple Silicon and macOS 15 or newer,** and Linux with x86-64.
- **The app's id is `app.scritto.mail`,** and its data is in "Scritto" in Application Support, or `scritto` in `~/.config` on Linux.

## Different from the Go app on purpose

- The trial starts by itself on the first start, and the licence server is only asked in the background, when the app opens, whether this computer had
  one before (`core/licence.blood`).
- Only the ready-made app has a trial and a licence. It asks the licence server once, each time it opens, what is new about a bought licence: a
  refund turns it off, and another year or Lifetime comes in. Without an answer the licence keeps working.
- After a crash the ready-made app shows a report at its next start, and sends it only if the person says so (`core/crash_reports.blood`). It has
  the version, the system, the error and the names of the functions, and nothing else that was written about errors. Mail and
  the rest start after the answer, so that a crash on each start can still be reported. A copy built from the source
  writes its errors to the terminal and sends nothing.
- The ready-made app updates itself: once a day it looks on GitHub, for as long as the licence includes updates.
- New mail counts as new for 14 days in seconds. Recipients may also be separated by ";".
- Remote pictures and the one-click unsubscribe ask as a browser does, and only on the public internet.
- An iCloud password is taken however it was pasted.
- iCalendar and XML can't nest without end, and huge durations and endless repeat rules stop.
- An abbreviated time zone other than UTC and GMT counts as UTC. Parts inside parts of a message stop at 100.

## Care with Blood

It is early: it promises no compatibility before 1.0, and some compiler bugs give wrong results without an error.

- Don't use a value and change it in the same call: `f(v, g(mut v))` can pass `f` the changed `v`
  ([#917](https://github.com/anomalyco/blood/issues/917)).
- No `if` or `match` as a `mut` argument: it changes a copy ([#1982](https://github.com/anomalyco/blood/issues/1982)).
- A buffer given to C has to stay in use until C is done ([#717](https://github.com/anomalyco/blood/issues/717)).
- Its version is pinned in `../mise.toml`, `workspace.blood` and `tools/setup-linux.sh`. Upgrade in a commit of its own, with all
  tests run.

## Not tried yet

- Signing in to Google, Microsoft, Todoist, GitHub, Linear and iCloud was only tried on test servers when it was written.
- On the Mac: the download of the bundle model by the app itself and its speed, that brand logos arrive, and what
  [the desktop's README](proofs/desktop/README.md#on-a-mac) and [the editor's](proofs/editor/README.md) list.
- Linux has no screen reader support and no input methods on Wayland.

What is left before the launch, and ideas: [improvements.md](../improvements.md).
