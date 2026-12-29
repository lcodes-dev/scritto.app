# scritto.app

The website: marketing pages, buying licences on Creem, the Licences page, feature requests and support.
One Go binary (Laravel Go) with SQLite.

## Run it locally

```sh
cp .env.example .env
go run . key:generate      # writes APP_KEY into .env
go run . migrate
go run .                   # http://localhost:8000
go test ./...
```

Emails are written to the log while `MAIL_MAILER=log`. To buy something, use Creem's test mode: its API key, its product
ids and `CREEM_API_ADDRESS=https://test-api.creem.io`.

The app's debug builds accept codes signed with `LICENCE_SIGNING_KEY=BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc`.

## Commands

```sh
go run . licence:new-key                                     # the key pair for licence codes
go run . licence:sign "Anna Bianchi"                         # a licence code by hand, for any computer
go run . licence:sign --updates-until=2027-12-28 "Anna Bianchi"
```

Make the key pair once. `LICENCE_SIGNING_KEY` goes to the server and into a password manager; the public key goes into
release builds of the app as `SCRITTO_LICENCE_PUBLIC_KEY`. With another pair, codes that people already have stop working.
In the container the commands start with `./app` in place of `go run .`.

## Before the launch

`COMING_SOON=true` shows a temporary home page: open source first, with the prices marked "Coming soon". Only that page,
Features, Terms and Privacy open. Every other page goes to the home page, so nobody can buy, sign in or register.
The app's API and Creem's webhook keep working. Set it to `false` and restart to open the whole site.

While it is `true`, the site starts without any of Creem's settings. With `false`, a production site that misses one stops at
the start and names every missing setting.

## What to create in Creem

1. Four one-time products in USD, each with tax included in its price, so that everyone pays exactly the price shown:

   | Product | Price | Licence keys | Setting |
   | --- | --- | --- | --- |
   | Scritto Standard | $24 | on, 3 activations | `CREEM_PRODUCT_ID` |
   | Scritto Lifetime | $49 | on, 3 activations | `CREEM_LIFETIME_PRODUCT_ID` |
   | Scritto - Additional year of updates | $24 | off | `CREEM_RENEWAL_PRODUCT_ID` |
   | Scritto - Upgrade to Lifetime | $25 | off | `CREEM_UPGRADE_PRODUCT_ID` |

   With licence keys on, the last two would send people a second key that does nothing.
2. A webhook to `https://scritto.app/webhooks/creem` for `checkout.completed` and `refund.created`. Its secret is
   `CREEM_WEBHOOK_SECRET`.
3. An API key: `CREEM_API_KEY`.

Don't share payment links for the last two products. The site starts those checkouts itself, to say which licence they extend.

Test mode has its own products, webhook and keys. The tests here use a copy of Creem's documented answers, not Creem itself, so
after changes to buying, try it there too: buying, another year, the move to Lifetime, four computers and a refund of each.

Creem's webhooks reach a site on your own computer through its command line tool (`brew install armitage-labs/creem/creem`):

```sh
export CREEM_API_KEY=creem_test_...
creem webhooks create --name "My computer" --delivery-mode cli --event checkout.completed --event refund.created   # once
creem webhooks secret wh_test_...      # goes into .env as CREEM_WEBHOOK_SECRET
creem listen --webhook wh_test_... --forward-to http://localhost:8000/webhooks/creem
```

## Refunds

People write within 14 days. Refund the payment in Creem's dashboard, and nothing else: the `refund.created` webhook does the rest.
Creem refuses a refund that is larger than the store's balance.

- **The licence itself:** its key stops working on new computers, and its computers are removed here and on Creem. A computer that
  already has a code keeps working until the app asks `/api/refresh-licence`.
- **Another year or the move to Lifetime:** the licence goes back to what it was, whatever was bought after it.
- **A part of the payment:** nothing changes.

A payment contested at the bank (`dispute.created`) does nothing yet.

## Feature requests

Their status is changed in the database: `Under review`, `Planned`, `In progress`, `Shipped` or `Not planned`. A shipped one can name its version.

```sh
sqlite3 storage/scritto.sqlite "update feature_requests set status = 'Shipped', shipped_in = '1.4' where id = 3"
```

## The app's API

JSON in and out. `computer` is the hash the app names a computer by, at most 100 characters.

| Call | Sends | Limit for one IP address |
| --- | --- | --- |
| `POST /api/start-trial` | `computer` | 20 an hour |
| `POST /api/activate-licence` | `key`, `computer`, `instance_name` | 10 a minute |
| `POST /api/refresh-licence` | `key`, `computer` | 20 a minute |

Each answers `{"code": "..."}`, a licence code the app checks offline:
`<JSON in base64url>.<its Ed25519 signature in base64url>`. The JSON has:

- `for`: the licence key, `trial`, or the name given to `licence:sign`;
- `computer`: the only computer it works on, when there is one;
- `until`: when it ends, in Unix time. Only trials have it;
- `updates_until`: the last moment with updates, in Unix time. Lifetime licences and trials have none.

Activating takes one of the licence's places, once for each computer. Refreshing never takes one: it signs a new code with the
date updates end now, for a computer that has a place. The app can call it before it looks for an update.

