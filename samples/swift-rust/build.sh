#!/usr/bin/env bash
# Builds the Rust core for macOS and prepares the SwiftPM package in app/.
#   ./build.sh            host architecture only (fast)
#   UNIVERSAL=1 ./build.sh  arm64 + x86_64
set -euo pipefail
cd "$(dirname "$0")"

if [[ "$(uname)" != "Darwin" ]]; then
  echo "build.sh needs macOS (lipo, xcodebuild). On Linux run: cargo test" >&2
  exit 1
fi

case "$(uname -m)" in
  arm64) HOST=aarch64-apple-darwin ;;
  *)     HOST=x86_64-apple-darwin ;;
esac
TARGETS=("$HOST")
[[ "${UNIVERSAL:-0}" == 1 ]] && TARGETS=(aarch64-apple-darwin x86_64-apple-darwin)

export MACOSX_DEPLOYMENT_TARGET=14.0
rustup target add "${TARGETS[@]}" >/dev/null

LIBS=()
for t in "${TARGETS[@]}"; do
  echo "==> cargo build --release --target $t"
  cargo build --release -p scritto_core --target "$t"
  LIBS+=("target/$t/release/libscritto_core.a")
done

rm -rf build && mkdir -p build/headers build/bindings
lipo -create "${LIBS[@]}" -output build/libscritto_core.a

echo "==> generating Swift bindings (UniFFI)"
cargo run -q -p uniffi-bindgen -- generate \
  --library "target/$HOST/release/libscritto_core.dylib" \
  --language swift --out-dir build/bindings

cp build/bindings/scritto_coreFFI.h build/headers/
cp build/bindings/scritto_coreFFI.modulemap build/headers/module.modulemap

echo "==> packaging XCFramework"
rm -rf app/Frameworks/scritto_coreFFI.xcframework
mkdir -p app/Frameworks
xcodebuild -create-xcframework \
  -library build/libscritto_core.a -headers build/headers \
  -output app/Frameworks/scritto_coreFFI.xcframework >/dev/null

cp build/bindings/scritto_core.swift app/Sources/ScrittoCore/scritto_core.swift

echo
echo "Done. Run the app with:  cd app && swift run"
echo "or open app/Package.swift in Xcode and press Run."
