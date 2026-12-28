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

Emails are written to the log while `MAIL_MAILER=log`.

## Before the launch

`COMING_SOON=true` shows a temporary home page: open source first, with the prices marked "Coming soon". Only that page,
Features, Terms and Privacy open. Every other page goes to the home page, so nobody can buy, sign in or register.
The app's API and Creem's webhook keep working. Set it to `false` and restart to open the whole site.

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
   | `COMING_SOON` | `true` until payments work, then `false` |
   | `CREEM_API_KEY`, `CREEM_WEBHOOK_SECRET` | from Creem |
   | `CREEM_PRODUCT_ID`, `CREEM_LIFETIME_PRODUCT_ID` | the Standard and Lifetime products on Creem |
   | `LICENCE_SIGNING_KEY` | the licence signing key |
   | `RELEASES_REPOSITORY` | `lcodes-dev/scritto-releases` |

   `APP_ENV=production`, `APP_DEBUG=false`, the port and the database path are already set in the image.
6. Under **Advanced**, keep **Gzip compression** and **HTTPS redirection** on. The home page is 23 KB of HTML and
   7 KB compressed.
7. Under **Health Checks**, use path `/up` on port `8000` (the image has `wget`).
8. Choose **Deploy**. When it's up, check `https://scritto.app/robots.txt` and `https://scritto.app/sitemap.xml`,
   then submit the sitemap in Google Search Console.

The site trusts `X-Forwarded-*` headers only from private networks, which is where Coolify's proxy connects from.
Don't publish port 8000 on the server itself.

Coolify doesn't back up the volume. Copy `scritto.sqlite` from it now and then, for example with
`docker cp <container>:/app/storage/scritto.sqlite .`.
