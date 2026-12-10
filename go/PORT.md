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
database + migrations (copied SQL, same schema, profiles stay compatible),
time_labels, subject, user_actions, rules, bundles (guess and cards),
remote_images, brand_logos, icalendar, repeats, events, calendar, settings,
invitations, mail_store. Partial: todos (source email, unused colour only).

`go/mailmessage`: own MIME parser standing in for the mail-parser crate.

Conventions: `sqlRunner` takes a *sql.DB or *sql.Tx; Rust `Option<T>` is
`*T`; civil dates are `core.Date`; JSON names match the Rust camelCase.

## Next

1. Core: storage and migrations, then mail sync (IMAP, JMAP), sending,
   calendars, todos, notes, typed dates, MCP server. Port tests with each.
2. UI: page by page from `app/src`, with screenshots next to the Rust app.
