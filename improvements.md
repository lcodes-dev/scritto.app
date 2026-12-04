# Improvements and things that need Lorenzo

## Needs Lorenzo

- **Google sign-in verification.** Create the Google Cloud project for Scritto, set up the OAuth consent screen with the
  `https://mail.google.com/` scope, and submit it for restricted-scope verification. Until it is verified, up to 100
  test users can sign in. The app needs the client id once it exists.
- **Microsoft sign-in (Outlook, M2).** Register the app in Microsoft Entra for IMAP/SMTP with OAuth.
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
