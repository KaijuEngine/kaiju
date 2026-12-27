# Surface Cache GI acceptance

Use these checks with the [seven milestones](ROADMAP.md).
Correct dynamic lighting establishes the baseline. Measure performance
from the first bounce and begin dedicated optimization after all four
presets work. Preserve the last runnable build and have an independent
reviewer reproduce each milestone.

## Performance targets

| Hardware | Workload | Preset | Whole game | Time per frame |
| --- | --- | --- | --- | --- |
| RTX 4080 SUPER | Full Bistro interior and exterior | Ultra | 2560 × 1440 at 120 FPS | 8.33 ms |
| Surface Duo 2 | Bistro subsection | Low | 1080p at 30 FPS, then 60 FPS | 33.33 ms, then 16.67 ms |

Report the two desktop scenes separately. Record the cost of options
beyond Ultra separately. The available 1080p display runs at 60 Hz.
Use an uncapped 1440p render target and measure completed frames.
Render throughput cannot verify presentation at 120 Hz on that display.

[Unity's iPhone 12 mini demonstration, slide 5](https://static.graphicsprogrammingconference.com/public/2026/talks/scaling-realtime-global-illumination-across-every-device/nielsen-scaling-realtime-global-illumination-across-every-device.pdf#page=5)
reports 30 FPS at 1080p without upscaling or hardware ray tracing. The
slide provides neither an isolated GI cost nor a preset. Measure the Duo 2
directly. All Kaiju targets remain unverified until tested.

### Intermediate Radeon renderer objective

During [Milestone 6](ROADMAP.md#milestone-6), target **60 FPS for the
whole game** on integrated AMD Radeon Graphics with GI fully disabled.
Use the original Shared Bistro red route at native 1920×1080 raster and
output. Keep geometry, camera motion, edits, lighting, shadows, materials,
textures and image quality intact. Report the whole route and frame-time
distribution, including the number of frames within 16.67 ms. Use the
[renderer plan](RENDERER_PLAN.md) for matched controls and diagnostics.

This intermediate objective leaves both hardware targets above unchanged.
Radeon results cannot qualify the physical Duo 2 or full Bistro on RTX.

## Bistro

Use the local `Bistro_v5_2.zip` outside Git. Its README lists 1,046,609
interior triangles and 2,832,120 exterior triangles in separate FBX scenes.
Check alignment before choosing a continuous indoor/outdoor route. Avoid
counting a light twice when its explicit light and emissive surface represent
the same source.

Keep the mobile section representative. Include the doorway, furnished
interior, nearby outdoor surfaces, vegetation, lights and offscreen objects
that affect bounced light. Run this subset on desktop too. Compare shared
views with the full scenes on desktop at matched settings. Adjust the
boundary if removed geometry admits extra light or loses important bounce.
Save object selection, materials, lighting, camera path and scene changes.

Keep the benchmark behavior in the game project. Follow the
[authoring requirements](../../../AGENTS.md#mandatory-authoring-requirements).
Validate existing content before work, then recheck the live Stage and
saved project. Inspect imported materials, verify editable graphs and
instance controls, and keep scenery and components editable in Stage.
Round-trip representative changes, verify inspector effects in Play and
restore the intended values. Report counts, paths, captures and limitations.

## Matched runs

- Replay continuous motion with identical scene edits, camera, exposure,
  resolution and settings. Compare GI enabled with all GI work disabled.
  Zero intensity can leave work running.
- Record hardware, build, actual ray path, quality controls, render and
  output sizes, scaling, memory and whole-frame timings. Report median
  and 95th percentile frame times. Separate loading from sustained runs
  and repeat on a warm phone.
- Record CPU and GPU work including updates, acceleration structures,
  traversal and filtering. Check timestamp support before relying on
  `src/rendering/gpu_timing_vulkan.go`. GPU passes can overlap. Their sum
  is not a frame time. Record unavailable measurements explicitly.
- Report an over-budget GI-off frame separately. Keep the performance
  goal open until it is measured on the target device.

## Judging quality

Check color transfer, occlusion, stability as new surfaces enter view,
light leaks through thin walls, brightness in the alcove and response
when the door closes. Save matched frames and motion captures. Use
high-sample reference images for the same geometry and lighting when
judging improvements beyond Ultra.

Distinguish improvements against Kaiju's own baseline from comparisons
with Unity or Unreal. Use permitted benchmark material. Match hardware,
scene, camera, resolution, scaling, lighting features and visual quality.
Record missing comparisons as unverified.

---

# Historical acceptance evidence

The following criteria explain how earlier research was evaluated. All
thresholds and instructions below are retired for the current roadmap.

## Owner targets for diffuse GI

| Increment over matched production GI off | Surface Duo 2 | Modern desktop |
|---|---:|---:|
| Mean | ≤3 ms | ≤1 ms |
| P95 | ≤5 ms | ≤1.5 ms |
| Stationary incremental cost | ≤0.3 ms | ≤0.1 ms |
| Working memory | about 32 MB or less | about 128 MB or less |
| Initial response | first changed frame | first changed frame |
| Major convergence | within 4 frames | within 2 frames |
| Multi-bounce appearance and energy | independent reference equivalent | independent reference equivalent |
| Sustained qualification on real hardware | ≥30 min per trial | ≥30 min per trial |

Mobile must sustain representative gameplay at a minimum initial objective of 30 FPS, preferably 60 or higher where practical. Assess final output at least 1280×720. Report actual internal and displayed resolution. Lower internal GI is allowed only with convincing reconstructed output. Exercise modern desktop resolutions and scalable tiers. Use the physical Microsoft Surface Duo 2 for the mobile verdict. Earlier Fold 4 results remain historical controls. A short run on the target does not establish sustained qualification. No hardware tracing dependency.

Charge diffuse for all shared requirements. Measure glossy increment over diffuse and combined increment over off, with independent glossy appearance and cost gates set from evidence. Do not move required diffuse costs into another feature. Explicit bounce counts remain reference diagnostics. Match actual transport, including later-order color and energy, regardless of the solver's iteration count.

## Required correctness at every handoff

- Finite nonnegative radiance, bounded gain and storage, valid lifetimes, safe failure and disable, regression parity. Test black reflectors, positive illumination, disconnected rooms, removal, reinsertion and blackout. Test invalid inputs, saturation, resource failure and teardown. No stale identity reuse or unbounded queues.
- For supported cases, a sealed partition must block exchange through transport **and** reconstruction. Test the same receiver lit with the blocker removed. Declare a black-level tolerance from numerical precision and independent reference uncertainty before measuring. Never hide missing positive light by zeroing output.
- Keep the ordinary renderer and editable assets intact. Validate any created or changed game content per [AGENTS.md](../../../AGENTS.md), including disk and live checks, graph and inspector round trips, Play and captures. Report untested features explicitly.

## Historical quality criteria

Review indirect-only, direct-only and combined moving footage at speed and frame by frame against synchronized references. Inspect color bleeding, contact light, surface continuity, fine geometry, leaks, interior and exterior levels, distance transitions, noise, crawling, patches, bands, ghosting, disocclusion and visible resolution. Judge material response, shadow softness and penumbrae, exposure, AA and overall artistic credibility. Assign surrounding defects separately and fix those that spoil the final image. A numerical pass alone cannot qualify a visibly poor game.

Use [the benchmark definitions](BENCHMARKS.md). Initial engineering screens for non-dark reference regions are ≤15% normalized absolute indirect luminance error and 95–105% brightness per view, with no persistent holes or visible instability. These are proposed diagnostic tripwires inherited from E27, **not a definition of perceptual equivalence**. Calibrate tighter per-content tolerances, reference noise, allowed temporal residuals and visual review criteria on development material before revealing held-out cases. Report misses and worst regions separately. No target change without explicit owner approval.

At every gate show the [cost ledger](BUDGET.md), unresolved errors, credible route to remaining targets and what would falsify it. If a goal appears infeasible, present controlled evidence and tradeoffs to the owner. Preserve the original target and failure record.


## Historical Experiment 27 controls

Retain these diagnostics and thresholds for comparisons. They no longer gate entry to 28.

Four Go workers on each desktop and connected Android CPU. Use Nocturne with the E26 standard configuration and the same camera/light trajectories. Separate cold first display, 32 warm updates, steady state and motion. Every contender has to provide arbitrary hit lookup. Record lookup cost separately for cache-only timings. Include all maintenance and report precomputation separately with amortization. Report any speed obtained by moving work into startup or shading.

| Gate | Proposed threshold |
|---|---|
| Stationary Android solve | ≤0.2 ms mean |
| Moving point light Android solve | ≤1.5 ms mean |
| Fresh hemisphere traces | ≥80% fewer per moving update vs E26, with cold cost and break-even disclosed |
| Settled spatial error | ≤15% normalized absolute indirect luminance error in each tested view |
| Brightness | 95–105% of reference per tested view |
| Response and convergence | First changed frame, within four updates for major changes. Compare to independent references, report lag separately from absolute error. |
| Retained lighting storage | ≤16,000,000 bytes including indices and reconstruction scratch. Report geometry, temporary build cost and GPU copies separately. |
| Energy | Nonnegative finite radiance, zero sealed-room leakage with positive control, no amplification above the diffuse bound within recorded numeric tolerance. Test blackout, RGB linearity and disconnected regions. |

Predeclare any extra guard before evaluating. Report all trials including failed candidates. Compare settled, moving, stop and returning cameras. Use held-out views, hidden geometry and point-source relocation. Preserve the E26 paired motion suite for the later dynamic layer. Frozen v1 is analytical only. Do not pretend it can load a GLB. Compare ray budgets where meaningful and compare equal time or error when the representation changes the work unit.
