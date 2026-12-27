# What Scritto does with the rest of the desktop

Notifications, passwords, links and choosing files are in `ui/desktop`. The clipboard and dropped files are in `ui`,
from `ui/window/transfer.blood` on. The app uses them in `scrittoapp/outside.blood`.

- `run.sh` tries every part of `ui.desktop` against stand-ins for the desktop's services and GNOME's real keyring.
- `window.sh APP OUT` copies, pastes and drags between the composer and other programs, with real keys and a real
  mouse, on X11. With `--wayland` it does so on Wayland, in Sway.
- `../../packaging/linux/package.sh OUT` makes the Linux archive.

## Linux: working since 2026-12-27

| What | How |
|---|---|
| Choosing files | The desktop's own dialog, through its portal. Without a portal the composer says to drag files instead |
| Notifications, and pressing one | `org.freedesktop.Notifications` |
| Passwords | The Secret Service: GNOME Keyring or KWallet. It can wait for the person, so call it away from the window's thread |
| One Scritto at a time, `mailto:` links | The first one owns `app.scritto.blood` on the session bus. A second start hands over its link and stops |
| Opening links and files, showing a file in its folder, the number on the icon | `xdg-open`, `org.freedesktop.FileManager1`, the launcher signal of Ubuntu and KDE |
| Copying and pasting | Text with its formatting as HTML, pictures as PNG, and files |
| Dropping files | Pictures dropped on the text go in it, everything else is attached |

## Not done

- A mail link opens its email but doesn't bring the window forward.
- Attached files, and emails from links, only show: `core`'s drafts have to keep them. Presses on notifications have to open
  what they are about.
- The composer takes the place of the page. In the Go app it has a window of its own, so there a link never replaces an
  email that is being written.
- Copying more than about 16 MB at once to an X11 app.

## To try on a Mac

Written without a Mac, so expect mistakes: `open_file`, `start` and `poll_opened` in `ui/desktop/mac/desktop_mac.m`; the clipboard's
other types and dropped files in `ui/mac/shell_mac.m` (look for "Scritto's, not Blood's").

- Copy formatted text to and from Mail, Pages and a browser. Paste a screenshot and a file from the Finder.
- Drop a picture on the text, and a PDF beside it.
- Choose files: the dialog is asked for from another thread than the window's.
- With the app in a bundle: a `mailto:` link, while it runs and while it doesn't; a notification and pressing it.
