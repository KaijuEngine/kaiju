# Production benchmark playbook

Use the physical Microsoft Surface Duo 2 for mobile development and qualification. Follow the [current acceptance contract](ACCEPTANCE.md) when interpreting historical device references.

The historical recipes below reproduce controls. Use this section for production decisions. Follow [acceptance](ACCEPTANCE.md) and record an immutable manifest with each milestone.

## Matched workload

1. Save the game revision, scene and asset hashes, tier, actual output and internal extents, build tags, compiler, CPU/GPU, driver, OS, seed, display mode and deterministic simulation ticks. Freeze camera, animation, lights, shadow cache policy, material values, exposure, AA, jitter, streaming schedule and post chain. Replay identical inputs independent of frame rate. Test wall-clock traversal separately.
2. Capture the unchanged shipping profile. Compare the unmodified engine with an equivalent newly disabled build to expose extra vertex streams, allocations or lost batching. Define A as production with all competing diffuse bounce disabled, B as A plus new diffuse and C as B plus glossy. Verify off actually skips work. Retain reflections and unrelated lighting settings. Report B−A, C−B and C−A and the full difference versus the unmodified equivalent, including required baseline changes. Separate an artist migration that replaces overlapping ambient fill.
3. Alternate A/B/B/A and reverse order across at least three independent short trials. Start with 32 warm and 120 measured ticks per block, extend until variation can resolve the decision. Report cold start, first update, continuous motion, settled idle and return separately. Restore equivalent cache conditions. Capture footage and counters in separate matched runs when they perturb timing. Never count an idle, missing or dropped update as a cheap successful frame.
4. Match simulation tick IDs within trials. Use paired end-to-end frame deltas and report mean, P50, P95, P99, worst and distributions of both arms. Also report differences of whole-run statistics, trial spread and uncertainty across trials. A percentile of paired differences differs from a difference of percentiles. Correlate CPU, ordered GPU timestamps, queue waits, submit intervals and actual presentation where available. Separate uncapped throughput, input-to-display latency and paced gameplay. A frame cap can hide extra work. Record timestamp period, valid bits, missing samples and drains. Never add overlapping spans.
5. Include discovery, state capture, geometry builds and refits, source visibility, update scheduling, transfers, shading, propagation, reconstruction, new material and camera work, synchronization and allocation. Count host and GPU resident, peak transient, staging and retired bytes, per-frame allocation and memory trends. Measure import and procedural startup, storage, IO and refill. Report logical bytes separately from external traffic. Use allocation and query counters as well as process totals.

## Error, response and temporal behavior

Build independent high-sample sequences from source geometry and materials using separate visibility and random streams. Check units, sidedness, opacity, normals, camera, emissive and sky conventions against analytical cases. Increase path samples and depth until two independent estimates and a deeper run agree within a preregistered tolerance smaller than the decision. Split direct, indirect, first bounce, later orders, material response and final output. Use linear HDR before display, plus displayed comparisons. E31's display-code oracle covers a limited diffuse model.

Freeze development and withheld projects, trajectories, poses and seeds separately. An independent verifier holds the evaluation inputs and records hashes. Do not tune on them or feed their reference data to the renderer. Retire exposed holdouts for future tuning and reserve fresh unseen ones. Use full frames or randomized stratified samples across all pixel phases, orientations, edges, thin surfaces, distances, brightness and spatial frequencies. Weight estimates by sampling probability. Report strata and worst patches separately. Independent shadows and divider controls remain mandatory.

- For estimate E and reference R, report linear brightness sum(E)/sum(R), normalized sum(abs(E−R))/sum(R), RGB error, percentiles and worst values by region. Count unsupported output as missing energy. Separate deficit, excess, invalid support and coverage. Use absolute residuals for black regions.
- For an isolated change compare against synchronized before and after truth. Index the first presented frame reflecting the new simulation state as 1, including stale GI. Require a correct-sign response above noise on that frame. Proposed major-response screen: residual error in the changed component ≤10% of the reference change by frame 4 mobile or 2 desktop, remaining there for the next four held frames. Measure absolute error independently. Freeze region masks and noise floors before evaluation. Record wall time and recovery after oscillating changes as well. Report partial and total blackout separately.
- For motion, follow reference surface IDs with independent correspondence. Report frame-to-frame change of the estimation error on persistent surfaces, high-percentile flicker, wrong-side energy, trail length and age, missing coverage and recovery by disocclusion age. Evaluate new pixels separately. Test AA off and on. Keep native footage, aligned crops and frame indices. Blurring a signal can reduce flicker while increasing bias and lag.
- Plot quality at the same cost and cost to reach the same quality with all overhead. Reject a faster first image that never meets quality. Compare brightness, detail, motion and tails together. Record reviewer verdicts and unresolved attribution.

## Workload and hardware matrix

