# Bounded multi-bounce response

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Acceptance](../ACCEPTANCE.md) · [Split](split.md)

Base 22d4781a0. Can local, bounded response replace dense transport while preserving energy, orientation and a usable mobile frame budget? Hold E28.

## Contract before measurement

Apply [split gates](split.md#predeclared-qualification) and all E27 gates simultaneously. Fit exclusively from geometry and input lighting, never reference images. Compare two ranks, two directional budgets and explicit Strata, with independent disjoint point positions and normals on new geometry. Check orders one, two through five, cumulative four, fifth and total. Apply 95–105% brightness to first, later sum and total and 15% absolute error to total per view. Report fifth and cumulative four as diagnostics. Keep Nocturne sweeps, return, stops, black-reflector pairs, closed rooms and a second walk stream near threshold. Require rebuild or invalidation on changes. Account for geometry extraction, cold fit, retained and temporary bytes, eviction and rebuild cost, every upload and view change. Compare camera-independent raster interpolation against direct-only with synchronization and real scene geometry. Require actual foreground mobile evidence for a game cost claim. A display proxy cannot qualify the solver. Compare only matched power and execution contexts for speed.

## Investigation

- Local factor and directional investigators own factored*.go and directional*.go. Independent verifier owns response_blind*.go. Coordinator owns foreground control, integration, combined design, regression and evidence. Source in [meshgi](../../../../src/integration_testing/gilab/meshgi), temporary data in $env:TEMP/kaiju-gi-response. Start with cooperative Vulkan under an Android foreground activity, then paired operators and adversarial tests. Control is 69.55 ms in the prior dozing run, with only 3 ms available for the complete GI frame.
- New fixture consists of seven instances and 1,932 triangles with opposing pleats, apertures and changed shadows. Score near, far, cross, low and upper at steps 1, 4 and 64, 16×9 offset rays with 1,024 walks. Isolate ranks 32/128/384 vs explicit on bit-identical high-resolution first terms. A cold eviction and screen and geometry replacement test follows.
- The focused Vulkan app measured 35.25/39.84/55.86 ms per Strata relight and 25.42% gallery error. Battery 35.5→36.0 C, thermal status zero. Try a fused ES3 raster lookup using per-vertex oriented addresses and a lighting texture supplied by a live solver. The first CPU gallery trial found 77.50% error for dense area factors and 54.67% for dense directional probes vs 28.21% for Strata. Test a combination using Strata's exposed face allocation and the local polynomial with incoming hit frequency as the measure. This prioritizes exchange within occupied volumes. Compare a mobile budget and detailed variant. Carry all original guards and explicitly measure setup dependencies on unseen lighting.
- Desktop rank isolation confirmed the far pleats score 7.21% error explicit and 15.46% rank 384. On low Nocturne even explicit has 81.93% error. Exchange HQ improves desktop gallery total error from 77.50% to 32.52%, costs 17.37 MB and regresses against the explicit Strata control. Before abandoning receiver-side compression, test an independent source-space ceiling. Keep the exact hit and visibility walks, interpolate lighting on fixed world-aligned cubic lattices of 1, .5 and .25 scene units, compare to independent held-out references for all five views. Report first/tail separately, energy and spatial gates unchanged. Include shifted grid, exact-lamp sensitivity, implied storage and tracing counts. Diagnostic desktop only. Never train on the reference.
- Source interpolation at .5 scene units passes the five view totals at both phases with exact receivers. The shifted unit grid misses later brightness on low (79.25%). Move to a finite falsification test on desktop. Store the responses at all 12,288 oriented receiver rows for each of eight .5-cell corners. Use 256 geometry walks per row, split between four face samples. Measure build and warm blends separately, a source near a sealed divider, and a variant masking corners invisible from the lamp. Report lost energy without redistributing blocked weights. No promotion from an offline intervention. Include all four distinct lamp cells with fixed seed layouts.
- With finite storage the gallery misses the gates. Increasing to 2,048 walks per row still yields 21.02% and 25.13% spatial error. A cross-wall test catches a leak when source corners fall in a disconnected compartment. Keep the actual-hit interpolation result as a diagnostic. Phone results already rule out promotion for area factors and the directional alternative. Complete paired trials, foreground raster parity and solver regressions.

## What ran

The [operator selector](../../../../src/integration_testing/gilab/meshgi/operator27.go) is opt-in. The renderer still has no default experimental GI. E20 remains an analytical reference and cannot take the GLB. E26 Indexed is the runtime control. E27 Fine is the quality control. Strata is the explicit five-pass oriented solver, with a separate cooperative Vulkan implementation. All candidates handle screens and scene revisions by fully rebuilding. All preserve arbitrary surface lookup and include the final albedo and source power once. A rejected path still has a reproduction command.

- [Factor](../../../../src/integration_testing/gilab/meshgi/factored.go) keeps a fine first term F. Build one positive area-weighted map R from fine values to local groups. P copies each coefficient to its members. With C = R T P, compile C + C² + C³ + C⁴ on the reduced domain. The full answer is F + P (C + C² + C³ + C⁴) R F. Never mix disconnected sampled components. If rank is exhausted the missing later contribution stays black. Small and large use 2,048 × 192 and 8,192 × 512 taps, 1 and 2 direct samples per row and ranks 128 and 384. A separate experiment varies only rank.
- [Directional](../../../../src/integration_testing/gilab/meshgi/directional.go) stores up to 64 × 32 or 768 × 96 spherical rays in free space. Evaluate direct shadows at the actual endpoints and retain six nonnegative cosine integrals at each order. Use one or four visible neighbors for recurrence. Lookup checks up to eight visibility segments to blend up to four eligible probes. The cost per arbitrary hit matters. There is no free full-screen stencil.
- Exchange uses the exposed-face layout of Strata, commits to its initial camera and light pilots and weights local groups by incoming tap counts. This estimates relative support with a bias toward finely sampled regions. The small variant uses 2,048 × 128, one direct sample, rank 128. The large one uses the explicit 12,288 × 352 graph, four direct samples, rank 256. Its first term matches Strata. Fresh gallery scenes can initialize from that view. The five disjoint tests start with a separate seed, then move the light and camera without a refit.
- [Blind verification](../../../../src/integration_testing/gilab/meshgi/response_blind_test.go) measures both sides of a rippled partition and views through staggered openings, then two new Nocturne views with different source positions and RGB powers. Require lit and shadowed hits, at least five new face normals on the pleats and at least ten changed visibility classifications. Keep hidden reflectors and the earlier blind room. All test geometry is local to the lab.

### Measurement scope

Ryzen 9 5950X, Windows build 26100, Go 1.27.5 amd64. Samsung SM-F936U1, Android 16 arm64. Nocturne has 36,308 triangles across 14 instances with 6,101,560 geometry bytes. Cache timing starts from a loaded scene. Four workers, 32 warm updates and three 120-frame trials per phase. Report median of means and median of nearest-rank p95. Windows short CPU intervals may quantize to zero. Repeats reverse solver order. The desktop trial was built before adding the Exchange selection flag to Factor, which adds eight bytes to the struct after alignment. The final stream run includes it. Use the larger memory count. The Android foreground probe runs a child with the app UID in private storage. No device clocks or power settings were changed.

Normalized spatial error is the sum of absolute indirect luminance differences divided by total reference luminance. Brightness is the ratio of total energies. Both count misses as black. Errors can exceed 100%. E27 settled worst includes the return and relocated lamp. Sweeps average eight independent targets. Nocturne uses 32×18 primary probes and 1,024 independent five-bounce paths. The first and later audit uses 2,048 walks with a separate 768-direction visible substitution. The response tests use a different rejection-sampled stream. The fifth order is the total less the first four. It is small and noisy. The cumulative first four and the fifth are diagnostics. No fitting used these measurements.

## Matched CPU comparison

All times are ms except lookup in ns. Memory is retained decimal MB, excluding the shared mesh. Error percentages are measured independently per architecture and device. Report values for each device because hit classification, support and the resulting hierarchy can differ. Worst settled and sweep below use the phone. [Full desktop](response-desktop.csv) and [Android tables](response-android.csv) include cold, p99, peaks, motion, stops, held-out energy, error, ray counts and failed checks.

| Operator | Desktop moving | Phone moving | Phone p95 | Worst settled | Mean sweep | Lookup ns | MB |
|---|---:|---:|---:|---:|---:|---:|---:|
| E26 Indexed | 2.070 | 8.040 | 10.016 | 56.91% | 46.14% | 774 | 14.03 |
| E27 Fine | 2.609 | 6.940 | 7.586 | 41.14% | 17.93% | 845 | 10.96 |
| Strata | 13.182 | 32.300 | 34.150 | 36.62% | 34.16% | 190 | 15.63 |
| Factor | .395 | 1.276 | 1.468 | 179.57% | 97.99% | 94 | 1.86 |
| Factor HQ | 2.246 | 6.894 | 7.010 | 82.00% | 73.29% | 108 | 14.77 |
| Directional | .313 | 1.129 | 2.101 | 113.01% | 57.73% | 9,425 | .17 |
| Directional HQ | 8.140 | 26.281 | 26.745 | 60.50% | 55.77% | 7,041 | 5.40 |
| Exchange | .396 | 1.406 | 1.557 | 87.33% | 57.47% | 144 | 1.60 |
| Exchange HQ | 6.945 | 25.542 | 26.905 | 41.38% | 37.62% | 223 | 17.37 |

- **Spatial error and brightness fail.** Every candidate fails on Nocturne. The three fast solves all have sweep error above 57%. Exchange improves the small Factor sweep by 40.52 percentage points on the phone at identical direct counts. Exchange HQ increases the explicit Strata sweep error and exceeds the memory cap. Factor HQ costs about as much as Fine with four times its sweep error. Fine passes the primary shot but misses 86 of 452 reverse probes. A camera no-op requires coverage evidence.
- **Stationary and fresh-ray checks pass on the fixed alternatives.** The seven new and explicit paths all skip the steady solve for unchanged input, including orbit. Android stationary means are at most .0011 ms against 2.57 ms for Indexed. All use zero fresh hemisphere and lamp discovery rays on each warm relight versus 354.43 fresh Indexed hemisphere rays. This still leaves 1,167–49,152 direct candidates to process. A single Directional arbitrary hit can also invoke eight occlusion checks. The lookup column is separate from solve time.
- **Startup changes the comparison.** Cold Android solves range from 10.34 ms for Directional to 4.93 seconds for Exchange HQ. The [tables](response-android.csv) charge startup through 32 updates and show additional moving updates to recover the difference relative to Indexed. Zero means the startup was already cheaper than Indexed at that point. Empty means no recurring saving. Factor HQ takes 2,725 subsequent moving frames for time and 11,045 for fresh hemisphere traces. The two measures exclude shading. Discovery and direct work are separately counted.
- **Response is immediate but biased.** The fixed alternatives react on the first change. On the [independent wall audit](response-audit-summary.csv) they have zero lag at step four relative to their own late answers. First-frame projection ranges from .939 to 1.231. Nocturne jump error for Exchange stays at 60.87% on frames one, four and 32. The same pattern holds for the other new paths. No extra stationary iterations repair this error. Indexed retains 8.34% relative wall lag after four frames.
- **Conservation is a separate gate.** The new candidates pass the blackout, RGB, diffuse peak bound and covered zero-leak screen and triangle closure tests. The Factor variants pass the cavity audit. Worst phone cavity ratios are 1.50 for Strata and Exchange, 1.21 for Directional and 1.11 for Directional HQ. Collected energy is biased even under a nonnegative pointwise bound. Leave those gates failed. Indexed leaks on closure. Positive hidden reflection is detected by all new modes.
- **Held-out tests distinguish failure sources.** The [independent room](response-held.csv), [earlier complex mesh](response-blind.csv), [new five-view test](response-disjoint.csv) and [first/later intervention](response-terms.csv) are separate populations. Desktop Exchange HQ improves gallery error to 32.52% versus 77.50% for Factor HQ. Despite identical first terms to Strata, Exchange HQ gives 65–140% later brightness across the five original views versus 86–107% for Strata. Both miss the 95–105% guard. In the new upper view Directional HQ has complete phone coverage and 95.77% total brightness, yet spatial error is 50.92%.
- **[Reverse timing](response-repeat27.csv) confirms the budget split.** The small Factor, Directional and Exchange means repeat at 1.403, 1.269 and 1.415 ms. Strata, Directional HQ and Factor HQ slow to 37.79, 31.11 and 7.97 ms, about 15–18% above their primary trials. The trial groups differ in thermal history. Avoid ranking close timing results.

### Eviction and invalidation

[Streaming trial](response-stream.csv) uses a single live operator. Drop the gallery, load the pleats, move geometry, insert a screen and return to a fresh gallery. The fixture explicitly retires data and forces a collection before each measurement. Check stale lookups and rebuild both edits independently. On both devices all seven operators reproduce coverage and RGB exactly at the test probes after both changes and reload. The price is a blocking rebuild. There is no background paging, serialization or incremental repair in these designs.

| Operator | Phone build ms | Geometry edit ms | Screen edit ms | Gallery reload ms | Highest phase heap bound MB |
|---|---:|---:|---:|---:|---:|
| Strata | 2,431 | 3,385 | 3,947 | 4,667 | 80.61 |
| Factor | 558 | 394 | 396 | 584 | 45.18 |
| Factor HQ | 4,658 | 3,471 | 3,393 | 4,513 | 111.51 |
| Directional | 14.30 | 12.21 | 11.49 | 11.75 | 16.25 |
| Directional HQ | 224 | 221 | 195 | 194 | 21.71 |
| Exchange | 433 | 342 | 441 | 427 | 34.86 |
| Exchange HQ | 4,950 | 4,472 | 4,163 | 4,989 | 85.66 |

These are single measurements of the solve in the streaming trial. The separate three-trial driver provides the main cold statistics. Additionally, loading the GLB and creating acceleration structures with warm filesystem cache costs 19–22 ms desktop and 44–74 ms phone on the first load for each mode. The heap upper bound adds phase-entry Go heap and all allocated bytes through completion, including garbage, test data, geometry and overlapping old state. It excludes nonheap, stacks, driver and GPU storage. Factor HQ finishes its first phone build with 92.04 MB allocated on the Go heap even though the retained operator is 14.77 MB. Every candidate allocates in motion. For example Exchange allocates 30,976 bytes over 16 updates and Directional 48,464. No zero-allocation or total working-set qualification.

## Is rank the bottleneck?

[Rank sweep](../../../../src/integration_testing/gilab/meshgi/response_blind_rank_test.go) holds the fine first term bit-identical, including its packed gather. Compare a float recurrence for orders 2–5 with the compiled polynomial. Use the same geometry, area witnesses, lights and directions in each pair. Matrix bytes are for two RGB vectors per entry including the dark row and column. The fine graph, indices and other scratch are additional.

| Desktop | Matrix bytes | Near error | Far error | Cross error | Low error | Upper error |
|---|---:|---:|---:|---:|---:|---:|
| Explicit | 0 | 5.24% | 7.21% | 5.53% | 81.93% | 58.02% |
| Rank 32 | 26,136 | 14.20% | 21.59% | 16.96% | 86.26% | 69.28% |
| Rank 128 | 399,384 | 12.80% | 18.93% | 15.54% | 86.26% | 69.28% |
| Rank 384 | 3,557,400 | 9.91% | 15.46% | 12.22% | 85.12% | 67.76% |

The pleats show a real compression loss. Even at rank 384, later brightness spans 88.9–113.4% versus 98.0–100.2% explicit. At the same time, the low gallery input already delivers only 19.7% of first-bounce brightness. Removing compression cannot repair that. A 512-rank response alone would take 6,316,056 bytes and exceed the 16 MB gate with this fine graph. The test rejects this projection and allocation. It gives no lower bound for every possible factorization.

[Android rank isolation](response-rank.csv) confirms the conclusion. The far pleats go from 7.21% to 15.57% at rank 384. The low gallery stays at 82.70% error even with explicit propagation.

## Can a light move between stored source positions?

The [source-space experiment](../../../../src/integration_testing/gilab/meshgi/response_source_test.go) asks a different question. If the lamp sits between eight stored positions, can we interpolate the final lighting instead of applying a transport matrix every frame? Use common 2,048-path walks at actual receiver hits, independent 4,096-path rejection-sampled references, fixed world cells and an offset of .37 cell along each axis. The eight inputs are the corners of the cell containing the lamp. They receive independent shadow checks on the shared paths. Both phases and all five disjoint views contribute to the ranges. Times, direct evaluations and paths in [source.csv](response-source.csv) are totals across treatments for each view, repeated on its rows.

| Cell pitch | Worst total error | Total brightness | First brightness | Later brightness |
|---|---:|---:|---:|---:|
| True lamp control | 5.02% | 99.45–100.36% | 99.48–100.81% | 97.34–100.22% |
| 1 | 17.20% | 94.70–112.35% | 95.68–114.41% | 79.25–108.24% |
| .5 | 7.47% | 98.62–102.44% | 98.56–103.57% | 95.67–100.21% |
| .25 | 5.75% | 99.48–101.09% | 99.51–101.60% | 97.22–100.21% |

This establishes a useful local smoothness result on these inputs. The closest pass, 95.67% later brightness, has little margin. No live implementation has access to the correct response at every receiver.

### Finite storage and visibility

The [finite table](../../../../src/integration_testing/gilab/meshgi/response_atlas_test.go) uses 12,288 Strata rows with four face samples per row. Store incoming RGB for orders 1, 2–4 and 5 at each of eight corners. Receiver albedo and lamp power multiply at lookup. A replacement cell discards the previous table. Geometry revisions invalidate it. Do not extrapolate. Warm blends recompute every row for a moving source inside the cell, including corner visibility. The step 64 label is the settled score schema for one blend. There is no history.

| View | Actual hit, .5 unshifted | 256 walks per row | 2,048 walks per row | 256 build |
|---|---:|---:|---:|---:|
| Near | 1.45% | 4.79% | — | 19.52 s |
| Far | 2.11% | 8.41% | — | reused |
| Cross | 1.62% | 6.18% | — | 20.16 s |
| Low | 4.04% | 24.22% | 21.02% | 9.73 s |
| Upper | 6.94% | 30.68% | 25.13% | 9.44 s |

The higher walk count costs 77.01 and 75.36 seconds per gallery cell. Even at matched samples per row, later brightness is only 79.16% and 89.76%. The receiver population, sampling and quadrature differ from the actual-hit experiment. More samples alone do not bridge the gap. In contrast, at 256 walks per row the new pleated room passes first, later and total checks. It would be easy to select the wrong design by testing only that room.

Median warm desktop times are .226–.233 ms per cell over three 120-frame runs after 32 warm updates, excluding lookup and rendering. Retained state is 9.11–9.38 MB, including 3,538,944 bytes of corner payload. At 256 walks the gallery requires 10,286,038 traces and 68,135,856 direct evaluations per rebuild on top of the 207 ms layout. A hypothetical 6 × 3 × 6 volume with .5 spacing has 13 × 7 × 13 shared corners. Payload alone would occupy 523,321,344 bytes at this precision. This is an illustrative extrapolation. Only one cell was resident.

An unmasked cell straddling a black wall leaks mean luminance .03342 over 60 covered probes. Visibility masking gives exactly zero and a positive .04636 when the lamp moves to the probes' side. It drops 31% and 57% of interpolation mass, respectively. Never redistribute blocked weights as extra light. None of the five disjoint lamp positions lost weight. This case therefore exposes an independent failure. The finite table is a desktop falsification experiment. No Android or streaming qualification is inferred.

## Hardware and display

### Cooperative Vulkan control

With the same 1280 × 720 offscreen kernels, the RTX 4070 repeat took .957 ms median, 1.301 ms p95 for a moving lamp and a static view. The SM-F936U1 in a focused activity took 35.25, 39.84 and 55.86 ms, median p95 52.99 ms, worst frame 59.17 ms. The previous dozing ADB run was 69.55 ms. Power state, temperature and execution context differ, so the comparison cannot attribute all of that gap to focus. Even 35.25 ms exceeds the complete 3 ms aspiration by over eleven times. Primary error was 25.41% desktop and 25.42% phone. Phone moving error was 28.80%. See [trials](response-gpurun.csv), [spatial checks](response-gpuquality.csv) and [view changes](response-gpuview.csv).

The queue waits for completion. Setup and readback are separate. On the phone the threaded BVH took 51.65 ms and 2.46 MB. Graph construction took 2.67 s. The gallery CPU G-buffer took 435.09 ms followed by 211.21 ms for 460,800 visible connections and 11.78 ms packing. Turning required 549.79 + 228.23 + 5.68 ms. A renderer can supply depth and normals, but that leaves the view-specific links. The device buffer totals 33.22 MB including 12.33 MB of lighting and the rest of the frame data. The CPU operator itself retains 15.63 MB. A rendered gallery capture shows the geometry and color response with mottled indirect lighting on the carpet. Visual plausibility does not satisfy the independent gates.

### Fused foreground raster

The [Android probe](../../../../tools/gi-probe.ps1) runs [real triangle draws](../../../../tools/gi-probe/Raster.java) in an ES 3 pbuffer on the Adreno 730. The [Go child](../../../../src/integration_testing/gilab/meshgi/response_raster_test.go) updates the live solver, packs per-row incoming RGB with source power and sends the padded RGBA32F table on request. A vertex shader fetches two oriented addresses. The fragment shader selects the appropriate side, applies albedo and shades the direct term. Both arms use identical expanded geometry and unshadowed direct light. The orbit retains the lighting texture and changes the camera. Time includes command exchange, table transfer, upload, raster and glFinish. No swapchain, presentation, shadow pass or competing game. The app is a foreground integration diagnostic, separate from Kaiju Vulkan.

Three blocks of 32 warm and 120 measured frames per arm, reverse arm order on the second trial. Report medians of block means, median of paired differences and median of live block p95. The paired difference can differ from a difference of medians.

| Mode | Direct ms | Live ms | Paired increase ms | Live p95 ms | Orbit paired increase ms |
|---|---:|---:|---:|---:|---:|
| Exchange | 3.483 | 8.099 | 5.342 | 10.662 | .335 |
| Exchange HQ | 3.737 | 32.597 | 28.860 | 35.428 | −.318 |

The apparent orbit saving is within timing variation. The first direct block for Exchange is 1.54 ms and subsequent blocks 3.48 and 3.65 ms. No claim that adding a vertex lookup speeds rendering. The first live increase spans 4.62–5.46 ms across blocks. HQ spans 25.34–30.24 ms. [Runs](response-raster.csv) give p99, peak and upload path timings. These are complete arm percentiles. There is no paired per-frame incremental p95 estimate.

**Where the small design spends its time.** The original live arm spent 4.52 ms median waiting for the child and uploading. An instrumented [second run](response-profile.csv) put the solve and CPU packing time into unused texel-zero alpha. All five PNGs match byte for byte. Median solve plus pack is **4.27 ms**, with a further **.40 ms** median in command transfer, copies, scheduling and texture submission. The standalone cache mean of 1.41 ms cannot predict this combined workload. Clock state, worker scheduling, rendering contention and packing are not individually isolated. Eliminating the process boundary alone would still leave this measurement over budget.

[Build costs](response-raster-build.csv) include 37–39 ms GLB load, 231 or 2,556 ms for the solver and 22–24 ms to export vertex addresses. EGL and GL setup took 35–40 ms plus initial frame warmup. The static VBO is 4,792,656 bytes (108,924 vertices, including 871,392 bytes for GI addresses). Both arms use the same stride. Uploads are 36,864 or 200,704 bytes per relight, zero per retained orbit step. Count the child buffer, Java heap array, direct buffer and texture separately. Diagnostic files, staging, capture buffers and driver memory are additional. No claim of a measured complete process peak.

[Pixel scores](response-raster-quality.csv) and [parity](response-raster-parity.csv) use the real indirect-only readback at two lamp extremes and a reverse camera. Read square-root encoded RGBA8 back into linear space, with no saturated sampled channels. Exchange gives 60.72%, 57.86% and 76.23% spatial error. HQ gives 41.66%, 42.03% and 34.67%. Relative disagreement with matching CPU vertex interpolation is only 1.03–2.33%. The CPU result at actual hits already misses by 33.91–78.04%. The rendered indirect images show flat regions and abrupt changes around prop edges. The direct term can hide these errors.

[Device conditions](response-conditions.csv) show battery temperatures from 35.5 to 39.7 °C and thermal status zero at sampled boundaries. This does not establish sustained clock, power or thermal stability.

## Decision and next experiment

**Terminate the fixed receiver-operator family. Hold E28.** Retain the controls, the visibility guard, the independent response tests and the foreground harness. No promotion. The spatial and brightness failures stand independently of timings. Near-equal-cost Fine and Factor HQ produce very different sweep errors. Even removing compression from the area graph fails in the gallery. Changing to directional probes trades storage for visibility queries and angular bias. The exposed-face combination avoids much of the area failure yet still loses spatial detail and costs more than the storage budget at high density. The finite lamp table fails even when allowed over a minute of construction per cell.

**Next major question — can actual surface hits share a small number of verified paths?** Replace the single value assigned to each receiver group. Sample real visible hits and a bounded independent pool of hidden hits. Share candidates across nearby receivers, then check the connecting segment, donor orientation and material for the current receiver. Keep a fresh independent sample stream to measure reuse bias. Compare direct sampling at a sparse set of real hits, path reuse with visibility checks, and reuse combined with small source-space tables for smooth later transport. The source experiment gives a reason to try this combination. It gives no license to precompute the whole lighting volume.

Start by bounding the number of path checks and display taps affordable in the foreground. Run the same reference and adversarial suite including newly revealed detail, unlit neighbors, a source straddling the divider, lamp jumps and a camera cut without history. Require all fixed gates plus synchronized foreground upload, reconstruction and view costs in the same configuration. Charge cold population, spills and hidden support. If exact hits at that budget cannot recover the first term, change the estimator before building temporal reuse. Carry the motion overlay forward only after the fixed design qualifies.

[Production gates](../ACCEPTANCE.md) remain open. No shipping Vulkan integration, dynamic geometry layer, full material and light support, 30-minute game test, power measurement, verified 2020 phone or matched Unity/Unreal comparison. Offscreen images do not establish presented-frame cost. TinyBVH SIMD is already in use. Further instruction-level work cannot recover absent lighting information.

## Verification and evidence

All eight regression commands below passed. The final profiling edit affects the tagged raster probe only. The tagged vet and test runs were repeated after it. The shared analyzer reproduces the previous milestone's two summaries byte for byte. The new analyzer verifies identities, configuration, paired references, term sums, coverage, samples, rank isolation, edits, foreground markers, frame counts and GPU summaries. Failed scientific gates remain in the CSVs even when the measurement harness passes.

Raw logs, captures, sources and analysis scripts are archived locally under %TEMP%/kaiju-gi-response/bounded-response.zip. No APK, signing key or game content file is required to analyze it. The committed baseline is 22d4781a0. All new research uses local changes. The response-prefixed tables next to this report are durable copies of the generated CSVs. For tables with both devices concatenate with a leading device column in desktop then Android order. The separate profile reruns Exchange with timing instrumentation. The earlier two raster runs preceded the timing side channel.

## Reproduce

PowerShell from the checkout. Use a new output directory. Tools on this machine were Go 1.27.5, Vulkan SDK glslc, Python 3.10+, a JDK with jar and keytool, and the Android SDK platform android-37.0 with build-tools 36.0.0. The app targets Android 35, minimum API 29. Allow only one workload per device. Desktop and phone may run concurrently. The desktop uses normal Go tests. The Android binary includes the gisplit tag. TinyBVH supplies its existing SIMD traversal. No new assembly. No game or content changes.

```powershell
$out="$env:TEMP/kaiju-gi-response"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$trial='strata,factor,factorhq,directional,directionalhq'
$pair='exchange,exchangehq'
$all="$trial,$pair"
$reverse='exchangehq,exchange,directionalhq,directional,factorhq,factor,strata'
$controls='indexed,fine'
function Start-ResponseDesktop($name,$modes,$suite){
    & ./tools/gi-operators.ps1 -Output $out -Name $name -Modes $modes -Suite $suite
}
function Start-ResponsePhone($name,$modes,$suite){
    & ./tools/gi-probe.ps1 -Adb $adb -Output $out -Name $name -Modes $modes -Suite $suite
}
Start-ResponseDesktop controls $controls fixed
Start-ResponseDesktop trial $trial response
Start-ResponseDesktop combined $pair response
Start-ResponseDesktop rank strata rank
Start-ResponseDesktop stream $all stream
Start-ResponseDesktop repeat $reverse speed
Start-ResponseDesktop blind $controls blind
Start-ResponseDesktop source strata source
Start-ResponseDesktop atlas strata atlas
Start-ResponseDesktop dense strata dense
& ./tools/gi-split-gpu.ps1 -Modes strata -Detail team -Name team -Output $out
Copy-Item -LiteralPath "$out/desktop/team/log.txt" -Destination "$out/desktop/team.txt"

Start-ResponsePhone team strata team
Start-ResponsePhone trial $trial response
Start-ResponsePhone controls $controls fixed
Start-ResponsePhone combined $pair response
Start-ResponsePhone rank strata rank
Start-ResponsePhone stream $all stream
Start-ResponsePhone repeat $reverse speed
Start-ResponsePhone blind $controls blind
Start-ResponsePhone raster-exchange exchange raster
Start-ResponsePhone raster-exchangehq exchangehq raster
Start-ResponsePhone profile exchange raster

python -B src/integration_testing/gilab/meshgi/compare_response.py "$out/desktop" "$out/android"
```

The temporary package org.kaiju.giprobe has no requested permissions. It displays its own activity when locked and keeps the screen awake during measurement. It never dismisses the lock, changes settings or records the system screen. The script refuses an existing package, uses a fresh build directory, loads files in private app storage, retrieves its own log and images, then uninstalls that package. Check the per-run device.txt and log.txt under android. The first successful team and trial runs sampled focus and interactive state at child log lines. Subsequent builds also latch focus loss or pause. A failed initial APK packaged a backslash in the scene path. The runner now uses a flat asset directory. Exclude all runs without a complete child PASS and foreground verification.

```powershell
Set-Location src/integration_testing/gilab
$env:KAIJU_GI_27=''
$env:KAIJU_GI_GPU=''
$env:KAIJU_GI_RASTER=''
go test -count=1 ./... ../../tinybvh/... ../../rendering/offscreen
go vet ./... ../../tinybvh/...
go vet -tags gisplit ./meshgi/...
go test -count=1 -tags debug,editor,filedrop,rawsrc -run '^TestGITexture' ..
go test -count=1 -tags purego ./meshgi/... ../../tinybvh/...
go test -count=1 -tags F64 ./meshgi/...
go test -count=1 -tags gisplit ./meshgi/...
go test -count=1 -race -cpu=4 ./meshgi/... ../../tinybvh/...
```
