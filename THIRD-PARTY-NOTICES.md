# Other people's work in Scritto

Scritto's own code is under the [GNU General Public License, version 3](LICENSE), and is at
https://github.com/lcodes-dev/scritto.app. It includes the work below, which keeps its own licence. All of these licences
allow it to be part of a GPLv3 app.

## The Go app (`go/`)

| What | Licence | Its text |
|---|---|---|
| [Go](https://go.dev) and its `x/image`, `x/net`, `x/sys` and `x/text` packages | BSD 3-Clause | `LICENSE` in each |
| [MyGo](https://github.com/egoist/mygo), the window and its controls | MIT | `LICENSE` |
| [SQLite](https://sqlite.org) through [modernc.org/sqlite](https://modernc.org/sqlite), with its `libc`, `mathutil` and `memory` | Public domain; BSD 3-Clause | the `LICENSE` files of each |
| The other modules in `go/go.mod` | MIT, BSD or Apache 2.0 | `LICENSE` in each |
| The fonts [Geist](https://github.com/vercel/geist-font) and [Newsreader](https://github.com/productiontype/Newsreader) | SIL Open Font License 1.1 | `go/screens/fonts/*-OFL.txt` |

`go/tools/write-notices.sh` collects the full texts, for exactly the modules in the build. The Mac app has them in
`Contents/Resources/Licenses`.

## The website and licence server (`server/`)

| What | Licence | Its text |
|---|---|---|
| [Laravel Go](https://go.laravel.com) and the other modules in `server/go.mod` | MIT, BSD or Apache 2.0 | `LICENSE` in each |
| [Heroicons](https://heroicons.com) | MIT | `server/icons/svg/LICENSE` |
| The fonts Fraunces, Geist and Newsreader | SIL Open Font License 1.1 | `server/public/fonts/*-OFL.txt`, `go/screens/fonts/Geist-OFL.txt` |

## Downloaded by the app

The app fetches [multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small) (MIT), which sorts
newsletters on the computer. It isn't part of this repository or of the builds.
