# Improvements and things that need Lorenzo

## Needs Lorenzo

- **Google sign-in verification.** Create the Google Cloud project for Scritto, set up the OAuth consent screen with the
  `https://mail.google.com/` scope, and submit it for restricted-scope verification. Until it is verified, up to 100
  test users can sign in. Make a "Desktop app" OAuth client and build the app with its id and secret in
  `SCRITTO_GOOGLE_CLIENT_ID` and `SCRITTO_GOOGLE_CLIENT_SECRET` (for desktop clients Google doesn't treat the secret as
  secret). Without them the Gmail choice says sign-in isn't available in this build. Scopes used:
  `https://mail.google.com/` and `email`. Google Calendar also needs `https://www.googleapis.com/auth/calendar`
  (and the CalDAV API turned on) in the same project.
- **Microsoft sign-in (Outlook).** Register the app in Microsoft Entra as a public client ("Mobile and desktop
  applications", redirect `http://127.0.0.1`, any port), for personal and work accounts, with the delegated
  permissions `IMAP.AccessAsUser.All`, `SMTP.Send`, `offline_access`, `openid` and `email`. Build with its id in
  `SCRITTO_MICROSOFT_CLIENT_ID`. Sending uses `smtp-mail.outlook.com`; check it with a work (Microsoft 365) account
  too, which may need `smtp.office365.com` and SMTP sign-in turned on by its admin.
- **Answering invitations with a Gmail account.** Accept, Maybe and Decline on an invite email send the organizer an
  iCalendar REPLY by email and put the meeting in the calendar (or take it out). Google Calendar usually adds
  invitations sent to Gmail by itself, and may tell the organizer itself when the answer changes there. Try it with a
  real invite to the Gmail account: check the organizer gets one answer (not two) and that Google Calendar shows the
  answer. If Google keeps "no answer", answer through the Google Calendar API too.
- **Apple signing and notarization (M6).** A Developer ID certificate and an App Store Connect API key for `notarytool`.
- **Bundle model on real mail.** Mail the headers don't settle is read by multilingual-e5-small (MIT licence,
  about 100 languages), the 118 MB quantized ONNX from `Xenova/multilingual-e5-small` on Hugging Face plus its
  17 MB tokenizer, run with `tract` on the CPU (about 15 ms an email). Scritto downloads it as soon as the licence
  is approved on the first start, checks both files' SHA-256, and Settings › Filtering shows its state. It sorted 31 of 31 test
  emails in 9 languages right; watch it on your own inbox, and tell me what it bundles wrongly. If Hugging Face
  ever changes the files, the SHA-256 check refuses them: host a copy on the releases repository then.
- **Try Proton Mail Bridge.** Hidden until then: turn on `PROTON_MAIL_SUPPORT` in `blood/core/build_settings.blood` first, and name it on the website again after. Scritto reaches Bridge on 127.0.0.1 ports 1143 (IMAP) and 1025 (SMTP), with STARTTLS
  when Bridge's greeting offers it, accepting Bridge's own certificate since nothing leaves the computer. It was
  only tested against our own test servers: check it with a real Proton account, and with Bridge's SSL mode.
- **Try Fastmail.** Hidden until then: turn on `FASTMAIL_SUPPORT` in `blood/core/build_settings.blood` first, and name it on the website again after. Fastmail accounts now sync over JMAP with an API token (Settings, Privacy & Security, API
  tokens, with mail and sending access). It was only tested against our own test server: add a real account,
  read, archive and send once. Fastmail accounts added before this used IMAP and must be added again.
- **GitHub Actions billing.** Since 5 December, 04:13 Rome time, CI jobs don't start: GitHub says recent payments failed or the
  spending limit is reached (Settings, Billing and plans). macOS runners cost ten times Linux minutes, so you may
  want the macOS job only on demand.
  Older runs are now cancelled when a newer push comes.
