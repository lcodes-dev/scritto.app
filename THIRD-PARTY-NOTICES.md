# Other people's work in Scritto

Scritto's own code is under the [GNU General Public License, version 3](LICENSE), and is at
https://github.com/lcodes-dev/scritto.app. It includes the work below, which keeps its own licence. All of these licences
allow it to be part of a GPLv3 app.

## The app (`app/`)

The app has these texts with it: in `Contents/Resources/Licenses` on the Mac, and in `licenses` on Linux.

| What | Licence | Its text here | In the app |
|---|---|---|---|
| [Blood](https://github.com/anomalyco/blood): its library and packages, and our changed copy of its `ui` | MIT | `app/ui/LICENSE` | `Blood.txt` |
| What Blood itself includes, such as Unicode's tables | MIT, BSD, Apache 2.0, Unicode | `app/ui/THIRD-PARTY-NOTICES.md`, `app/ui/UNICODE-LICENSE.txt` | `Blood-third-party-notices.md`, `Unicode.txt` |
| The text editor's behaviour, after [MyGo](https://github.com/egoist/mygo) | MIT | `app/richtext/LICENSE-MYGO` | `MyGo.txt` |
| The reader of emails' HTML, ported from Go's [x/net/html](https://pkg.go.dev/golang.org/x/net/html) | BSD 3-Clause | `app/emailpage/html/LICENSE` | `Go-html.txt` |
| [OpenSSL](https://openssl.org) | Apache 2.0 | comes with its source, which `app/tools/build-openssl.sh` downloads | `OpenSSL.txt` |
| [SQLite](https://sqlite.org) | Public domain | `app/native/sqlite/sqlite3.c` | |
| The fonts Anton, Bricolage Grotesque, Figtree, Geist, IBM Plex (changed, as Git Sans and Git Mono), Newsreader and OpenMono | SIL Open Font License 1.1 | `app/fonts/*-OFL.txt` | beside the fonts |

Only on Linux:

| What | Licence | Its text here | In the app |
|---|---|---|---|
| [wgpu-native](https://github.com/gfx-rs/wgpu-native) and the Rust packages in it | MIT, Apache 2.0 and others | `app/packaging/linux/wgpu-licenses.txt` | `wgpu-native.txt` |
| The fonts Noto Color Emoji and DejaVu Sans Mono | SIL Open Font License 1.1; Bitstream Vera | come with the system the package is made on | beside the fonts |

Only in the code, for tests: the [html5lib tests](https://github.com/html5lib/html5lib-tests) (MIT), in
`app/emailpage/html/testdata/tree-construction`.

### Logos of other companies

The app shows them for the services it connects to (`app/screens/look/service_marks.blood`). They belong to their owners. Nothing is
drawn over a logo, and only its size changes.

| Logo | From | What its owner asks |
|---|---|---|
| GitHub | `mark-github` of `@primer/octicons` 19.44.0 | [Only black or white, no added elements, no changes](https://brand.github.com/foundations/logo) |
| Jira | `@atlaskit/logo` 23.4.1, Atlassian's own tile | [It may say what an app works with, and only the size may change](https://www.atlassian.com/legal/trademark). [No second container, and the corners stay](https://atlassian.design/foundations/logos) |
| Linear | Simple Icons 16.42.0, from linear.app | [Don't alter it or combine it with other graphics; a "chip" with rounded corners is fine](https://linear.app/brand) |
| Todoist | Simple Icons 16.42.0, from doist.com/press | |

The signs of a pull request and an issue are drawn with the app's own lines after those of `@primer/octicons` 19.44.0 (MIT).

## The website and licence server (`server/`)

| What | Licence | Its text |
|---|---|---|
| [Laravel Go](https://go.laravel.com) and the other modules in `server/go.mod` | MIT, BSD or Apache 2.0 | `LICENSE` in each |
| [Heroicons](https://heroicons.com) | MIT | `server/icons/svg/LICENSE` |
| The fonts Anton, Bricolage Grotesque, Figtree, Geist, IBM Plex (changed, as Git Sans and Git Mono), Newsreader and OpenMono | SIL Open Font License 1.1 | `server/public/fonts/*-OFL.txt` |

## Downloaded by the app

The app fetches [multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small) (MIT), which sorts
newsletters on the computer. It isn't part of this repository or of the builds.
