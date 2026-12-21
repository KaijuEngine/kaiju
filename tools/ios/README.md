# Kaiju iOS sphere test

This standalone integration target runs Kaiju's Go host on a UIKit view through
MoltenVK. It uses the shared red sphere mesh, camera and drawing code. There
is no game project or Stage to export. The app keeps displaying the sphere
after it writes the first capture to its own Documents/sphere.png.

## Build and run

Use an Apple silicon Mac with full Xcode selected, Go 1.27 or newer, and
glslc on PATH. Install the dynamic MoltenVK XCFramework from the Vulkan SDK.
The build searches ~/VulkanSDK/*/iOS/lib by default. Set
MOLTENVK_XCFRAMEWORK to the full path to MoltenVK.xcframework to override it.

From the repository root, stage the Go archive, header, stock resources and
platform-specific framework before building with Xcode. Repeat the staging
command whenever the engine, test or shaders change.

```sh
tools/ios/build.sh iphoneos
open tools/ios/KaijuSphere.xcodeproj
```

For local signing, create `tools/ios/Signing.local.xcconfig` with a line
like `DEVELOPMENT_TEAM = YOUR_TEAM_ID`. This file is ignored by Git.
You can also select your team in the target’s Signing & Capabilities tab.
Use a unique bundle identifier if necessary. Choose a paired iPad with
Developer Mode enabled and press Run. Keep personal signing settings local.
The deployment target is iOS 16 or newer.

For an Apple silicon simulator, run `tools/ios/build.sh iphonesimulator`
and select an iPad simulator in Xcode. To build and run from the shell
with one booted simulator, use the following commands from the repository root.

```sh
cd tools/ios
./build.sh iphonesimulator
xcodebuild -project KaijuSphere.xcodeproj -scheme KaijuSphere \
  -derivedDataPath "$PWD/build/Derived" -destination 'generic/platform=iOS Simulator' build
xcrun simctl install booted build/Derived/Build/Products/Debug-iphonesimulator/KaijuSphere.app
xcrun simctl launch --terminate-running-process booted com.kaijuengine.SphereTest
```

Look for a shaded red sphere centered on dark gray, with a brighter upper
right. The console prints `Kaiju sphere verified` after a framebuffer check.
For a fresh visual check use `xcrun simctl io booted screenshot build/ipad.png`.

## Finger and Apple Pencil checks

After the initial red frame, drag anywhere on the view. One finger moves
the orange sphere. With two or more fingers it turns green and follows
their center. Pencil contact takes priority over fingers and turns the
sphere cyan. Pressure changes its size. Lift to leave a red sphere at the
last position. On hover-capable devices a small cyan sphere tracks hover.

The input report in the app's Documents/input.json records the types of
events seen by Kaiju and the maximum finger count, without recording paths.
It resets on launch. Read it from the connected iPad with this command.

```sh
xcrun devicectl device copy from --device "$DEVICE" --domain-type appDataContainer \
  --domain-identifier com.kaijuengine.SphereTest --source Documents/input.json \
  --destination "$PWD/input.json"
```

The UIKit bridge forwards direct touches to Window.Touch and Pencil to
Window.Stylus. SX/SY use drawable pixels measured from the top left. X/Y
use the bottom left, matching Cursor.Position(). Pencil pressure is force
divided by the maximum possible force and clamped to 0–1. Ordinary finger
contact has unit pressure. The window polls the latest move for each
frame, preserving separate press and release frames like Android.
Resizing or losing focus cancels contacts. The bridge does not provide
stroke history, tilt, barrel roll or Pencil shortcuts.

## Scope

The simulator lacks sampler arrays and tessellation. The test builds scalar
sampler variants of Basic and Combine into its own bundle, without shadow
maps, outline or post effects. It leaves stock engine assets unchanged.
Passing this test does not establish general material compatibility.

UIKit owns one Metal layer and sends drawable pixel sizes on active display
ticks. Keyboard, audio output, desktop shell operations
and full background recovery are outside this test. The platform code uses
fallback display density and power information.
