# Porting Scritto to Blood: preliminary plan

Written 23 December 2026, against Scritto at `2fec050`, Blood 0.0.19 and Blood's `dev` branch of the
same day. What it says about Blood comes from reading its site, docs, source and issue tracker, except
that a small test window has been built and run on Linux (see "Working from the cloud").

Updated 27 December 2026: our own email renderer is settled, and what can run in parallel. Since 28 December
connections use OpenSSL, by Lorenzo's decision, instead of Blood's own encryption.

## Summary

**Blood can't replace the Go app today, but a port is worth trying in stages.** Most of `go/core` can
be ported. The window is the hard part, because Blood's UI library lacks things Scritto uses on every
screen. So the plan starts with five small proofs, and the port continues only if they pass. One is done and
passed: showing emails with our own renderer.

- **Keep shipping the Go app.** Blood calls itself "early pre-alpha", promises no compatibility before
  1.0. Scritto holds people's mail and mail passwords.
- **Connections use OpenSSL,** which is compiled into the app, and so do the password file and the licence check.
- **SQLite stays the C library.** The HTML parser is ported from the Go package Scritto uses.
- **No gap still decides the port.** Showing HTML email is solved by our own renderer, the rich text editor by our own
  `richtext`, and desktop integration on Linux in our copy of `ui`. The last two still have to be tried on a Mac.
- **Most work can happen in a Linux cloud session.** The Mac parts are listed below.
- **The website and licence server (`server/`) stay in Go.** They handle payments and sign-in, and
  porting them gives users nothing.

## Where Blood stands

Confirmed:

- The public repository dates from 12 December 2026. The first release was 0.0.19, on 22 December,
  and 0.0.24 came out four days later. The port uses 0.0.26, of 28 December.
