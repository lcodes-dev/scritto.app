# Scritto: GTK4 + libadwaita sample (Linux front end)

The Linux half of the **Rust core + native apps** option. It links the very same
`scritto_core` crate as the SwiftUI sample (`../swift-rust/core`), as a plain
Rust dependency: no UniFFI, no FFI layer on Linux.

Same screens as the SwiftUI sample:

- **Today**: one calm column. "Needs you" (Reply, To-dos due, Reminders, New to read, New senders with Allow / Block sender / Block domain), then "Coming up", then bundle cards.
- **Inbox**: list only, with search. Activating a row opens the email **on top**; the back button or `Esc` returns to the list.
- **HTML email in WebKitGTK 6**: JavaScript off, ephemeral session, strict CSP (no remote loads, so no tracking pixels), links open in the browser.
- **Mark replied** (`Ctrl+R`): the core also ticks the linked to-do and reminder, so they disappear from Today.
- Keyboard: `Ctrl+1` / `Ctrl+2` switch page and put focus on the first row, `↑`/`↓` + `Enter` open, `Esc` closes, `Ctrl+F` search.
- Collapses the sidebar below 640 sp, for narrow Hyprland tiles.

About 700 lines (`src/main.rs` + `src/style.css`). Everything that is not a prototype colour is stock libadwaita.

## Run on Omarchy

```sh
sudo pacman -S --needed rust gtk4 libadwaita webkitgtk-6.0
git clone https://github.com/lcodes-dev/scritto.app && cd scritto.app/samples/gtk4
cargo run --release
```

GTK4 and libadwaita are already on a stock Omarchy install (Nautilus uses them). `webkitgtk-6.0` (about 135 MB installed) is probably not, so a package would depend on it.

Env vars for scripted runs: `SCRITTO_PAGE=inbox`, `SCRITTO_OPEN=m1` (open an email at start), `SCRITTO_DARK=1`.

## Cloud test (2026-12-04): what was run

The cloud box has no GPU, no `/dev/dri` and no KVM. So:

- **Real Arch packages**: an `archlinux:latest` container, current repos: GTK 4.24.2, libadwaita 1.10.0, WebKitGTK 2.54.4, Mesa 26.3.1, Rust 1.100.1, Hyprland 0.57.2.
- **Hyprland itself could not run.** Its backend (aquamarine) needs a DRM device for its GPU allocator, even when nested; with none it stops with `no allocator available`. A full Arch VM under QEMU was tried too, but without KVM it is emulated and did not finish booting in a reasonable time.
- **Stand-in compositor: sway 1.12 headless** (wlroots, CPU renderer). Same protocols the app uses on Hyprland: native Wayland `xdg-shell`, `wp_fractional_scale_v1` + viewporter, xdg-decoration, virtual keyboard for input, screencopy for screenshots. Gaps and a 2 px border set to look like Omarchy's tiling.
- Input was real Wayland keyboard events (`wtype`), not calls into the app.

Scripts are in `headless-test/`.

## Results

| | GTK4 + libadwaita | GPUI sample (same box) |
|---|---|---|
| Native Wayland | yes | yes |
| Scale 1.0 / 1.25 / 1.5 | sharp at all three (fractional-scale protocol) | sharp at 1.0 and 1.25 |
| Dark mode | follows the system (libadwaita), HTML email adapts | light only |
| Tiled half-width window | fine; sidebar stays, column reflows | not tried |
| Keyboard-only flow | works (after a small fix: focus first row on page switch) | palette works |
| Release build from clean | **68 s** (4 cores) | 8 min 35 s (4 cores, shared with a VM; earlier run ~5 min) |
| Rebuild after editing UI | ~8 s | a few s (debug) |
| Binary, stripped | **0.44 MB** (+ system GTK/WebKit) | 58 MB (self-contained) |
| Memory, idle Today (PSS) | 221 MB (app 195 + WebKit network 26) | 173 MB |
| Memory, after HTML email (PSS) | 557 MB (app 336 + WebKit web 200 + network 21) | 199 MB |
| Same, GTK with `GSK_RENDERER=cairo` | 116 MB idle, 336 MB after email | — |

**Memory numbers are software-rendering numbers.** Without a GPU, GTK's GL renderer and WebKit both run on Mesa llvmpipe, which allocates large CPU-side buffers; the cairo row shows about 100 MB of GTK's idle figure is that. On the Mac the same design measured 34 MB idle / 48 MB with the web view. Measure on real hardware before drawing conclusions. Two things are real regardless: WebKit is a separate web process (~150–200 MB here), and its network process starts with the window because the web view is created up front (a real app would create it on first open).

## What this cannot prove

- Hyprland-specific behaviour: its window rules, animations, `hyprctl` scaling, Omarchy's GTK theme and fonts. sway is the closest thing that runs here.
- GPU rendering, frame pacing, smooth scrolling, real memory use.
- Mouse/touchpad input (only keyboard events were injected).
- WebKit's sandbox: containers forbid user namespaces, so the test ran with `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1`. On a normal Omarchy install the sandbox works.

A 5-minute check on a real Omarchy machine would close these: run it, try `monitor = ,preferred,auto,1.25`, open the Giulia email, and read `smem`/`ps` memory.

## Screenshots

`screenshots/` (scale 1.25 unless named `s15`). The full set, with GPUI on the same compositor, is in the project files under `samples-compare/gtk4/` and `samples-compare/gpui-wayland/`.
