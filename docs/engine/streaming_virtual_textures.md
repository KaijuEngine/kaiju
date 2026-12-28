# Streaming virtual textures

Use a streaming virtual texture (SVT) for a large source image when only
part of the image is visible at full detail. A Material Studio surface can
sample the same image on terrain, props and characters. Use a runtime
virtual texture (RVT) when several meshes should contribute to a shared
surface in world space.

For import settings, editable material graphs and automation, see
[Streaming textures and UDIMs](../editor/streaming_virtual_textures.md)
and [Runtime virtual textures](../editor/runtime_virtual_texture.md).

## Read live cache statistics

In **Lighting → Profile**, select the texture under **Virtual textures**.
Move closer to a detailed area. A rising loaded count confirms page
requests are reaching the cache. A prolonged queue and frequent
evictions can indicate a small pool for the current view.

Inspect `render.settings` over MCP or call
`kaiju.render.settings().virtualTextures` in Lua. The attached editor reads
the same device snapshot as Lighting, even with a platform preview
selected. Headless settings return `available=false` because no live
viewport is attached.

| Field | Meaning |
| --- | --- |
| `feedback` | Device support for shader feedback |
| `preferredFormat` | Physical format selected when compression is requested on this device |
| `atlasBytes[format]` | Combined SVT and RVT atlas bytes per physical format, excluding page tables and fallbacks |
| `bytes` | Total sampled image bytes, excluding CPU scratch, archive data and driver overhead |
| `streaming[textureId]` | Dimensions, bytes, feedback ID, resident and pending pages, capacity, lifetime loads and evictions, read status, dormancy and errors |
| `runtime[assetOrVolume]` | Physical and virtual dimensions, resident pages, capacity, pending work, latest updates, dirty pages, evictions, feedback, active baked levels and baked bytes |

Each entry reports its actual `format` and `atlasBytes`. Use these to
check whether the device honored a compression request. On an RVT,
`gpuLoaded` counts pages submitted for GPU rasterization since the cache was
created. `gpuPages`, `cpuPages`, `bakedPages`, `gpuBatches` and
`gpuFallbacks` describe the latest update. A settled view may show
zero for all five. Inspect `gpuError` for a fallback reason. With
`adaptive` enabled, compare `regions` with `regionCapacity` and watch
`regionEvictions` when moving the camera.

For a hardware check of full and partial ASTC uploads, run the
[Android Vulkan sampling fixture](../../src/rendering/textures/testdata/astc_android/README.md).
The fixture compares the Go and compute encoders and verifies all four
sampled channels, including unchanged neighboring pages.

The Vulkan RVT writer passes per-frame compute output directly to the
atlas. With compression enabled the GPU packs BC3 or ASTC blocks before
the copy. The CPU tracks ownership of physical slots without reading their
pixel values. Only baked or software-rendered pages need CPU atlas patches.
The separate feedback buffer still reports which virtual pages were sampled.

Use `directResident` for the number of GPU-only resident slots,
`directPages` for the last update's direct submissions and `directBytes`
for their logical RGBA8 size across all layers, including borders.
`directBytes` measures work before compression. Use `atlasBytes` for
the allocated image size. Freshly submitted writes are counted before the
frame completes, so verify visible results in the viewport as well.

Run the [offscreen Android ASTC test](../../src/rendering/textures/testdata/astc_android/README.md)
to check full uploads, nonzero page offsets, neighboring page integrity
and RGBA sampling. The test reads back sampled values and compressed
blocks for comparison. Production page writes stay on the device.

A runtime bake captures the coarsest levels of a projected writer set.
The cache checks the volume bounds, settings, transformed triangles,
writer order and material inputs before use. Changed writers invalidate the
bake and return to live rasterization. A bake applies to a single matching
projection of its RVT asset. The loaded sidecar is held compressed in
memory and decoded per requested page.

## Storage and sampling

A cooked SVT carries a checksummed header and directory, followed by
independently compressed or raw RGBA8 pages. Each 128 × 128 interior
has a four-texel repeat gutter on every side. Levels halve each dimension
with floor rounding through 1 × 1. Color mips average in linear light,
normal mips renormalize XYZ and alpha is always linear. Empty sparse pages
consume a directory entry without a payload. The virtual dimensions are
limited to 65,536 texels per axis. Cooking still needs memory for source
images and the encoded product.

The database key is `#svt/<textureId>`. Editor, debug, loose-file and
archive readers can read ranges. An ordinary archive read checks the
whole-entry checksum. SVT range reads verify the header, directory and
each decoded page independently. The Android archive loader currently
holds the archive itself in memory.

