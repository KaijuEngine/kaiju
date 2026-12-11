---
title: Build from source | Kaiju Engine
---

# Build from source

Below are instructions on how to build the editor from source

## Prerequisites
To start, make sure you have the [Vulkan SDK](https://vulkan.lunarg.com/sdk/home) installed for your system.

The Vulkan bindings load the system driver at runtime. They build without a C compiler or Vulkan headers. Other editor dependencies may still require a C toolchain.

To exercise a real driver without opening a window, run the following from the src directory on Linux or macOS.

~~~sh
CGO_ENABLED=0 KAIJU_TEST_VULKAN=1 go test -count=1 ./platform/dynlib ./rendering/vulkan ./rendering
~~~

On Windows, set both environment variables in PowerShell before running the same Go command. The driver test creates an instance and device, maps memory, submits command buffers and tears down the device.

The native calls target amd64 and arm64. Linux builds with CGO disabled still require glibc, pthreads and the Vulkan loader. The Go runtime normally starts threads without the thread-local storage that graphics drivers expect. `src/platform/dynlib` supplies pthread startup hooks for Go 1.26 and 1.27. Run the driver test and `TestPthreadCalls` (included above) when upgrading Go. Linux builds with CGO enabled use the toolchain's thread support and locate the system loader through `/proc/self/maps`.

## Windows Development
### Windows Requirements (Important)

Kaiju looks for `vulkan-1.dll` in System32 first. If the system loader is
unavailable, set `KAIJU_VULKAN_LOADER` to the absolute path of a trusted loader
such as `C:\msys64\mingw64\bin\vulkan-1.dll`. When this variable is unset,
Kaiju tries `%VULKAN_SDK%\Bin\vulkan-1.dll` if the SDK is configured.

Kaiju requires a **64-bit Go toolchain** on Windows.

Do **not** install the legacy 32-bit `windows-386` version of Go, as it will
fail when compiling the Vulkan backend.

Install the 64-bit distribution: goX.Y.Z.windows-amd64.msi

Download from: https://go.dev/dl/

You can verify your Go architecture by running:
```
go env GOARCH
```
Expected output: amd64

- Download mingw into `C:/`
  - I use [x86_64-15.2.0-release-win32-seh-msvcrt-rt_v13-rev0.7z](https://github.com/niXman/mingw-builds-binaries/releases)
- Add the `bin` folder to your environment path
  - Mine is `C:\mingw64\bin`
- Pull the repository
- Go into src `cd src`
- To build the exe in debug mode, run:
  - `go build -tags="debug,editor,filedrop" -o ../ ./`
- To build the exe, run:
  - `go build -ldflags="-s -w" -tags="editor" -o ../ ./`

Run `..\kaijuengine.com.exe -win32test` from `src` to test the Win32 window
and input loop independently of GPU and audio initialization. Close the window
to exit. Gamepad input uses the first available system XInput DLL.

The native Win32 backend and HID packages support `CGO_ENABLED=0`. With that
setting, run `go test -tags=filedrop ./platform/windowing/internal/win32 ./platform/hid`
from `src`. The full Windows build still uses cgo for Vulkan, file dialogs and
the high-resolution timer.

## Linux development
- Ensure you've got `gcc` installed
- Ensure you've got the X11 libs installed (xlib)
- Pull the repository
- Go into src `cd src`
- To build the exe in debug mode, run:
  - `go build -tags="debug,editor,filedrop" -o ../ ./`
- To build the exe, run:
  - `go build -ldflags="-s -w" -tags="editor" -o ../ ./`

## macOS Development
- Install Xcode Command Line Tools:
  - Run `xcode-select --install` in Terminal
- Install the [Vulkan SDK](https://vulkan.lunarg.com/sdk/home#mac) for macOS
  - After installation, add the Vulkan library path to your environment:
    ```sh
    export VULKAN_SDK=$HOME/Library/VulkanSDK/1.4.XXX.X/macOS  # Replace with your version and your sdk path
    ```
- Pull the repository
- Go into src: `cd src`
- To build the editor in debug mode, run:
  - `go build -tags="debug,editor,filedrop" -o ../bin/kaiju`
- To build the editor, run:
  - `go build -ldflags="-s -w" -tags="editor" -o ../bin/kaiju`

**Note:** On macOS, the engine uses Cocoa/AppKit for windowing and MoltenVK for Vulkan support. Keyboard shortcuts use the Cmd key (not Ctrl) for operations like copy/paste (Cmd+C/Cmd+V).

## Audio

Kaiju builds its SoLoud mixer and decoders from Go source. You can skip the native SoLoud build and remove any old `libsoloud` link flags from your build scripts.

Windows uses WASAPI by default. Linux, SteamOS, macOS and Android default to `NoSound`, which advances playback silently. On Linux and SteamOS, add `soloud_openal` (amd64) or `soloud_oss` to your build tags to enable device output.

To build the editor with OpenAL on Linux amd64, install `libopenal.so.1` and run the following command from `src`.

```sh
go build -tags="debug,editor,filedrop,soloud_openal" -o ../ ./
```

Check `host.Audio().BackendName()` at runtime to see which backend initialized. See the [SoLoud README](https://github.com/KaijuEngine/kaiju/blob/master/src/soloud/README.md) for the full backend matrix and audio tests.

## Compiling Android
To compile for android, you can go to the engine root folder and run:
```sh
go run src/generators/engine_builds/engine_builds_android/main.go
```
