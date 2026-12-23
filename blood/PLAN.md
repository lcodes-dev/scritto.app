# Porting Scritto to Blood: preliminary plan

Written 23 December 2026, against Scritto at `2fec050`, Blood 0.0.19 and Blood's `dev` branch of the
same day. What it says about Blood comes from reading its site, docs, source and issue tracker, except
that a small test window has been built and run on Linux (see "Working from the cloud").

## Summary

**Blood can't replace the Go app today, but a port is worth trying in stages.** Most of `go/core` can
be ported. The window is the hard part, because Blood's UI library lacks things Scritto uses on every
screen. So the plan starts with five small proofs, and the port continues only if they pass.

- **Keep shipping the Go app.** Blood calls itself "early pre-alpha", promises no compatibility before
  1.0, and says not to use its cryptography and TLS in production. Scritto holds people's mail
  passwords.
- **Use established C libraries** for TLS, SQLite and HTML parsing instead of Blood's own.
- **Three gaps decide the port:** showing HTML email, the rich text editor, and desktop integration
  on Linux.
- **Most work can happen in a Linux cloud session.** The Mac parts are listed below.
- **The website and licence server (`server/`) stay in Go.** They handle payments and sign-in, and
  porting them gives users nothing.

## Where Blood stands

Confirmed:

- The public repository dates from 12 December 2026. The only release is 0.0.19, of 22 December;
  `dev` is already 907 commits ahead of it.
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
| Starting Claude Code and Codex | `std.sys` processes |
| Background work and cancelling | `std.tasks`, with `ui.inbox` to reach the window |
| Several windows, menus, dialogs, popovers | `ui.app`, `ui.kit` |
| Mac Keychain, notifications, file dialogs | `ui.desktop` |

### Exists, but use something else

| Need | Problem in Blood | Plan |
|---|---|---|
| TLS | Unaudited, 1.3 only, and accepts 21 certificate chains its test suite says to reject | OpenSSL through Blood's C interface, for HTTPS, IMAP and SMTP |
| SQLite | See below | SQLite's own C source, compiled into the app |
| Licence check (Ed25519) and password file (AES-GCM) | Unaudited | The same OpenSSL |

