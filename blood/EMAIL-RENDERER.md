# Our own renderer for emails

Decided by Lorenzo on 26 December 2026: Scritto draws emails with a lean renderer of our own, written in
Blood. Crypt, the email app by Blood's makers, is the example to learn from.

**Settled: Lorenzo approved the first version on 26 December. It is built and passes.** See [Results](#results-of-the-first-version).

## Rules

- **Crypt has no licence, so none of its code comes in.** No copying, no translating, no borrowed names or file
  layout. While writing the renderer, don't have its source open: work from this file, the CSS and HTML
  standards, the Go app, and what a browser does.
- **The Go app is what it has to match,** not Gmail and not Crypt.
- The renderer reads and draws. It never fetches anything, runs a script or opens a file, and its package asks for no
  such rights (`caps: []`). Remote images stay the job of `core`, only when the person asks.

## Why it can stay small

The Go app already simplifies every email, and we keep that:

- One font family and one text size for the whole email. Only headings, code and sub/superscript differ. So
  the sender's fonts, sizes and line heights are ignored.
- The sender's backgrounds and background images go. Only a small coloured box, under 120 points high, keeps its
  colours.
- Text takes the app's colours in light and dark, and coloured text is made lighter or darker to be readable.
- No scripts, forms, frames, video or SVG.

What remains is mostly text, links, pictures, lists, and tables inside tables.

## What I learned from Crypt

I read its comments and parts of its code on 26 December. These are ideas and facts, and the design below is ours:

- A renderer for email alone works, also with `ui`, and selection can be part of it.
- Tables decide the result, because most designed emails are tables inside tables.
- Measure all text once. Then a new window width only needs arithmetic.
- Keep one list of what is on the page, and use it for drawing, clicks, selecting and copying alike.
- `ui` draws all fills first, then pictures, then text, whatever order they are given in. A fill can't cover a
  picture.
- Emails hold content twice, for wide and for narrow windows, and hide one. So `@media` and `display: none` matter
  from the start.

## Design

One package, `emailpage`, in `blood/emailpage/`. Each step takes plain data and gives plain data, so each is tested
without a window.

| Step | In | Out | Based on |
|---|---|---|---|
| 1. Parse | The email's HTML | Tree of elements | A port of Go's `x/net/html` (BSD licence), with its html5lib tests |
| 2. Clean | Tree | Tree with only what is allowed | `go/core/html_mail.go` |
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
- Go recolours by the size a coloured box has on the page. So step 5 needs one layout before it; colours don't change
  sizes, so that layout stays valid.
- Folded quotes, the selection and the hovered link belong to the conversation page, not to the renderer.

**Limits.** An email can be made to hang an app. Nodes, nesting, table columns and style rules each have a
maximum, and layout counts its work. Past a limit, the email is shown as plain text with a line that says so.

## CSS

| | First version | Later |
|---|---|---|
| Selectors | Element, class, id, inside, child, lists | Attribute, `:first-child` and similar |
| Rules | `style` attributes, `<style>`, `!important`, `@media` with widths | |
| Boxes | `display` block, inline, inline-block, none and table; width, height, max and min; margin, padding, border, rounded corners | Floats (also `align="left"` on pictures), simple flex, `text-indent` |
| Text | Colour, bold, italic, underline, strike, alignment, `white-space`, letter case | Right-to-left text |
| Tables | Tables in tables, `colspan`, percent and fixed widths, `cellpadding`, `cellspacing`, `align`, `valign`, `rowspan`, joined borders | |
| Pictures | Embedded ones, stated or own size, never wider than the page | |
| Other | Lists, quotes, headings, lines, code | |

What isn't in the table is ignored, as a browser ignores CSS it doesn't know.

## First version

It answers one question: is this good enough for real emails? It is a throwaway window that shows one email from
a file, plus the package, which is kept if it passes.

**Emails to test with.** Twelve, written by us and kept in `blood/emailpage/samples/`. No real mail and nothing
copied from a company:

1. A short personal email
2. A reply with a Gmail quote
3. A reply from Outlook, with its From and Sent lines
4. Plain text with links
5. A newsletter of nested tables, 600 points wide
6. A newsletter with `@media` rules and content that is hidden on wide windows
7. A receipt with a table of amounts
8. A calendar invitation
9. A notification with one coloured button
10. A long thread in Italian
11. Broken HTML: tags left open, tables without rows
12. A hostile email: deep nesting, huge tables, thousands of rules

**How it is compared.** A small Go program puts each sample through the Go app's own cleaning and `pageForEmailBody`.
Chromium, which cloud sessions have, opens that page with its scripts for colours, and writes a picture and the place
of every line of text and every picture. Both sides use the same font file. The Go app uses WebKit, so differences between
Chromium and WebKit are checked by eye against the pictures in `reference/go-app/04-conversation/`.

**It passes when:**

- No text or picture of samples 1 to 11 is missing, cut off or on top of another, at 700 and 380 points wide.
- At least 95 of 100 lines break at the same word as in Chromium, and boxes are within 2 points.
- Light and dark show the same colours as the Go page.
- Links open, a quote unfolds, and text can be selected across paragraphs and table cells and copied.
- Sample 5 takes under 50 ms from HTML to places on the page. Sample 12 ends within 200 ms, as plain text.

The numbers are my starting point. If one turns out wrong, change it here and say why.

**Order of work.** Push after each step:

1. Try the port with the newest Blood release, in a commit of its own: change the version in `setup-linux.sh`
   and the smoke app, and run the script. Nothing depends on 0.0.19 yet. If it fails, stay on 0.0.19. Newer releases
   have an `html` package that decodes `&amp;` and the like.
2. The samples and the comparison.
3. Parse and clean, with the Go tests in `html_mail_test.go` ported.
4. Style, then layout of text, lists and pictures: samples 1 to 4.
5. Tables: samples 5 to 9.
6. Drawing, colours, links, quotes and selection.
7. Samples 10 to 12, limits and speed. Then a page here with the results and side-by-side pictures.

## Results of the first version

Measured on 26 December 2026 in a cloud session, with a release build. Every condition is met.

| Condition | Result |
|---|---|
| Nothing missing, cut off or on top of another, samples 1 to 11 at 700 and 380 | Met |
| 95 of 100 lines break at the same word, boxes within 2 points | All 970 lines, and all boxes and pictures. This counts light, dark, both widths and quotes folded and open |
| Same colours in light and dark | Met, for text, boxes and borders |
| Links, quote, selection, copy | Work with a real pointer and keyboard in a live window. Copied cells have tabs between them |
| Sample 5 under 50 ms | About 3 ms, and well under 1 ms for another width |
| Sample 12 within 200 ms, as plain text | About 45 ms |

[Pictures of ours beside the Go page](emailpage/compare/results/), one for each of samples 1 to 11.

**Emails it wasn't made for.** The samples were there while the renderer was written, so four more were written
afterwards (`emailpage/samples/more/`). 222 of 230 lines break at the same word. The rest is missing on purpose or
belongs to the font: `text-indent`, floats, and Japanese text.

**Hostile emails.** Twenty more were tried: tables in tables, a word of 3 million letters, 20,000 rules and the
like. All end within about 100 ms. `page_tests.blood` has eleven of them.

**Differences from the Go page, on purpose:**

- The Go page cuts off a table that asks for more than the page's width. Ours makes it as wide as the page. For
  the comparison at 380, `measure.cjs` makes Chromium do the same.
- The Go page lets the sender's `body` background through, so sample 5 stays cream in dark mode with text that can't be
  read. Ours keeps the app's background.
- A picture that isn't there is a small outlined sign and its description, not a browser's broken picture.

**Not known yet:**

- Real emails. Only written samples were used, as agreed.

**WebKit on a Mac, 28 December 2026.** `emailpage/compare/webkit.swift` measures the Go app's pages in the Mac's WebKit, as `measure.cjs`
does in Chromium, with the app's own fonts on both sides. 956 of 960 lines (99.6%) break at the same word, and no text is missing.
The other four are the receipt at 380, where the narrow column splits "Qty" as "Qt/y" and WebKit as "Q/ty". A picture
can be missing from WebKit's own pictures when they are taken too early; its place is measured all the same.

**To solve before real use on Linux:** Blood's `ui` looks for a missing letter in one other font only (DejaVu
Sans), so Chinese, Japanese and Korean text and emoji show as empty boxes. That is a limit of `ui` for the whole
app, not of the renderer.

**To do it again:**

```sh
cd blood
emailpage/compare/run.sh /tmp/cmp          # the Go page in Chromium
emailpage/compare/ours.sh /tmp/cmp         # ours; a second word limits it to some samples
emailpage/compare/compare.py /tmp/cmp -v   # differences
emailpage/compare/side_by_side.py /tmp/cmp # the pictures
blood test --release emailpage
```

On a Mac, WebKit takes Chromium's place. The Go tests in `run.sh` write the pages:

```sh
swift emailpage/compare/webkit.swift /tmp/cmp/pages /tmp/cmp/go
```

`emailviewer` is the throwaway window. `emailpage` is the package to keep; its public parts are in `page.blood`.
