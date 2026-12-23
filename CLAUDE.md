# Scritto on the `blood` branch

This branch ports Scritto from Go to [Blood](https://blood-lang.org/). `go/` stays as the reference.
Read `blood/PLAN.md` first. `reference/README.md` lists pictures of every page of the Go app, which the port has to match; the Paraframe exports aren't used. Commit and push all work, designs and plans to `blood`, never only to a Mac.

## Start a cloud session

A new session may open on another branch and has no Blood compiler. Run:

```sh
git fetch origin blood && git checkout -B blood FETCH_HEAD
blood/tools/setup-linux.sh
```

Do the checkout only in a fresh clone: it replaces a local `blood` branch.
Push with `git push origin blood`, and pull first, since several sessions may work on the branch.

The script installs the pinned Blood version, Clang 19, wgpu-native and a software Vulkan driver, then
compiles, tests and renders a small window. It is safe to run again. `--check` only runs the checks.

## Work with Blood

- Blood is new and changes often, so don't write it from memory. Use `blood guide`,
  and in `~/.blood/src/v<version>/`: `docs/guide/`, `examples/`, `pkg/` and `skills/`.
- See a page without a screen: `./app --headless-render page.png --frames 2`.
- On Linux, use Blood's `ui` package as a member of our workspace. As a fetched dependency it does not
  build there (https://github.com/anomalyco/blood/issues/229). `blood/tools/smoke/` shows how.
- The Mac app, signing, the Keychain and the look on macOS can only be checked on a Mac.
