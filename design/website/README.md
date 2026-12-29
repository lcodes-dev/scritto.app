# The scritto.app website, redesigned

All the pages are built in `server/`. **On 29 December 2026 the text of the public pages was rewritten on the board, and the
built pages still have the old text.** They follow once the new text is approved. The board is in Paraframe,
[scritto - website](https://paraframe.app/boards/01maym1yfc0j5tt8p4v8jgkypf). The pictures here are its frames.

The app shown in the pages is the real one, drawn from the demos in each theme. For the home page, copies of
the demos got a Jira issue and a to-do made from the email's own question.

## Pages

| Picture | Page |
|---|---|
| `home.jpg` | Home, in Blood. After the app it follows one email to its to-do and its note, then shows GitHub, Linear and Jira |
| `home-before-launch.jpg` | The temporary home page while `COMING_SOON=true`: open source first, prices marked "Coming soon" |
| `theme-menu.jpg` | The theme switcher of the top bar, open |
| `features.jpg`, `pricing.jpg`, `download.jpg`, `support.jpg`, `sign-in.jpg` | Public pages |
| `thank-you.jpg` | After paying, with the key |
| `licences.jpg` | The licence, its computers and its updates |
| `licences-updates-over.jpg`, `licences-lifetime.jpg`, `licences-none.jpg` | The same page in its other states |
| `licences-git.jpg`, `licences-cutout.jpg` | The licence page in the other two fun themes |
| `feature-requests.jpg` | What people asked for, with votes |
| `terms.jpg`, `privacy.jpg` | The legal pages. Their texts are in [`terms.md`](terms.md) and [`privacy.md`](privacy.md) |
| `phone-home.jpg`, `phone-licences.jpg` | Two pages on a phone. The home page follows `home.jpg` |

Built but not drawn, because they follow the same pages: 404, sign-in link sent, expired and opened in another browser,
support message sent, the form to suggest a feature, the page while a download starts, a refunded licence, and the thank-you
page while a payment is pending.

The sign-in and thank-you pages show the app's own licence page, `server/public/shots/<theme>/licence.webp`. The pictures here
show a welcome page with a field for the key, which the app doesn't have.

`board.jpg` shows all of them together.

## How the text is written

- Say what the app does, in the words you'd use to explain it to someone. No slogans, riddles or jokes.
- Headings name the thing: "Pricing", "Frequently asked questions", "Search works offline".
- You write the notes of a meeting. The app only opens a note with the agenda in it, and records nothing.
- The footer doesn't say which theme you're reading in.
- Fastmail and Proton Mail aren't named.

## Themes

The whole site wears one theme, also when you are signed in. The switcher is in the top bar of every page, and the home page
has a bigger one too. The pages are drawn in Blood, which is what a first visit gets. The licence page is drawn in Git and
Cutout too, to show how a page changes. The built pages wear all seven, and Blood on black or on paper.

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

### How the server does it

`server/README.md` lists what to create in Creem, the settings and the calls the app can make.

- **Standard and Lifetime** come with a licence key for 3 computers.
- **Another year and the move to Lifetime** are Creem products *without* a licence key. Otherwise Creem makes a second key.
  The checkout carries the licence's id in its `metadata`, and the webhook extends that licence.
- **The app learns the new date** from `POST /api/refresh-licence`. It takes the key and this computer, answers with a newly
  signed code and never takes a place. The app has to call it, for example when it looks for updates, and to read
  `updates_until` in the code. It does neither yet.
- **Refunds** are made by hand: people write within 14 days, and the refund is made in Creem's dashboard. The site handles the
  [`refund.created`](https://docs.creem.io/features/subscriptions/refunds-and-cancellations) that Creem then sends:
  - For the licence itself, it marks it refunded, refuses new computers and deactivates the ones it has.
  - For another year or the move to Lifetime, it puts the licence back as it was before.
  - The app checks its code offline, so a computer that already has one keeps working until the app asks for a new one.
  - `dispute.created`, for a payment contested at the bank, does nothing yet. That is still to be decided.
- **On a phone** the main button should email a download link. That needs a small new endpoint, which is still missing.

### Try in Creem's test mode before launch

The server follows Creem's docs and has not been tried against the live API. Where the docs leave room, it accepts both forms:

- `instance` as one object or as a list, and `product`, `customer` and `order` as an object or only its id.
- 400 or 403 when a key has no places left. The server then asks Creem for the key's state, to tell a full key from another
  mistake.
- A refund counts as full when the refunded amount reaches the paid one. The docs show no refund of a one-time payment.

## Before Creem approves the site

Creem's [account review](https://docs.creem.io/merchant-of-record/account-reviews/account-reviews) looks for a product that is
ready, its price in plain sight, privacy and terms pages, and a support address. The temporary home page shows $24 and $49
beside "Coming soon" for that reason. The ready-made app doesn't exist yet, so Creem may ask for it before approving.

## Before the site can say this

| The site says | What is missing |
|---|---|
| Open source, GPLv3 | A licence file on the default branch |
| Building it yourself needs no key | Builds from source still ask for a licence |
| `git clone`, then `cd scritto.app/blood` | The Blood code has to be on the default branch |
| $24 and $49, a year of updates | The four Creem products. The app has to check the date updates end |
| Download for Mac and Linux, `brew install --cask scritto`, automatic updates | A signed and notarized Mac build, an AppImage of the Blood app, the cask, the updater and the place where releases live |

[blood-lang.org](https://blood-lang.org/) says that Blood is early pre-alpha, and that its cryptography and TLS are unaudited
and not for production. A mail app relies on both. Decide what the site says about it before selling.

## Before the legal pages go live

The texts follow what the code did on 28 December 2026. They are not legal advice.

- **True only once it is built:** the app looks for updates on GitHub.
- **Hosting:** the page names no company, as it may change. The server has to be in the EU. Emails go through Amazon SES in `eu-central-1`.
- **Refunds:** Creem is the seller. Its [buyer terms](https://www.creem.io/buyer-terms) say that digital products have no right of
  withdrawal, so the 14 days are Scritto's own promise, kept by hand. Creem
  [lets sellers set their refund policy](https://docs.creem.io/merchant-of-record/finance/refunds-and-chargebacks) and keeps its payment fee.
- **Withdrawal button:** since 19 June 2026, EU law asks online sellers for one wherever consumers have that right
  ([Hogan Lovells](https://www.hoganlovells.com/en/publications/eu-consumer-protection-law-update-new-mandatory-withdrawal-button-what-online-traders-need-to-know)).
  Ask Creem, as the seller, whether it covers this.
- **The EU's dispute platform** closed on [20 July 2025](https://eur-lex.europa.eu/eli/reg/2024/3228/oj/eng). The terms don't name it.
- **The Google sentence** in `privacy.md` is what Google asks of apps that read a Google Calendar.

## Assumed

These were reviewed without objections. The trial is decided: 7 days, as the app and the server already give.

- The trial needs no card and starts in the app. Money back is within 14 days of buying.
- Another year extends the same licence, with no new key.
- Moving from Standard to Lifetime costs $25.
- Feature requests stay on the site.
- Version numbers, dates, feature requests and the customer Marta are examples. Lorenzo's thank-you note is a draft.
