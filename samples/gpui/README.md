# Scritto: GPUI sample

A small sample of the **Rust + GPUI** option for Scritto. It is not the product. It is about 1,500 lines that show the agreed UX in miniature, so the stack can be judged by running it.

- **Today**: one calm column. "Needs you" (Reply, To-dos due, Reminders, New to read, New senders), then "Coming up", then bundle cards.
- **Inbox**: a list only. Clicking an email opens it on top; **Close** (or `Esc`) returns to the list. Bundles (Newsletters, Notifications) expand in place.
- **Command palette**: `⌘K` on macOS, `Ctrl+K` on Linux. Type to filter, `↑`/`↓` to move, `Enter` to open, `Esc` to close.
- **Cross-links**: to-dos and reminders carry an "Email" chip that opens the source email. Ticking a to-do is live.
- **HTML email via Blitz**: open *Inbox → Newsletters → The Slow Ledger*. The HTML is parsed, styled (Stylo), laid out (Taffy/Parley) and rasterised on the CPU (vello_cpu) into an image GPUI draws. There is no web view, no JavaScript and no network access. This is the approach Aviary uses, in its simplest form.
- Other shortcuts: `⌘1`/`⌘2` (Ctrl on Linux) for Today/Inbox, `⌘Q`/`Ctrl+Q` to quit.

## Layout

```
samples/gpui/
├── crates/scritto-core   # toy "core": fake in-memory mail, to-dos, reminders, grouping, palette search. No UI code.
└── crates/scritto-gpui   # the GPUI app
    ├── main.rs           # app start, key bindings, window
    ├── app.rs            # sidebar, Today, Inbox, open email, palette
    ├── html.rs           # Blitz → pixels → GPUI image  (feature "html", on by default)
    └── theme.rs          # colours from prototype v3
```

The UI only asks the core for views (`today()`, `inbox()`, `palette(query)`) and sends commands back (`mark_read`, `toggle_todo`). That is the same boundary a Swift or GTK front end would use.

## Versions

- `gpui-kit` 0.12 (GPUI from crates.io as `gpui-pre` 0.3.15, plus GPUI Component for the text field). There are no git pins.
- `blitz-*` 0.3.0-beta.6, `anyrender` 0.15, `anyrender_vello_cpu` 0.19.
- **Rust: a recent stable toolchain.** Rust 1.97 fails (`gpui-pre-macros` uses `str::trim_prefix`); Rust 1.100.1 works. Run `rustup update stable` first.

## Run on macOS

```sh
xcode-select --install          # Command Line Tools, if not already installed
rustup update stable
git clone https://github.com/lcodes-dev/scritto.app && cd scritto.app/samples/gpui
cargo run --release
```

GPUI on macOS draws with Metal. This build compiles its shaders at runtime, so the Command Line Tools should be enough. If the build complains about `metal` or `xcrun`, install the full Xcode from the App Store and run `sudo xcode-select -s /Applications/Xcode.app`.

## Run on Omarchy (Arch + Hyprland)

```sh
sudo pacman -S --needed base-devel rustup clang pkgconf \
    wayland libxkbcommon libxkbcommon-x11 vulkan-icd-loader \
    fontconfig freetype2 alsa-lib openssl zstd
rustup default stable && rustup update stable
git clone https://github.com/lcodes-dev/scritto.app && cd scritto.app/samples/gpui
cargo run --release
```

- You also need the Vulkan driver for your GPU: `vulkan-radeon` (AMD), `vulkan-intel` (Intel) or `nvidia-utils` (NVIDIA). Omarchy normally installs it already. Check with `vulkaninfo --summary` (from `vulkan-tools`).
- Under Hyprland, GPUI uses Wayland natively because `WAYLAND_DISPLAY` is set. To compare with XWayland, run `WAYLAND_DISPLAY= cargo run --release`.
- The window's app id is `app.scritto.gpui-sample`, if you want a Hyprland window rule, for example `windowrulev2 = float, class:^(app.scritto.gpui-sample)$`.
- Please try it at a fractional scale (for example `monitor = ,preferred,auto,1.25` or `1.5`) and check that the text and the Blitz newsletter stay sharp.

## Build times and size (Linux cloud box, 4 cores)

| | |
|---|---|
| First debug build (all dependencies) | about 8 min |
| First release build | about 5 min (19 min CPU time) |
| Rebuild after editing `app.rs` | a few seconds |
| Release binary, stripped | 61 MB (includes Stylo, the Blitz CSS engine, and all of GPUI Component) |

For a much faster first build without Blitz, use `cargo run --no-default-features`. HTML emails then show their plain-text part.

## What was checked, and what wasn't

- It compiles, and the core's unit tests pass (`cargo test -p scritto-core`).
- On a headless Linux box (Xvfb, X11, software Vulkan) every flow was clicked through: Today, Inbox, expanding a bundle, opening the HTML newsletter, the palette with search and Enter, and Esc back to the list. The screenshots matched the intended layout.
- **Not tested:** macOS, native Wayland/Hyprland, fractional scaling, and a real GPU. Memory measured under software rendering (about 170–195 MB RSS) says nothing about a real machine, so measure it there.

## Shortcuts this sample takes

The data is fixed and nothing is saved. Later, Reply and Allow/Block are buttons without actions. There is a light theme only. The HTML body is one bitmap at a fixed 680 px width; it is not tiled, does not re-render on resize, and links and text selection don't work. Aviary shows how far that can go, in about 8k lines plus patched Blitz crates.
