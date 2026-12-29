# Scritto

A desktop mail, calendar, to-do and notes app.

Scritto is open source, under the [GPLv3](LICENSE). There are two ways to get it:

- **Build it yourself, for free.** The steps are below. Your own build never asks for a licence.
- **Buy the ready-made app** on [scritto.app](https://scritto.app), once it is out: signed, with automatic updates and
  sign-in to other services already set up. That pays for the work on Scritto.

- `app/` the app, in [Blood](https://blood-lang.org). More in [app/README.md](app/README.md).
- `brand/` the app icons.

The scritto.app website, which sells licences, has its own private repository.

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

That makes `build/Scritto.AppImage`. Open it, or run it with `--install` to have it in your list of apps.

## Make a release

[app/packaging/README.md](app/packaging/README.md) says how the downloads are made and signed, and how the app updates itself.

## Try the trial and the licence

Only the ready-made app has them: it is built with `LICENCE_PUBLIC_KEY` in `app/core/build_settings.blood`. To work on that
part, build with the test key (an Ed25519 seed of 32 bytes of `0x07`) and a licence server on your own computer:

```sh
app/packaging/mac/build-local.sh build --licence
```

On Linux, `app/packaging/linux/package.sh build --licence` does the same. This code is signed
with the test key, works on any computer and never ends. Such a build takes it as a licence key, without a server:

```
eyJmb3IiOiJMb2NhbCB0ZXN0IGxpY2VuY2UifQ.0PMk-O4Bi6jqSWGwEN9flJIhsYoFwhWe7rJMA-TrUxzHfZoQ0ptfWYYYcYmtdLwvlQob8DyTkkdfQsu9TyIVDg
```

## Licence

Copyright © 2026 Lorenzo Cattaneo. Scritto is free software: you can use, change and share its code under the
[GNU General Public License, version 3](LICENSE). It comes without any warranty.

- The name "Scritto" and the app icons aren't part of that: [TRADEMARK.md](TRADEMARK.md) says how you can use them.
- [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists the work of others in Scritto, with its licences.
