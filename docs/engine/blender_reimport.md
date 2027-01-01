# Place a Blender model and review a reimport

Export a GLB into the project's **Imports** directory. Keep object names unique. Use glTF nodes for collections, for example empties parenting the meshes, so the exporter records the hierarchy. Keep mesh origins and local translation, rotation and scale. Export vertex colors for a painted material. Use a self-contained GLB when updating buffers or images.

## In the editor

1. Import the model in **Content**. Stage also works with existing imported models.
2. In the Stage content panel, right-click the model and choose **Place Blender hierarchy**. Kaiju creates a root at the editor focus, preserves the exported local transforms and mesh ancestors, and creates a child for each additional material part. Linked static objects use a shared mesh reference. The entire placement is one undo operation.
3. Customize the entities in Stage. Save the stage. Export the next version from Blender into Imports.
4. In **Content**, right-click the destination model and select **Review Blender reimport...**. Enter the project-relative export path, such as `Imports/Crew.glb`. Review the affected instances in the open stage, changed names, new parts and local pose changes. Choose **Reimport** to replace the Content model outside Stage undo. Cancel to leave it alone.
5. If a renamed part is missing, choose **Map missing part**. Enter the corresponding incoming key and review again. Kaiju records the new object and mesh names against the original key on success. The next review prefills the last successful source path. Save or commit the source and Content manifest together. The ordinary Reload button and automatic watching of files under Content still perform direct refreshes. To review before replacement, export to Imports.

Reimport refreshes cached geometry and the picking bounds for each open Stage instance. It keeps the model ID, surviving part keys, entity IDs, names, transforms, materials, shader overrides and components. New parts are available in Content. Reimport does not create or delete entities, reparent existing instances, or reset customized transforms to new source poses.

## Select a glTF scene

**Place Blender hierarchy** uses the file's default scene, or the first
scene if the file omits a default. For a model with several scenes, choose
**Place glTF scene** followed by its zero-based index and name in the Stage
content menu. The imported model retains all parts, so placing a different
scene keeps existing mesh references intact. Files without scenes use all
root nodes.

```lua
kaiju.assets.place_model{id="Content/Views.glb", scene=1, linked=true}
```

Stage converts matrix transforms to editable translation, rotation and
scale. It imports perspective and orthographic cameras and directional,
point and spot lights from `KHR_lights_punctual`. Imported cameras start
with **Is Main Camera** off. For an infinite perspective projection, Stage
uses a finite far plane of at least 100,000 units. Local lights use inverse
square attenuation, with automatic range when the file omits it. Shadow
casting starts disabled. Tune these settings in the component inspector.

In Go, pass `GLTFLoadOptions{Scene: &index}` to `loaders.GLTFWithOptions`.
The result includes `SceneNames` and the selected `SceneRoots`. Node
indices stay stable for skins and animations. Use `Node.InScene` when
iterating the full node table. `AllScenes: true` loads the entire library.

The loader supports sparse accessors, including a zero base and overrides
on interleaved data. Triangle strips and fans become triangle lists. Line
loops and strips become line lists. For points and lines, use the imported
Material Studio graph, which preserves the matching draw topology. These
parts do not provide triangle surfaces for navigation or texture baking.

