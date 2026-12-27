# Kaiju real-time GI for desktop and mobile

The owner approved this seven-milestone roadmap in the
[planning brief](https://chatgpt.com/space/page_93a56c42467c819183d76bfeced18b33).
Check [CURRENT](CURRENT.md) for execution status. The [mission](MISSION.md),
[acceptance checks](ACCEPTANCE.md), [protocol](RESEARCH_PROTOCOL.md) and
[handoff](CONTINUATION.md) accompany this roadmap. Earlier research remains
available for reference only.

**Correct lighting first.** Measure from the first bounce. Complete all four
Unity-equivalent presets before dedicated optimization. Performance goals
apply to the complete game. They do not gate the first five milestones.

**Stop and consult the owner** after three distinct attempts on the same
unresolved problem or one hour without progress, whichever comes first. Stop
all GI work and wait for direction. See the [stop rule](RESEARCH_PROTOCOL.md#recover-from-a-failed-check).

## Renderer design

Reproduce the published [Unity 6.7 Surface Cache GI method](https://docs.unity.com/en-us/engine/6000.7/manual/lighting-overview/direct-and-indirect-lighting/lightmapping/surface-cache-gi-introduction)
and [quality settings](https://docs.unity.com/en-us/engine/6000.7/manual/lighting-overview/lighting/surface-cache-gi/volume-override-reference) in original Kaiju code and
shaders. The [URP package](https://raw.githubusercontent.com/Unity-Technologies/Graphics/master/Packages/com.unity.render-pipelines.universal/LICENSE.md) uses the
[Unity Companion License](https://unity.com/legal/licenses/unity-companion-license), which excludes using covered
work to develop a competing product. Distinguish documented behavior from
unverified implementation details.

Collect transforms, geometry and material changes before camera culling.
A door behind the camera still affects visible lighting. Check the
integration in `src/rendering/drawing.go` and per-instance changes in
`src/rendering/property_draw_instance.go`. Preserve diffuse reflectance
and emission for ray hits. The opaque outputs in `kaiju.glsl` expose lit
color, position and normal. Use the material information available in
`pbr.frag` and apply the filtered indirect term once in material shading.

Use a shared Vulkan compute implementation. Keep ray traversal independent
of quality. Start with Kaiju's software BVH on both platforms. For capable
desktops, use the hardware support checks in
`src/rendering/gpu_logical_device_ray_query.go`. Construct native hardware
acceleration structures from the same scene and preserve the software path
when hardware queries are unavailable. Keep sampling, materials, cache
and filtering comparable. Report which path actually ran.

## Milestone 1

**First visible bounce with BVH acceleration.** Build an editable doorway,
sunlit floor and shaded white wall with opaque materials, one directional
light and a repeatable moving camera. Use one grid of surface patches.
Trace rays from each patch, check sun visibility at the hit and use the
hit material's color to calculate bounced light. Accumulate samples across
frames and apply them to the receiving surface.

Build a bounding volume hierarchy at runtime with `src/tinybvh`. Upload
nodes and triangle references for GPU traversal from the first bounce.
Compare a fixed sample of GPU hits, misses, distances and primitive IDs
with CPU `BVH.Intersect` away from shared edges.

**Check.** A red floor tints the wall red. Changing the floor to blue
changes the tint. Turning off the sun removes its bounce. Disabling GI
removes the reflected tint while the floor remains directly lit. Repeat on
the physical Duo 2 as soon as this works on desktop. Check compute support,
resource limits and timestamp availability. Save captures and timings.
Retest the phone after each major change to the shared renderer.

## Milestone 2

**Dynamic objects and lights.** Share a BVH per mesh. Update the scene tree
with `BVH.UpdateInstance` for a moving door. Use `NewTLAS` to rebuild it
when the instance count changes. Refresh GPU data and invalidate stale
lighting where visibility changes.

**Check.** Move the sun, switch a lamp, swing the door out of view, add an
object, remove a wall and replace it with debris. Include a replacement
with unchanged object count. Check CPU and GPU rays before and after edits.
The old mesh must stop blocking light. Verify that the replacement debris
casts and receives light. Restore each change and check that the original
lighting returns after the cache settles.

## Milestone 3

**Complete Low on Bistro.** Expand to camera-centered grids with coarser
patches at distance. Include textured materials, directional, point and
spot lights, emissive lighting, temporal accumulation and reconstruction
at display resolution. Use one bounce, the coarsest grid, strong temporal
smoothing and no spatial patch filtering.

**Check.** Run full Bistro on desktop and the shared subsection on both
devices using the [benchmark procedure](ACCEPTANCE.md#bistro).
Repeat the dynamic lighting checks in motion. Look for stale illumination,
flicker and incorrect occlusion. Save the Low build and authoring evidence.

## Milestone 4

**Medium and multiple bounces.** Use smaller patches and spatial filtering.
Allow ray hits to sample previously accumulated indirect light.

**Check.** Light a recessed alcove by reflection from a wall. Shield the
alcove from the sun and directly lit floor. Toggle the extra bounce
independently of filtering to distinguish reflected light from edge blur.
Change and restore the light. Check for energy growth, leaks and trails.
Capture Medium and recheck Low on both devices.

## Milestone 5

**High and Ultra on desktop.** High adds more samples, finer patches and
lighting beyond the cache volume. Ultra uses the finest patches, the most
samples and denoising passes, and the least temporal smoothing. Expose
individual controls under Custom. Compare hardware queries with software
BVH traversal using matched inputs.

**Check.** On full Bistro, inspect distant surfaces at cache boundaries,
interior detail and the response to the moving door. Verify preset changes
affect the intended work, save and reload them, then recheck mobile Low.
Keep runnable builds and matched evidence for all four presets. Record
published behavior reproduced, gaps, memory and timings. Only then begin
dedicated optimization.

## Milestone 6

**Optimize measured costs.** Rank CPU time, GPU time and memory traffic on
each device. Include scene updates, BVH work, lighting and filtering. Change
one mechanism at a time. Use hand-written SIMD where a measured CPU cost
warrants it and verify against a portable implementation.

**Check.** Keep reproducible wins at matched visual quality. Recheck all
presets after shared changes. Report progress and any remaining gap to
[the desktop and mobile targets](ACCEPTANCE.md#performance-targets).
Keep unresolved goals visible and apply the stop rule.

## Milestone 7

**Go beyond Unity Ultra.** Use the saved Ultra build and high-sample
reference frames to identify errors in detail, accuracy, stability,
light leakage and response. Improve them during real-time gameplay.
Extend geometry support to live mesh cuts and deformation.

**Check.** Show each improvement in matched moving captures and report
its cost separately. Keep the original Ultra preset accessible. Cut an
opening into a mesh, refresh its acceleration data and verify that light
passes through. Restore the same mesh and verify it blocks light again
without reloading the scene. Follow [comparison rules](ACCEPTANCE.md#judging-quality)
before making competitive claims.

## Historical evidence

These links preserve the research archive. Its work orders and thresholds are retired.
See also the [mobile trials](DECISIONS.md#six-mobile-receiver-trials) and [prior art](PRIOR_ART.md).

- [1–20 analytical reference](experiments/01-20-generation-one.md) and [21–26 mesh studies](experiments/21-26-mesh-transport.md)
- [27 operators](experiments/27-transport-architecture.md), [fixed layer](experiments/fixed-layer.md), [split display](experiments/split.md) and [bounded response](experiments/response.md)
- [Path reuse](experiments/reuse.md), [area integration](experiments/area.md), [shared visibility](experiments/shared.md) and [regional response](experiments/regional.md)

[28 results](experiments/28-functional.md) include renderer feasibility. Follow [implementation status](IMPLEMENTATION_STATUS.md) for runnable historical controls.
