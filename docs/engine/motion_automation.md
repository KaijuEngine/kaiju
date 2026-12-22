# Produce Motion graphics through MCP

Use [Motion](motion.md) from a headless project or an attached editor. Inspect
`session` first and look for `motion.production`. Search `help` for
`motion.export` to see the exact options. Each session has one private
composition. The same Lua runs in `execute`, `kaiju eval` and `kaiju run`.

For a game asset, use [Motion Content assets](motion.md#motion-content-assets)
with `motion.open{path=...}`, `motion.patch` and `motion.save{path=...}`.
Use [Stage component fields](motion.md#editing-through-mcp) to place it on
a HUD or mesh and change an instance without editing the shared asset.

## Collaborate in Motion FX

Attach to the editor and check for `motion.live` in the session. Read
`motion.current` through MCP inspect to see the open composition, including
unsaved changes. For a new design, build a private version 1 drawing with
`motion.draw`. For a saved asset, open by ID or path. Send it to the workspace
with `motion.preview{time=.8,playing=false}` last in the script. The developer
can now edit it without a save or an import.

For example, try the [Signal composition](../examples/automation/motion-content.lua)
with its final save replaced by `return m.preview{time=1.5,select="heading"}`.
Move the heading in Design and change the accent in the workspace. Keep
the editor open. Run this script in the attached session to give the
underline a faster finish while keeping the new placement and color.

```lua
local m = kaiju.motion
local d = m.current()
assert(not d.proposal)
local timing = m.timing()
assert(timing.tracks.rise.finish == timing.moments.impact)
local box = m.bounds{id="heading",time=.8}
assert(box.visible)
local change = m.patch{revision=d.draftRevision,edits={
    {op="track.update",id="sweep",values={ease="outExpo"}}
}}
assert(m.validate{times={.3,.5,.8,1.5}}.valid)
return change
```

In `execute`, `motion.current()` copies the editor source into the session's
private draft. Its playhead starts paused at the sampled editor time.
Subsequent `motion.inspect()` calls read the private copy. Calling
`motion.current()` again starts over from the live document. An MCP inspect
query has no side effects. Use `motion.bounds{point={480,245},time=.8}` for
the topmost hit in logical canvas coordinates.
Use `motion.timing()` to inspect resolved track start and finish times,
per-unit duration, spread, relative key times and named moments and events.

For a version 1 document with a procedural script, use
`m.freeze{revision=m.inspect().draftRevision,time=.5}` only when a static
conversion is wanted. Omit `time` to sample the private playhead. This
replaces the script and seed with editable shapes at that instant. Authored
shapes, bindings and animation tracks remain live. One private undo restores
the script. Compare the frame before publishing the edit to Motion FX.

Compare the snapshot and draft using the MCP capture tool.

```json
{"target":"motion","against":"current","times":[0.3,0.5,0.8],"width":1440,"height":540}
```

The first row shows the snapshot taken by `motion.current()`. The second
shows the same times on the draft, with per-frame RGBA error in the
response. Use up to eight pairs. A normal `motion` capture shows the private
artwork without workspace overlays. After publishing, capture `editor` to
see native controls, selection and review state.

Queue `return kaiju.motion.preview{propose=true,time=.5}` to offer the change
for review. The developer can compare Before and After, then accept or
discard. Direct `motion.preview{}` applies a reviewed edit to the current
asset as one undo step. Both operations leave disk untouched.

Use `motion.workspace` for live controls. A script can also select a group,
enter a scope, switch editing mode, frame a shape, toggle locks or isolation,
seek, play, loop, undo, redo or review a proposal. Use `panel="inputs"`,
`allTracks=true` and `pan={20,0}` to set the panel, expand the track list and
offset the view in UI pixels. During review, `motion.current()` returns the
original `drawing` and separate `proposedDrawing`. Search `help` for
`motion.workspace` for exact options. Queue a control last and read
`action` after commit. For example, while the proposal is pending:

```lua
local m = kaiju.motion
local d = m.current()
assert(d.proposal)
return m.workspace{editorRevision=d.editorRevision,review="before"}
```

Each revision protects a different edit.

| Field | Use |
| --- | --- |
| `draftRevision` | Private patch, undo or redo |
| `editorRevision` | Live controls and the implicit guard on publication |
| `revision` | Existing Content file on disk |

On a conflict, read the latest workspace with `motion.current()` and
reconsider the specific edits. A save of an open asset checks the live
draft and disk baseline. After acceptance and with save permission, use
the latest source. Choose an unused Content path for an untitled design.

```lua
local m = kaiju.motion
local d = m.current()
assert(not d.proposal)
if d.id == "" then return m.save{path="Content/Motion/Signal.kmotion"} end
return m.save{path=d.path,revision=d.revision}
```

Reopen the returned `action.id` in a fresh session and compare the same
times. The remaining examples use standalone names and leave Content untouched.

## Save and edit a composition

### Live artist controls

For the hands-on [rectangle lesson](../editor/motion_fx.md#move-your-first-rectangle),
use these two **separate** execute calls with Motion FX open. Replace
`rect1` with the live rectangle ID. The first pauses at one second and turns
on Auto Key. The second writes a position key at that playhead. Both edit
the live workspace immediately. For a proposed change, patch the private
document and use the review flow above.

~~~lua
local m = kaiju.motion
local d = m.current()
return m.workspace{editorRevision=d.editorRevision,select="rect1",time=1,autoKey=true}
~~~

~~~lua
local m = kaiju.motion
local d = m.current()
assert(d.autoKey and d.time==1 and d.selection[1]=="rect1")
return m.workspace{editorRevision=d.editorRevision,
    keyAt={id="rect1",property="position",value={736,270}}}
~~~

Queue a single editing command last, always with a fresh `editorRevision`.
After another collaborator changes the selection or paused time, check
the new target and pose before retrying. Read `m.current()` after commit.
The same key can now be edited by the artist in **X** and **Y**.

| Workspace option | Effect |
| --- | --- |
| `tutorial="start",lesson="move"` | Highlight the first lesson. Also supports `type`, `sync`, `reuse`, `review`. Read `tutorial.instruction` and use `next`, `back` or `close`. |
| `track="rise",key=2` | Select and seek to a one-based key. Use `moment="Impact"` or `event="ding"` to seek to a marker. |
| `keyAt={track="rise"}` | Sample at the playhead. Include `value` to supply a new value. A new channel keyed after zero preserves the initial pose. |
| `unlinkKey={track="rise",key=2}` | Explicitly replace time and value bindings with their resolved defaults. |
| `animate="pop"` | Add editable tracks to the selection. Other presets are `move`, `fade`, `scale`, `rotate`, `slideIn` and `slideOut`. |
| `detail="commands",detailIndex=2` | Show a path command. Also supports `path` for a follow route, `fill`, `stroke`, `background`, `glow`, `shadow`, `glyphs`, `clip`, `uv`, `overrides` and `""` to close. Use `inputPage=1` for exposed parameters. |
| `timelineStart=0,timelineSpan=2,timelineScroll=0` | Set seconds visible and scroll by lanes. In all-tracks mode use `collapse="rect1"` or `expand="rect1"`. |
| `reparent={id="rect1",parent="card"}` | Move into a group. An empty parent moves to root. Use `ungroup=true` on a selected group when its transform can be preserved. |
| `review="changes"` | Show the structured `proposalChanges` list. Use `review="canvas"` to return. Linked Motion source changes invalidate publication and acceptance. A stale proposal can still be discarded. |
| `output="open"` | Show Output. Read `d.output.busy`, `completed`, `frames` and `status`. Use `output="cancel"` for the artist's active job or `output="close"` when idle. MCP exports use the save-authorized operations below. |

### Standalone files

Run this script with save permission. In a headless session that means
`--allow-save` and an available project writer lock. If the project is
open, attach to the editor with its save grant enabled.

```lua
local m = kaiju.motion
m.draw{
    width=640, height=360, duration=2, parameters={goal=560},
    shapes={{id="dot", type="circle", radius=24, x=80, y=180, fill="#65E1BC"}},
    tracks={{target="dot", property="x", from=80, to="$goal",
             duration=2, ease="inOutCubic"}}
}
local check = m.validate{times={0, .5, 1, 1.5, 2}}
if not check.valid then return check.frames end
return m.save{name="Transfer"}
```

Check `action.path` and `action.revision` after commit. The project file
`Motion/Transfer.motion.json` stores the original drawing, numeric bindings,
tracks and procedural source. The playhead belongs to the session. Project
textures remain references. Files under `Motion/` stay outside the Content
importer. Use a name of 1–128 ASCII letters, digits, hyphens or underscores.

Open the saved document, adjust the goal and add a caption. Use the revision
returned by `open` for an update. A stale revision fails, preserving the
newer file. Omit the revision and choose another name to save a copy.

```lua
local m = kaiju.motion
local source = m.open{name="Transfer"}
m.set{parameters={goal=480}}
local d = m.inspect().drawing
table.insert(d.shapes, {id="caption", type="text", text="Transfer",
                       x=320, y=260, size=32})
m.draw(d)
return m.save{name="Transfer", revision=source.revision}
```

Edit, reorder or remove entries in `d.shapes`, group children or `d.tracks`
and resubmit with `draw`. Remove references to deleted IDs too. Use `animate`
to append a track directly. Each successful `draw` or `open` starts at zero.

## Check frames

Use `m.profile{times={0,.5,1},width=640,height=360}` for the same validation
plus `animated` and `procedural` flags and per-frame `cpuMs`, `triangles`
and `batches`. CPU times include loading and rasterization. Batches are
estimates from the compiled triangles. Neither measures GPU time.

`motion.validate` runs the CPU renderer at up to 16 nonnegative timestamps.
By default it checks the first, middle and final poses, or just zero for
a still. Supply `width` and `height` to check the planned output size.
Inspect `valid`, `frames[].time` and any `frames[].error` for procedural,
asset or rasterization failures. The report also includes the dimensions,
duration and track count. This checks the selected frames only.

Use `motion.sample{time=1}` to inspect named objects. Request a PNG through
the `capture` tool with `{"target":"motion","time":1}`, or a contact sheet
with `{"target":"motion","times":[0,0.5,1,1.5],"columns":2,"width":1280,"height":720}`.
Sheet dimensions apply to the whole image. Use JSON numbers in `times`.
Explicit times in `motion.sample`, capture, validation and export are
absolute seconds. They can extend beyond the duration. Loop and ping-pong
affect playback only. Omitting the time in sample or capture uses the current
playhead. Only `motion.seek` changes the playhead to a clamped time.

Sampled paths report `trimStart` and `trimEnd` as fractions of the original
path, including any authored trim. Use `motion.sample{time=1,glyphs=true}`
for the `glyphs` array on each named text shape. Each entry contains `x`, `y`,
`width`, `height` and `opacity`. Bounds include group and glyph transforms
in logical canvas units before clipping. Review a capture for visible ink.

## Export

Queue one save or export last in a successful script, separately from Stage
edits. Use a fresh destination for every export. With a one-shot CLI command,
open or draw the composition in that same script.

```lua
local m = kaiju.motion
m.open{name="Transfer"}
return m.export{name="Transfer.mp4", width=1280, height=720, fps=30, frames=60}
```

| Options | Result under `Motion/` |
| --- | --- |
| `{name="mid.png", time=1}` | One transparent PNG |
| `{name="poses", fps=12, frames=24}` | Numbered PNGs starting at `poses/000000.png` |
| `{name="clip.webm", fps=30, frames=60}` | VP9 video |
| `{name="clip.mp4", fps=30, frames=60}` | H.264 video |

Samples start at `time` (default zero) and advance by `1/fps` seconds.
The example ends at 59/30 seconds. Dimensions default to the logical size
scaled down to fit 4096 pixels per edge. Video needs even dimensions and
FFmpeg on PATH or in `KAIJU_FFMPEG`. Transparency composites over black
in video. See [Go export](motion_export.md) for budgets and format details.

By default multi-frame export runs synchronously on the session worker for up to
30 minutes, subject to the client’s own timeout. The editor can continue
rendering. Wait for `action.path`, `action.width`, `action.height`,
`action.frames`, `action.fps` and `action.time` before consuming the output.
In-progress files can be visible. A failed or cancelled export attempts to
remove only the newly created output. A script error before commit writes
nothing. Keep the session connected until the result arrives.

## Monitor an export

In a persistent MCP session with `motion.jobs`, set `async=true` in the
export options. The committed reply contains `action.jobId`. The worker
owns a separate canvas compiled from the submitted drawing. Project images
remain asset references. Keep the session open and avoid changing those
assets or switching projects while it renders.

Inspect `motion.status` with `params.jobId` from a later request. Read
`completed` and `frames` for progress. A completed frame has been written
to a PNG or sent to the video encoder. Wait for `state="succeeded"` before
consuming the file. The other states are `running`, `cancelling`,
`finalizing`, `cancelled` and `failed`. Check `error` for diagnostics.

Use `kaiju.motion.cancel{jobId=id}` last in a separate script to cancel
while running. Cancellation needs save permission. Closing the session
cancels active jobs and waits for cleanup. A finalizing job has already
passed its commit check. Each session runs one export job at a time, keeps
the last 32 job records and limits each worker to 30 minutes.

With `motion.review`, [discover outputs and review the encoded video](motion_review.md)
using `motion.list`, `motion.probe` and the `motion_review` capture target.
