# Streaming virtual textures

Use streaming for a large imported texture when the camera sees only part of the image at full detail. Material Studio keeps the original texture reference and reads individual pages from a mip pyramid. The feature works on ordinary mesh materials as well as terrain. Tiling alone does not blend surfaces or generate new detail.

## Enable streaming

1. In **Content**, select a PNG, JPEG, BMP, WebP or Kaiju KTX texture with 8-bit channels. Embedded mesh images, SVGs and floating-point data textures need an ordinary texture path.
2. Under **Streaming virtual texture**, choose how Kaiju should filter the texture when building smaller mip levels.
3. Wait for the inspector to finish updating streaming pages and materials. Inspect the surface up close and from a distance in Stage. Return to **Off** to remove streaming bindings.

| Inspector | Automation | Intended use |
| --- | --- | --- |
| Off | `off` | Default for every existing and newly imported texture |
| sRGB color | `srgb` | Albedo or other sRGB color, filtered in linear light |
| Linear data | `linear` | Roughness, packed masks and other linear data |
| Normal map | `normal` | RGB tangent-space normals, renormalized at lower resolutions |

The choice applies to all references to that asset. Use separate files if two materials need different data interpretations. Save the changed folder manifest (`.kaiju.json`) and dependent `.material` files in version control. Kaiju rebuilds generated shader data and keeps the editable Studio graph. If a shader fails to compile, the setting stays at its previous value.

## UDIM sets

Import the numbered images into one Content folder. Keep a common stem and extension, for example `Ridge.1001.png`, `Ridge.1002.png` and `Ridge.1011.png`. Select **Ridge.1001** and choose **UDIM · sRGB color**, **UDIM · Linear data** or **UDIM · Normal map**. Assign that first texture to the graph. The other images retain their own asset IDs and can be used individually. Selecting an ordinary mode on the first texture turns off grouping.

Numbering follows `1001 + U + 10 × V`. Tile 1001 sits at the lower left, 1002 to its right and 1011 above it. Each source keeps its original orientation. The importer accepts gaps and different dimensions. Missing cells are transparent black at full detail. Each cell occupies the largest source width and height in virtual space. The full grid must fit within 65,536 texels per axis. Refresh Content after adding, replacing or removing a sibling.

The matching automation modes are `udim-srgb`, `udim-linear` and `udim-normal`. Check `kaiju.texture.meta{id=id}.udimAvailable` on the first file. After enabling a set, `.udim` reports `columns`, `rows`, virtual `width` and `height`, and the ordered `tiles` list. The enclosing texture's width and height still describe the original image.

## Sampling and fallbacks

Ordinary **Sample** and **Sample Level** nodes in Material Studio mesh graphs use streaming when their texture asset opts in. No graph rewiring is needed. The shader repeats UVs and computes mip level from screen-space gradients, or uses the explicit level input. Linear sampling blends adjacent mip levels. Nearest sampling selects one texel. Missing pages use a coarser resident mip while the requested data loads.

Kaiju collects page requests in the Vulkan fragment shader. Any texture and sampler pair used for vertex displacement stays resident, even when the fragment stage reads the same pair. This keeps geometry and shadow silhouettes stable as pages arrive. Other pairs in that material can still stream.

Stage overrides address the original texture slots. Replacing a streamed default with an ordinary texture bypasses the page table. Restoring the default asset restores streaming.

On devices without fragment feedback, on WebGPU and for vertex reads, single-image textures use ordinary sampling. A UDIM binding uses a merged mip with a maximum edge of 1,024 pixels for the whole grid. Fine details may disappear, especially on large sets. WebGPU materials have eight physical sampler slots. Each UDIM texture and sampler pair uses three slots including two auxiliary bindings. Each ordinary pair uses one.

## Control atlas memory

In **Lighting → Profile**, select a platform or stage. Turn on **Compress
atlases** to request block compression on supported devices. Leave
**Compressed pool (MiB)** at zero to share **Atlas target (MiB)**, or
enter a separate memory target for compressed atlases. Save Lighting to
keep the choice. The source textures and Material Studio graphs stay editable.

Under **Live virtual textures**, select an image and check its atlas
format. Kaiju prefers BC3, then ASTC 4×4, with RGBA8 as the fallback.
Switching formats rebuilds active caches gradually. Check fine detail,
normals and mask edges up close before enabling lossy compression for
a platform. Configure RVT compression on each [RVT asset](runtime_virtual_texture.md).
The live totals include both kinds of atlas. The streaming budget applies
to SVT only. See [memory controls and MCP counters](../engine/streaming_virtual_textures.md#tune-streaming-memory-and-page-reads).

## Automation

Use `inspect` with `{"query":"session"}`, then search `help` for `assets.set_virtual_texture`. The editor and headless sessions share the same save operation. Supply the imported asset ID in `--params`, grant save permission and run one content write per script.

```lua
local id = kaiju.params().id
local tex = kaiju.texture.meta{id=id}
assert(tex.virtualTexture, "Choose an imported texture file")
kaiju.assets.set_virtual_texture{id=id, mode="srgb"}
```

Check `action.updatedMaterials` for the material IDs that changed. In a separate request read the saved setting with `kaiju.assets.get(id).virtualTexture` or `kaiju.texture.meta{id=id}.virtualTexture`. Set `mode="off"` to disable streaming.

## Derived data and builds

Each page has a 128 × 128 interior and a four-pixel border for filtering. The source hash and encoding identify a disposable product in `.kaiju/svt`. After replacing an image, refresh Content to regenerate the pages. Building the pyramid still requires decoding the original on the authoring machine.

Play and packaged builds expose the page product at `#svt/<asset-id>`. Use the original ID in graphs. The regular texture remains available for fallback and consumers such as UI. Shipping both can increase archive size. [Texture compression](texture_compression.md) controls regular texture products separately. The release archive includes the page product only when the corresponding texture is included in the build.