| Set | Stress and evidence |
|---|---|
| Analytical controls | Sealed and open rooms, bright tiny source, black receiver, uniform furnace, thin divider crossing a single face, occlusion between static endpoints, unseen donor, removal and return. |
| Imported gameplay | Detailed interior, exterior, connected building and streamed district. Real textures and material graphs. Pan, turn rapidly, walk, run, cut, revisit, change rooms, cross thresholds and uncover surfaces. |
| Dynamics | Animate characters, skinning and deformation, lights, doors, emitters, object entry and removal. Combine camera and object motion. Change sky, switch one light off, then all. Test unvisited and evicted rooms. |
| Scaling | Vary visible triangles, coverage, overdraw, material diversity, contributing and registered lights, shadow casters, movers, light-path complexity, resident bytes, IO and eviction independently and jointly. Count candidates, selected, updated, dropped, backlogged and visible work. Include broad edits and teleports. |
| Sustained | At early integrated, stress and final qualification points repeat ≥30 uninterrupted minutes per arm on physical hardware. Log thermal state, clocks if exposed, power rails or external meter where possible, frame pacing, drops, percentile tails, memory and first versus last five minutes on matching route segments. Report interruptions and repeat. No device setting changes. USB battery current alone cannot establish system power. |
| Competition | Use [verified configurations](PRIOR_ART.md). Freeze engine version and trace mode, renderer, assets, camera, exposure, material response, lights, resolution, shadows and upscaling. Compare overlapping supported features on identical hardware. Report baseline taxes, setup, runtime-only versus prepared data and differences. Mark unavailable configurations separately. A compatibility gap is no speed or quality win. |

Keep one timing job per device. Preserve manifest, commands, ordered frame data or verifiable archive hashes, compact results and clips in durable evidence. A local temporary folder is insufficient as the only record.

---

# Historical control recipes through E31

