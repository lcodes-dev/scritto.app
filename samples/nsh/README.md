# Scritto: NSH sample (one TSX UI, AppKit on macOS, GTK 4 on Linux)

The fourth front end on the same `scritto_core` as the SwiftUI (`../swift-rust`), GTK4 (`../gtk4`) and GPUI samples.
Built with [NSH](https://nsh.dev) (Longbridge, Apache-2.0): the UI is TSX on NSH's engine (QuickJS + Rust), drawn
with AppKit views on macOS and GTK 4 widgets on Linux. The core is linked in process as an nshm crate
(`ext/scritto-native`), the way omamail links its mail library.

Same screens and flows as the other samples:

- **Today**: Needs you (Reply, To-dos due, Reminders, New to read, New senders with Allow / Block sender / Block domain), Coming up, Bundles.
- **Inbox**: list with search; a row opens the email **on top**; back or `Esc` returns.
- **HTML email** in the platform web view (WKWebView / WebKitGTK 6): JavaScript off, strict CSP, no remote loads.
- **Mark replied** (`⌘R` / `Ctrl+R`): the core also ticks the linked to-do and reminder.
- `⌘1` / `⌘2` switch page; rows and buttons are real buttons (Tab, Return/Space, VoiceOver).
- Light and dark from `theme.json`, following the system.

Bridge: `Scritto.today()`, `Scritto.inbox(q)`, `Scritto.message(id)` read whole screens; `Scritto.dispatch(action)`
applies an action and returns the screens that changed (collected from the core's `Listener`). TSX re-reads those.

## Run

```sh
curl -fsSL https://nsh.dev/install.sh | sh    # or: brew install longbridge/tap/nsh
cd samples/nsh
nsh run                       # this machine's backend (AppKit on macOS, GTK 4 on Linux)
nsh package --target macos    # .nsh/out/<Name>.app
```

Needs Rust (for `ext/` and the core) and, on macOS, the Command Line Tools; macOS 14+. On Linux: GTK 4.14+ and
`webkitgtk-6.0`. Keep `nsh-core` / `nsh-base` in `ext/scritto-native/Cargo.toml` at the `nsh --version` you run.
