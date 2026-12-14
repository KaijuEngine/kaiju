# Jungle Ruins GPU profile

**Only 720p stayed within 16.67 ms on every measured wall frame.** At 1440p, traversal throughput reached 66.8 FPS but 152 of 432 frames exceeded the budget. At 4K the opaque interval alone averaged 15.73 ms. Improving only the shadows would leave little room for the rest of a 60 Hz frame.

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

Shadow vertex invocations grew 6.20× while shadow fragment invocations grew only 6.8%. Updated pages rose from 157,377 to 163,913. At pose 3 alone, masked shadow vertex invocations rose from 54.87 million to 306.44 million. The [static instance selection](../../src/rendering/static_instances_vulkan.go) derives its detail band from the camera pixel scale even for directional casters. The [grass override](../../src/integration_testing/jungle_traversal.go) substitutes a coarser mesh for certain bands. The first diagnostic to isolate this cost would hold caster detail constant across output resolutions and repeat the moving image comparisons. This sweep leaves selection unchanged.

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
