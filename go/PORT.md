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
time_labels, subject, user_actions, rules, bundles, remote_images,
brand_logos, icalendar, repeats, events, calendar, settings, invitations,
mail_store, typed_dates, todos, connections (GitHub, Jira, Linear, Todoist),
senders, today, linked, notes, accounts, browser_sign_in, secrets, sidebar,
inbox, html_mail, phishing_hints, unsubscribe, conversation.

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

## Next

1. Core left: drafts, outbox, later_times, quick_capture, notifications,
   sender_addresses, ai_apps, ai_app_setup, licence, mbox,
   thunderbird_import, demo_mailbox, lib.rs (the Scritto struct, sync loops).
2. Sync: imap_connection, mail_sync, jmap, jmap_sync, caldav,
   calendar_sync, sending (SMTP), mcp_server + scritto-mcp, bundle_model.
3. core/tests ported as Go tests.
4. UI: page by page from `app/src`, with screenshots next to the Rust app.
