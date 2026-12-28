# Scritto in Go

Scritto in Go with MyGo (https://mygo.run, v1.0.0-beta.10) native UI. It started as a port of the
Rust and NSH app on `claude/project-thread-jivtty`, and is now on the `go` branch, which no longer has the
Rust app; its code is in the history before the merge "Bring the Go version onto main".

## Layout

- `go/` the Go module (`scritto`). Build with Go 1.27.3+, no cgo.
- `go/cmd/scritto` the app, `go/cmd/scritto-mcp` the bridge Claude Code and Codex start.
- `go/core` everything but the window; `go/screens` the window, in MyGo; `go/imap` and
  `go/mailmessage` the IMAP client and reading and writing email.

## What MyGo gives, checked

- Native UI drawn by MyGo (Metal on macOS, GTK 4 window on Linux), not AppKit
  controls. The current app is built from styled View/Text, so it maps over.
- WebView inside native UI, `Page().LoadHTML`, `ContentRules` (WebKit content
  blocker JSON), `Untrusted`, `ScrollToContainer` for bodies in a scroll.
- RichTextEditor, Split, Popover, Menu, Shortcut, drag and drop, tray.
- `mygo.Secrets` (Keychain, libsecret), max 2560 bytes per secret.

## Gaps to solve ourselves

- OAuth sign-in: no MyGo helper; own loopback flow (as in Rust).
- Bundle model (multilingual-e5-small ONNX via tract): no pure-Go runtime,
  so `go/core/onnx` reads the ONNX file and runs the operators this model uses,
  and `go/core/unigram` is the XLM-R tokenizer (same ids as Hugging Face's).
- SQLite without cgo: modernc.org/sqlite.
- Hyprland/Omarchy: not tested by MyGo; needs a Linux run.

## Ported

Core (`go/core`, one package; Rust module `x.rs` becomes `x.go`, tests beside):
every Rust core module. The Scritto object is `scritto.go` (fields, open),
`scritto_screens.go` (what screens read and actions change) and
`scritto_sync.go` (sync loops, sending, browser sign-in, AI apps).
`mcp_server.go` and `mcp_bridge.go` (run by `go/cmd/scritto-mcp`) are the
MCP server and its stdio bridge. `bundle_model.go` downloads the model and runs it
with `core/onnx` (about 50 ms a message). On 300 of Lorenzo's messages it agrees
with the Rust app on 286; the others were near ties (closeness within 0.002).

Sync: own IMAP client (`go/imap`), mail_sync, JMAP, CalDAV, calendar sync,
SMTP sending. Tests with fake IMAP and SMTP servers (`fake_*_test.go`) port
mail_sync.rs, sending.rs and mcp_server.rs from core/tests.

`go/mailmessage`: own MIME parser standing in for the mail-parser crate.

Conventions: `sqlRunner` takes a *sql.DB or *sql.Tx; Rust `Option<T>` is
`*T`; civil dates are `core.Date`; JSON names match the Rust camelCase;
`queryAll` reads rows into a slice (never nil, so JSON shows `[]`).

Notes for the build:
- Google and Microsoft client ids come from `.env.local` at build time:
  `-ldflags "-X scritto/core.googleClientID=… -X scritto/core.googleClientSecret=… -X scritto/core.microsoftClientID=…"`.
- Secrets use the Rust app's Keychain service `app.scritto.mail`, so Mac
  accounts keep their passwords. On Linux libsecret attributes differ from
  the keyring crate's, so accounts there need signing in again.
- Safe HTML mail uses golang.org/x/net/html with ammonia's allowlist.

UI (`go/screens`): every page of `app/src` — Welcome, licence, Add account,
Today, Inbox, Later, conversation, composer windows, To-do, Calendar with the
event panel, Notes with the note editor, New senders, Settings, Connections,
Claude Code and Codex, Rules, Sender addresses, Blocked senders and the ⌘K
palette. `go test ./screens -run TestTakeScreenshots` with
`SCRITTO_SCREENSHOTS=<folder>` saves light and dark screenshots of each, to
compare with `app/screenshots`.

The app: `go/cmd/scritto`, described in `go/mygo.json`, icon in
`go/resources/icon.png`. `go/tools/build-mac-local.sh` builds
`go/build/darwin-<arch>/Scritto.app` with `mygo build`, the client ids from
`.env.local`, the test licence key and the local licence server, and puts
`scritto-mcp` beside the executable. The icon chosen in Settings shows in the Dock. It opens `SCRITTO_PROFILE`, or `~/Library/Application Support/app.scritto.go/profile`
(never the Rust app's folder). Tried on Lorenzo's Mac with a copy of the Rust
profile (SQLite `.backup` of the live database, `cp -c` of messages and the
model) and MCP switched off in the copy, so Claude Code keeps using the Rust app.

On Linux it opens `SCRITTO_PROFILE`, or `$XDG_DATA_HOME/app.scritto.go/profile`
(`~/.local/share/...`). Tried on Ubuntu 24.04 under headless sway (pure Wayland,
no Xwayland, scales 1, 1.25 and 1.5): every page, HTML mail in WebKitGTK 6,
Ctrl+K, paste and drop in the composer. Needs GTK 4.14+ and WebKitGTK 6.0.

## Cleanup plan (December 2026)

The six phases of https://claude.ai/artifact/H2WhpLchAzTh5NqB8io7yu, in order.

Phase 1, the app is whole. One Scritto at a time (a second start brings the window
forward). Bundled fonts load. Due reminders and event alerts show as system notifications,
and pressing one opens its conversation, to-do or event, also after a restart (the
notification's ID is what it opens). Emails Claude Code or Codex write open in a composer.
The MCP key file is written and Claude Code and Codex are connected when installed.
`mailto:` links in an email open a composer; `mygo.json` lists `mailto` so links from
other apps reach `App.OnOpenURL` (Scritto is never made the default mail app by itself).
⌘K Event without a day uses today. Closing a composer nobody typed in discards its draft.
Account loops stop with the app. Checked under sway: a reminder pops up and its click opens
the to-do; a second start exits; the key file appears with the MCP switch and `scritto-mcp`
lists the tools; an untouched composer leaves no draft, a typed one keeps it.

Phase 2, cheap refreshes. Each conversation row keeps who its newest email is from, the bundle
that sender's mail goes in, whether they are blocked and whether it has mail outside spam
(migration 0020: the views `message_sorting` and `conversation_rows` say it once, triggers keep
it). Deciding about a sender, or writing to someone for the first time, sorts their conversations
again. The window refreshes one read at a time and rests four times as long as the read took, so
a burst of changes from sync is one read. The screens read on up to four connections. Typing in
a to-do, an event, the composer or a note saves 400 ms after the last key, and at once on close,
Send or Discard. Conversations keep what the last 50 saved files said. Reads write nothing: brand
logos are looked up at the end of each sync pass.

`go test -run '^$' -bench ScreenReads ./core` (60,000 demo messages, cloud box, ms per read):

| Screen    | at 0882f44 | after phase 2 | after phase 6 |
|-----------|-----------:|-----:|-----:|
| Sidebar   | 241        | 8.4  | 7.7  |
| Today     | 231        | 5.2  | 5.2  |
| Inbox     | 300        | 16.1 | 14.6 |
| All mail  | –          | 8.8  | 8.2  |
| Search    | –          | 52   | 49   |
| Filter choices (person typed) | – | 113 | 109 |

Phase 3, quiet sync. A loop woken by the person first asks the database whether the change is
for it: an IMAP account leaves IDLE only for its own waiting changes or Check for new mail, and
then sends just those changes (no folder walk); a JMAP account does its pass only then; calendars
sync only when an event waits to upload (deletions keep their timer). Access tokens are kept until
a minute before they expire, the calendar home is found once and kept on the account, an event
the server refuses keeps the reason (shown in the event panel) while the others go, IMAP commands
give up after a minute (five when fetching bodies), and a folder's read states and departures are
saved in one transaction. Ported from the Rust tests: JMAP sync (fake JMAP server) and calendar
sync (fake CalDAV server). New tests: archiving while idle sends one move and no LIST, opening an
unread email sends one STORE, ticking a to-do or flipping a setting asks no server anything.

Phase 4, safe sending and saving. An email goes to the server at most once: the outbox claims
the draft (`drafts.sending_since`, migration 0023, and Undo can't take it back from then), sends
it, then keeps the sent copy in one transaction. If keeping fails after the server took it, or
Scritto stopped while sending, the draft comes back with "This may have been sent. Check Sent
before sending it again." instead of going again. Send checks the addresses first, and the
composer stays open with the problem. Undo reaches back five minutes. Every save of more than
one write goes through `inTransaction`. The browser sign-in waits with an HTTP server (a browser
connection that sends nothing doesn't hold it up), and a new sign-in ends the one before. The
bundle model streams its download to the `.part` file while hashing, leaves a message it
couldn't read for later and stops a batch whose guess couldn't be kept. Draft reply finds the
app in the background, gives up after three minutes, and shows why it failed in the reply box.
MCP compares the key in constant time; Connections says when another app has its port. The mbox
export and a new rule run in the background; remote images load six at a time. Change ages
(`pending_changes.created_at`, the Undo window, the day-old cleanup) all stay on SQLite's clock,
so they agree with each other; Later returns now wake on the screens' clock. Checked under sway:
a wrong address keeps the composer open with the reason; Send then Undo brings the composer back;
a Claude Code that fails shows its reason in the reply box.

Phase 5, simpler to read. The window's pages are one table, `partsOf` in screens/app.go: each
page's name, view, how it is read again after a change, and what it shows open for the back
arrow; the init() registries are gone. Core flows have their own files: sending.go,
account_sync.go, ai_drafting.go. Screens split by what the person sees: message_box.go and
email_body.go out of conversation.go, todopanel.go out of todo.go, calendar_grid.go out of
calendar.go. Deleted: cmd/spike and the functions nothing used; helpers only tests use live in
core/test_helpers_test.go. Ported from the Rust tests: licence (fake licence server),
connections (fake work server for GitHub, Jira, Linear, Todoist) and the Thunderbird import.
The two time parsers stay (see improvements.md). `deadcode` lists nothing. Checked under sway:
every page draws; a to-do's email opens with "Back to <the to-do>", which reopens the to-do.

Phase 6, readability review. `staticcheck` is clean (`staticcheck.conf` turns off only the rule
about capitalised error texts, as they are shown to the person as sentences), `deadcode` lists
nothing, `go test -race` passes on core, imap and mailmessage, and core has 149 tests. The IMAP
and JMAP passes use the same step names (find folders, save them, send pending changes, note
messages that left, save new messages and read states). The longer user actions are named
functions; each connected service has its own fetch; the inbox query is built apart from
reading its rows. Every loop stops with Scritto (the account loop didn't); waits end when it
stops. A send problem or a Keychain entry that can't be kept or forgotten goes to the log.
Left as they are: errors are not wrapped with what was being done (most reach the person as
written), and a few long readers (calendar, Today, the demo mailbox) stay one function each,
as they read top to bottom.

### For Lorenzo to confirm on the Mac

- A reminder shows as a macOS notification (the first one asks for permission), and pressing
  it opens the to-do, also when Scritto was closed.
- Draft reply: Claude Code writes the reply and it opens.
- A `mailto:` link in another app opens Scritto's composer (needs the packaged app; Linux
  unpackaged builds don't know they handle `mailto`).
- With a real Gmail account: archiving, reading and new mail still go both ways (phase 3
  changed when the account loop syncs; only fake servers checked it here).

## Next

1. Core tests not ported yet: demo_mailbox snapshots.
2. A run on a real Hyprland/Omarchy desktop, and Windows.

Tests: the MCP server listens on another port in tests (`UseMCPPort`),
as the real Scritto may be open on 47823.
