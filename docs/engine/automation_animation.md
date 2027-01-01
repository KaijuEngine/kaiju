# Author and test animation

## Reusable animation assets

Use an Animation Player to play a `.kanim` file on one entity or coordinate
several entities. Edit the clip in **Animation** or through MCP. Use Stage
Details to inspect its player, clip names and target assignments. The existing
[inline transform timelines](#inline-transform-timelines) and mesh animation
components still work. Upgrade older projects to an SDK with animation
support before adding the new components.

See [motion recipes and cue timing](animation_recipes.md),
[motion paths](../editor/animation_paths.md) and
[animation checks](animation_analysis.md) for the `animation.direction` capability.

### Edit a workspace clip through MCP or Lua

Inspect `session` for `animation.workspace`. Attach to edit a live document or
start a headless session with a saved Stage. Try the
[Rise example](../examples/automation/animation_workspace.lua) with a Stage
object named **Display** or pass its ID as the `owner` script parameter.
It keys local Y, verifies the midpoint at frame 30 and previews the result.
Stage stays at its original pose.

Use MCP `execute` for Lua. Start from `kaiju.animation.current()` to preserve
unsaved edits, `open{path="Content/Rise.kanim"}` for a saved clip, or
`new{name="Rise",duration=1.5,fps=60}` for a blank one. Edits are private
to the script until it queues a preview or save. For example, to move the
last pose and its marker together after running the Rise example, execute

```lua
local a = kaiju.animation
local d = a.current()
d = a.patch{revision=d.revision, operations={
    {op="move", from=1, to=1, offset=0.25}
}}
return a.preview{revision=d.revision, frame=75}
```

Each patch is one undo step. A stale revision, locked channel or invalid
edit rejects the patch. Inspect `current()` again before retrying. End a script
with one of `preview`, `undo{revision=...}`, `redo{revision=...}` or `save`.
Keep Stage edits in another script. A one-shot CLI session loses its preview
when it exits. Use the same MCP session for follow-up edits. For a private
proposal, end with `variation` instead of publishing the working draft.

Use `kaiju.describe("animation.patch")` to see the field schemas. Track and
marker/cue indices **in operations** start at zero. Lua result arrays start at one.

| Edit | Fields |
| --- | --- |
| `settings` | Change `name`, `duration` or `fps`. |
| `key` | Supply `track` or a `channel` such as `{property="position",axis="y"}` and a `key` with `time`, `value` and optional `interpolation`. Write the incoming cubic tangent as `["in"]=2` in Lua. |
| `track`, `removeTrack`, `removeKey` | Replace a track by number with a complete `channel` including `keys`, remove that track, or remove its key at `from` seconds. |
| `state` | Replace a track's `state` with any combination of `muted`, `solo` and `locked`. These are session settings. |
| `marker`, `cue` | Append a `marker={name="Top",time=1}` or a `cue={component="motor",event="click",time=1,args={0.7}}` matching a project event. Supply `index` to replace. Use `removeMarker` or `removeCue` with `index` to delete. |
| `move`, `duplicate`, `delete`, `stretch`, `ripple` | Use inclusive `from` and `to` seconds. Move or duplicate by `offset` seconds. Stretch by `factor` about `from`. Ripple shifts everything from `from` onward by `offset`. Use `tracks={0,2}` for selected tracks or omit it to include all tracks, markers and cues. |

Discover Stage entities with `kaiju.animation.targets()`. Pass
`{owner="Display"}` to list just that player and its bound targets. Each
result includes `fields` with reusable channel descriptors and `events` with
typed arguments. To test a new slot before assignment, use `target="Lid"`
on a channel or cue and supply `links={Lid=lid.id}` with the preview owner.
Use `links={}` to revert to Stage bindings.

While wiring a clip, use `preview{allowPartial=true}` to show the bound
tracks. The same option works on `undo` and `redo` with a revision.
`current().missingTargets` lists unresolved slots for enabled tracks and
cue receivers in sorted order. Explicit owners, links and selected
preview targets must still resolve. Capture requires all enabled tracks
to resolve. Stage assignment validates the complete clip.

To rebind a curve as in **Pose → Rebind track**, copy its keys into the
replacement `track` channel. In the same patch update each dependent
`cue` crossing to the new channel, preserving the receiver and arguments.

- `evaluate{frame=30}` or `evaluate{time=0.5}` samples scalar values before
  applying the reference pose. Check each track's `enabled` flag.
- `trace{from=0,to=3,mode="pingpong",start=true}` predicts cue crossings
  without running gameplay. This matches **Review → Cue trace**. Supply
  elapsed seconds, use a decreasing interval to trace backward and set
  `start=true` only when starting at zero. Check component behavior in Play.
- MCP `capture` with `{"target":"animation","time":0.5,"isolated":true}`
  renders transforms on a Stage copy. Supply `path` or `id` and `owner` to
  capture a saved clip directly. Live preview also accepts `playing`,
  `loop` and `autoKey`. Omit `autoKey` to keep the artist's recording
  preference across `new`, `open` and `preview`. Scrubbing leaves Stage unchanged.
  The older `animation.seek` edits the inline timeline's Stage transform.

With save permission, execute `return kaiju.animation.save{path="Content/Rise.kanim"}`.
Omit `path` to update the opened asset or give a new path to save a copy.
The save checks project component schemas and detects changes on disk.
Then bind the saved asset in a separate Stage transaction and save the
Stage when ready.

```lua
local a = kaiju.animation
local saved = a.current{path="Content/Rise.kanim"}
return a.assign{owner="Display", id=saved.id, name="Rise"}
```

For named slots, pass the same `links` table to `assign`. Assignment modifies
the Stage document. Save the Stage before reopening the project.

### Copy, cut, paste and navigate keys

Use `animation.copy` or `animation.cut` with inclusive `from` and `to` times
in seconds and optional zero-based `tracks`. Omit tracks for all channels.
These operations collect keys only. The result includes a portable
`clipboard` table, `count`, `span` in seconds and the document revision.
Cut requires the current revision. Copy also accepts a saved asset path
or ID. Return the clipboard to the caller to reuse it in another script.

```lua
local a = kaiju.animation
local d = a.current()
local c = a.copy{revision=d.revision, tracks={0}, from=0, to=0.5}
d = a.paste{revision=c.revision, clipboard=c.clipboard, time=d.clip.duration}
return a.preview{revision=d.revision}
```

Paste defaults to the playhead or takes `time` or `frame`. It matches
channels by target, component, property and axis, replaces keys at equal
times and extends the clip when necessary. It preserves relative timing
and curve data across clips. A locked track, protected destination or
mode conflict rejects the edit. Like other draft edits, cut and paste
require an explicit preview or save to publish changes.

Use `a.preview{adjacent="next",track=0}` or `adjacent="previous"` to seek
from the current playhead. Omit `track` to search all tracks. At either end
the playhead stays put. To nudge a range by one frame, use `animation.patch`
with `op="move"` and `offset=1/d.clip.fps`. Pass explicit `tracks` with
`op="move"` or `op="delete"` to leave markers and cues alone.

### Review a motion variation

Run these scripts in separate requests on the same persistent session after
previewing the Rise example. First make an editable overshoot in a private
copy. No Stage, workspace or asset changes are published.

```lua
local a = kaiju.animation
local d = a.patch{revision=a.current().revision, operations={
    {op="recipe", recipe="overshoot", tracks={0}, amount=0.1}
}}
return a.variation{name="Pop", revision=d.revision}
```

Compare motion against the working clip with the same criteria. The first
track exceeds the original height of two units, so the candidate should
fail the following temporary check.

```lua
local a = kaiju.animation
return a.compare{variation="Pop", checks={
    {name="Ceiling", kind="max", property="position", axis="y", value=2}
}}
```

Capture a paired sheet with MCP `capture` and
`{"target":"animation","times":[0,0.5,0.76,1],"columns":4,"against":"Pop"}`.
The baseline comes first, followed by the candidate at the corresponding
fractions of its duration. Each candidate frame reports its pixel difference
from its matching baseline frame. Use `variation` in place of `against` to
render the candidate alone. A sheet can contain up to 16 frames total.
Supply a fixed `eye` and `lookAt` to override automatic framing.

For animation captures, each name resolves to a private variation first,
then a shared snapshot such as one the artist saved with **Keep**. Set
`"shared":true` to require shared snapshots or `"shared":false` to require
private ones. Override the second selection with `againstShared`. For
example, compare two versions with the same name using
`{"target":"animation","variation":"Pop","shared":false,"against":"Pop","againstShared":true,"times":[0,0.5,1]}`.
The returned metadata identifies the scope used for each named version.

To hand the variation to the artist for review, run
`local a=kaiju.animation return a.share{name="Pop",revision=a.current().revision}`.
It appears in **Review**. Sharing leaves the current keys unchanged.
Inspect names with `variations()`. Use `current{variation="Pop"}` to inspect a
private candidate or `open{variation="Pop"}` to start editing a copy. Supply
`shared=true` to use a workspace snapshot. Use `discard{name="Pop",revision=r}`
to remove a private snapshot, or add `shared=true` for a workspace snapshot.

For an approved change, use the two revisions returned by the reviewed
comparison. This example accepts only the first candidate track.
Omit `tracks` to replace the whole clip. Protected items are checked before
the merge. An accepted change can be undone in one step.

```lua
local a = kaiju.animation
local reviewed = kaiju.params()
local d = a.accept{variation="Pop", revision=reviewed.revision,
    candidateRevision=reviewed.candidateRevision, tracks={0}}
return a.preview{revision=d.revision}
```

### Try a turntable

Add the [Turntable component](gameplay_components.md#animate-go-fields-and-call-cues)
to your game. Copy [turntable.kanim](../examples/animation/turntable.kanim)
to `Imports/turntable.kanim` in the project. Import it in Content, or run the
following Lua through MCP or the CLI with save permission.

```lua
local a = {source="Imports/turntable.kanim", path="Content/Turntable.kanim"}
a.revision = kaiju.assets.plan_import(a).revision
return kaiju.assets.import(a)
```

In Stage add **Turntable**, **AnimationPlayer** and **AnimationClip** to
a cube. Choose the asset in **Clip**, set **Name** to **Spin** and set the
player's **Mode** to **loop**. Or run this as a separate script on a blank Stage.

```lua
local s = kaiju.stage.current()
local clip = kaiju.assets.get("Content/Turntable.kanim")
local box = s:create("cube", {name="Display", components={
    turntable={speed=0},
    animationPlayer={Default="Spin", Mode="loop", Speed=1, Autoplay=true},
    animationClip={Name="Spin", Clip=clip.id}
}})
s:save("Display")
return box.id
```

Run `kaiju validate --project DIR` and Play. The cube rises while the component
turns it. At one second, speed reaches zero and the cue reverses the component.
The animation owns position Y and the component's speed. Gameplay controls
rotation. Changing the player's Speed to 2 halves the cycle time.

### Reuse a clip on several objects

Each player has a separate set of names. Put one AnimationClip per entity on
the player or its descendants. Add child entities for additional named clips.
Default selects an alias, with the first clip in hierarchy order as fallback.
Nested players start their own scope. A track or cue with no target, or the
reserved name `self`, addresses the player entity.

For instance, to animate a lid on a child entity, add an AnimationTarget
to the player with **Slot** set to **Lid** and **Target** set to the child.
Select the child with the entity picker. Add more target bindings on
descendants as needed. **Component** optionally requires a specific component
ID on the target during validation. Duplicating a hierarchy remaps internal
entity links. Both copies can share the same clip.

```json
{
  "version": 1, "name": "Open", "duration": 1, "fps": 60,
  "tracks": [
    {"target": "Lid", "property": "rotation", "axis": "x",
     "keys": [{"time": 0, "value": 0, "interpolation": "cubic", "out": 45},
              {"time": 0.8, "value": -90, "in": 0}]}
  ]
}
```

Through Lua, add `animationTarget={Slot="Lid",Target=lid.id}` to the
player's components. Search help for `stage.create.animationPlayer`,
`stage.create.animationClip` or `stage.create.animationTarget`.

### Curve and cue semantics

- All times use seconds. The FPS grid defaults to 60. A key on frame 24 at
  60 FPS has `time=0.4`. Duration is explicit and can include a final hold.
  Keys on each track have unique, increasing times. Values before the first
  key and after the last key hold the nearest endpoint.
- Each transform track addresses one axis of `position`, `rotation` or
  `scale`. Relative mode uses the initial parent-local pose. Position and
  Euler degrees add offsets and scale multiplies. Full turns are preserved.
  Set `"mode":"absolute"` to write a local value directly.
- Component tracks use the stable component ID and field key, with an axis
  for vectors or colors. Values are absolute. Use step for booleans (0 or 1),
  integers and enums. A missing field, ambiguous instance, out-of-range
  curve or invalid cue payload fails validation.
- Interpolation applies to the outgoing segment. Choose `linear` (default),
  `step`, `smooth`, `in`, `out`, `inout`, `auto` or `cubic`. Auto limits
  slopes to preserve monotone segments. Cubic uses Hermite tangents in
  units per second, with `out` on the left key and `in` on the right.
  Use zero slopes for a flat tangent. Named markers are timing metadata.
- Cues run on simulation updates before gameplay Update. A fresh start
  includes time-zero cues. Later ticks exclude departure and include arrival.
  Crossed cues see their sampled pose in travel order. Ties follow file order.
  Loop boundaries dispatch the end before the next start. Use `"reverse":true`
  to also fire on the return leg of ping-pong. A turnaround fires once.
  One advance accepts up to 65,536 crossings. Sampling and seeking never
  invoke a cue or reconstruct prior gameplay effects.

### Control a player

Import `kaijuengine.com/engine_entity_data/engine_entity_data_animation`
as `anim`. On the host thread, call `p := anim.PlayerFor(entity)` and check
for nil. `p.Play("Spin")` restarts the named clip from zero. `p.Pause()` and
`p.Resume()` preserve the clock and direction. `p.Seek(seconds)` and
`p.SetProgress(fraction)` apply a pose and pause. Check returned errors.
Use `p.Progress()`, `p.Time()`, `p.Playing()` and `p.Err()` to monitor playback.

Speed must be positive and at most 1000. StartTime sets the initial offset
for the default clip. Modes are once, loop and pingpong. Pausing retains
ownership. Stop, interruption and normal completion release the channels.
RestoreOnStop and RestoreOnFinish optionally restore the values captured
when playback acquired the channels. Otherwise the last pose remains.
A conflicting player cannot claim an occupied channel. Avoid external
gameplay or physics writes to those same channels.

For procedural setup, `animation.Compile` and `animation.Decode` in
`kaijuengine.com/engine/systems/animation` produce immutable plans.
`plan.Clip()` returns an editable copy. `plan.Sample(trackIndex, seconds)`
and `plan.Crossings` work without a host or GPU. `anim.NewPlayer` accepts
a host, owner, settings, named plans and target entities.

For an instrumented game, use the existing driver operations.

```lua
local g = kaiju.game
g.pause()
g.play{id="Display", clip="Spin"}
g.step(6)
local state = g.timeline{id="Display"}
g.pause_timeline{id="Display"}
g.seek{id="Display", time=0.5}
g.stop_timeline{id="Display"}
return state
```

Omit `clip` from `game.play` to resume. The timeline result includes the
available clip names. Stop is specific to asset-backed players.

## Inline transform timelines

A transform timeline belongs to one stage entity. You can animate position, Euler rotation in degrees and scale independently. Times are seconds. Timelines travel with saved stages, duplicated entities and templates. They play in the game without an MCP connection. If an existing project predates timeline support, upgrade its exported engine sources before building.

## Create a moving platform

Run the [moving platform example](../examples/automation/moving_platform.lua) on a blank stage in a new Kaiju project. The example creates two docks and a platform called Lift, keys its motion, checks the halfway pose and saves the stage when granted permission. The [gameplay check](../examples/automation/check_platform.lua) launches a development build, scrubs the clip and steps the simulation.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$project = Join-Path $env:TEMP ("kaiju-lift-" + [guid]::NewGuid())
& $kaiju "-newproject=$project" -projectname=LiftDemo
& $kaiju run .\docs\examples\automation\moving_platform.lua --project $project --allow-save
& $kaiju render --project $project --stage Lift --time 1 --out top.png
& $kaiju test .\docs\examples\automation\check_platform.lua --project $project --stage Lift --launch
```

The windowless preview needs Vulkan. Use the [Scripting workspace or an attached client](automation.md) to make reversible edits in the live editor. Use the [gameplay guide](automation_mcp.md) to connect to an existing instrumented game.

## Edit and inspect a timeline

Use an entity ID or a unique entity name. This example creates a spinning cube in a blank stage. Its full turn uses the Euler values as supplied, so a rotation from 0 to 360 degrees makes one turn.

```lua
local s = kaiju.stage.current()
local box = s:create("cube", {name="Turntable"})
local a = kaiju.animation
a.create{
    id=box.id, name="Spin", mode="loop", speed=1, autoplay=true,
    keyframes={
        {time=0, rotation=vec3(0,0,0), interpolation="linear"},
        {time=2, rotation=vec3(0,360,0)}
    }
}
a.keyframe{id=box.id,time=1,scale=vec3(2,2,2),interpolation="smooth"}
a.keyframe{id=box.id,time=2,scale=vec3(1,1,1)}
local pose = a.sample{id=box.id,time=1}
assert(pose.rotation[2] == 180)
a.seek{id=box.id,time=1}
return a.get{id=box.id}
```

The first key always stores a complete pose. Creating a timeline fills missing time-zero channels from the entity. A later key only affects the supplied channels. A position-only key between two rotation keys leaves their rotation curve intact. Outgoing interpolation on a keyed channel is `linear` by default. Choose `step` to hold until the next key, or `smooth` for cubic smoothstep. The final key on a channel holds its value through the end of the clip.

| Method on `kaiju.animation` | Effects |
| --- | --- |
| `list{query="Lift*",limit=20}` | List timeline summaries matching an entity or clip name. Both filters are optional. |
| `get{id=key}` | Return name, entity, ID, playback settings, count, duration and keyframes. |
| `create{id=key}` | Start with the entity's current pose. Optional settings include `name`, `mode`, `speed`, `autoplay` and `keyframes`. |
| `set{id=key,duration=4,mode="pingpong"}` | Update settings or replace all keys with `keyframes`. Changing `duration` scales the key times proportionally. |
| `keyframe{id=key,time=1,position=vec3(0,1,0)}` | Add a key or update supplied channels at an existing time. Pass only ID and time to capture the entire current entity pose. |
| `remove_keyframe{id=key,time=1}` | Remove a key. Keep the time-zero key as the initial pose. |
| `sample{id=key,time=1}` | Read a pose without editing. Returned vectors use Lua indices 1, 2 and 3. |
| `seek{id=key,time=1}` | Apply the sampled pose as an undoable stage edit. Fetch a fresh handle with `s:get(key)` to read the updated entity. |
| `delete{id=key}` | Remove the timeline and retain the current entity transform. |
| `clips{id=meshID}` | List embedded mesh animation names, IDs, submesh references, durations, frame counts and joint counts. |

An entity can have one transform timeline with up to 4096 keys between 0 and 86400 seconds. Names are limited to 128 UTF-8 bytes. Each time is unique. `keyframe` updates existing channels at the same time. Keys supplied together are sorted, and duplicate times fail validation. Locked entities remain readable. Failed scripts discard pending timeline edits with the rest of their stage transaction.

Stage `sample` and `seek` operate directly in clip seconds and hold the final pose past the end. Headless `capture` with `time` or CLI `render --time` samples every timeline on a temporary snapshot, including paused and locked entities. Playback speed and looping only affect game simulation.

## Control game playback

The default settings play once at speed 1 on stage load. Positive speeds up to 1000 are supported. `loop` restarts at the end. `pingpong` alternates forward and reverse. Set `autoplay=false` to leave the stage transform as authored until play or seek. An inactive entity pauses advancement. Avoid assigning a dynamic physics controller and a timeline to the same transform.

```lua
local g = kaiju.game
g.pause()
local clip = g.timeline{id="Lift"}
g.seek{id=clip.id,time=clip.duration/2}
g.play{id=clip.id}
g.step(6)
g.pause_timeline{id=clip.id}
return {state=g.timeline{id=clip.id},entity=g.find(clip.id)}
```

`game.timeline` reports the ID, clip name, duration, playhead time, mode, speed and playing state. `game.seek` pauses on the requested clip time, including its exact endpoint. `game.play` resumes or restarts a completed `once` clip. `game.pause_timeline` pauses that clip alone. The global simulation pause overrides playback. Use `game.step` to advance by fixed ticks, then `game.resume` to return to real time. Input recordings include steps and input events. Reissue timeline controls separately before replay.

Transform keyframes are stored in the stage's `TimelineEntityData` binding. The same sampler runs in exported games and in the authoring API. Game code can retrieve the player with `engine_entity_data_tween_transform.TimelineFor(entity)` on the host thread. Embedded skeletal tracks remain part of the source mesh. The `animation` component selects a mesh animation using `MeshId` and `AnimName`. The transform timeline API leaves those bone tracks intact.

Stage, Material Studio and game playback share the skeletal channel sampler.
glTF and GLB imports preserve `STEP`, `LINEAR` and `CUBICSPLINE` translation,
rotation and scale keys. Each channel follows its own key times and holds its
nearest endpoint outside that range. Cubic tangents are derivatives per second.
Rotation splines interpolate the four authored quaternion components and
normalize the resulting rotation.

Use `kaiju.animation.morphs{id=meshID}` to list shape keys even for meshes
without clips. Each entry gives the submesh reference in `mesh`, one-based
`index`, inspector `name` and default `weight`. On the Stage animation
component, set `MeshId` to that reference and edit `MorphWeights` as a list
of `Name` and `Weight` records. With an empty `AnimName`, a morphable mesh
keeps the resting values. Choose a name from `kaiju.animation.clips` to play
the clip. Stage and Play sample animated weights on the same clock as bones,
including step, linear and cubic spline interpolation.

If a mesh was imported before cubic support, reimport the original source to
recover its tangents. Older archives may contain only linear keys or may have
lost the original derivatives. Saving those archives again cannot restore them.
