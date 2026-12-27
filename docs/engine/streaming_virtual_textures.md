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
| `bytes` | Total sampled image bytes, excluding CPU scratch, archive data and driver overhead |
| `streaming[textureId]` | Dimensions, bytes, feedback ID, resident and pending pages, capacity, lifetime loads and evictions, read status, dormancy and errors |
| `runtime[assetOrVolume]` | Physical and virtual dimensions, resident pages, capacity, pending work, latest updates, dirty pages, evictions, feedback, active baked levels and baked bytes |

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
    stage=true, streamingPoolMiB=48, streamingUploadsPerFrame=6
}
assert(p.streamingPoolMiB==48 and p.streamingUploadsPerFrame==6)
-- Call kaiju.render.save{} to persist the preview.
```

| Profile key | Range | Automatic on desktop | Automatic on Android |
| --- | --- | --- | --- |
| `streamingPoolMiB` | 1–4096 MiB | 128 MiB | 32 MiB |
| `streamingUploadsPerFrame` | 1–1024 page reads | 16 | 4 |

Set either value to zero for automatic selection. All views on the same
device share the pool. The smallest explicit value among enabled scene
views wins for each setting. The page limit controls new reads scheduled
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
