# Texture compression

For page-based streaming on a large imported texture, see [Streaming virtual textures](streaming_virtual_textures.md).

In **Content**, choose **Compression…** in the toolbar to review the whole library. For a single asset, choose **Edit Texture Compression…** in the texture inspector or its right-click menu. Right-click a folder containing textures and choose **Configure Texture Compression…** to start with that folder’s overrides.

The dialog opens over Content. Pick a target, then **Analyze all**. Initial rows show source sizes. Analysis ranks encoded candidates by bytes saved. The library includes unreferenced assets. The release log counts only the textures included in the build.

## Review a change

1. Pick a texture. Check its inferred usage, original and output dimensions, mip count, encoded size, estimated GPU size and rejection reason. **Review** filters to unresolved items. **Large** shows possible size reductions.
2. Drag the **Wipe** divider, scroll to zoom and right-drag to pan. Inspect smaller mip levels or switch to **Diff x8** to magnify RGB errors. **Live Stage** and **Live Studio** switch the selected texture on the editor's live bindings. Open a scene or material using it first. Toggle **Original** and **Candidate** on the floating toolbar. **Back to Compression** restores the source and returns to the same draft, selection and comparison view.
3. Pick **Scope** and **Platform**. Each field inherits independently. Kaiju applies project settings, parent folders from outermost to innermost, then texture ID. At each level, the chosen platform overrides All platforms. **Inherit** removes only that field at that level. The caption under each field shows the effective value for the selected texture and its source.
4. **Stage limit** proposes a change for this texture on this platform. **Stage all suggestions** stages every suggested limit in the library on this platform, including other pages. Review the draft before **Apply changes**. **Discard** drops the draft. **Undo apply** restores the previous settings in the current editor session if nobody else has saved since.
5. Close with **×** or **Esc**. If edits are pending, choose **Apply and close**, **Discard and close** or **Keep editing**. Closing the dialog returns to the Content browser.
6. Rebuild. Source images and material graphs stay intact. Commit `database/texture_compression.json` with the project. The disposable `.kaiju/texture-build` directory contains cached candidates. Folder rules use project-relative paths, so update them after moving folders. Individual texture rules follow asset IDs.

## Settings

| Field | Choices and behavior |
| --- | --- |
| `quality` | `auto` uses strict error checks. `lossless` preserves output pixels after any explicitly approved resize. `compact` allows more error. |
| `priority` | `auto` prefers small downloads on Web, reduced GPU memory on Android and native block uploads on desktop. Explicit options are `download`, `memory` and `performance`. |
| `format` | `auto`, `raster` or `blocks`. Block requests still have to pass quality and compatibility checks. |
| `usage` | `auto` reads material texture labels. Set `color`, `normal`, `mask`, `data`, `ui` or `mutable` when you know the use. Use `mutable` for textures written by code and `data` when exact channels matter. |
| `resolution` | `original` or a maximum edge of `256`, `512`, `1024`, `2048`, `4096` or `8192`. No automatic reduction. |
| `mips` | `full` or `base`. Base only can cause aliasing at a distance. |
| `delivery` | Web project scope only. `universal` sends one portable payload. `specialized` produces shared content and separate BC7, ASTC and fallback archives when block candidates qualify. Deploy the entire folder. Each client downloads one variant. |

Targets are `web`, `android`, `windows`, `linux` and `darwin` (macOS). Use `all` in a change to set the cross-platform value.

## Automation

Use `inspect` with `{"query":"session"}` first. Check for `texture.compression`, then search `help` for `compression`. Run the following through `execute`.

```lua
local c = kaiju.compression
local report = c.inspect{target="web", limit=10}
return report.rows
```

Use `id` for a texture ID or a project-relative folder. For long scans in a persistent session, start `compression.analyze{target="web",async=true}`. Pass the returned `jobId` to `compression.status` or `compression.cancel`. Use `offset` and `limit` to page through results. One-shot CLI invocations should use synchronous analysis.

```lua
local c = kaiju.compression
local row = c.inspect{target="web", limit=1}.rows[1]
local comparison = c.compare{id=row.id, target="web"}
local shot = comparison.capture
shot.parameters.view = "difference"
shot.parameters.scene = "texture"
kaiju.render.capture(shot)
return comparison.rows[1]
```

The MCP `capture` tool accepts the same returned arguments. Choose `texture`, `stage` or `studio` for the scene. For Stage, specify a camera or eye and lookAt framing the object. For Studio, prepare a material preview first. Scene comparisons use two private renders. Use `parameters.format` of `bc7` or `astc` to inspect a block format and `parameters.mip` for a texture mip. Supported views are `original`, `candidate`, `split` and `difference`. Split ranges from 0 to 100.

```lua
local c = kaiju.compression
local plan = c.plan{target="web", changes={
  {scope="Content/Textures", target="web", set={quality="lossless"}}
}}
return plan
```

Review the affected rows. To preview a draft, pass its changes to `compare` or `analyze`. Only after approval, submit `kaiju.compression.apply{target="web",revision=plan.revision,changes=plan.changes}` with save access and the reviewed values. Changes to the source hashes, settings, target or batch invalidate the revision. Use the string `"inherit"` to clear a field.

## How to interpret the numbers

The editor includes Go encoders for PNG, JPEG, bounded channel rounding and a portable opaque block format. An optional FFmpeg installation adds a lossless WebP candidate on Web. The editor verifies its decoded channels. A missing executable leaves the built-in options available. Update the game's SDK to use GPU blocks or base-only rasters.

Automatic lossy processing currently covers eligible opaque 8-bit RGB and RGBA PNGs. Ambiguous and mixed uses, nearest sampling, sprite layouts, masks, UI, mutable data and unsupported precision keep exact pixels by default. Usage detection cannot infer arbitrary shader or Go reads. Explicitly protect those assets. Block textures are immutable. JPEG is restricted to color. Normal comparisons include directional error. Automatic candidates must stay within 2.5 RGB RMS levels, 32 peak levels and approximately 1.5 degrees RMS for normals. Inspect the result in context before shipping.

The portable format stores endpoints and selectors for each 4 × 4 block. Kaiju checks both BC7 and ASTC on each mip and falls back to raster if either fails. Devices without a compatible block format expand the portable pixels to RGBA. Automatic Web delivery allows up to 32 KiB extra per qualifying texture for at least 1 MiB of estimated GPU savings. Explicit download priority removes that allowance.

GPU estimates sum the mip payloads before driver padding. They exclude upload buffers, caches, device fallback, duplicate instances and runtime residency. Encoded sizes exclude outer archive compression, stock assets and game code. Compare a cold download of the exported game on representative hardware. Use `tools/web_smoke.py` with `--texture-mode auto` and `--texture-mode fallback` to trace the downloaded variants and GPU uploads.
