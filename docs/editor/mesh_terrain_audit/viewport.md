# Viewport, selection and Mesh Inspector

Reviewed UE 5.9 Mesh Terrain mode actions and manager actions, selection interaction, the registered modeling tools and Mesh Inspector properties. Kaiju uses a single Y-up terrain document and a private preview camera.

## Workspace checklist

| Area | Kaiju controls and behavior |
| --- | --- |
| Camera | Orbit, pan, fly, zoom, target, eye, yaw, pitch and frame. F fits the mesh. C centers the orbit at the surface under the pointer. |
| Tool lifecycle | Enter accepts a valid preview. Escape and workspace exit default to accepting artist previews. Both preferences can be disabled. Active drags cancel on Escape. An automation trial requires explicit application. Proposal review and Build To remain separate actions. |
| Relaunch last tool | In Workspace, select **Relaunch last tool**. A committed operation reopens its saved settings on the original layer. A stroke restores the active brush, including settings temporarily overridden by Shift or Ctrl. A new document revision invalidates the target. |
| Palette visibility | Pattern, Duplicate, Arrow, Stairs, Lattice and Patch are hidden by default. Clear **Hide extras** to display them. Previously authored operations remain editable while hidden. |
| Surface | Shaded, Paint, Mask with channel, Wireframe, Sections, Clusters, Diffuse, Grey, Soft and Normals. Picking always uses the editable mesh. |
| Element selection | Mesh Inspector and Transform support object, face, vertex, edge, group, corner and border. Click replaces, Shift adds, Ctrl toggles, path drag paints the selection and U toggles the selection lock. |
| Selection actions | All, clear, invert, connected, invert connected, expand and contract by one ring. Delete opens a preview. Clean retriangulates a single open patch. Disconnect splits the shared boundary. Offset displaces along normals. Extrude adds a skirt. Inset and outset use a fraction of the distance to the pivot. |
| Gizmo | Enable move, rotate or scale. Drag a colored axis and release for a preview. Snap uses terrain units, degrees or scale increments. Selected transforms support object or averaged surface frames, numeric delta, Euler rotation, scale and a custom pivot. Move handles also edit spline points, supported source pivots, tool centers and height references. |
| Inspector overlays | Wireframe, boundary edges, bowtie vertices, polygon borders, UV seams and bowties, missing UVs, normal and tangent seams, normal and tangent vectors with separate lengths, hidden edges and seams. Vertex, triangle, group and edge IDs are drawn in the capture. |
| Inspector materials | In Shaded view choose original, flat shaded, grey, transparent, tangent normal, vertex color, group color, checkerboard or a project material override. Options include flat shading, checker density, opacity, RGB tint and two-sided display. |
| Inspector UV set | Choose Active UV0 or a saved UV set from the Attribute Editor. Materials, UV seam and bowtie detection, missing UVs, tangents, vertex readouts and surface samples use the selected coordinates. This preview keeps the authored UVs intact. |

## Automation and indexing

Read `terrain.inspector().lastTool` to identify the last committed tool in this revision. Use `terrain.tool_action{revision=terrain.inspector().revision,action="relaunch"}` to restore it without creating a new history entry. Finish the current preview or stroke first. An `automationTrial` requires explicit acceptance even when Escape or mode exit normally accepts a preview.

Read `terrain.view().uvSets` for complete named sets. With Mesh Inspector active, run `terrain.set_view{diagnostics={uvSet="Rock"}}` to preview the pair `UV.Rock.U` and `UV.Rock.V`. The next `terrain.view().diagnostics.uvSet` reports the selection. `terrain.pick` returns the selected `uv`, the original `activeUV` and the name in `uvSet`. Use an empty name for active UV0. Missing or incomplete sets are rejected. Removing the selected pair returns the preview to active UV0.

Use `terrain.view()`, `terrain.set_view` and `terrain.pick` in a live workspace. An element ID starts at one. Edge IDs follow first use in triangle order. Group IDs are section IDs plus one. Border IDs use the first edge in a boundary run. A pick returns `elementID` in the current selection mode. A zero means no matching corner or border. The older pick fields `face` and `indices` remain zero-based.

Run each block in a separate attached call so each editor command completes before the next read.

```lua
local t = kaiju.terrain
t.set_tool{revision=t.inspector().revision, tool="inspect"}
```

```lua
kaiju.terrain.set_view{
    mode="Shaded",
    diagnostics={material="checkerboard", uvSeams=true, indices="triangle"},
    selection={mode="face", ids={1}, drag="path", frame="geometry"}
}
```

```lua
local t = kaiju.terrain
local edit = t.view().selection.edit
edit.action, edit.amount = "extrude", .25
t.set_tool{revision=t.inspector().revision, tool="transform", settings={selection=edit}}
```

```lua
local t = kaiju.terrain
t.tool_action{revision=t.inspector().revision, action="preview"}
```

A live selection resolves to stored vertex or face IDs for a repeatable operation. The same selection table works on a Transform operation in a headless `terrain.patch`. Use `clear={"selection"}` to restore a whole-object transform.

## Limits and tests

- Kaiju tracks an accepted layer operation or a completed stroke in one terrain. Unreal can reselect an actor or component and resume the tool across target changes. Cancelled operations in Kaiju leave the preceding committed target intact.
- A trial suspends the current element selection. Discarding restores the original IDs. Accepting clears the selection so a topology change cannot assign it to other triangles. See `TestTerrainSelectionSurvivesDiscardOnly`, `TestTerrainLifecycle*` and `TestTerrainRelaunchLastTool`.

- Kaiju maps polygon groups to terrain sections. Corners are section junctions, endpoints and sharp bends. Topology changes earlier in the stack can invalidate stored IDs or change what they reference.
- The inspector derives tangent frames from the selected UV set. The tangent diagnostic encodes the face normal in each corner's tangent frame. Only the active UV stream is published. Overlay geometry is capped at 180,000 segments per category, and IDs are thinned for readability from the first 8,192 labels.
- The lock protects element picks on the current mesh. There are no UE volume, static actor or external modeling-mode target filters. Axis handles omit the multi-axis plane widgets, surface alignment drag and full polygon modeling tools such as edge-loop insertion, bevel and arbitrary cuts. Inset and outset use radial scaling, which can overlap on concave regions.
- `TestTerrainElement*` covers each mode, connected selection, validation, axis dragging, cancellation, diagnostic geometry and material settings, operation updates, undo, redo and replay. `TestTerrainInspectorUVSets` covers the UI and MCP round trip, missing sets, UV sampling and mesh immutability. The `mesh-terrain-inspection` integration compares a saved UV set with cleared active coordinates, captures transform handles and checks that the lattice renders.

![Mesh Inspector displaying triangle IDs and a checkerboard from a saved UV set](../../img/mesh-terrain-inspection.png)
