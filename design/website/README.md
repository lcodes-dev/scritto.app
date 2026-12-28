# The scritto.app website, redesigned

Design only: nothing in `server/` has changed. The board is in Paraframe,
[scritto - website](https://paraframe.app/boards/01maym1yfc0j5tt8p4v8jgkypf). The pictures here are its frames.

The app shown in the pages is the real one, drawn from the overview demo in each theme.

## Pages

| Picture | Page |
|---|---|
| `home-three-at-once.jpg` | Home, with the three fun themes side by side on the first screen, then a short calm page. **Recommended**: the themes are the first thing people see, and Features already travels through them one by one |
| `home-walk.jpg` | Home, travelling through the themes. Blood says "built with Blood", Git says "open source", Cutout shows the seven themes. The longest page |
| `home-wearing-blood.jpg` | Home, where a picker changes the theme of the whole site. Here with Blood chosen |
| `features.jpg`, `pricing.jpg`, `download.jpg`, `support.jpg`, `sign-in.jpg` | Public pages |
| `thank-you.jpg` | After paying, with the key |
| `licences.jpg` | The licence, its computers and its updates |
| `licences-updates-over.jpg`, `licences-lifetime.jpg`, `licences-none.jpg` | The same page in its other states |
| `feature-requests.jpg` | What people asked for, with votes |
| `phone-home.jpg`, `phone-licences.jpg` | Two pages on a phone. The home page is "three at once" |

Not drawn, because they follow the same calm pages: terms, privacy, 404, sign-in link sent and expired, support message
sent, the form to suggest a feature, and the thank-you page while a payment is pending.

`board.jpg` shows all of them together. The Themes link in the top bar goes to the themes on the home page.

The public pages are in Paper. The three fun themes appear where they have something to say.

## Does the site need its own licence page?

Yes. Creem's customer portal shows invoices, files and the licence keys, but has no page for the computers a key is used on
([customer portal](https://docs.creem.io/features/customer-portal), [licence keys](https://docs.creem.io/features/addons/licenses)).
So the work is split:

- **Creem:** checkout, tax, receipts and invoices, making the key.
- **scritto.app:** the computers, the plan, the date updates end, adding a year, moving to Lifetime.

## The flow

1. Pricing, then Buy Standard or Buy Lifetime. Creem's checkout opens.
2. Creem sends the person back to the thank-you page, which shows the key. The key is also in Creem's email.
3. They type the key in Scritto and press "Use this key". That takes one of the 3 places.
4. Later, they sign in with a link by email. On Licences they copy the key, remove a computer, add a year or move to Lifetime.

Adding a year ($24) and moving to Lifetime ($25, the difference) extend the same licence. The key and the computers don't
change. A year bought early starts when the current one ends. A year bought late starts on the day it is bought.
Nothing on the page suggests that the app will stop working, because it won't.

### What this asks of the server

- **Standard and Lifetime** are Creem products with a licence key for 3 computers.
- **Another year and the move to Lifetime** are Creem products *without* a licence key. Otherwise Creem makes a second key.
  The checkout carries the licence's id in its `metadata`, and the webhook extends that licence.
- **The app has to learn the new date.** Activating again would be wrong: every activation makes a new instance and takes a
  place. It needs a small new endpoint that takes the key and this computer, and answers with a newly signed code.
  The app can call it when it looks for updates.
- **Refunds:** the webhook handles only `checkout.completed`. `refund.created` and `dispute.created` exist too, and the
  docs don't say that a refund turns the key off.
- **On a phone** the main button emails a download link, which needs a small new endpoint.

### Check in today's code

Both come from reading Creem's docs. They have not been tried against the live API.

- Creem's example answer has `instance` as one object. `server/creem/creem.go` reads it as a list, so activating may fail.
- Creem's docs give 400 when a key has no places left. The code expects 403, so people would read that the key couldn't be
  checked, not that it is used on too many computers.

The tests use a list and a 403, so they pass either way. Try both in Creem's test mode before launch.

## Before the site can say this

| The site says | What is missing |
|---|---|
| Open source, GPLv3 | A licence file. Terms also still forbid decompiling and removing the licence check, which contradicts the GPLv3 |
| Building it yourself needs no key | Builds from source still ask for a licence |
| `git clone`, then `cd scritto.app/blood` | The Blood code has to be on the default branch |
| Free for 14 days | The app and the server give 7 |
| $24 and $49, a year of updates | Terms still say 49 EUR per major version. The app has to check the date updates end |
| Download for Mac and Linux, `brew install --cask scritto`, automatic updates | A signed and notarized Mac build, an AppImage of the Blood app, the cask, the updater and the place where releases live |
| macOS 15 or later | The current download page says 14 |

[blood-lang.org](https://blood-lang.org/) says that Blood is early pre-alpha, and that its cryptography and TLS are unaudited
and not for production. A mail app relies on both. Decide what the site says about it before selling.

## Assumed

- A 14-day trial with no card, started in the app.
- Another year extends the same licence, with no new key.
- Moving from Standard to Lifetime costs $25.
- Feature requests stay on the site.
- Version numbers, dates, feature requests and the customer Marta are examples. Lorenzo's thank-you note is a draft.
