# Our own renderer for emails

Scritto draws emails with a lean renderer of our own, written in Blood, instead of a browser engine. Lorenzo chose it on
26 December 2026.

## Rules

- **It learned from Crypt, the email app by Blood's makers, which has no licence.** So none of its code comes in: no copying, no
  translating, no borrowed names or file layout. Don't have its source open while working on the renderer.
- The renderer reads and draws. It never fetches anything, runs a script or opens a file, and its package asks for no
  such rights (`caps: []`). Remote images stay the job of `core`, only when the person asks.

## Why it can stay small

Every email is simplified:

- One font family and one text size for the whole email. Only headings, code and sub/superscript differ. So
  the sender's fonts, sizes and line heights are ignored.
- The sender's backgrounds and background images go. Only a small coloured box, under 120 points high, keeps its
  colours.
- Text takes the app's colours in light and dark, and coloured text is made lighter or darker to be readable.
- No scripts, forms, frames, video or SVG.

What remains is mostly text, links, pictures, lists, and tables inside tables.

## Design

One package, `emailpage`, whose public parts are in `page.blood`. Each step takes plain data and gives plain data, so each is tested
without a window.

| Step | In | Out | Based on |
|---|---|---|---|
| 1. Parse | The email's HTML | Tree of elements | A port of Go's `x/net/html` (BSD licence), with its html5lib tests |
| 2. Clean | Tree | Tree with only what is allowed | The Go app's `html_mail.go` |
| 3. Prepare | Tree | Tree with quotes folded, plain addresses made links, searched words and linked passages marked | `email_quotes.go`, `email_body.go` |
| 4. Style | Tree, page width | Style of each element | CSS cascade, for the properties below |
| 5. Recolour | Styles, app theme | Styles in the app's colours | `emailInAppColors` |
| 6. Lay out | Styles, text widths, page width | Boxes and lines with their places, and the email's height | CSS 2 |
| 7. Draw | Places | `ui` rectangles, pictures and text | |
| 8. Ask | Places, a point or a range | Link, picture, letter; selected text; rectangles to highlight | |

- Text widths come from a service that the app connects to `ui`. Tests connect a fixed one, so they give the same
  numbers everywhere.
- Steps 1 to 3 run once for an email. A change of theme repeats from 5, a change of width from 4 when it crosses
  a `@media` limit and otherwise from 6.
- An email is recoloured by the size a coloured box has on the page. So step 5 needs one layout before it; colours don't change
  sizes, so that layout stays valid.
- Folded quotes, the selection and the hovered link belong to the conversation page, not to the renderer.

**Limits.** An email can be made to hang an app. Nodes, nesting, table columns and style rules each have a
maximum, and layout counts its work. Past a limit, the email is shown as plain text with a line that says so.

## CSS

| | Works | Not yet |
|---|---|---|
| Selectors | Element, class, id, inside, child, lists | Attribute, `:first-child` and similar |
| Rules | `style` attributes, `<style>`, `!important`, `@media` with widths | |
| Boxes | `display` block, inline, inline-block, none and table; width, height, max and min; margin, padding, border, rounded corners | Floats (also `align="left"` on pictures), simple flex, `text-indent` |
| Text | Colour, bold, italic, underline, strike, alignment, `white-space`, letter case | Right-to-left text |
| Tables | Tables in tables, `colspan`, percent and fixed widths, `cellpadding`, `cellspacing`, `align`, `valign`, `rowspan`, joined borders | |
| Pictures | Embedded ones, stated or own size, never wider than the page | |
| Other | Lists, quotes, headings, lines, code | |

What isn't in the table is ignored, as a browser ignores CSS it doesn't know.

`ui` draws all fills first, then pictures, then text, whatever order they are given in. A fill can't cover a picture.

## Tests

`emailpage/samples/` has twelve emails written by us, from a short personal one to a hostile one with deep nesting and thousands of
rules. `cleaned` and `folded` are what the Go app made of them, which the tests compare with. `page_tests.blood` has eleven more
hostile emails.

```sh
cd app
blood test --release emailpage
```

## Results

Measured in December 2026 against the Go app's page in a browser engine, at 700 and 380 points wide:

- All 970 lines of the samples break at the same word as in Chromium, and 956 of 960 as in the Mac's WebKit.
- Text, boxes and borders have the same colours, in light and dark.
- A newsletter of nested tables takes about 3 ms, and well under 1 ms for another width.
- Hostile emails end within about 100 ms, as plain text when they pass a limit.

Different on purpose from what a browser would do:

- A table that asks for more than the page's width becomes as wide as the page.
- The sender's `body` background goes, so that text can be read in dark mode.
- A picture that isn't there is a small outlined sign and its description.

The tools for that comparison (`emailviewer` and `emailpage/compare`) were deleted once it was done. They are in the history, last
in eb89bb2.
