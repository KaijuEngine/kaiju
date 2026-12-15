# Material quality and baking

Open **Materials → Explore → Performance** to see the compiled graph alongside
[Studio's GPU measurements](../editor/material_studio.md). The static report
counts optimized operations by stage. Click an operation to jump to its authoring
node. Turn on **IR cost overlay** to display counts in both Graph and Layers.
Shared work is charged once to the first compiler origin. A zero can indicate a
shared value, a folded expression or unreachable work.

**Instance bytes** includes the model matrix and the host record for parameter
overrides. **Texture bytes** estimates residency for each storage format including the complete
mip chain. Sampling traffic assumes one uncompressed read per nearest sample or
four per bilinear sample before caching. Vertex and fragment invocations occur
at different rates. Use the frame profiler to assess actual performance.
Compiled byte sizes are available for an unchanged, saved program.

## Measure a layer on the GPU

In **Explore → Performance**, choose 30, 60, 120 or 240 frames. Select
an active layer under **Bypass layer** and choose **Measure with and without
layer**. The first run uses the complete stack. The second replays the
same frozen view with that layer bypassed. Soloed layers keep all other
muted effects silent. Neither run edits the material. Choose **None** to
measure just the full view.

The timing panel shows the GPU, resolution, shader time, completed frames
and a list of passes ordered by median duration. Each run starts collecting
timestamp samples **after** 12 warmup frames. A pass can appear several times
in one frame or be absent in others. Its sample count covers individual
occurrences. Passes overlap, so adding their medians can overstate frame time.

Use the same operation from an automation session with a saved project open.

```lua
local m = kaiju.material
local d = m.create{preset="toon-glass"}
local p = m.gpu_profile{revision=d.revision, mesh="bottle", time=0.5,
                        width=960, height=540, frames=60,
                        withoutLayer="layer.highlight"}
return {timing=p, estimates=m.profile{}}
```

`frames` accepts 1–240, default 30. Check `supported`, `frames` against
`requestedFrames`, `droppedPasses` and `skipped`. An unavailable device
timer supplies a `reason`. With a paired run, `comparison.bypassed` holds
the second report. When both views have comparable timestamps,
`comparison.change.medianMS` and `p95MS` are the second view minus the
original. A negative change means the second view ran faster. This includes
changes downstream of the layer and compiler pruning. Lighting, the ground
and composition all contribute to the view. The measured change can be
negative or positive even when an edit reduces the static instruction count.

`madMS` is the median absolute deviation from the median. The
`withinSpread` flag marks a median change no larger than the sum of both
deviations. Repeat measurements under stable GPU load before acting on a
small difference. This flag gives a rough indication of timing noise.

## Compare an alternative

1. Open **Explore → Quality**. Pick Desktop, Handheld or Mobile. Adjust the
   material's operation, sample, texture memory and instance limits. Save
   changes to the master before generating the final alternative.
2. Choose **Find cheaper alternative** or select a recipe and choose
   **Generate and compare**. The master stays
   on the left. Inspect the candidate on the right. Adjust resolution or
   the recipe to generate another option. Choose a frame count and click
   **Measure visual and GPU changes** to compare the two 640 × 360 replays.
   The images and timing results come from the same workers. The difference
   image compares displayed RGB. Timing changes use candidate minus source.
3. Choose a new path under `Content/` and click **Publish as new asset**.
   Publication creates an editable material and its PNG or KTX textures. A path
   conflict aborts publication without replacing existing files.
4. On the master, choose **Approve published material**, select the candidate
   for the requested profile and save the master.
5. Under **Settings → General → Material quality**, enter `Desktop`,
   `Handheld` or `Mobile` for release packaging. Leave the field blank to
   ship the authored versions. Materials without an approval for the chosen
   profile use their authored programs.

| Recipe | Inputs |
| --- | --- |
| `uv` | Choose a scalar, vector, color, UV, position or normal wire in the root graph. Supply the IDs of numeric parameters whose current values should be frozen. |
| `lut` | Choose an output wire and an upstream scalar axis. Values from 0 through 1 index a one-dimensional lookup table. The axis itself can depend on view or lighting. |
| `pack` | Enter two to four scalar channel node IDs in RGBA order. Source samples must use the same UV wire, resolution and filter. |
| `resize` | Pick a raw data texture and reduce one or both dimensions. Channels are averaged independently. |
| `optional` | Choose an enabled layer to omit. Its control slots remain available in the instance layout. |

The automatic search tries up to eight independent edits. It considers two
groups of matching raw channels, half resolution for the two largest eligible
data textures and up to four enabled layers from the top of the stack. It
skips painted textures, masked layers and sculpted lighting. Solo mode prevents
layer removal. Automatic texture edits use Studio's straight-alpha data
textures with up to 2048 pixels per side and at most one megapixel for packing.
Locks and gameplay bindings still apply. Freezing inputs requires an explicit
recipe.

The search prioritizes reducing profile overruns, then fractional savings in
operations, samples and memory. It rejects increases in these costs, sampler
count, sampling traffic or instance size. Review the chosen recipe and the
visual difference before publishing. A cheaper candidate may still exceed a
budget. If no compatible improvement is found, the draft stays unchanged.

## Bake a textured surface or an animation

Select **uv** and a **Wire** in **Explore → Quality**. Studio compiles that
wire and its upstream functions for Vulkan compute. Texture reads use mip
zero unless the graph specifies a level. Keep gameplay parameters, the camera,
scene reads, screen derivatives and lighting outside the baked region. The
result replaces just the chosen wire, so downstream effects can stay live.

- Use **Bake mesh inputs** for positions, normals or vertex colors. Select
  the intended preview mesh first. Studio interpolates the primary UV set
  at an identity model transform. The first triangle owns overlapping
  texels. **Padding (px)** extends each island into empty space by copying
  the nearest covered texel within a radius of 0–32 pixels. The default is
  two pixels. Use zero to clear all uncovered pixels. Padding stays inside
  each frame. Meshes are limited to 524,288 triangles.
- **Mesh pose** defaults to the rest pose. On a rigged project mesh, choose
  a clip to bake skinned positions or normals. **Use audition pose** copies
  the current clip, time, loop and root motion settings into a snapshot.
  Switch to **Flipbook** to sample a sequence from that point. Both clip
  and shader use the same source clock. **Loop clip** wraps the pose at
  the end of the clip. Otherwise the pose holds its last key. **Root motion**
  includes root translation. The clip must have linear or step keys and fit
  Studio's joint palette. A sequence can sample up to 33,554,432 vertices
  across all frames. Live Stage transforms are excluded from saved recipes.
- Enable **UV tile region** for offset or multi-tile surfaces. Match the
  [paint mask](../editor/material_sculpting.md) origin and tile counts.
  The frame covers the entire rectangle. Each dimension must divide evenly
  by its tile count. Use 1–32 tiles per axis with origins from −4096 to 4096.
  Mesh, region and flipbook lookups stay inside the frame at mip zero.
  An ordinary single-tile UV bake repeats.
- Choose **Snapshot** to freeze shader time at **Start (s)**, including zero.
  This also works for LUTs. **Flipbook** samples frame `i` at
  `start + i / fps`. Playback loops from frame zero on the runtime shader clock.
  The start offset is already in the pixels. Pause **Play flipbook** to scrub
  individual frames. When the matching mesh and clip are active in the
  preview, scrubbing selects the corresponding pose on both sides. The
  texture stores the chosen wire's values. It does not animate the skeleton
  in the game.
- Use **Width** and **Height** for one frame (2–2048 by 1–2048). Choose
  2–256 frames at 0.01–240 FPS. Zero columns chooses a nearly square grid
  and tries other layouts if rectangular frames would exceed the limits.
  The atlas including empty cells must fit 4096 per side and 4,194,304
  texels total. For example, 64 frames at 256 × 256 fill a 2048 × 2048 atlas.

| Storage | Use |
| --- | --- |
| `r8`, `rg8` | One or two linear channels in [0, 1], stored as KTX |
| `rgba8` | Four linear channels in [0, 1], stored as PNG by default |
| `r16f`, `rg16f`, `rgba16f` | Signed values and HDR in half precision, stored as KTX |
| `rgba32f` | Four full-precision channels at 16 bytes per texel, stored as KTX |

Choose enough channels for the wire. Studio encodes normal wires into [0, 1]
and decodes them on playback. Use floating point for signed positions or
emissive values above one. Packing and resizing treat channels independently,
including RGB where alpha is zero. Verify filter support on the target GPU.
Texture staging including mipmaps is limited to 128 MiB per image and 256 MiB
in total. Painted grayscale masks use four bytes per texel during baking,
so a full 4096 × 4096 mask fits. Other inputs use 16 bytes per texel.

The candidate stores the original graph, recipe and dependency revisions.
Open the candidate to **Restore editable source** or **Regenerate from recipe**.
Review and approve a fresh publication after source, texture, sampling filter
or mesh changes, including changes to external glTF buffers. The
packer checks the selected material's instance and gameplay interface, resolves
the selected textures, then serializes stage overrides against that program.
A stale approval for the selected profile fails the build. The archive uses
the master's asset identity and omits Studio history and picking shaders.

## Automation

With a master open, omit the recipe to run the same automatic comparison.
This changes only the active draft. Publication and approval remain separate.

```lua
local c = kaiju.material.optimize{profile="Mobile"}
return {recipe=c.recipe, before=c.before, after=c.after}
```

Use a separate script for each publication or save. The following first script
assumes a saved Toon Glass master at `Content/Glass.material`.

```lua
local m = kaiju.material
local d = m.open{path="Content/Glass.material"}
local candidate = m.optimize{
    revision=d.revision, profile="Mobile",
    recipe={kind="optional",layers={"layer.highlight"}}
}
return {before=candidate.before, after=candidate.after,
    saved=m.publish{path="Content/GlassMobile.material",revision=candidate.revision}}
```

Inspect the published candidate, then approve it on the original.

```lua
local m = kaiju.material
m.open{path="Content/Glass.material"}
local approved = m.approve{profile="Mobile",asset="Content/GlassMobile.material"}
return m.save{revision=approved.revision}
```

Use `material.profile{profile="Mobile"}` for static costs and
`material.quality{profile="Mobile"}` to inspect limits and approvals.
`material.budget{profile="Mobile",budget={samples=6}}` adjusts a draft.
`material.bake` and `material.optimize` accept the same recipe. For example,
`{kind="uv",node="noise",width=256,height=256,frozen={scale={4}}}`
freezes a scalar parameter called `scale`. `material.bake{restore=true}`
restores the candidate's source into the draft. `material.bake{rebake=true}`
evaluates the stored recipe again. A private variation can hold the draft
while you review it. Publishing requires save permission.

For a wire named `wash` covering two horizontal tiles, the following produces
a 1024 × 512 half-precision atlas. Omit `frames`, `fps` and `columns` to
capture a single snapshot. Add `mesh="sphere"` or a project mesh ID to
supply geometry inputs.

```lua
local m = kaiju.material
local d = m.current{compact=true}
local b = m.bake{revision=d.revision, recipe={
    kind="uv", node="wash", width=256, height=128,
    origin={-1,0}, tiles={2,1}, format="rgba16f",
    time=0, frames=16, fps=12, columns=4
}}
return {revision=b.revision, textures=b.after.textures}
```

For a rigged character, inspect `material.clips{mesh=id}` first. This example
assumes the current draft has a wire named `heightTint` driven by mesh
position. Supply the project mesh ID and clip name through script parameters.

```lua
local m, args = kaiju.material, kaiju.params()
local d = m.current{compact=true}
local b = m.bake{revision=d.revision, recipe={
    kind="uv", node="heightTint", mesh=args.mesh, clip=args.clip,
    time=0.5, frames=16, fps=12, width=256, height=256,
    format="rgba16f", padding=6, rootMotion=true, loopClip=true
}}
return {revision=b.revision, recipe=b.recipe}
```

Omit `frames` and `fps` for a single posed snapshot. The stored recipe
keeps an explicit `padding=0` when published and regenerated.
