# Improvements and things that need Lorenzo

## Needs Lorenzo

- **Google sign-in verification.** Create the Google Cloud project for Scritto, set up the OAuth consent screen with the
  `https://mail.google.com/` scope, and submit it for restricted-scope verification. Until it is verified, up to 100
  test users can sign in. Make a "Desktop app" OAuth client and build the app with its id and secret in
  `SCRITTO_GOOGLE_CLIENT_ID` and `SCRITTO_GOOGLE_CLIENT_SECRET` (for desktop clients Google doesn't treat the secret as
  secret). Without them the Gmail choice says sign-in isn't available in this build. Scopes used:
  `https://mail.google.com/` and `email`.
- **Microsoft sign-in (Outlook).** Register the app in Microsoft Entra as a public client ("Mobile and desktop
  applications", redirect `http://127.0.0.1`, any port), for personal and work accounts, with the delegated
  permissions `IMAP.AccessAsUser.All`, `SMTP.Send`, `offline_access`, `openid` and `email`. Build with its id in
  `SCRITTO_MICROSOFT_CLIENT_ID`.
- **Apple signing and notarization (M6).** A Developer ID certificate and an App Store Connect API key for `notarytool`.
- **License shop (M6).** Where licenses are sold (Lemon Squeezy, Paddle or similar) and the signing key used to check
  license codes offline.
- **nsh on your Mac.** The app pins NSH 0.8.1: `brew upgrade longbridge/tap/nsh` (or the install script with
  `NSH_VERSION=v0.8.1`).

## To improve later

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
