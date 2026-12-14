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

Variations inherit the preview's trigger and source motion. Pass `trigger=""` or
`moving=false` to clear either input for a capture. If a variation lacks the
selected trigger, choose one supported by both effects or clear it explicitly.

The live editor reads the completed Vulkan perspective view for each requested
tick. A missing or fully transparent viewport is retried for up to two more
frames. If it remains unavailable, capture returns an error so the comparison
cannot score a blank frame. An opaque black studio before the first particle
appears is a valid frame.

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

Supply increasing `times` and an optional `maxMotionError` from 0 to 1 to
limit changes in motion as well. The optimizer reports each trial's
`motionError` when there are at least two increasing times. This uses the
same signed frame differences as the sequence comparison below. A locked
layer must be unlocked before optimizing.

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

## Review a sequence

Check `kaiju.supports("vfx.temporal")`. In either session the measurement
uses the actual PNG cells returned by the capture, including compositing,
resampling and, for a flipbook, the final crossfade. An attached editor
measures its Vulkan viewport. A headless session measures its CPU diagnostic.

```lua
kaiju.render.capture{
    target="vfx", autoFrame=true, columns=4, width=960, height=480,
    times={1.00,1.05,1.10,1.15,1.20,1.25,1.30,1.35},
    temporal={loop=true}
}
```

Use 2–16 increasing times on distinct 60 Hz ticks. Prefer even spacing.
For a loop, stop one sample before the end to avoid a duplicate first
frame. Set `loop=true` to include the last-to-first transition. This is
the default when combining `temporal={}` with `flipbook`.

Read `capture.temporal` to find the samples worth inspecting.

* `samples` gives each time, mean displayed `brightness`, signed
  `brightnessDelta`, incoming `change` and `flicker`. Brightness uses
  Rec. 709 weights on the displayed RGB values, with no HDR reconstruction.
* `maxChange` and `worstTime` locate the largest adjacent RGBA RMS difference.
  For loops compare `seamChange` with `meanChange`, which excludes the seam.
  All change values include the background and range from 0 to 1.
* `maxFlicker` and `flickerTime` locate a single-sample peak or dip.
  Each channel contributes its distance outside the range of its two
  neighbors, combined as RMS over the frame. Monotonic fades contribute
  zero. This needs at least three samples. Fast sparks and intentional
  flashes can also score highly. Inspect adjacent frames before editing.

To compare a named variation, add `compare="Mobile"` inside `temporal`
with `times`. The PNG stacks the original sequence above the candidate
using the same framing. Let the tool choose the columns or choose a divisor
of the sample count. The height must divide evenly into the combined rows.
Provide explicit
`parameters`, `trigger` and `solo` to keep overrides consistent. The
variation has its own `capture.comparison.temporal` report.

In `capture.comparison.difference`, `maxError` measures the largest aligned
frame RMSE. `maxMotionError` compares signed changes between the same
adjacent frames, dividing by 510 to give 1 for fully opposite transitions.
`worstFrame` and `worstTransition` are one-based indices within a single
sequence, with a transition indexed by its destination. These metrics
measure sampled changes in pixels. They cannot detect an event between
samples. Use a tighter sequence around any suspect time.

## Bake for a platform

Use the [temporal comparison example](../examples/automation/vfx-temporal.lua)
after opening Arcane Charge. It takes the current draft, bakes a mobile
copy, stores it in the private variation named Mobile and captures the
original and copy at six matching times. The artist's preview stays open.
Run `kaiju.vfx.discard{name="Mobile"}` before reusing the same name.

To save a reviewed variation separately, run this in the same session with
save permission and a fresh destination.

```lua
local f = kaiju.vfx
f.open{variation="Mobile"}
f.save{path="Content/ArcaneMobile.vfx"}
```

From Go use `vfx.BakePlatform(master, "mobile")`. From `src` run
`go run ./tools/vfxcheck -library -platform handheld arcane-charge` to print
a validated editable source. Substitute a file path and remove `-library`
to derive a variant of a project asset. Start each profile from the master
because baking again multiplies reductions.

| Profile | Background | Normal | High | Critical |
|---|---:|---:|---:|---:|
| desktop | 100% | 100% | 100% | 100% |
| handheld | 50% | 75% | 87.5% | 100% |
| mobile | 25% | 50% | 75% | 100% |

These are starting densities for continuous rates and bursts of at least
four particles. Counts round up. Very small emitters, sparse one-shots,
lights, locked layers, critical layers and their upstream event producers
retain detail. Layer overrides preserve recipe links, marker references,
groups, seeds, parameter bindings and project assets. Event and distance
budgets stay intact. Other reservations can shrink toward the calculated
scheduled peak. Baked sources do not switch automatically at runtime.
Choose the reviewed asset in the target build. Check quality, dropped
births and timing on the device before shipping.
