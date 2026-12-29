#!/bin/sh
# AppRun, which the AppImage starts. It starts Scritto with its own fonts. The AppImage can also be called with
# --install and --remove (install.sh), and under the name scritto-mcp, which is how Claude Code and Codex start that program.
here=$(dirname "$(readlink -f "$0")")
case ${1:-} in --install | --remove) exec "$here/install.sh" "$1" ;; esac
[ "$(basename "${ARGV0:-}")" != scritto-mcp ] || exec "$here/scritto-mcp" "$@"
# The folder of a running AppImage has another name each time, so Claude Code and Codex get a link to the AppImage.
if [ -n "${APPIMAGE:-}" ]; then
  links=${XDG_DATA_HOME:-$HOME/.local/share}/scritto
  mkdir -p "$links" && ln -sfn "$APPIMAGE" "$links/scritto-mcp" && export SCRITTO_MCP="$links/scritto-mcp"
fi
exec "$here/Scritto" --fonts "$here/fonts" "$@"
