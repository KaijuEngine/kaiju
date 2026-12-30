---
name: kaijuengine-automation
description: >-
  Use Kaiju MCP or the editor's headless Lua CLI to inspect projects, edit
  stages, import assets, author Mesh Terrain, Material Studio shaders, UI and transform animations, and verify changes
  with screenshots. Use for Kaiju editor and saved-project automation.
---

# Automate a Kaiju project

For screen graphics, presentations, frame sequences and video export,
see the [Motion skill](../kaijuengine-motion/SKILL.md).

For game authoring, follow the mandatory requirements in the project guide.
Run `kaiju validate --project DIR` on the baseline and final saved project.
Use `project.validate` through MCP for active Stage changes. Report issue
paths, editable and total material counts, and representative edit, save,
reopen and Play checks. Obtain explicit approval before deviating from
artist-editable authoring, including for imported assets.

For **full-screen camera effects** use Lighting → Camera. Inspect `render.camera_passes` and `render.settings`, then preview ordered `post.passes` with `render.configure`. Preserve existing passes and unrelated lighting. Capture `production` headlessly or `viewport` in Lighting. Check the camera pass catalog before considering custom shaders for lens distortion, grain or other whole-frame effects. For custom passes, use Material Studio preset `camera-effect` or `camera-echo`. Preview with `studio`, then save the graph when authorized. Bind its material ID as `asset` on a `cameraEffect` pass. Use `params.mix` for strength. Save Lighting separately.

Use **Material Studio** first for surface shaders, including toon shading. Keep the editable graph, exposed controls and per-instance responses in the project. Inspect `material.current` or `material.open`, then `material.library` and `material.operations`. Try the [vertex-toon example](../../docs/examples/automation/vertex_toon.lua) for painted meshes. Validate, profile and capture `studio` on a game mesh. Save the material, check its ID, apply separately, save Stage and reopen. Report any missing operation before falling back to handwritten shader code.

For [visual material authoring](../../docs/editor/material_exploration.md),
try [Enchanted Glass](../../docs/examples/automation/material_exploration.lua).
Inspect the revision and locks first. Use `material.trace` and `probe` with
the same mesh and time. Use `sample` for values or `audition` for a temporary
preview. Capture `studio`. Keep proposals private with `variation` until
the artist requests `share`. Recheck the gallery revision before sharing.
Publishing, binding a stage component and approving a profile are separate
actions. See [quality profiles](../../docs/engine/material_quality.md).

Use `compact=true` with `material.current`, `open` or `inspect` to read mask
sizes, page parameter IDs and stroke counts without image data. Follow the [paint examples](../../docs/editor/material_sculpting.md)
for `material.paint` with `mode="append"` or `mode="resize"`. Resize takes a
resolution and optional origin and tile counts. Each mask fits up to four
4096 × 4096 pages. For a UV bake,
match the mask's `origin` and `tiles`, and size the frame for the full region.
Use `time` for a snapshot, add `frames` and `fps` for looping playback,
and choose `format="rgba16f"` for signed or HDR color. Inspect the result
with `material.profile` before proposing publication.

Use stroke `wrapU` and `wrapV` independently or together for corner seams.
Mesh UV bakes accept `padding=0..32` in texels (default 2). For a posed
position or normal wire, select a project `mesh` and a `clip` from
`material.clips`. Optional `loopClip` and `rootMotion` control sampling.
Both the pose and shader use the bake's `time` and `fps`.

