#!/bin/bash
# Build the Go bridge and stage the stock integration-test resources.
set -euo pipefail
cd "$(dirname "$0")/../../src"
sdk=${1:-iphoneos}
case "$sdk" in
    iphoneos) target=arm64-apple-ios16.0 ;;
    iphonesimulator) target=arm64-apple-ios16.0-simulator ;;
    *) echo "Expected iphoneos or iphonesimulator" >&2; exit 2 ;;
esac
out="$PWD/../tools/ios/build/$sdk"
mkdir -p "$out/game_content"
export GOOS=ios GOARCH=arm64 CGO_ENABLED=1
export CC="$(xcrun --sdk "$sdk" --find clang)"
export CGO_CFLAGS="-isysroot $(xcrun --sdk "$sdk" --show-sdk-path) -target $target"
export CGO_LDFLAGS="$CGO_CFLAGS"
go build -buildmode=c-archive -o "$out/Kaiju.a" ./integration_testing/ios
content=editor/editor_embedded_content/editor_content
for dir in renderer/{materials,passes,pipelines,shaders,spv} textures; do
    cp "$content/$dir/"* "$out/game_content/"
done

# Use the dynamic XCFramework slice matching the chosen SDK.
if [[ -z "${MOLTENVK_XCFRAMEWORK:-}" ]]; then
    frameworks=("$HOME"/VulkanSDK/*/iOS/lib/MoltenVK.xcframework)
    MOLTENVK_XCFRAMEWORK="${frameworks[${#frameworks[@]}-1]}"
fi
slice=ios-arm64
if [[ $sdk == iphonesimulator ]]; then slice=ios-arm64_x86_64-simulator; fi
ditto "$MOLTENVK_XCFRAMEWORK/$slice/MoltenVK.framework" "$out/MoltenVK.framework"

unset GOOS GOARCH CC CGO_CFLAGS CGO_LDFLAGS
CGO_ENABLED=0 go run ./integration_testing/ios/shaders "$out/game_content"
