# Scritto website: Paraframe board export (v2, final)

Exported 7 December 2026 from the board "Scritto website": https://paraframe.app/boards/01m97tetqwngykmvvegz9tw987
This replaces the earlier export (files without the `web-` prefix): build from these files only.

## Files

Per frame: `web-NN-<name>.html` (the frame as Paraframe stores it), `.png` (full-page screenshot, 1x) and `.conversation.md` (every prompt Lorenzo gave and the designer's reply).
Fonts and the logo are `web-asset-<hash>.*` beside the HTML (relative paths), so each HTML opens on its own. Fraunces is loaded from Google Fonts in the HTML; self-host it from `app/assets/fonts/Fraunces.ttf` in the repo.
`web-design-guide.md` is the board's design guide. App screens shown on the pages are built in HTML/CSS inside each frame (no screenshot images).

| File | Frame | Paraframe ref | Size |
|---|---|---|---|
| web-01-home-page | Home page | frame:2txok0nnbz | 1280×7723 |
| web-02-features-page | Features page | frame:b3ys0606lf | 1280×9360 |
| web-03-pricing-page | Pricing page | frame:vz237u2ctd | 1280×3700 |
| web-04-download-page | Download page | frame:a4m348arfs | 1280×3140 |
| web-05-download-page-download-started | Download page, download started | frame:7qr85gat23 | 1280×2502 |
| web-06-checkout | Checkout | frame:844ojongwh | 1280×2080 |
| web-07-checkout-card-declined | Checkout, card declined | frame:c9k7egdi4g | 1280×1745 |
| web-08-thank-you-licence-code | Thank you, licence code | frame:eds33mhxqj | 1280×1824 |
| web-09-sign-in | Sign in | frame:aztzcp0r5o | 1280×1510 |
| web-10-sign-in-check-your-email | Sign in, check your email | frame:56x96pq6p2 | 1280×1222 |
| web-11-sign-in-link-expired | Sign in, link expired | frame:wbqcai1uie | 1280×1343 |
| web-12-licences | Licences | frame:mcp8jlmoox | 1280×1597 |
| web-13-licences-no-licence-yet | Licences, no licence yet | frame:emvjl49gpb | 1280×1305 |
| web-14-feature-requests | Feature requests | frame:wlrfifh2k2 | 1280×2577 |
| web-15-feature-requests-new-request | Feature requests, new request | frame:4wqjhusgon | 1280×2055 |
| web-16-support | Support | frame:ijw8x7tcsx | 1280×2248 |
| web-17-support-message-sent | Support, message sent | frame:k9931pp582 | 1280×1771 |
| web-18-terms-of-service | Terms of service | frame:bxucewhebs | 1280×5185 |
| web-19-privacy-policy | Privacy policy | frame:qs8q8fddp5 | 1280×4969 |
| web-20-page-not-found | Page not found | frame:bi75x8xd5t | 1280×1021 |
| web-21-home-page-narrow | Home page, narrow | frame:pypdubs4hm | 390×9255 |

## What Lorenzo changed since the first board

- **New visual direction.** He explored several Home directions (bold colour, theme-based, warm palette, copy variants) and approved "the hub of your day": deep sage top bar and hero, cream and #ede3d2 bands alternating, at most one dark Night band, Fraunces headings (about 54px for sections, a muted italic second phrase), Geist body, ink primary buttons on light bands and gold on dark ones. The earlier Newsreader/beige look is gone.
- **New story.** Scritto is one hub for mail, to-dos, notes, calendar and issues from GitHub, Jira and Linear, all linked to each other. The local offline archive and having no server are the supporting proof. Offline you can browse and search the archive and read tasks, notes and calendar; sending and replying need a connection (never claim offline replies).
- **Home** now goes: hero with theme switcher, "One email, and everything it touches" (linked issues, to-do, note, event), calendar/tasks, every account in one archive, "No server in between" (Night band), six themes (Paper, Night, Sage, Harbour, Clay, Lilac), pricing (49 EUR once), FAQ, closing download band, footer with Terms and Privacy. A Themes link is in the top bar.
- **All pages redone** in that style: Features, Pricing (free to try, then buy), Download, Thank you, Sign in, Licences, Feature requests, Support.
- **Full flows and states added:** download started, checkout (email for the licence code, card, country, Italian VAT, Pay 49 EUR), card declined, sign-in check-your-email, sign-in link expired, licences with no licence yet, new feature request, support message sent.
- **New pages:** Terms of service, Privacy policy, 404, and a 390px phone Home page.
- **Removed:** the old frames and the dark/narrow variants of Pricing and Download (only Home has a phone version now; there is no dark page).

## Placeholders to confirm before launch

- Download page shows version 2.4.1 with made-up sizes; the rest of the site has no version. Use the real release.
- Checkout says "our payment provider": it is Creem (Creem's hosted checkout may replace this page entirely).
- Privacy policy and terms: the company name, Milan address and VAT number are invented; data retention periods (10 years purchases, 2 years support, 14 days update-check logs) are placeholders.
- Price 49 EUR, 3 computers per licence, 14-day refund carried over from before.
- Licences page footer still says "Sign in" under Account while signed in.
