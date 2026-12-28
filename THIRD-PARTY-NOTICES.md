# Other people's work in Scritto

Scritto's own code is under the [GNU General Public License, version 3](LICENSE), and is at
https://github.com/lcodes-dev/scritto.app. It includes the work below, which keeps its own licence. All of these licences
allow it to be part of a GPLv3 app.

## The app (`blood/`)

The app has these texts with it: in `Contents/Resources/Licenses` on the Mac, and in `licenses` on Linux.

| What | Licence | Its text here | In the app |
|---|---|---|---|
| [Blood](https://github.com/anomalyco/blood): its library and packages, and our changed copy of its `ui` | MIT | `blood/ui/LICENSE` | `Blood.txt` |
| What Blood itself includes, such as Unicode's tables | MIT, BSD, Apache 2.0, Unicode | `blood/ui/THIRD-PARTY-NOTICES.md`, `blood/ui/UNICODE-LICENSE.txt` | `Blood-third-party-notices.md`, `Unicode.txt` |
| The text editor's behaviour, after [MyGo](https://github.com/egoist/mygo) | MIT | `blood/richtext/LICENSE-MYGO` | `MyGo.txt` |
| The reader of emails' HTML, ported from Go's [x/net/html](https://pkg.go.dev/golang.org/x/net/html) | BSD 3-Clause | `blood/emailpage/html/LICENSE` | `Go-html.txt` |
| [OpenSSL](https://openssl.org) | Apache 2.0 | comes with its source, which `blood/tools/build-openssl.sh` downloads | `OpenSSL.txt` |
| [SQLite](https://sqlite.org) | Public domain | `blood/native/sqlite/sqlite3.c` | |
| The fonts Anton, Bricolage Grotesque, Figtree, Geist, IBM Plex (changed, as Git Sans and Git Mono), Newsreader and OpenMono | SIL Open Font License 1.1 | `blood/fonts/*-OFL.txt` | beside the fonts |

Only on Linux:

| What | Licence | Its text here | In the app |
|---|---|---|---|
| [wgpu-native](https://github.com/gfx-rs/wgpu-native) and the Rust packages in it | MIT, Apache 2.0 and others | `blood/packaging/linux/wgpu-licenses.txt` | `wgpu-native.txt` |
| The fonts Noto Color Emoji and DejaVu Sans Mono | SIL Open Font License 1.1; Bitstream Vera | come with the system the package is made on | beside the fonts |

Only in the code, for tests: the [html5lib tests](https://github.com/html5lib/html5lib-tests) (MIT), in
`blood/emailpage/html/testdata/tree-construction`.

The logos of GitHub, Jira, Linear and Todoist belong to their owners: `design/service-icons/README.md` says where they are
from.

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
| The fonts Anton, Bricolage Grotesque, Figtree, Geist, IBM Plex (changed, as Git Sans and Git Mono), Newsreader and OpenMono | SIL Open Font License 1.1 | `server/public/fonts/*-OFL.txt` |

## Downloaded by the app

The app fetches [multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small) (MIT), which sorts
newsletters on the computer. It isn't part of this repository or of the builds.
