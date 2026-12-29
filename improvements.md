# What is left for the app

What is left for the website and the licence server is in the README of its own repository, `lcodes-dev/scritto-server`.

## Needs Lorenzo

- **Google Calendar sign-in.** It asks for the calendar only; Gmail uses an app password. Google has to verify the app before
  more than 100 people can connect a calendar.
- **Microsoft sign-in (Outlook).** The app is registered. Until Lorenzo joins Microsoft's partner program and adds the Partner One ID,
  many companies need their admin's approval. Sending uses `smtp-mail.outlook.com`; check it with a work (Microsoft 365) account
  too, which may need `smtp.office365.com` and SMTP sign-in turned on by its admin.
- **Answering invitations with a Gmail account.** Accept, Maybe and Decline on an invite email send the organizer an
  iCalendar REPLY by email and put the meeting in the calendar (or take it out). Google Calendar usually adds
  invitations sent to Gmail by itself, and may tell the organizer itself when the answer changes there. Try it with a
  real invite to the Gmail account: check the organizer gets one answer (not two) and that Google Calendar shows the
  answer. If Google keeps "no answer", answer through the Google Calendar API too.
- **Apple signing and notarization.** A Developer ID certificate and an App Store Connect API key for `notarytool`.
- **Bundle model on real mail.** Mail the headers don't settle is read by multilingual-e5-small (MIT licence,
  about 100 languages), the 118 MB quantized ONNX from `Xenova/multilingual-e5-small` on Hugging Face plus its
  17 MB tokenizer, run on the CPU (about 35 ms an email). Scritto downloads it on the first start, checks both files' SHA-256, and Settings › Filtering shows its state. It sorted 31 of 31 test
  emails in 9 languages right; watch it on your own inbox, and tell me what it bundles wrongly. If Hugging Face
  ever changes the files, the SHA-256 check refuses them: host a copy on the releases repository then.
- **Try Proton Mail Bridge.** Hidden until then: turn on `PROTON_MAIL_SUPPORT` in `app/core/build_settings.blood` first, and name it on the website again after. Scritto reaches Bridge on 127.0.0.1 ports 1143 (IMAP) and 1025 (SMTP), with STARTTLS
  when Bridge's greeting offers it, accepting Bridge's own certificate since nothing leaves the computer. It was
  only tested against our own test servers: check it with a real Proton account, and with Bridge's SSL mode.
- **Try Fastmail.** Hidden until then: turn on `FASTMAIL_SUPPORT` in `app/core/build_settings.blood` first, and name it on the website again after. Fastmail accounts now sync over JMAP with an API token (Settings, Privacy & Security, API
  tokens, with mail and sending access). It was only tested against our own test server: add a real account,
  read, archive and send once. Fastmail accounts added before this used IMAP and must be added again.
- **Try reply drafts with the real Claude Code and Codex.** When a to-do made from an email is done, Scritto runs
  `claude -p … --allowedTools mcp__scritto__…` or `codex exec --ephemeral --skip-git-repo-check …` (whichever was
  used last) to draft the reply. It was tested with our own bridge only. Check that an app started from the Dock
  finds `claude` and `codex` (the Mac gives apps a short PATH, so `~/.local/bin` may be missing), and whether
  Codex asks to approve MCP tools in `exec` mode.

## Before the first release

- **A release workflow:** builds for the Mac and Linux, signing, notarizing, publishing on `lcodes-dev/scritto-releases`. Release
  builds need `IS_RELEASE`, `LICENCE_PUBLIC_KEY` and the sign-in ids in `app/core/build_settings.blood`, and `scritto-mcp` next to the
  app's program. The version is in `app/packaging/version.txt`.
- **Updates.** The app doesn't look for updates yet, and the privacy page says that it does so on GitHub.
- **The date updates end.** The site gives `updates_until` in the licence code, and `POST /api/refresh-licence` gives a new code after
  another year, the move to Lifetime or a refund. The app uses neither yet, so "Scritto picks up the new date by itself" isn't true,
  and a refund doesn't turn off a computer that is already activated.
- **Building it yourself needs no key,** the site says, but builds from source still ask for a licence after the trial.
- **What the site offers to download:** a signed Mac app, a Linux build, and `brew install --cask scritto`. Packages for the AUR and
  Flathub can follow; drafts for older builds are in `packaging/` on the `go` branch.