The RGBA8 UNORM page table stores dimensions minus one in the first
pixel as two little-endian 16-bit values and a feedback ID in the next
pixel. Mip grids follow in vertical order. Entries hold the physical X
and Y, resident mip and validity. A missing tile points to a resident
ancestor. When a non-power-of-two tile overlaps two parents, the shader
walks the coarser levels using the fragment UV. The first single-page mip
and final 1 × 1 mip stay resident in an active cache. The renderer uploads
atlas regions before publishing new table entries.

The physical atlas is shared by materials using the same asset. Feedback
uses a bounded hash table, so collisions can defer refinement. Devices or
programs without the feedback variant retain ordinary texture sampling.
SVT adds detail to an existing image. It does not synthesize scene
lighting, geometry, foliage or material variation.

On Vulkan devices with fragment stores and atomics, one fragment per
4 × 4 screen pixels requests pages. SVT and RVT share a 64 KiB feedback
buffer per frame in flight. The renderer reads requests only after the
frame fence completes. It tracks up to 1,023 IDs per device, including
dormant streaming textures. Additional resources use the fallback path.
Small or briefly visible surfaces can miss a sampling point.

## Tune streaming memory and page reads

In **Lighting → Profile → Streaming virtual textures**, choose **Atlas
target (MiB)** and **Pages per frame** for the active stage or platform.
Use **Save** to persist the profile. For example, preview a smaller pool
on the current stage with Lua or MCP.

```lua
local p = kaiju.render.configure{
    stage=true, streamingPoolMiB=48, streamingUploadsPerFrame=6,
    streamingCompression=true, streamingCompressedPoolMiB=16
}
assert(p.streamingPoolMiB==48 and p.streamingUploadsPerFrame==6)
-- Call kaiju.render.save{} to persist the preview.
```

| Profile key | Range | Automatic on desktop | Automatic on Android |
| --- | --- | --- | --- |
| `streamingPoolMiB` | 1–4096 MiB | 128 MiB | 32 MiB |
| `streamingUploadsPerFrame` | 1–1024 page reads | 16 | 4 |
| `streamingCompression` | boolean | false | false |
| `streamingCompressedPoolMiB` | 0 or 1–4096 MiB | 0 | 0 |

Zero selects the platform default for the atlas target and page limit.
With a compressed pool of zero, all formats share the atlas target.
A positive compressed pool gives compressed atlases a separate budget.
Enabled scene views share the device caches. Any of them can request
compression and the smallest positive value wins for each numeric setting.
The page limit controls new reads scheduled
per resource update. Reads finish asynchronously, so uploads can arrive
in a later frame. Runtime virtual textures use their own asset settings.

The atlas target is a soft limit. Each active texture needs at least a
2 × 2 pool, even under pressure. Page tables, fallback images, CPU copies
and temporary upload buffers use additional memory. The renderer resizes
one cache per resource update to spread the cost of replacing images.
It can defer unseen textures when the pool fills. After 300 resource
updates without requests, an idle texture releases its detail atlas and
CPU page cache. Its small table header and fallback image remain bound.
When it appears again, fragment requests restore the pool and refine
the image. Watch `dormant`, `bytes` and `loaded` in the live statistics.

## Adaptive runtime page tables

Enable **Adaptive** on an [RVT asset](../editor/runtime_virtual_texture.md)
to keep coarse coverage of the whole volume while allocating fine regions
near visible receivers. An adaptive volume supports up to 512 × 512 virtual
tiles. The default dense table supports up to 256 × 256. Both use the same
physical tile pool, borders, writer settings and low-mip bakes.

The renderer stores a directory and a bounded set of fine regions in one
texture. Each directory cell either maps directly to a coarse tile or points
to a region. A partially loaded region inherits the nearest available parent
for each missing tile. Sampling a refined region costs one extra table read.
The renderer allocates CPU page records when a region is first requested and
reuses the least recently requested regions when the pool fills.

| Virtual tiles per side | Fine region in tiles |
| --- | --- |
| 8–64 | 2 × 2 |
| 128 | 4 × 4 |
| 256–512 | 8 × 8 |

The live counters `regions`, `regionCapacity` and `regionEvictions` report
allocated regions, the allocation limit and the number reused in the latest
update. The smaller of the directory cell count and physical tile count sets
the limit. For small volumes a dense table can be smaller and cheaper.
Adaptive tables still reserve texture space for the maximum region count.

Vulkan fragment feedback requests detail at the visible mip level. WebGPU
and devices without fragment feedback use receiver positions and camera
demand. Both paths read the same two-level table. Use **RVT Sample** in
Material Studio. Kaiju regenerates older compiled RVT Sample shaders when
loading the project and preserves the source graph. Legacy named-volume
graphs with explicit 32 × 32 lookups retain their original dense layout.