**TLS.** Blood's docs themselves advise linking an audited library. The mail, calendar and work
services I tried all accept TLS 1.3, including Gmail, Outlook, iCloud, Fastmail, Yahoo, GMX and Libero.
A company's own mail server may only have 1.2
([#177](https://github.com/anomalyco/blood/issues/177)). `https://scritto.app` answered neither
version, so I couldn't check it.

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
| **HTML email, Mac** | No web view. `ui` can reserve a place for a native view, and its Mac code expects `WKWebView` there | Our own `WKWebView` code in Objective-C. Proof 2 |
| **HTML email, Linux** | No web view and nowhere to put one | Proof 3 |
| **Rich text editing** (composer, notes, quick reply) | The editor uses one font for the whole text. There is layout for mixed styles, but no editing on top | Build our own editor. Proof 4 |
| HTML parsing and cleaning | None | A C parser such as lexbor, with our allowlist ported and the same tests |
| Old text encodings | Only Windows-1252 | `iconv`, present on Mac and Linux |
| IMAP, SMTP, email parsing | None | Port ours; replace Go's `net/smtp` |
| Dropping files on a window | Reserved, not built ([#166](https://github.com/anomalyco/blood/issues/166)) | Patch our copy of `ui` |
| Right click | Not delivered ([#168](https://github.com/anomalyco/blood/issues/168)) | Scritto has one such menu, and Settings has the same choices, so leave it out at first |
| Geist and Newsreader fonts | Ours are variable fonts, whose weights Blood can't set ([#330](https://github.com/anomalyco/blood/issues/330)) | Cut one file per weight |
| Selecting text in labels | No ([#477](https://github.com/anomalyco/blood/issues/477)) | Accept at first |
| `mailto:` links from other apps | I found no support | Our own native code |
| Linux dialogs, notifications, password storage | Every call answers "unsupported" ([#171](https://github.com/anomalyco/blood/issues/171)) | Our own code over D-Bus |
| Linux screen readers, and input methods on Wayland | No | Accept, and say so in the release notes |

## Working from the cloud

A Linux cloud session can do all of `core`, and can draw pages to PNG without a screen by using a
software graphics driver.

`blood/tools/setup-linux.sh` prepares a session: it installs Blood 0.0.19, Clang 19, `wgpu-native` and a
software graphics driver, then checks them with the small app in `blood/tools/smoke/`. `CLAUDE.md` says
how a new session starts.

**`ui` 0.0.19 doesn't build on Linux as a fetched dependency**
([#229](https://github.com/anomalyco/blood/issues/229)), so it has to be a member of our own workspace. The
cloud setup thread tested this: the small app compiles, passes its test and renders to a PNG in a cloud
container. It needs:

- Blood's `abi` and `verify` packages in the workspace too, besides the parts of `ui` itself.
- `allow_ffi: true` on the app's `ui` dependency, without `allow_callbacks`.
- `lld` as the linker.

For the port, a pinned copy of these packages goes in this repository, which also gives us a place for
the file-drop patch.

**These need a Mac:**

- Compiling and trying the Mac window, `WKWebView`, Keychain, notifications, Dock icon and `mailto:`.
- Comparing text and layout with the Go app on a Mac, since fonts are drawn differently on Linux.
- Building, signing and notarizing `Scritto.app`.

GitHub Actions is blocked on billing, so there is no Mac build in CI either. Mac steps are therefore
grouped at the end of a phase, so that one session on the Mac covers them.

## Phases

### Phase 0: five proofs

Each is a small throwaway program under `blood/proofs/`, with a short note of what happened.

| # | Proof | Passes when | Where |
|---|---|---|---|
| 1 | SQLite and OpenSSL from Blood | All 36 migrations and a search run; an IMAP greeting arrives over TLS 1.2 and 1.3; a bad certificate is refused | Cloud |
| 2 | HTML email on the Mac | A real newsletter shows in a scrolling conversation, its links work, its scripts and remote images don't | **Mac** |
| 3 | HTML email on Linux | The same newsletter is readable and its links work | Cloud |
| 4 | Rich text editor | Bold, a list, a checkbox, undo, paste and an accented letter work in one text | Cloud, then **Mac** |
| 5 | One real page | Overview, with demo data, matches `reference/go-app/02-overview/overview` in light and dark | Cloud |

For proof 3, I would first try a small helper program that draws the email with WebKitGTK and hands the
picture and link positions to Scritto. Emails are already shown at full height without their own
scrolling, which suits a picture, but selecting text in them would need extra work. The other way is to
draw a simple subset of HTML ourselves, which will break many newsletters.

**Decision after phase 0:**

- 1 or 5 fails: stop, and look again after a few Blood releases.
- 2 or 4 fails: stop. Scritto isn't usable without them.
- Only 3 fails: continue for the Mac alone.

### Phase 1: foundations

- `blood/workspace.blood` with the Blood version pinned, and one package each for `core`, `imap`,
  `mailmessage`, `screens`, `native` and the two programs.
- `native` holds all C and Objective-C: SQLite, OpenSSL, HTML parser, `iconv`, Mac and Linux desktop code.
- A comparison tool: the Go code writes its answers for a set of inputs to JSON, and the Blood tests
  must give the same.
- Done when the database opens, migrates and passes its ported tests in the cloud.

### Phase 2: mail

- `mailmessage`, `imap`, sending, mail store, conversations, mail sync, JMAP, rules and bundles.
- Done when the ported tests pass against the fake servers.

### Phase 3: the rest of core

- Calendars, invitations, to-dos, notes, connections, browser sign-in, licence, secrets.
- The MCP server and `scritto-mcp`.
- The bundle model. The Go version takes about 50 ms a message, which is the number to match.
- Done when all core tests are ported and passing, and the comparison tool finds no differences.

### Phase 4: the window

- Shared controls and theme first, then pages in this order: Overview, Inbox, conversation, composer,
  To-do, Calendar, Notes, Settings and Connections, sign-in and licence, ⌘K.
- **The target is the Go app as it looks now.** Every page has to match its pictures in
  `reference/go-app/`; `reference/README.md` lists them. Paraframe and the older design files aren't used.
- The pictures were taken on Linux, so pages can be compared in a cloud session.
- That README also lists problems seen in the Go app. Whether the port fixes or keeps each one is
  settled when its page is ported.
- Done when every page matches in light and dark, and the ported window tests pass.

### Phase 5: desktop and packaging

- Notifications, `mailto:`, file drop, Dock icon, only one Scritto at a time.
- `Scritto.app`, signed; on Linux a package that includes `wgpu-native`, since Blood expects users to
  have it installed ([#180](https://github.com/anomalyco/blood/issues/180)).
- Done when it runs beside the Go app for a while with a test account. Replacing the Go app is a
  separate decision, and should wait for Blood to become stable.

## Rules while porting

- **Your mail stays safe.** The Blood app gets its own identifier, profile folder, Keychain entry and
  MCP port. It never opens the Go app's profile, only a copy.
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
3. **The rich text editor grows.** It is the largest piece we would build from nothing.
4. **Linux ends up behind the Mac,** because dialogs, notifications, passwords and email display are all ours
   to build there.

## Choices I made, for Lorenzo to change

- The Go app keeps shipping, and the Blood port is an experiment until phase 5.
- `server/` stays in Go.
- C libraries for TLS, SQLite and HTML, instead of Blood only.
- If email can't be shown on Linux, the port continues for the Mac.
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
