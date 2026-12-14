# Direct and compare particle effects

Start with an open VFX preview. Ask your agent to make three versions of
a spell, keep the same camera and playhead, and show a sheet before
publishing any changes. The agent can use the Lua API or the MCP
`capture` tool. Both use the same controls.

For a first run, open a fresh editor workspace and run the
[direction example](../examples/automation/vfx-direction.lua). It opens
Arcane Charge as an unsaved draft. The second script compares a private
variation with the open draft. Neither saves an asset.

```powershell
& $kaiju run docs/examples/automation/vfx-direction.lua --attach --out views.png
& $kaiju run docs/examples/automation/vfx-optimize.lua --attach --out candidates.png
```

For a project without an editor, replace `--attach` with
`--project $project` for the direction example. A one-shot headless
session forgets the preview when it exits. Run both examples in the same
persistent session to compare candidates. Inspect `session` for
`vfx.direction` and `vfx.live`.

## Compare the same moment

```lua
local f = kaiju.vfx
local current = f.current()
kaiju.render.capture{
    target="vfx", time=2.2, width=1440, height=480, columns=3,
    autoFrame=true, studio="night", pitch=-22, yaw=18,
    shots={
        {label="Original"},
        {label="Violet", parameters={charge=1.4, tint={0.78,0.25,1,1}}},
        {label="In daylight", studio="day", exposure=0.8}
    }
}
return current.revision
```

The capture borrows the editor viewport and uses separate playback.
Temporary overrides leave the source and its undo history alone. The PNG
contains clean cells. Read `capture.frames` in row-major order for labels,
sample times, visibility, and `rmse` against the first cell. The error is
the root mean square of the differences in premultiplied RGBA channels,
divided by 255. Background pixels count. Keep framing, backdrop and
exposure consistent for cost comparisons. Check small features by eye.

* Supply 1–16 `shots` in place of `times`. Options at the top apply to
  every cell. Override `time`, `variation`, `parameters`, `moving`, `trigger`,
  `layer` or `solo`, `yaw`, `pitch`, `studio`, `exposure` or `overdraw` per
  cell. In the editor you can also vary `qualityPercent` and `resolution`.
  Use explicit parameters to match an artist's overrides across variations.
* Choose yaw in ±360 degrees and pitch in ±89 degrees. Use negative pitch
  to look down. Backdrops are `night`, `studio`, `day` and `black`. Exposure
  runs from 0.01 to 16. Black hides the editor grid and floor.
* `autoFrame=true` samples the union of all visible sprite bounds on the
  seeded CPU replay, excluding light radii. This is an estimate for GPU
  motion, camera-dependent depth, wind, project meshes, post effects and
  procedural shading. Include peak and tail times for moving effects.
  `f.bounds{times={0.6,1.2}}` returns the summed instance count and, for
  nonempty samples, `min`, `max`, `lookAt` and `span`. For a locked camera
  use explicit `lookAt` and `span` in place of automatic framing. Span
  means bounding diameter in the perspective editor and vertical extent
  in the orthographic CPU diagnostic.
* Captures are limited to 2048 pixels on either side of the entire sheet.
  The live renderer samples the current viewport. Enlarge the viewport
  before capturing to resolve fine features.

## Fit a budget

Use [the optimization script](../examples/automation/vfx-optimize.lua)
as a starting point. `f.optimize` changes one continuously emitting
layer in the script-local draft. It tests eight rates from the authored
rate down to 25%. For each rate it replays the whole effect at the same
ticks and counts expanded render instances, excluding lights and
distortion. Set `maxInstances` for a hard limit on the sampled peak.
`maxError` defaults to 0.15 and limits the worst relative RGBA difference
across the 160×160 CPU images, normalized by the reference image's
signal. Compare the returned `trials`. If no candidate improves the
peak within both limits, the draft is unchanged.

Changing a rate can move many individual sparks. Inspect the result in
motion, especially if you allow a larger error. The CPU diagnostic omits
scene depth, project textures, cinematic shading, volumes and post effects.
Use `f.variation{name="Fewer fireflies"}` to keep a candidate private and
`f.preview{variation="Fewer fireflies"}` in a later script to apply it.
Use `f.discard{name="Fewer fireflies"}` to release the name.

For a live comparison add `profileFrames=30, gpuBudgetMs=2, maxError=0.025`
to the capture request. The error here is the displayed-image RMSE
described above and defaults to 0.1. The response reports `matched` and,
when successful, `recommendedShot` (one-based) and `gpuFrameMs`. The
fastest qualifying median wins, including the original. Captures with
dropped pass queries are excluded. Selection leaves the preview unchanged.

To investigate expensive layers, use `profileFrames` without a budget.

```lua
kaiju.render.capture{
    target="vfx", time=2.2, autoFrame=true, profileFrames=24,
    shots={{label="Complete",solo={}}, {layer="Fireflies"}, {overdraw=true}}
}
```

Read each frame's `gpu.frame` and `gpu.passes` p50 and p95 in nanoseconds.
These are completed Vulkan timestamps for the entire editor with the pose
held still. Solo changes visibility. Shared passes, other views and the
editor UI still contribute. Use 1–120 samples per cell on timestamp-capable
devices. Measure animated gameplay separately for simulation cost.

## Bake a loop

Run [the atlas example](../examples/automation/vfx-flipbook.lua) in a
fresh workspace with `--out arcane.png`. It samples 16 frames at 16 fps
into a 4×4 grid with 256-pixel cells. Use `appearance.flipbook` with
`columns=4` and `rows=4` on the consuming layer. A one-second particle
will play the atlas once. Use additive blending for this black-backed
atlas. Headless captures also accept `transparent=true` when studio and
overdraw are omitted. Their alpha is estimated from sprite coverage and
emissive intensity.

`flipbook={start=2,duration=1,frames=16,blend=4}` samples from the start
up to, but excluding, the end. The last four cells crossfade toward
the four frames immediately preceding the start. This softens the seam
of a sustained effect. Leave `blend` at zero for an already periodic
animation or a one-shot burst. Verify the wrap visually.

Use 2–16 frames, at least one tick per frame, a grid with no empty cells
and dimensions divisible by the grid. Allow enough pre-roll for the
blend, up to half the frames. The result includes grid dimensions,
cell size, fps and duration in `capture.flipbook`.
