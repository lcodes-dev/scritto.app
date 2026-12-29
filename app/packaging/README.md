# Downloads and updates

The ready-made app is two files, which people download from the [releases](https://github.com/lcodes-dev/scritto.app/releases):
`Scritto.dmg` for the Mac and `Scritto.AppImage` for Linux. A third file, `updates.txt`, tells the app what is new.

## How the app updates itself

The code is `core/updates.blood`.

1. Once a day, while the licence or the trial is good, it reads `updates.txt` of the newest release on GitHub. It sends nothing about the
   person or their computer, and Settings has a switch for it. After the last day with updates it stops asking.
2. `updates.txt` has every release with its date and the SHA-256 of its files, and is signed. The app takes the newest one that came
   out before the licence's updates end, downloads it beside itself and checks it.
3. "Restart to update" shows in the sidebar. When Scritto closes, the new one takes its place.

When Scritto can't write in its own folder, it says so and opens the download page instead. Copies that people build themselves have
no `UPDATES_PUBLIC_KEY`, so they do none of this.

The secret key is only on Lorenzo's Mac. It isn't the licence server's, so whoever got into that server or into GitHub
still couldn't give people another app.

Why not [Sparkle](https://sparkle-project.org)? It is well tried, but only for the Mac, and it doesn't know when a licence's updates end.
We would have had to join it to Blood, and still write this for Linux.

## Set up, once

On the Mac:

1. Join the [Apple Developer Program](https://developer.apple.com/programs/). In Xcode's settings, under Accounts, make a
   **Developer ID Application** certificate. It goes in the keychain.
2. Make an [app-specific password](https://support.apple.com/102654), and keep it in the keychain for the script. This asks for it:

   ```sh
   xcrun notarytool store-credentials scritto --apple-id YOUR_APPLE_ID --team-id YOUR_TEAM_ID
   ```
3. Make the key that signs updates, from `app/`. Keep a copy of the file in a password manager: without it, the apps that people have
   can never update again.

   ```sh
   mkdir -p ~/.config/scritto-release
   blood build scrittorelease.main -o /tmp/scrittorelease
   /tmp/scrittorelease new-key ~/.config/scritto-release/updates.key
   ```
4. Put what it prints in `.env.local` as `SCRITTO_UPDATES_PUBLIC_KEY`, and the public key of the licence server
   (`go run . licence:new-key` in `scritto-server`) as `SCRITTO_LICENCE_PUBLIC_KEY`. The sign-in ids have to be there too.
5. Install [gh](https://cli.github.com) and run `gh auth login`.

On GitHub, under **Settings › Secrets and variables › Actions**, add for the Linux build the same values as in `.env.local`:
`SCRITTO_GOOGLE_CLIENT_SECRET` as a secret, and as variables `SCRITTO_LICENCE_PUBLIC_KEY`, `SCRITTO_UPDATES_PUBLIC_KEY` and the
`SCRITTO_…_CLIENT_ID` of GitHub, Linear, Todoist, Microsoft and Google.

## Make a release

1. Raise `VERSION` in `core/build_settings.blood`, and push to `main`.
2. Build the Linux app: `gh workflow run release-linux.yml --repo lcodes-dev/scritto.app --ref main`. It takes a few minutes.
3. On the Mac, run `app/packaging/release.sh`. It builds, signs and notarizes the Mac app, and makes a draft release with the
   three files. Nobody else sees a draft.
4. Try the files of the draft, write what is new, and publish it. The website and the apps then find it by themselves.

Publish it soon after: a licence includes the releases made before its end, and the date is that of step 3.

## Try it without Apple

| What | How |
|---|---|
| A disk image signed for this Mac only | `packaging/mac/make-dmg.sh OUT --updates` |
| An AppImage | `packaging/linux/package.sh OUT` |
| An update on Linux, from one AppImage to the next | `proofs/updates/run.sh` |

`--updates` takes the test key and looks for releases at http://localhost:8001, and `SCRITTO_VERSION` gives the build another version.
The other options are in `packaging/copy-source.sh`.

The Linux app runs on systems with glibc 2.38 or newer, such as Ubuntu 24.04, Debian 13 and Fedora 39. `Scritto.AppImage --install` puts it in the
list of apps, and `--remove` takes it out.
