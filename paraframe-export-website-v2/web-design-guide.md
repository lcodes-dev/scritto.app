## Tokens  (the page's CSS variables, e.g. --line, --mute)

| Role                 | Token | Value |
|----------------------|-------|-------|
| Text, primary fill   |       | #201d19 |
| Secondary text       |       | #6f685e |
| Placeholder, icons   | --mute | #a59d91 |
| Edges, dividers      | --line | 1px rgb(80 55 25 / 0.102) |
| Page / sunken        |       | #ebe4da page; #f8f5f0 sunken and badges |
| Good / warn / bad / info |   | Tinted fills #e5f1e9 (good), #edf0fb (info), #f3ecfa; text #2e573d good, #9a5b00 warn, #cf4a40 bad, #2f49b8 info/links; only for status and counts |
| Account and avatar colours (red #e5484d, blue #2f6bff, grey #8b8d98, purple #7048e8, green #2b8a3e, orange #e67700) | | Identify a mail account or person only (dots, initials avatars) |

- Radii: 4–5px small things (badges, tags), 50% for avatars and dots; the rest are in Surfaces.
- Type: Geist (Geist Mono for ⌘K keys and times, Newsreader serif for rare accents), weights 400, 500, 600. 44px/46px titles (the day headline), 20px/22px headings, 13.5px/20px body, 12.5px/17px small text. Tracking -0.04px throughout.
- Controls: 34px by default, 33px for sidebar rows; small buttons (`b sm`) are smaller. Icons 15px (17px for larger), 24px-viewBox line paths, unmarked custom set.
- Spacing: sidebar padding 12px 10px, content panels edge to edge in a column, 10px between rows, 8–10px between sections: the usual, not a scale.
- Dark: page #0c0b0a, cards and active rows #1f1d1a, sidebar rgb(25 23 21 / 0.859), sunken and badges #161513; text #f1ece5, secondary #a69e93, muted #6f685f; edges 1px rgb(255 240 220 / 0.078); info text #aebcf6, bad text #ef7a6f; focus #6f8cf0.

## Surfaces

| Surface | Fill | Edge | Shadow | Radius |
|---------|------|------|--------|--------|
| Card    | #fffdf9 | 1px solid rgb(80 55 25 / 0.102) | 0 1px 1px 0 rgb(70 45 15 / 0.039), 0 8px 24px -14px rgb(70 45 15 / 0.22) | 16px |
| Control | #fffdf9 | 1px solid rgb(80 55 25 / 0.102) | 0 1px 1px 0 rgb(70 45 15 / 0.039) | 9px |
| Sidebar | rgb(243 238 230 / 0.859) | right 1px solid rgb(80 55 25 / 0.102) | none | 0 |

- Focus: 2px solid #3d5bd6, offset 2px.

## Layout  (scritto.app, the website)

- This board is the scritto.app website, not the app: marketing pages (home, features, pricing, download), sign-in, and a small signed-in account area (licences, feature requests, support). Same warm identity as the app: beige page, white-ish cards, brown-tinted edges.
- Marketing pages: a top bar with the logo (the Paper icon, a drop-cap serif S on stacked paper cards, at 28-32px, beside "Scritto" set in Newsreader 600), a few text links (Features, Pricing, Download), "Sign in" as a ghost link and "Download" as the one primary button. Content in a centred column about 1120px wide; generous vertical rhythm between sections (96-128px on desktop).
- Headlines: Newsreader 600 (or its italic 500 for a word of emphasis), large on marketing pages (56-72px hero, 36-44px section titles), tight leading, warm near-black #201d19. Body stays Geist.
- Product imagery: show the app itself, as a desktop window in a soft card with the window dots, not stock photos or illustrations of people. The app's Today view is the hero.
- Footer: logo, short line ("Made for Mac and Linux. Buy once, yours to keep."), link columns, contact@scritto.app.
- Account pages: a narrower 720-880px column, the same top bar with the account menu instead of Download, content in cards like the app's settings.
- Narrow (390px): top bar collapses to logo + menu button; sections stack; screenshots crop rather than shrink to illegibility.
- Dark: use the Dark values in Tokens; cards #1f1d1a on #0c0b0a, never pure black or cool grey.

## Parts

| Part | Use it for |
|------|------------|
| Outline button (#fffdf9, 1px edge, 9px radius, soft shadow) | Search and secondary actions, square 34px icon variant for compose |
| Ghost nav row (no fill, 9px radius, icon + label + count) | Sidebar navigation; the active row becomes a raised white card |
| Primary small button (`b sm pri`) | The main row action, e.g. Reply |
| Segmented switch (`seg sm`) | Switching a view, e.g. Week / Month |
| Filter chip (`fchip`, icon + label + chevron) | Narrowing a list by From, Date or attachment |
| Count badge (`n`, `n hot`) | Number of items beside a nav row or section; the hot one highlights Today |
| Tag (translucent brown fill rgb(110 80 40 / 0.09), 5px radius) | Status labels such as Archive |
| Key badge (#f8f5f0, 1px edge, 5px radius) | Keyboard shortcuts like ⌘K |
| Round avatar (28px, coloured, white initials, inset ring 0 0 0 1px rgb(0 0 0 / 0.059)) | The person on a row |
| Section label (`sg`, small icon + title + count) | Heading inside a card |

## Words

Sentence case; sections are short nouns ("Needs you", "To reply", "Connections"). Buttons are a single verb (Reply, Done, Tomorrow, Event), and snooze options are plain time words. Warm, human greeting ("Good morning, Lorenzo"), and counts phrased naturally ("17 things need you"). Dates as "Thursday 3 December" and ranges as "30 Nov – 6 Dec 2026", times 24-hour ("11:30", "17:00"), relative as "2 h", "In 1 hour", "1 day". Keyboard hints shown with ⌘ glyphs.


Website voice: calm, plain, first-hand. Short sentences. Talk about what it does for you ("Your mail, on your computer. Even offline."), never hype ("revolutionary", "AI-powered"). No Windows anywhere. Price is one payment, no subscription.

## Don't  (what you will reach for by default)

- No cool greys or pure white: surfaces are warm (#fffdf9, #f8f5f0) and edges are brown-tinted, not neutral.
- No heavy drop shadows: depth is a 1px soft shadow, with the 24px soft lift only on cards and the active nav row.
- No coloured buttons beyond the one small primary; blue is for focus and links, red only for errors.
- No stroked-box icon sets of other families: keep the thin 24px line icons at about 15px.

## Brand assets

Copied from the product as they are. Use them exactly.

### Fonts

The product's own font files. Put these rules at the top of a frame's <style> block, then use the families as the guide says.

~~~~css
@font-face { font-family: Geist; font-style: normal; font-weight: 400; font-display: swap; src: url("/assets/9b6f5ff45b278c744b5f379a2c4ecbaf858a842b8eaf82ac8d21b699ca16c608.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: Geist; font-style: normal; font-weight: 500; font-display: swap; src: url("/assets/9b6f5ff45b278c744b5f379a2c4ecbaf858a842b8eaf82ac8d21b699ca16c608.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: Geist; font-style: normal; font-weight: 600; font-display: swap; src: url("/assets/9b6f5ff45b278c744b5f379a2c4ecbaf858a842b8eaf82ac8d21b699ca16c608.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: Geist; font-style: normal; font-weight: 700; font-display: swap; src: url("/assets/9b6f5ff45b278c744b5f379a2c4ecbaf858a842b8eaf82ac8d21b699ca16c608.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: "Geist Mono"; font-style: normal; font-weight: 500; font-display: swap; src: url("/assets/320720dea18b96358327f57b97a243cd7a4016dd03b783de6123f729ac98f2a1.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: Newsreader; font-style: italic; font-weight: 500; font-display: swap; src: url("/assets/fe65f59a337809f2045ab68da309d4d8b26a1eb637de4dc366a96b557f46ecac.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }

@font-face { font-family: Newsreader; font-style: normal; font-weight: 600; font-display: swap; src: url("/assets/01817351be3edfc1714fe6d60ddea6a22a169a5ebd033b50c7f9495e5d9c386a.woff2") format("woff2"); unicode-range: U+0-FF, U+131, U+152-153, U+2BB-2BC, U+2C6, U+2DA, U+2DC, U+304, U+308, U+329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD; }
~~~~
