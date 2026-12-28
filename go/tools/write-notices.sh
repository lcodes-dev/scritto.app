#!/bin/sh
# Writes the licences of Go, of every module in the app and of its fonts: go/tools/write-notices.sh > FILE
# It asks Go which modules the build for this computer has, so the list is never out of date.
set -eu
cd "$(dirname "$0")/.."
notice() { # name, licence file
	printf '%s\n%s\n\n' "================================================================================" "$1"
	cat "$2"
	printf '\n\n'
}
notice "Go $(go env GOVERSION)" "$(go env GOROOT)/LICENSE"
modules="$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/scritto ./cmd/scritto-mcp | sort -u)"
echo "$modules" | while read -r path version folder; do
	for file in "$folder"/LICENSE*; do notice "$path $version, $(basename "$file")" "$file"; done
done
for file in screens/fonts/*-OFL.txt; do notice "The font $(basename "$file" -OFL.txt)" "$file"; done
