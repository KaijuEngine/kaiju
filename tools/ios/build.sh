#!/bin/bash
# Stage the sphere test or a packaged Kaiju project for Xcode.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
sdk=${1:-iphoneos}
case "$sdk" in
    iphoneos) target=arm64-apple-ios16.0 ;;
    iphonesimulator) target=arm64-apple-ios16.0-simulator ;;
    *) echo "Expected iphoneos or iphonesimulator" >&2; exit 2 ;;
esac
if [[ $# -eq 1 || $# -eq 0 ]]; then
    cd "$root/src"
    target_dir="$root/tools/ios"
    package=./integration_testing/ios
elif [[ $# -eq 4 ]]; then
    project=$(cd "$2" && pwd -P)
    name=$3
    bundle=$4
    if [[ ! $name =~ ^[a-zA-Z][a-zA-Z0-9_-]*$ || ! $bundle =~ ^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+$ ]]; then
        echo "Use an alphanumeric target name and a reverse-DNS bundle ID." >&2
        exit 2
    fi
    # The editor launches Go with GOTOOLCHAIN=local. Use the checkout's Go.
    goroot=$(cd "$root/src" && go env GOROOT)
    export PATH="$goroot/bin:$PATH"
    CGO_ENABLED=0 "$root/kaijuengine.com" build --project "$project" --release
    cd "$project/src"
    target_dir="$project/build/ios"
    package=.
else
    echo "Usage: $0 [iphoneos|iphonesimulator [PROJECT NAME BUNDLE_ID]]" >&2
    exit 2
fi
out="$target_dir/build/$sdk"
mkdir -p "$out"
export GOOS=ios GOARCH=arm64 CGO_ENABLED=1
export CC="$(xcrun --sdk "$sdk" --find clang)"
export CGO_CFLAGS="-isysroot $(xcrun --sdk "$sdk" --show-sdk-path) -target $target"
export CGO_LDFLAGS="$CGO_CFLAGS"
go build -buildmode=c-archive -o "$out/Kaiju.a" "$package"

# Use the dynamic XCFramework slice matching the chosen SDK.
if [[ -z "${MOLTENVK_XCFRAMEWORK:-}" ]]; then
    frameworks=("$HOME"/VulkanSDK/*/iOS/lib/MoltenVK.xcframework)
    MOLTENVK_XCFRAMEWORK="${frameworks[${#frameworks[@]}-1]}"
fi
slice=ios-arm64
if [[ $sdk == iphonesimulator ]]; then slice=ios-arm64_x86_64-simulator; fi
ditto "$MOLTENVK_XCFRAMEWORK/$slice/MoltenVK.framework" "$out/MoltenVK.framework"

unset GOOS GOARCH CC CGO_CFLAGS CGO_LDFLAGS
if [[ $package == . ]]; then
    template="$root/tools/ios"
    xcode="$target_dir/$name.xcodeproj"
    mkdir -p "$xcode"
    cp "$template/main.m" "$target_dir/"
    cp "$project/build/game.dat" "$out/"
    printf '#include "%s/Signing.xcconfig"\n' "$template" > "$target_dir/Signing.xcconfig"
    sed -e "s/KaijuSphere/$name/g" -e "s/com.kaijuengine.SphereTest/$bundle/g" \
        -e 's/game_content/game.dat/g' -e 's/lastKnownFileType = folder;/lastKnownFileType = file;/' \
        "$template/KaijuSphere.xcodeproj/project.pbxproj" > "$xcode/project.pbxproj"
    echo "Staged $xcode"
    exit 0
fi
mkdir -p "$out/game_content"
content=editor/editor_embedded_content/editor_content
for dir in renderer/{materials,passes,pipelines,shaders,spv} textures; do
    cp "$content/$dir/"* "$out/game_content/"
done
CGO_ENABLED=0 go run ./integration_testing/ios/shaders "$out/game_content"
