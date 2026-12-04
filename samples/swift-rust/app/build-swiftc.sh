#!/usr/bin/env bash
# Fallback build without SwiftPM: calls swiftc directly.
# Use it when `swift build` can't load Package.swift (seen with a Command Line
# Tools install whose libPackageDescription.dylib didn't match its
# PackageDescription.swiftinterface: "Undefined symbols ... Package.__allocating_init").
# Run ../build.sh first. Output: .build-swiftc/ScrittoSample
#
# SDK: the macOS 27 SDK makes SwiftUI's @State a macro whose plugin
# (SwiftUIMacros) ships only with Xcode, so without Xcode we pick the newest
# MacOSX26*.sdk. Override with SDK=/path/to/MacOSX.sdk.
set -euo pipefail
cd "$(dirname "$0")"

CLT=/Library/Developer/CommandLineTools/SDKs
SDK="${SDK:-$(ls -d "$CLT"/MacOSX26*.sdk 2>/dev/null | sort -V | tail -1)}"
SDK="${SDK:-$(xcrun --show-sdk-path)}"
TARGET="$(uname -m)-apple-macosx14.0"
OUT=.build-swiftc
mkdir -p "$OUT"
echo "==> SDK: $SDK"

swiftc -sdk "$SDK" -target "$TARGET" -O -wmo -parse-as-library \
  -module-name ScrittoCore -emit-module -emit-module-path "$OUT/ScrittoCore.swiftmodule" \
  -I Sources/scritto_coreFFI/include -c -o "$OUT/ScrittoCore.o" \
  Sources/ScrittoCore/scritto_core.swift

swiftc -sdk "$SDK" -target "$TARGET" -O -wmo -parse-as-library \
  -module-name ScrittoSample -I "$OUT" -I Sources/scritto_coreFFI/include \
  Sources/ScrittoSample/*.swift "$OUT/ScrittoCore.o" \
  -L RustLib -lscritto_core -o "$OUT/ScrittoSample"

echo "Done. Run: $OUT/ScrittoSample"
