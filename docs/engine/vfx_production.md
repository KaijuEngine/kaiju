# Build and preview a layered effect

Start in **VFX**. The [gallery](vfx_gallery.md) lets you try a preset or a
private variation before changing the working effect. The timeline and
inspector edit the same version 1 source that an agent reads through
`kaiju.vfx.current()`.

## Organize a complex shot

Select a track, enter `Magic/Charge` under **Folders** and choose **Move**.
A slash separates levels. Clear the field to return the track to the root.
Use the folder selector to see a branch and its descendants. **M** and
**S** toggle mute and solo for the branch. **All tracks** returns to the
full timeline. Filters, mute and solo only affect the preview.

**Lock** protects a layer's resolved settings against edits, removal,
renaming and changes inherited from recipes. **Unlock** is a separate
edit. Undo and redo can still move between revisions. A lock protects
authored properties. Global wind, shared timing markers, parameter
values and upstream emitters can still change the result on screen.
An external source file remains editable in a text editor.

## Copy a layer or nest a whole effect

* Select **Ripples** in Silver Rain and choose **Copy**. Open another
  effect, enter `Weather/Rain` in **New folder**, then choose **Paste**.
  The new group includes the rain emitter that generates those impacts.
  The clipboard lasts for the workspace session.
* Choose **Nest effect** to import every layer of a project effect.
  Leave **New folder** empty to generate a name. Undo removes the whole
  import in one step.

The import embeds an editable copy. Layer links, marker references and
parameter bindings use the folder prefix to keep repeated imports
independent. A single-track import follows event sources and layer,
particle and beam-end attachments. It includes the referenced markers
and parameters. Local and stock recipes resolve to concrete layers on
import. The parent supplies the seed, wind, external triggers and named
anchors. Renaming a folder later leaves layer identifiers unchanged.

The result runs as one ordinary compiled effect without reading another
file at runtime. Editing the original project asset does not propagate
into an embedded copy. Project texture and mesh references still refer
to the same assets. The compiler checks combined budgets and rejects
duplicate names before replacing the preview.

## Share settings across tracks

In **Local recipes**, enter a name and choose **Create** to turn the
selected track into the first instance. The template appears in the
layer **Add** list. Edit an instance and choose **Update all** to make
its settings the new defaults. An instance with its own override keeps
that value. The selected layer keeps its name and folder. **Detach**
keeps the current resolved values as a standalone track. Recipes belong
to the current effect.

The following Lua operations work in both a headless project session and
the editor. They only edit the script's draft.

```lua
local f = kaiju.vfx
f.create{preset="campfire"}
f.recipe{layer="Smoke",action="create",name="Plume"}
f.patch{layer="Smoke",set={radius=0.42}}
f.recipe{layer="Smoke",action="update"}
f.compose{preset="silver-rain",layer="Ripples",group="Rain/West"}
f.patch{layer="Smoke",set={group="Chimney",locked=true}}
return f.validate()
```

For a full project effect, use
`f.compose{path="Content/Storm.vfx",group="Rain/East"}`. Pass exactly one
of `preset`, `path` or `source`. Omit `layer` to include the entire source.
An agent editing an existing working draft should start with `f.current()`
and preserve its revision. Publish an unlock by itself before publishing
changes to a locked layer.

## Place an emitter in a stage

1. Open the stage and select an entity. For a character, choose the
   skinned entity with its animation active.
2. In **VFX**, scroll to **Stage preview**. Optionally enter the numeric
   joint ID from the skin. Choose **Follow selection**. The VFX camera frames
   the effect at that source. Keep **Empty** to see just the effect, or
   select **Stage** in the toolbar to show the scene without editor gizmos.
3. Select a layer and enable **Show volume**. Drag in the viewport to
   move the offset in the camera plane. Shift-drag to set the radius or
   box half extent. Release to commit one undo step. Escape cancels.
   Edit path and surface geometry in **Spawn**. If a parameter drives
   the offset, change the parameter. Amber guides indicate a locked layer.
4. **Reset source** returns to world origin. **Move source** switches to
   a repeatable circular path. Leaving the workspace detaches the live
   source. The Stage camera keeps its original position throughout.

The workspace samples the current world transform each update. Local
layers and layers with `inheritTransform` follow orientation and scale.
World-space particles can stay behind as the source moves. The preview
leaves the entity and character animation untouched. Scrubbing the
effect does not rewind the stage's animation clock. A comparison capture
uses the pose sampled when it starts.

An attached agent can set the same context in the active VFX workspace.
Use an ID from the current stage and pass the optional joint as a string.

```lua
kaiju.vfx.context{entity="stage-entity-id",joint="7",volume=true,environment="empty"}
```

Read `stageEntity`, `stageJoint`, `sourcePosition`, `volume` and `environment`
on the next `kaiju.vfx.current()`. The environment accepts `empty`, `floor`,
`auto` or `stage`. Omitting it keeps the current choice. Use
`kaiju.vfx.context{}` to detach the source and hide its volume.
The live report also includes `gpuScheduledLayers`, the layers whose
[events and dispatch](vfx_gpu_events.md) the device schedules.

## Scrub an effect

The working preview saves up to 16 checkpoints with an estimated payload
budget of 24 MiB. It resumes from the nearest useful sampled tick and
simulates the remainder in bounded steps. Restoring a checkpoint does
not read particles back from the device. The GPU reconstructs state
from the corresponding birth history. The editor can reuse checkpoints
on later loops. Edits to simulation inputs invalidate them.

Large states that cannot fit, live stage attachments, external collision
queries and bound transforms use ordinary replay. Temporary gallery and
automation playbacks have separate state. Games do not allocate editor
checkpoints unless they explicitly call `CaptureCheckpoint`.

The benchmark below alternates between 2.2 and 4.7 seconds in Silver Rain
after one warm-up pass. Run from `src`. It measures simulation work for
the two seeks and excludes drawing, UI and initial checkpoint allocation.

```powershell
go test -tags="debug,editor,filedrop,rawsrc" ./editor/editor_workspace/vfx_workspace -run '^$' -bench BenchmarkTimelineScrub -benchmem
```

On a Ryzen 9 7900X running Windows, the two seeks took 7.90 ms with
ordinary replay and 0.824 ms with checkpoints. Both paths measured
zero bytes and zero allocations per pair after warm-up. The speedup
depends on the distance from the nearest checkpoint and the amount
of state that needs copying.

For the native editor tests, run `vfx-workspace` to exercise copying
between effects, following a moving joint and dragging the guide.
`vfx-gallery` checks the comparison workflow. `automation-vfx` checks
live agent edits, captures and GPU scheduling diagnostics. Use
`vfx-library` to regenerate the [21-effect sheet](../img/vfx-library.png)
and `vfx-event-graph` to measure [Echo Crown](vfx_gpu_events.md).
