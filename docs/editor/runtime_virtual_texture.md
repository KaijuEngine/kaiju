# Runtime virtual textures

A runtime virtual texture (RVT) lets one mesh sample a surface projected
from other meshes in the same Stage. For example, the ground can write
grass color and elevation, then rocks can pick up grass along their bases.
The world XZ projection has one top surface per location. Use mesh
attributes for cave ceilings or multiple floors that overlap in XZ.

## Create a shared projection

1. In **Content**, choose **New RVT**, enter a name and choose a layout.
   Save, then double-click the `.rvt` asset to edit the settings again.
2. In **Stage**, drop the asset in the viewport to create an **RVTVolume**.
   Each Stage can have one enabled volume per asset. Reuse the same asset
   in another Stage with different bounds.
3. Select the ground meshes, then right-click in the hierarchy and choose
   **Fit … RVT to selection**. On a published terrain root or section, use
   **Fit … RVT to terrain** to include the entire published hierarchy.
   These undoable actions add one world unit of padding. Edit **Minimum**
   and **Maximum** in the volume inspector for a custom world-space box.
   Select the volume to see its bounds outlined in cyan.
4. Add **TerrainVT** to each source mesh, choose the same **Asset**, enable
   **Writer** and clear **Receiver**. A Material Studio **rvt-writer**
   graph can provide surface attributes. Assigning the RVT to a Mesh
   Terrain build profile creates the terrain writers and fits a volume
   on first publication if the Stage has none for that asset.
