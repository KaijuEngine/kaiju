---
title: Material Studio | Kaiju Engine Editor
---

# Material Studio

For whole-frame effects see [Camera Effects](#camera-effects).

Use [Explore](material_exploration.md) to paint a bottle, inspect its
shading, compare branches and audition a gameplay response. The
[sculpting guide](material_sculpting.md) covers lighting and editable masks.

Open **Materials** to start with an editable copy of **Toon Glass**.
Wait for **Live** at the bottom of the workspace. Click **Compare**, then
open **Painted highlight** in **Controls** and increase **Width** from
0.11 to 0.25. Turn on **Sun** and watch the broader streak travel across
the glass. The original and edited versions share the same mesh, camera
and lighting. Click **Compare** again to release the original.

Preview and save use the Vulkan SDK's `glslc`. Make sure it is on the
editor's PATH. Games load the compiled shaders from the material asset.

![Toon Glass in the live preview with exposed controls](../img/material-studio.png)

Drag either sidebar divider to resize the library or inspector. In split
view, drag the divider above the tab strip to change the preview height.

## Camera Effects

Choose **Materials → Camera Effect** for a pass-through graph or **Depth Echo**
for animated feedback on nearby geometry. In **Graph**, connect one display
RGB value to **Display RGB**. Try inserting `one_minus`
between `previous_pass` and the output to invert the image. The preview uses
a metal reference surface and the selected lighting rig. **Compare** toggles
the entire pass off. Click **Show effect** to restore it. Orbit the view to see how the effect responds to motion.

Save the graph as a project `.material` and click **Add to Camera**. In
[Lighting → Camera](lighting/camera.md#full-screen-camera-passes), check
the scope, reorder the pass and adjust **Mix**. Save Lighting separately.
To reuse a saved graph, choose **Camera Effect** in Lighting and click
**Add**. The graph's numeric controls are compiled when saved. Editing the
asset updates all uses. Each use has its own mix and bypass. From a pass, choose **Edit graph in
Material Studio**. Save changes and click **Back to Camera** to return to
that pass without adding a duplicate.

| Node | Meaning |
| --- | --- |
| `screen_uv`, `pixel_size` | Normalized pixel center and one pixel in UV units. The origin is at the top left. |
| `previous_pass(uv)` | Current input image, sampled bilinearly with edge clamping. The first pass sees the graded scene. |
| `camera_depth(uv)` | Original opaque depth in world units along the view axis, sampled at the nearest pixel. Sky reads zero. To align with warped color, apply the same UV transform. |
| `time`, `frame_delta` | Shader clock and elapsed seconds. A held preview clock gives a zero delta. |
| `history_color(uv)` | Previous submitted frame's final stack output before overlays, sampled at the given UV without motion compensation. All passes in a view share this image. |
| `history_valid` | False on the first frame, after a temporal reset, resize or active stack change, or when the clock goes backwards. On reset, history reads the current input and delta is zero. |

### Author through Lua or MCP

Inspect `material.library`, `material.operations{domain="camera"}` and
`render.camera_passes`.
Run the [Depth Echo example](../examples/automation/camera_effect.lua) and
capture `studio`. Inspect `material.compile{backend="camera",stage="compute"}`
for the generated code and node mappings. With save permission, finish a
draft command with `kaiju.material.save{path="Content/Echo.material"}` in
place of the preview. In a separate command, append the saved effect to
the project default while preserving the other passes.

```lua
local graph = kaiju.material.open{path="Content/Echo.material"}
local r = kaiju.render
local passes = r.settings().config.default.post.passes or {}
local index = #passes + 1
for i, pass in ipairs(passes) do
    if pass.id == "depthEcho" then
        assert(pass.asset == graph.id, "Choose an unused pass ID")
        index = i
    end
end
passes[index] = {id="depthEcho", effect="cameraEffect",
                 asset=graph.id, params={mix=.8}}
r.configure{post={enabled=true, passes=passes}}
```

Check the scope and bypass state with `render.settings`. Capture `production`
headlessly or `viewport` in Lighting. Use `render.save{}` when authorized.
Use `material.open` to edit the saved effect. Mesh application and surface
probes require a surface graph.

## Choose a starting point

Choose **Materials** in the library on the left. Search by name or
description, hover over an entry for a summary, or use the arrows below
the library to browse more entries. Search terms can appear in any order.
Choosing a preset opens a new copy.
Save your current work first if you want to keep it.

| Starting point | What to try |
| --- | --- |
| PBR, Unlit | Replace **Base Color and Alpha** with your texture. PBR also accepts normal, packed occlusion/roughness/metallic and emission maps. |
| Glass, Metal, Plastic, Fabric, Clear Coat | Switch between **Daylight** and **Night** while tuning roughness. Inspect the weave on a plane or the brushed finish on a sphere. |
| Toon Glass, Toon Lighting, Painted Highlight, Cel Shading | Rotate the sun to check the boundaries between bands. Adjust feathering to keep a highlight readable at a distance. |
| Halftone, Cross Hatching | Change **Density** to match the size of the mesh's UV islands. |
| Stylized Water | Use a subdivided mesh to see displacement. **Wave height** moves vertices while **Water ripples** shades the crests. |
| Snow, Moss, Wetness, Dust, Rain, Ice | Try a capsule or a project mesh with broad faces and sloped sides. Snow and dust respond to the world-space normal. |
| Dissolve | Scrub **Progress** through its range to reveal the bright edge of the masked cutout. |
| Hologram, Force Field, Energy Shield, Magical Emission | Tune animation speed and tint. Numeric RGB values above one can drive bright emission. |
| Heat Distortion | Use a screen-aligned quad with UVs matching screen coordinates. The effect samples the opaque scene behind it. |

## Build a gradient material from scratch

This example colors a mesh along its horizontal UV axis, then adds an
adjustable glow near the silhouette.

1. Choose **New** and name the material *Dusk Glaze*. The graph opens
   with a single **Base color** constant wired to **Material output**.
   Click the color swatch under **Selection** to try a solid color first.
2. Choose **Nodes** in the library. Add `uv`, leave it selected, then
   add `x`. Studio connects compatible pins on the selected card when
   adding a node. The result of `x` is the horizontal coordinate.
3. Leave `x` selected. Switch the library to **Values** and choose
   **Gradient** under **Ramps**. Drag the new card's right pin to
   **color** on **Material output**. This replaces the solid color
   connection. Use **Arrange** to spread the cards out if necessary.
4. Open **Appearance**. Under **Gradient**, pick colors for **Start**,
   **Middle** and **End**. Move **Middle position** toward zero to
   compress the first transition. **Smoothness** blends from straight
   segments to eased transitions. Choose **Plane** for a flat view.
5. Choose **Layers**, click **Fresnel rim** in **Effects**, then switch
   the preview to **Sphere**. Increase **Falloff** to narrow the rim.
   Under **Selection**, set **Mask** to the `x` node. The glow now fades
   toward the low end of the gradient.

The **Curve** entry in **Values** works the same way as **Gradient** and
returns a scalar. Feed it a mask and adjust the three values to control
the strength of an effect. The lowercase `gradient` operation under
**Nodes** simply extracts a horizontal gradient from UVs.

## Shape the controls a teammate will see

**Appearance** gives the preview the entire center panel. **Controls** on
the right lists the material's exposed parameters. Click a group heading
to fold it. Enter three linear RGB numbers or click a color swatch. For
texture inputs, use **Choose texture** to select a project asset.

To add a texture to a new graph, choose **Values** → **Texture from
Content**. Add **+ sampler** under **Parameters**, then add `uv` and
`sample` under **Nodes**. Connect the texture, sampler and UV coordinates
to the matching inputs of `sample`. The result is a linear color. For raw
data such as a packed mask, create **+ texture2d** under **Parameters** and
use `x`, `y`, `z` or `w` to extract a channel from the sampled value.

Select a constant in **Graph** and choose **Expose in Controls** to make
it adjustable. **Edit control** lets you change its label, group, description
and order. For a scalar, enter two increasing numbers such as `0 5` in
**Min Max** to give it a slider. Clear the range to use a numeric field.
**Use in graph** adds another reference to the same value. Remove every
reference before deleting a parameter.

**Reset** returns a control to its saved value, or its original value in
a new preset. **Reset all to saved defaults** affects controls with a
matching original parameter. Use **Undo** and **Redo** for structural
edits, including deleted layers. A continuous slider drag is one edit.

## Stack effects

![The original glass on the left and a more opaque version with the rim disabled on the right](../img/material-layers.png)

The base runs first. Read the stack from the bottom up. Click an effect
in the library to add it on top or drag one onto a layer name. Drag a
layer by its name or use **Up** and **Dn** to change the order. Try placing
a painted highlight before and after a halftone layer to see how the order
changes the print pattern.

Select a layer to edit its name, controls, blend, amount and mask.
**Amount** sets the strength. **Mask** multiplies it by a scalar graph
value clamped to the range from zero to one. A black mask preserves the
incoming color. A white mask uses the full amount.

| Blend | Result at full strength |
| --- | --- |
| mix | Use the effect's color. |
| add | Add the effect's color to the incoming color. |
| multiply | Multiply the two colors channel by channel. |

**On** toggles a layer. **Solo** isolates one or more layers over the base.
These choices affect the saved shader. Clear Solo before saving if you
want the entire stack. **X** removes a layer. If another branch uses its
outputs, reconnect that branch first.

**Edit effect graph** opens the function shared by matching layers in
the document. Each layer has its own control values. Choose **Make local
copy** before editing the function to change just one layer.

**Import effect stack from material** copies a saved Studio material's
layers, masks, functions and required controls above your existing stack.
Your base, opacity and renderer settings stay in place. The copy is
independent of the source asset. Effects that need scene color or depth
require the source's transparent setup. Start with a copy of that
material instead.

Layers are ordinary graph operations. Editing the effect function is the
easiest way to preserve the stack. Changing the structural mix wires or
layer roles can turn part of the stack into a custom base. Use **Undo**
if a layer disappears after rewiring.

## Work in the graph

![The Fresnel rim function and glass coverage connected to the material output](../img/material-graph.png)

Choose **Expand** for a larger canvas and **Split** to bring the preview
back. The **Nodes** library puts compatible operations first when a card
is selected. Drag between an output on the right and an input on the
left. If types disagree, check the message along the bottom for a
suggested conversion. Drop a single compatible card on a wire to insert
it between two operations.

To create a function, select connected operations with a single outgoing
result and choose **Function**. Connections coming into the selection
become typed inputs. Double-click the resulting call to edit its contents.
In **Functions**, choose **+ Call** to reuse the definition or **Import
from material** to copy definitions from another saved Studio asset.
A function can call other functions. Recursive calls are rejected.

For a visual group, set **Frame label** under **Selection** and click
**Group**. Drag the frame header to move its contents. **Align** stacks
selected nodes vertically. **Arrange** lays out the current graph and
clears manual wire bends in that graph.

### Sample terrain weights

1. In **Terrain**, set **Weight textures** to the comma-separated names
   you want in the material, in a stable order. The **Mesh Terrain Weights**
   preset uses `Soil, Gravel, Grass, Moss, Snow, Wetness`. A missing weight
   samples as zero. The profile accepts up to 24 names.
2. Open the main graph in Materials. Search **Nodes** for the weight name
   or `Mesh Terrain weights`. Choose a row such as **Wetness · atlas1.y**.
   The selected scalar reads the green component of the second map. Connect
   it to the mix factor for a dry and wet roughness pair. Undo removes the
   inserted nodes and new parameters together.
3. Connect at least one scalar per atlas page to the material output. The
   renderer skips disconnected samplers and sorts texture IDs. Keep the
   linear data textures `atlas0` through `atlas5` in the first sampled slots.
   Use names that sort after them for other textures. Reordering a terrain
   profile changes the meaning of those slots. Check the graph when changing
   the order. Standalone preview uses zero maps for new inputs.
4. Select the saved material in **Terrain**. Check **Shaded** and the
   published Stage. A texture page contains four independent linear 8-bit
   values. Leave **RGBA weights** empty to retain vertex paint.

Each section bakes a separate set of maps. **Weight texel size** defaults
to one terrain unit. The baker retains inset UVs when the layout is safe,
fits full-range layouts to texel centers, and splits overlapping or missing
UVs into padded triangle tiles. The original editable mesh keeps its UVs.
The published mesh uses UV0 for weights, so use position-based mapping for
repeating rock detail when the output UVs change. The graph samples level
zero to prevent bleed between stacked surfaces. Lower the triangle limit
or increase the texel size if a section exceeds the bake budget.

For example, this creates an editable draft from the six-channel preset.
The example reads the active terrain with the order given above.

```lua
local terrain = kaiju.terrain.current()
local m = kaiju.material
local channels = m.library().terrainChannels
assert(channels[6].name == "Wetness" and channels[6].component == "y")
local draft = m.create{preset="terrain-weights"}
return m.patch{revision=draft.revision, edits={
  {op="terrain.sample", source="Wetness", id="bankWeight"},
  {op="connect", source="bankWeight", target="roughness", pin="weight"}
}}
```

Headless scripts can open a saved source with `kaiju.terrain.open{path=path}`
instead of reading the live workspace.

### Write and sample a runtime virtual texture

Use a [shared RVT asset and volume](runtime_virtual_texture.md#create-a-shared-projection)
to project one material onto another. For a wet riverbank, choose the
**Extended** layout and fit the volume around the bank and nearby rocks.

1. Give the bank the **RVT Output** preset (`rvt-writer`). Enable
   **Writer** on its **TerrainVT** component and select the RVT asset.
   Adjust **Base color**, **Roughness** and **Height offset**. To paint
   the wet area, connect a terrain wetness weight to `rvt_mask`.
2. Give a rock the **RVT Sample** preset (`rvt-receiver`). Enable
   **Receiver** on **TerrainVT** and select the same asset. Save both
   graphs. Check the contact in Stage and Play. Standalone Material
   Studio preview uses the rock's own material when no pages are bound.
3. Adjust **Blend distance** (`vtDistance`) in world units and **Blend
   amount** (`vtAmount`). The receiver blends color, normal and roughness
   using coverage, mask and vertical distance. **Displacement scale**
   (`vtScale`) shifts the contact height without moving vertices.
   Wire specular or displacement into your own effects as needed.

On an existing surface graph, choose **Nodes → Connect RVT Output**.
This fills empty RVT color, normal and roughness pins from the visible
surface. You can change these connections independently afterward.

| Output pin | Value supplied by the writer | Sample node with prefix `soil` |
| --- | --- | --- |
| `rvt_color` | Linear color | `soilColor` |
| `rvt_height` | Absolute world Y. Add an offset to the Y of World Position for relative changes. | `soilHeight` |
| `rvt_normal` | World normal. Convert a direction with `rvt_world_normal`. | `soilNormal` |
| `rvt_roughness` | 0 to 1 | `soilRoughness` |
| `rvt_specular` | 0 to 1 | `soilSpecular` |
| `rvt_mask` | 0 to 1, defaults to 1 | `soilMask` |
| `rvt_displacement` | 0 to 1, defaults to 0 | `soilDisplacement` |

**Color and height** uses an 8-bit height channel. **Surface** adds
world normal, roughness and specular. **Extended** adds mask and
displacement, with height steps of the volume's Y span divided by 65535.
Each XZ position has a single projected surface. Use
[mesh weights](#sample-terrain-weights) for overlapping cave floors and ceilings.

Choose **Nodes → RVT Sample group** to add editable lookups to another
surface. The group reserves the first two texture slots for `vt0Table`
(nearest) and `vt1Atlas` (linear). Keep the placeholders for Stage to
replace. Use the **Coverage** output (`soilValid`) to fall back to your
own material outside the volume or on missing pages. The raw
`rvt_sample` node returns RGB and height, `rvt_attributes` returns an
encoded normal, roughness and specular, and `rvt_extra` returns mask
and displacement in X and Y. The group decodes the normal for you.

For example, this Lua draft keeps the original surface as the writer
and reads the projected roughness and color for the visible pass.

```lua
local m = kaiju.material
local draft = m.create{preset="metal"}
return m.patch{revision=draft.revision, edits={
  {op="rvt.output"},
  {op="rvt.sample", id="soil"},
  {op="connect", source="soilColor", target="@output", pin="emission"},
  {op="connect", source="soilRoughness", target="@output", pin="roughness"}
}}
```

In the RVT asset, set **Page writer** to **Auto** or **GPU** for Vulkan
compute projection on supported devices. Material Studio and Lua use
the same graph. Each page evaluates the branches connected to RVT outputs.
Use parameters, vertex color, UV, world position and normal, arithmetic,
gradients, noise and texture samples. Choose **CPU** to force software
projection with the same graph.
The writer sees the top-down orthographic projector, so **View** always
points along positive Y. Each writer can evaluate up to 512 connected
instructions after the compiler expands functions.

Writer branches cannot use time, scene color or depth, lighting queries,
screen derivatives, object-space mesh inputs, matrix transforms, vertex
interpolators or recursive RVT reads. Keep these effects on the visible
surface. Wire a simpler branch directly to the RVT pin. A visible
tangent-space normal map needs its own world-space normal for the
projection. The writer projects the supplied mesh triangles. A visible
vertex displacement needs a corresponding `rvt_height` for the contact
height to follow it.

The GPU can keep 31 intermediate values live at once and uses up to
8 MiB for one writer's instructions, properties and texture data. The
compiler reuses values' storage after the last use. A long graph can fit
even when it has many more than 31 nodes. Writer `sample` reads level
zero. Choose `sample_level` to use a coarser mip. A fixed level packs
the chain up to that level. A variable level packs all available mips.

Pages that exceed these limits use CPU projection automatically.
For [streamed textures and UDIM sets](streaming_virtual_textures.md),
the CPU reads cooked pages through a private cache of 16 pages per
sampled texture. That cache also supplies texels for smaller grids that
fit in the GPU writer. The camera keeps its own resident pages.

After moving a writer in Stage, check
`kaiju.render.settings().virtualTextures.runtime[assetID]` in the live
editor. `gpuLoaded` counts GPU page submissions since the cache opened.
`directResident` counts resident pages written directly by the GPU.
`gpuPages`, `cpuPages`, `bakedPages` and `gpuFallbacks` describe the last
update. Inspect `gpuError` for the fallback reason. A graph exceeding
the 512-instruction limit or using an unsupported operation fails
validation for both paths.

### Blend a rock into terrain

For the older named-volume workflow, leave **Asset** empty. For a shared
RVT asset use [RVT Sample](#write-and-sample-a-runtime-virtual-texture).

1. In Stage, add **TerrainVT** to a mesh with the terrain's vertex colors.
   Enable **Writer** and turn off **Receiver**. If you packed weights into
   the vertex colors, the projection will show those RGB values.
2. In Materials, create **Mesh Terrain Receiver** (`terrain-vt-receiver`),
   save it and apply it to a separate rock. Add **TerrainVT** to the rock
   with **Receiver** enabled. Keep **Writer** off.
3. Match **Volume**, **Minimum** and **Maximum** on both components.
   Match the rock's **World minimum** (`vtMin`) and **World maximum**
   (`vtMax`) to those corners. The defaults cover the box from
   `(-32,-16,-32)` to `(32,16,32)`. Validate authoring and save Stage.
4. In Stage, move the ground or toggle **Enabled** on either component.
   The preview follows the edit even when the mesh is deselected. Check
   the same contact in Play. **Blend distance**
   (`vtDistance`) fades the contact over one world unit vertically by
   default. Set it to zero to turn off blending. Adjust **Rock**,
   **Rock roughness** and **Terrain roughness** in the graph or instance.
   Terrain roughness is a control supplied by the receiver. The writer
   supplies the highest upward-facing surface's vertex color and height.

The graph reserves the first two sampled texture slots for `vt0Table`
(nearest) and `vt1Atlas` (linear). Standalone preview and missing pages
use the rock's own appearance. Inside a cave, the projected surface may
be the roof above you. Use [section weights](#sample-terrain-weights)
for separate detail on overlapping terrain surfaces.

To create other world-space projections, search **Nodes** for
`world_position`. The result has type `WorldPosition`. Use `xyz` for
vector math, or pass `x` and `z` to `make_uv` for a top-down projection.
The vertex stage sees the transformed input before graph displacement.
The fragment stage sees the displaced surface. This operation requires a
mesh and is unavailable to camera and compute graphs.

### Canvas controls

Keep the pointer over the canvas and leave text fields before using
shortcuts. Use Command in place of Ctrl on macOS.

| Action | Gesture |
| --- | --- |
| Pan and zoom | Drag empty space or use the middle or right mouse button. Scroll to zoom around the pointer. |
| Jump to a region | Click or drag in the minimap. |
| Frame the graph | **F** |
| Center the output card | **Home** |
| Toggle cards or select a region | Shift-click a card or Shift-drag from empty space. |
| Select all | **Ctrl+A** |
| Copy, paste or duplicate | **Ctrl+C**, **Ctrl+V**, **Ctrl+D**. Paste within the same graph or function. |
| Group or ungroup | **Ctrl+G**, **Ctrl+Shift+G** |
| Remove selected cards | **Delete** |
| Open a selected call or go up one level | **Enter**, **Backspace** |
| Adjust a scalar constant | Drag horizontally across its value. Drag its header to move the card. |
| Disconnect an input | Alt-click its pin. |
| Route a wire | Alt-drag the wire to add a bend. Drag the bend to move it or Alt-click to remove it. |
| Cancel a drag | **Esc** |

## Check the result

Drag in the preview to orbit, scroll to zoom, and click **Reset** to
restore the camera. **Orbit** moves the camera automatically. **Sun**
rotates the light in **Studio**, **Daylight** and **Night**. In **Settings**,
adjust preview exposure or enter a project path such as
`Content/Lighting/Workshop.hdr` for a reflection environment. Clear the
path to remove it. The **Stage** rig uses the stage lighting profile.

Choose **Project** to preview a project mesh or **Selected** to use the
last mesh selected in Stage. The preview isolates the mesh against a
checker floor. Open **Explore → Audition** for motion and lighting controls.

### Audition a character

Choose a clip under **Character pose** to start playback. Scrub to pause,
rewind, loop or change speed from 0.1× to 3×. **Root motion** lets the
character travel. Leave it off to hold the root at its initial position.
The shader clock can be frozen while the character moves, or vice versa.
With **Selected**, choose **Stage pose** to follow the character's live
bones. Turn off **Follow Stage pose** to hold the pose. The preview removes
the entity's world transform and leaves the Stage animation untouched.

**Inspect**, **Sculpt** and **Paint** hold the character still while you work.
Compare keeps both versions on the same pose. Release it before switching
between rigid and skinned geometry or changing shadow variants. Clip sampling
uses the same linear, step and cubic spline curves as Stage and game playback.
Reimport the original glTF or GLB if Studio reports missing cubic tangents
on a previously imported mesh. The saved key values alone cannot recover them.

Studio sizes the joint palette to the skeleton. A vertex's joint indices
address that mesh's joint list. On Vulkan each visible group must fit the
device's storage buffer range, using 16 bytes per instance plus 64 bytes
per joint. Rebuild existing skinned materials and custom shaders with the
current renderer headers. Binding 4 now contains a table of offsets and
joint counts followed by the active matrices. Use `skinMatrix()` in custom
vertex shaders to share the renderer's lookup and bounds checks.

### Study cast shadows

Enable **Directional shadows** with Studio, Daylight or Night lighting.
Rotate the sun and toggle **Checker ground** to separate self-shadowing
from the cast silhouette. Opaque and masked surfaces cast shadows in this
study. Transparent glass can receive lighting without casting an opaque
silhouette. The study is temporary. Use **Cast shadows** on the material
to enable casting in the game. Verify final lighting in Stage.

See [Vulkan diagnostics](../engine/material_diagnostics.md) to inspect a
fragment, compare layer timings or reproduce a pose through automation.

Graph swatches show simple values and UV patterns. For textures, lighting
or motion, select a card and click **Preview node** to render that branch
on the mesh. Inside a function, the preview uses the first call path in
document order. Choose **Return to full material** or **Appearance** to
leave the node preview.

### Renderer settings

| Setting | When to use it |
| --- | --- |
| Domain | Choose **surface** for PBR, **unlit** for a final color, or **lighting** for a custom lighting response. |
| PBR lighting | Enable for a surface with separate **color** and optional roughness, metallic, normal and emission outputs. Leave it off when the graph shades its own final color. |
| Blend | Use **opaque** for solid surfaces, **masked** for cutouts, **transparent** for partial opacity and **additive** for glowing effects. Additive adds RGB directly, so fade it by scaling the color. Scene color and depth reads require transparent blending. |
| Two-sided | Show the back faces of a thin mesh. PBR flips the lighting normal on the back. Masked surfaces already draw both faces. |
| Alpha cutoff | In masked mode, pixels below the cutoff disappear. Start at 0.5. |
| Skinned | Build for meshes animated with bones. |
| Cast shadows | Include a shadow pass for opaque or masked geometry. Transparent and additive materials cannot cast solid shadows. |

A combined **surface** output replaces separate color, opacity and lighting
channels. The **position** output can still drive vertex deformation.

If **Last valid preview** appears, the mesh still shows the last successful
build. Check **Settings** → **Build diagnostics**. Use **Show node** or
**Show function** where available. A disconnected card with incomplete
inputs also needs fixing or deleting. **Code** shows the generated shader
by stage. Choose **Mesh GLSL** for renderer-specific lighting. The portable
**GLSL** and **WGSL** views report unsupported capabilities when a graph
requires engine PBR.

![The generated vertex shader in the Mesh GLSL view](../img/material-code.png)

## Save and apply

**Save** builds an editable `.material` asset in the current Content
folder. Subsequent saves update the open asset. **Save copy** creates a
separate asset with its own identity. The source graph, controls, layout,
renderer settings and compiled shaders travel together. Save before
closing the editor. Open the asset from Content or use **Open** in
Materials. For [native materials](shading.md) without a Studio graph,
open the source from **Content** in your configured code editor.

Select one mesh in **Stage**, return to **Materials**, and choose **Apply
to Stage** after the material finishes saving. Review the change in
Stage, where you can undo it or save the stage. Subsequent saves update
objects using the material, even when you add parameters, change texture
slots or switch blend modes. Existing overrides survive when their IDs
and types still match. Review the log for removed overrides and save the
stage to keep the updated bindings.

If live replacement fails, Studio keeps the previous material on screen
and reports the error separately from the file save. Correct the problem
and save again. Changing a mesh between rigid and skinned rendering needs
a skeleton rebind. See [runtime constraints](../engine/material_runtime.md#development-and-reload).

To review an AI-authored variation, see
[Author materials through MCP](../engine/automation.md#author-materials-through-mcp).
The agent can start from your unsaved graph, protect a layer, and preview
selected edits as one Studio undo step. Session locks constrain automation
and leave your manual controls editable.

See the [material language](../engine/material_language.md) for the type
system and the [material runtime](../engine/material_runtime.md) for
gameplay parameters and renderer limits.
