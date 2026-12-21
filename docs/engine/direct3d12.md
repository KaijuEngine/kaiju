# Direct3D 12 on Windows

Kaiju uses Vulkan by default. On Windows x64, set `KAIJU_RENDERER=d3d12`
before starting a process to select Direct3D 12. Startup logs the DXGI
adapter and fails if the requested backend cannot initialize. Set
`KAIJU_D3D12_WARP=1` to use Microsoft's software adapter for testing.

## Build and run a game

Set `KAIJU_BUILD_D3D12=1` before launching the editor to keep its own
windows on Vulkan and use D3D12 for Play. In PowerShell, from the checkout
root with the Go toolchain installed, run

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Pop-Location
$env:KAIJU_BUILD_D3D12 = "1"
.\kaijuengine.com.exe
```

Use a project with the current runtime SDK. Both Play and instrumented
game launches set `KAIJU_RENDERER=d3d12` in the game process. Either
`KAIJU_BUILD_D3D12=1` or `KAIJU_RENDERER=d3d12` enables DXIL generation
during desktop builds on Windows x64. The flags do not change Android
packaging.

Play indexes the generated shaders alongside the project's debug assets.
Release builds add the shaders for reachable materials and the selected
quality settings to `build/game.dat`. Deploy this file with the matching
`build/game.exe`. The archive retains Vulkan's SPIR-V, so the same build
can run on either backend. To launch a packaged game from its project
directory, use

```powershell
$env:KAIJU_RENDERER = "d3d12"
.\build\game.exe
$env:KAIJU_RENDERER = "vulkan"
.\build\game.exe
Remove-Item Env:KAIJU_RENDERER
Remove-Item Env:KAIJU_BUILD_D3D12 -ErrorAction SilentlyContinue
```

## Hardware ray tracing

Set `KAIJU_RENDERER=d3d12` and use the same [Lighting profiles and ray
tests](ray_tracing.md) as Vulkan. A quick test on a DXR Tier 1.1 and
Shader Model 6.5 adapter is

```powershell
$env:KAIJU_RENDERER = "d3d12"
$env:KAIJU_RAY_TRACING = "advanced"
.\kaijuengine.com.exe -integrationtest=ray-denoise-motion
```

Shadows and ambient occlusion use inline ray queries. Reflections and GI
use a ray generation, miss, any-hit and closest-hit library when available.
Set `KAIJU_RAY_PIPELINE=0` to force inline queries for these effects.
Both paths share the scene, cutout masks, material data and temporal
filtering. Raster lighting remains available on unsupported adapters.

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

After building the editor above, run these checks from the checkout root.
The textured scene checks a window resize. The material test compiles and
reloads a Studio program in memory, so it requires the shader tools.

```powershell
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

From `src`, run the driver tests and an end-to-end release build on WARP.
The latter exports a temporary managed SDK, packages a Studio graph and
samples a rendered quad with shader tools removed from the game's PATH.

```powershell
$env:KAIJU_TEST_D3D12 = "1"
go test -count=1 ./rendering/dxil ./rendering/internal/d3d12
go test -count=1 -run '^TestDesktopDXIL' ./editor/project
go test -tags=editor -count=1 -run '^TestStudioProbeD3D12$' ./editor/automation
Remove-Item Env:KAIJU_TEST_D3D12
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
  retained GPU image on demand. Windowed DXGI presentation allows tearing
  when supported. Set `KAIJU_D3D12_TEARING=0` to disable it. The compositor
  may then limit throughput to the display refresh rate.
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
