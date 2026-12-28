# Check ASTC sampling on Android

This offscreen test compares Kaiju's Go encoder and the engine's RVT compute
shader on an Android Vulkan device. A small NDK executable runs under
`adb shell`. It embeds its fixtures and shaders, needs no Android app
installation and draws no UI.

## Build

From the repository root in Windows PowerShell, use the engine's Go
toolchain, Vulkan SDK `glslc`, Android platform tools and a recent Android
NDK at `NDK_HOME`. The commands target ARM64 and Android API 26 or later.
Stop on any build error.

```powershell
New-Item -ItemType Directory -Force -Path .cache | Out-Null
$fixture = "src/rendering/textures/testdata/astc_android"
glslc -O --target-env=vulkan1.0 "$fixture/sample.comp" -o .cache/astc-sample.spv
Push-Location src
try {
    go run -p 2 ./rendering/textures/testdata/astc_android ../.cache/fixture.h ../.cache/astc-sample.spv ./editor/editor_embedded_content/editor_content/renderer/spv/rvt_compress.comp.spv
} finally {
    Pop-Location
}
& "$env:NDK_HOME\toolchains\llvm\prebuilt\windows-x86_64\bin\clang.exe" --target=aarch64-linux-android26 -std=c11 -O2 -Wall -Wextra -Werror -I.cache "$fixture/main.c" -lvulkan -o .cache/kaiju-astc-arm64
```

The generator reads the engine's compiled `rvt_compress.comp.spv`.
Recompile that shader before testing changes to the compute encoder.
To use another NDK host platform, change the compiler path.

## Run

Choose the transport ID of the intended device from `adb devices -l`.
Check its model and architecture. Replace the example transport ID below.
A new temporary file holds the executable for this run only.

```powershell
adb devices -l
$transport = 1
adb -t $transport shell getprop ro.product.cpu.abi
```

For an authorized `arm64-v8a` device, run the following in the same session.

```powershell
$remote = (adb -t $transport shell mktemp /data/local/tmp/kaiju-astc.XXXXXXXX).Trim()
if ($LASTEXITCODE -ne 0 -or $remote -cnotmatch '^/data/local/tmp/kaiju-astc\.[a-zA-Z0-9]{8}$') {
    throw "No valid temporary device path"
}
try {
    adb -t $transport push .cache/kaiju-astc-arm64 $remote
    if ($LASTEXITCODE -ne 0) { throw "Transfer failed" }
    adb -t $transport shell chmod 700 $remote
    if ($LASTEXITCODE -ne 0) { throw "Failed to enable execution" }
    adb -t $transport shell $remote
    if ($LASTEXITCODE -ne 0) { throw "ASTC check failed with exit code $LASTEXITCODE" }
} finally {
    adb -t $transport shell rm $remote
    adb -t $transport shell test ! -e $remote
    if ($LASTEXITCODE -ne 0) { throw "Check device cleanup" }
}
```

## What passes

The fixture uploads a 272 × 272 atlas with four 136 × 136 bordered pages.
It replaces only the lower-right page. A Vulkan compute pass samples all
73,984 texels at their centers through a linear sampler after each upload.
These checks run once with Go-produced blocks and once with GPU-produced
blocks. The pattern varies across X, Y and alpha and exercises all four
interpolation weights within each block. The comparison checks every
channel, including the unchanged neighboring pages. GPU blocks must match
Go output byte for byte. A difference above two 8-bit channel levels on
this pattern fails the test. Exit 2 indicates missing device support.

A Surface Duo 2 with Adreno 660 passed all four passes with zero differing
blocks and a maximum error of one level in each channel. This numeric check
covers this specific representable pattern. Arbitrary artwork can show
larger errors from lossy compression. This test measures neither frame rate
nor the full game's memory use.
