# Direct3D 12 on Windows

Kaiju defaults to **Vulkan** for new and existing projects. Choose
**D3D12** (Direct3D 12) for Windows x64 games in the editor. Players
can launch the game directly without setting environment variables.

## Choose the editor renderer

On Windows x64, open **Settings → Editor → Display → Editor renderer**.
Choose **Vulkan** (default) or **D3D12**, leave Settings to save, then
restart the editor. The choice applies across projects. Play and game
builds keep their separate project setting.

If the editor fails to start with D3D12, launch it once with
`KAIJU_RENDERER=vulkan`, save **Vulkan** in the editor settings and
restart without the override. An explicit override also affects Play.

In an attached session, `kaiju.editor.state().renderer` reports the
active backend and `rendererPreference` reports the editor selection.

## Build and run a game

1. Open [Settings → Project → General](../editor/settings.md#general-settings).
2. In **Renderer**, select **D3D12**. Leave Settings to save.
3. Press **F5** to run the current stage or **Ctrl+F5** to run the game.
   Check the startup log for `Initialized Direct3D 12` and the adapter name.
4. Rebuild the release and distribute `build/game.exe` with its matching
   `build/game.dat`. To switch back, select **Vulkan** and rebuild.

The choice applies to Play, instrumented runs and desktop game builds.
It leaves the editor windows unchanged. Other platforms use Vulkan and
keep the Windows preference in the project. A Windows x64 game exits
with an error if the requested renderer cannot initialize.

Use a runtime SDK that supports the Renderer setting. Update older
pinned SDKs before building for D3D12. The setting is stored as
`Renderer` in `database/project.json`. Automation can inspect the
preference through `kaiju.session().project.renderer`.

Play indexes the generated DXIL shaders alongside the project's debug
assets. Release builds add the shaders for reachable materials and the
selected quality settings to the archive. Vulkan SPIR-V is retained,
so a D3D12 build can also run with Vulkan. See [shader tools](#shared-shader-pipeline)
for custom shaders and Material Studio.

## Optional environment overrides

- `KAIJU_RENDERER=vulkan` or `KAIJU_RENDERER=d3d12` overrides the
  default for the process, including an editor launched with the variable
  set. A D3D12 launch needs a build that includes DXIL.
- On Windows x64, starting the editor with `KAIJU_BUILD_D3D12=1` forces
  DXIL generation and D3D12 for Play and instrumented launches. Starting
  it with `KAIJU_RENDERER=d3d12` also enables DXIL generation. Neither
  variable changes the saved setting or the packaged game's default.
- `KAIJU_D3D12_WARP=1` selects Microsoft's software adapter for testing.
- `KAIJU_MAX_ANISOTROPY` caps filtering at 1 (trilinear), 2, 4, 8 or 16.
  The [Lighting profile](lighting.md#global-illumination) can lower this
  limit for mipmapped scene textures while the game is running.
- `KAIJU_GPU_ID` selects a hardware model for desktop Vulkan, including
  offscreen compute, and Windows x64 D3D12. Use two hexadecimal numbers
  separated by a colon, such as `1002:164e`. Each number accepts one to
  eight digits without a `0x` prefix. Unset or empty keeps the usual
  backend selection.

Check `adapter` and `gpuID` in the initialization log to confirm the
active device. These come from the driver. In Go, read `DeviceName`,
`VendorID` and `DeviceID` from `device.PhysicalDevice.Properties`.
On Windows, the `VEN_` and `DEV_` fields in Device Manager's hardware
IDs identify the vendor and device respectively.

With an explicit ID, Kaiju fails startup for invalid input, an unavailable
or unsupported device, or a simultaneous D3D12 WARP request. It never
falls back to a different model. Identical models can share the same
ID. Selection follows driver enumeration order among matching candidates.

To compare both renderers using one D3D12 release, run these commands
from the project directory in a fresh PowerShell session.

```powershell
.\build\game.exe
$env:KAIJU_RENDERER = "vulkan"
.\build\game.exe
Remove-Item Env:KAIJU_RENDERER
```

To test a specific model on Windows x64, run the hidden-window driver
test from `src` with its ID. The test checks rejection of malformed and
missing IDs before opening both renderers and checking the active ID.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_TEST_GPU_SELECTION = "1"
$env:KAIJU_GPU_ID = "1002:164e"
go test -v -count=1 -run '^TestGPUSelectionDriver$' ./rendering
Remove-Item Env:KAIJU_GPU_ID, Env:KAIJU_TEST_GPU_SELECTION
```

## Coordinates across renderers

Kaiju keeps one right-handed, Y-up world for Vulkan and Direct3D 12. A camera looks along local −Z. A model authored with its front at +Z faces an unrotated camera placed on the positive Z side. See [Stage transform tools](../editor/stage.md#transform-tools) for the signed view buttons and World/Local switch.

| Use | Explicit API | Compatible legacy call |
| --- | --- | --- |
| World directions | `matrix.Vec3ViewForward()` or `matrix.Vec3NegativeZ()` | `matrix.Vec3Forward()` |
| Model front at identity | `matrix.Vec3ModelForward()` or `matrix.Vec3PositiveZ()` | `matrix.Vec3Backward()` |
| +Z basis of a transform or matrix | `ModelForward()` or `PositiveZ()` | `Forward()` |
| Lens direction in world space | `cameras.ViewForward(cam)` | `cam.Forward()` |
| Point +Z at a target | `tr.LookAtModel(point)`, `matrix.QuaternionLookAtModel(from, to)` | `tr.LookAt(point)`, `matrix.QuaternionLookAt(from, to)` |

Use `LookAtView` or `QuaternionLookAtView` to aim −Z. Transform direction methods return unit directions in parent space. Matrix directions include scale. For a parented camera entity use `tr.WorldMatrix().ViewForward().Normal()` to get its world direction. Existing custom cameras can keep implementing the original `Camera` interface.

Shared projections map world up toward the top of the framebuffer. Use `matrix.Mat4ToScreenSpace` for top-left pixels, or pair `matrix.Mat4ToViewportSpace` with `cameras.ViewportRay` for bottom-left pane pixels. Both backends use viewport depths from 0 to 1. The Direct3D compiler adjusts vertex Y once during translation. Materials keep the same front-face setting on both backends. Leave world transforms, triangle order and camera poses unchanged when switching renderers.

## Presentation

Use the [game display API](game_display.md#choose-how-frames-reach-the-display)
to set the startup preference and switch modes during play. **Auto now
defaults to flip presentation without requesting tearing.** Existing games
that relied on the previous default can request `display.PresentModeNoVSync`.
The compositor may otherwise limit throughput to the display refresh rate.

- Auto and Mailbox use `Present(0, 0)`. DXGI can skip older queued frames.
  Kaiju reports `PresentationDXGIFlip` to distinguish this approximation
  from native Vulkan Mailbox.
- VSync uses `Present(1, 0)` and reports `PresentationDXGIVSync`.
- No VSync uses interval zero with `DXGI_PRESENT_ALLOW_TEARING` when
  supported and reports `PresentationDXGITearing`. If the adapter lacks
  support or `KAIJU_D3D12_TEARING=0` was set before launch, it uses Auto.

Switches change the next presentation without rebuilding the swapchain.
Windowed and borderless fullscreen use the same rules.

## Hardware ray tracing

Select **D3D12** and enable diffuse bounce in [Lighting → GI](lighting.md#global-illumination).
Use **Lighting → Rays** for traced shadows, ambient occlusion and
reflections. Save the profile and relaunch the game. D3D12 requires
DXR Tier 1.1 and Shader Model 6.5 for these effects. WARP and unsupported
adapters keep raster lighting. The [software GI fallback](ray_tracing.md#check-the-result)
is specific to Vulkan.

For an integration test, run the following commands in a separate
PowerShell session. The launch override replaces the saved ray settings
for processes started in that session.

```powershell
$env:KAIJU_RENDERER = "d3d12"
$env:KAIJU_RAY_TRACING = "advanced"
.\kaijuengine.com.exe -integrationtest=ray-denoise-motion
```

Shadows and ambient occlusion use inline ray queries. Reflections and GI
share the backend selected in the GI tab's advanced settings. **Auto**
and **Ray pipeline** use a ray generation, miss, any-hit and closest-hit
library when available, with inline queries as the fallback. Choose
**Ray queries** or set `KAIJU_RAY_PIPELINE=0` to compare inline queries.
Both paths share the scene, cutout masks, material data and temporal
filtering.

The stock DXIL pack includes the ray shaders. Regenerate it from `src`
with `go generate ./rendering/dxil` after editing the shared GLSL or
DXR wrappers. See the [DXR measurements](direct3d12_dxr_benchmark.md)
for timings and reproduction steps.

## Shared shader pipeline

Keep editing Material Studio graphs and GLSL as usual. Vulkan and D3D12
share the SPIR-V modules and reflection data. For D3D12, SPIRV-Cross
translates SPIR-V to HLSL and DXC compiles it to DXIL. The build looks up
stock bytecode first and cooks project variants as needed. The lookup key
for a project pixel shader also includes the vertex module so its input
registers match the linked vertex outputs.

- Put `glslc` on PATH to compile GLSL, including generated Studio shaders.
  For D3D12 builds with custom shaders and live Studio compilation on
  D3D12, also put `spirv-cross` and `dxc` on PATH.
- Stock shaders ship as `src/rendering/dxil/stock.dxilpack` in the runtime
  SDK. After rebuilding the stock SPIR-V, run `go generate ./rendering/dxil`
  from `src` and include the updated pack with the shader changes. The bake
  also uses `glslc` to build specialized additive billboards and event
  simulation from the same GLSL as their general-purpose variants. When
  adding a module or changing an interface, refresh its reflection fixture
  with `go test ./rendering/spirv -run '^TestShaderCorpus$' -update-spirv-corpus`.
- Vulkan-only builds do not require the additional tools. Packaged games
  load compiled bytecode without invoking a shader compiler. Rebuild with
  D3D12 enabled if a game reports a missing `#dxil/` shader.

## Verify both backends

Build the editor and run these checks from the checkout root.
The textured scene checks a window resize. The material test compiles and
reloads a Studio program in memory, so it requires the shader tools.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Pop-Location
foreach ($backend in "d3d12", "vulkan") {
    $env:KAIJU_RENDERER = $backend
    .\kaijuengine.com.exe -integrationtest=textured-scene
    .\kaijuengine.com.exe -integrationtest=material-runtime
    .\kaijuengine.com.exe -integrationtest=font
    Copy-Item integration_test_font.png "font-$backend.png"
    .\kaijuengine.com.exe -integrationtest=ui-batch-overlap
    Copy-Item integration_test_ui_batch_overlap.png "ui-batch-$backend.png"
}
Remove-Item Env:KAIJU_RENDERER
```

Compare `textured-d3d12.png` and `textured-vulkan.png` for upright lettering,
matching silhouettes and distinct tints. Check the UI captures for glyph
placement, panel order and clipping.

From `src`, run the driver tests and end-to-end game builds on WARP.
The game test exports a temporary managed SDK, saves the D3D12 preference
and samples a Studio material in both debug and release builds with
shader tools removed from the game's PATH.

```powershell
$env:KAIJU_TEST_D3D12 = "1"
go test -count=1 ./rendering/dxil ./rendering/internal/d3d12
go test -count=1 -run '^TestDesktopDXIL' ./editor/project
go test -tags=editor -count=1 -run '^TestStudioProbeD3D12$' ./editor/automation
Remove-Item Env:KAIJU_TEST_D3D12
```

To check KTX2 uploads on a physical Windows x64 GPU, put `dxc` on PATH
and run this from `src`. Set `KAIJU_GPU_ID` to select a particular adapter.
The test draws all four BC7 mip levels into a hidden window and checks
the RGBA bytes of every texel against [independent references](../../src/rendering/loaders/gltfcodec/basis/README.md#test-fixtures).

```powershell
$env:KAIJU_TEST_D3D12_HARDWARE = "1"
go test -count=1 -v -run '^TestBasisTextureD3D12$' ./rendering
Remove-Item Env:KAIJU_TEST_D3D12_HARDWARE
```

To exercise the native DXR builds, skinned refits, compaction and
dispatch readbacks on hardware, run the following from `src`.

```powershell
$env:KAIJU_TEST_DXR = "1"
go test -count=1 -v -run '^TestDXR' ./rendering/internal/d3d12
Remove-Item Env:KAIJU_TEST_DXR
```

## Compare frame times

See the [Windows benchmark results](direct3d12_benchmark.md) for frame
times, GPU measurements and capture comparisons across nine scenes.

Build the debug editor as above. Run each scene in a fresh process from the
checkout root. Use the same desktop, GPU and window size. This PowerShell
example alternates the order and prints each run's mean, median and 95th
percentile in milliseconds.

```powershell
$scenes = "instances", "materials", "ui", "lighting", "static", "uploads", "arch", "pan", "particles"
$apis = "vulkan", "d3d12"
$env:KAIJU_D3D12_WARP = "0"
$env:KAIJU_BENCH_GPU = "0"
$env:KAIJU_VULKAN_VALIDATION = "0"
foreach ($round in 1..3) {
    foreach ($scene in $scenes) {
        foreach ($api in $apis) {
            $env:KAIJU_RENDERER = $api
            .\kaijuengine.com.exe "-integrationtest=bench-$scene"
            if ($LASTEXITCODE -ne 0) { throw "$scene failed on $api" }
        }
    }
    [array]::Reverse($apis)
}
Remove-Item Env:KAIJU_RENDERER, Env:KAIJU_D3D12_WARP, Env:KAIJU_BENCH_GPU, Env:KAIJU_VULKAN_VALIDATION
```

Run correctness tests with Vulkan validation enabled. The comparison above
disables it to measure both drivers without validation overhead.
The host runs uncapped with frame-indexed inputs. After 120 warmup frames
each run measures 300 frames. Mean wall time includes the final GPU drain,
while p50 and p95 describe intervals between host updates. Throughput counts
rendered frames. The display can show fewer frames than the renderer submits.

For a separate profiling run, set `KAIJU_BENCH_GPU=1` to collect 300 consecutive
GPU timestamp samples. The span covers timed passes, excluding presentation
and pre-frame uploads. Pass boundaries differ by backend and passes can
overlap. Compare whole-frame wall time first. To inspect a result, set
`KAIJU_BENCH_CAPTURE` to a unique output path without the PNG extension.
Readback happens after measurement.

## Coverage and differences

The Windows backend consumes Kaiju's captured draws, reflected instance
layouts, Material Studio programs and camera stack. The same GLSL and
Studio graphs supply both backends. Keep new bindings in the shared
reflection contract and test the compiled pipeline on both devices.

The D3D12 path includes regular and skinned meshes, directional shadow
cascades, clustered lights, sky probes, weighted transparency, particles,
camera effects, temporal reconstruction, render targets, UI, editor picking
and Material Studio value and coverage probes.

The following differences matter when comparing performance and content.

- Two frame slots own upload storage, descriptor heaps and command allocators.
  A fence protects reuse and resource destruction. Screenshots read back a
  retained GPU image on demand. See [presentation](#presentation) for the
  default and how to allow tearing.
- Eligible static instance cells use GPU culling and indirect draws.
  Paged PBR and depth passes share immutable placement buffers and draw
  compacted indices. Unsupported variants and over-budget fields use CPU
  visibility selection.
  Virtual geometry reuses unchanged CPU hierarchy selections and submits
  indirect draws from a budgeted GPU page cache. The Vulkan depth-pyramid
  and GPU hierarchy optimizations are unavailable. Reduced VFX uses the
  full-size weighted transparency targets.
  Static directional shadows reuse unchanged depth and update dirty
  rectangles. Aligned grid shifts translate the retained depth through
  a shared transfer buffer and redraw exposed strips.
- Use vertex, fragment and supported compute stages. Geometry and
  tessellation stages and cube shadow rendering are unsupported.
  The D3D12 texture uploader accepts 2D images. Test custom shaders and
  formats on the target backend before shipping.
- This implementation targets Windows x64. Xbox platform integration and
  console shader compilation are separate work.
