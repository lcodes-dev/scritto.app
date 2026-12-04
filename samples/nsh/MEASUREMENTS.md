# NSH sample: measurements (4 Dec 2026, MacBook Pro, Apple Silicon)

NSH 0.8.0 (Homebrew `longbridge/tap/nsh`), Rust 1.100.1. Release app from `nsh package --target macos`.

## Build

| Step | Time |
|---|---|
| Clean `nsh package --target macos` (no `target/`) | 4 min 17 s (release runner 3 min 16 s, crate 58 s) |
| Incremental, after a one-word TSX edit | 2.9 s |

## Size

| | |
|---|---|
| `.app` (`du -sh`) | 29 MB |
| Main executable | 30.1 MB (28.7 MiB), 24.9 MB after `strip -x` |
| JS bytecode bundle | 19 KB |

## Memory (`footprint` phys_footprint / `ps` RSS)

Same method for all three samples, measured the same evening, fresh launch, 9 s idle.

| State | App | WebKit GPU | WebContent | Networking |
|---|---|---|---|---|
| **NSH** idle on Today | 39 MB / 129 MB | 4 MB / 7 MB (already started at launch) | – | – |
| NSH plain email (Marco) | 50 MB / 142 MB | 16 MB / 20 MB | 18 MB / 38 MB | 5.4 MB / 13 MB |
| NSH HTML email (Giulia) | 49 MB / 146 MB | 16 MB / 22 MB | 20 MB / 44 MB | 5.3 MB / 13 MB |
| NSH back on Today after emails | 50 MB / 149 MB | 14 MB / 22 MB | 14 MB / 46 MB | 5.3 MB / 13 MB |
| **SwiftUI** idle on Today | 38 MB / 107 MB | – | – | – |
| SwiftUI plain email (Marco) | 59 MB / 143 MB | (130 MB during the push animation) | 19 MB / 38 MB | 4.5 MB / 11 MB |
| SwiftUI HTML email (Giulia) | 58 MB / 145 MB | 17 MB / 25 MB | 17 MB / 44 MB | 4.6 MB / 8 MB |
| **GPUI** idle on Today | 75 MB / 109 MB | – | – | – |

The sample's "HTML email" is Giulia's contract email (the only HTML body in the demo core); there is no newsletter
message in the demo inbox.

## Screenshots

`screenshots/01-today.png` … `08-narrow.png`. 01–05 light, 06–08 dark. 08 is 581 pt wide: the window would not
resize narrower than that, although `minSize` is 420.

## Newsletter (The Slow Ledger, m7), macOS, rebuilt with the new core

`footprint` phys_footprint / `ps` RSS, about 9 s after the email opened. To open it without driving the UI, a
throwaway build opened `m7` 3 s after launch (hook not committed); window at the default size.

| | App | WebKit GPU | WebContent | Networking |
|---|---|---|---|---|
| **NSH** newsletter | 50 MB / 144 MB | 18 MB / 24 MB | 30 MB / 34 MB | 5.4 MB / 9 MB |
| **SwiftUI** newsletter | 48 MB / 123 MB | 18 MB / 24 MB | 26 MB / 29 MB | 4.4 MB / 8 MB |

Both render it intact (header, SVG images, table, buttons, two columns, sponsor box) and keep the newsletter's own
light colours in dark mode. Screenshots: `screenshots/09-newsletter.png`, `10-newsletter-dark.png`, and
`../swift-rust/screenshots/05-newsletter.png`, `06-newsletter-dark.png`. Rebuild: NSH release runner 1 min 57 s.

# Linux: real Hyprland with Omarchy (4 Dec 2026, Hetzner Cloud)

Hetzner CPX52 (12 vCPU AMD, 24 GB; CX43/CX53 were sold out in every EU location), Arch Linux cloud image written
over the Debian disk. Hyprland 0.57.2 with Omarchy's current config (master `851c554`: Lua config, quickshell shell,
Tokyo Night), GTK 4.24.2, WebKitGTK 2.54.4, Mesa 26.3.1, CPU rendering only (virtio-gpu KMS + llvmpipe).
1920×1080 output, scale set the Omarchy way (`omarchy-hyprland-monitor-persist` + `hl.monitor`). Real mouse via
ydotool (uinput) with the pointer placed by Hyprland, keyboard via wtype, screenshots with grim. NSH 0.8.0
(`install.sh`), Rust 1.100.1. No Linux fixes were needed: the sample built and ran as committed.

## Build and size

| | |
|---|---|
| Clean `nsh package --target linux` | 5 min 29 s (crate 1 min 4 s, release runner 4 min 16 s), on 12 vCPU |
| Package dir / `.tar.gz` | 36 MB / 15 MB |
| Executable | 37.5 MB, 31.6 MB stripped; links GTK 4 + WebKitGTK 6.0, not libadwaita |

## Memory (PSS from `/proc/<pid>/smaps_rollup`), scale 1.5, fresh launch each time

| State | App | WebKitWebProcess | WebKitNetworkProcess | Total |
|---|---|---|---|---|
| Idle on Today, 9 s | 188 MB | – | – | **188 MB** |
| Giulia's HTML email | 256 MB | 206 MB | 32 MB | **494 MB** |
| The Slow Ledger newsletter | 279 MB | 228 MB | 32 MB | **539 MB** |
| Giulia, then the newsletter (one session) | 302 MB | 238 MB | 32 MB | 572 MB |

The web processes start on the first email, not at launch. Same box type earlier: GTK4 sample 188 / 521 MB, GPUI 143 / 191 MB.

## Checks

| | |
|---|---|
| Native Wayland | yes (`xwayland: 0`) |
| Sharpness at 1.25 / 1.5 | sharp at both |
| Tiling | fills the tile; at half width (621 pt) the sidebar hides and lists/email reflow |
| Omarchy theme | follows it, live: Tokyo Night → dark, Catppuccin Latte → light without restart |
| Mouse | sidebar, rows, Back, Mark replied, Allow, search field all work; hover highlights rows |
| Wheel | scrolls pages and the email web view |
| Keyboard | Ctrl+1 / Ctrl+2, Tab to a row + Return, Esc back, Ctrl+R mark replied all work |
| Giulia's HTML email | WebKitGTK, bwrap sandbox on; text and table follow dark mode, the attachment box stays white in dark |
| Newsletter | layout intact: header, SVG data-URI images, stat table, buttons, two columns, sponsor box. Stays light in dark mode (its own colours). In a half tile the media query kicks in: one column, header meta hidden |

## Screenshots (prefix `hypr-nsh-`)

`s125-01-today`, `s125-02-inbox`, `s125-03-email-html`, `s125-04-today-after-replied`, `s15-01-today`,
`s15-02-inbox-mouse`, `s15-03-email-html`, `s15-04-dark-today`, `s15-05-tiled-half` (newsletter in a half tile),
`s15-06-newsletter`, `s15-07-newsletter-dark`, plus `s15-08-newsletter-columns`, `s15-09-tiled-half-newsletter-1col`,
`s15-10-tiled-half-inbox`.
