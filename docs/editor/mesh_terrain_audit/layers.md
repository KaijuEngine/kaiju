# Mesh Terrain layers and publishing audit

Compared with the local Unreal Engine 5.9 Mesh Partition editor. The reference
controls are in `MeshPartitionEditorUI/Private/UI` and
`MeshPartitionEditorUIModule.cpp`. Priority, visibility and output settings
come from `MeshPartitionModifierComponent.h`, `MeshPartitionModifierDescriptors.h`
and `MeshPartitionDefinition.h`. Kaiju rebuilds a single indexed surface in
layer order, then partitions the result.

See [Build and mode properties](build_settings.md) for the property-by-property
comparison of definition, transformer, collision and editor settings.

## Controls and differences

| Area | Kaiju workspace and Lua | Limits |
| --- | --- | --- |
| Active layer and priority | Select a layer, add, rename, duplicate, delete, reorder, nest, unnest, group, merge and ungroup. **Move** sends an operation to a destination layer and final rank. Use `op="operation", action="move", index=1, destination=3, rank=2`. Omit rank or use zero to append. | Explicit order replaces numeric sub-priorities. Merge retains both children. Operations belong to the terrain source and have no separate Stage actor. |
| Replay | Visibility, inherited locks, masks, inverted masks, opacity, normal, raise and lower blends. Load, preview, update, replace, duplicate, toggle and remove operations. Undo and redo restore the applied source. | Topology changes require unmasked, full-strength layers. The global replay has no per-axis partition growth flags. |
| Build To | **Build to layer** includes its descendants. **Build to operation** stops at the selected row. **Preview without operation** temporarily disables one row and runs later rows. **Bounds** shows the affected triangles. **Full stack** restores the accepted view. | These previews cannot be accepted, saved, compiled or published. If a later row supplies a required foliage mask, the preview reports missing scatter. |
| Cost and filtering | **Profile stack** lists operation times and affected section counts. **Stage bounds** filters against the selected objects, accounting for the published root transform. Load a result to edit it. | Bounds enclose changed indexed triangles before and after the operation. Reindexing may broaden them. A profile measures CPU replay before parent blending. It can be expensive on long stacks. |
| Virtualized sections | **Faces per section** limits output triangles after replay. Zero preserves authored sections. **Simplify preview** applies target edge length and minimum vertex count to Clusters only. Picking still uses the full surface. Clusters reports total, shortest and longest section build times. | Timing covers section conversion, optional simplification and virtualized geometry construction. Global operations have no independent per-section timings. Simplification protects section borders and can stop before reaching the target. |
| Compile and publish | Save the source, compile immutable mesh assets, then publish individually editable sections and foliage under the terrain root. Collision uses section triangles. Save Stage separately. Build profiles store material, collision, grid size, triangle limit and channel packing. | Kaiju uses its own virtualized geometry and Stage hierarchy. Unreal World Partition streaming, automatic per-platform variant selection, transformer pipelines, per-channel physical materials and forced rebuild of identical assets remain outside this implementation. |

## Automation and verification

`terrain.inspect{detail="build",layer=2,index=1}` returns a page of the
intermediate mesh and `detail.build` measurements. Omit the operation index
to include the whole layer. Use `detail="without"` to measure full replay
with one operation muted. Use `detail="profile"` with optional terrain-local
`min` and `max` XYZ vectors to find intersecting rows. All three support
`offset` and `limit`.

In the editor, use `terrain.tool_action` with the current inspector revision
and `buildLayer`, `buildOperation`, `muteOperation`, `buildBounds` or
`discard`. Read the displayed mesh with `terrain.trial`. Use `profileStack`
or `profileSelection` to populate `terrain.inspector().stackProfile`.
`terrain.set_view` accepts `previewSimplify`, `previewEdgeLength` and
`previewMinVertices`. Inspect `terrain.view().sectionTimes` after the
Clusters build completes.

The focused tests exercise nested prefixes, move and undo, profile filtering,
transformed Stage bounds, read-only preview guards, editor and MCP handoff,
source reopening, Clusters reduction and published collision. Run from `src`.

```sh
go test -tags=debug,editor,filedrop,rawsrc -count=1 -run 'TestTerrain(Build|Compact|Controls|AutomationView|Clusters|Schema|Compile|Layer|Stack)' ./editor/mesh_terrain ./editor/editor_workspace/mesh_terrain_workspace ./editor/mesh_terrain/publish ./editor/automation
```
