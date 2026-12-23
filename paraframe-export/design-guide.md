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

## Layout

- Shell: a desktop-app window with a 236px translucent warm sidebar on the left (window dots, brand, search plus compose, nav rows, accounts, settings at the bottom), and a main column with a header bar. Start from `<copy from="frame:h2ndlzzabg" select="aside.sb"></copy>`.
- Content: warm beige #ebe4da page, with content grouped in white-ish cards (#fffdf9) in a narrow centred column.
- Pages: Today/home, a greeting, big date headline and a count line, then labelled cards ("Needs you") of rows with avatar, sender, subject and time, with hover actions; start from the `.home` block of `frame:h2ndlzzabg`. Inbox, a header with title, search and filter chips over a card of message rows; start from `frame:xjf1zzxcua`. Calendar, a week view with a mini-month rail, view switch and event button in the header; start from `frame:lufl6xb9p9`.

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
