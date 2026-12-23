# Historical GI audit through Experiment 31

**Keep the controls. Replace the production starting point.** E31 demonstrates real progress on a standalone diffuse renderer. Its primary rays, hard lighting, frame history and bitmap presentation solve a different problem from adding indirect light to a Kaiju game. Its fastest mobile city update still takes about twice the entire 30 FPS frame allowance. No experiment here qualifies the original mobile target.

This is an independent review of reports, selected source, archived results and available run logs at `db5510ed2`. No hardware workload was rerun for this audit. Older measurements below belong to their linked studies. Their references, scenes, error units and timing boundaries vary.

## What E31 actually establishes

### Timing and scope

I checked the [recorded results](experiments/31/results.txt) against the three local Fast launches per device in `%TEMP%/gi31`. For each desktop CSV I averaged the 120 travel rows. For each completed phone trial I used the Activity's travel block statistics and independently averaged child draws 640 through 759. Each phone log contained 912 child frames after the last startup interruption, including warmup. The launch order below preserves the original pairing within each device.

| 320×200 travel, milliseconds | Run 1 | Run 2 | Run 3 | Median of means |
|---|---:|---:|---:|---:|
| RTX 4070 desktop frame | 2.848 | 2.894 | 2.887 | 2.887 |
| Fold 4 paced submission interval | 65.328 | 64.600 | 65.569 | 65.328 |
| Fold 4 request through bitmap submission | 59.925 | 59.258 | 59.817 | 59.817 |
| Fold 4 child draw | 57.535 | 56.684 | 57.320 | 57.320 |

The last three rows overlap. The [Activity](../../../tools/gi31/Demo.java) measures time between bitmap submissions. The child includes CPU preparation, dispatch, transfer and synchronization. Neither number isolates GPU time. A separate uninterrupted phone run recorded 26,591 submissions in 1,800.014 seconds, or 67.693 ms each. Its whole-run P95/P99 were 82.6/88.7 ms using histogram buckets. Exclude the interrupted attempt and keep short and sustained trajectories separate.

