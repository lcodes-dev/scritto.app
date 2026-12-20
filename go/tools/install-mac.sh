#!/bin/sh
# Installs Scritto.app into /Applications, replacing an installed one, or uninstalls it.
#   install-mac.sh                 build from this checkout, then install
#   install-mac.sh --no-build      install the last build without rebuilding
#   install-mac.sh uninstall       remove the installed app
# The mail profile in ~/Library/Application Support/app.scritto.go is never touched.
set -eu
cd "$(dirname "$0")/.."
target="/Applications/Scritto.app"

quit_running() {
	if pgrep -xq Scritto; then
		echo "Quitting Scritto…"
		osascript -e 'quit app "Scritto"' >/dev/null 2>&1 || true
		i=0
		while pgrep -xq Scritto && [ $i -lt 20 ]; do sleep 0.5; i=$((i + 1)); done
		if pgrep -xq Scritto; then
			echo "Scritto is still running; quit it and run this again." >&2
			exit 1
		fi
	fi
}

case "${1:-install}" in
uninstall)
	quit_running
	if [ -d "$target" ]; then
		rm -rf "$target"
		echo "Removed $target. Your mail profile is still in ~/Library/Application Support/app.scritto.go."
	else
		echo "Scritto isn't installed in /Applications."
	fi
	;;
install | --no-build)
	if [ "${1:-install}" = "--no-build" ]; then
		app="build/darwin-$(go env GOARCH)/Scritto.app"
		[ -d "$app" ] || { echo "No build at $app; run without --no-build." >&2; exit 1; }
	else
		git fetch -q origin main 2>/dev/null || echo "Couldn't fetch origin/main; building what is checked out." >&2
		app="$(./tools/build-mac-local.sh | tail -n 1)"
	fi
	quit_running
	rm -rf "$target"
	ditto "$app" "$target"
	echo "Installed $(git rev-parse --short HEAD) at $target."
	echo "If Claude Code or Codex used Scritto from the build folder, set them up again in Scritto's Connections."
	;;
*)
	echo "Usage: $0 [install | --no-build | uninstall]" >&2
	exit 2
	;;
esac