A refusal has a `message` to show and a `reason`:

| Status | `reason` | Meaning |
| --- | --- | --- |
| 400 | `invalid_request` | The key or the computer is missing |
| 403 | `refunded` | The licence was refunded |
| 403 | `turned_off` | The key was turned off on Creem |
| 403 | `no_place_left` | All its computers are in use |
| 403 | `computer_removed` | Only when refreshing: this computer has no place on the licence |
| 404 | `unknown_key` | There is no such key |

Any other failure (429, 5xx, no answer) has no `reason` and says nothing about the licence, so the app should keep the code it has
and try again later.

## Deploy on Coolify

The `Dockerfile` builds the site and runs the database migrations each time the container starts.

1. In Coolify, open the project and choose **+ New › Private Repository (with GitHub App)**, pick
   `lcodes-dev/scritto.app` and the `main` branch.
2. Set **Build Pack** to **Dockerfile**, **Base Directory** to `/server` and **Dockerfile Location** to
   `/Dockerfile`.
3. Set **Ports Exposes** to `8000` and **Domains** to `https://scritto.app`. Point the scritto.app DNS A record
   at the Coolify server; Coolify gets the certificate.
4. Under **Persistent Storage**, add a volume with destination path `/app/storage`. The database lives there, so
   without it every deploy starts empty.
5. Under **Environment Variables**, add:

   | Variable | Value |
   | --- | --- |
   | `APP_URL` | `https://scritto.app` (canonical links, social previews and the sitemap use it, and other hosts are refused) |
   | `APP_KEY` | output of `go run . key:generate --show`, kept the same across deploys |
   | `MAIL_MAILER` | `ses` |
   | `MAIL_FROM_ADDRESS` | `contact@scritto.app` |
   | `AWS_DEFAULT_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | the SES sending key |
   | `CREEM_API_ADDRESS` | `https://api.creem.io` (or `https://test-api.creem.io` to try it first) |
   | `COMING_SOON` | `true` until payments work, then `false`, which needs every setting below except the last |
   | `CREEM_API_KEY`, `CREEM_WEBHOOK_SECRET` | from Creem |
   | `CREEM_PRODUCT_ID`, `CREEM_LIFETIME_PRODUCT_ID`, `CREEM_RENEWAL_PRODUCT_ID`, `CREEM_UPGRADE_PRODUCT_ID` | the four products on Creem |
   | `LICENCE_SIGNING_KEY` | from `licence:new-key`. Without it the app gets no trials, also before the launch |
   | `RELEASES_REPOSITORY` | `lcodes-dev/scritto-releases` |

   `APP_NAME=Scritto`, `APP_ENV=production`, `APP_DEBUG=false`, the port and the database path are already set in the image.
6. Under **Advanced**, keep **Gzip compression** and **HTTPS redirection** on. The home page is 23 KB of HTML and
   7 KB compressed.
7. Under **Health Checks**, use path `/up` on port `8000` (the image has `wget`).
8. Choose **Deploy**. When it's up, check `https://scritto.app/robots.txt` and `https://scritto.app/sitemap.xml`,
   then submit the sitemap in Google Search Console.

The site trusts `X-Forwarded-*` headers only from private networks, which is where Coolify's proxy connects from.
Don't publish port 8000 on the server itself.

Coolify doesn't back up the volume. Copy `scritto.sqlite` from it now and then, for example with
`docker cp <container>:/app/storage/scritto.sqlite .`.

## Left to do

Before Creem approves the site and it opens:

- Create the live products, the webhook and the API key in Creem, as above. In test mode, buying, renewing, upgrading, the
  3-computer limit and refunds passed. Creem's
  [account review](https://docs.creem.io/merchant-of-record/account-reviews/account-reviews) looks for a product that is ready, its
  price in plain sight, privacy and terms pages, and a support address.
- In AWS SES, verify the scritto.app domain and make a key that may only send email.
- Once live, add scritto.app to Google Search Console and Bing Webmaster Tools.
- Decide what `dispute.created`, a payment contested at the bank, does.
- On a phone, the main button should email a download link. That needs a new endpoint.
- Ask Creem, as the seller, whether it covers the
  [withdrawal button](https://www.hoganlovells.com/en/publications/eu-consumer-protection-law-update-new-mandatory-withdrawal-button-what-online-traders-need-to-know)
  that EU law asks of online sellers since 19 June 2026.

The site says things the app doesn't do yet: looking for updates on GitHub, picking up a new end date by itself, opening without a
key when built from source, and the ready-made downloads.

## The pages

The texts are written plainly: say what the app does, no slogans, riddles or jokes, and headings that name the thing. The person
writes the notes of a meeting; the app records nothing. Fastmail and Proton Mail aren't named.

The legal texts are in `resources/views`. They follow what the code did on 28 December 2026 and aren't legal advice.

- The server has to be in the EU. Emails go through Amazon SES in `eu-central-1`.
- The 14 days for a refund are Scritto's own promise, kept by hand: Creem's [buyer terms](https://www.creem.io/buyer-terms) give
  digital products no right of withdrawal.
- The sentence about Google in the privacy text is what Google asks of apps that read a Google Calendar.
