#!/bin/sh
# Starts the Scritto next to this file, wherever that is, with its own fonts.
here=$(dirname "$(readlink -f "$0")")
exec "$here/Scritto" --fonts "$here/fonts" "$@"