For [character diagnostics](../../docs/engine/material_diagnostics.md#inspect-a-moving-character),
list `kaiju.material.clips{mesh=id}`. Match `pose={clip=name,time=seconds}`,
shader `time`, `shadows` and `ground` across preview, probe and GPU profile.
Use `withoutLayer` to measure a paired change. Only the artist releases saved
protections in Studio.

## Identify the target

If connected through MCP, call `inspect` with `{"query":"session"}`. Confirm
`project.root` and the managed `sdk.version` pin when present. Inspect
`editor.state` for the live workspace and `capture.targets` for preview
readiness and accepted options. Use `kaiju.describe("stage.create.sound")`
for an exact schema. After a saved playtest, inspect `playtest.results` with
`params.jobId` and capture target `playtest` with `jobId` and optional
`checkpoint` for the saved PNG. Check
`mode`, `apiVersion` and `capabilities`. Search `help` with a query like
`{"query":"stage.create"}` for Lua examples. An operation appearing in help
does not grant permission to use it.

Use the Kaiju editor executable for CLI commands. Substitute its path for
`kaiju`. Run `kaiju guide` for the offline manual and `kaiju help stage`
for the installed API. Locate the project by `database/project.json`.

| Desired state | CLI or MCP connection |
| --- | --- |
| Files on disk | `kaiju inspect session --project DIR` or persistent stdio with `kaiju mcp --project DIR` |
| Open editor with unsaved edits | `kaiju inspect session --attach` or stdio with `kaiju mcp --attach` |
| Running development game | `kaiju inspect game.state --attach --port 7777`. Search `game` for simulation controls. |

The editor's MCP setting controls the localhost listener (default port 39393).
Use `KAIJU_MCP_TOKEN` for attachment or bearer authentication for direct HTTP
at `/mcp`. Keep credentials out of commands and files. The editor owns the
write lock and grants for an open project.

For Go code, check the `sdk` capability. Try
`kaiju.sdk.search{query="dynamic mesh",limit=5}` and
`kaiju.sdk.describe{symbol="rendering.MeshCache.DynamicMesh"}`.
Read the project's actual signatures and Go comments before coding.

## Inspect, edit and check

Search `help` for `stage.create.sound`, `audio` or `stage.create.reference`. Read the
returned topics, field schemas and examples. Use
`kaiju.stage.components{query="sound"}` for field details. Check attached
action help by ID, then `actions.can_run` for current grants and selection.
Define [project components](../../docs/engine/gameplay_components.md) in Go
for game-specific behavior.

In Stage, call `kaiju.viewport.camera{width=1280,height=720}` separately.
Inspect `viewport.camera_status` for the source and mainCount, then capture
`camera_preview` for a clean world image. A pinned preview falls back to
the engine default when there is no main camera. It creates no entity.
Use `kaiju.viewport.camera{}` to unpin. Capture the game window for
Go-driven camera changes, runtime drawings and the HUD.

Audio sources have selectable speaker and note markers. Choose overlapping
sources from the list. Use `kaiju.viewport.configure{markers={audio=false}}`
to hide their icons. A sound with positive Radius has a spatial gizmo.
For an authorized audition select the entity and run
`actions.run("stage.previewAudio")`, then `actions.run("stage.stopAudio")`.

For a saved stage, try `kaiju inspect stage.summary --project DIR --stage NAME`.
For MCP, use `inspect` with `{"query":"stage.list","filter":"Block*","limit":20}`.
Use IDs where names collide. Pass inputs in `params` or `--params` and read
them with `kaiju.params()`.

This example creates a cube on a blank stage. Supply it as the `script` of
an MCP `execute` request or save it as `block.lua`.

```lua
local stage = kaiju.stage.current()
local box = stage:create("cube", {name="Block", position=vec3(0,1,0)})
if kaiju.supports("viewport") then kaiju.viewport.frame_all() end
return {id=box.id, summary=stage:summary()}
```

- **Headless** — `kaiju run block.lua --project DIR --out block.png` previews
  the edit in one command. Choose a fresh image path. Omit `--out` for a
  GPU-free check. One-shot commands discard unsaved changes at exit.
- **MCP** — A persistent session keeps edits, while each script starts with a
  new VM. Include `"capture":{"target":"geometry"}` in a headless `execute`
  call or call `capture` separately. Use `viewport` in the editor's Stage
  workspace. Check the returned IDs and inspect the image. If capture fails
  after commit, inspect state before repeating a mutation.
- **Review** — Live stage edits form one undo step per script. For a variation
  start with `kaiju.history.preview("OptionA")`, omit viewport commands,
  then inspect `history.list`. Accept or discard in a separate call.

## Nested component fields

- Use nested Go structs, slices and fixed arrays for records owned by a
  component. Stage supports list add, duplicate, move, remove and undo.
  Inspect `kaiju.components.describe{id=id}` and follow `fields` and `element`.
  Lua declarations support `struct`, `list` and `array`. In MCP `execute`,
  edit a copy from `e:describe().components[id]` and assign the complete
  changed field with `e.components={[id]={skills=values}}`. Use actual
  authored keys, one-based indices and typed references. Verify a nested
  edit after reopening and in Play. Check the active editor and SDK versions
  if the schema reports `opaque`.

See [Go and Lua declarations](../../docs/engine/gameplay_components.md#edit-nested-records-and-lists)
and [a complete MCP script](../../docs/engine/automation.md#edit-nested-component-values).
For fixed arrays preserve `length`. Use `{}` to clear a list. Re-read the
binding after assigning it and check `kaiju.project.validate()`.

## Choose a workflow

For [Mesh Terrain](../../docs/engine/automation.md#author-editable-terrain),
start with `terrain.list`, `terrain.tools`, the current workspace and
the target source path. Use `terrain.current()` for the artist's open
document, including unsaved edits. Use `terrain.open{path=...}` for a saved
source or `terrain.open{assetId=asset.id}` with a Content ID from
`kaiju.assets.list{kind="Terrain"}`. Each script gets a fresh draft. Follow the
[attached workflow](../../docs/engine/automation_mcp.md#review-mesh-terrain-with-an-artist)
to open a document visibly, check for a pending proposal and capture the
`terrain` preview. Keep saves, publishing and Stage persistence explicit.

Inspect `terrain.inspector()` for uncommitted tool settings and the
artist's selection. Check `busy`, `trial` and `proposal` before editing.
Hand off individual tools with `terrain.set_tool` using the inspector
revision. Read `terrain.trial()` for an active tool preview and
`terrain.review()` for a proposed document. Preserve the artist's trial
unless they asked you to change it. See [tool handoff](../../docs/engine/automation_mcp.md#hand-an-unfinished-tool-to-an-artist).

Check the terrain's named presets and build profiles before creating
duplicates. Keep an artist's preferred workspace settings. Inspect the
current tool schema with `terrain.tools{tool=...}` for mode-dependent
settings. Use [the tool comparison](../../docs/editor/mesh_terrain_audit/README.md)
for differences from the Unreal 5.9 palettes.

For new terrain, keep an editable rectangle, heightmap or mesh conversion
in a named base layer. Separate changes to topology, large forms, paths,
paint and dressing. Use descriptive operation labels, a small number
of adjustable splines or modifiers, and named weights such as `river`
and `grass` for downstream materials and species. Leave manual finishing
layers editable. Use project meshes and Material Studio surfaces. Keep
`.terrain` assets such as `Content/Terrains/Ridge.terrain` as the sources.
Use `assets.move` or `assets.rename` to preserve both asset and Stage
identities when organizing terrain files. Generated section GLBs
and flattened geometry alone lose the editable stack.

On a return visit, inspect layer parents, effective locks, hidden state,
operation labels, masks and foliage pins. Resolve names against this
revision. Stop on ambiguity or a changed revision. Prefer
`op="update"` with just the requested fields. Preserve hand-placed points,
paint strokes, locks and selection. See [Foothills](../../docs/examples/automation/mesh_terrain.lua)
and [deepening an artist's river](../../docs/examples/automation/mesh_terrain_followup.lua).
Preview, compare matching camera views and check the saved source after
approval. Report the source path, layer and control names, Stage root if
published and any remaining unsaved changes. Test that the artist can
edit, save and reopen a representative operation in Mesh Terrain.

For [navigation](../../docs/engine/automation_navigation.md#inspect-the-stage-overlay),
inspect `navigation.stage`, then execute `kaiju.navigation.overlay{start=a,goal=b}`
on its own with world coordinates. Poll `navigation.overlay_status`, check
`pathStatus`, `error` and `truncated`, then capture `viewport` in Stage or
`navigation` headlessly. Use `panel=true` and capture `editor` to see controls.
Toggle `stage.playNavigation` on a live preview to compare Play with Stage.

Keep scenery editable in Stage by default. Give each object a name and pivot.
If the game draws the layout entirely in Go, [export its generated meshes](../../docs/engine/automation.md#editable-generated-scenery)
and place them as Stage entities. Bind gameplay to those entities in the project.
Check world extents with `kaiju.stage.bounds{id=e.id}`. For live selection, check
`actions.can_run` and run `stage.selectById` and `stage.focusSelection` separately.
Review `viewport` and the pinned `camera_preview` after a change.

For imported Blender scenes, read [Blender reimport](../../docs/engine/blender_reimport.md).
Use `kaiju.assets.place_model{id=model,linked=true}` for a hierarchy. Export Blender
Custom Properties and add `metadata=true` to `assets.plan_import`, `assets.import`
and `assets.place_model` for box colliders and Stage references. Review the counts and check `kaiju.stage.references{}`.
Reimport preserves existing overrides. Before replacing
a GLB or glTF, call `kaiju.assets.plan_reimport{id=model,source="Imports/Crew.glb"}`.
Review changed parts and affected instances. Resolve removed keys with an explicit
new-to-old remap. For an authorized replacement repeat the same options and
revision in `assets.reimport` in its own script. Inspect existing overrides afterward.

Use [Stage references](../../docs/engine/stage_references.md) for stable Go bindings.
Use a project-defined role with `s:create("reference",{fields={Role=role,Target=e.id}})`.
Use Many for lists. Inspect `kaiju.stage.references{}` before play and fix every
issue. Bind after load with `stages.Bind[Scene](loaded)`.

For an existing instrumented editor launch, run
`actions.run("stage.liveGamePreview",{jobId=id})`. Poll
`actions.run("stage.gamePreviewStatus")` in separate calls until action.data.state
is live. Capture target editor for the inset and game on the driver for full pixels.
Use `stage.copyGameCamera` only for authorized edits. Close with
`stage.stopGamePreview`. See [Live game preview](../../docs/engine/live_game_preview.md)
and [Audio diagnostics](../../docs/engine/audio_diagnostics.md) for the HUD and mixer.

For [input actions](../../docs/engine/automation.md#input-actions), inspect
`input.current` and `input.controls` in an editor or headless session.
Check `input.controls().gestures` for touchpad bindings. Use `gesture="pinch"` or another listed control. Only continuous gestures accept optional `momentum=true`. Author an alternative for system-reserved gestures.
New projects start with an empty map. Choose actions and bindings for the
project's design and preserve unrelated actions. Use [input_actions.lua](../../docs/examples/automation/input_actions.lua)
for a dry run. Validate with `kaiju.input.validate{actions=list}` before
calling `kaiju.input.save{revision=saved.revision,actions=list}` with approval.
Save replaces the entire on-disk map. The live Settings draft is separate.
Reinspect on conflict and rebuild before testing. A `rawsrc` executable
at the checkout root accepts project-relative paths from a game folder.

For [UI Studio checks](../../docs/engine/ui_checks.md), inspect `ui.scenarios` with the screen path. Use `ui.check` on the exact draft revision and distinguish failed requirements from unverified cases. A private trial or width sweep skips the approved image. Recheck pinned cases before proposing acceptance. Artist-owned references and protections are managed in Studio. Use [UI proposals](../../docs/engine/ui_variations.md) to compare private edits. Only share a proposal with the artist when requested. Review recordings for typed data before pinning or sharing them.

| Goal | Operations and verification |
| --- | --- |
| Materials | Inspect `material.library`, `material.style`, `material.operations` and `material.edits`. Use `kaiju.material.current()` for unsaved work, `open{path=...}` for project assets or `create{preset="toon-glass"}`. Preserve locks and manual layout. [Patch](../../docs/engine/material_edits.md) against the revision, validate and profile. Store a private variation for review. Use `compare` and `accept` on the current draft, then `preview`. Capture `studio` for a real Vulkan image. See [Sea Glass](../../docs/examples/automation/material.lua) and [review and saving](../../docs/engine/automation.md#author-materials-through-mcp). |
| Stage | Search `stage.components`, `stage.create` and `stage.set`. Read back IDs with `stage.get`. |
| Import | Review `assets.plan_import` with a project-relative source. Pass its revision to `assets.import`. Use the returned `action.id` in the next script. |
| Lighting | Inspect `render.settings`. Preview shadows or skylight with `render.configure`. Use `render.bake` for a fixed stage volume. Capture `production` headlessly or `viewport` in Stage or Lighting. Measure with `render.profile` and persist with `render.save` when authorized. |
| [Baked diffuse GI](../../docs/engine/baked_gi.md) | On a saved Stage use `render.gi_inspect{layout=true}` to check geometry participation, placement and warnings. Set BakeMode on lights and edit giContribution and giVolume in Stage. Configure bakedGI for the intended platform. Use `render.gi_bake{preview=true}` to review. For production, follow [the Lua example](../../docs/examples/automation/baked_gi.lua). Save Lighting only when authorized. Reopen, inspect the same platform and validate before packaging. |
| Ray tracing | Read [lighting diagnostics](../../docs/engine/lighting.md#lighting-diagnostics). Check `render.capabilities` and confirm dispatch with `render.profile`. Use `render.traverse` for cuts and `render.compare` for isolated image and budget checks. In an instrumented game, restore temporary edits with `render.reset`. |
| Layout | [UI Studio](../../docs/engine/automation_ui.md) uses `.kui`. Start with `ui.current()` for unsaved editor work or `ui.open` / `ui.create`. Use `ui.inspect`, revision-checked `ui.patch`, `ui.validate` and `ui.play` for simulated actions and measured paths, then `ui.preview`. Capture `ui` in either mode. In the same session use `ui.resume` and `ui.apply` for accepted live edits or `ui.save` for a separate project file. |
| Animation workspace | Read `animation.current` for the attached draft. Discover targets, edit with `animation.patch`, and publish with `animation.preview`. Saving a clip and assigning it to Stage are separate operations. See [animation automation](../../docs/engine/automation_animation.md) and the [workspace example](../../docs/examples/automation/animation_workspace.lua). |
| Animation direction | Inspect protections and use [recipes and timing](../../docs/engine/animation_recipes.md). Review `animation.path`, `animation.trace` and [checks](../../docs/engine/animation_analysis.md). Keep speculative edits private with `animation.variation`, then compare with `animation.compare` and capture `target="animation"` with `times` and `against`. [Share or accept](../../docs/engine/automation_animation.md#review-a-motion-variation) only when requested. |
| Inline transform timelines | Create transform tracks with `animation.create` and `animation.keyframe`. Compare `animation.sample` with headless `capture` at the same `time` in seconds. |
| VFX library | Inspect `vfx.library` for presets, textures and layer recipes. Use `kaiju.vfx.create{preset="magma-vent"}` to copy a complete effect. Capture at the suggested `previewTime`. |
| VFX production | [Compose editable groups](../../docs/engine/vfx_production.md) with `kaiju.vfx.compose{preset="campfire",group="East"}`. Respect locked layers. In a live VFX workspace use `vfx.context` for stage entities and joints. Keep speculative changes private until an artist requests a [gallery review](../../docs/engine/vfx_gallery.md), then use `vfx.share` on a named variation. |
| Motion review | Check `vfx.temporal` and capture increasing `times` with `temporal={loop=true}` to inspect transitions. Compare a `vfx.bake_platform` candidate against the master at the same times with [this example](../../docs/examples/automation/vfx-temporal.lua). |
| VFX direction | When `vfx.direction` is available, compare variations on one [framed sheet](../../docs/engine/vfx_direction.md) using `target="vfx", autoFrame=true, shots={{yaw=0},{yaw=90}}`. Keep speculative edits private with `vfx.variation`. Check `vfx.optimize` candidates in motion and compare them with `profileFrames` in the editor. Use `flipbook` for an atlas. |
| Cinematic VFX | Start from `ashen-dawn` at 2.35 s. Patch [appearance.cinematic](../../docs/engine/vfx_materials.md#cinematic-materials) on individual layers. Use [this Lua example](../../docs/examples/automation/vfx-cinematic.lua) attached to the editor for lighting, volumetric fog and procedural masks. Try `kaiju.vfx.seek{time=2.35,overdraw=true}` to find overlapping layers, then set `overdraw=false` to restore shading. |
| VFX | Use `vfx.current` for unsaved work or `vfx.open` for a saved asset. Edit a draft with `vfx.patch`. Check `vfx.validate` and `vfx.profile`, then call `vfx.preview` or store a named `vfx.variation`. Capture target `vfx` with `time` or a `times` array. Attach for real Vulkan frames and `vfx.gpu_profile`. Headless frames are CPU approximations. |
| Moving VFX | For trails, inherited velocity or `ratePerUnit`, preview with `kaiju.vfx.preview{moving=true,time=1.5,playing=false}`. Use `moving=true` in profiles and captures to replay the same orbit. See [Comet Trail](../../docs/examples/vfx/comet-trail.vfx) for a local core and a world-space wake. |
| Particle events | Start from `silver-rain` for impact-driven layers. Put the collider on the source and the event rule on the receiving layer. For named triggers, pass the same `trigger` in preview, profile and capture. Check dropped births before increasing `eventBudget` or capacity. See [triggered shower](../../docs/examples/automation/vfx-events.lua). |
| VFX controls | Read `kaiju.vfx.current().parameters` for declarations and `.overrides` for temporary values. Use `parameters={charge=0.5}` in preview, profile or capture to replace overrides, `parameters={}` to clear. See [Aurora signal](../../docs/examples/automation/vfx-parameters.lua). |
| Procedural VFX | Start with `kaiju.vfx.create{preset="silkwing"}`. See [Silkwing halo](../../docs/examples/automation/vfx-procedural.lua) for a morph and timed curves. Match timing arrays to the value counts. Use `kaiju.vfx.bake_surface{layer="Right scales",mesh="cube"}` to copy a static mesh into a draft. Bake again after mesh edits. |
| Rebuild enabled Go plugins | With explicit permission to replace the editor, check `actions.can_run("editor.rebuildPlugins", {})` and the build, launch and pluginRebuild grants. Resolve pending edits separately. Run `actions.run("editor.rebuildPlugins", {})` once. Retry only `inspect actions.status` with the same job ID across restart. Check the terminal state and recovery outcome before continuing. See [plugin rebuilds](../../docs/engine/automation_mcp.md#rebuild-go-plugins-and-restart-the-editor). |
| Build in an open editor | Check `actions.can_run` and its `data.willSave`. Dispatch `actions.run('editor.runCurrentStage',{aiDriver=true,startPaused=true})` or `actions.run('editor.build',{mode='release'})`. Poll `actions.status(id)` with the returned `action.data.jobId`. Check the terminal state and compare revisions. See [build and play](../../docs/engine/automation_mcp.md#build-and-play-from-the-attached-editor). |
| Playtest | For an authorized saved route `Playtest/default.lua`, check `actions.can_run("editor.runPlaytest",{profile="default"})` and willSave. Run the action and poll `actions.status(id)` for the report. It closes its own child. For interactive jobs use `test FILE.lua --attach --port PORT --job ID`. See [saved playtests](../../docs/engine/automation_mcp.md#run-a-saved-playtest). |

Save, build and launch only within the user's authorization. Headless
persistence requires `--allow-save` and an explicit save or import. For a new
stage add `stage:save("Main")` before returning. To update an existing one
use `stage:save()`. Check persistence with a fresh `inspect`. Keep each
import or UI save in a separate call from stage mutations. These content
writes are outside stage undo.

See the [Lua guide](https://kaijuengine.com/engine/automation/) for variations
and reusable tools, [MCP setup](https://kaijuengine.com/engine/automation_mcp/)
for client configuration and [llms.txt](https://kaijuengine.com/llms.txt)
for examples.
