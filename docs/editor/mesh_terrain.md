# Mesh Terrain

Use the **Terrain** tab to build a surface with cliffs, bridges or overhangs,
paint it and scatter foliage. The authoring document holds an indexed triangle
mesh, ordered layers, material references and foliage rules. The workspace
replays the layers to preview each edit. [Stage](stage.md) uses compiled
mesh assets.

For complete example scenes, [build and compare Cinder Fold and Lantern Pass](mesh_terrain_comparison.md).
Both use editable terrain sources, Stage objects and Material Studio graphs.
The [UE 5.9 audit](mesh_terrain_audit/README.md) lists the tool mappings,
measured defaults and outstanding differences.

![Terrain workspace with sculpt tools, the alpine river example and its three layers](../img/mesh-terrain.png)

## Open a saved terrain

In **Content**, select the **Terrain** asset type or search for
`type:terrain`. Double-click a terrain thumbnail or right-click it and
choose **Open Terrain**. The Details panel also offers **Open in editor**.
For the island example, open **LanternPass** with the **Terrain** label.
The **RVT** with the same name is a separate runtime virtual texture.
Right-click it and choose **Edit RVT** to change texture settings.

In **Terrain**, choose **Open Terrain**. Search by name or folder and click
a thumbnail. The folder below each name distinguishes assets with the same
name. The workspace shows the document name and its layers.

Before switching, finish any active stroke and apply or discard the current
preview. If the terrain has unsaved edits, choose **Save** to keep them and
switch, **Discard** to switch without saving, or **Cancel** to keep editing
the current terrain. If saving fails, the current terrain stays open.

## Drop terrain onto Stage

Save any edits in **Terrain** first. In **Stage**, drag the terrain thumbnail
from the **Content** shelf into the viewport. From the full **Content**
workspace, start dragging the thumbnail and hover over the **Stage** tab
until it opens. Keep holding the mouse button and release over the viewport.
Double-clicking the thumbnail opens the source in **Terrain**.

The editor builds the terrain and places its pivot at the drop point. A
nonzero pivot offsets the root's position. Move the root to move the whole
terrain. Drop the same asset again to create another independently movable
placement linked to the same source. Save the Stage to keep the placements.

**Publish to Stage** refreshes every linked placement on the open Stage
and keeps each root's transform. If you delete the first placement, publishing
updates the remaining ones. It creates a root only when none remain.
Existing runtime virtual texture volumes keep their bounds. Check coverage
after moving or adding terrain and use **Fit** if needed.

## Organize terrain assets

The first **Save** uses the current Content folder. At the Content root,
it defaults to `Content/Terrains`. Set **Save folder** in the Terrain
inspector to choose another folder under `Content`. Later saves update
the existing asset. To make an independent copy, change **Name** and
choose **Save as**. The copy defaults to the original asset's folder.

To reorganize an existing asset, use **New folder** in **Content**.
Right-click the terrain and choose **Move to Folder...**. To rename it,
select it and edit **Name** in Details. Both operations preserve the
terrain's identity and existing Stage links.

When you open an older project in the editor, it migrates files such as
`database/terrain/LanternPass.terrain.json` to
`Content/Terrains/LanternPass.terrain` and keeps the old file with a
`.migrated` suffix. If the destination contains a different terrain, check
the editor log. The editor keeps both sources intact.

## Make a clearing

1. Open **Terrain** and give the document a name. Under **Create**,
   choose **Rectangle**. Set size to `32, 1, 32`, segments to `64` and
   choose **Apply**. The width and depth are X and Z. Y is up. Choose
   **Frame** to fit the surface.
2. Rename the new **Sculpt** layer to **Hills**. Choose **Sculpt → Height Sculpt**. Set a
   radius of 6 and a strength of 0.5. Drag over a corner to raise the ground.
   Use **Height Flatten** with a target of 0 and strength of 1 to clear a
   level spot near the center.
3. Add a **Ground cover** layer. Choose **Paint → Attribute Paint**.
   Set the channel to `grass`, target to 1 and strength to 1. Paint a strip
   around the clearing. Check **Mask** in the viewport. The warmest areas
   have the highest weights.
4. Choose **Foliage → Add species** and pick a static project mesh. Enter
   `grass` as its **Channel**. Try density 0.5 and spacing 0.75. Choose **Shaded**
   to see the mesh placements. Hide **Ground cover** to remove them, then
   show it again. Changing the seed changes the layout.
5. Choose **Publish to Stage**. This saves the terrain, builds the section
   meshes and updates the open Stage. Save the Stage separately.
   Move the camera around the clearing and check the compiled result.

## Cut a cave or a tunnel

The surface is an indexed triangle mesh. The floor, underside of an
overhang and top of a hill can all occupy the same XZ coordinates. A
heightmap is one way to create the starting geometry.

1. Apply a **Rectangle** with size `20, 1, 20` and 32 segments.
2. On the **Sculpt** layer choose **Height Sculpt**. Set center to
   `0, 0, 0`, radius to 7, strength to 6 and falloff to 1. Click **Apply**
   once to raise the hill.
3. Add a layer named **Cave**. Leave its opacity at 1, blending at
   **Normal** and mask empty. Under **Modifiers → Boolean**, choose
   **subtract**. Set the cutter to **cylinder** with 16 segments,
   size `3, 10, 3`, rotation `90, 0, 0` and center `0, 2.5, -3`.
   **Preview** and orbit to the negative Z side to see the entrance.
   **Apply** keeps the cut. Toggle the layer to restore the hill.
