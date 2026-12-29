#!/bin/sh
# Prints the version in the code at FOLDER, or in this one: packaging/version.sh [FOLDER]
sed -n 's/^pub const VERSION: str = "\(.*\)"$/\1/p' "${1:-$(dirname "$0")/..}/core/build_settings.blood"
