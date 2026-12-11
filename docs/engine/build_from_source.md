---
title: Build from source | Kaiju Engine
---

# Build from source

## Prerequisites

Use Go 1.26 or newer on amd64 or arm64. The desktop engine, editor and generated games
build with `CGO_ENABLED=0` and need no C compiler, Vulkan headers or import libraries.
You still need a Vulkan driver at runtime and the [Vulkan SDK](https://vulkan.lunarg.com/sdk/home)
for shader development and validation tools.

From `src`, set `$env:CGO_ENABLED = "0"` in PowerShell or `export CGO_ENABLED=0`
in a POSIX shell, then run the desired build.

```sh
go build -tags="debug,editor,filedrop" -o ../ ./
go build -ldflags="-s -w" -tags="editor" -o ../ ./
go build -o ../bin/ ./
```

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

## Linux development

Linux and SteamOS require glibc, pthreads, an X11 display (or XWayland),
`libX11.so.6`, `libXcursor.so.1`, `libXrandr.so.2` with RandR 1.5, and the Vulkan loader.
For a headless window test use `KAIJU_TEST_WINDOW=1 xvfb-run -a go test ./platform/windowing`.

## macOS development

Install MoltenVK and set `VULKAN_SDK` to the SDK's macOS directory if it is outside
the normal library search paths. The editor uses AppKit on the process main thread.
Use Cmd for keyboard shortcuts. Set `KAIJU_VULKAN_USE_LOADER=1` to try the Vulkan
loader before MoltenVK.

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
the thread-local storage graphics drivers expect on Go 1.26 and 1.27. Linux builds
with CGO enabled use the toolchain's thread support and locate the system loader
through `/proc/self/maps`.

Exercise live resizing, input and file drops in the editor on both macOS architectures.

The `steam` build tag loads the Steamworks runtime dynamically. Ship
`steam_api64.dll` on Windows or `libsteam_api.so` on Linux alongside the executable.

**Migration note** — The standalone `kaijuengine.com/rendering/svg` rasterizer has
been removed. The editor continues to import SVG source as text. External callers
of `RenderString` or `RenderFile` must migrate their rasterization step before upgrading.

## Audio

Kaiju builds its SoLoud mixer and decoders from Go source. You can skip the native SoLoud build and remove any old `libsoloud` link flags from your build scripts.

Windows uses WASAPI by default. Linux, SteamOS, macOS and Android default to `NoSound`, which advances playback silently. On Linux and SteamOS, add `soloud_openal` (amd64) or `soloud_oss` to your build tags to enable device output.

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