- **What to say about Blood** before selling: its makers call it early and pre-alpha.

## To improve later

These were written for earlier versions. Check first whether they are still true.

- **App icon choice.** Settings offers Paper (built in), Plum and Green. On a Mac the Dock shows the chosen icon only
  while Scritto is open; Finder, Launchpad and the closed app keep Paper, because changing the bundle's icon would
  break its signature. On Linux the icon is saved in the person's own icon folder, so docks and launchers show it,
  some only after the next login; the Flatpak can't write there and keeps Paper.
- Invitations: Today and Calendar still offer Add (no answer sent) for invites that ask for an answer; the email's
  card has Accept, Maybe and Decline. Not done yet: a note with the answer, proposing a new time, answering one
  occurrence of a repeating meeting, answering without telling the organizer, and showing others' answers to the
  person's own meetings.
- Note lines starting with "TODO:" become to-dos, but the editor shows them as plain text; the design shows them
  as checklist items with a green "to-do" tag, which needs a custom mark in the note editor.
- JMAP accounts ask for news every minute. Fastmail's push (an event source on the session) would make new mail
  arrive at once, like IMAP IDLE does.
- Images: only `src` and `background` attributes are loaded on request; images in CSS (`url(...)` in style
  attributes) stay blocked. Loaded images are fetched again each time the email is opened (no cache yet).
- Sync: a change the server refuses five times is marked failed and dropped silently; the message then differs from
  the server until it changes again. Show failed changes somewhere.
- Sync: Gmail's All Mail and other large folders are fully downloaded on the first sync (the vault keeps everything).
  Show progress for the first sync, and download the newest mail first across folders.
- Later stays on this computer: it isn't saved to the server, so another app still shows the email in the inbox. When
  a conversation comes back, it moves to the top of the inbox and Today.
- Brand logos (BIMI) are shown when the provider's DMARC check passed. The logo's certificate (VMC) isn't checked, and
  logos are looked up once per domain and never refreshed.
- Blocking a sender only hides their mail in Scritto; nothing is moved or deleted on the server.
- The To, Cc and Bcc fields don't suggest people yet; addresses are typed as `Name <address>, ...`.
- A sent copy is put in the server's Sent folder for iCloud, Fastmail and other IMAP accounts; Gmail and Outlook keep
  their own. If that copy fails, the email is only in Scritto's Sent.
- Attachments are kept inside the database while the email is a draft; very large files make it grow until sent.
- Calendars: repeating events and changed single repeats are shown, but can only be changed in the app they come from.
  Repeat rules with parts other than interval, count, until, weekdays, month days and months show only the first one.
- Calendars: when an event changed both here and on the server, the server's version wins.
- Calendars: events are kept from a year back to two years ahead. Time zones with Windows names (from Outlook
  invitations) are read as local time.
- Calendars: there are no Outlook (Microsoft 365) calendars yet; they need Microsoft Graph instead of CalDAV.
- Calendars: events can't be dragged or resized in the week; times are changed in the event panel.
- Reminders, to-do reminders and event alerts are shown as system notifications only while Scritto runs.
- To-dos and reminders stay on this computer (no sync with other apps or devices).
- Unsubscribing by email sends it from the account the newsletter came to, without Undo. A list that only offers a
  web page opens it in the browser, and Scritto can't tell whether it worked.
- Notes: to-dos from a note's lines have no day until one is set in To-do; notes can't be pinned to a day yet.
- The to-do field drops the time: "Call Anna tomorrow 10" becomes "Call Anna 10". ⌘K reads it right. A to-do takes only a day, so this
  needs a decision first.
- **One time parser.** Later (`later_times.blood`) and ⌘K and to-dos (`typed_dates.blood`) read typed times on their own. Later
  understands words the other doesn't ("tonight", "1/3", "in 2 days" keeping the time of day). Worth joining only if both should
  understand the same words.
- **IMAP without CONDSTORE.** Each changed folder still runs `UID SEARCH ALL`. It could be skipped when the folder's message count
  equals the saved count plus the new ones, with a test that a departure is still noticed.
