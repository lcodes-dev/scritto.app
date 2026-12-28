# Scritto

Scritto was first written in Go, and is ported here to [Blood](https://blood-lang.org/). `go/` stays as the reference.

Work goes to the `blood` branch. `main`, which visitors see, follows it: when work is finished, `git push origin blood:main`.
The `go` branch keeps the Go app as it was.

Read `blood/PLAN.md` first. `reference/README.md` lists pictures of every page of the Go app, which the port has to match; the Paraframe exports aren't used. Commit and push all work, designs and plans to `blood`, never only to a Mac.

## Start a cloud session

A new session may open on another branch and has no Blood compiler. Run:

```sh
git fetch origin blood && git checkout -B blood FETCH_HEAD
blood/tools/setup-linux.sh
```

Do the checkout only in a fresh clone: it replaces a local `blood` branch.
Push with `git push origin blood`, and pull first, since several sessions may work on the branch.

The script installs the pinned Blood version, Clang 19, wgpu-native and a software Vulkan driver, builds OpenSSL, then
compiles, tests and renders a small window. It is safe to run again. `--check` only runs the checks.

## Start on a Mac

`mise.toml` pins Blood, so `mise install` in this folder gets it. Then:

```sh
(cd blood && blood pkg fetch)
blood/packaging/mac/build-local.sh build
```

That makes `build/Scritto.app`. The sign-in ids come from `.env.local`; without it, only sign-in in the browser is missing. To try things without touching the person's own profile, start its
`Contents/MacOS/Scritto` with `--profile FOLDER --key-file FILE`. Run one `blood` build at a time: a second one stops the first.

## Work with Blood

- Blood is new and changes often, so don't write it from memory. Use `blood guide`,
  and in `~/.blood/src/v<version>/`: `docs/guide/`, `examples/`, `pkg/` and `skills/`.
- See a page without a screen: `./app --headless-render page.png --frames 2`.
- We use our own copy of Blood's `ui`, in `blood/ui`: its `README.md` says what we changed. The other packages of Blood
  are fetched: run `blood pkg fetch` in `blood/` first.
- Connections, the password file and the licence check use OpenSSL, compiled into the app: `blood/tools/build-openssl.sh` builds it, once for each version, and every
  build or test that connects needs it. After changes to `openssl`, `connection` or `web`, run `blood/proofs/mail/run.sh`.
- Dialogs, notifications, passwords, the clipboard and dropped files: `blood/proofs/desktop/README.md`.
- The email renderer is `blood/emailpage`. `blood/EMAIL-RENDERER.md` says how to compare it with the Go page.
- The pages are in `blood/screens`. `blood/PAGES.md` says how to compare them with the Go app and which ones are done.
- A clickable guide explains each part of the app, with diagrams and tradeoffs: `blood/guide/README.md` says how to build it again after changes.
- When you port a Go function, compare its answers with Go's: see `blood/answers/package.blood`, and `blood/mailmessage` as the example.
- After each task, check your code for duplicates (also of the other packages' helpers), needless complexity and dead code.
- Scritto is under the GPLv3. When you add code, a font or a library of someone else, check that its licence allows that,
  add it to `THIRD-PARTY-NOTICES.md`, and put its text in the packages with `blood/packaging/copy-licenses.sh`.
- The Mac app, signing, the Keychain and the look on macOS can only be checked on a Mac.

## Check the code after each task

When a task is complete, and before you report it, check that the code is well organized:

1. Run `blood/tools/find-duplicates.py` (code and function names that are repeated, across packages) and `blood lint`.
2. Read what you wrote. Look for functions another package already has, code that nothing uses, and anything more complex than its job.
3. Fix it, then run the tests and the picture comparison again. Not every repeat is a problem: the HTML parser repeats steps because the standard does.

If the fix is in a package another session is working on, tell that session first.