4. To turn the cave into a through-tunnel, **Load** the Boolean operation,
   set size to `3, 16, 3` and center to `0, 2.5, 0`, then **Update**.
5. For more triangles near the entrance, use **Modifiers → Remesh**.
   Choose **tessellate**, set **Size** to `0, 0, 0` and set **Radius**
   to 1.2 for a spherical footprint. Click a point on the lip and set
   **Target edge** to 0.25 with two iterations. Compare the **Wireframe**
   preview before and after. Zero size and radius affect the whole mesh.
   Use a new sculpt layer for further brush work.

The [arched tunnel example](../examples/automation/mesh_terrain_cave.lua)
uses a custom closed cutter and spline refinement along a ridge. Load
**Tunnel arch** in **Cave passage** to adjust the cutter transform.
Load **Ridge detail** in **Sandstone ridge** to adjust refinement. These
two workspace captures show the same geometry.

![Arched passage under a sculpted ridge](../img/mesh-terrain-cave.png)
![Wireframe showing the local change in triangle density](../img/mesh-terrain-cave-wire.png)

## Viewport controls

| Input | Action |
| --- | --- |
| Alt + drag, middle drag, wheel | Orbit, pan and zoom the preview. |
| Right mouse button | Use the editor fly camera. |
| F | Frame the surface. |
| [ or ] | Decrease or increase the brush radius. |
| Left drag | Sculpt or paint. Releasing finishes one undoable stroke. |
| Shift + drag | Temporarily smooth the selected type of data. |
| Ctrl or Command + drag | Reverse a signed brush. Attribute Paint erases toward zero. Vertex Paint uses its selected secondary action. |
| Escape during a stroke | Cancel the entire stroke. |
| Click with a placement tool | Set the center and direction. Spline tools append a point. Choose **Apply** when ready. |
| Ctrl + drag or Shift + click a spline or paint lasso point | Move the nearest point or remove it. Escape cancels a drag. |

Hover over the mesh to inspect the surface position, triangle, section and
weight under the pointer. A section boundary can share vertices with its
neighbors. **Wireframe** displays the triangles. **Sections** colors each
section separately. Click **Shaded** to cycle the preview. **Paint** shows
unlit vertex colors. **Diffuse** lights those colors without reflections.
**Grey** removes the paint and uses grazing light to reveal small ridges.
**Soft** fills shadows with sky light. **Normals** maps the world-space
normal's X, Y and Z components to red, green and blue. These modes leave
the saved surface and its material unchanged.
Use **Edit → Mesh Inspector** to check dimensions, pivot, section count,
open edges and non-manifold edges. Click a face to select it and the
nearest of its three vertices. Enter a **Face ID** or **Vertex ID** to
inspect them independently. IDs start at 1 and match `terrain.sample` and
`terrain.inspect{detail="surface"}`. The inspector shows the evaluated
mesh, including a visible proposal. Discarding a proposal restores the
accepted values.

Choose **Camera** for exact framing. Set **Eye** and **Target** in terrain
coordinates, or adjust yaw, pitch and zoom. **Turn** and **Pan** make
relative adjustments. Set **Display** and **Channel** here to check a
weight map without changing the active tool. Under **Sample surface**,
choose **Center**, **At pixel** (measured from the top left) or **Cast ray**
with an origin and direction. **Limit** sets the maximum sampling distance.

## Work with layers

The order in the document determines which geometry and weights each tool
receives. A layer runs its operations in order, then runs its child layers.
Hiding a parent also hides its children. Lock layers you want to protect
from editing. Use **Undo** and **Redo** to review changes.
**Nest** places a layer under its preceding sibling. **Group** wraps a layer
in a new parent. **Merge** groups two adjacent layers and keeps both
editable. Select a recorded operation, adjust its controls and use **Update**
to replace that operation. **Apply** adds a new one.

Use **Preview** in the left panel to try a new operation. To try a change
to an existing one, select it in the right panel, choose **Load**, adjust
the settings and choose **Preview** beside **Update**. Both previews update
as you change the settings. Choose **Apply** or **Update** to keep the
result. **Discard preview** returns to the last accepted version. Accept
or discard a preview before saving or publishing.

Use **Label** to name a specific operation, especially if a layer has
several operations of the same type. To make a precise change to a path,
enter a point number starting at 1 and edit **Position**. **Insert** adds
the current **Center** after that point. **Earlier** and **Later** reorder
the path. On a lattice, **Edit cage** exposes XYZ offsets. Click a grid
intersection to select it and drag a colored axis to change the offset.
Each release refreshes the same preview until you apply or discard it.

Opacity blends the result of a layer and its children with the surface
entering that layer. A layer mask multiplies that opacity per vertex.
Use **Invert mask** to edit the complementary region. **Normal** keeps
changes in either direction. **Raise** keeps only increases in local Y
and **Lower** keeps only decreases. X and Z, vertex color and weight
changes still follow opacity and mask.
Paint the mask on an earlier layer. Hiding the layer removes its contribution
to downstream masks. When no earlier layer supplies the channel, downstream
tools read zero weight until you show the layer again.

Keep operations that change topology or section membership on a separate,
unmasked layer at full opacity with **Normal** blending. Start a fresh layer for sculpting or
painting afterwards. **Erase Layer** restores the positions entering the
current layer and requires the same vertex and triangle layout.

## Continue an agent's terrain

