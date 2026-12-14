# Jungle Ruins GPU profile

See [Lighting measurements](lighting.md#milestone-1-measurements) for game profile settings, matched visual comparisons and the 1080p traversal results.

**The renderer is back at [Phase 8E](#phase-8e-spatial-foliage-culling).** It uses incremental shadows and native resolution. The benchmark retains native temporal pass timings and can still compare archived reports from both experiments.

**[Phase 8E](#phase-8e-spatial-foliage-culling) reduced the 4K GPU frame from 23.91 to 23.10 ms.** Smaller frustum tests removed 18.2% of masked vertex invocations. All three timing pairs improved. The six largest full-detail cutouts retain every triangle and share their mesh buffers with the shadow passes.

**Two experiments were removed.** [Phase 9](#phase-9-persistent-shadow-pages) avoided rasterizing only 4% of requested pages during the 4K turn. [Phase 10](#phase-10-temporal-reconstruction) reduced GPU time by scaling raster and geometry together, but the reconstructed images lost fine detail.

## Phase 7 closeout

The benchmark retains incremental placement residency, compact shared visibility streams, cached and partially repaired depth, shared cascade classification, compact shadow vertices, per-cascade grass meshes, fence-based retirement, parallel recording and command reuse. Adaptive current-frame Hi-Z remains explicit in the profile. The optional pacing budget stays at zero during measurement.

The renderer now uses the original single-pass masked PBR camera path and the 7N shadow submission and receiver policy. Alpha-tested shadow casters still sample opacity. Ordinary virtual geometry still uses indirect drawing.

| Removed path | Evidence from the paired trials |
| --- | --- |
| [Masked camera depth replay](jungle_ruins_benchmark.md#phase-7b-masked-depth-prepass) | Moving GPU median rose 2.4% for selective replay and 32.1% for full replay. |
| [Single-sun masked shader and vegetation sorting](jungle_ruins_benchmark.md#phase-7c-masked-shading-and-vegetation-ordering) | Specialization saved 0.035 ms of moving wall median while adding 0.241 ms to recording. Sorting increased masked fragment work. |
| [Shadow multi-draw and extra receiver cuts](jungle_ruins_benchmark.md#phase-7o-multi-draw-shadow-submission-and-receiver-cuts) | Multi-draw saved 42.9% of submissions and increased shadow time in all three isolated pairs. Extra cuts removed only 0.20% of far masked fragments. |

Existing callers can drop `SetMaskedDepthPrepass` and `SetMaskedFrontToBack`. The comparison tools still accept old controls with the retired options disabled. Use the historical builds linked from the experiment notes to analyze active variants.

The 720p validation replay passed all 150 image comparisons against the archived 7N reference, including all 144 moving poses. Maximum RGB RMSE was 0.274 on the 0–255 scale. At most 68 of 921,600 pixels per image changed by more than eight levels in any channel. Vulkan validation reported no warnings or errors.

## Phase 8 native resolution sweep

The same Blender 5.3 export and executable ran on Windows with Go 1.27.0, a Ryzen 9 7900X, 24 logical processors, an RTX 4080 SUPER and NVIDIA driver 621.47. This is a debug/editor integration build. The route includes a cold detail flush, a full turn, a canopy crossing, a foliage close-up, an aerial view and a return cut. All 144 poses count. Each launch warms up for 180 frames and checks 360 stationary frames before moving.

Each resolution has three unpaced timestamp runs and one separate Vulkan pipeline statistics run. Queries can affect command recording, so only timestamp runs contribute timing data. The 32 MiB detail pool, 4 MiB upload budget, two-pixel geometry error, TAA, camera path, sun and shadow settings stay fixed. The rendered pixel count and selected detail both change with resolution.

### Frame times

Times are in milliseconds. Each entry is the median of three launch statistics except the last column, which counts all 432 measured wall frames. Each launch uses nearest-rank percentiles and throughput of 144 divided by total traversal wall seconds. CPU and GPU intervals overlap.

| Output | GPU p50 | GPU p95 | GPU p99 | Wall p50 | Wall p99 | FPS | Wall > 16.67 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 5.87 | 10.27 | 12.42 | 5.82 | 13.09 | 156.4 | 0 |
| 1080p | 9.45 | 18.50 | 22.55 | 9.43 | 23.54 | 98.0 | 38 |
| 1440p | 13.17 | 28.16 | 33.46 | 13.50 | 34.80 | 66.8 | 152 |
| 4K UHD | 24.27 | 46.58 | 59.42 | 24.90 | 60.95 | 37.8 | 315 |

### GPU milliseconds per frame

Each cell is the median of three run means. Cascade times are part of shadow time. GPU total also includes work outside the opaque and shadow intervals. Frames with no shadow draws contribute zero to the shadow mean.

| Output | GPU total | Opaque | Shadows | Near | Middle | Far |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 6.39 | 3.59 | 2.39 | 0.76 | 0.69 | 0.93 |
| 1080p | 10.12 | 5.73 | 3.48 | 1.04 | 1.08 | 1.37 |
| 1440p | 15.00 | 8.56 | 4.85 | 1.30 | 1.54 | 1.99 |
| 4K UHD | 26.66 | 15.73 | 7.49 | 1.72 | 2.22 | 3.54 |

The three slowest GPU poses, ranked by the median time at each pose, were 136, 3 and 4 at every resolution. The return cut at pose 136 took 62.48 ms at 4K, including 31.64 ms opaque and 27.62 ms in shadows. The turn at pose 4 took 58.62 ms, including 33.71 ms in shadows. The far cascade alone took about 20 ms at pose 3. Treat the turn and the return as distinct stress cases when comparing future changes.

### Individual timing runs

All 12 timing runs completed 360 warmed idle frames each with zero Go heap allocations, allocated bytes and garbage collections. This covers stationary frames only. The timed moving interval includes streaming.

| Output | Run | FPS | GPU p99 | Wall p99 | Worst wall | CPU recording p99 | Wall > 16.67 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 1 | 156.39 | 12.51 | 13.06 | 16.66 | 6.90 | 0 |
| 720p | 2 | 157.11 | 12.42 | 13.09 | 16.23 | 5.89 | 0 |
| 720p | 3 | 153.17 | 12.42 | 13.70 | 13.71 | 5.36 | 0 |
| 1080p | 1 | 98.01 | 22.03 | 22.15 | 24.38 | 6.63 | 13 |
| 1080p | 2 | 97.87 | 24.17 | 24.36 | 24.77 | 6.57 | 13 |
| 1080p | 3 | 98.27 | 22.55 | 23.54 | 24.94 | 5.97 | 12 |
| 1440p | 1 | 66.65 | 37.09 | 38.05 | 40.10 | 7.52 | 53 |
| 1440p | 2 | 68.18 | 33.46 | 33.80 | 40.35 | 6.41 | 49 |
| 1440p | 3 | 66.85 | 33.27 | 34.80 | 41.22 | 6.58 | 50 |
| 4K UHD | 1 | 38.09 | 58.62 | 60.95 | 63.52 | 13.67 | 105 |
| 4K UHD | 2 | 37.02 | 61.07 | 61.54 | 64.15 | 6.46 | 105 |
| 4K UHD | 3 | 37.78 | 59.42 | 59.24 | 61.48 | 6.70 | 105 |

### GPU work per pose

Mean shader invocations in millions over the 144 diagnostic poses, including frames with no shadow updates. Camera counts combine early and late draws. Masked columns are subsets. Fragment counts include invocations that discard. They do not measure unique pixels or time spent in a shader. All 576 counter samples had complete query ranges.

| Output | Camera vertices | Masked vertices | Camera fragments | Masked fragments | Shadow vertices | Masked shadow vertices | Shadow fragments |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 15.85 | 10.89 | 7.10 | 5.56 | 13.88 | 8.85 | 17.82 |
| 1080p | 25.92 | 17.62 | 15.93 | 12.24 | 28.58 | 18.17 | 17.93 |
| 1440p | 38.62 | 26.34 | 28.03 | 21.17 | 45.64 | 29.48 | 17.95 |
| 4K UHD | 75.46 | 50.77 | 61.76 | 45.45 | 86.00 | 54.89 | 19.03 |

From 720p to 4K, nine times as many output pixels produced 8.70× camera fragment invocations. Masked materials accounted for 74% of camera fragment invocations at 4K. The opaque interval includes geometry, material and visibility work. These counters alone cannot separate texture bandwidth, arithmetic and rasterization costs.

Shadow vertex invocations grew 6.20× while shadow fragment invocations grew only 6.8%. Updated pages rose from 157,377 to 163,913. At pose 3 alone, masked shadow vertex invocations rose from 54.87 million to 306.44 million. In this baseline the camera pixel scale selected the static instance detail band even for directional casters. The [grass override](../../src/integration_testing/jungle_traversal.go) substituted a coarser mesh for certain bands.

## Phase 8A shadow detail

The [paged placement renderer](virtualized_geometry.md#independent-shadow-detail-for-paged-placements) can stage shadow leaves that belong to a different detail band from the camera. Jungle Ruins uses this for the existing single-section Grass_A and Grass_B proxies across all three cascades. It multiplies radius divided by distance from the shadow anchor by 1,536, three eighths of the 4,096-texel map width. This is an empirical angular budget for the cards. The existing [per-cascade mesh mapping](jungle_ruins_benchmark.md#phase-7l-grass-shadow-detail) follows that selection. The camera keeps its original detail. Virtual mesh clusters already use the light projection.

**The separation is partial.** The rest of the repeated meshes retain their matching silhouettes. Applying a single 2,048 scale to every prototype changed 0.92% of opening pixels beyond eight levels at 720p. Applying it only to the far cascade changed 2.54% at 4K. Including moss alongside grass at 1,536 changed 4.57% at 4K. All exceeded the 0.10% limit. These variants were discarded. Replacing the remaining silhouettes requires better shadow proxies or an independent way to preserve contact shadows.

### Timings against Phase 8

The comparison uses the archived Phase 8 sweep above and a fresh sweep on the same system with the same settings. Each value is the median of three launch statistics, except the last column, which counts all 432 wall frames. Times are milliseconds. The timestamp runs exclude moving captures, validation and pipeline statistics. The two builds ran in separate sessions, so the timing differences include run-to-run variation.

| Output | FPS before → after | Mean shadows | Mean total GPU | GPU p99 | Wall p99 | Wall frames over 16.67 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 156.39 → 154.73 | 2.385 → 2.384 | 6.39 → 6.44 | 12.42 → 12.35 | 13.09 → 14.24 | 0 → 1 |
| 1080p | 98.01 → 97.94 | 3.482 → 3.422 | 10.12 → 10.18 | 22.55 → 21.43 | 23.54 → 22.51 | 38 → 36 |
| 1440p | 66.85 → 68.56 | 4.848 → 4.638 | 15.00 → 14.66 | 33.46 → 31.40 | 34.80 → 32.73 | 152 → 155 |
| 4K UHD | 37.78 → 39.45 | 7.495 → 6.935 | 26.66 → 25.55 | 59.42 → 53.45 | 60.95 → 54.04 | 315 → 311 |

The clearest gain was at 4K. All three shadow means (6.935, 6.940 and 6.885 ms) were below the best baseline (7.411 ms). Median shadow time at turns 3 and 4 fell from 32.49 and 33.71 ms to 27.93 and 28.94 ms. The return cut at 136 fell from 27.62 to 24.11 ms in shadows. Mean opaque time also fell from 15.73 to 15.26 ms, so the measured 4.4% throughput gain cannot all be attributed to the shadow change.

At 1440p, the three runs delivered 68.56, 62.90 and 68.95 FPS. The second run had a 9.30 ms opaque mean and 4.87 ms shadow mean. The median improved while the count over budget rose. At 1080p throughput was flat. At 720p throughput fell 1.1% with essentially unchanged shadow time. The one missed frame was pose 98 in run three, with 20.69 ms wall time, 11.40 ms in presentation and 5.36 ms on the GPU.

All 20 candidate launches recorded zero Go heap allocations, allocated bytes and collections across 7,200 warmed stationary frames. This excludes moving frames. The candidate executable SHA-256 was `25322f33c2847a9e634dd37f130c8bba8afde160c9295c44fd5d15c0b54190b3`.

### Image checks

The Phase 8 executable and the candidate used the same export, camera, driver and settings at each size. Separate Vulkan validation runs used `KAIJU_TRAVERSAL_CAPTURE=all`. The [comparison tool](../../src/tools/jungle/cmd/junglecheck) checked the opening frame, five settled checkpoints and all 144 moving poses at each size. All 600 comparisons passed, with matching visibility counts and clean validation. The maximum count of pixels with an absolute difference above eight levels in any channel occurred at moving pose 143 in every size. This is a route-specific tolerance check. Individual pixels can still change substantially.

| Output | Maximum RGB RMSE out of 255 | Maximum pixels above eight | Share |
| --- | ---: | ---: | ---: |
| 720p | 0.531 | 293 | 0.032% |
| 1080p | 0.696 | 1,015 | 0.049% |
| 1440p | 0.815 | 2,420 | 0.066% |
| 4K UHD | 0.945 | 6,807 | 0.082% |

The 16 timing and counter launches also passed all 96 opening and checkpoint comparisons against their corresponding baseline runs. The initial overlapping 4K reference and diagnostic launches lost the Vulkan device. Both were excluded. The replacement reference and the reported sweep ran sequentially.

### GPU work after separating grass detail

Pipeline statistics are millions of shader invocations. The first two columns average the entire route. The last two isolate the masked shadow work at the turn. Counters were collected separately from the timestamp runs.

| Output | Shadow vertices before | Shadow vertices after | Reduction | Pose 3 masked before | Pose 3 masked after |
| --- | ---: | ---: | ---: | ---: | ---: |
| 720p | 13.88 | 13.60 | 2.0% | 54.87 | 52.54 |
| 1080p | 28.58 | 27.07 | 5.3% | 111.44 | 97.92 |
| 1440p | 45.64 | 42.52 | 6.8% | 182.57 | 151.99 |
| 4K UHD | 86.00 | 79.14 | 8.0% | 306.44 | 232.24 |

Staged placement counts, virtual geometry and placement upload bytes, full cascade redraws and updated pages matched the baseline at all 576 counter poses. Mean camera vertex invocations changed by less than 0.001% per resolution. Shadow vertex invocations still grew 5.82× from 720p to 4K. The remaining camera-linked casters dominate that growth.

## Phase 8B opaque stems

The [traversal cooker](virtualized_geometry.md#opaque-stem-shadows) now simplifies the opaque stems in each camera band for the middle and far directional cascades. It retains the original end rings, caps and bends above a 0.002 prototype-space tolerance. The near cascade and camera use the same geometry as Phase 8A. The grass policy stays in place. There is no new switch. This change applies to the paged Jungle traversal. It does not change the general mesh importer, the fixed-window scene test or the virtual cluster selector.

The Blender 5.3 export yields 54 additional meshes with 318,758 vertices. Together these replace 840,752 triangles with 600,720 before instancing. For example, the full RiverForest_01 branch section falls from 138,066 to 90,566 triangles. RiverSeedling_01 goes from 2,920 to 2,050. The additional geometry costs about 47 MiB of GPU buffer payload at the tested precision, including the regular vertex and index buffers and packed shadow vertices. This estimate excludes driver allocation overhead and temporary cooking and upload storage.

### Rejected leaf variants

Preserving the outline of a leaf's UV chart was insufficient. Replacing interior triangles can change which light samples pass the opacity test. A version with 0.005 local leaf tolerance in both outer cascades plus the stem change reduced 4K shadow vertex invocations by 11.7%. It changed 15,985 pixels above eight levels in the worst of six checks (0.193%). Restricting leaf reduction to the far cascade still changed 8,783 pixels (0.106%) and exceeded the RMSE limit. Both failed at the opening, return and pose 52. The leaf reducer was removed. All masked tree sections retain their Phase 8A geometry.

### Hardware counters against Phase 8A

Millions of vertex shader invocations per frame, with separate pipeline-statistics launches. Pose 3 is the sharp turn. Counters include all three cascades.

| Output | Solid before → after | Masked after | Total before → after | Reduction | Pose 3 total before → after |
| --- | ---: | ---: | ---: | ---: | ---: |
| 720p | 5.03 → 4.68 | 8.57 | 13.60 → 13.25 | 2.6% | 75.83 → 71.36 |
| 1080p | 10.41 → 9.08 | 16.66 | 27.07 → 25.74 | 4.9% | 146.41 → 134.35 |
| 1440p | 16.16 → 13.48 | 26.36 | 42.52 → 39.84 | 6.3% | 225.51 → 205.70 |
| 4K UHD | 31.11 → 24.31 | 48.03 | 79.14 → 72.34 | 8.6% | 358.01 → 321.09 |

The shadow vertex ratio between 4K and 720p fell from 5.82× to 5.46×. At 4K, 66% of remaining shadow vertex work is masked. Mean camera and masked shadow invocations stayed within 0.001% of Phase 8A at each size. Staged placements, placement and geometry upload bytes, shadow dispatches, full cascades and updated pages matched at all 576 counter poses.

### Phase 8B timing and quality

These are medians of three 144-pose launches per size on the RTX 4080 SUPER with the same scene, camera, settings and driver as the archived Phase 8A runs. Times are milliseconds. Statistics and validation ran separately.

| Output | FPS, 8A → 8B | Mean shadows | Mean GPU | GPU p99 | Wall p99 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 720p | 154.73 → 149.19 | 2.384 → 2.468 | 6.44 → 6.62 | 12.35 → 13.50 | 14.24 → 14.68 |
| 1080p | 97.94 → 94.99 | 3.422 → 3.464 | 10.18 → 10.38 | 21.43 → 21.20 | 22.51 → 23.32 |
| 1440p | 68.56 → 68.19 | 4.638 → 4.515 | 14.66 → 14.68 | 31.40 → 31.72 | 32.73 → 32.64 |
| 4K UHD | 39.45 → 39.96 | 6.935 → 6.732 | 25.54 → 25.27 | 53.45 → 51.89 | 54.04 → 52.74 |

At 4K, all three shadow means (6.743, 6.682 and 6.732 ms) were below the best archived 8A run (6.885 ms). Shadow time at poses 3 and 4 fell from 27.93 and 28.94 ms to 26.45 and 27.28 ms. At 1440p the shadow savings did little for total frame time. Median time to the scene-cooked log across the 12 timing launches rose from 12.50 to 13.17 seconds.

Lower resolutions lost throughput against the archive. The third 720p launch recorded a 16.36 ms CPU recording spike and delivered 125.91 FPS. It remains in the sample. A fresh single run of the unchanged Phase 8A binary produced 144.72 FPS at 720p, 93.61 at 1080p and 39.04 at 4K. The low-resolution losses against the archive are within the observed variation between sessions. A single fresh control cannot establish a speedup.

The 20 launches passed 696 image checks against Phase 8A. The four validation launches covered every moving pose plus the opening and five checkpoints. The other 16 launches each contributed six images. Vulkan validation reported no warnings or errors. The 7,200 warmed idle frames recorded zero Go heap allocations, allocated bytes or garbage collections.

| Output | Maximum RGB RMSE on a 0–255 scale | Maximum pixels above eight levels | Share |
| --- | ---: | ---: | ---: |
| 720p | 0.313 | 73 | 0.0079% |
| 1080p | 0.337 | 256 | 0.0123% |
| 1440p | 0.455 | 693 | 0.0188% |
| 4K UHD | 0.634 | 3,108 | 0.0375% |

**Cumulative image drift matters.** Against the original Phase 8 control, the first timed run passed all six checks at 720p, 1080p and 1440p. At 4K, 13 of the 150 validation captures exceeded RMSE 1.0 or the 0.1% limit on pixels differing by more than eight levels. These were the opening, settled return and moving poses 0, 30, 31 and 136–143. Peak RMSE was 1.125 and the largest pixel count was 9,747 (0.118%). Keep the original reference alongside the previous phase when evaluating further shadow changes.

A separate 4K test tightened the local tolerance to 0.0005. It passed all 150 validation comparisons against each reference, with peak RMSE 0.964 against Phase 8. Only 14 meshes qualified. Shadow vertex work fell 4.7% against 8A, but mean shadow times were 7.091, 7.185 and 6.896 ms. The first two runs also had slower opaque passes. This test did not demonstrate a repeatable timing benefit. The traversal retains 0.002 based on the direct 8A comparison. It does not meet the cumulative 4K image target.

## Phase 8C masked camera shading

### What the shader can save

The timing runs used the archived Phase 8B executable with counters off. The control and three probes each ran three complete 144-pose 4K traversals. The second round reversed the first and the third changed the order again. The table gives mean opaque GPU time per launch in milliseconds. The last column is the median of the three **within-round** reductions from control.

| Masked camera shader | Round 1 | Round 2 | Round 3 | Median saving |
| --- | ---: | ---: | ---: | ---: |
| Control | 16.69 | 16.93 | 15.20 | — |
| Coarse | 15.75 | 14.94 | 14.79 | 0.94 |
| Material | 14.19 | 15.49 | 14.05 | 1.43 |
| Coverage | 13.53 | 14.36 | 13.19 | 2.57 |

Removing the masked work after the alpha test saved 2.01–3.16 ms. Even the coverage probe averaged 23.24 ms for the whole GPU frame and 29.19 ms for the opaque interval during the return cut (medians of three launch means). Neither approaches the 16.67 ms frame budget. Keeping material evaluation cost 0.66–1.13 ms over coverage. The coarse and material probes traded places in the second round. Given the 1.73 ms spread in unchanged controls, avoid ranking small changes by these differences. Use these fresh controls for the probes. The original Phase 8B timing is a separate session.

### Measurement method

The [shader probes](../../src/tools/jungle/cmd/jungleprofile/variants.go) run in isolated copies of the raw editor content. They replace only the masked camera fragment shader. Every probe keeps the base texture lookup, the 0.5 alpha cutoff, depth writes and the three color attachments. The optimized control must match the shipped SPIR-V byte for byte. Diagnostic images intentionally differ, so compare the opaque GPU timestamps. Changing the material outputs can affect downstream passes.

| Probe | Work after the base texture and alpha test |
| --- | --- |
| Control | Shipped two-sided masked PBR |
| Coarse | Full lighting with the coarsest available mip for non-base material lookups |
| Material | Normal mapping, albedo, metallic, roughness, occlusion, transmission and emission consumed by diagnostic outputs, with lighting and indirect material packing removed |
| Coverage | Base color and geometric normal written directly |

The coarse probe changes filtering, cache locality and shading inputs together. It leaves the base color and alpha fetch at full quality. The installed Nsight Systems build did not support GPU metrics on this card. These timings cannot establish DRAM bandwidth, a cache hit rate or the cost of the alpha lookup. The opaque interval also includes solid draws and virtual geometry compute. GPU stages overlap, so differences between probes are workload sensitivities and cannot be added as independent costs.

The existing `KAIJU_GPU_STATS=1` diagnostic now pairs each pipeline statistics range with a precise occlusion query when supported. Both pools use the same frame fence. With statistics disabled there is no occlusion pool or query recording. `SamplesPassed` counts samples surviving per-fragment tests at draw time, including later overwrites. The Jungle camera is single sampled. Summing early and late fragment invocations per output pixel indicates repetition of shader work. Dividing those invocations by passing samples includes partial quads, depth rejection and cutouts. Neither ratio isolates alpha rejection or counts unique visible pixels. Check `PreciseOcclusion` before interpreting the results.

### Camera work

The separate Phase 8C counter build ran the control at all four resolutions. Each count is the mean per frame in millions for masked camera draws. The last two columns divide totals across all 144 poses.

| Output | Vertex invocations | Primitives after clipping | Fragment invocations | Passing samples | Invocations per output pixel | Invocations per passing sample |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 10.89 | 4.05 | 5.57 | — | 6.04 | — |
| 1080p | 17.62 | 6.03 | 12.23 | 3.55 | 5.90 | 3.44 |
| 1440p | 26.34 | 8.90 | 21.18 | 6.34 | 5.74 | 3.34 |
| 4K UHD | 50.77 | 17.19 | 45.41 | — | 5.47 | — |

**Missing occlusion results.** The 720p and 4K controls intermittently returned zero late masked samples despite millions of fragment invocations. The final sweep captures had 1 and 25 affected poses respectively. Vulkan validation reported no errors or warnings at either size. Reversing query nesting in a separate build did not reliably resolve the issue and was discarded. The cause is open. The runner keeps rejected captures and repeats incomplete counter runs up to twice. If any pose still lacks masked samples, it warns and leaves all passing-sample columns blank for that launch. The separate pipeline statistics pool still supplied complete invocation counts. Timing runs never use either pool.

The three 4K diagnostic shaders each returned complete occlusion counts, averaging 13.89–13.91 million passing masked samples per frame. The separate reversed-query 4K control returned 13.89 million and the validation-enabled 720p control returned 1.56 million. These are cross-checks only. Neither replaces missing data in the table. Mean 4K masked fragment invocations for the diagnostics were within 0.12% of control.

All 19 sweep launches passed the warmed idle check with zero Go heap allocations, zero bytes and zero GCs over 6,840 frames. Camera fingerprints, staged placements, streaming and shadow updates matched within each resolution. The seven control captures and one additional 4K run of the Phase 8C build with counters disabled passed all 48 checkpoint comparisons against 8B. No production shader or geometry changed.

At 4K the return is especially expensive even though the camera runs fewer masked fragments than at pose 24. Times below are medians across the three launches at each pose.

| Pose | Masked vertices (M) | Clipped output (M) | Masked fragments (M) | Control opaque ms | Coverage opaque ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| 3, sharp turn | 86.56 | 32.44 | 58.23 | 23.13 | 17.01 |
| 24, end of turn | 73.37 | 25.65 | 60.52 | 19.34 | 14.13 |
| 136, return | 107.08 | 43.41 | 58.11 | 35.30 | 29.99 |

Across poses, median control opaque time correlated more strongly with masked vertex invocations (Pearson r = 0.94) and primitives after clipping (0.90) than with masked fragment invocations (0.49). These observations cannot distinguish vertex fetch, triangle setup, rasterization and visibility compute. Next, isolate camera geometry by holding resolution, the fragment shader and shadow selection fixed. Measure which prototype and detail bands contribute the extra primitives at the return. Require a repeatable GPU reduction and image checks against both 8B and the original Phase 8 reference before changing the camera detail policy.

## Phase 8D camera geometry

**The aerial view taught the renderer to skip depth culling, and that decision survived the cut back into dense foliage.** The opening and return are the same view. The opening used current depth and ran 62.48 million masked vertex invocations. The return bypassed current depth on all eight frames and ran 107.08 million per frame.

After three low-rejection samples, [adaptive occlusion](virtualized_geometry.md#current-frame-instance-occlusion) skips 30 eligible passes before probing again. The control bypassed poses 101–130, probed at 131 and bypassed 132–143. Pose 136 starts a new shot. Its explicit `ResetTemporalHistory` already tells the renderer about the cut. The schedule now includes that revision so the first eligible pass tests fresh depth. The revision also disqualifies old feedback still in flight. Ordinary camera movement and jitter preserve the schedule. No new runtime setting, shadow policy, geometry asset or shading change is required.

### What changed at the cut

Separate 3840 × 2160 pipeline statistics captures on the RTX 4080 SUPER. Counts are millions of masked camera operations. Input primitives come from Vulkan input assembly. Clipped output counts primitives produced by clipping, which can also split a triangle.

| Pose and policy | Input triangles | Vertex invocations | Clipped output | Fragment invocations |
| --- | ---: | ---: | ---: | ---: |
| 0, opening | 30.43 | 62.48 | 21.38 | 53.97 |
| 24, turn | 35.29 | 73.37 | 25.65 | 60.34 |
| 136, inherited cooldown | 52.73 | 107.08 | 43.41 | 58.07 |
| 136, reset on cut | 30.56 | 62.74 | 21.50 | 54.21 |

Only poses 136–143 changed masked input counts. The control split 102 of 144 poses and the new schedule split 110. All 144 shadow input primitive counts matched for both solid and masked draws. Averaged over the whole path, masked vertex work fell from 50.77M to 48.30M per frame. The effect is concentrated at the cut.

The [attribution build](../../src/rendering/jungle_profile.go) opens a pipeline statistics range for each masked camera group and copies the selected placement IDs after the opaque pass. The readback follows the same frame fence as its counters. Each paged draw must submit exactly its triangle count times its selected placements. Unique referenced indices are recorded separately from measured vertex shader invocations. A placement with multiple sections contributes once per drawn section.

The original schedule produced 12,915 nonempty paged groups. Poses 15–18 also drew the scene's single masked, non-paged virtual geometry section, `BanyanForest_01_Translucent`. At pose 15 the difference between all masked draws and the paged groups was 3,289,725 input triangles, 7.34M vertex invocations and just 9,266 fragment invocations. This work is in the camera totals and excluded from the placement samples below.

Both attribution captures matched the input and clipped primitive totals of their independent counter runs at all 144 poses. The revised schedule captured 12,843 nonempty groups. The table shows measured masked vertex invocations in millions for selected prototypes. RiverForest names omit the common `_Animated_Translucent` suffix.

| Prototype | Opening | Turn 24 | Return 136, control | Return 136, reset |
| --- | ---: | ---: | ---: | ---: |
| Moss_01 | 3.35 | 0 | 12.87 | 3.43 |
| Moss_02 | 3.34 | 0 | 12.86 | 3.42 |
| Moss_03 | 3.59 | 0 | 13.09 | 3.67 |
| Grass_B_05 | 6.50 | 5.63 | 9.76 | 6.50 |
| RiverForest_01 | 7.73 | 11.99 | 8.04 | 7.73 |
| RiverForest_03 | 5.18 | 9.83 | 5.50 | 5.18 |
| RiverForest_05 | 9.89 | 7.74 | 10.20 | 9.89 |

Moss and grass contributed 88.5% of the original 44.60M vertex increase from pose 0 to 136. In the 12–40 pixel moss band alone, the reset reduced selected placements from 1,608,608 to 433,227. Each placement contributed 12 triangles and 24 vertex invocations, saving 28.21M invocations. Just 10.3% of the original triangles in this band missed all pixel centers in the geometric estimate below. Most of the savings came from rejecting whole placements behind occluders.

### Camera cut timing

Each cell compares the inherited cooldown with the reset. The 4K traversal ran three pairs of fresh processes in control-first, reset-first and control-first order. Timing runs had 180 warmup frames, 360 idle frames, 144 moving poses, adaptive current depth, incremental shadows, TAA, a 32 MiB pool and 4 MiB uploads. Validation, pipeline statistics, per-draw readbacks and moving screenshots were off. The last row is the median of the three per-launch values in each column.

| Round | Mean opaque ms | Mean GPU ms | GPU p99 ms | Return opaque ms | Return GPU ms | Wall FPS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 14.940 → 13.926 | 24.673 → 23.446 | 51.993 → 49.421 | 30.618 → 16.787 | 37.285 → 23.339 | 40.43 → 42.59 |
| 2 | 14.946 → 14.131 | 24.726 → 23.966 | 51.443 → 50.732 | 30.793 → 16.696 | 37.577 → 23.607 | 31.85 → 33.45 |
| 3 | 14.831 → 14.124 | 24.582 → 24.008 | 51.443 → 50.637 | 30.660 → 16.715 | 37.432 → 23.626 | 28.90 → 27.09 |
| Median | 14.940 → 14.124 | 24.673 → 23.966 | 51.443 → 50.637 | 30.660 → 16.715 | 37.432 → 23.607 | 31.85 → 33.45 |

**Mean GPU time fell 36.9% over the eight return poses and 2.9% across the full traversal.** At the first return frame alone, pose 136, median opaque time fell from 31.14 to 16.81 ms. Total GPU time fell from 58.12 to 44.13 ms, with shadows still taking 23.86 ms after the change. The return average understates that first-frame spike.

Wall throughput varied more than GPU time and regressed in round three. Mean presentation time went from about 0.1 ms in round one to 25.6–26.5 ms in rounds two and three while mean fence waits dropped from 19–20 ms to below 0.02 ms. All launches are retained. These results establish a repeatable GPU reduction on this path without demonstrating a consistent FPS gain.

### Separating geometry and raster work

The probes use the old schedule. Each column below is the mean opaque GPU time in milliseconds for a fresh process, with counters and validation disabled. Round two reversed the launch order. The return covers poses 136–143. Diagnostic images omit foliage and are excluded from visual comparisons.

| Masked camera draw | Whole path, round 1 | Whole path, round 2 | Return, round 1 | Return, round 2 |
| --- | ---: | ---: | ---: | ---: |
| Tiny viewport | 11.457 | 11.382 | 24.698 | 24.388 |
| Rasterizer discard | 11.372 | 11.394 | 24.473 | 24.544 |
| Omit draws after visibility selection | 4.790 | 4.768 | 5.206 | 5.222 |

The 0.25 × 0.25 viewport preserves the original clip coordinates and covers no pixel center. It matched every control input and clipping count, with zero masked fragments. Rasterizer discard kept the same input counts and produced zero masked clipping outputs and fragments. The two probes differed from control by at most 144 masked vertex invocations at any pose. Omitting draws eliminated all four masked camera counters. All three probes retained solid camera and shadow inputs.

The gap between discard and omitted draws averaged 19.30 ms at the return. It includes fetching indices, vertex and instance data, processing vertices, assembling primitives and draw overhead. A driver may eliminate unused outputs. The tiny viewport changes projected triangle sizes and setup behavior. The two probes' similar timings give little evidence that clipping alone explains the spike. They cannot price triangle setup at the original raster size or isolate vertex ALU from memory traffic. Pipeline stages overlap.

The nested timestamps below are from the ordinary counter builds. The first interval starts at top of pipe and includes preparation and initial static visibility. Adjacent bottom-of-pipe checkpoints delimit the subsequent work. Split-only stages count as zero on bypass. Values include synchronization and prior dependencies. They are already inside the enclosing opaque interval.

| Mean ms over 144 poses | Preparation | Virtual geometry compute | Early draws | Depth reduction | Late culling | Late draws |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Control | 0.133 | 0.146 | 6.535 | 0.053 | 0.245 | 7.760 |
| Reset on cut | 0.127 | 0.129 | 5.226 | 0.052 | 0.270 | 8.521 |

At pose 136, the control recorded all draws in the early interval. The new schedule spent 0.056 ms reducing depth and 0.421 ms culling late instances. Splitting moves work between early and late intervals, so compare the enclosing opaque pass across policies. The measurements do not use precise occlusion samples.

### Which geometry reaches a pixel

The [coverage sampler](../../src/integration_testing/jungle_coverage.go) stratified 16,221,494 triangle samples across 3,544,907,954 submitted paged triangles in the control. It sorted compacted IDs, applied the actual model and jittered camera transforms, clipped against the six Vulkan planes and tested the projected polygon against pixel centers. Each sample represents the draw's submitted triangles divided by its sample count. The table reports per-frame means and estimated percentages of all inputs within each projected-radius band.

| Radius in pixels | Vertex invocations (M) | Input triangles (M) | Clipped away or degenerate | Positive area below 1 px² | Positive area, no center | Total with no center |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Below 12 | 3.74 | 1.87 | 0.02% | 48.16% | 36.37% | 36.39% |
| 12–40 | 7.20 | 3.60 | 1.29% | 24.41% | 17.40% | 18.69% |
| 40–128 | 7.48 | 3.74 | 6.73% | 16.26% | 12.35% | 19.09% |
| 128–420 | 11.28 | 5.56 | 17.90% | 8.71% | 6.86% | 24.76% |
| 420–1000 | 4.74 | 2.37 | 26.28% | 6.45% | 5.28% | 31.56% |
| 1000 and above | 16.14 | 7.48 | 78.62% | 7.97% | 6.43% | 85.05% |
| All paged draws | 50.58 | 24.62 | 31.66% | 14.71% | 11.20% | 42.86% |

Small triangles can hit a center, and long thin triangles can miss every center. Only the clipped or degenerate column and the positive-area misses add to the total. These estimates precede depth and alpha testing and include shared edges. Hardware subpixel rounding and edge ownership can differ. The estimates cannot establish final visibility or the speedup from removing geometry.

The three `RiverForest_01/03/05_Animated_Translucent` prototypes together averaged 22.41M vertex invocations per frame. Their full-detail sections alone averaged 13.88M. Of those full-detail inputs, 78.33% clipped away or degenerated and another 6.78% missed all centers. The next useful test is conservative frustum rejection of smaller spatial groups within these meshes, preserving leaf coverage and section boundaries. Cutting detail globally would also affect the many small plants that cover samples.

### Image and allocation checks

The normal 4K build with the reset passed all 150 validation images against 8B, covering 144 moving frames, the opening and five settled views. Peak RGB RMSE was 0.293 on a 0–255 scale. At most 535 pixels (0.0065%) exceeded eight levels in any channel. The three timing runs and the ordinary counter run passed another 24 checkpoint comparisons against 8B.

**The original Phase 8 target remains unmet.** The same 13 images that failed in 8B exceeded the cumulative limits again. These were the opening, settled return and moving poses 0, 30, 31 and 136–143. The new maximum RMSE was 1.126 and the largest count was 9,731 pixels (0.117%). No additional frame failed. Both the opening and settled return also failed against the original in each six-image check.

The 19 sweep launches, all-pose validation run and separate 720p validation of the tagged readback path recorded zero Go allocations, bytes and garbage collections across 7,560 warmed idle frames. Vulkan validation reported no errors or warnings. The moving-occluder test passed in forced and adaptive modes, with zero allocations over 360 exposed frames each. The adaptive test bypassed 349 times, probed 11 times and resumed culling after the occluder returned.

Two development captures were excluded. A window resize aborted the first control. The first tiny-viewport overlay allocated 24 bytes per frame by passing a local viewport to Vulkan. Its replacement uses a fixed viewport and passed the idle check. The sweep requests hidden windows on Windows and verifies the actual render dimensions.

### Reproducing the geometry study

Use the dataset and environment below. The [geometry runner](../../src/tools/jungle/cmd/jungleprofile/main.go) builds isolated executables with [Go overlays](../../src/tools/jungle/cmd/jungleprofile/variants.go). The control ignores the schedule revision. The cut executable is the ordinary build. Only the two attribution executables use the `jungleprofile` build tag. Keep their readbacks and per-group queries out of timing runs. The control attribution run increased peak placement arena use from 336 to 432 MiB.

```powershell
Set-Location src
go run ./tools/jungle/cmd/jungleprofile geometry -run ../.cache/geometry-sweep
Set-Location ..
```

Omit `-run` to verify the stored reports and rebuild the CSVs. `runs.csv` contains counter-free timings and `opaque_ms.csv` the median at each pose. `counters.csv` includes the nested timestamps and hardware counts. `bands.csv` aggregates paged work by prototype, section and detail band across the path. `nonpaged.csv` records the remaining masked work by pose. Each attribution directory retains `camera-geometry.json` with per-draw counts for individual poses. Use the normal cut executable for the separate all-pose quality capture below.

## Phase 8E spatial foliage culling

The [scene cooker](../../src/integration_testing/jungle_traversal.go) partitions the largest full-detail masked materials into [spatial ranges](../../src/tools/jungle/spatial_sections.go). Each split follows the longest axis of the triangle box centers. Every triangle keeps its three original corners and winding. After partitioning, one vertex remap puts nearby ranges close together in memory. Camera and shadow passes share the resulting mesh.

The cooker splits full-detail cutouts with at least 131,072 triangles into ranges of at most 16,384 triangles. This selects six materials on RiverForest and QueenForest trees. The six meshes contain 2,467,439 referenced vertices and 1,198,117 triangles across 115 ranges. The three RiverForest leaf meshes split into 17, 17 and 18 ranges. Their triangle-weighted mean range diagonals are 25.6–26.2% of the corresponding prototype diagonal. Smaller bands keep sharing a single visibility result across compatible materials.

The [compact placement shader](../../src/editor/editor_embedded_content/editor_content/renderer/src/scene_cells.comp) still selects detail using the complete prototype. For a partially visible leaf it transforms the range box by the placement's affine matrix, expands it for rounding and two pixels of temporal jitter, then tests the remaining frustum planes. Fully accepted leaves skip the extra model fetch. This refinement is restricted to rigid, depth-writing PBR camera ranges marked as occluders with no depth history. Other paths draw the complete set of ranges for each surviving placement.

Only the first range registers the complete, unsplit caster on every cascade. It also reports the original section visibility, including placements that missed that first range. This keeps the independent full-scene visibility check intact. Triangle counts and GPU queries measure the work actually submitted by each range. The tagged attribution build identifies a range by mesh and first index, so a placement can contribute to several ranges of a material.

### Camera work at 4K

Separate counter captures on the RTX 4080 SUPER measured the following masked camera work. Each entry gives 8D → 8E in millions. The last column shows the output of clipping, which matched at every pose.

| View | Input triangles | Vertex invocations | Clipped output, both |
| --- | ---: | ---: | ---: |
| Opening, pose 0 | 30.43 → 26.37 | 62.48 → 53.81 | 21.38 |
| Turn, pose 24 | 35.29 → 31.04 | 73.37 → 64.22 | 25.65 |
| Return, pose 136 | 30.56 → 26.49 | 62.74 → 54.07 | 21.50 |
| Mean of 144 poses | 23.47 → 19.40 | 48.30 → 39.52 | 15.97 |

Masked fragment invocations stayed close at 45.18M → 45.22M. Reordering cutouts can change which fragments reach the shader. Shadow inputs matched at all 144 poses. The cost of the finer camera test was 343 → 446 compact visibility dispatches per frame on average and 336 → 344 MiB of peak placement arena reservations. The arena excludes mesh buffers. A preliminary version uploaded separate camera meshes, duplicating over 250 MiB of vertex and index data. The shared ranges remove that duplication.

The separate per-draw capture matched the ordinary counter run's masked input and clipping totals for every pose. Across all detail bands the three RiverForest prototypes went from 22.36M to 14.65M vertex invocations per frame, accounting for 87.7% of the reduction. Their full-detail band went from 13.88M to 6.17M (−55.5%). QueenForest went from 3.67M to 2.59M across all bands. The baseline here uses 8D's attribution capture with the camera cut fix enabled.

### Timing against 8D

The numbers below are the median of three per-launch means at 3840 × 2160, in milliseconds. Each pair compares an 8D build from `be00d5abf` with shared index ranges. Both ran the same 144-pose route after 180 warmup and 360 idle frames, with adaptive current depth, incremental shadows, TAA, a 32 MiB geometry pool and a 4 MiB upload budget. Timing excludes validation, hardware counters, per-draw readbacks and moving captures.

| Camera leg | Poses | Opaque ms, 8D → 8E | GPU ms, 8D → 8E | Masked vertex invocations, millions |
| --- | ---: | ---: | ---: | ---: |
| Turn | 32 | 17.80 → 16.03 | 36.44 → 34.61 | 76.58 → 57.43 |
| Canopy | 40 | 16.70 → 15.66 | 25.20 → 24.14 | 51.47 → 40.52 |
| Foliage | 24 | 13.32 → 12.70 | 23.91 → 23.36 | 47.63 → 41.59 |
| Aerial | 40 | 8.57 → 8.60 | 12.67 → 12.69 | 20.04 → 20.04 |
| Return | 8 | 16.70 → 15.90 | 23.50 → 22.67 | 62.74 → 54.07 |
| Full route | 144 | **14.12 → 13.30** | **23.91 → 23.10** | **48.30 → 39.52** |

GPU time improved by 1.00, 0.92 and 0.66 ms in the three pairs. The difference between the medians was 0.81 ms (3.4%). Opaque time fell 5.8%. Total shadow time stayed near 6.31 ms. Mean wall time improved in all three pairs, with a median of 29.86 → 29.03 ms. The aerial leg submitted the same masked primitives and gained no time. These results cover one scene, GPU and resolution.

### Validation

All 150 images passed against 8D. Maximum RGB RMSE was 0.267 and the largest count of pixels with errors above eight was 464 of 8,294,400. The three timing pairs also passed all 18 checkpoint comparisons. The cumulative comparison against the original Phase 8 reference still failed on the same 13 images as 8D, with maximum RMSE 1.126 and 9,727 large errors. No additional image failed.

The six 8E launches (three timings, counters, attribution and validation) and four baseline launches had zero Go heap allocations, bytes and GCs across 3,600 warmed idle frames, including 2,160 on 8E. Vulkan validation reported no errors or warnings. The forced and adaptive moving-occluder checks both passed with zero allocations over 360 exposed frames each. The offscreen Vulkan test checked device and host placement sources, mirrored and sheared transforms, jitter, LOD and frustum rejection.

### Reproducing the 4K comparison

Use a baseline directory containing the 8D executable named `kaijuengine.com.exe` and the matching `src/editor/editor_embedded_content/editor_content` tree. The Go migration at `be00d5abf` includes 8D. Build both executables with the same tags and Go version. The [spatial runner](../../src/tools/jungle/cmd/jungleprofile/spatial.go) snapshots both editor content trees so the baseline loads its own compute shaders. From the candidate checkout with the environment below, run

```powershell
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
go run ./tools/jungle/cmd/jungleprofile spatial -run -baseline C:\Benchmarks\kaiju-8d -exe ../kaijuengine.com.exe ../.cache/spatial-sweep
go test -tags="debug,editor,filedrop,rawsrc" -count=1 ./integration_testing ./tools/jungle -run 'TestJungleSpatialDraws|TestJungleStemShadowBands|TestSpatialSections'
Set-Location ..
```

Omit `-run`, `-baseline` and `-exe` to regenerate the CSVs from existing captures. The runner checks the scene and camera fingerprints, streaming workload, settled placement counts, shadow and solid input primitives and masked clipping output. It separates the counter captures from three timing pairs in baseline-first, candidate-first and baseline-first order. `runs.csv` gives the per-launch means, `summary.csv` the medians of those means and `counters.csv` the per-pose masked camera counters. Use the all-pose validation procedure below separately.

## Phase 9 persistent shadow pages

> Archived at `553982d07`. The API, launch modes and tests in this section require that revision. Use its matching executable and shader assets. The current `junglecheck -shadow-pages` still analyzes saved pairs.

The first experiment tested whether tracking page validity individually saves enough raster work to justify sparse storage. `RenderView.SetPersistentShadowPages(true)` opts a standard perspective view into the experiment. Each cascade tracks a 32 × 32 grid of 128 × 128 texel pages in the existing D16 attachment. The three depth maps use 96 MiB and the shared copy buffer uses 32 MiB. This experiment adds fixed CPU tables and no GPU storage.

An exact light-space page translation moves the validity tags with the depth. Each tag identifies a bounded record of the caster volume used to draw it. Reuse requires that the recorded volume cover the current receivers and their upstream casters. Receiver bounds include the filtering and jitter margins. Streamed geometry changes mark disjoint page ranges across placements. Missing event history, incompatible light or depth coordinates, and unknown damage force a redraw. Custom mutable caster resources still require explicit invalidation through `InvalidateStaticShadows`. The ordinary cascade path handles incompatible views.

### Decision

One paired 144-pose traversal per resolution on the RTX 4080 SUPER was sufficient to reject promotion. The targets were 50% lower mean turn shadow time and 30% lower mean route shadow time, plus repeatable whole-frame gains. The table shows arithmetic means in GPU milliseconds, incremental → persistent. The turn covers poses 0–31. The timing runs disabled validation and moving captures. Single pairs cannot establish repeatability.

| Resolution | Turn shadows | Route shadows | Route GPU |
| --- | ---: | ---: | ---: |
| 1280 × 720 | 4.456 → 4.414 | 2.443 → 2.252 | 6.341 → 6.048 |
| 1920 × 1080 | 6.754 → 6.791 | 3.193 → 3.106 | 9.092 → 9.097 |
| 2560 × 1440 | 9.988 → 9.873 | 4.332 → 4.094 | 13.083 → 12.853 |
| 3840 × 2160 | 15.043 → 14.938 | 6.368 → 6.039 | 23.144 → 22.830 |

At 4K the turn had 38 depth changes and 43 potential geometry uploads across 96 cascade decisions. These conditions can overlap. Full draws fell from 92 to 88. Of 31,885 requested pages, 2,912 passed the reuse checks. Combining misses into a single rectangle per cascade left 30,619 pages to rasterize, saving only 1,266. Even perfect packing of these same misses could save at most 9.1% of requested pages. GPU cost per page varies with caster density. A separate fixed-depth experiment failed four of the six 4K checkpoint comparisons and increased turn shadow time to 15.84 ms. It was removed.

The next stage would need a demonstrated way to preserve depth and caster validity across turns. The configurable sparse pool, independent clipmap depth mappings, GPU receiver feedback and separate dynamic depth layer remain deferred at this gate.

### Phase 9 validation and archived commands

All 24 timing checkpoints passed. Each candidate recorded zero allocations, zero bytes and zero collections across 360 warmed idle frames. The separate 4K validation run passed all 150 images against 8E with maximum RGB RMSE 0.2963 and at most 549 large errors. The original Phase 8 reference still failed on the same 13 images as 8E. Neither the 4K validation run nor the synthetic motion test logged Vulkan validation errors.

The synthetic test checks convergence and moves a caster in front of 256 stationary columns. Repairing 25 pages across three cascades matched a forced redraw pixel for pixel. Rotation, a change of sun direction, teleportation and return also matched. Unit tests exercise bounded writer reuse, missing placement data and stream event overflow.

Use the build and dataset setup below. Run each pair sequentially in fresh output directories. Set both validation and capture to `1` and `all` respectively for the separate moving-image comparison. The checker allows the incremental-to-persistent mode change only with `-shadow-pages` and requires recorded page requests. `PageActivity` counts requested pages, hits before merging, raster coverage, invalidations and evictions. The existing `ShadowPagesUpdated` counter charges an entire attachment for a full clear.

```powershell
$env:KAIJU_JUNGLE_RESOLUTION = "3840x2160"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_TRAVERSAL_POOL_MIB = "32"
$env:KAIJU_TRAVERSAL_UPLOAD_MIB = "4"
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_TRAVERSAL_CAPTURE = "0"
$pair = "$PWD\.cache\jungle-pages\$env:KAIJU_JUNGLE_RESOLUTION"
foreach ($mode in "incremental", "persistent") {
    $env:KAIJU_JUNGLE_SHADOWS = $mode
    $env:KAIJU_JUNGLE_OUTPUT = "$pair\$mode"
    .\kaijuengine.com.exe -integrationtest=jungle-traversal
}
Set-Location src
go run ./tools/jungle/cmd/junglecheck -shadow-pages -require-zero -baseline "$pair\incremental" -candidate "$pair\persistent"
Set-Location ..
$env:KAIJU_VULKAN_VALIDATION = "1"
.\kaijuengine.com.exe -integrationtest=shadow-motion-persistent
```

## Phase 10 temporal reconstruction

> Archived at `3258c40d5`. The API, environment variables and integration tests in this section describe that revision. Use its matching executable and shader assets for reproduction. The current `junglecheck -temporal` still analyzes saved pairs.

### Experimental renderer at 3258c40d5

On the default perspective HDR view, `SetTemporalResolution` enables scaled temporal rendering. Keep geometry at native detail by leaving `DetailScale` unset. The example uses a fixed raster at five sixths of each output dimension.

```go
view.SetTemporalResolution(rendering.TemporalResolution{Scale: 5.0 / 6})
```

For adaptive resolution, call `device.SetGPUTimingEnabled(true)` and supply a positive `GPUFrameBudget` as a Go duration. The raster starts at native resolution. After four completed GPU intervals more than 5% over budget, linear scale drops by 1/16 down to the configured floor. After sixteen intervals below 85% of budget, it rises by 1/16. Each sequence contributes at most once. This uses completed frame timestamps without waiting for the GPU. Detail stays fixed through these changes. A zero `TemporalResolution{}` restores native size and preserves the AA switch. Use `ResetTemporalHistory()` for cuts.

Opaque rendering, transparency and the current-frame depth pyramid use the active render rectangle. History, UI and display output retain swapchain dimensions. The reconstruction shader evaluates subpixel color samples in linear HDR, reprojects world positions to the previous unjittered output grid, checks history taps against depth, and bounds history by local color. The compositor addresses active position and normal texels separately from resolved color. The maximum depth pyramid is reserved per frame slot. Two full-size color and depth histories use 24 bytes per output pixel in total, plus two 4,032-byte motion tables where storage limits permit.

The optional `ShaderDataPBR.SetTemporalMotionSlot` uses bits 2–7 of the standard position flags. Assign a unique stable slot from 1 through 62 per moving rigid PBR instance. Zero uses camera motion only. Slot 63 rejects history at that surface, including unsupported deformation. Duplicate IDs, missing objects and singular current transforms cannot supply a valid object transform. The capture thread snapshots the current model. The render thread advances previous models on submission and uploads previous clip transforms in queue order. The native TAA path is unchanged. Skinned deformation and transparent surfaces have no per-pixel object vectors.

`DetailScale` scales projected geometry and camera-dependent caster selection. Explicit shadow detail scales and light-space error metrics remain independent. Callers preselecting instance pages must stage all required detail bands. Jungle applies the same fraction in `ResidencyWindow.WithDetailScale` without changing the camera frustum. The setting is independent of the raster, including when reconstruction is unavailable. Use the default value for scenes whose staging cannot cover additional bands.

### Measurement

The main comparison uses two thirds on each raster axis and two thirds of the projected geometry scale. Each row covers 144 poses on the RTX 4080 SUPER at the stated output resolution. GPU timestamps exclude presentation. Checkpoints are outside timing. Both sides use temporal filtering, matched output cameras, adaptive Hi-Z, incremental shadows, the same geometry pool and upload budgets, and a 360-frame warmed idle check. The first sweep used a cubic reconstruction filter. The second candidate added greater weight for centered samples and rigid motion support. Both use the same native control per size. These are exploratory runs, with one launch per configuration.

| Output | Raster | Native mean ms | First mean ms | Revised mean ms | Revised reduction | GPU p95 ms, native → revised |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| 1280 × 720 | 853 × 480 | 6.128 | 5.039 | 5.090 | 16.9% | 10.06 → 7.76 |
| 1920 × 1080 | 1280 × 720 | 9.209 | 6.481 | 6.390 | 30.6% | 17.00 → 10.04 |
| 2560 × 1440 | 1707 × 960 | 13.033 | 8.621 | 8.977 | 31.1% | 25.09 → 16.09 |
| 3840 × 2160 | 2560 × 1440 | 23.219 | 14.664 | 14.662 | 36.9% | 40.38 → 27.88 |

All twelve launches recorded zero allocations, allocated bytes and garbage collections during their warmed idle intervals. At 4K the revised resolve alone averaged 1.52 ms and shadows averaged 4.36 ms. The mean crossed the 16.67 ms budget but the 95th percentile remained well above it. All 24 revised timing checkpoints failed the image limits. The quality requirement rules out promotion at every tested size.

### Quality

Separate 720p Vulkan validation captures compared the revised filter against native TAA. Each comparison included the opening, five settled checkpoints and 144 moving frames. The existing limit requires RGB RMSE at most 1 on a 0–255 scale and at most 0.1% of pixels differing by more than eight levels in any channel.

| Raster / detail | Failed images | Mean moving RMSE | Peak moving RMSE | Mean error in consecutive frame changes |
| --- | ---: | ---: | ---: | ---: |
| 67% / 67% | 150 of 150 | 21.56 | 35.78 | 25.00 |
| 83% / 100% | 150 of 150 | 14.19 | 22.79 | 19.21 |

At 720p the 83% raster with full geometry took 6.034 ms against 6.128 ms native in a separate timing run, a 1.5% reduction. All three validation launches and the additional timing run recorded zero warmed idle allocations. The synthetic foreground test exercised a tagged rigid instance, a camera history reset, adaptive reduction to the configured floor, and return to native TAA. The validation logs were clean. Full moving-image comparisons cover 720p only. The other resolutions have six settled comparisons each.

Pose 32 showed substantial canopy changes. Thin leaves and the small plants covering the temple steps lost detail. The consecutive-frame measurement compares the change in each output RGB component with the same change in the reference, including moving edges and cuts. It cannot isolate ghosting. Changing both raster and detail at once cannot identify their individual contributions. With the first filter at 1080p, restoring native detail while holding the raster at 1280 × 720 changed GPU time from 6.48 to 8.62 ms against 9.21 ms native. Opening RMSE improved from 22.39 to 13.98 and remained above the limit.

### Archived Phase 10 commands

Use the build, dataset, pool, upload, and occlusion settings from the Phase 9 example. Use incremental shadows throughout. For the validation pair set `KAIJU_VULKAN_VALIDATION=1` and `KAIJU_TRAVERSAL_CAPTURE=all`. Use zero for both when timing. Run the following from the root in fresh directories.

```powershell
$env:KAIJU_JUNGLE_RESOLUTION = "1280x720"
$env:KAIJU_JUNGLE_SHADOWS = "incremental"
$env:KAIJU_JUNGLE_TAA = "1"
$pair = "$PWD\.cache\temporal-pair\$env:KAIJU_JUNGLE_RESOLUTION"
foreach ($mode in "native", "scaled") {
    $env:KAIJU_JUNGLE_SCALE = if ($mode -eq "native") { "1" } else { "0.6666667" }
    $env:KAIJU_JUNGLE_DETAIL = $env:KAIJU_JUNGLE_SCALE
    $env:KAIJU_JUNGLE_OUTPUT = "$pair\$mode"
    .\kaijuengine.com.exe -integrationtest=jungle-traversal
}
Set-Location src
go run ./tools/jungle/cmd/junglecheck -temporal -require-zero -baseline "$pair\native" -candidate "$pair\scaled" -out "$pair\comparison.json"
Set-Location ..
```

Leave both scale variables unset for historical runs with unjittered checkpoints. An explicit scale keeps AA enabled for the checkpoints. The checker verifies all recorded internal dimensions and temporal timestamps. Every checkpoint must still account for every expected section. Occlusion can change on a different depth grid, so this mode reports the number of changed partitions separately. Image failures retain a nonzero exit status. Run `-integrationtest=temporal-resolution` to test the synthetic moving foreground, a history reset, adaptive scaling and native restore.

## Return to 8E

The renderer, shader sources, SPIR-V and shader registry match `9c433f94d` byte for byte. The benchmark records native TAA time per pose. The offline checker reproduced the archived 720p results for both experiments, including all six Phase 10 checkpoint failures.

Each row compares one saved 8E control from the Phase 9 sweep with one fresh traversal on the RTX 4080 SUPER. Both runs used 144 poses, native resolution, adaptive Hi-Z and incremental shadows. Timing excludes validation and moving captures. These single runs check for regressions and cannot establish a speedup.

| Resolution | 8E mean GPU ms | Restored mean GPU ms | Change | 8E p95 ms | Restored p95 ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1280 × 720 | 6.341 | 6.141 | −3.15% | 10.33 | 9.92 |
| 1920 × 1080 | 9.092 | 9.193 | +1.10% | 16.94 | 16.89 |
| 2560 × 1440 | 13.083 | 13.013 | −0.54% | 25.32 | 26.23 |
| 3840 × 2160 | 23.144 | 22.963 | −0.78% | 40.27 | 40.09 |

All 24 timing checkpoints passed. A separate 4K run with Vulkan validation passed all 150 images against 8E, including all 144 moving poses. Peak RGB RMSE was 0.2982 on a 0–255 scale. At most 546 pixels per image differed by more than eight levels in any channel. Against the original Phase 8 reference, the same 13 images failed as on 8E (peak RMSE 1.1254 and 9,734 large errors).

All five traversals recorded zero Go heap allocations, zero bytes allocated and zero collections across 1,800 warmed idle frames. The native TAA test passed and the moving shadow test matched a full redraw after repairing 25 pages across three cascades. Both tests and the 4K image run logged no Vulkan validation errors.

## Reproduce

Run each example from the repository root. To test the profiling tools without a dataset or GPU, run `go test ./tools/jungle/cmd/jungleprofile` from `src`. The optimized shader test uses `glslc`, `spirv-val` and `spirv-dis` when available. Only the Blender [extraction step](jungle_ruins_benchmark.md#extract-once) uses Python.

For a live sweep, use the extracted dataset and a fresh directory outside `src`. Keep the window size fixed and avoid competing GPU workloads. The integration game requests the client area before creating the swapchain. A size mismatch or resize fails the traversal.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:CGO_ENABLED = "0"
$env:GOMAXPROCS = "24"
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
go run ./tools/jungle/cmd/jungleprofile resolutions -run ../.cache/jungle-sweep
Set-Location ..
```

To summarize completed runs, omit `-run`. The [runner](../../src/tools/jungle/cmd/jungleprofile/summary.go) writes `runs.csv` with per-launch timing metrics and `poses.csv` with median per-pose timings and separate hardware counters. The camera fingerprint includes the resolution, so compare it within each size. Each directory retains the launch settings, log, raw report and six checkpoints.

For Phase 8C use the same build and environment. Put `glslc` and `spirv-val` from the Vulkan SDK on PATH. The foliage sweep requires a rawsrc build and a GPU with pipeline statistics and precise occlusion support. It runs three 4K timing rounds, one control counter capture at each resolution and one counter capture per diagnostic at 4K. Use a fresh directory. Omit `-run` to recheck completed launches and regenerate `runs.csv`, `opaque_ms.csv` (median per pose) and `counters.csv`.

```powershell
Set-Location src
go run ./tools/jungle/cmd/jungleprofile foliage -run ../.cache/foliage-sweep
Set-Location ..
```

All four modes accept `-out DIR` before the sweep directory to write CSVs separately. The resolutions, foliage and spatial modes accept `-exe PATH` to override the default `../kaijuengine.com.exe`. From `src`, use `go run ./tools/jungle/cmd/jungleprofile shaders DIR` or `go run ./tools/jungle/cmd/jungleprofile build DIR` to compile only the shader or geometry variants in a new directory.

For a single `jungle-traversal` or `jungle-scene` process, set `KAIJU_JUNGLE_RESOLUTION` to `1280x720`, `1920x1080`, `2560x1440` or `3840x2160`. An unset value preserves the normal integration window size.

For the moving-image check, run each size separately. The example assumes a matching reference capture in `.cache/jungle-phase8a/3840x2160-quality`. Repeat the comparison with the original Phase 8 control to check cumulative changes. The integration and export tests also use `KAIJU_JUNGLE` from the setup above.

```powershell
$env:KAIJU_JUNGLE_RESOLUTION = "3840x2160"
$env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\jungle-check\3840x2160-quality"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_VULKAN_VALIDATION = "1"
$env:KAIJU_TRAVERSAL_CAPTURE = "all"
.\kaijuengine.com.exe -integrationtest=jungle-traversal
Set-Location src
go run ./tools/jungle/cmd/junglecheck -baseline ../.cache/jungle-phase8a/3840x2160-quality -candidate $env:KAIJU_JUNGLE_OUTPUT -require-zero -out ../.cache/jungle-check/4k.json
go test -tags="debug,editor,filedrop,rawsrc" -count=1 ./integration_testing ./tools/jungle -run 'TestJungleStemShadowBands|TestShadowStems'
Set-Location ..
```
