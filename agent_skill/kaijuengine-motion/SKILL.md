---
name: kaijuengine-motion
description: Create, preview and export Kaiju Motion screen graphics, animated charts, titles and presentations using Go or the Kaiju Lua and MCP APIs. For Stage object animation use kaijuengine-automation.
---

# Kaiju Motion

## Choose the source

When attached with `motion.live`, inspect `motion.current` for an open
Motion FX asset. For [collaborative editing](../../docs/engine/motion_automation.md#collaborate-in-motion-fx),
start the edit in `execute` with `local m=kaiju.motion; local d=m.current()`.
This copies the artist's unsaved revision. Preserve locks and bindings. Use
`m.patch{revision=d.draftRevision,edits=...}` for targeted changes. Review
`motion.bounds` and capture `target="motion",against="current",times=[...]`
for up to eight matching before/after pairs. Keep edits private until
requested. Use `m.preview{propose=true}` last to offer an artist review,
or `m.preview{}` for an authorized direct publication. Use `motion.workspace`
with the current `editorRevision` for live controls. On conflict, refresh
and re-evaluate the edits. Saving Content requires separate authorization.

For direct [live controls](../../docs/engine/motion_automation.md#live-artist-controls),
read the selection, paused time and `autoKey` before keying. Refresh
`editorRevision` between commands. Use `keyAt` for a pose or a sampled
key, `animate` for presets, and `detail` to show an artist a specific
field. Inspect `proposalChanges` and `previewError` during review. Keep
bindings unless explicitly asked to unlink them. For interactive guidance
use `tutorial="start",lesson="move"`. Use `m.profile{times={0,.5,1}}`
for CPU frame cost and estimated batches.

For a game asset with `motion.content`, use a version 1 drawing with stable
shape and track IDs. See [Signal](../../docs/examples/automation/motion-content.lua).
Inspect the private draft before editing. Use `motion.open{path=...}` or
`motion.open{id=...}` for a saved Content asset, `motion.patch` with the
current `draftRevision` for atomic edits, then validate and capture.
With permission, save last using `motion.save{path="Content/Intro.kmotion"}`
for a new asset. To update, include its saved `revision`. Verify by reopening.
Use `stage.create.motion` for screen playback. For in-world playback attach
`components.motion` to an entity with a mesh and material. Set `Output="texture"`,
`Width`, `Height` and the zero-based `Slot`. Read the current instance
`Parameters` before changing its overrides. Preserve unrelated values and
remove only the keys that should inherit asset defaults. Verify the preview
in Stage Details and the shaded result in Play. Prefer declarative tracks
for editable graphics. Keep standalone outputs under `Motion/`.

For an editable, portable composition keep the table passed to
`kaiju.motion.draw` as the source. It maps to a Go `motiondoc.Document`.
Use a persistent session to iterate. A one-shot CLI invocation needs the
draw or open call in the same script as the operation.

For game assets use [motiondoc.NewPlayback](../../docs/engine/motion.md#play-from-go)
or the Stage component's `PlaybackFor(entity)`. Use `Set` for runtime instance
updates and `OnEvent` for markers. Seeking is silent. Close caller-owned
players on teardown. For code-driven graphics use `motion.New(w,h)` and `c.DrawAt(host,t)` on the
host thread. Keep the canvas across frames and close it on teardown.
Go callbacks and live 3D backgrounds stay in the application. A headless
export includes just the canvas. Capture the running renderer for a composite.

## Compose and check

With MCP inspect `{"query":"session"}` first. Check the project and the
capabilities `motion`, `motion.animation`, `motion.production`, `motion.jobs` and `motion.review`. Search
`help` for the needed operation. Send Lua through `execute`. For example:

```lua
local m = kaiju.motion
m.draw{
    width=960, height=540, duration=2, parameters={endX=840},
    shapes={
        {type="line",x=120,y=270,x2=840,y2=270,stroke="#405060",strokeWidth=4},
        {id="tip",type="circle",x=120,y=270,radius=18,fill="#FF6030"}
    },
    tracks={{target="tip",property="x",from=120,to="$endX",
             duration=2,ease="inOutCubic"}}
}
assert(m.sample{time=1}.objects.tip.x==480)
return m.validate{times={0,1,2}}
```

Use logical pixels from the top left, clockwise degrees and seconds. Group
related shapes for shared transforms. Give track targets stable unique IDs.
Use `m.measure` for text and `m.path` for arc-length points. For procedural
work derive shapes from absolute `time`, `parameters` and a fixed seed in
the drawing's Lua `script`. The frame VM returns shapes and cannot call MCP.

Read the validation result including any frame errors. Request a sheet with
`capture` and `{"target":"motion","times":[0,0.5,1,1.5],"columns":2,"width":1280,"height":720}`.
Inspect the actual output at transitions, maximum text extents and the final
visible frame. Compare a full-size capture at a single `time` for small labels,
alpha and clipping. Omit the background to preserve transparency in PNGs.

Use numeric seconds in `times`. An explicit time in sample, capture,
validation or export is absolute, even beyond the clip duration. For a
clamped pose seek first, then capture without a time. Inspect animated
`trimStart` and `trimEnd` and request `m.sample{time=t,glyphs=true}` for
logical glyph bounds before clipping.

## Revise and deliver

- Read `m.inspect().drawing` before revising a composition. Use `m.set`
  for declared numbers, `m.animate` to append a track, or edit the table
  and resubmit with `draw`. Redrawing resets the player.
- For authorized writes use the save grant. Queue one write last per script.
  Use `m.save{name="Intro"}` for a new file. Reopen with
  `local saved=m.open{name="Intro"}` and pass `revision=saved.revision`
  to update it after editing. Reopen and compare a representative time.
- For video use a fresh name, even dimensions and FFmpeg. For example,
  `m.export{name="Intro.mp4",width=1280,height=720,frames=60,fps=30}`
  samples 0 through 59/30 seconds. Omit the extension for numbered PNGs.
  A still uses `m.export{name="Pose.png",time=1}`. Check the returned
  `action.path` under the project and verify the encoded frames and timing.
- For a long export set `async=true` in a persistent session. Poll
  `motion.status` using `params.jobId` from `action.jobId` until the job succeeds, fails or is cancelled.
  Read `completed`, `frames` and `error`. Keep the connection open and use
  `m.cancel{jobId=id}` to cancel. One job can run per session.
- Find saved compositions and outputs with `m.list()`. Probe encoded frames
  with `m.probe{name="Intro.mp4"}`. Review the file with
  `{"target":"motion_review","name":"Intro.mp4","times":[0,0.5,1,1.9],"columns":2,"width":1280,"height":720}`.
  Times start at zero in the exported video. The last valid frame starts at
  `(frames-1)/fps`. These checks require FFprobe and FFmpeg.

In the checkout see the [drawing guide](../../docs/engine/motion.md),
[automation guide](../../docs/engine/motion_automation.md) and
[six-shot example](../../docs/examples/automation/motion-showcase.lua).