- **Licences on Creem, through scritto.app.** The site in `server/` (Laravel Go, one binary with SQLite) follows
  the Paraframe design: marketing, pricing and download pages (version and sizes read from the newest GitHub
  release), buying on Creem's own checkout page with no account (the thank-you page shows the code), sign-in by
  emailed link with the buyer's email, the Licences page (codes, computers, Deactivate, Receipt opens Creem's
  customer page), feature requests with areas, statuses and votes, support mail to contact@scritto.app, Terms,
  Privacy and a 404 page. The app sends the licence key once to `scritto.app/api/activate-licence`, which
  activates it on Creem for that computer and answers with a signed licence code the app checks offline. Another
  year ($24) and the move to Lifetime ($25) extend the same licence, and a refund made by hand in Creem turns it off or
  puts it back. To set up:
  - In Creem, make the four products, the webhook and the API key that `server/README.md` lists.
  - Make a licence key pair once, with `go run . licence:new-key` in `server/`. Give the public key to releases as
    `SCRITTO_LICENCE_PUBLIC_KEY` and the signing key to the site as `LICENCE_SIGNING_KEY`. Keep the signing key
    in a password manager.
  - In AWS SES, verify the scritto.app domain and make an access key that may only send email.
  - Deploy the site on Coolify as `server/README.md` describes (Dockerfile build, a persistent volume for
    `/app/storage`, the environment variables). Try it first with `CREEM_API_ADDRESS=https://test-api.creem.io`
    and Creem's test keys. An older database is upgraded when the container starts.
  - Feature request statuses (Under review, Planned, In progress, Shipped, Not planned) and the version one
    shipped in (`shipped_in`) are changed in the database for now: `sqlite3 storage/scritto.sqlite "update feature_requests set status='Planned' where id=3"`.
  - Licences show under the email they were bought with. A key that the site has no purchase for isn't activated: the app
    is told to try again later, and the error is logged.
  - The 7-day trial: on first start the app asks `scritto.app/api/start-trial` for a trial code tied to the
    computer (a hash of its hardware id), signed like licence codes and ending after 7 days; the server gives
    each computer one trial, so reinstalling doesn't restart it. Licence codes from a key are tied to the
    computer too, so a copied code doesn't open Scritto elsewhere. A computer deactivated on the Licences page
    keeps its code until Scritto is reinstalled there (the app never calls home after activating).
  - The app doesn't use two things the site has for it: `updates_until` in the code, the date updates end, and
    `POST /api/refresh-licence`, which gives a new code after another year or the move to Lifetime and says when the
    licence was refunded or the computer removed. Until it does, "Scritto picks up the new date by itself" isn't true.
  - Emailing a download link from a phone is still missing, and `dispute.created` from Creem does nothing yet.
  - To try the trial and licences without scritto.app: run the site locally (`cd server && ./app`, with
    `LICENCE_SIGNING_KEY=BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc`, the debug builds' test key) and build
    the app with `SCRITTO_LICENCE_SERVER=http://localhost:8000`.
  - Left out of the design on purpose: the Checkout and Card declined pages (Creem's hosted checkout does both),
    the .deb and .rpm downloads (releases have the Mac zip and the AppImage), the download progress bar (the
    browser shows it), comment counts and names on feature requests (there are no comments, and emails stay
    hidden).
  - Codes made by hand: `go run . licence:sign "Name"` in `server/`, with `LICENCE_SIGNING_KEY` set.
  - Search engines: once live, add scritto.app to Google Search Console and Bing Webmaster Tools and submit
    `https://scritto.app/sitemap.xml`. The social card is `server/public/social-card.png` (1200 × 630).
- **Releases.** The release workflow built the Rust app and went with it. One for the Go app (`mygo build` for
  the Mac and Linux, signing, notarizing, publishing on `lcodes-dev/scritto-releases`, and updates) is still to be
  written. It will need the same secrets as before: `RELEASES_TOKEN`, the Developer ID certificate
  (`MACOS_CERTIFICATE_P12`, `MACOS_CERTIFICATE_PASSWORD`, `MACOS_SIGNING_IDENTITY`), the App Store Connect API key
  (`APPLE_API_KEY_P8`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER`), `LINUX_SIGNING_GPG_KEY`,
  `SCRITTO_LICENCE_PUBLIC_KEY`, and the Google and Microsoft sign-in ids.
- **AUR and Flathub.** `packaging/aur` has the PKGBUILD for `scritto-bin` (it installs a desktop entry that
  makes Scritto the mail app for `mailto:` links), and `packaging/flatpak` the manifest for Flathub. Both take
  the release archive; set its checksum from `SHA256SUMS` before publishing. Publishing needs your AUR and
  Flathub accounts. They still use the Rust app's id, `app.scritto.mail`; the Go app's is `app.scritto.go`.
- **`scritto-mcp` in releases.** The Go app's build puts `scritto-mcp` next to the app's program; the release
  workflow, once written, should keep it there.
- **Try reply drafts with the real Claude Code and Codex.** When a to-do made from an email is done, Scritto runs
  `claude -p … --allowedTools mcp__scritto__…` or `codex exec --ephemeral --skip-git-repo-check …` (whichever was
  used last) to draft the reply. It was tested with our own bridge only. Check that an app started from the Dock
  finds `claude` and `codex` (the Mac gives apps a short PATH, so `~/.local/bin` may be missing), and whether
  Codex asks to approve MCP tools in `exec` mode.

## To improve later

- **App icon choice.** Settings offers Paper (built in), Plum and Green. On a Mac the Dock shows the chosen icon only
  while Scritto is open; Finder, Launchpad and the closed app keep Paper, because changing the bundle's icon would
  break its signature. On Linux the icon is saved in the person's own icon folder, so docks and launchers show it,
  some only after the next login; the Flatpak can't write there and keeps Paper.

- Invitations: Today and Calendar still offer Add (no answer sent) for invites that ask for an answer; the email's
  card has Accept, Maybe and Decline. Not done yet: a note with the answer, proposing a new time, answering one
  occurrence of a repeating meeting, answering without telling the organizer, and showing others' answers to the
  person's own meetings.
- The MCP server always uses port 47823. If another app holds it, the server doesn't start and the Claude Code and
  Codex page doesn't say so yet. It answers with plain JSON (no event stream), which current MCP clients accept.
- Note lines starting with "TODO:" become to-dos, but the editor shows them as plain text; the design shows them
  as checklist items with a green "to-do" tag, which needs a custom mark in the note editor.

- Mail links on the Mac. NSH keeps `mailto:` for the system and won't let an app claim it, so on the Mac Scritto
  can't be the default mail app yet. Linux works through the installer's desktop entry (`x-scheme-handler/mailto`)
  and the launch arguments. Needs NSH to let mail apps claim `mailto:` (worth asking Longbridge).

- JMAP accounts ask for news every minute. Fastmail's push (an event source on the session) would make new mail
  arrive at once, like IMAP IDLE does.
- Links in emails open in the browser through the web view's refused-navigation event, whose `url` field is missing
  from NSH's TypeScript types. Checked in code on Linux; confirm on the Mac.
- Inbox rows are drawn as separate rows, not inside one rounded card as in the prototype.
- Motion: pages and the email view switch instantly; add the short slide-up for an opening email.
- Images: only `src` and `background` attributes are loaded on request; images in CSS (`url(...)` in style
  attributes) stay blocked. Loaded images are fetched again each time the email is opened (no cache yet).
- Sync: a change the server refuses five times is marked failed and dropped silently; the message then differs from
  the server until it changes again. Show failed changes somewhere.
- Sync: Gmail's All Mail and other large folders are fully downloaded on the first sync (the vault keeps everything).
  Show progress for the first sync, and download the newest mail first across folders.
- Sync: other folders than the inbox are checked when the inbox has news or every 25 minutes.
- Accounts can't be removed yet (planned with settings in M6), and their sync can't be paused.
- Later stays on this computer: it isn't saved to the server, so another app still shows the email in the inbox. When
  a conversation comes back, it moves to the top of the inbox and Today, but no system notification is shown yet.
- Brand logos (BIMI) are shown when the provider's DMARC check passed. The logo's certificate (VMC) isn't checked, and
  logos are looked up once per domain and never refreshed.
- Blocking a sender only hides their mail in Scritto; nothing is moved or deleted on the server.
- Later has no search or filter chips yet.
- Emails are written and sent as plain text. No formatting, inline images or HTML signatures yet.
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
- Reminders, to-do reminders and event alerts are shown as system notifications only while Scritto runs. Follow-up and
  Later returns still have none.
- To-dos and reminders stay on this computer (no sync with other apps or devices).
- Bundles: the guess is made when a message arrives; mail saved before bundles existed stays in the inbox.
- Unsubscribing by email sends it from the account the newsletter came to, without Undo. A list that only offers a
  web page opens it in the browser, and Scritto can't tell whether it worked.
- Notes: a passage selected in an email is quoted in the new note, but the email does not keep it highlighted.
  Reading the selection was checked on Linux only; check the Note button with a selection on a Mac.
- Notes: to-dos from a note's lines have no day until one is set in To-do; notes can't be pinned to a day yet.
- Connections sign in with a token the person makes (no browser sign-in), and import into To-do only: Linear cycle
  ends and GitHub milestones in the calendar, and hiding GitHub's notification emails about imported items, are
  still to do.

## Go port: decided later

- **Unsent drafts.** A draft closed without Send or Discard is kept, but no page lists it. A composer nobody typed in
  is discarded when it closes. A place that lists unsent drafts is a product decision.
- **Update check.** The Go build has no update check yet; the Rust app has one. Belongs to the Go release work.
- **IMAP without CONDSTORE.** Each changed folder still runs `UID SEARCH ALL`. When the folder's message count
  equals the saved count plus the new UIDs, nothing left and the search could be skipped; that needs the second
  round to search only the new UIDs, and a fake-server test proving a departure is still noticed.
- **Filter popover at 60,000 messages.** Typing a person's name reads the choices on every key (about 110 ms
  each on the cloud box). Reading after a typing pause would keep typing smooth.
- **One time parser.** Later (`later_times.go`) and ⌘K and to-dos (`typed_dates.go`) still read typed times on
  their own. Later understands words the other doesn't ("tonight", "1/3", "2026-12-24", and "in 2 days" keeping
  the time of day), so sharing `readTypedWhen` would mean teaching it those, which changes what ⌘K and to-do
  titles take as a date. Worth doing only if both should understand the same words.