Ask the agent for the source path and which layers drive the area you want
to change. For example, try the [Foothills walkthrough](../engine/automation.md#author-editable-terrain).

1. In **Terrain**, choose **Open Terrain** and click **Foothills**.
   If the agent worked in your open document, check for a pending preview first.
2. Select **Glacial river** in **Layers**. Select **River bed** in
   **Operations**, choose **Load** and check that **Channel** is `river`.
   The **River banks** and **Shore mask** splines have independent paths.
3. Ctrl-drag a point slightly to move a bend. Choose **Preview** beside
   **Update**, then **Update** to keep the changed course. **Apply** adds
   another operation. For larger changes, adjust the same point on the
   bank and shoreline paths too.
4. Save, reopen and check the new point positions and label. If the next
   agent will attach to the same editor, it can also read unsaved changes.
   Tell it which document you are editing and what should stay fixed.

For example, ask “Deepen the River bed spline in Glacial river to 0.48.
Keep the points, bank width and my meadow painting. Show me a preview
before updating the terrain.” The [follow-up script](../examples/automation/mesh_terrain_followup.lua)
checks the layer and operation against your latest work and changes only
the depth. The viewport previews the proposal while the tool controls
still show your current values. Choose **Accept** to
keep the changes in one undo step, or **Discard** to return to
your version. Saving the terrain records the editable source.
**Publish to Stage** updates the game scene.

![Reviewing a proposed depth change for the River bed operation](../img/mesh-terrain-proposal.png)

When sharing a project, include the terrain source and referenced Content
assets with their manifests. A standalone rendered image or section GLB
does not carry the layer stack.

## Tool presets and workspace options

To hand off a brush, custom Boolean cutter or other mesh operation, choose
**Tool presets**, enter a name and optional notes, and choose **Add current
settings**. Save the terrain. Anyone opening it can select **Load** to
adjust a copy, then preview and apply it. The palette includes captured
mesh and image data. Loading a preset leaves existing operations alone.
Use **Update** to overwrite a preset and **Up** or **Down** to order
frequent tools. Undo and redo include palette edits.
To reuse a brush alpha, height image or cutter on another compatible
tool, select the preset and choose **Use image or mesh only**. The active
tool keeps its other settings.

**Workspace** controls the current editor session. You can show the other
palettes, shorten tab names, hide optional tools and snap placement clicks
to an absolute grid in terrain units. Set **Grid step** to zero to disable
snapping. Escape and workspace exit accept artist tool previews by default.
Clear **Esc accepts** or **Exit accepts** to discard them instead.
Automation trials and agent proposals require explicit acceptance.
Clear **Hide extras** to show experimental tools. **Relaunch last tool**
returns to the last committed operation or brush on the current revision.

## Tool reference

The [Unreal 5.9 comparison](mesh_terrain_audit/README.md) maps each
reference palette to its controls and lists implementation differences.

Coordinates are local to the terrain. Rotation fields use degrees. Mesh
and raster inputs are snapshots. To pick up changes to a source, update
the operation with a fresh snapshot.

Choose **Edit mesh snapshot** to select a vertex or face by number and
edit its attributes. **New triangle snapshot** starts a mesh from scratch.
Duplicate vertices and add faces to extend it. The viewport marks the
selection. The snapshot stores input normals. The evaluated surface
recomputes shading normals from the geometry and normal groups.

For an image, choose **Edit pixels** or start with **New raster**, set
the dimensions and choose **Create blank raster**. Pixel coordinates and
sample numbers start at 1 in the upper left. Samples run across each row.
**Value** edits scalar height. **Pixel RGBA** accepts four numbers in
red, green, blue, alpha order. Grayscale inputs start with RGB equal to
height and alpha one. Editing RGBA stores colors independently of height.
Use **Height source** on Texture to choose the displacement component.
For example, choose green for elevation and write red and blue into
separate **Weight outputs**. **Alpha coverage** multiplies displacement
and output influence by alpha. Leave it off when copying raw alpha.
Lua accepts `raster={width=1,height=1,values={.5},colors={{1,0,.25,1}}}`.
Read `detail.colors` with `detail="raster"` and change a pixel with
`inputEdits={{kind="sample",index=1,color={1,.5,0,1}}}`.
Preview the changes, then use **Update** to revise the loaded operation
or **Apply** to add another. Editing a snapshot leaves the original asset
and other operations using it unchanged.

Use **Save JSON** beside a mesh or raster to export its full-precision input.
Use **Load JSON** to bring an edited snapshot back into the current tool, then
choose **Update** or **Apply**. These files contain just the input. Tool
settings, layer history and Stage links stay in the terrain document.

The JSON object matches the `source` or `raster` field of a terrain script.
Mesh indices start at zero. Optional fields include `normals`, `normalGroups`,
`uvs`, `colors`, `weights`, `sections` and `pivot`. For example, this triangle
can be loaded in **Convert Mesh**.

```json
{"positions":[[0,0,0],[0,0,2],[2,0,0]],"indices":[0,1,2]}
```

Raster values run left to right by row and can include signed heights.

```json
{"width":2,"height":2,"values":[-0.125,0.25,0.5,1]}
```

### Create, edit and inspect

| Tool | Usage |
| --- | --- |
| Rectangle | Add a flat XZ grid. Set the total segments along each axis or enable **Quads per section** to set the resolution of each tile. Use **Snap boundary** to line up a neighboring edge. |
| Draw Spline | Draw a path without modifying the terrain. Click to add points, use **tangent** to drag handles, or **freehand** for continuous drawing. Enable **Fit to surface** for terrain-following paths. Give the path a unique label to use it in Spline, Spline Remesh or Water. |
| Import Heightmap | Set XZ extents and Y amplitude. The first row maps to the negative Z edge. Choose PNG, JPEG, BMP, WebP, SVG, KTX or unsigned little-endian R16. For R16, set pixel dimensions before loading. Set segments to zero to use the image resolution. |
| Convert Mesh | Add the source triangles. Source sections retain their IDs where possible. Choose a partition to divide the mesh spatially. |
| Expand | Extend along Translation, mirror the mesh or extrude along local outward directions. Use **localSpan** and pick a boundary between two corners. **Even extrusion** keeps perpendicular spacing at bends. |
| Split | Drag to assign triangles to a new section, or supply a destination section ID. Use zero radius for a plane split. |
| Merge | Combine all sections or select a pair. Use weld mode to join nearby boundary vertices. |
| Stitch | Weld boundaries within a tolerance, fill a hole or bridge borders. In **weldSpan** mode, click near the first edge and Shift-click near the second. Both borders can have different vertex counts. |
| Resection | Divide the terrain spatially. Enable **Weld edges** to join coincident borders first. Inspect the result in **Sections** view. |
| Edit Pivot, Bake Transform | Choose a bounds preset or enter a custom location. Apply scale, rotation and translation around this pivot. Optionally omit rotation or the uniform part of scale and recenter the pivot. |
| Edit Attributes | Smooth hard shading at coincident split vertices while keeping UVs, colors and weights separate. Choose **all** to smooth across sections or **section** and enter a section ID to affect only that section's vertices. Indices shared with another section keep their existing shading in section mode. |
| Duplicate, Pattern | Repeat a transform, or choose Count, Step or Packed spacing for a line, grid or circle. For placement at Center, clear Translation. Count uses Iterations for copies or columns. See [Pattern](mesh_terrain_audit/shapes.md#pattern). |
| Shapes | Add a box, sphere, cylinder, capsule, cone, torus, rectangle, disc, arrow or stairs. Size specifies full dimensions. Explicit radii, lengths and step sizes override automatic sizing. See [primitive controls](mesh_terrain_audit/shapes.md#primitives). |

For a rectangle, heightmap, converted mesh or resection, choose the number
of sections along each axis or set a maximum triangle count per section.
See the [Create and Edit checklist](mesh_terrain_audit/create_edit.md) for
the corresponding MCP settings and differences from Unreal Engine.

### Modifiers

| Tool | Usage |
| --- | --- |
| Mesh | Project onto a source mesh along a fixed axis, along vertex normals or toward the nearest point. Limit reach and choose how to blend heights. |
| Texture | Displace using a sampled height raster. Target sets the neutral level. Choose add, min, max or replace. Enter an earlier image label in **Coverage image** for a separate mask. Raise iterations to refine edges before displacement. |
| Spline | Supply points in order or reference a Draw Spline operation by label (`pathLabel`). Height follows the Y coordinates and radius sets the corridor width on either side. Closed paths fill their interior unless **Outline only** is enabled. Use a positive target to carve a channel or lake bed below the path. |
| Water | Choose **river** for a flowing path, **lake** for a closed shoreline or **ocean** for a flat rectangle. Pick a Material Studio graph for the separate surface. See [Water and surface queries](mesh_terrain_audit/water.md) for knot editing, flow encoding, foliage exclusion and tracing. |
| Brush | Apply displacement in a sphere or project a mesh. Enter a group name in **Sculpt source layer** to project its sculpt and paint edits. Hide that group to use it only as a source. |
| Noise | Choose fractal, ridged, billow or sine noise. Adjust strength, seed, octaves, frequency on each axis, lacunarity, persistence, smoothing and gamma. |
| Patch | Pull the ground toward the center height, place multiple **instances** with the same settings, or use **weight** to paint a profile without changing the surface. |
| Lattice | Start with five cage points per axis. Use **Edit cage** to enter linear or cubic offsets. The X coordinate varies fastest, then Y, then Z. Changing resolution resamples offsets. Reducing resolution can lose detail. |
| Boolean | **Trim** leaves an open boundary. **Subtract** builds the exposed interior of a cavity. **Add** joins geometry. Choose a box, cylinder, sphere or capsule, or supply a closed mesh with consistent winding. This operation requires an unmasked layer. Use **Solid preview** to inspect the cutter while editing or muting its operation. |
| Remesh, Spline Remesh | **Target edge** (`frequency` in Lua) controls edge length. Tessellate splits long edges, with zero splitting every affected edge. Smooth also relaxes interior vertices. Remesh requires a positive target and can collapse short edges. Simplify collapses short edges only. Remesh uses a 3D radius or oriented box. Spline Remesh follows an XZ path from local points or `pathLabel`. Limit reach above and below a path to avoid affecting both the roof and floor. |

Use a named mask to limit a displacement or refinement. Mesh, Texture, Spline, Brush,
Noise and Patch can write a named weight channel in place of displacement. Enable
**Move and paint** to do both. Spline carving always moves the bed and can
paint the submerged area. Use **Weight outputs → Add output** for additional
channels in the same pass. Boolean writes those channels to its cap faces.
For example, stamp a path into `road`, then use `road` to concentrate
refinement along the route.

For a Boolean near stacked surfaces, enable **World bounds**. All-zero
**Operator padding** searches the full height column. Enter a positive
value on any axis to restrict the search to the expanded box. Increase Y
to include more surface above or below the cutter. Use **Embedding → inside**
for a fully buried cavity when the box excludes the ground.

See the [modifier settings audit](mesh_terrain_audit/modifiers.md) for output
options, tests and differences from the Unreal tools.

### Sculpt and paint

The radius is in terrain units. Falloff specifies what fraction of that
radius fades to zero. A falloff of 0 gives a hard edge. A falloff of 1
starts the fade at the center. Use **Connected only** to avoid editing a second
surface behind the one under the brush.

Choose **Spacing** for distance-based stamps, **Airbrush** for timed
stamps or **Dots** for one stamp per frame. **Relative size** sets the
radius as a fraction of the longest terrain dimension. A zero value
uses the radius in terrain units. **Filter** limits stamps to a section
or a connected component. **Lock borders** protects open mesh edges.

For height tools, **T** places the reference at the cursor. **Shift+T**
also aligns the plane to the surface normal. **Ctrl+Shift+T** aligns it
to the view. Enable **Show guide** to see and manipulate the reference.
See the [Sculpt settings checklist](mesh_terrain_audit/sculpt.md) for the
complete control mapping and the remaining differences from UE.

| Tools | Effect |
| --- | --- |
| Offset, Move, Smooth, Pinch, Flatten, Erase Layer | Displace along an axis, translate, relax neighbors, tighten a ridge, project to a plane or restore the layer input. |
| Height Sculpt, Height Smooth, Height Flatten | Work along the plane normal or radially from a sphere center. Height Flatten uses Target as a height or radius. From stroke uses the first hit instead. |
| Slope Erode | Move material on slopes above a threshold in degrees. Bias ranges from deposition at −1 to removal at 1. |
| Inflate, Pull, Pull Sharp, Twist, Scale | Push along vertex normals, drag with a soft or sharp center, rotate or resize the affected region. |
| Smooth Fill, Plane, Sculpt View, Sculpt Max | Smooth depressions, offset a flattening plane, displace along a view direction or limit displacement from the layer input. |
| Attribute Paint, Smooth Paint, Erase Paint | Paint a named scalar channel, soften its transitions or restore the layer input. |
| Vertex Paint | Paint vertex colors. The paint preview displays RGB with full opacity. |
| Attribute Editor | Add, fill, rename, copy, delete, invert, normalize or pack weights. These edits apply across the mesh. |

For **Attribute Paint** and **Vertex Paint**, switch modes to smooth, paint
a single triangle, flood a connected island or fill a section or the whole
mesh. Lasso uses a polygon of three or more points. Click to define the
outline, then choose **Apply**. The projection can hit multiple sheets.
Colors and weights on shared vertices also affect neighboring faces.

**Vertex Paint** starts with a red brush at full strength on the connected
surface. Ctrl uses white erase by default. Both respond to pen pressure.
Shift smooths at 0.25 strength. Enable **Symmetry** to mirror a brush stamp
through the center of the mesh bounds. **Auto** checks for matching vertex
positions along X, Z and Y in order. Choose a specific axis for asymmetric
terrain. In **section** mode, **Group layer** accepts a captured group name.
Leave it empty to paint the active section.

Switching into or out of **Lasso** clears the point list so polygon corners
cannot turn into brush stamps or vice versa. Other paint mode changes keep
the list, even when the current mode ignores it. With `terrain.set_tool` or
a `terrain.patch` update, supply `points` alongside `mode` to set a new list.
A saved operation needs at least three points when switching into Lasso.

To derive a weight from the evaluated terrain, use **Attribute Editor**
with the **height** or **slope** action. Target marks the start and
Strength sets the signed transition width. For example, a slope target of
15 and strength of 25 produces zero on slopes up to 15° and full weight
at 40° and above. Set strength to zero for a hard threshold.

In **Weight channels**, select a name to check the range and number of
vertices with positive weights. **View** displays the mask. **Paint**
selects it for painting and **Mask** assigns it to the active tool.
**Mask layer** and **Mask species** change the selected layer or species
directly. Choose a channel produced before the layer that uses it.

For texture-based blending, enter the desired names in **Weight textures**
in the build profile. See [Sample terrain weights](material_studio.md#sample-terrain-weights)
for graph setup and UV limits. The **RGBA weights** field independently
copies up to four weights into vertex color for rendering. Leave it blank
to preserve the vertex tint.

To drive a material from `grass`, add a final layer, choose **Attribute
Editor**, enter `grass` in **Channel**, choose **pack** and enter `r` in
**Components**. Apply the operation. The material can now read the weight
from the red vertex color component. Use a separate pack operation for
each channel and keep them after paint operations in the stack.

## Foliage

Use **Add species** to pick a project mesh. Set **Density** to zero for
manual planting only. Paint and Fill initialize a zero density to one.
Choose a foliage tool and work on the selected species.

| Tool | Action |
| --- | --- |
| Scatter | Adjust distribution, filters and transforms. The preview regenerates from those settings. |
| Paint | Drag to paint density on the active layer. Hold Ctrl or Command to reduce it. Without an existing channel, the first stroke creates one and limits coverage to the painted region. |
| Fill | Click the surface to fill the species channel across the mesh and clear scatter exclusions. Other users of that channel receive the same edit. |
| Single | Click to pin a plant to a triangle. Explicit plants bypass scatter filters. |
| Select, Lasso | Click near one plant, or sweep the brush over many. Ctrl or Command toggles a single plant or subtracts from a lasso. |
| Move | Select plants, switch to Move and click a new center. Each plant snaps to the nearest surface. |
| Erase | Click to erase the selection or drag with no selection to thin the brush area. Erase density sets the fraction of species density to retain. Set it to zero to clear the brush area. |
| Reapply | Restore distribution or check individual filters and transforms. Enable Adjust density to multiply the count at stroke start by Density factor. A factor of 0.5 halves the count. Explicit selections bypass the density adjustment. |
| Deselect | Clear the current selection. |

Single and Move anchor each plant to the corners of a triangle. A sculpt
keeps it attached. A topology edit that replaces those corners can hide
the pin. Click **Select invalid** to find detached or floating plants of
the active species. **Snap selected** or **End** in the viewport reattaches
them to the nearest triangle and clears individual offsets. Detached pins
use the last saved anchor. Rotation and scale overrides survive the repair.

Use **Previous** and **Next** under the species settings to check pins
and exclusions. Enter a local **Pin target** and choose **Move** to snap
a pin to the nearest surface. **Remove pin** deletes a manual placement
or restores the procedural rule for a moved or excluded plant.

The scatter samples triangle area, so a vertical wall and a horizontal
surface of the same area receive the same expected number of candidates
before filtering. Each species has its own controls.

| Setting | Meaning |
| --- | --- |
| Mesh, Material | Choose a project mesh or a built-in primitive. A Material Studio surface is optional. |
| Density | Candidates per square unit. For example, density 0.25 on a flat 20 by 20 surface gives about 100 candidates. |
| Channel | Interpolated vertex weight acts as a probability. A missing named channel suppresses scatter. An empty channel allows the whole surface. |
| Spacing | Minimum 3D distance between plants of this species, including across section boundaries. |
| Min / max slope | Degrees from up. The default is 0 to 90. To grow plants on the underside of a bridge, try 100 to 180. |
| Min / max height | Elevation bounds before offset. Two zeros disable the filter. |
| Min / max scale | Uniform scale bounds. The default is 1. |
| Offset, Align normal, Random yaw | Move along the face normal, tilt local up to match the surface and vary the heading. |
| Seed | Reproduces the layout for the same mesh asset and triangle order. Retriangulation can move placements. |

One document accepts up to 128 species, one million candidates and
100,000 placements. Reduce density if the candidate budget is exceeded.
More spacing reduces the number of survivors.

## Build profiles

Use **Build profiles** in the terrain panel to save different output
settings on the same source. Set the material, collision, face budget,
cell size and optional RGBA weights, enter a profile name and choose
**Add**. **Load** copies a profile into the current build settings.
**Update** overwrites the selected profile. Save the terrain before
compiling or publishing. A profile has no effect until its settings are
active. Loading a different profile and publishing updates all linked Stage roots.

Use **HLOD distance** to combine distant sections into a shared, simplified
mesh in Play. **HLOD cell size** controls the area grouped together and
**HLOD edge length** controls how much detail to retain. After setting a
positive distance, use **Add HLOD level** to build up to four proxy levels.
Increase the distance and cell size at each step. Keep every switch below
**Stream distance** when streaming is enabled. **Remove last level** drops
the farthest added level. Setting the first distance to zero removes all
levels. See [Regional HLOD](mesh_terrain_audit/layers.md#regional-hlod)
for a worked example, automatic defaults and runtime limits.

### Project the surface onto other meshes

1. Create an [RVT asset](runtime_virtual_texture.md) in **Content**.
   Choose it in **Write to RVT**. Under **Build profiles**, choose up to
   three more outputs if other meshes need different projections.
2. Set **Camera → Display** to **RVT**. Choose **RVT target** to see a
   configured asset's projected base color on the draft. The preview fits
   the visible region in its own volume. It leaves the Stage and published
   targets untouched. The selection follows the asset when its slot moves
   and returns to the first available output if that asset is removed or
   you change documents. [Foliage writers](mesh_terrain_audit/foliage.md#project-foliage-into-a-runtime-virtual-texture)
   can share a terrain target or supply a separate projection. A writer graph supplies the
   surface attributes. Without RVT output pins the preview uses the
   mesh's vertex colors.
3. **Publish** adds a writer to each terrain section. The first publication
   creates a fitted Stage volume for each target that needs one. Other
   meshes can share that volume. Publishing again preserves its bounds.
   Use the Stage hierarchy's **Fit** action after moving the ground.
4. Use an **RVT Sample** graph on a rock or another Stage object. Add a
   **TerrainVT** component, enable **Receiver**, and assign the primary
   asset you want to read. Check the contact in Stage and Play.

Clearing **Write to RVT** clears all targets in the current profile.
Publishing removes the generated writer bindings and keeps shared volumes.
Retargeted components and receivers are artist-owned. The projection stores
one surface per XZ location. Give overlapping cave floors separate volumes
or use [streamed textures](streaming_virtual_textures.md) directly on the
cave mesh.

In an attached Terrain workspace you can configure the same outputs
through MCP. This example replaces the current targets with two existing
assets. Substitute your own Content paths.

```lua
local t = kaiju.terrain
local r = kaiju.rvt.open{path="Content/Meadow.rvt"}
local rock = kaiju.rvt.open{path="Content/Rock.rvt"}
local d = t.current()
d = t.patch{revision=d.revision, edits={{
    op="settings", runtimeVirtualTexture=r.id, additionalVirtualTextures={rock.id}
}}}
return t.apply{revision=d.revision}
```

In a separate call, use `kaiju.terrain.set_view{mode="RVT",rvtTarget=2}`
to inspect Rock. This also works on an existing draft without editing it.
Read `kaiju.terrain.view()` for `rvtTargets`. Slots 1–4 are the terrain
outputs, including empty slots. Additional foliage targets start at 5.
The one-based `rvtTarget` is 0 when no target is configured.
Choose only populated slots. In RVT mode,
`runtimeVirtualTexture` identifies the previewed asset and `rvt` reports
page residency and pending work. Check `ready` and `rvt.resident`
before capturing. Publishing and saving the Stage are separate actions.

### Section and surface options

- **Cell size** groups triangles into terrain-local XZ cells by centroid.
  The compiler preserves the geometry of triangles crossing cell edges.
  Zero keeps the authored spatial grouping.
- **Face budget** subdivides large output sections after grid grouping.
  Set both values to zero to retain the authored sections.
- **RGBA weights** writes up to four named weight channels into compiled
  vertex colors. For example, `grass,,rock` writes red and blue, preserving
  green and alpha. The source retains its painted colors and original
  weights. Inspect the result with a material that reads vertex colors.
- **Weight textures** bakes up to 24 named weights into linear section
  textures. Leave **RGBA weights** empty to retain the original vertex tint.
  **Weight texel size** sets a target in terrain units per texel. Zero uses
  one unit. The bake can remap UV0 to fit a section or separate overlapping
  surfaces. See [weight sampling](material_studio.md#sample-terrain-weights)
  before combining the graph with other UV0 lookups.
- **Physics surfaces** uses up to four names from **Weight textures** or
  **RGBA weights** when collision is enabled. For example, with texture
  channels `soil,gravel,grass,moss,snow,wetness` set physics surfaces to
  `snow:43:0.8:0.2:0.5,wetness:81:0.1:0`. Each rule specifies the name,
  surface ID, friction, restitution and optional minimum weight. The strongest
  eligible triangle average wins, with ties going to the first rule.
  Unpainted triangles use the rigidbody defaults and surface ID zero.
  Leave **RGBA weights** blank to retain tint. The publisher creates a separate
  collision mesh per section when any rule needs a texture-only channel.
  Physics reads vertex weights before atlas filtering.

Try the [Foothills example](../examples/automation/mesh_terrain.lua) with
the asset ID of a saved `terrain-weights` preset in the `weights` parameter.
The graph uses four weights in `atlas0` and two in `atlas1`. The final
channel adjusts reflectance and roughness at the river. In Shaded, allow
the section bake to finish after a stroke. The temporary editable mesh
uses the unbound graph until the replacement sections are ready.

## Authoring and runtime

Keep the editable `.terrain` asset and its folder's `.kaiju.json` manifest
with the project. Runtime builds use the compiled assets. Each source can contain up to
4 million vertices, 8 million triangles and 128 weight channels, subject
to the 512 MiB source file limit. Repeated uses of a brush image or source
mesh share the original snapshot in the file. The root, sections and foliage together
must fit within the Stage limit of 100,000 total entities.

Select a surface material authored in [Material Studio](material_studio.md)
or use the default opaque material. Vertex colors are part of each compiled
mesh. Named weight channels remain in the authoring document. Terrain and
foliage can share masks without creating extra materials.

To build the meshes without changing the Stage, save the source and
choose **Compile sections** below **Material**. **Publish to Stage** also
builds the sections, so you can publish directly when ready.

Compiled section assets live in `Content/MeshTerrain`. Identical section
data can reuse a compiled asset. Treat `Weights-<digest>.ktx` and `Section-<digest>.glb` files as
immutable. Enable **Collision** to add static mesh physics bodies to the
sections. The importer enables
[virtualized geometry](../engine/virtualized_geometry.md) on those assets.
In Stage, select **Virtualized Geometry → Clusters** and **Show statistics**
to inspect detail selection. The editing viewport uses dynamic geometry
so it can display strokes before compiling.
Choose **Clusters** in **Terrain** for a diagnostic preview of the
virtualized geometry cook. Picking always uses the editable surface.

![Colored virtualized geometry clusters on the same terrain](../img/mesh-terrain-clusters.png)

Publishing finds linked Stage roots by terrain document ID.
Each root's placement, section transforms
and your own added children survive updates. Foliage children are
individually editable in Stage, but publishing reapplies their transforms.
Use **Foliage → Move** to keep an adjustment in the terrain source.
Unlock the root and generated children before publishing and keep the
generated children parented directly to the root.

Use **Save as** with a new name to create a separately editable source. Run
**File → Validate authoring** or `kaiju validate --project DIR` after
saving. Validation replays the saved terrain sources, reports duplicate
IDs and checks surface materials and foliage references, including hidden
species. It checks compiled entities as part of Stage validation.

## Automation

Run the [Foothills script](../examples/automation/mesh_terrain.lua) to
preview a private draft. It creates a ridge, paints a meadow and reports
the evaluated mesh. Pass `tree` as a project mesh ID to add foliage.
For a quick placement check, use a built-in mesh ID such as `sphere`.
The other supported primitives are `texturable_cube`, `plane`, `cylinder`,
`capsule`, `cone` and `arrow`.
In a blank Terrain workspace, run either example with `--attach`
and `step="preview"` to review the result before choosing **Accept**.

```sh
kaiju run docs/examples/automation/mesh_terrain.lua --project DIR
kaiju run docs/examples/automation/mesh_terrain_cave.lua --attach --params '{"step":"preview"}'
kaiju help terrain
```

`kaiju.terrain.tools()` lists operation IDs. Start a private draft with
`create` or `open`. In an attached editor, `current` starts from the active
workspace. Pass the latest revision to each `patch`. Layer indices are
one-based, with each parent followed by its descendants. Inspect the
result with `inspect`, then [propose a preview for review](../engine/automation_mcp.md#review-mesh-terrain-with-an-artist)
or use `apply` for an undoable update to the original workspace.
The example also demonstrates separate `save`, `compile` and
`place` requests with `--allow-save`. Placement changes the Stage. Save the
Stage to keep those changes.

### Blend ground color onto nearby rocks

The [Mossbank example](../examples/automation/mesh_terrain_vt.lua) creates
an editable terrain, five rocks, a directional light and a camera in a
new empty project. In linked mode, publication creates a shared
[runtime virtual texture](runtime_virtual_texture.md) volume. All five
rocks reference the same Content asset. The script fits the volume
to the ground hierarchy with two units of padding. The **TerrainVT**
component's **Enabled** field switches participation in Stage and Play.
Move a writer or a receiver in Stage to check the projection. A terrain
section assigned a receiver keeps its receiver graph when republished.

Run this PowerShell example from the repository root with a current
editor build. It creates a fresh temporary project. Each step saves
to the project. Run **place** once on an empty Stage.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$project = Join-Path $env:TEMP ("Mossbank-" + [guid]::NewGuid())
& $kaiju "-newproject=$project" -projectname=Mossbank
& $kaiju validate --project $project
if ($LASTEXITCODE -ne 0) { throw "Mossbank setup failed" }
$sample = "docs/examples/automation/mesh_terrain_vt.lua"
foreach ($step in @("rvt","meadow","rock","save","rockSave","compile","rockCompile","place","light")) {
    $params = @{step=$step; linked=$true} | ConvertTo-Json -Compress
    & $kaiju run $sample --project $project --allow-save --params $params
    if ($LASTEXITCODE -ne 0) { throw "Mossbank failed at $step" }
}
& $kaiju validate --project $project
& $kaiju render --project $project --target production --camera "Contact camera" --width 1280 --height 720 --out Mossbank.png
```

In Stage, Play or a production capture, inspect the green band where each
boulder meets the slope. To compare against bare stone, repeat the run
command with `step` set to `off`, then restart Play or render again.
Run the `on` step to restore the saved receivers. The
[Play checkpoint](../examples/automation/mesh_terrain_vt_play.lua)
uses the same camera and a fixed frame count.

```powershell
& $kaiju test docs/examples/automation/mesh_terrain_vt_play.lua --project $project --launch --out Mossbank-play.png
```

The receiver reserves texture slots 0 and 1 for the page table and atlas.
Standalone Material Studio preview uses the rock color until the Stage
supplies those textures. The projection records the top surface's
attributes and elevation, so stacked cave floors need independent shading
from their mesh attributes.

To exercise the legacy [Mesh Terrain Receiver graph](material_studio.md#blend-a-rock-into-terrain)
in a separate project, omit `linked` and skip the `rvt`, `rockSave`
and `rockCompile` steps. Keep world-space bounds and volume names
consistent across the writer and receiver components in this mode.

![Mossbank production render with grass color projected over the lower part of five boulders](../img/mesh-terrain-vt.png)

### Capture the terrain viewport

In an attached editor, capture the visible Mesh Terrain preview without the
side panels. This includes a temporary tool preview and the current display
mode. Check `ready` after opening a surface, finishing a brush stroke or
switching to Clusters. Capture uses the viewport dimensions. The optional
`settle` setting waits 0–300 frames and defaults to 3.

```sh
kaiju inspect capture.targets --params '{"target":"terrain"}' --attach
kaiju render --target terrain --out terrain.png --attach
```

For an unsigned little-endian R16 heightmap, give the exact sample counts.
Use a project-relative image under `Imports/` or `Content/`. Omit raw
dimensions for all other image formats. Kaiju uses the linear red channel
for baked KTX data and grayscale for ordinary color images. Use
`texture=assetID` in place of `image` for a project texture, including
textures imported from a GLB. The operation retains a copy of the samples.

```lua
local t = kaiju.terrain
local draft = t.create{name="Relief", empty=true}
local relief = t.patch{revision=draft.revision, edits={{
    op="tool", tool="heightmap", image="Imports/hill.r16",
    r16Width=257, r16Height=257, size={128,12,128}
}}}
return {mesh=relief, corner=t.sample{vertex=1}}
```

`terrain.list()` returns saved source paths. Use `terrain.inspect{path=path}`
for layer settings and section counts. To edit individual plants, select
candidate IDs with `terrain.select_foliage{index=1,center={0,0,0},radius=2}`.
Use `lasso=true` for all candidates under the brush. Pass those IDs in
`edit={action="move",candidates=ids,center={4,0,1}}` on a patch with
`op="editFoliage",index=1`. To clear specific overrides, read
`terrain.inspect{detail="pins",index=1}.detail.pins` and pass the chosen
candidate IDs in `edit={action="reset",candidates=ids}`. Reset removes
manual pins and restores procedural placement for moved or excluded plants.
Pins with `attached=false` no longer match a triangle in the current mesh.

## Procedural edits

[Query terrain points, write vertex positions and weights, or spawn patches
and mesh projections](mesh_terrain_audit/pcg.md) from editor Lua. Each
generator replaces its own operations within a layer. Use a later subpriority
for a generator that needs to read earlier results.

## Visual examples

[Build and compare Lantern Pass and Cinder Fold](mesh_terrain_comparison.md)
from an overlook, at ground level and during a short camera move.

## Scope

The reference workflow comes from Epic's
[Introduction to Mesh Terrain](https://dev.epicgames.com/community/learning/knowledge-base/nK7J/unreal-engine-introduction-to-mesh-terrain)
and [Crafting Mesh Terrain](https://dev.epicgames.com/documentation/unreal-engine/crafting-mesh-terrain-in-unreal-engine).
Kaiju uses its own project format, layer tree, Stage entities and renderer.
Most edits replay the full terrain stack. Brush strokes on the final
opaque layer can update incrementally. The editor does not stream an
open world in authoring mode. Water creates separate river, lake and ocean
surfaces. River and lake operations also carve the bed and write a mask.
Kaiju does not import Unreal World Partition, Blueprint, PCG or runtime
virtual texture assets.