- 207 open issues are labelled as compiler bugs, and 82 open issues concern the UI.
- Its security page says the ownership checker "still accepts some unsafe programs".
- Some open bugs give wrong results without an error:
  - `f(v, g(mut v))` can pass `f` the changed `v`
    ([#917](https://github.com/anomalyco/blood/issues/917)).
  - `f(mut if c { a } else { b })` changes a copy
    ([#1982](https://github.com/anomalyco/blood/issues/1982)).
  - A buffer can be freed while C still uses it
    ([#717](https://github.com/anomalyco/blood/issues/717)).
- Blood takes bug reports but no outside pull requests, so our fixes to its packages would live in
  our own copy.
- Release builds exist for macOS 15+ on Apple Silicon, Linux x86-64 and Linux arm64. Intel Macs are
  cross-compile only and not tested in Blood's CI. The Go build has an Intel option, and the download
  pages say macOS 14 is the oldest supported.

## What has to be ported

Lines of Go, without tests:

| Part | Lines | Kind of work |
|---|---:|---|
| `go/core` | 21,687 | Mostly translation |
| `go/screens` | 12,899 | Rewrite: MyGo uses signals, Blood uses one `draw` and one `on` function |
| `go/mailmessage` | 1,044 | Translation, plus text encodings |
| `go/core/onnx` | 1,028 | Translation, then speed work |
| `go/imap` | 813 | Translation |
| `go/core/unigram` | 278 | Translation |
| `go/cmd` | 209 | Rewrite |

There are also 7,133 lines of tests with 217 test functions, including fake mail, JMAP, calendar and
work-service servers, and 36 database migrations.

## What Scritto needs and what Blood has

### Usable as it is

These exist in Blood; we still have to test them with Scritto's data.

| Need | In Blood |
|---|---|
| JSON, base64, URLs, SHA-256, dates | `std` |
| Time zones | `time` |
| Regular expressions | `regex`, including the lazy quantifiers Scritto uses |
| PNG, JPEG, GIF, WebP, SVG | `image`, `svg` |
| XML for CalDAV | `xml`, which is a scanner, so we build the tree |
| Local HTTP server for MCP and sign-in | `http` |
| HTTP | `http`, over our own TLS; see below |
| SHA-256 | `std.crypto` |
| Starting Claude Code and Codex | `std.sys` processes |
| Background work and cancelling | `std.tasks`, with `ui.inbox` to reach the window |
| Several windows, menus, dialogs, popovers | `ui.app`, `ui.kit` |
| Mac Keychain, notifications, file dialogs | `ui.desktop` |

**TLS.** Blood's own is unaudited and its tests list 21 bad certificate chains it accepts, so Scritto uses OpenSSL 3.5, which gets
fixes until April 2030. Every OpenSSL security fix needs a new Scritto.

- `tools/build-openssl.sh` builds it from its source, with a checked SHA-256, into `openssl/built`, for the computer it runs on.
  `openssl` is our small layer in C and Blood, `connection` uses it for mail and calendars, and `web` for everything over
  HTTPS: it gives Blood's `http` another TLS. Blood has an OpenSSL package on its `dev` branch, but only for Linux and TLS 1.3.
- OpenSSL checks the certificates. The computer's own list says whom to trust, and on the Mac also whom to refuse.
- TLS 1.2 works as well as 1.3, but only with forward secrecy. On 26 December about 30 mail providers were tried: all accept
  1.3 except Mail.ru, Rackspace Email and sending through OVH (`ssl0.ovh.net`, port 465), which stop at 1.2. Those
  three answer now too.
- A mail server on the same computer, such as Proton Mail Bridge, is reached without TLS.
- `scritto-mcp` only talks to the Scritto on the same computer, over plain HTTP, so it has no OpenSSL.
- `proofs/mail/run.sh` tries it with good and bad servers. On 28 December this and the build passed on Linux and the Mac, where real
  providers answered and the bad certificates of badssl.com were refused, by the Keychain's list. Still to try: signing in and syncing.
- **The password file and licence check** use OpenSSL's AES-256-GCM and Ed25519. The formats are those of Blood's `std.crypto`, which the
  first versions used: on 28 December a version from before and one from after read each other's password files. Only SHA-256, for the
  computer's name, the browser sign-in and the downloaded model, still comes from `std.crypto`.

### Exists, but use something else

| Need | Problem in Blood | Plan |
|---|---|---|
| SQLite | See below | SQLite's own C source, compiled into the app |

**SQLite.** `bsqlite` is a new implementation of SQLite. Its README rules out things Scritto's schema
relies on, such as general correlated subqueries (used in our views and triggers) and the kind of
full-text table we search with. `dev` has since added that table type, according to
[#2080](https://github.com/anomalyco/blood/issues/2080). It also has a fresh bug that can lose
committed data when two processes create a database at once
([#2114](https://github.com/anomalyco/blood/issues/2114)). With SQLite's C source, our 36 migrations
and all queries stay as they are.

### Missing

| Need | State in Blood | Plan |
|---|---|---|
| **HTML email** | No web view | Our own renderer, `blood/emailpage`: settled and working on Linux. Whether the Mac uses it or `WKWebView` is Lorenzo's choice. See "Showing emails" |
| **Rich text editing** (composer, notes, quick reply) | The editor uses one font for the whole text. There is layout for mixed styles, but no editing on top | Build our own editor. Proof 4 |
| HTML parsing and cleaning | No parser | Done: Go's parser and our allowlist are ported in `blood/emailpage` |
| Emoji, and letters of other scripts on Linux | `ui` looked for a missing letter in one other font only | Done in our copy of `ui` (`ui/linux/fallback_linux.c`): any font of the system, with colours and joined emoji. Text written from the right has its words in order, but a line of mixed directions isn't reordered |
| Old text encodings | Only Windows-1252 | `iconv`, present on Mac and Linux |
| IMAP, SMTP, email parsing | None | Port ours; replace Go's `net/smtp` |
| Dropping files on a window | Reserved, not built ([#166](https://github.com/anomalyco/blood/issues/166)) | Done in our copy of `ui` on Linux; written for the Mac, not tried |
| Right click | Not delivered ([#168](https://github.com/anomalyco/blood/issues/168)) | Scritto has one such menu, and Settings has the same choices, so leave it out at first |
| Geist and Newsreader fonts | Ours are variable fonts, whose weights Blood can't set ([#330](https://github.com/anomalyco/blood/issues/330)) | Cut one file per weight |
| Selecting text in labels | No ([#477](https://github.com/anomalyco/blood/issues/477)) | Accept at first |
| `mailto:` links from other apps | I found no support | Done on Linux; written for the Mac, not tried |
| Linux dialogs, notifications, password storage | Every call answers "unsupported" ([#171](https://github.com/anomalyco/blood/issues/171)) | Done in our copy of `ui.desktop`: see `blood/proofs/desktop/README.md` |
| Linux screen readers, and input methods on Wayland | No | Accept, and say so in the release notes |

## Showing emails

### How the Go app does it

Scritto doesn't draw emails itself. The system's browser engine does: `WKWebView` on the Mac and WebKitGTK
on Linux.

| Step | Where | Whose code |
|---|---|---|
| Parse the email's HTML | `golang.org/x/net/html` | Go package, BSD licence |
| Remove scripts and anything not allowed | `go/core/html_mail.go` | Scritto |
| Fetch remote images when asked, and put them in the page | `go/core/remote_images.go` | Scritto |
| Fold quoted text, mark searched words, add the page's styles | `go/screens/email_quotes.go`, `email_body.go` | Scritto |
| Put a web view in the window | MyGo, `Window.NewWebView` | Go package, MIT licence |
| Lay out and draw the page | WebKit | Part of macOS; a system library on Linux |
| App colours, height, links and selected text | JavaScript in `email_body.go`, `email_selection.go` | Scritto |

The page blocks scripts and all remote loading. It is as tall as the email, and the conversation around it
scrolls. Without a web view, the Go app falls back to simply formatted text.

### What can be ported

This was the question before our own renderer was chosen. The parser and most of Scritto's own part are now in
`blood/emailpage`.

- **Scritto's own part: all of it.** It is about 1,100 lines of Go. With WebKit, the page, its styles and its
  JavaScript stay the same.
- **The parser: yes.** `x/net/html` is about 5,100 lines of plain Go, besides its name tables, and has the
  public html5lib tests. A port keeps the cleaning the same as in Go, and keeps untrusted email away from C
  code before it is cleaned.
- **WebKit: no, and on the Mac there is no need.** Blood calls the same engine that MyGo calls.
- **MyGo's web view code: as a guide.** It is tied to MyGo's own window, so we write a smaller version for
  what emails need.

### On the Mac, if we use WebKit

Blood's window already leaves room for native views, draws menus above them and passes them the mouse. What is
missing is a call that gives us the window
([#159](https://github.com/anomalyco/blood/issues/159)). We add it to our copy of `ui`, then place a
`WKWebView` there from Objective-C.

### On Linux

MyGo's window is a GTK window, so WebKitGTK fits inside it. Blood draws its own window without GTK, so the
web view can't go in. A helper program that sends pictures of the email was turned down.

**Settled: a lean renderer of our own, written in Blood.** Lorenzo chose it on 26 December and approved the first
version the same day. It passes all its conditions. Crypt, an email app by
Blood's makers, is the example to learn from. It has no licence, so its code can't be used.
[EMAIL-RENDERER.md](EMAIL-RENDERER.md) has the design, the results and what isn't known yet.

Also looked at, and not chosen: [Blood Browser](https://github.com/context-dot-dev/blood-browser) and
[blood-web](https://github.com/adonm/blood-web), whole browser engines with free licences, and a GTK web view inside
Blood's present window, which GTK 4 [doesn't allow](https://discourse.gnome.org/t/replacement-for-gtksocket/6268).

The backup, a GTK window with WebKitGTK in it, isn't needed any more.

### Which one on the Mac

Lorenzo's choice, still open. I recommend our own renderer there too: one piece of code for both systems, no native
web view and no change to `ui` for it, and cloud sessions can test it. `WKWebView` would match the Go app exactly, but
it has to be built and tested on a Mac. Proof 2 [passes](EMAIL-RENDERER.md): 99.6% of lines break as in the Mac's WebKit.

## Working from the cloud

A Linux cloud session can do all of `core`, and can draw pages to PNG without a screen by using a
software graphics driver.

`blood/tools/setup-linux.sh` prepares a session: it installs Blood 0.0.26, Clang 19, `wgpu-native` and a
software graphics driver, then checks them with the small app in `blood/tools/smoke/`. `CLAUDE.md` says
how a new session starts.

**`ui` builds on Linux as a fetched dependency since 0.0.24.** Before that it had to be a member of our own workspace
([#229](https://github.com/anomalyco/blood/issues/229)), as `blood/tools/smoke/` still has it. `blood/emailviewer/`
used the fetched one. Now all packages use our copy in `blood/ui`, whose `README.md` says what we changed and how to
move it to a newer Blood.

**These need a Mac:**

- Compiling and trying the Mac window, emails on the Mac, Keychain, notifications, Dock icon and `mailto:`.
- Comparing text and layout with the Go app on a Mac, since fonts are drawn differently on Linux.
- Building, signing and notarizing `Scritto.app`.

GitHub Actions is blocked on billing, so there is no Mac build in CI either. Mac steps are therefore
grouped at the end of a phase, so that one session on the Mac covers them.

## Phases

### Phase 0: five proofs

Each is a small throwaway program under `blood/proofs/`, with a short note of what happened.

| # | Proof | Passes when | Where |
|---|---|---|---|
| 1 | SQLite, and TLS (Blood's then, OpenSSL's since 28 December) | All 36 migrations and a search run; an IMAP greeting arrives over TLS, directly and after STARTTLS; a bad certificate and a server with only an old TLS are refused with a clear error | Cloud |
| 2 | Emails on the Mac | Our renderer shows the samples in a window on the Mac, and they look right beside the Go app's page in WebKit, which also settles the comparison missing from proof 3. If not, `WKWebView` in Blood's window | **Mac** |
| 3 | HTML email on Linux: first version of our own renderer | What [EMAIL-RENDERER.md](EMAIL-RENDERER.md) lists under "It passes when" | Cloud |
| 4 | Rich text editor | Bold, a list, a checkbox, undo, paste and an accented letter work in one text. **Cloud half passed** (`proofs/editor/README.md`) | Cloud, then **Mac** |
| 5 | One real page | Overview, with demo data, matches `reference/go-app/02-overview/overview` in light and dark | Cloud |

Proof 3 is done and [passes](EMAIL-RENDERER.md#results-of-the-first-version), and so is proof 1, which
[passes](proofs/mail/README.md) against test servers; Gmail, Outlook and iCloud answer from a Mac too. Proof 5 [passes](PAGES.md#pages), and so does
proof 2. Of proof 4, the Mac part is still to try. Blood is installed on Lorenzo's Mac with mise, since 28 December 2026.

**Decision after phase 0:**

- 1 or 5 fails: stop, and look again after a few Blood releases.
- 4 fails: stop. Scritto isn't usable without an editor.
- 2 fails with both our renderer and `WKWebView`: continue for Linux alone, or stop.

**What can run in parallel.** Phase 1 comes first and is one piece of work. After it, phases 2 and 3 can run side by
side, and so can the shared controls and the editor from phase 4. Pages follow as soon as the part of `core` they
show is ported. Phase 5 is last, except for the Linux desktop code, which can start after phase 1.

### Phase 1: foundations

- `blood/workspace.blood` with the Blood version pinned, and one package each for `core`, `imap`,
  `mailmessage`, `screens`, `native` and the two programs.
- `native` holds all C and Objective-C: SQLite, `iconv`, Mac and Linux desktop code.
- A comparison tool: the Go code writes its answers for a set of inputs to JSON, and the Blood tests
  must give the same.
- Done when the database opens, migrates and passes its ported tests in the cloud.

**State.** Done in the cloud: `core` (the database), `native` (SQLite and `iconv`), `connection` (sockets and TLS) and
`answers`, the comparison tool, whose `package.blood` says how to use it.

### Phase 2: mail

- `mailmessage`, `imap`, sending, mail store, conversations, mail sync,
  JMAP, rules and bundles.
- Done when the ported tests pass against the fake servers.

**State.** `mailmessage` gives the same answers as the Go code for some 3,700 texts and messages. Known differences: an
abbreviated time zone other than UTC and GMT counts as UTC, where Go on a Mac knows those of the Mac's own zone; parts inside
parts stop at 100; and text in Chinese, Japanese and Korean encodings is read by the system's `iconv`.

`imap`, `smtp` and the mail parts of `core` are done: mail store, sorting, lists, search and filters, conversations, sending,
sync over IMAP and JMAP, the sidebar, brand logos, remote pictures, unsubscribing, finding a provider's settings, Thunderbird
import and mbox export. The Go tests are ported and pass against the fake servers in `fakeservers`, and the answers are the Go app's for 160 emails, 2,500
typed dates, 700 texts and 250 lists. `work_in_background` in `core/background.blood` starts all loops.

Not done or not checked:

- Proton Mail Bridge can only be tried from the Mac.
- Name servers are read from `/etc/resolv.conf`; check on the Mac that brand logos arrive.
- The window has to provide two web clients: `web.Client(PUBLIC_INTERNET)` with `PublicWeb.Live` for what emails and
  their senders name, and inside it another one for the person's own servers. The last test in
  `core/background_tests.blood` has all layers of the real app.

Different from the Go app on purpose:

- New mail counts as new for 14 days in seconds; recipients may also be separated by ";"; and an email can't name a
  picture type that ends the HTML attribute it is put in.
- Remote pictures and the one-click unsubscribe ask as a browser does, and only on the public internet.

### Phase 3: the rest of core

- Calendars, invitations, to-dos, notes, connections, browser sign-in, licence, secrets.
- The MCP server and `scritto-mcp`.
- The bundle model. The Go version takes about 50 ms a message, which is the number to match.
- Done when all core tests are ported and passing, and the comparison tool finds no differences.

**State.** Everything is in `core` and `caldav`, with the Go tests ported and the same answers as the Go code.
`work_in_background` keeps calendars and connections in step and serves Claude Code and Codex. `scritto-mcp` is the package
`scrittomcp`; build it with `blood build scrittomcp.main -o scritto-mcp` and install it next to the app.

The bundle model is `core/mail/sorting/bundle_model.blood`, with the packages `unigram` (splits text into tokens) and `onnx` (runs the
model). The model isn't in the repository: `blood/tools/make_bundle_model.py` makes a small one of the same form with random
weights, which is in `answers/data/bundle_model`, and Blood gives Go's answers with it. With the real model, on 43 texts in 12
languages, the tokens, meanings and bundles are Go's too, and a message of 17 tokens takes 35 ms on the cloud machine, where
Go takes 210 ms with four processor cores. Still to try on a Mac: the real download by the app itself (the cloud's network only
lets it through a proxy, so it was tried against a local server) and the speed.

What the window has to provide:

- `SignInPages`: opens the sign-in page in the browser, and shows the code that GitHub asks for.
- `Keychain`, from `ui.desktop.CredentialHost`; `Secrets.Sealed` keeps the other secrets in one file under its key.
- A web client that follows redirects (GitHub answers 301 for a renamed repository) and with `allow_private_ips`, for a calendar
  or Jira server in the person's own network.
- `InstalledPrograms.Live(std.sys.Env.vars())`, `AiAppServer.Live`, and
  `McpPlace { key_file: mcp_key_file(), connects_installed_apps: true }` for the profile the person uses.
- After every change, `AiAppServer.take_drafts_to_show()`: emails that an app wrote and that have to open.

Only on the Mac: `core/build_settings.blood` needs the ids from `.env.local` and the licence key, and signing in to Google,
Microsoft, Todoist, GitHub, Linear and iCloud has only been tried on test servers.

Different from the Go app on purpose: an iCloud password is taken however it was pasted, and iCloud's IMAP server gets the name
before the "@" that Apple asks for; the trial starts by itself on the first start, and the licence server is only asked in
the background whether this computer had one before (`core/licence.blood`); iCalendar and XML can't nest without end, and huge durations and endless repeat rules
stop; the page a sign-in comes back to answers one connection at a time; a sign-in that a calendar server refuses has one text.

### Phase 4: the window

- Shared controls and theme first, then pages in this order: Overview, Inbox, conversation, composer,
  To-do, Calendar, Notes, Settings and Connections, sign-in and licence, ⌘K.
- **The target is the Go app as it looks now.** Every page has to match its pictures in
  `reference/go-app/`; `reference/README.md` lists them. Paraframe and the older design files aren't used.
- The pictures were taken on Linux, so pages can be compared in a cloud session.
- **State.** Done in the cloud: the pages are joined to `core`, see `PAGES.md`. Not done: adding
  Scritto to an installed Claude Code or Codex by itself, which is off
  (`profile.blood`) while the Go app is installed under the same name there. Real accounts and everything on the Mac are untried.
- That README also lists problems seen in the Go app, and which of them the port doesn't have.
- Done when every page matches in light and dark, and the ported window tests pass.

### Phase 5: desktop and packaging

- Notifications, `mailto:`, file drop, Dock icon, only one Scritto at a time. On Linux these work, but for what
  `blood/proofs/desktop/README.md` lists; the Mac's have to be tried.
- `Scritto.app`, signed; on Linux a package that includes `wgpu-native`, since Blood expects users to
  have it installed ([#180](https://github.com/anomalyco/blood/issues/180)): `blood/packaging/linux/package.sh`.
  For the Mac, `blood/packaging/mac/build-local.sh` is written and tried on Linux with stand-ins for the Mac's own tools.
- Since 28 December 2026 it is named just "Scritto" and takes the place of the Go app on Lorenzo's Mac, as Lorenzo asked. Its id is
  `app.scritto.mail`, and its data is in "Scritto" in Application Support. The Go app keeps its data in `app.scritto.go`.

## Rules while porting

- **Your mail stays safe.** The Blood app has its own identifier, profile folder and MCP port. It never opens the Go app's profile, only a copy.
- **No real accounts** until phase 5, and then a test account first.
- **Pin Blood's version.** Upgrade between phases, in a commit of its own, with all tests run.
- **Work around the known compiler bugs above:** no changed value used twice in one call, no `if` or
  `match` as a `mut` argument, and buffers given to C stay in use until C is done.
- **`2fec050` is the reference.** Later changes to the Go app go in a list here and are ported at the end
  of each phase.
- **Everything is pushed to `blood`,** so any session can continue from this file.

## Biggest risks

1. **Blood changes under us.** Each upgrade may break code, and we may have to update our copy of `ui`.
2. **A compiler bug corrupts data without an error.** The comparison tool and test accounts reduce this
   risk but don't remove it.
3. **Our layer around OpenSSL is new,** and nobody independent has checked it.
4. **The rich text editor grows.** It is the largest piece we would build from nothing.
5. **Linux ends up behind the Mac,** because dialogs, notifications, passwords, emoji and Asian text are all ours
   to build there.

## Choices I made, for Lorenzo to change

- The Go app keeps shipping, and the Blood port is an experiment until phase 5.
- `server/` stays in Go.
- SQLite's C library instead of `bsqlite`, and a port of Go's HTML parser instead of a C one.
- Apple Silicon and macOS 15+ only, which drops Intel Macs and macOS 14.

## Sources

[Site](https://blood-lang.org/) ·
[README](https://github.com/anomalyco/blood/blob/dev/README.md) ·
[0.0.19 notes](https://github.com/anomalyco/blood/blob/dev/releases/v0.0.19.md) ·
[Security](https://github.com/anomalyco/blood/blob/dev/.github/SECURITY.md) ·
[Targets](https://github.com/anomalyco/blood/blob/dev/docs/targets.md) ·
[C interface](https://github.com/anomalyco/blood/blob/dev/docs/guide/ffi.md) ·
[`ui`](https://github.com/anomalyco/blood/blob/dev/pkg/ui/README.md) ·
[`ui.desktop`](https://github.com/anomalyco/blood/blob/dev/pkg/ui/desktop/README.md) ·
[`tls`](https://github.com/anomalyco/blood/blob/dev/pkg/tls/README.md) ·
[`bsqlite`](https://github.com/anomalyco/blood/blob/dev/pkg/bsqlite/README.md)
