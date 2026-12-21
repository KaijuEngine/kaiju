# Direct3D 12 on Windows

Kaiju defaults to Vulkan. Set `KAIJU_RENDERER=d3d12` for a Windows x64
process to use the experimental Direct3D 12 path. Startup reports the DXGI
adapter and fails if the selected backend cannot initialize. Use
`KAIJU_D3D12_WARP=1` to explicitly request Microsoft's software adapter.
Leave the editor on Vulkan. The D3D12 path currently supports a single
window view with opaque unlit meshes.

## Run the comparison

From the checkout root in PowerShell, build one executable for both paths.
The integration test uses the regular host, camera, caches, drawing queue
and render thread. It checks the scene before and after a window resize,
writes a PNG in the working directory and closes normally.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Pop-Location
$env:KAIJU_RENDERER = "d3d12"
.\kaijuengine.com.exe -integrationtest=textured-scene
$env:KAIJU_RENDERER = "vulkan"
.\kaijuengine.com.exe -integrationtest=textured-scene
Remove-Item Env:KAIJU_RENDERER
```

Compare `textured-d3d12.png` and `textured-vulkan.png`. The three crates
should have upright lettering, matching silhouettes, and distinct tints.
Differences in edge antialiasing and texture minification are expected.

To exercise upload alignment, descriptor changes, depth, readback and
resize in a hidden WARP window, run from `src` on Windows x64.

```powershell
$env:KAIJU_TEST_D3D12 = "1"
go test -count=1 ./rendering/internal/d3d12
Remove-Item Env:KAIJU_TEST_D3D12
```

## Supported rendering path

Use `assets.MaterialDefinitionUnlit` with `ShaderDataUnlit`, a 2D RGBA8
texture and triangle geometry. Set `UVs` to `matrix.Vec4{0, 0, 1, 1}` for
the full image. The pipeline uses vertex colors, instance tint, UV regions,
point or linear filtering and a depth buffer. It draws each captured
instance separately. The shader converts the projection's Y convention
once, leaving camera math shared.

The native implementation lives under `src/rendering/internal/d3d12`.
The stock unlit pipeline uses a small HLSL shader with embedded DXIL.
After changing `textured.hlsl`, run `go generate ./rendering/internal/d3d12`
from `src` with DXC on PATH. Normal builds and runtime need no shader compiler.
Material Studio and the GLSL build pipeline are unchanged.

The implementation currently waits for every submission and saves a
readable copy of each frame before presentation. It uses one mip level
and two-sided rasterization. UI, custom shaders, offscreen views, lighting,
shadows, skinning, transparency, post-processing, compute and device-loss
recovery remain outside this path. Use Vulkan for those workloads.