- **Sampling dominates the measured city improvement.** Full took 163.653 ms on the phone. Sparse mapped took 64.660 ms. Fast with device-local storage took 65.328 ms. The older bridge with Fast took 66.121 ms. Single control launches cannot rank small differences. The mobile room even favored Full at 51.345 versus 54.978 ms. Staging helped the desktop substantially.
- **The Direct control is still a renderer.** [Profile selection](../../../src/integration_testing/gi31/run.go) retains sparse sky, primary hits, shadows, guards and output. Fast minus Direct gives 17.350 ms on the phone. The later bracket gives `67.197 − (48.609 + 48.063)/2 = 18.861` ms. Both contrast demo variants. Neither estimates the cost of turning on GI in a game.
- **Storage and power remain open.** The [hardware report](experiments/31-hardware.md#movement-of-data) counts 25,776,128 bytes for the phone trace configuration before imported geometry, presentation, transient and driver costs. USB current readings do not establish energy use. The Fold 4 cannot certify a 2020 midrange phone.

### Why motion defeats accumulation

1. [Trace submission](../../../src/rendering/gi/trace/trace.go) resets the frame index for camera, lighting, triangle, emission, mode or option changes. Triangle or emission changes also trigger hierarchy preparation. The tree can survive a camera turn. The lighting history cannot.
2. [Primary](../../../src/rendering/gi/trace/primary.comp) finds each camera hit, computes hard direct lighting and clears its sky and bounce sums on frame zero. [Diffuse](../../../src/rendering/gi/trace/diffuse.comp) traces up to three diffuse orders. Fast chooses one of four pixel offsets using the frame index. Continuous changes restart at even/even every time.
3. [Reconstruction](../../../src/rendering/gi/trace/filtered.comp) accepts connected same-face samples only. A thin face with no supported sample receives no reconstructed sky or bounce. A stationary hold can hide the failure. Simply opening the filter risks reviving the divider leak. Hard point and sun shadows remain separate from this filter.
4. [Resident Vulkan](../../../src/rendering/offscreen/resident.go) copies the final image to staging and waits for queue idle. The CPU copies 256,000 output bytes per active 320×200 draw before display. This is resident accumulation with a synchronous output boundary.

The [quality suite](../../../src/integration_testing/gi30/hardware_test.go) holds each pose, including the one named `motion`, for repeated draws. Its [independent CPU reference](../../../src/integration_testing/gi30/quality_test.go) uses two 1,024-walk estimates, but its indirect grid starts at (5,5) and steps by 10 on both axes. Every probe is odd/odd. This samples only one phase, which Fast reaches last. It misses all directly sampled first-phase pixels. The size and direction of the population bias are unknown. The separate hard-shadow test evaluates all hits.

At that held pose, Full reached combined RGB error 4.063 in 39.543 ms and Fast in 154.358 ms on the phone. These are cumulative times through readback after geometry submission, with error in display codes. They are useful checkpoints for the same harness. The [first and held stills](experiments/31-hardware.md#example-views) and logs cannot quantify flicker, disocclusion, ghosting or crawling during continuous motion. Preserve the originals and add independent phases, thin surfaces, continuous footage and reference sequences for any new verdict.

## What to take from earlier work

### Analytical rooms, E1–20

The [laboratory](../../engine/gi_laboratory.md) uses simple geometry and includes reproduction commands. Keep its paired paths, brute-force checks, sealed rooms, reversals, brief pauses and stop tests as low-cost diagnostics. Its CPU cache timers exclude parts of display and shading.

| Work | Result worth keeping | Limit on reuse |
|---|---|---|
| E1–3 and 2.5 | Fixed transport isolated diffuse exchange. Stable surface addresses, bounded histories and adaptive refresh enabled matched motion tests. | Hidden entries cannot request each other indefinitely. Check eviction and missing support separately from ray count. |
| [E4](../../engine/gi_experiment_4.md), E5–8 | More productive rays barely changed four-ray error and guide upkeep cost time. Spatial refinement, staggered updates and selective prediction separated scheduling from reconstruction. | Revisit guiding only with cheaper shared upkeep and independent probes. Keep direct evaluation as a separate control. |
| E9–12 | Stage profiling exposed the cost of path bookkeeping. Delta saved settled rays but replay stayed near .59 ms. Hold saved stationary work. History weighting captured much of the ranked scheduler's gain. | Require that incremental work skip whole batches. Compare against simple hold and stagger policies at equal work and equal error. |
| E13–17 | Prediction, confidence, localization and regional guidance helped different cases. E17 paired identical directions across shutter poses to measure signed changes on blocked and reopened paths. | A region's direct average cannot tell which indirect path closed. The shutter was an analytical absorber. Repeat the test on moving, reflecting geometry. |
| E18–20 | Correction improved stability, recovery changed stop behavior, and E20 froze E17 Visibility as v1 at `d06825776`. | Keep the accuracy, stability and settling controls separate. A solver can settle rapidly to a biased answer. |

### Real meshes, E21–27

- **Preserve hidden supply.** [E21](../../engine/gi_mesh_experiment.md) lost a lit wall under camera-driven eviction. [E22](../../engine/gi_persistent_experiment.md) protected emitter-connected sites. [E23](../../engine/gi_energy_experiment.md) separated incident light from reflectance at the hit, lifting primary gallery brightness from 57.82% to 94.06%. [Spatial error](experiments/21-26-mesh-transport.md) remained 30.6%.
- **Match repair to edit extent.** [E24](../../engine/gi_differential_experiment.md) propagated signed changes. [E25](../../engine/gi_selective_experiment.md) retained links outside changed bounds. [E26](../../engine/gi_indexed_experiment.md) indexed ray dependencies. Small blocker updates saved 53–61% on Android, while a broad reflector cost 22–26% more. Retain exhaustive replay and measure when rebuilding becomes cheaper. High link retention alone says little about scans and propagation.
- **Separate coverage from transfer.** [E27](experiments/27-transport-architecture.md#gate-review) cut fresh rays yet one dense variant still had 25.63% side error with zero misses. In a [separate sensitivity test](experiments/27-sensitivity.csv), evaluating the actual first hit reduced side error from 20.30% to 10.69%. Keep exact-hit direct evaluation as an intervention. If reusing a donor's remaining radiance, subtract its direct term first.

### Studies between E27 and E28

These studies isolated different losses. Their failures apply to the tested representations, workloads and budgets. None rules out persistent lighting as a component.

| Study | What failed | What a retest must change or establish |
|---|---|---|
| [Fixed layer](experiments/fixed-layer.md) | More samples on a shared grid left reverse views and later bounces underlit. | Test real receiver positions and hidden transfer independently. Separate first order from the tail. |
| [Split](experiments/split.md) | Dense coverage still overpredicted brightness. Screen visibility rows were expensive to rebuild on camera change. | Preserve side and orientation, then charge the cost of a newly visible receiver. Keep the black-reflector test. |
| [Bounded response](experiments/response.md) | Even the uncompressed graph failed parts of the gallery. Sparse directional probes lost detail. Source interpolation crossed walls. | Measure the uncompressed ceiling before tuning rank. Test source and receiver discontinuities independently, including discarded weight. |
| [Path reuse](experiments/reuse.md) | A shared mesh and normal can span a divider. Display filtering leaked even when transport passed closure. Fast relighting hid the cost of cuts. | Verify connections through final reconstruction. Check lit and dark receivers and compare fresh paths with reused suffixes. |
| [Finite area](experiments/area.md) | Constant face radiance lost within-face variation. Accurate first-order integration required costly private visibility bins. | Preserve partial occlusion and footprint extent. Compare projected-disk and nearest-hit integrals, charging construction on cuts. |
| [Shared visibility](experiments/shared.md) | Safe64 passed tested first-order quality, but exact visibility and changing light cells exceeded cost. Coarse shared layers lost detail. | Test conservative coverage, ambiguous cases and actual moving refill before extrapolating to more orders. |
| [Regional response](experiments/regional.md) | A compact lamp volume still lost moving shadow boundaries. Even the [uncompressed grid](experiments/regional-summary.csv) passed only 8 of 17 desktop views. | Charge cold supply, page indices, edits and return. Compare a lit hidden donor against a dark one behind identical visible geometry. |

### Runnable controls, E28–30

- [E28](experiments/28-functional.md) at `8957b661c` preserved camera-independent diffuse light, two-batch convergence and an opaque desktop atlas lookup. The 64-triangle room had 9,792 sites. Its lattice density and simple materials limit extrapolation.
- [E29](experiments/29-dynamic.md#correctness-and-quality) at `fa7f4538f` matched exhaustive graph replay across 156 comparisons per device. [Repair](../../../src/rendering/gi/motion.go) accounts for escape rays and failed donor guards that can reopen. Preserve [replay](../../../src/integration_testing/gi29/replay_test.go) alongside the [independent reference](../../../src/integration_testing/gi29/reference_test.go). Exact replay still had 8.31–10.17% settled indirect error against fresh walks across the five views.
- [E30](experiments/30-scale.md) at `ea36163bc` restored per-hit hard-shadow accuracy and introduced guarded reconstruction. Keep [city eviction and return](../../../src/integration_testing/gi30/city_test.go). Increasing 64 to 4,096 logical buildings held eight resident, with 864 triangles and at most 32 active pairs. That tests bounded discovery. Increase actual visible geometry, shading and active sources separately to test production scale.

## Rules for carrying evidence forward

1. **Check the light accounting.** In a cosine-weighted diffuse gather, divide by the full sample count, including escapes and blocked paths. Add emission independently of local albedo. Apply reflectance once per surface interaction. Keep sky, direct, first bounce, later orders and glossy response separable. Nonnegative row sums bounded by reflectance limit local gain. They do not prove global flux conservation.
2. **Expose both kinds of error.** For nonnegative linear luminances, report `sum(E)/sum(R)` and `sum(abs(E−R))/sum(R)`. Separate missing support, deficit and excess. Score blackout with absolute residuals. Compare to independent references and their uncertainty, including the first changed frame. Freeze held-out scenes and paths before tuning. A diffuse match says nothing about glossy quality.
3. **Preserve reproducibility.** Use the linked reports' reproduction sections at the recorded revision. Keep [E31 Full, Fast and Direct](experiments/31-hardware.md#reproduction), [CPU/SIMD controls](../../../src/integration_testing/gi31/cpu_test.go), [summary tools](../../../tools/gi31/summary.py) and the raw input definitions. Local logs and binaries are disposable. Preserve the recorded data and commands before retiring code. Retired E4 and E10 are documented outcomes, with no assumption that a runnable variant remains.
4. **Require a changed hypothesis.** Name the failing case, the new information or avoided work, the matched control, the time limit and the result that ends the test. Preserve the best working path. Compare the same production workload with GI off and on, charging all introduced work. Treat the original desktop and phone figures as historical controls until a current matched run exists.
