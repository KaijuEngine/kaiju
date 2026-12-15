# Inspect a material in Vulkan

Open **Materials → Explore → Inspect**. Choose Studio, Daylight or Night,
then click the mesh. The preview freezes shader time independently of the
game. Studio renders the same camera, mesh, model transform, sky and material
in a private production worker. Changing the view or material invalidates a
pending result. Release Compare or node preview before inspecting.

## Inspect a moving character

In **Explore → Audition**, choose a character clip or a selected Stage
pose. Enter Inspect to hold that pose. Replay uses the frozen joint matrices
for the material, shadow, pixel and coverage draws. For a Stage character,
choose local lighting to keep the replay isolated from other entities.
The shader clock and clip time are independent.

Use `material.clips` with a project mesh ID to discover names and durations.
The following Lua assumes an open material draft. Replace `meshID` with the
mesh reference for your character.

```lua
local m = kaiju.material
local meshID = "your-character-mesh-id"
local clips = m.clips{mesh=meshID}
local clip = assert(clips.clips[1], "Choose a mesh with a linear or step clip")
local pose = {clip=clip.name, time=clip.duration/2, rootMotion=false}
local pixel = m.probe{mesh=meshID, pose=pose, shadows=true, ground=true,
                      time=0, width=512, height=512, x=256, y=256}
local cost = m.gpu_profile{mesh=meshID, pose=pose, shadows=true, ground=true,
                           time=0, width=512, height=512, frames=60}
return {pixel=pixel, timing=cost}
```

Pass the same `pose`, `shadows` and `ground` to `preview`, `overdraw` or
a headless Studio shot. Add `withoutLayer` with an active layer ID to
`gpu_profile` to compare the full frame with that layer bypassed.
Keep the shot identical between measurements. The reported difference
includes downstream effects, shader pruning and timing noise.

## Read the fragment

The inspector reports the nearest surviving material fragment after vertex
deformation and alpha rejection. A hole in a masked surface returns no hit.
For transparent surfaces, **Linear HDR** is the nearest fragment's straight
color and opacity. **Composited** is the final displayed RGBA in [0,1],
including the background, other transparent fragments and display processing.

The UV is the interpolated mesh coordinate, even when the material rotates its
texture coordinates. A zero tangent indicates that the UVs have no usable
basis at that point. The inspector also gives the world position, normal,
view and key-light directions and the corresponding diffuse, highlight and
rim coordinates. These coordinates let you move a boundary by dragging it
over the model. The same replay can sample up to 1,024 points from one
paint gesture.

Choose **Use selected node** or enter a path from `material.trace` to
sample an active fragment value. A path alternates between call nodes and
function IDs before the final node. For a shared function use the individual
invocation, such as `nodes/first/paint/curve`. Multiple paths may share
one optimized value. Folded or unused intermediates can disappear. In
Graph, choose a specific **Preview** invocation to study its own inputs.

**Visual change without layer** shows the original display pixel minus
the result of setting that layer's amount to zero under identical conditions.
Positive numbers indicate a brighter original. The changes can interact
through blending, masking and tone mapping. They cannot be added as
percentages. Each layer comparison requires a separate render. Automation
returns its graph path and any dependency paths retained by the compiler.

## Reproduce measurements through automation

Use an open draft, a preset, a saved asset or a named variation. An attached
`material.current()` uses the visible camera and clock unless you specify
shot options. Explicit shots use a fixed clock and default to a fitted
sphere under the Studio rig at 960 × 540. Pass `time` in seconds and use
the same shot options when comparing images. Pixel coordinates start at
zero in the upper-left corner.

```lua
local m = kaiju.material
local s = m.create{preset="toon-glass"}
local paths = m.trace{origin="nodes/tint"}
local p = m.probe{width=384, height=384, x=192, y=192, time=0.5,
                  origin="nodes/tint", differences=true, revision=s.revision}
local cost = m.gpu_profile{width=384, height=384, time=0.5, frames=30}
local coverage = m.overdraw{width=384, height=384, time=0.5}
return {trace=paths, pixel=p, timing=cost, coverage=coverage}
```

Use **Explore → Performance** or `material.gpu_profile` to measure a
production preview without diagnostic attachments. An isolated worker
warms up for 12 frames and reports the median and 95th percentile of
distinct completed Vulkan timestamps in milliseconds. Compare like
resolutions, geometry, camera, rig, shader time and frame counts on the
same GPU. Frame times include the whole preview. Per-pass timestamps can
overlap. Check `supported`, `reason`, `frames`, `skipped` and
`droppedPasses` before drawing conclusions. No completed timestamps
means no timing result. See [material quality](material_quality.md)
for estimates and baking.

For an image, publish a preview with `material.preview{}` and capture
`{"target":"studio","overdraw":true}`. The coverage pass keeps the
surface culling and alpha rejection, disables depth rejection and counts
covered fragments additively. Dark pixels have no coverage. Cyan, green,
yellow and orange show one through four layers, red indicates five or
more. Numeric counts saturate at 2,048. Use GPU timing to measure the cost
of overlap. Pixel probes use seven floating-point attachments and require a
device supporting that many simultaneous color outputs. Limit diagnostic
shots to 4.2 megapixels and 64–4,096 pixels per side. Neither diagnostic
pass is stored with the material or enabled in a game.
