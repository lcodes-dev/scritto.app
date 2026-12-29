# Scritto

- `app/`: the desktop app, in [Blood](https://blood-lang.org/). Read `app/README.md` first.
- The website and licence server are in the private repository `lcodes-dev/scritto-server`. The app shares with it the format of
  licence codes, the test key (`app/core/licence_tests.blood`) and three API calls. A change to one of these has to be made in both;
  "What the app and the server share" in its `README.md` lists them. The website also shows the build steps of this
  repository, so tell it when the folders or scripts in them change.
- `brand/`: the app icons. `improvements.md`: what is left to do for the app, and ideas.

Work goes to the `blood` branch. `main`, which visitors see, follows it: when work is finished, `git push origin blood:main`.
Commit and push all work and plans to `blood`, never only to a Mac.

The first version of the app, in Go, is on the `go` branch. Comments in `app/` that say "From go/core/…" name its files:
`git show origin/go:go/core/inbox.go`. Its pictures and the old designs were deleted; they are in the history, last in eb89bb2.

## Start a cloud session

A new session may open on another branch and has no Blood compiler. Run:

```sh
git fetch origin blood && git checkout -B blood FETCH_HEAD
app/tools/setup-linux.sh
```

Do the checkout only in a fresh clone: it replaces a local `blood` branch.
Push with `git push origin blood`, and pull first, since several sessions may work on the branch.

The script installs the pinned Blood version, Clang 19, wgpu-native and a software Vulkan driver, builds OpenSSL, then
compiles, tests and renders a small window. It is safe to run again. `--check` only runs the checks.

## Start on a Mac

`mise.toml` pins Blood, so `mise install` in this folder gets it. Then:

```sh
(cd app && blood pkg fetch)
app/packaging/mac/build-local.sh build
```

That makes `build/Scritto.app`. The sign-in ids come from `.env.local`; without it, only sign-in in the browser is missing. To try things without touching the person's own profile, start its
`Contents/MacOS/Scritto` with `--profile FOLDER --key-file FILE`. Run one `blood` build at a time: a second one stops the first.

## Work with Blood

- Blood is new and changes often, so don't write it from memory. Use `blood guide`,
  and in `~/.blood/src/v<version>/`: `docs/guide/`, `examples/`, `pkg/` and `skills/`.
- See a page without a screen: `./app --headless-render page.png --frames 2`.
- We use our own copy of Blood's `ui`, in `app/ui`: its `README.md` says what we changed. The other packages of Blood
  are fetched: run `blood pkg fetch` in `app/` first.
- Connections, the password file and the licence check use OpenSSL, compiled into the app: `app/tools/build-openssl.sh` builds it, once for each version, and every
  build or test that connects needs it. After changes to `openssl`, `connection` or `web`, run `app/proofs/mail/run.sh`.
- Dialogs, notifications, passwords, the clipboard and dropped files: `app/proofs/desktop/README.md`.
- The email renderer is `app/emailpage`. `app/EMAIL-RENDERER.md` says how it works.
- The pages are in `app/screens`. `app/PAGES.md` says how they work and how to look at them.
- A clickable guide explains each part of the app, with diagrams and tradeoffs: `app/guide/README.md` says how to build it again after changes.
- `app/answers` has answers of the Go version, which the tests compare with. When the app should answer differently now, change the test.
- After each task, check your code for duplicates (also of the other packages' helpers), needless complexity and dead code.
- Scritto is under the GPLv3. When you add code, a font or a library of someone else, check that its licence allows that,
  add it to `THIRD-PARTY-NOTICES.md`, and put its text in the packages with `app/packaging/copy-licenses.sh`.
- Downloads, updates and releases: `app/packaging/README.md`. The version is `VERSION` in `app/core/build_settings.blood`.
- GitHub tests and builds the app on Linux after each push to `main`: `.github/workflows/ci.yml`. It doesn't check the Mac app.
- The Mac app, signing, the Keychain and the look on macOS can only be checked on a Mac.

## Check the code after each task

When a task is complete, and before you report it, check that the code is well organized:

1. Run `app/tools/find-duplicates.py` (code and function names that are repeated, across packages) and `blood lint`.
2. Read what you wrote. Look for functions another package already has, code that nothing uses, and anything more complex than its job.
3. Fix it, then run the tests and compare the pictures (`app/scrittoapp/pictures.py`) with those from before your change. Not every repeat is a problem: the HTML parser repeats steps because the standard does.

If the fix is in a package another session is working on, tell that session first.