5. Add **TerrainVT** to the rocks, select the same **Asset** and enable
   **Receiver**. Use the [editable **rvt-receiver** graph](material_studio.md#write-and-sample-a-runtime-virtual-texture) and tune its
   blend distance. Save the Stage and check the result in Play.

The volume's corners are world coordinates. Refit after moving the
ground. Existing volumes keep their bounds when the terrain is published
again. The linked component ignores its legacy name and bounds. Leave
**Asset** empty only for the named-volume workflow with matching
`vtMin` and `vtMax` parameters.

## Settings

| Setting | Default | Meaning |
| --- | --- | --- |
| Layout | Color and height | **Surface** adds normal, roughness and specular. **Extended** also adds 16-bit height, mask and normalized displacement. |
| Page writer | Auto | **Auto** selects the supported path. **GPU** requests GPU rendering with CPU fallback. **CPU** explicitly uses software projection. |
| Tile size | 64 | Interior texels per side, a power of two from 8 to 256. |
| Border | 1 | Neighboring texels for filtering, from 1 to 8 on each edge. |
| Virtual tiles per side | 32 | A power of two from 8 to 256, or up to 512 with adaptive tables. Multiply by tile size for virtual resolution. |
| Resident tiles per side | 8 | From 2 to 32. Tile size plus both borders, times resident tiles, must be at most 4096. |
| Uploads per frame | 8 | Limit page updates per frame, from 1 to 1024. |
| Adaptive page tables | Off | Allocate fine regions on demand while retaining a coarse directory. Enable this for 512 virtual tiles per side. |
| Request block compression | Off | Request BC3 or ASTC 4×4 where supported. Unavailable formats fall back to RGBA8. |

When compression is enabled, Content and automation round an odd border
up to the next even number to align each padded tile to four texels.
For example, the default 64 texel tile changes from 66 to 68 padded
texels. The dialog shows the resulting atlas size per layer. Turning
compression off preserves the current border. Compression is lossy.
Leave it off for precise height or mask comparisons. Check the actual
format in **Lighting → Profile → Live virtual textures**.

Select a volume in that same panel to inspect the writer. **GPU-only
slots** shows how many resident pages were written directly to the atlas.
**Direct writes** counts newly submitted pages and their uncompressed size
in the last update. Check **GPU total** for the lifetime count. A stationary
camera can show zero new writes while the projected material remains visible.

Vulkan bins triangles on the CPU, then renders and optionally compresses
pages on the GPU. The renderer copies those blocks directly into the
physical atlas. Baked pages and CPU fallbacks can occupy other slots in
the same atlas. Saving a low-mip bake evaluates the writers separately.
Use the [live counters](../engine/streaming_virtual_textures.md#read-live-cache-statistics)
to check the active path in an attached MCP session.

Adaptive tables group fine pages into regions of 2 × 2 tiles for virtual
sides up to 64, 4 × 4 for 128 and 8 × 8 for 256 or 512. The resident
tile count limits how many regions can stay active. If neighboring areas
keep replacing each other as the camera moves, increase resident tiles
per side or reduce virtual resolution.

## Control writer visibility and overlap

Each **TerrainVT** writer can target its primary **Asset** and up to
three additional assets. Targets must be distinct. A receiver on the
same component samples the primary asset. The Stage inspector and
automation use the same component fields.

| Field | Setting and effect |
| --- | --- |
| `MainPass` | `always` keeps the mesh visible alongside the projection. `never` hides the drawing while keeping the writer and collision active. `from-volume` follows **Hide Primitives** on the active **RVTVolume**. The default is `always`. |
| `SortPriority` | An integer from −32768 to 32767. Higher values win where two writers overlap. The highest projected surface wins at equal priority. The default is zero. |
| `SkipMips` | Omit the writer from zero to seven coarsest levels. Use this to leave small details out of distant pages. The default is zero. |
| `MinCoverage` | Zero uses **Skip Mips**. Values 1 to 7 replace that rule with a minimum projected diameter of 2 to 128 texels, doubling with each step. The estimate uses the writer's world bounding box diagonal and the larger XZ dimension of the volume. |

For example, a thin gravel strip can use `MainPass="from-volume"`,
`SortPriority=10` and `MinCoverage=3`. With `HidePrimitives=true` on the
volume, the strip appears on receiving surfaces at levels where it
covers at least eight texels. Deactivating that volume restores the
normal mesh drawing unless another volume still hides it. Disabling
the mesh entity itself stops both drawing and projection.

The color and surface layouts quantize height to 255 valid codes over
the volume's Y range. **Extended** uses 65,536 codes and a separate
coverage channel. A single projected sample cannot distinguish stacked
floors. Set bounds close to the useful height range for better precision.

The renderer keeps a coarse fallback when it contains a valid surface.
On supported Vulkan devices, feedback-enabled receiver shaders request
visible tiles and mip levels. On other devices, the engine uses receiver
positions and camera distance. Transform, activation, property and
texture slot changes invalidate the affected writer's pages, including
neighbor borders and parent levels. The upload budget limits successful
page renders per frame. CPU projection may still examine many triangles
in a coarse page.

## Bake distant detail

Save the Stage once the writers, material graphs and volume bounds are in
place. Select the **RVTVolume** in the Stage hierarchy, then right-click
and choose **Bake RVT low mips…**. Enter `2` to save the two coarsest
levels or `0` to clear the previous bake. The maximum is six levels,
limited by the number of virtual tiles per side. For example, 32 tiles
per side supports five baked levels. The highest resolution stays live.
The command uses the current Stage, including unsaved writer edits.

Double-click the RVT in Content to see the stored level count and byte
size. A bake is a separate product in `database/rvt/`. Saving replaces
the previous product for that asset. Use separate RVT assets for Stages
that need different bakes. Debug builds map the product by asset ID,
and release builds pack it with the referenced RVT. If the volume,
writer geometry or material inputs change, the renderer uses the live
projection. Rebuild to update the saved levels. For a damaged product,
rebuild or clear before packaging.

## Automate authoring

Pass `--allow-save` for Content saves. Create a new asset in one request.

```lua
local r=kaiju.rvt.open()
r.path="Content/Valley.rvt"
r.settings.layout="surface"
return kaiju.rvt.save(r)
```

For a later edit, open by path or ID and keep its ID and revision.
Reopen if another author changed the source.

```lua
local r=kaiju.rvt.open{path="Content/Valley.rvt"}
r.settings.uploadsPerFrame=12
r.settings.writerMode="auto" -- Also accepts "gpu" or "cpu".
r.settings.adaptive=true
r.settings.virtualSide=512
r.settings.compression=true
return kaiju.rvt.save(r)
```

Reopen the asset with `kaiju.rvt.open` to read the saved values,
including any border adjustment. These values describe the requested
settings. Inspect `kaiju.render.settings().virtualTextures` in an attached
session to check the runtime result on the active device.

In a separate Stage edit, fit a projection around existing entities.
Substitute your mesh names or IDs. Set `terrain=publishedRootID` in
place of `selection` to include a published terrain and its children.

```lua
local stage=kaiju.stage.current()
local r=kaiju.rvt.open{path="Content/Valley.rvt"}
local volume=stage:create("entity",{name="Valley volume",
    components={rvtVolume={Asset=r.id}}})
kaiju.rvt.fit{id=volume.id,selection={"Meadow","Cliff"},padding=2}
stage:save()
```

With the Stage open, use a separate attached request with the editor's
save grant to bake low mips. The revision covers the source and saved
product. Open again to inspect `bakedLevels`, `bakedBytes` or `bakeIssue`.
The bake command needs the active volume and its writer geometry. A
headless session can read the metadata and use the packaged result.

```lua
local r=kaiju.rvt.open{path="Content/Valley.rvt"}
return kaiju.rvt.bake{id=r.id,revision=r.revision,levels=2}
```

Use `levels=0` to clear. The saved Stage references the Content ID.
The runtime can generate all pages live when no bake is present.

## Combine streaming and runtime textures

After running the [linked Mossbank example](mesh_terrain.md#blend-ground-color-onto-nearby-rocks),
the optional **grain** step adds a streaming sRGB texture to the Granite
receiver. It samples stone detail in world XY and blends it with the base
color before the ground projection. The **Grain amount** parameter
remains editable in Material Studio. Use this step once on the example.
The commands below use an engine noise texture to make the two effects
easy to distinguish. To try your own rock detail, choose another sRGB
source in the copy command.

```powershell
New-Item -ItemType Directory -Path (Join-Path $project "Imports") -Force | Out-Null
Copy-Item -LiteralPath src/vfx/textures/noise_voronoi.png -Destination (Join-Path $project "Imports/Noise.png")
$import = & $kaiju eval 'local a=kaiju.assets local p=a.plan_import{source="Imports/Noise.png",path="Content/Noise.png"} return a.import{source="Imports/Noise.png",path="Content/Noise.png",revision=p.revision}' --project $project --allow-save | ConvertFrom-Json
if ($LASTEXITCODE -ne 0) { throw "Noise import failed" }
$params = @{step="grain";grain=$import.action.id} | ConvertTo-Json -Compress
& $kaiju eval 'kaiju.assets.set_virtual_texture{id=kaiju.params().grain,mode="srgb"}' --project $project --params $params --allow-save
if ($LASTEXITCODE -ne 0) { throw "Streaming setup failed" }
& $kaiju run $sample --project $project --params $params --allow-save
& $kaiju validate --project $project
& $kaiju test docs/examples/automation/mesh_terrain_vt_play.lua --project $project --launch --out Mossbank-grain.png
```
