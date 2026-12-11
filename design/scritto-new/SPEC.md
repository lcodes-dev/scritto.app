# Spec: decided changes

Agreed with Lorenzo on 11 December 2026. The frames named here are in `frames/`.

## Kept from today's app

- A calm single column of cards, never three panes. Plain bordered buttons; only the confirm button (Send, Save, Add, Let in) is filled with the theme accent.
- Six themes: Paper, Night, Sage, Harbour, Clay, Lilac. Each comes in light and dark, except Night, which is always dark. Paper light is the default.

## Shell

- The sidebar is 220px wide. Page titles start at x=252 (Newsreader 600, 28px). The content column is 800px wide and centred (x 350 to 1150 in a 1280px window).
- At the top of the sidebar is a "Capture or go to… ⌘K" button (a button, not a field) next to the compose button. ⌘K is the only global search. Fields inside pages say "Filter …" and filter only the list on screen.
- Sidebar counts are plain numbers, right-aligned on one edge, with no pills. Today's count is in the accent colour. The selected row is a raised tone with no pill, and its count stays aligned with the others.
- No bundle rows in the sidebar.
- No white "nothing selected" panes. Empty states sit on the page background (see `spam-empty`).

## Mail list toolbar: typed filters

Frames: `inbox`, `inbox-typing-a-filter`, `inbox-unread-on`, `account-inbox-unread-on`, `inbox-filtering-by-date`, `spam-empty` and the theme Inbox frames.

The toolbar has one row:
1. A wide filter field with a funnel menu on the left. The placeholder is "Filter inbox… try from:anna or is:unread". In an account it reads "Filter this account…".
2. An Unread toggle: an envelope icon with the unread count, and a dot when there is unread mail.
3. A Mail | Done | Spam segmented switch.

Behaviour:
- Typing shows a suggestion dropdown grouped by kind (People, Dates, and so on). ↑/↓ moves through it, ↵ applies the highlighted suggestion, and the funnel menu lists every filter you can use.
- An applied filter becomes a removable tag inside the field ("from: anna ×"). Backspace in an empty field removes the last tag.
- Turning Unread on adds an `is:unread` tag. Removing the tag turns Unread off. This works the same in Inbox and in each account.
- Keys: `from:`, `to:`, `is:unread`, `has:attachment`, `before:`, `after:`, `on:`.
- Dates: the field accepts natural dates in English and Italian at least (more languages are welcome):
  - "1 dec", "1 december", "1 dicembre", "dec 1"
  - "today", "yesterday", "last week", "last month", "this year"
  - a year ("2017"), and a month with a year ("march 2024")
  - with prefixes: `before:1 dec`, `after:last month`, `before:2026`
  A plain date means that day. A plain period (a week, month or year) means that whole period. A date without a year means the most recent one. Typing "1 dic" suggests "1 December 2026 · on that day", "after:1 dec · since 1 December" and "before:1 dec · until 1 December", with a hint line "Try: last week · last month · 2017 · 1 dicembre · before:2026".

## Bundles

Frames: `inbox`, `account-inbox-unread-on` and the theme Inbox frames.

- At the top of every mail list (Inbox and each account) there are two cards side by side, Newsletters and Notifications, each half of the column (with a 12px gap). They are scoped to that view.
- Each card shows the icon, the name and the total count, then a pill on the right filled with the accent ("5 new"). When nothing is new it shows a muted "All read".
- Below that are the latest unread emails, one per line, as "Sender · subject", each cut short with an ellipsis. It shows up to 3 lines, fewer if they don't fit. Both cards are always the same height.
- The whole card can be clicked and opens the bundle (`newsletters-bundle`).

## New senders

- A single row under the bundles: "1 new sender · PayPal waiting to be let in", with a Review button. It opens `new-senders`.

## To-do and Notes

Frames: `to-do`, `to-do-open`, `notes`, and the notes `note-esc-in-to-do` and `note-esc-in-notes`.

- Notes works like To-do: one centred list grouped by date (Today, This week, Earlier), with a "Filter notes" field.
- Clicking an item expands it in place inside the list, with its editor, links and actions. There is no separate pane.
- **Esc** closes the open item and goes back to the list with nothing focused or selected. The list keeps its scroll position, and ↑/↓ then starts again from the top.

## Conversation

- Frames: `conversation` and `conversation-find` (find in the thread). The chat-style layout was tried and dropped.

## Calendar

- Today's column is tinted. Past days are not greyed out (`calendar`).

## Light themes: depth from tone

- Light themes get their depth from five tones of one hue, the way the dark themes do. There is no white and no shadow (only a faint shadow on floating popovers and the ⌘K palette).
- From deepest to lightest: sidebar, page, secondary (pills, bundle cards, hover), main card, then selected sidebar row and controls.
- The tokens for each theme are in the "Light look" table in `design-guide.md`. The dark tokens are unchanged.

## Stale lines in design-guide.md

- It says the sidebar is 214px and the column about 690px. It is now 220px and 800px.
- It shows a toolbar with "People, Date, Attachment chips". These are replaced by the typed filter field.
- It shows bundles as "two buttons". These are now the two cards described above.
