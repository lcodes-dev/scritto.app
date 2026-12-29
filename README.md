# Scritto

A desktop mail, calendar, to-do and notes app, and the scritto.app website that sells its licences.

Scritto is open source, under the [GPLv3](LICENSE). There are two ways to get it:

- **Build it yourself, for free.** The steps are below. Your own build opens with the
  [licence code for local builds](#a-licence-for-local-testing), which costs nothing.
- **Buy the ready-made app** on [scritto.app](https://scritto.app), once it is out: signed, with automatic updates and
  sign-in to other services already set up. That pays for the work on Scritto.

- `app/` the app, in [Blood](https://blood-lang.org). More in [app/README.md](app/README.md).
- `server/` the website and licence server (one Go binary with SQLite). More in
  [server/README.md](server/README.md).
- `brand/` the app icons.

The first version of the app, in Go, is on the [`go` branch](https://github.com/lcodes-dev/scritto.app/tree/go).

## Build it

You get the whole app. Mail works with an app password from your provider. Signing in to Google Calendar, Microsoft,
GitHub, Linear or Todoist in the browser needs client ids of your own, in `.env.local`.

On a Mac with Apple Silicon, macOS 15 or newer, Xcode's command line tools and [mise](https://mise.jdx.dev):

```sh
mise install
(cd app && blood pkg fetch)
app/packaging/mac/build-local.sh build
open build/Scritto.app
```

On Ubuntu or Debian (x86-64). The first script installs Blood and what it needs:

```sh
app/tools/setup-linux.sh
(cd app && blood pkg fetch)
app/packaging/linux/package.sh build
```

That makes an archive in `build/`. Unpack it and run its `install.sh`.

## A licence for local testing

Local builds aren't release builds, so they check licences with the built-in test key (an Ed25519 seed
of 32 bytes of `0x07`). For the local server's trial codes to open the app too, set
`LICENCE_SIGNING_KEY=BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc` in `server/.env`. This code is signed
with that key, works on any computer, never ends, and opens only local builds:

```
eyJmb3IiOiJMb2NhbCB0ZXN0IGxpY2VuY2UifQ.0PMk-O4Bi6jqSWGwEN9flJIhsYoFwhWe7rJMA-TrUxzHfZoQ0ptfWYYYcYmtdLwvlQob8DyTkkdfQsu9TyIVDg
```

In Scritto, open **Licence** (the trial days in the sidebar), paste it into
**Licence key** and press Return. The app checks a code with a dot in it by itself, without the
server. It then shows as licensed to "Local test licence".

A Creem licence key goes through the local server to Creem, which needs the settings in
[server/README.md](server/README.md). The Mac build looks for the server at `http://localhost:8000`.

## Licence

Copyright © 2026 Lorenzo Cattaneo. Scritto is free software: you can use, change and share its code under the
[GNU General Public License, version 3](LICENSE). It comes without any warranty.

- The name "Scritto" and the app icons aren't part of that: [TRADEMARK.md](TRADEMARK.md) says how you can use them.
- [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists the work of others in Scritto, with its licences.