Start from [E26 commands and fixtures](../../engine/gi_indexed_experiment.md#reproduce), [Android](../../../tools/gi-mesh-android.md) and [Vulkan](../../../src/integration_testing/gilab/meshgi/RENDERER.md). Record commit, local changes, compiler, build tags, CPU, OS, device, workers, configuration, test order and all log locations. Store raw logs outside git and publish compact evidence and regeneration commands in the milestone report. Temp archives are disposable. Preserve durable findings here.

Use the same Nocturne GLB, transforms, direct light units and independent 32 × 18 offset probes with 1,024 five-bounce walks per hit where feasible. Split the reference into halves to estimate noise. Keep probes out of training. Count a failed lookup as black. For reference luminance R and estimate E report sum(E)/sum(R) and sum(abs(E−R))/sum(R). The latter equals (missing reference + covered deficit + covered excess)/total reference. Report all-black scenes separately. Include RGB MAE, per-view and moving errors, response, misses, leakage, stops, stability and worst cases. Do not let cancellation hide spatial error.

Run drivers with 4 workers, 32 warm, 120 timed updates per phase, three trials and medians of means with tails. Separate per-process cold measurements. Repeat in reverse or interleaved order for noisy wins. Keep exactly one timing workload per device. The host and phone may work concurrently. Record model, temperature and thermal status before and after on Android. ADB binaries and GLB belong in a unique temporary directory with cleanup limited to those files. Never change device settings to improve results.

Use E26 as the exhaustive output comparison for fixed geometry, E25 for unindexed motion checks, E23 for a low-cost mesh alternative and E24 for relighting quality. Preserve the v1 matched analytical tracks in [the lab](../../engine/gi_laboratory.md). Test existing GI and TinyBVH suites, purego, F64, race, vet and affected integrations. Renderer work needs rendered evidence. For content or gameplay follow the repository authoring requirements.

## Stored transport

Use the [E27 report](experiments/27-transport-architecture.md) for PowerShell commands and the data dictionary. Retain the second 8,192-walk stream as a sensitivity check near the target. Report camera reversal and first stopped frame explicitly. A no-op orbit can be evidence of a coverage failure. Inspect missing energy and compare independent views before accepting it as a speed win. Require lit and covered controls in both disconnected rooms. Use the repeat results to challenge any noisy speed ranking.

See [fixed-layer commands and evidence](experiments/fixed-layer.md#reproduce) for the blind scene, first and later energy split, visibility support and Vulkan frame comparison. Preserve these tests alongside E27. Count lamp emission rays in addition to the existing hemisphere gate, show shadow and support costs separately, and compare retained lighting against a forced refresh. Split camera reversal from relighting.

## Split controls

See [reproduction](experiments/split.md#reproduce). Keep the black-reflector pair, angular substitution test, second walk stream, changed camera and automatic checking of first and later energy. Test spatial grids at independent phases. A grid aligned with every probe can overstate quality. Use synchronized Vulkan timings, stage ablations, direct CPU parity and positive and negative closure captures. Distinguish G-buffer generation, view setup and GPU-only replay in a loaded scene. Record display and power state without altering either. Require foreground measurements before interpreting dozing results as a mobile game cost.

## Bounded response controls

Use [the foreground harness and checks](experiments/response.md#reproduce) for phone work. It builds a temporary package with a child test binary and app-private input data. Record foreground focus, device and thermal conditions. Keep raw test logs plus the app completion marker. A focused activity with an offscreen child measures a component, with no presentation or game contention. Distinguish it from both background ADB timing and a complete displayed frame.

Preserve the disjoint pleated scene, separate low and upper Nocturne cameras and lights, withheld inputs and independent reference walks. Hold the fine graph and first term fixed to isolate compression. Keep the shifted source grid and divider across a cell boundary. Report support discarded by masking. For camera cuts include true hit, vertex interpolation and actual pixel comparisons. A working set limited to one precomputed cell has to charge both misses and replacement time.

## Path and display controls

See [verified reuse](experiments/reuse.md#reproduce). Preserve both exact receiver and actual lookup tests, independent path-count sensitivity, fixed nominal path redistribution, and a dense point control. Measure support with a divider on the same continuous mesh. Compare to a known dark and lit pair even if the path kernel itself passes closure. Include actual readback. Time a moving light on a resident view separately from a full orbit with fresh hit data. Keep synchronized Vulkan replay and live updates, and paired direct and indirect raster blocks in the same foreground activity. Account separately for setup, table copies, solver, presentation exclusions and teardown.

## Finite-area controls

See [commands and tables](experiments/area.md#reproduce). Preserve the analytic masks, nearest-depth overlap, partial coverage, 17 views, shifted hidden-wall intervention, return step, paired reference streams and continuous-face divider. Compare arbitrary queries with Tight at the same actual hits. Use the same independently seeded reference before any display filtering. Include every preparation and replay cost. A trajectory mask needs future lamp positions and is a diagnostic only. Report both GPU orders and retain solver-only labels on synchronized offscreen timings.

## Shared visibility controls

Follow [reproduction](experiments/shared.md#reproduction). Keep the two dense image grids, shutter motion, hidden-material pair, lit side and dark side of a continuous face, alternate GPU order, working-set trace and all source-cell transitions. Separate GPU connection replay from full solve cost. A resident blend and a one-cell miss trace answer different questions. Report both. Include useful records versus requested pages, replacement tails, geometry classification, RGB response after quantization and measured coverage at cuts.

## Regional response controls

[Reproduction](experiments/regional.md#reproduction) includes both the raw 720p Vulkan page test and a paired GLES raster path using a real desktop import. Preserve the rejected dark Velvet case as an absolute check, near-wall clearances, strip, camera return, matched low-direction quality, high-direction repeat and gain exceptions. Account for the extra subdivided vertices, display buffers, CPU copies, initial transfers, dropped energy and the missing surface guard in the raster variant. Keep import and initially empty operation separate. A paired cost on already subdivided geometry understates the cost relative to the original mesh.

## Functional renderer

Follow the [28 commands](experiments/28-functional.md#reproduction). Compare the unmodified interactive configuration across platforms. Report desktop engine intervals, Android request-to-bitmap and paced intervals separately. Compare first, repeat and static blocks. Never subtract unmatched mobile blocks as a precise GI cost. Measure solver storage, staging, display copies and process overhead separately. Keep the prior laboratory suites as diagnostics under the [current contract](ACCEPTANCE.md).

## Dynamic geometry and lighting

Use [29 reproduction](experiments/29-dynamic.md#reproduction) and retain the nine blocks, six temporal replays, independent camera-hit paths, readback, pure-emission and blackout checks. Preserve the full retrace and cold reconstruction controls. Count changed receiver rows, potential dependencies scanned, links actually retraced, direct rays, filter work, memory and uploads when testing scalability. A drop in hemisphere traces alone cannot establish a frame-time win.

## Quality and scalability

Use [30 reproduction](experiments/30-scale.md#reproduction). Run the same six blocks with 320×200 internal rendering on both platforms. Distinguish the first 32 measured accumulating updates from the final 88 cached updates in the two held blocks. Preserve identical seeds, imported placement, matched movement, independent visible-hit references, the divider and the full-route return. Repeat the 96×60 paired local edit test for small, medium and large cities. Include discovery, active geometry, materialization, acceleration structure, coherent memory copies, GPU work, readback and presentation in the appropriate timing boundaries. Avoid extrapolating a component or low-resolution result to production.

## Hardware optimization

Use the [31 procedure](experiments/31-hardware.md#reproduction) and [summary tool](../../../tools/gi31/summary.py). Keep the measured profile, bridge format, storage flags and SIMD backend with each result. Confirm 912 ordered Android requests or 720 timed desktop rows per launch. Retain per-update quality at identical poses. Compare the same error as well as the same update count. Measure continuously changing foreground travel for 1,800 seconds after warmup. Keep frame intervals, draw, transfers, power scope, thermal measurements and device availability separate. Repeat the run if interrupted. Do not combine partial trials. Charge device-to-host readback even with a resident history buffer.
