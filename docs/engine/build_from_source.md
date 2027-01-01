---
title: Build from source | Kaiju Engine
---

# Build from source

## Prerequisites

Use Go 1.27 or newer on amd64 or arm64. The desktop engine, editor and generated games
build with `CGO_ENABLED=0` and need no C compiler, Vulkan headers or import libraries.
You still need a Vulkan driver at runtime and the [Vulkan SDK](https://vulkan.lunarg.com/sdk/home)
for shader development and validation tools.

From `src`, set `$env:CGO_ENABLED = "0"` in PowerShell or `export CGO_ENABLED=0`
in a POSIX shell, then run the desired build.

```sh
go build -tags="debug,editor,filedrop" -o ../ ./
go run ./generators/embed_src build -ldflags="-s -w" -o ../ ./
go build -o ../bin/ ./
```

The first command embeds the current sources and editor assets directly.
The second builds a smaller release editor with a fresh compressed archive
private to that build. For a compressed debug build, use
`go run ./generators/embed_src -tags="debug,editor,filedrop" build -o ../ ./`.
Both ignore any old `src.zip` in the checkout. The `rawsrc` tag still reads
files from the checkout at runtime.

The last command builds the sample game. Editor-launched game and plugin builds
default to CGO disabled. To use a plugin or game that requires CGO, launch the
editor with an explicit `CGO_ENABLED=1` in its process environment and set the same
value in that project's debugger configuration. Android packaging sets its own environment.

## Windows development

Use 64-bit Go. The window backend loads XInput from the system. Run
`..\kaijuengine.com.exe -win32test` to test the window and input loop independently
of GPU and audio initialization. Close the window to exit.

Kaiju looks for `vulkan-1.dll` in System32 first. If the system loader is
unavailable, set `KAIJU_VULKAN_LOADER` to the absolute path of a trusted loader
such as `C:\msys64\mingw64\bin\vulkan-1.dll`. When this variable is unset,
Kaiju tries `%VULKAN_SDK%\Bin\vulkan-1.dll` if the SDK is configured.

### Windows editor display scaling

Choose [UI scale](../editor/settings.md#interface) in Settings → Editor → Interface to set a persistent size or leave it on Automatic.

Kaiju requests per-monitor DPI awareness before creating its first window.
The editor uses the monitor scale for layout and renders in physical pixels.
Moving the window between monitors updates the scale. Set
`$env:KAIJU_UI_SCALE='1'` in PowerShell before launching to force 100%.
Remove the override with `Remove-Item Env:KAIJU_UI_SCALE` before the next launch.

Games use the requested client pixel dimensions by default. Implement
`AutomaticWindowScaling() bool` returning `true` to use logical startup
dimensions and scale UI with the monitor. Use `Window.ScalePixels(n)` for
manual layout and update it on `Window.OnDisplayScaleChanged`. CSS lengths
already scale. Mouse positions and `Window.SetSize` use client pixels.

## Linux development

Linux and SteamOS need glibc, pthreads and the Vulkan loader. The same
`CGO_ENABLED=0` build supports both window systems.

- **Wayland** loads `libwayland-client.so.0` (1.20 or newer) and
  `libxkbcommon.so.0` directly. The compositor must support xdg-shell.
  Install `libwayland-cursor.so.0` for themed cursors on desktops without
  the cursor shape protocol. Vulkan presents to the native Wayland surface.
  The compositor controls placement and focus. Server decorations, icons,
  relative motion, confinement and cursor warps depend on its protocols.
  Screen dimensions in millimeters are estimates. Internal drags stay on
  their originating surface. File managers can drop local file URIs.
- **X11 and XWayland** use `libX11.so.6`, `libXcursor.so.1` and
  `libXrandr.so.2` with RandR 1.5. The optional `libXi.so.6` enables
  XInput 2.1 smooth scroll axes and XInput 2.4 pinch, rotation and swipes
  when the server delivers them. XWayland may combine device sources.

By default Kaiju tries Wayland when `WAYLAND_DISPLAY` or `WAYLAND_SOCKET`
is nonempty or `XDG_SESSION_TYPE=wayland`. If native window creation fails
and `DISPLAY` is nonempty, it tries X11. Other sessions use X11 directly.
X11 and offscreen rendering do not load the Wayland bindings.

To require a specific backend, launch the editor or game with
`KAIJU_WINDOW_BACKEND=wayland` or `KAIJU_WINDOW_BACKEND=x11`. A forced
backend reports an error if unavailable. Unset the variable or use
`auto` to restore automatic selection. For example, to check native
Wayland from the repository root, run
`env -u DISPLAY KAIJU_WINDOW_BACKEND=wayland ./kaijuengine.com`.

Run the window tests from `src` on isolated displays. They exercise the
clipboard and pointer. For X11 use
`KAIJU_TEST_WINDOW=1 xvfb-run -a -s "-noreset -screen 0 1280x720x24" go test -count=1 -tags=filedrop ./platform/windowing`.
In a Wayland session use
`env -u DISPLAY KAIJU_TEST_WAYLAND=1 go test -count=1 -tags=filedrop -run TestWayland ./platform/windowing`.
For hidden captures, set the compositor scale to 150% and run
`env -u DISPLAY CGO_ENABLED=0 KAIJU_TEST_VULKAN=1 KAIJU_WINDOW_BACKEND=wayland go test -count=1 -tags=debug,editor,filedrop,rawsrc -run '^TestUIRender' ./editor/automation`.
Hidden targets keep their requested pixel dimensions.

### Linux editor display scaling

Choose [UI scale](../editor/settings.md#interface) in Settings → Editor → Interface to set a persistent size or leave it on Automatic.

On Wayland the compositor's preferred fractional scale takes precedence.
Some desktops report it only after the first frame. With viewporter and
fractional scaling, Kaiju can estimate the initial scale from xdg-output
when the monitors agree. Otherwise it uses the integer output scale or
100% until the compositor identifies the target. Input uses the actual
width and height ratios so each dimension can round independently.

On X11 and XWayland the editor follows scale changes at startup and while
running. It uses the XSettings window scale first, then XSettings font DPI, then
`Xft.dpi` from the X resource database. Without a usable value it uses 1.
XWayland can expose one application scale for all monitors and let the
compositor handle the remaining fractional scaling. The value reported by
Kaiju can therefore differ from the percentage in GNOME Displays.

To override automatic scaling, run `KAIJU_UI_SCALE=1.75 ./kaijuengine.com`
from the repository root. Set it to `1` to force 100% application scaling.
Unset the variable and restart to restore the saved preference. The editor
constrains its initial client size to the available monitor work area.

Games keep their requested pixel dimensions by default. Implement
`AutomaticWindowScaling() bool` returning `true` on the game to opt into
logical startup dimensions on Linux. Use `Window.UIScale()` for the effective
scale and `Window.ScalePixels(n)` for logical UI lengths in Go. Recalculate
manual layouts on `Window.OnDisplayScaleChanged`. CSS lengths already scale.
Mouse positions, actual window dimensions, render targets and `SetSize` use
client pixels.

To exercise live 100% → 175% → 100% transitions with software or hardware
Vulkan, run these commands from `src` on Linux. The test controls X settings,
so use an isolated X server.

```sh
unset KAIJU_UI_SCALE
CGO_ENABLED=0 go build -tags=debug,editor,filedrop,rawsrc -o ../kaiju ./
CGO_ENABLED=0 KAIJU_TEST_WINDOW=1 KAIJU_TEST_SCALE_EDITOR="$(realpath ../kaiju)" \
  xvfb-run -a --server-args="-screen 0 2880x1800x24" go test -count=1 ./platform/windowing
```

On GNOME Wayland, compare the editor with a desktop application at 100%,
150%, 175% and 200%. Change scale in both directions with the editor open,
including while maximized. Check menu clicks, stage viewport edges,
drag previews, and moving between monitors. Repeat with the override set to
`1` and check for unintended extra scaling by the application.

## macOS development

Install MoltenVK and set `VULKAN_SDK` to the SDK's macOS directory if it is outside
the normal library search paths. The editor uses AppKit on the process main thread.
Use Cmd for keyboard shortcuts. Set `KAIJU_VULKAN_USE_LOADER=1` to try the Vulkan
loader before MoltenVK.

## iOS and iPadOS development

The experimental iOS target uses UIKit, Go and Vulkan through MoltenVK.
Start on an Apple silicon Mac with full Xcode, the iPhoneOS SDK, Go 1.27+,
`glslc` on PATH and the Vulkan SDK's dynamic MoltenVK XCFramework.

### Building iOS apps in the editor

Use a [project runtime](project_engines.md) with iOS support. Press **Cmd+B**,
choose **iOS** or **iOS Simulator**, then select **Debug** or **Release**.
Both configurations package the entry Stage and game assets into the app.

- **Build** creates a native arm64 `.app` under
  `build/ios/<configuration>-<sdk>/Products/`. Without a team ID, device builds
  are unsigned. These are local builds, separate from App Store distribution.
- **Build & Open** opens the folder containing the app in Finder.
- **Build & Run** installs and launches the app. For **iOS Simulator**, start
  one iPhone or iPad in Simulator first. No signing team is needed. Simulator
  graphics support is limited, so test shaders on hardware as well.

For an iPhone or iPad, sign in to Xcode, pair and unlock the device, and
enable Developer Mode. Set a unique **Bundle identifier** in **Settings →
Project → iOS**, then enter your **Apple team ID** in **Settings → Editor →
Build tools**. The editor uses Xcode automatic signing and allows provisioning
updates. If several devices are available, enter a device name or UDID under
**iOS device**. Leave Settings to save. Keep the bundle ID stable across builds
to preserve installed app data.

For a Personal Team, use **Build & Run** for the first signed build. If the
command-line tools cannot create a profile, Kaiju opens the generated project
in Xcode in the background and retries. If Xcode needs your attention, check
**Signing & Capabilities** on the generated target and retry in the editor.
If the iPad or iPhone locks during installation, unlock it and choose
**Retry Run** to reuse the built app.

The editor checks **MoltenVK XCFramework** in Build tools, then
`MOLTENVK_XCFRAMEWORK`, then `~/VulkanSDK/*/iOS/lib/MoltenVK.xcframework`.
The generated Xcode project is disposable. Keep any source icon catalog at
`ios/Assets.xcassets/AppIcon.appiconset` in the game project. The editor
supplies the UIKit bridge through a Go build overlay unless the project has
`src/main.ios.go` or `src/main_ios.go`. For older projects, check that
`src/main.darwin.go` starts with `//go:build darwin && !ios`.

Attached automation can pass `platform="ios"` or `platform="ios-simulator"`
to `editor.build`, `editor.buildAndOpen` and `editor.buildAndRun`.
Check `actions.can_run` first and poll `actions.status` with the job ID.

### Building the reference app

From the repository root, verify the tools and build the reference app.

```sh
xcodebuild -version
xcrun --sdk iphoneos --show-sdk-version
tools/ios/build.sh iphoneos
open tools/ios/KaijuSphere.xcodeproj
```

Sign in to Xcode, pair the device and enable Developer Mode. Select a team
under Signing & Capabilities, use a unique bundle identifier and choose
the iPad as the run destination. Press Run. For the arm64 simulator, stage
with `tools/ios/build.sh iphonesimulator` and choose an iPad simulator.
Repeat staging after changing Go or shader sources. See the
[test app guide](../../tools/ios/README.md) for local signing overrides,
input checks and shader limits.

### Building an application

These manual steps are for staging a project from a source checkout.
The editor handles staging automatically.

Build the desktop editor above so `kaijuengine.com` sits in the repository
root. Use a [project runtime](project_engines.md) that includes iOS support.
To switch an existing project to this editor's managed SDK, run the following
from the repository root. This updates the project's `engine.json` pin.

```sh
project="$HOME/Documents/MyApp"
./kaijuengine.com -engineproject="$project" -enginemode=managed
```

For a project with Kaiju's standard `_main(platformState any) error` startup,
copy the [iOS bridge](../../src/editor/project/ios/main.ios.go.txt) into the main package
once. If the project has its own iOS entry point, merge the callbacks there.
Use `//go:build darwin && !ios` for the AppKit entry point. Go also selects
Darwin sources when targeting iOS.

```sh
cp -n src/editor/project/ios/main.ios.go.txt "$project/src/main.ios.go"
./kaijuengine.com validate --project "$project"
tools/ios/build.sh iphoneos "$project" MyApp com.example.myapp
open "$project/build/ios/MyApp.xcodeproj"
```

Replace `MyApp` and `com.example.myapp` with a target name and a unique bundle
identifier. Use the same identifier on subsequent installs to retain app data.
Set `DEVELOPMENT_TEAM = YOUR_TEAM_ID` in the ignored
`tools/ios/Signing.local.xcconfig`. Select your device in Xcode and press Run.
Repeat the build script after changing Go code, assets or the runtime. Keep
`build/` out of version control. The script regenerates the Xcode project.

For a Home Screen icon, add an Xcode asset catalog at
`ios/Assets.xcassets` in your application project. Create an iOS App Icon
set named `AppIcon` with an opaque 1024×1024 PNG in the single-size slot.
Keep the catalog in version control. Re-run the build script to link it
into the generated target. Xcode produces the device-specific icons.

The script packages `game.dat` with the desktop editor, compiles the project's
arm64 Go archive with CGO and the selected SDK, and stages the dynamic
MoltenVK framework. The [UIKit host](../../src/editor/project/ios/main.m) drives frames,
touches and Apple Pencil events. The bridge uses the screen scale for UI
layout at startup, so a 2× display uses two pixels per UI point. Keep the
drawable and pointer coordinates in physical pixels. Use
`filesystem.GameDirectory()` for saves. Bundled resources are read-only.

Test rotation, touch targets, Pencil pressure and reopening saved files on
hardware. The simulator has additional graphics limits. See the
[simulator application check](../../tools/ios/README.md#testing-an-application-in-the-simulator)
for an isolated test using simplified stock shaders.

### Text entry on iOS

Focusing a Kaiju input or editable text area opens the system keyboard.
The UIKit host resizes the drawable above a docked keyboard, so use
responsive layouts and test short windows in landscape. Re-run the build
script to update the UIKit host when upgrading an existing app.

Use `inputmode="numeric"` for a digit keyboard on a text field, or call
`input.SetInputMode("numeric")` before focusing it. This hint leaves
validation unchanged. Other hints include `decimal`, `tel`, `email`, `url`
and `none`. Without a hint, Kaiju uses the field type.

Return submits a single-line field and inserts a newline in a text area.
Done finishes editing. The control handles selection, deletion and change
events. Applications don't need to convert individual key codes into text.

### Files and sharing on iOS

Use `windowing.NewDocumentPicker(host.Window)` and follow the
[mobile picker example](#android-document-picker-and-sharing). Keep the
frame loop running while Files is open. A canceled request completes with
`context.Canceled`. The desktop `OpenDialog` API is unavailable on iOS.

Create an empty staging file under `filesystem.GameDirectory()` or the
app's temporary directory. Pass its absolute path, a MIME type and a byte
limit to `Open`. Use `image/png` for PNGs, `image/*` for images or `*/*` for
unknown document types. Kaiju coordinates the read with the file provider,
copies the data on a worker thread and releases access. Validate the bytes
before use. Remove the staging file after processing, including on failure.

`Create` exports a copy through Files. `Share` presents the iOS share sheet.
Supply a filename without directories and keep the private source until
`Poll` returns completion. Re-stage older Xcode projects with the current
build script to link the UniformTypeIdentifiers framework.

## Signing nightly editor updates

The nightly workflow builds the standalone recovery helper before embedding
the source archive. Release maintainers can enable in-editor updates by
configuring two GitHub Actions settings for the repository.

* Store the standard base64 encoding of a randomly generated 32-byte
  Ed25519 seed in the secret `KAIJU_NIGHTLY_SIGNING_SEED`. Keep it out of
  build flags, logs, source files and published artifacts.
* Set the variable `KAIJU_NIGHTLY_PUBLIC_KEYS` to the standard base64 encoding
  of its 32-byte public key. To rotate keys, publish a build that trusts both
  keys (comma-separated, no spaces) before changing the signing seed.

With the variable unset, nightlies remain manual downloads. Once configured,
the release job on master signs `nightly.json` and checks `nightly.sig`
against the embedded public keys before publishing. Missing or mismatched
signing material stops that release. Download the first signed build manually
and verify an update to a second signed build on each desktop platform.

## Native bindings and upgrades

When changing Go versions, run the driver tests from `src` on each desktop.
Set `$env:KAIJU_TEST_VULKAN = "1"` in PowerShell or `export KAIJU_TEST_VULKAN=1`
in a POSIX shell, then run the following with CGO disabled.

```sh
go test -count=1 ./platform/dynlib ./rendering/vulkan ./rendering
```

The driver test creates a Vulkan instance and device, maps memory, submits command
buffers and tears down the device without opening a window. On Linux this command
also runs `TestPthreadCalls`. The thread startup hooks in `platform/dynlib` supply
the thread-local storage graphics drivers expect on Go 1.27. Linux builds
with CGO enabled use the toolchain's thread support and locate the system loader
through `/proc/self/maps`.

Exercise live resizing, input and file drops in the editor on both macOS architectures.

The `steam` build tag loads the Steamworks runtime dynamically. Ship
`steam_api64.dll` on Windows or `libsteam_api.so` on Linux alongside the executable.

**Migration note** — The standalone `kaijuengine.com/rendering/svg` rasterizer has
been removed. Use [SVG source assets](../editor/content/workspace.md#svg-source-assets)
and `kaijuengine.com/engine/assets/svg` for validated source and metadata.
Replace `RenderString` or `RenderFile` with `svg.Parse(data)` followed by
`doc.Rasterize(width, height)` for a straight-alpha Go image. Use the normal
texture cache to display an imported SVG.

## KTX2 hardware regression tests

The [Direct3D 12](direct3d12.md#verify-both-backends), [WebGPU](webgpu.md#browser-checks)
and Android Vulkan checks compare 255 GPU texels per backend against
[independent RGBA references](../../src/rendering/loaders/gltfcodec/basis/README.md#test-fixtures).
They cover ETC1S, raw UASTC and Zstandard-compressed UASTC, including
alpha and all four mip levels. Use `-count=1` so Go tests the connected hardware.

For Android, connect one authorized ARM64 device with Vulkan ASTC LDR support.
With multiple devices, set `ANDROID_SERIAL` to the desired serial from
`adb devices`. Put `adb` and `glslc` on PATH and run from `src` on Windows,
Linux or macOS.

```powershell
$env:KAIJU_TEST_ANDROID_ASTC = "1"
go test -count=1 -v -run '^TestBasisTextureAndroidASTC$' ./rendering
Remove-Item Env:KAIJU_TEST_ANDROID_ASTC
```

The host cross-compiles the Go test for Android, runs it over ADB in a
temporary directory under `/data/local/tmp` and removes that directory
on completion. The device uploads the KTX2 textures and samples them in a
Vulkan compute shader. The test runs offscreen without installing an app.

## Audio

Kaiju builds its SoLoud mixer and decoders from Go source. You can skip the native SoLoud build and remove any old `libsoloud` link flags from your build scripts.

Windows uses WASAPI by default and macOS uses CoreAudio. Linux, SteamOS, iOS and Android default to `NoSound`, which advances playback silently. On Linux and SteamOS, add `soloud_openal` (amd64) or `soloud_oss` to your build tags to enable device output.

To build the editor with OpenAL on Linux amd64, install `libopenal.so.1` and run the following command from `src`.

```sh
go build -tags="debug,editor,filedrop,soloud_openal" -o ../ ./
```

Check `host.Audio().BackendName()` at runtime to see which backend initialized. See the [SoLoud README](https://github.com/KaijuEngine/kaiju/blob/master/src/soloud/README.md) for the full backend matrix and audio tests.

## Compiling Android
Android retains the NDK NativeActivity bridge and CGO for Go's external shared-library link. Set `NDK_HOME` and run the generator from `src`.
```sh
go run ./generators/engine_builds/engine_builds_android
```

### Android document picker and sharing

Build the editor and the game's managed SDK from the same Kaiju revision.
The generated Activity, manifest, provider paths and shrinker rules live in
`src/editor/project_templates/android`. Kaiju preserves existing Android
projects. For an older project, back up `build/android` and move it aside
before building again. Reapply any customizations to the regenerated project.
A missing Activity method produces a launch error instead of a JNI crash.

Use `windowing.NewDocumentPicker(host.Window)` once per window. A nil picker
means the platform uses another mechanism, such as desktop file dialogs.
Start a request on the window thread, check the returned error and keep
the event loop running. Call `Poll` once per update until `done` is true.

```go
// Start with an empty, private file under the app's files or cache directory.
err := picker.Open(stagingPath, "image/png", 32<<20)
```

```go
// In the same window's update loop after successful submission.
if name, done, err := picker.Poll(); done {
    defer os.Remove(stagingPath)
    switch {
    case errors.Is(err, context.Canceled):
        return
    case err != nil:
        slog.Error("import failed", "error", err)
    default:
        // Read stagingPath here. Treat name as untrusted display metadata.
        slog.Info("document ready", "displayName", name)
    }
}
```

Use `Create(path, "drawing.png", "image/png")` to copy a completed private
file to a user-selected destination or `Share(path, "drawing.png", "image/png")`
to open the system chooser. Keep the source until completion. A successful
share means the chooser opened. Android grants temporary read access to
a separate cache copy. The next share prunes copies older than 24 hours.

Only one request may be pending. The caller owns its staging files, including
cleanup on cancellation, errors and a later launch after process death.
The bridge handles content URIs and streams on Android. It retains no
long-term permission and requires no broad storage permission.