Import reports an unsupported required extension by name. Optional
extensions can use the file's core fallback. To run both the direct loader
and editor import tests, set `KAIJU_GLTF_SAMPLES` to a checkout of
[glTF Sample Assets](https://github.com/KhronosGroup/glTF-Sample-Assets)
and run this command from `src` with `glslc` on PATH.

```powershell
go test -count=1 -timeout=60m -parallel=5 -run TestKhronos ./rendering/loaders ./editor/project/project_database/content_database
```

## Import optimized assets

Use the same import and placement tools for optimized glTF and GLB files.
Kaiju keeps the compressed geometry streams in the imported GLB and
decodes them into engine vertices when loading a mesh. Saving a decoded
`KaijuMesh` from Go writes ordinary accessors. Keep the original optimized
file for reimports.

| Export option | What Kaiju reads |
| --- | --- |
| `KHR_mesh_quantization` | Integer positions, normals, tangents, UVs and morph deltas. Keep the exported node, skin and texture transforms that restore their scale and offset. |
| `EXT_meshopt_compression`, `KHR_meshopt_compression` | Attributes, triangle lists and index sequences, including compressed animation and instance data. |
| `KHR_draco_mesh_compression` | Draco 2.2 triangle meshes, including sequential and Edgebreaker streams. |
| `KHR_texture_basisu` | Embedded or external 2D KTX2 textures with ETC1S or UASTC LDR 4×4, including Zstandard-compressed UASTC. |

The editor keeps KTX2 mip levels and exposes texture bindings in Material
Studio. On compatible devices Kaiju transcodes to BC7 or ASTC 4×4. The
fallback uses RGBA8. Supply mipmaps in the source and use dimensions
divisible by four. Each KTX2 input is limited to 256 MiB and 64 megapixels.
Meshopt and Draco each have a 512 MiB decoded geometry budget per file.

The decoders ship with the SDK. See the [Basis Universal notices](../../src/rendering/loaders/gltfcodec/basis/README.md)
and [Draco notices](../../src/rendering/loaders/gltfcodec/internal/draco/NOTICE)
when redistributing builds.

## Place GPU instances

For a model using `EXT_mesh_gpu_instancing`, drag the whole model into
Stage, choose **Place Blender hierarchy** or call `kaiju.assets.place_model`.
Each copy becomes an editable child of the source node. Copies with
multiple material parts keep those parts together. The source node's
lights, cameras and ordinary children appear once. Drag an individual
submesh to place a single copy of its geometry.

Static copies share mesh and material references so the renderer can
batch compatible draws. Moving one copy leaves the others unchanged.
Changing its material can put that copy in a different batch. As with
other placed hierarchies, reimport preserves Stage edits. Place the
updated model again to pick up a different instance count or layout.

In Go, `mesh.Node.Instances` is nil for an ordinary mesh. Otherwise use
each entry in `Instances.Transforms` relative to the node, with no extra
copy at the node origin. The SDK preserves application-specific attributes
such as `_ID` in `Instances.Attributes`. The game defines their meaning.

## Edit glTF materials and place variants

A new glTF or GLB import creates editable Material Studio graphs. Open the
generated `.material` file in Content. The **glTF** parameter group exposes
base color, metallic, roughness and emissive factors, along with the texture
and transform controls used by that material. Vertex colors multiply the
base color. Normal scale and occlusion strength remain adjustable. The
importer preserves opaque, masked and blended coverage, the mask cutoff,
double-sided surfaces and unlit materials. Blended surfaces do not cast
solid shadows.

Use `TEXCOORD_0` or `TEXCOORD_1`. A `KHR_texture_transform` on a texture
can override the coordinate set and change scale, rotation and offset.
Kaiju maps magnification to nearest or linear filtering. Separate glTF
minification and mip filter choices are not preserved. When the default
material has a normal map and the mesh has no tangents, Kaiju builds a
tangent frame from its selected UV set. Export tangents for an exact
match to the authoring tool's tangent basis.

For `KHR_materials_variants`, use the exported name when placing the
model. For example, this places two editable instances in Stage.

```lua
kaiju.assets.place_model{id="Content/Jacket.glb", variant="Blue"}
kaiju.assets.place_model{id="Content/Jacket.glb", variant="Red", position=vec3(2,0,0)}
```

Parts without a mapping use their default material. An unknown variant
fails before placement. The `material` option overrides all parts and
cannot be combined with `variant`. In Go, read the per-part
`mesh.MaterialVariants` map or call `mesh.MaterialForVariant(name)` for
the material ID with fallback to the default. Reimport preserves existing
assignments and artist edits. To generate graphs for an older import
with native materials, import a fresh copy and review the new assignments
in Stage.

### Run the Khronos material regression suite

With the shader compiler available, run the following from `src` using
a checkout of [glTF Sample Assets](https://github.com/KhronosGroup/glTF-Sample-Assets).
The suite imports each glTF and GLB into its own temporary project, reopens
the graphs, checks the compiled programs and textures, and verifies mesh
and variant bindings. Unsupported encodings are reported as skips with
the decoder error. The stress cases each write 10,000 material files.

```powershell
$env:KAIJU_GLTF_SAMPLES = "C:\fixtures\glTF-Sample-Assets"
go test -v -count=1 -timeout 60m -run TestKhronos ./editor/project/project_database/content_database
```

## Use Blender shape keys in Go

Enable **Shape Keys** on GLB export. Include shape key normals and tangents
when the surface directions change. Give keys unique names so the game can
match saved settings after an artist reorders them.

Read each submesh with `kaiju_mesh.ReadMesh(ref, host)`. Its `MorphTargets`
slice follows glTF target order and excludes Blender's Basis. Each entry
has a `Name` when exported, a `DefaultWeight` (including any node override)
and per-vertex position, normal and tangent deltas where supplied. The base
vertices in `Verts` remain unchanged.

Call `mesh.MorphedVertices(nil)` for the authored shape. To override it, pass
one `matrix.Float` per target, starting with the defaults and changing the
entries you want. All zeros restore the Basis. The method returns a fresh
vertex slice and an error. It blends on the CPU before skeletal skinning
and preserves joint IDs and weights.

Stage applies the exported weights to each instance. Select a mesh in
Stage and add the **Skin Animation** component. The inspector fills in
`MeshId` with the submesh reference and `MorphWeights` with the shape names
and defaults. Leave `AnimName` empty to edit the resting shape. Change a
weight, save, and check the result in Play. Each instance has its own
weights. Keep shape names unique and stable across reimports. Unnamed or
duplicate shapes use a numbered label that depends on the target order.

A selected clip drives the full weight vector when it includes a glTF
`weights` channel for this mesh. A clip with only skeletal tracks keeps
the inspector weights. Clear the clip to return to the resting shape.
Reimport the original GLB if a previous import discarded shape or rig data.
Existing material assignments survive reimport. For a previously misclassified
mesh, check that its assigned material supports skinning.

For a custom drawing, cache the source with `mesh.CachedMesh(cache, key)`.
Call `cache.Instantiate(source, shader.SkinningHeader(), &entity.Transform,
host.WorkGroup())` for each draw. Use the returned instance with
`cache.SetMorphWeights(instance, weights)`. Pass nil to restore the defaults.
Changes before a render are combined into one update. Vulkan uses a compute
shader when supported and within device limits. Otherwise Kaiju blends on
the CPU. Both paths deform the mesh before skinning.

Each skinned node uses its own joint order and inverse bind matrices.
`skin.FindBoneByName("Hand")` finds the first matching bone. Use
`skin.FindBone(id)` for duplicate names. Intermediate transform nodes
participate in the hierarchy. Additional `JOINTS_n` and `WEIGHTS_n` sets
are normalized together and contribute to the pose. Vertices with more
than four influences use additional palette entries computed on the CPU.

## Author metadata in Blender

Add custom properties to Blender **objects**, including empties. Enable **Custom Properties** when exporting glTF or GLB (`export_extras=True` in Python). Keep at least one mesh in the file. In Stage choose **Place Blender hierarchy with metadata**. Regular hierarchy placement still ignores custom properties. Placement is one undoable edit.

| Object property | Effect |
| --- | --- |
| `kaiju.role` | Add a separate [Stage reference](stage_references.md) targeting the object, even on an empty. |
| `kaiju.many` | Set true on every member of a list role. Single roles must be unique across the stage. |
| `kaiju.collision.autoBounds` | Set true to fit a box rigid body. A meshless parent uses its descendant meshes. |

For example, run this in a scene with two chairs and a table before export.

```python
import bpy
objects = bpy.data.objects
for name in ["Chair A", "Chair B"]:
    objects[name]["kaiju.role"] = "Seats"
    objects[name]["kaiju.many"] = True
objects["Table"]["kaiju.collision.autoBounds"] = True
```

Review the component and reference counts before importing. Run each of the following scripts separately in the same project.

```lua
local p = kaiju.assets.plan_import{source="Imports/Crew.glb", metadata=true}
return {revision=p.revision, metadata=p.metadata}
```

```lua
kaiju.assets.import{source="Imports/Crew.glb", metadata=true, revision=kaiju.params().revision}
```

```lua
local m = kaiju.assets.place_model{id="Content/Crew.glb", linked=true, metadata=true}
assert(kaiju.stage.references{}.valid)
return {root=m.id, metadata=m.metadata}
```

Pass the reviewed revision to the import script as `params.revision`. Save the Stage after reviewing placement. Metadata lives in exported node extras, so an already imported model can use metadata placement too. Planning validates custom properties and role cardinality. Placement also checks stage role conflicts and computes bounds from converted geometry. A bad property or invalid fit aborts placement. Other namespaces are ignored.

Use `metadata=true` on `assets.plan_reimport` and `assets.reimport` to check the incoming settings. These settings apply to **future placements**. Existing Stage references and collision shapes remain untouched. Refit changed geometry with `stage.plan_collision` followed by `stage.generate_collision` using `replace=true` after review.

## With Lua or MCP

Use `inspect session` first. Check for Stage, assets and save access. Use separate calls for importing, placing, planning and applying. Pass `--allow-save` to headless commands that write. The live editor owns the write lock on an open project.

To place a previously imported model with a shared project material, run the following in a Stage session. Omit `material` to use each part's imported default. Omit `linked` or set it to false to give linked nodes independent mesh keys. The editor menu enables linked placement.

```lua
local m = kaiju.assets.place_model{
    id="Content/Crew.glb", name="Patrol",
    position=vec3(2,0,1), linked=true,
    material="Content/Enamel.material"
}
return {root=m.id, instances=m.instances}
```

This is a Stage edit. Review and save normally. A one-shot headless script must call `kaiju.stage.current():save("Main")` before returning to persist a new stage. A second placement creates another independent set of entities. Optional root fields include `parent` (ID), `rotation` and `scale`.

Preview an update without writing.

```lua
return kaiju.assets.plan_reimport{
    id="Content/Crew.glb",
    source="Imports/Crew.glb"
}
```

Inspect `sourceChanged`, `instances`, `incoming`, `parts`, `added`, `removed`, `renamed`, `moved`, `materials`, `canApply` and `revision`. The instance list covers the current stage. A source byte change can modify vertices without changing the part list. The review compares part metadata.

If a Blender rename would orphan an old key, plan again with `remap={chief="guard"}` to bind the incoming normalized key `chief` to the old key `guard`. A mapping requires an unambiguous existing target. Removed parts block replacement until restored or remapped. To change imported defaults, include a shared project `material` in the plan. Existing instances keep their Stage material assignments.

Apply a reviewed plan by repeating its exact options and passing its revision in a separate call.

```lua
kaiju.assets.reimport{
    id="Content/Crew.glb", source="Imports/Crew.glb",
    revision=kaiju.params().revision
}
```

Read `action.id` and `action.parts` in the result. A changed export, destination, recipe or tracked manifest invalidates the revision. Once the export path and part assignments are saved, subsequent plans can omit those options.

## Scope

- Use GLB or glTF with project-relative dependencies. Existing external companion files with different bytes are protected against replacement. Use GLB or new companion names.
- Placement targets static hierarchies with TRS nodes. It imports every mesh-bearing branch and its ancestors. Matrix-only nodes, rig construction, constraints, animation controllers and Blender-specific collection metadata need authoring outside this operation.
- Shared references continue to follow the same canonical part. To unlink a duplicate, assign a distinct part in Stage. Re-export skinned or animated content with compatible bindings.
- A bare model ID resolves the first part. Keep it first when expanding an existing single-part model. Prefer keyed references for new models.
