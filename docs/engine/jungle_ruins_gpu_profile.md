# Jungle Ruins GPU profile

**[Phase 8B](#phase-8b-opaque-stems) reduced 4K shadow time by 2.9% against Phase 8A.** At 4K, 39.96 FPS is still well short of 60 FPS. The opaque interval alone averaged 15.24 ms. The new stem meshes passed the Phase 8A comparison, though the cumulative change since Phase 8 exceeded the image limits in 13 of 150 4K captures.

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

## Reproduce

Use the [extracted dataset](jungle_ruins_benchmark.md#extract-once) and a fresh directory. Run from the repository root with Python 3.10 or later. Keep the window size fixed and avoid competing GPU workloads. The integration game requests the client area before creating the swapchain. A size mismatch or resize fails the traversal.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:CGO_ENABLED = "0"
$env:GOMAXPROCS = "24"
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
python src/tools/jungle/profile_resolutions.py .cache/jungle-sweep --run ./kaijuengine.com.exe
```

To summarize completed runs, omit `--run`. The [runner](../../src/tools/jungle/profile_resolutions.py) writes `runs.csv` with per-launch timing metrics and `poses.csv` with median per-pose timings and separate hardware counters. The camera fingerprint includes the resolution, so compare it within each size. Each directory retains the launch settings, log, raw report and six checkpoints.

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
