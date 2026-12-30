# Scritto

A local-first desktop app for mail, calendars, to-dos, and notes, for Mac (Apple Silicon, macOS 15 or newer) and Linux (x86-64). Your mail, calendars, to-dos, and notes stay on your own computer.

Scritto is currently pre-release (`0.1.0`). The [scritto.app](https://scritto.app) website is live with a coming-soon page; ready-made downloads are not available yet.

Scritto is open source under the [GPLv3](LICENSE). There are two ways to get it:

- **Build it yourself, for free.** The steps are below. Your own build never asks for a licence.
- **Buy the ready-made app** on [scritto.app](https://scritto.app), once it is out: signed, with automatic updates and sign-in to other services already set up. That pays for the work on Scritto.

## What it does

- **Mail:** Works with Gmail, iCloud, Outlook, and standard IMAP/SMTP accounts. Draws HTML emails with its own renderer and sorts mail into bundles locally using an on-device model downloaded on first start.
- **Calendars:** Syncs with CalDAV and Google Calendar.
- **To-dos, notes, and integrations:** Keeps to-dos and notes locally, and connects to GitHub, Jira, Linear, and Todoist.
- **AI draft replies:** Drafts replies with Claude Code, Codex, or Apple Intelligence (on Mac, macOS 26 or newer).
- **Local MCP server:** Includes `scritto-mcp` so tools like Claude Code and Codex can talk to Scritto on the same computer.
- **Themes:** Seven themes (Paper, Sage, Harbour, Lilac, Blood, Git, and Cutout) in light and dark modes.
- **Updates and crash reports (ready-made app only):** Signed automatic updates from GitHub releases, and opt-in crash reports that are only sent if you choose to send one after a crash. Builds you make from source write errors to the terminal and send nothing.

Scritto is written in [Blood](https://blood-lang.org) (currently pinned to `0.0.28`), with SQLite and OpenSSL 3.5 compiled into the app for TLS connections, password storage, and licence checks.

## Repository layout

- `app/` — the desktop app in [Blood](https://blood-lang.org). See [app/README.md](app/README.md) for the package layout, technical choices, and what has not been tested yet.
- `brand/` — the app icons.
- `mise.toml` — pins the Blood compiler version (`0.0.28`).

The `scritto.app` website and licence server are kept in a separate private repository.

The first version of the app, written in Go, is on the [`go` branch](https://github.com/lcodes-dev/scritto.app/tree/go).

## Build it

You get the whole app. Mail works with an app password from your provider. Signing in to Google Calendar, Microsoft, GitHub, Linear, or Todoist in the browser requires your own client IDs in `.env.local`. Both build scripts download and compile OpenSSL 3.5 from source (with SHA-256 verification) automatically.

### macOS

Requires Apple Silicon, macOS 15 or newer, Xcode Command Line Tools, and [mise](https://mise.jdx.dev):

```sh
mise install
(cd app && blood pkg fetch)
app/packaging/mac/build-local.sh build
open build/Scritto.app
```

### Linux

Tested on Ubuntu and Debian (x86-64). The first script installs the pinned Blood version (`0.0.28`), Clang 19, `wgpu-native`, and system dependencies, builds OpenSSL, and runs checks:

```sh
app/tools/setup-linux.sh
(cd app && blood pkg fetch)
app/packaging/linux/package.sh build
```

This creates `build/Scritto.AppImage`, which runs on systems with glibc 2.38 or newer (such as Ubuntu 24.04, Debian 13, and Fedora 39). Run it directly, or pass `--install` to add it to your application launcher (`--remove` uninstalls it).

## Releases

[app/packaging/README.md](app/packaging/README.md) explains how `Scritto.dmg`, `Scritto.AppImage`, and `updates.txt` are built, signed, and notarized, and how the ready-made app updates itself.

## Test the trial and licence

Only the ready-made app includes the trial and licence check: it is built with `LICENCE_PUBLIC_KEY` in `app/core/build_settings.blood`. To work on that part, build with the test key (an Ed25519 seed of 32 bytes of `0x07`) and a local licence server:

```sh
app/packaging/mac/build-local.sh build --licence
```

On Linux, `app/packaging/linux/package.sh build --licence` does the same. The following code is signed with the test key, works on any computer, and never expires. A `--licence` build accepts it without a server:

```
eyJmb3IiOiJMb2NhbCB0ZXN0IGxpY2VuY2UifQ.0PMk-O4Bi6jqSWGwEN9flJIhsYoFwhWe7rJMA-TrUxzHfZoQ0ptfWYYYcYmtdLwvlQob8DyTkkdfQsu9TyIVDg
```

## Licence

Copyright © 2026 Lorenzo Cattaneo. Scritto is free software: you can use, change, and share its code under the [GNU General Public License, version 3](LICENSE). It comes without any warranty.

- The name "Scritto" and the app icons are not covered by the GPLv3: [TRADEMARK.md](TRADEMARK.md) explains how you may use them.
- [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists third-party code, fonts, libraries, and logos used in Scritto, along with their licences.
