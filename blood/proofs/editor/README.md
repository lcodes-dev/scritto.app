# Proof 4, the cloud half: the text editor

**Passed on 27 December 2026.** Bold, a list, a checkbox, undo, paste and an accented letter work in one text, in a
real window on Linux with real keys and the mouse.

The editor is `blood/richtext` (text, editing, line layout, HTML and notes, without a window) and `blood/richtextview`
(drawing and input). This folder only has a window around it.

```sh
cd blood
blood test richtext
blood build proofs.editor.main -o /tmp/editor
proofs/editor/try.sh /tmp/editor /tmp/pictures          # and again with --dark
```

`try.sh` types and clicks on a virtual screen, checks the saved HTML after each step, and takes pictures.

## Still to check on the Mac

- Accents from a held key and from dead keys, and Japanese or Chinese input. The caret's place is already passed on
  (`set_ime_cursor`), but only a Mac shows whether the choices appear beside it.
- Shortcuts with Cmd and Option, and that Option with a letter still types its sign.
- How the text looks next to the Go app.

## Known limits

- A right click doesn't reach the page, so there is no menu on the text.
