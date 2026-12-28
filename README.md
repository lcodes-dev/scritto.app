# Scritto

A desktop mail, calendar, to-do and notes app, and the scritto.app website that sells its licences.

Scritto is open source, under the [GPLv3](LICENSE). There are two ways to get it:

- **Build it yourself, for free.** The steps are below. Your own build opens with the
  [licence code for local builds](#a-licence-for-local-testing), which costs nothing.
- **Buy the ready-made app** on [scritto.app](https://scritto.app), once it is out: signed, with automatic updates and
  sign-in to other services already set up. That pays for the work on Scritto.

- `blood/` the app, in [Blood](https://blood-lang.org). More in [blood/PLAN.md](blood/PLAN.md).
- `go/` the first version of the app, which the one in Blood follows (Go module `scritto`,
  native UI with [MyGo](https://mygo.run), no cgo).
  `go/cmd/scritto` is the app, `go/cmd/scritto-mcp` the bridge Claude Code and Codex start.
  More in [go/PORT.md](go/PORT.md). The [`go` branch](https://github.com/lcodes-dev/scritto.app/tree/go) has it on its own.
- `server/` the website and licence server (one Go binary with SQLite). More in
  [server/README.md](server/README.md).

## Build it

You get the whole app. Mail works with an app password from your provider. Signing in to Google Calendar, Microsoft,
GitHub, Linear or Todoist in the browser needs client ids of your own, in `.env.local`.

On a Mac with Apple Silicon, macOS 15 or newer, Xcode's command line tools and [mise](https://mise.jdx.dev):

```sh
mise install
(cd blood && blood pkg fetch)
blood/packaging/mac/build-local.sh build
open build/Scritto.app
```

On Ubuntu or Debian (x86-64). The first script installs Blood and what it needs:

```sh
blood/tools/setup-linux.sh
(cd blood && blood pkg fetch)
blood/packaging/linux/package.sh build
```

That makes an archive in `build/`. Unpack it and run its `install.sh`.

The rest of this page is about the Go app and the website.

## What you need for the Go app

- Go 1.27.4 or newer (`go version`). Everything else comes through `go mod download`.
- macOS for the Mac build (it signs the app with `codesign`).
- On Linux, GTK 4.14+ and WebKitGTK 6.0: `sudo apt-get install -y libgtk-4-dev libwebkitgtk-6.0-dev`.
- `.env.local` at the repo root with the sign-in client ids (`SCRITTO_GOOGLE_CLIENT_ID`,
  `SCRITTO_GOOGLE_CLIENT_SECRET`, …). It is not in git. Without it the app still builds, but
  Google and Microsoft sign-in won't work.

## Start the project locally

The local app checks licences against the local server on port 8000, so start the server first.

### 1. The website and licence server

```sh
cd server
cp .env.example .env        # first time only
go run . key:generate       # first time only, writes APP_KEY into .env
go run . migrate
go run .
```

It serves http://localhost:8000 (health check: http://localhost:8000/up). With `MAIL_MAILER=log`
emails go to the log instead of being sent.

### 2. The app (macOS)

```sh
cd go
./tools/build-mac-local.sh
open build/darwin-arm64/Scritto.app
```

The script removes the previous build, builds `build/darwin-<arch>/Scritto.app` with the client ids
from `.env.local`, the test licence key and `http://localhost:8000` as licence server, and puts
`scritto-mcp` beside the app's executable. Use `build/darwin-amd64` on an Intel Mac.

The app keeps its mail in `~/Library/Application Support/app.scritto.go/profile`. To try it without
touching that, point it at another folder:

```sh
SCRITTO_PROFILE=/tmp/scritto-try ./build/darwin-arm64/Scritto.app/Contents/MacOS/Scritto
```

### A licence for local testing

Local builds aren't release builds, so they check licences with the built-in test key (an Ed25519 seed
of 32 bytes of `0x07`). For the local server's trial codes to open the app too, set
`LICENCE_SIGNING_KEY=BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc` in `server/.env`. This code is signed
with that key, works on any computer, never ends, and opens only local builds:

```
eyJmb3IiOiJMb2NhbCB0ZXN0IGxpY2VuY2UifQ.0PMk-O4Bi6jqSWGwEN9flJIhsYoFwhWe7rJMA-TrUxzHfZoQ0ptfWYYYcYmtdLwvlQob8DyTkkdfQsu9TyIVDg
```

In Scritto, open **Licence** (the welcome page, or the trial days in the sidebar), paste it into
**Licence key** and press Return. The app checks a code with a dot in it by itself, without the
server. It then shows as licensed to "Local test licence".

Two other ways to get licensed locally:

- **Start the free trial** asks the local server for a 7-day code for this computer.
- A Creem licence key goes through the local server to Creem, so it needs `CREEM_API_KEY` and
  `CREEM_PRODUCT_ID` in `server/.env` (test-mode values from https://test-api.creem.io).

### The app on Linux

```sh
cd go
go run ./cmd/scritto
```

The profile is `$XDG_DATA_HOME/app.scritto.go/profile` (`~/.local/share/...`) unless
`SCRITTO_PROFILE` is set.

## Test locally

CI (`.github/workflows/ci.yml`) runs the same three checks in `go/` and in `server/`. Run them before
pushing:

```sh
cd go          # or: cd server
test -z "$(gofmt -l .)"    # formatting
go vet ./...
go test ./...
```

`gofmt -w .` fixes formatting. Narrower runs while working:

```sh
cd go
go test ./core                       # one package
go test ./core -run TestName         # one test
go test -race ./core ./imap ./mailmessage
go test -run '^$' -bench ScreenReads ./core    # screen read timings on 60,000 demo messages
staticcheck ./...                    # if installed: go install honnef.co/go/tools/cmd/staticcheck@latest
```

Sync and sending are tested against fake IMAP, SMTP, JMAP, CalDAV and licence servers, so no real
account is needed. The MCP server listens on another port in tests, so they can run while Scritto
is open.

Screenshots of every page, in light and dark, to check the UI by eye:

```sh
cd go
SCRITTO_SCREENSHOTS=/tmp/scritto-shots go test ./screens -run TestTakeScreenshots
```

## Licence

Copyright © 2026 Lorenzo Cattaneo. Scritto is free software: you can use, change and share its code under the
[GNU General Public License, version 3](LICENSE). It comes without any warranty.

- The name "Scritto" and the app icons aren't part of that: [TRADEMARK.md](TRADEMARK.md) says how you can use them.
- [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists the work of others in Scritto, with its licences.
