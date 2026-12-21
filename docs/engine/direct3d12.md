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
  from `src` and include the updated pack with the shader changes. When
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

- The Windows queue waits for completion and stages a readback every frame.
  GPU timestamp profiling is unavailable. Compare captures for correctness
  and measure frame time independently on the intended hardware.
- Eligible static instance cells use GPU culling and indirect draws.
  Virtual geometry uses CPU hierarchy selection and a budgeted GPU page
  cache. The Vulkan depth-pyramid and GPU hierarchy optimizations are
  unavailable. Reduced VFX uses the full-size weighted transparency targets.
  Static directional shadows reuse unchanged depth and update dirty
  rectangles. A grid translation redraws the cascade.
- Use vertex, fragment and supported compute stages. Geometry and
  tessellation stages, cube shadow rendering and ray tracing are unsupported.
  The D3D12 texture uploader accepts 2D images. Test custom shaders and
  formats on the target backend before shipping.
- This implementation targets Windows x64. Xbox platform integration and
  console shader compilation are separate work.
