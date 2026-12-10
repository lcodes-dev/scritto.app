# Scritto in Go (experimental port)

Branch `claude/project-thread-jivtty`. A full port of Scritto to Go with
MyGo (https://mygo.run, v1.0.0-beta.10) native UI. `main` is untouched.

## Layout

- `go/` the Go module (`scritto`). Build with Go 1.27.3+, no cgo.
- `go/cmd/spike` the first check of MyGo: three panes and a WebKit pane
  showing HTML mail with remote loads blocked by content rules. Works on macOS.

## What MyGo gives, checked

- Native UI drawn by MyGo (Metal on macOS, GTK 4 window on Linux), not AppKit
  controls. The current app is built from styled View/Text, so it maps over.
- WebView inside native UI, `Page().LoadHTML`, `ContentRules` (WebKit content
  blocker JSON), `Untrusted`, `ScrollToContainer` for bodies in a scroll.
- RichTextEditor, Split, Popover, Menu, Shortcut, drag and drop, tray.
- `mygo.Secrets` (Keychain, libsecret), max 2560 bytes per secret.

## Gaps to solve ourselves

- OAuth sign-in: no MyGo helper; own loopback flow (as in Rust).
- Bundle model (multilingual-e5-small ONNX via tract): no pure-Go runtime.
  Plan: own int8 BERT forward pass and XLM-R unigram tokenizer in Go.
- SQLite without cgo: modernc.org/sqlite.
- Hyprland/Omarchy: not tested by MyGo; needs a Linux run.

## Ported

Core (`go/core`, one package; Rust module `x.rs` becomes `x.go`, tests beside):
every Rust core module. The Scritto object is `scritto.go` (fields, open),
`scritto_screens.go` (what screens read and actions change) and
`scritto_sync.go` (sync loops, sending, browser sign-in, AI apps).
`mcp_server.go` and `mcp_bridge.go` (run by `go/cmd/scritto-mcp`) are the
MCP server and its stdio bridge. `bundle_model.go` downloads and checks the
model but can't run it yet: bundles go by the headers until it can.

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

The app: `go/cmd/scritto`. `go/tools/build-mac-local.sh <file>` builds it with
the client ids from `.env.local`, the test licence key and the local licence
server. It opens `SCRITTO_PROFILE`, or `~/Library/Application Support/app.scritto.go/profile`
(never the Rust app's folder). Tried on Lorenzo's Mac with a copy of the Rust
profile (SQLite `.backup` of the live database, `cp -c` of messages and the
model) and MCP switched off in the copy, so Claude Code keeps using the Rust app.

## Next

1. Signal writes inside effects (store.go, palette.go) and a read outside a
   binding (conversation.go) that MyGo warns about at run time.
2. Core tests not ported yet: jmap_sync, calendars, connections, licence,
   thunderbird_import, demo_mailbox snapshots (fake JMAP, CalDAV and work
   servers to port from core/tests/support).
3. Bundle model inference: own int8 BERT forward pass (read the ONNX file
   with a small protobuf reader) and the XLM-R unigram tokenizer.
4. Composer: pasting and dropping files, scaling pictures down. A .app bundle
   with the icon, so the Keychain asks once for the app and not the binary.

Tests: the MCP server listens on another port in tests (`UseMCPPort`),
as the real Scritto may be open on 47823.
