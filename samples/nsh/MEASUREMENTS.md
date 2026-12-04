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
