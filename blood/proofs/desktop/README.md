# What Scritto does with the rest of the desktop

Notifications, passwords, links and choosing files are in `ui/desktop`. The clipboard and dropped files are in `ui`,
from `ui/window/transfer.blood` on. The app uses them in `scrittoapp/outside.blood`.

- `run.sh` tries every part of `ui.desktop` against stand-ins for the desktop's services and GNOME's real keyring.
- `window.sh APP OUT` copies, pastes and drags between the composer and other programs, with real keys and a real
  mouse, on X11. With `--wayland` it does so on Wayland, in Sway.
- `forward.sh APP PROFILE OUT` checks that a mail link opens an email in front of the other windows, on X11 or `--wayland`.
- `composers.sh APP PROFILE OUT` writes two emails side by side in their own windows, with real keys, and closes them in every way.
- `../../packaging/linux/package.sh OUT` makes the Linux archive.

## Linux: working since 2026-12-27

| What | How |
|---|---|
| Choosing files | The desktop's own dialog, through its portal. Without a portal the composer says to drag files instead |
| Notifications, and pressing one | `org.freedesktop.Notifications` |
| Passwords | The Secret Service: GNOME Keyring or KWallet. It can wait for the person, so call it away from the window's thread |
| One Scritto at a time, `mailto:` links | The first one owns `app.scritto.blood` on the session bus. A second start hands over its link and stops |
| Opening links and files, showing a file in its folder, the number on the icon | `xdg-open`, `org.freedesktop.FileManager1`, the launcher signal of Ubuntu and KDE |
| The app icon chosen in Settings | Saved in the person's own icon folder, where desktops look first |
| Copying and pasting | Text with its formatting as HTML, pictures as PNG, and files |
| Bringing the window forward | `_NET_ACTIVE_WINDOW` on X11, an activation token on Wayland. The desktop decides: some only mark the window as asking for attention |
| Dropping files | Pictures dropped on the text go in it, everything else is attached |

## Not done

- Copying more than about 16 MB at once to an X11 app.

## On a Mac

First `packaging/mac/build-local.sh OUT`, which makes "Scritto Blood.app" beside the Go app. In the
cloud, `blood build scrittoapp.main --dev --target macos-arm64 --emit ir -o /tmp/mac.ll`
checks that the Blood code compiles for the Mac.

Tried on 28 December 2026, with made-up mail: it all compiles, Objective-C too, the window opens, and a `mailto:` link opens an email in a window
of its own in the running app. The rest was written without a Mac and is still to try:

- several windows in one program: each email has its own (`scrittoapp/windows.blood`)
- `bring_forward`, `open_file`, `start`, `poll_opened` and `set_app_icon` in `ui/desktop/mac/desktop_mac.m`
- the clipboard's other types and dropped files in `ui/mac/shell_mac.m`: look for "Scritto's, not Blood's"

What to try:

- Copy formatted text to and from Mail, Pages and a browser. Paste a screenshot and a file from the Finder.
- Drop a picture on the text, and a PDF beside it.
- Choose files: the dialog is asked for from another thread than the window's.
- With the app in a bundle: a `mailto:` link, while it runs and while it doesn't; a notification and pressing it.
