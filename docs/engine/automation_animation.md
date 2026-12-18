# Author and test animation

## Coordinate a scene

Use [Animation](../editor/animation.md) or `kaiju.animation.save_sequence`
to author a [typed sequence](sequence.md). The sequence is a component on
its controller. It can coexist with a transform timeline if each animated
property has one owner.

```lua
local s = kaiju.stage.current()
local actor = s:create("entity", {name="Actor"})
local shot = s:create("entity", {name="Arrival"})
local a = kaiju.animation
a.save_sequence{id=shot.id, document={
    root="intro", autoplay=true,
    clips={{id="intro",name="Entrance",duration=1,speed=1,mode="once",
        tracks={
            {target=actor.id,property="transform.position",keys={
                {time=0,value={-6,0,0},interpolation="smooth"},
                {time=1,value={-2,0,0}}}},
            {property="event",keys={{time=1,value="arrived"}}}
        }}}
}}
local pose = a.sample_sequence{id=shot.id,time=.5}
assert(pose[1].value[1] == -4)
s:save("Arrival")
```

Use `a.sequence{id=shot.id}` to inspect the whole document. Pass the edited
document back to `save_sequence` to replace it in one undoable edit.
`a.remove_sequence{id=shot.id}` removes only the controller's sequence.
Saving the Stage to disk requires save permission. Targets inside a sequence
use stable Stage IDs. Use `["in"]` for the incoming Bézier control point in Lua.
The full example lives in `src/integration_testing/testdata/scene2d/sequence.lua`.

In Play, `game.timeline`, `game.seek`, `game.play` and `game.pause_timeline`
accept `kind="sequence"`, `"timeline"` or `"sprite"` in that default priority.
For sequences, inspect `samples`, `eventCount`, `lastEvent` and any `error`.
Frame clips expose `frame`. Seeking pauses and never dispatches cues.
Use `game.step` with the global simulation paused to check playback in fixed ticks.

## Transform timelines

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

If a mesh was imported before cubic support, reimport the original source to
recover its tangents. Older archives may contain only linear keys or may have
lost the original derivatives. Saving those archives again cannot restore them.
