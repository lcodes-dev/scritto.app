# Swift + Rust sample

A small spike for the "shared Rust core + native macOS app" option. It is
deliberately tiny and comparable in scope to the GPUI sample.

- **`core/`**: Rust crate `scritto_core`. Owns all state and rules for a fake,
  in-memory mailbox (no network, no disk). Exposed to Swift with
  [UniFFI](https://mozilla.github.io/uniffi-rs/) 0.33 proc-macros, so there is
  no `.udl` file: the Rust types *are* the interface.
- **`uniffi-bindgen/`**: the UniFFI CLI pinned to the same version.
- **`app/`**: SwiftUI macOS app (SwiftPM package, macOS 14+).
- **`build.sh`**: builds the Rust static library, generates the Swift
  bindings, and puts both into `app/` for SwiftPM/Xcode.

## What it shows

From the agreed prototype v3, in miniature:

- **Today**: one calm column. *Needs you* (Reply, To-dos due, Reminders,
  New to read, New senders with Allow / Block sender / Block domain), then
  *Coming up*, then bundle cards.
- **Inbox**: list only, with search. Clicking a row opens the email **on top**;
  *Close* (or Esc) returns to the list.
- **Email**: one HTML email rendered in `WKWebView` with JavaScript off, a
  strict CSP (no remote images or fonts) and links opened in the browser.
- **Cross-linking**: *Mark replied* ticks the linked to-do and reminder
  (done in Rust; the Today page updates because Swift re-reads the core).
- Sidebar unread badge and core version string come from Rust.

The Swift side holds no mail logic.

## The bridge: one object, one action enum, one listener

The core exposes a fixed, tiny surface (see `core/src/lib.rs`):

| Call | What it does |
|---|---|
| `Core.demo()` | create the core |
| `today()`, `inbox(query)`, `message(id)` | read one whole screen as a record |
| `dispatch(Action)` | the only write path (`OpenMessage`, `MarkReplied`, `DecideSender`, ...) |
| `subscribe(Listener)` | the core calls `changed([Topic])` after each change; the UI re-reads those screens |

A new feature adds an `Action` variant or a screen record in Rust. UniFFI turns
them into a Swift enum / struct, and views call `model.send(.newAction(...))`:
no new glue on either side. The GTK4 sample uses the same three calls directly
in Rust (listener -> `async_channel` -> GTK main loop).

## Build and run on macOS

Needs Rust via rustup and either Xcode 15+ or just the Command Line Tools
(Swift 5.9+, macOS 14 SDK). `swift run` works without Xcode.

```sh
# once
xcode-select --install          # Command Line Tools are enough
curl https://sh.rustup.rs -sSf | sh

# every time the Rust core changes
cd samples/swift-rust
./build.sh                      # or UNIVERSAL=1 ./build.sh for arm64 + x86_64

# run
cd app
swift run                       # or: open Package.swift  (then Run in Xcode)
```

`build.sh` does:

1. `cargo build --release -p scritto_core --target <host>` → `libscritto_core.a`
2. `uniffi-bindgen generate --library … --language swift` →
   `scritto_core.swift`, `scritto_coreFFI.h`, `scritto_coreFFI.modulemap`
3. puts the `.a` in `app/RustLib/`, the header and modulemap in
   `app/Sources/scritto_coreFFI/include/` (a C target SwiftPM links against
   the library), and `scritto_core.swift` in `app/Sources/ScrittoCore/`

Generated files are git-ignored.

## Test the core (any OS)

```sh
cd samples/swift-rust
cargo test
# check the Swift bindings generate (works on Linux too):
cargo build --release -p scritto_core
cargo run -p uniffi-bindgen -- generate --library target/release/libscritto_core.so \
  --language swift --out-dir /tmp/bindings     # .dylib on macOS
```

## Layout

```
core/src/lib.rs     bridge surface (Core, Action, Topic, Listener, screen records) + rules
core/src/demo.rs    fake mailbox
core/tests/         behaviour tests (Today sections, replied ticks to-do, sender screening)
app/Package.swift   C target linking the Rust lib + ScrittoCore (generated) + ScrittoSample (app)
app/Sources/ScrittoSample/
  App.swift  AppModel.swift  RootView.swift  TodayPage.swift
  InboxPage.swift  MessagePage.swift  HTMLView.swift  Theme.swift
```

## Notes for the stack decision

- About 390 lines of Rust and 410 of Swift (non-blank, non-comment).
- The same `Core` API backs the GTK4 front end (`samples/gtk4`) directly in
  Rust, with no FFI at all.
- UniFFI handles strings, vectors, optionals, enums, errors (Swift `throws`)
  and objects (`Core` is an `Arc` on the Rust side, a class in Swift).
  The `Listener` is a foreign trait (`#[uniffi::export(with_foreign)]`),
  implemented by a 5-line Swift class. No async crosses the bridge.
- Not covered: real IMAP, persistence, background threads, notifications,
  app bundle/signing, Linux.
