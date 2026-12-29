# Our copy of Blood's `ui`

This is `pkg/ui` of Blood 0.0.26 (MIT, `LICENSE`, with the work of others in `THIRD-PARTY-NOTICES.md`), copied with `tools/copy-ui.py`, because its Linux side lacks things
Scritto needs and Blood takes no outside changes. The copy came in as it was, in a commit of its own, so this shows
what we changed since:

```sh
git diff $(git log --format=%h --grep '^Copy ui from Blood' -1):blood/ui HEAD:app/ui
```

Keep changes here small and leave its style as it is. Anything that can live in Scritto's own packages goes there.

## Move to a newer Blood

1. Save the difference above as a patch. (The folder `app` was called `blood` until 29 December 2026. After the next copy, both
   sides of the command are `app/ui`.)
2. Remove `app/ui` but for this file, run `tools/copy-ui.py` with the new source, and commit that alone with a
   message that starts with "Copy ui from Blood".
3. Apply the patch with `git apply --3way`, and drop what Blood has since built itself.
