# Acceptance and measurement contract

## Mandatory correctness at every handoff

Require finite outputs, nonnegative reflected energy with bounded gain, bounded storage and safe resource lifetimes. Validate bad input and fallback, disabled behavior and regression coverage. Exercise blackout, positive illumination and disconnected controls. Supply reproducible commands, configuration, honest costs and scope. Always disclose untested conditions. Correctness defects in supported behavior must be fixed.

## Milestone deliverables

The [roadmap](ROADMAP.md) defines each exit. For 28 demonstrate real Kaiju Vulkan integration, arbitrary triangles, indirect illumination and color bleeding, off-screen contributions, spatial and temporal reconstruction, moving light and camera disocclusion. Run the interactive demo on desktop and Android. Document direct-only, indirect-only and combined views, controls, visual evidence, measured frame cost, memory and quality against a reference. Identify emulator vs physical hardware, timing boundaries and unsupported inputs.

For 29 verify rigid motion, deformation, disappearing and returning geometry, direct shadow changes, receiving and reflecting on movers, material edits, multiple points, sun, sky and emission. Check independent changes, broad edits, disocclusion, stops and blackout. Compare selective repair with matched exhaustive visibility, a cold restart and independent radiance references on desktop and Android. Report the costs of maintaining visibility even in direct mode. See the [29 results](experiments/29-dynamic.md).

For 30 compare direct shadows at actual visible hits and edges, visible detail on imported geometry, a continuous receiver cut by a thin divider, lit and unlit controls, motion, stops, camera cuts and returning views. Measure a connected indoor and outdoor route with loading and eviction. Hold the visible workload fixed while growing the city and report full local frame cost, candidate discovery and memory separately. Include 32 moving objects and lights selected from thousands. Separate active accumulation, cache replay and presentation, and disclose finite residency and quality regression during motion. See [30 evidence](experiments/30-scale.md).

For 31 compare the same interactive travel, mixed motion and held views on both devices. Include storage placement, actual transfer volumes, per-hit shadows, path rate, reconstruction, CPU SIMD and GPU lighting division. Measure cumulative time and reference error in the same trials. Test odd extents, edit recovery, divider integrity, lifetime and presentation. Collect sustained elapsed frames, tails, memory, power where accessible and thermal state on the available hardware. Record the 2020 device gap explicitly. See [hardware evidence](experiments/31-hardware.md).

## Final production qualification

The following targets govern production qualification. Earlier shortfalls go to [engineering debt](ENGINEERING_DEBT.md). A component win or cross-compile cannot qualify a whole system.

| Metric | 2020 mobile | Modern desktop |
|---|---:|---:|
| Mean incremental frame cost | ≤3 ms | ≤1 ms |
| p95 | ≤5 ms | ≤1.5 ms |
| Stationary | ≤0.3 ms | ≤0.1 ms |
| GI working set | ≤32 MB | ≤128 MB |
| Initial response | 1 frame | 1 frame |
| Major convergence | ≤4 frames | ≤2 frames |
| Bounces | 3–5 | ≥5 |
| Sustained trial | 30 minutes | 30 minutes |

Include discovery, visibility, propagation, packing, uploads, reconstruction, shading and waits. Report p99, peak, warm-up, frame pacing, allocations (goal zero steady-state), bandwidth, power, thermal state and content build cost. Track static and dynamic layers, instances and CPU/GPU residency. Test at least one actual 2020 device. Compare feature-matched Unity URP Surface Cache GI, baked APV where applicable, Unreal Lumen software and hardware on supported devices, and mobile alternatives. Label unsupported cases. Match materials, resolution, trajectories and exposure. Run quality-at-time and time-at-quality comparisons with indirect-only, final images and offline references. See [method](BENCHMARKS.md).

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
