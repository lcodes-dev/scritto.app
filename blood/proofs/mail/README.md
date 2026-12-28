# Proof 1: the database and a mail server

**It passes.** Tried on Linux in the cloud on 27 December 2026 with Blood 0.0.24.

- **Database.** SQLite 3.54.1, the version the Go app has, is compiled into the app from its C source (`native/`). All 36
  migrations run, and a search for "caffe" finds "caffè" (`blood test core native`).
- **Mail server.** `proofs/mail/run.sh` connects with Blood's TLS to test servers made with Python and OpenSSL.

| Test server | What the program says |
|---|---|
| TLS 1.3 from the start, RSA or elliptic-curve certificate | the greeting |
| STARTTLS | the greeting, then the capabilities sent inside TLS |
| STARTTLS with a line slipped in before TLS | the same; the slipped-in line is ignored |
| Certificate for another name | The certificate of the server isn't for localhost, so Scritto didn't connect. |
| Expired certificate | The certificate of localhost has expired, so Scritto didn't connect. |
| Certificate from an unknown issuer | The certificate of localhost isn't from an issuer this computer trusts, so Scritto didn't connect. |
| Only TLS 1.2, directly or after STARTTLS | localhost only offers an older kind of secure connection (TLS 1.2 or earlier). Scritto needs TLS 1.3. |
| Never answers | localhost didn't answer on port … (after the time limit) |
| Closes at once | The connection to localhost was lost. |

**Real providers:** Gmail, Outlook and iCloud answer with their greeting on port 993, and Gmail on 465, from a Mac on 28 December 2026. That
only reads the greeting and signs in to nothing: `mail imap.gmail.com 993 direct`. Signing in to a real account is still to try.