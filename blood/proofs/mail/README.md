# Proof 1: the database and a mail server

**It passes.** Tried on Linux in the cloud on 27 December 2026 with Blood 0.0.24, and again on 28 December with OpenSSL's TLS
instead of Blood's.

- **Database.** SQLite 3.54.1, the version the Go app has, is compiled into the app from its C source (`native/`). All 36
  migrations run, and a search for "caffe" finds "caffè" (`blood test core native`).
- **Servers.** `proofs/mail/run.sh` connects with `connection`, and with `web` for the names that start with `https`, to test
  servers made with Python. [expected.txt](expected.txt) is what it has to say, and the script tells what differs.

Among them are certificates for another name, expired, from an unknown issuer, not meant for servers, and refused by the
computer; servers that stop at TLS 1.2 (they work) or 1.1 (refused); a line slipped in before STARTTLS (ignored); and servers that say
nothing, close at once, or end in the middle of an answer. The authorities come in the way a Mac's keychain gives them.

**Real providers:** from a Mac on 28 December 2026, with OpenSSL's TLS and the keychain's own list, Gmail, Outlook, iCloud, Mail.ru and
Rackspace answered with their greeting on port 993, and Gmail and OVH on 465. The expired, wrong-name, self-signed and untrusted
certificates of badssl.com were refused. It only reads the greeting and signs in to nothing: `mail imap.gmail.com 993 direct`.
