# Scritto (as built, Go app)

Scritto is a calm desktop mail app on the Mac: one hub for mail, to-dos, notes and calendar. Screens are 1280 × 860 desktop windows. Every new screen is drawn for the theme it names; Paper light is the default.

## Principles (agreed with the owner, keep them)

- Calm, single column: content sits in one centred column of cards (about 690px wide in Inbox), never side-by-side panes of lists.
- Plain bordered buttons: card fill, 1px edge, 8px radius, 34px tall, medium text. No filled colourful buttons.
- The one exception is a confirm button (Send, Save, Add, Let in): filled with the theme's accent (primary) colour, with primary-foreground text.
- Six themes, each light and dark (Night is always dark): Paper, Night, Sage, Harbour, Clay, Lilac. A screen must work in all of them, so colour comes only from the tokens below.
- Warm, human words; sentence case; dates like "Friday 11 December", 24-hour times.
- Usability first: simple flows, clear hierarchy, refined visuals. Evolve what is there, don't reinvent it.

## Type

- Geist for everything; Newsreader (serif, 600) only for page titles ("Inbox", "Friday 11 December", 28px) and to-do/note titles.
- Body 14px; row titles 14px/600 when unread; secondary text 13px in muted-foreground; section labels 13px muted ("Today", "Now 5").
- Times in Geist Mono only on Today and in the agenda; Inbox times are Geist.

## Shell

- Sidebar 214px wide, sidebar fill, right edge 1px sidebar-border. Top: Search field (⌘K key badge) and a square compose button. Nav rows: Today (count badge filled with primary), Inbox (count), To-do, Calendar, Notes. Then "Accounts" with a coloured dot per account and its unread count. Bottom: Settings, and a status line "On this computer · works offline" with a green dot.
- Active nav row: sidebar-selected fill (a raised card) with a 1px edge.
- Main column: page title row (56px tall, 1px bottom border), then an optional toolbar row (filter field, People, Date, Attachment chips, and a Mail/Done/Spam segmented switch on the right), then content on the background colour.

## Surfaces

- Card: card fill, 1px border, radius 16, a very soft shadow. Rows inside are separated by 1px border lines.
- Controls: card fill, 1px border, radius 8.
- Avatars: 28px round, coloured, white initials.

## Theme tokens (light / dark)

| Token | Paper | Night | Sage | Harbour | Clay | Lilac |
|---|---|---|---|---|---|---|
| background | #EBE4DA / #0F0E0D | #0F0E0D | #DEE5D9 / #0D100D | #DDE3ED / #0D0F16 | #EDDDD1 / #110D0B | #E5DDEB / #100D14 |
| card | #FFFDF9 / #1F1D1A | #1F1D1A | #FCFDF9 / #1A211C | #FCFDFF / #1A1F2B | #FFFBF7 / #241B17 | #FEFCFF / #201B29 |
| foreground | #201D19 / #F1ECE5 | #F1ECE5 | #18291E / #E8F0E9 | #151F38 / #E9EDF7 | #2B1710 / #F6E9E2 | #221A2D / #EFE9F7 |
| muted-foreground | #6F685E / #A69E93 | #A69E93 | #536657 / #9AAA9D | #56617A / #9AA3B8 | #7A5A4C / #B49A8F | #6B5E78 / #A99DB8 |
| border | #EEE9E3 / #302D29 | #302D29 | #E1E7E0 / #2A332C | #E4E7EF / #2A2F3C | #EFE3DC / #362B26 | #EAE4EF / #302A3A |
| primary (accent) | #201D19 / #F1ECE5 | #F0A868 | #2E6B45 / #6FBF8A | #2F49B8 / #8197F2 | #C4532C / #EC8A63 | #6D45D9 / #A68BF5 |
| primary-soft | #EFE8DD / #2B2925 | #3C3025 | #DFEADC / #27392C | #E0E7F7 / #2A324B | #F6DFD1 / #422C22 | #E9E0F8 / #352D4A |
| sidebar | #F3EEE6 / #191715 | #191715 | #E7EEE2 / #151B16 | #E6ECF6 / #151924 | #F6E6DA / #1D1512 | #EEE6F4 / #1A1622 |

Status: ok #3A865A (dark #62B386), warn #BB7514 (#E2A64D), destructive #CF4A40 (#EF7A6F). Hover is the foreground at 5% opacity, selected at 9%.

## Don't

- No three-pane mail layout, no filled buttons other than the one confirm button, no cool greys in Paper, no new brand colours.


## Light look: depth from tone (decided 11 Dec 2026, replaces white cards)

Light themes get depth from five tones of one hue, like the dark themes: no white, no shadows (only a faint one on floating popovers and the ⌘K palette). Sidebar is the deepest tone, then page, then secondary cards/pills/hover, then main cards, then the lightest for the selected sidebar row and controls.

| Theme | Sidebar | Page | Secondary | Main card | Selected / controls | Edges (line / soft) | Accent |
|---|---|---|---|---|---|---|---|
| Paper | #DFD3C0 | #E9E1D6 | #F0EBE3 | #F6F3EE | #FAF8F5 | #DBD3C7 / #E7E2DA | #201D19 |
| Sage | #C6D9CA | #D9E5DB | #E5EDE7 | #F0F5F1 | #F6F9F6 | #CBD7CD / #DDE4DE | #2E6B45 |
| Harbour | #C0CBDF | #D6DCE9 | #E3E7F0 | #EEF1F6 | #F5F7FA | #C7CEDB / #DADEE7 | #2F49B8 |
| Clay | #E5C8BB | #ECDAD2 | #F2E6E1 | #F7F0ED | #FAF6F4 | #DECCC4 / #E9DDD8 | #C4532C |
| Lilac | #D1C3DC | #E0D7E7 | #EAE4EF | #F2EFF5 | #F7F6F9 | #D2C9D9 / #E1DBE6 | #6D45D9 |

## Shell decisions

- Sidebar top: a 'Capture or go to… ⌘K' button (not a field) plus compose. ⌘K is the only global search; fields in pages are 'Filter …' for the list on screen.
- Sidebar counts are plain, right-aligned on one edge; Today's in the accent. No pills. No bundle rows in the sidebar.
- Bundles: two buttons at the top of every mail list (Inbox and each account), scoped to that view.
- No white 'nothing selected' panes: empty states sit on the page background.
- Calendar tints today's column; past days are not greyed.
