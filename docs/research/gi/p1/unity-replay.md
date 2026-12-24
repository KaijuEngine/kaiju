# Unity 6.7 Gallery replay · U4

**The Unity player responds to the moving light and partition, but its contribution persists throughout the tested blackout and reseal.** This is a desktop diagnostic of one URP configuration. Lighting, display response and timing boundaries differ across engines. These results support neither a competitive ranking nor Surface Duo 2 qualification.

The [four-view replay](unity-replay.mp4) shows Kaiju triangle R8 above Unity U4, off on the left and combined on the right. Playback is fixed at 30 fps. The [evidence archive](unity-replay.zip) contains source scripts, input provenance, RGB hashes and statistics, timing CSVs, the timing player manifest and selected launch lines. Extract it and run `python -B tools/gi-production/verify/comparison/unity/player.py replay <extracted>/timing` from the repository root to reproduce the host summary.

## What matched

I independently read the saved project, installed URP and Core 17.7 sources, raw logs, CSVs and PNGs. The archive passed CRC checks on all 60 entries. All 30 sets of launch markers matched their source logs. The 24 timing CSVs, three C# sources, input manifest and player manifest matched byte for byte. The timing manifest covered 152 files including the executable, UnityPlayer.dll and Afterlight_Data. They still matched on disk. The capture logs identify the same build location and settings but lack a separate pre/post file manifest.

* Unity 6000.7.1f1, Windows standalone, Vulkan, RTX 4080 SUPER, NVIDIA driver library 621.47. The window was 1280 × 720, render scale 1, Forward+, linear color, MSAA and SSAO disabled. The saved medium Surface Cache GI setup enables multiple bounces, bounce patch allocation, two transport samples, temporal smoothing 0.8 and post temporal filtering. U3 had an initial splash fade. Only U4 is counted.
* All source and project digests in `inputs.json` matched the [exporter](../../../../tools/gi-production/verify/comparison/unity/inputs.py), preserved phone evidence and saved triangle Gallery. The input JSON has 23 parts, 552 vertices, 828 indices, four finishes and 360 tour poses. The conversion reflects positions and normals in Z, reverses each triangle and replaces V with 1−V. All four saved URP material colors decoded from sRGB to within 0.0000002 of the linear tints. Metallic and 1−smoothness match the source values within 0.000001. Only Limestone binds the Stone texture, with the expected GUID and PNG digest.
* Tick `t` uses pose `(t−1) mod 360`. For pitch p and yaw y the reflected forward direction is `(−sin y, sin p cos y, cos p cos y)` with world up. The upward tilt during the return turn is intentional. The [camera witnesses](../../../../tools/gi-production/verify/comparison/unity/test_inputs.py) cover poses 0, 132, 176 and 220. Both use 60° vertical FOV, 16∶9, nominal near 0.05 and far 40. At tick 221, 86.1% of Unity off edges were within two pixels on each axis of a Kaiju off edge, versus 19.6% and 17.3% using adjacent Unity ticks, 3.9% vertically flipped and 0% horizontally flipped. This spot check used OpenCV grayscale decode, Canny thresholds 15 and 35 with L2 gradients and a 5 × 5 dilation of the Kaiju edge map.

## Motion and residuals

All 1,190 PNGs decoded to 1280 × 720 RGB. I recomputed both hashes, both means, absolute difference, changed pixel count and peak difference for every pair in `captures.csv`. All 595 rows matched. Values below average all RGB bytes in display space. A pixel counts as changed if any channel differs. Each row shows the first and last tick. The pass observer checks that Unity recorded both world update and screen lookup on capture frames. It cannot prove individual ray contributions.

| Route and ticks | Off mean | On mean | Changed pixels |
|---|---:|---:|---:|
| Idle 10–90 | 113.95 | 152.49 → 174.67 | 895,699 |
| Tour blackout 325–360 | 0 | 146.49 → 137.89 | 893,919 → 895,711 |
| Tour relit 361–372 | 113.95 → 105.61 | 175.50 → 168.58 | 895,699 → 895,315 |
| Initial sealed door 10–40 | 42.05 | 42.05 | 0 |
| Open 41–80 | 65.23 | 72.53 → 85.07 | 299,170 → 910,129 |
| Resealed 81–120 | 42.05 | 58.52 → 64.93 | 921,597 |
| Reopened 121–160 | 65.23 | 90.61 → 96.84 | 910,129 |

The off tour repeats ticks 10–12 byte for byte at 370–372. All 36 blackout off frames are exactly black. The on sequence stays bright. Initial closure matches off for all 31 frames. Every resealed on frame differs at 921,597 of 921,600 pixels. The rise after resealing merits a separate history and light removal test. It cannot by itself distinguish retained illumination from ongoing transfer through the partition. Core's `SurfaceCache.cs` and `TemporalFiltering.compute` map the saved smoothing setting to short hysteresis 0.91 and initialized post-filter history weight 0.94.

I decoded all 514 video frames in order, tour 10–372 then door 10–160. Each 640 × 360 panel matched its expected source to less than 1.80 mean absolute RGB codes per frame after area downsampling. Use the PNG statistics for exact checks. The video is lossy and omits idle.

## Host intervals

Each route has three blocks of four fresh launches, off/on/on/off, then the inverse, then the first order again. Each launch contributed 120 positive Stopwatch intervals from the start of Update 34 through the start of 154 at 10 MHz. Timing excludes PNG reads. Pair equal ticks by occurrence within each block, subtract off from on and take nearest-rank p95. All 2,880 rows and completion markers passed. Units are milliseconds.

| Route | Pairs | Off mean | On mean | Mean delta | Median delta | p95 delta | Max delta | Block means |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| Tour | 720 | 0.41035 | 0.55702 | 0.14668 | 0.12545 | 0.49560 | 2.10360 | 0.14331, 0.12229, 0.17444 |
| Idle | 720 | 0.36535 | 0.54746 | 0.18211 | 0.11325 | 1.24230 | 2.49000 | 0.18703, 0.18071, 0.17859 |

These intervals include scheduling and pipeline overlap. They total only 1.354 s across all launches. The timed tour covers poses 33–152, excluding the rear view and blackout. The timing path checks continuity and launch settings with the pass observer disabled. GPU polling gave 26/35 zero values on tour off/on and 21/58 on idle off/on. The reported start clocks were unique and increasing within each launch. Across all 24 launches, the closest match between host intervals and polled CPU times occurred three rows later, by median absolute error over lags 0–9. A unique poll does not establish GPU frame identity. No paired GPU cost is inferred.

## Limits of the shared inputs

* The white point light has intensity 12 in both. At distance d within 40 m, URP's `RealtimeLights.hlsl` uses `(1−(d/40)^4)^2/d²`. Kaiju's `pbr_lighting.glsl` and `gi/incident/field.go` use `1/(1+.05d+.45d²)` away from numerical clamps. URP Lit also omits Kaiju's diffuse division by π. For a near-normal dielectric, the approximate Unity to Kaiju direct diffuse ratios before display response are 4.71, 2.28, 1.65 and 1.48 at 1, 2, 4 and 8 m. A single intensity correction cannot match the curve. URP's alternative quadratic raster mode would still leave Core Surface Cache's separate punctual sampling model.
* Core's `MaterialPool.cs` evaluates the Lit meta pass. Its donor includes `0.5 × specular × roughness` in addition to diffuse. Kaiju's `surface_gi.go` uses `0.96 × (1−metallic) × albedo`, giving fully metallic Gunmetal zero diffuse donation. Unity's sRGB sampling and meta texture also differ from Kaiju's donor interpolation before linearization.
* Unity uses black ambient, no skybox, no reflections, no fog, no direct point shadow and no camera tonemapping. Kaiju's saved lighting profile enables atmosphere, fog from 5 m, reflections, dynamic skylight and ACES at exposure 1. Its ordinary point light has no directional cascade. The comparison therefore establishes shared geometry and motion with different radiometry. The within-player off controls are essential.

Archive SHA-256 `dc4ac14de8ad3d4ae032ae380c1604d2475710a879f9e37d64d090b6849c4e3f`. Video SHA-256 `ba54d6b6c03ec433ef02ca409deac60265f0e3699c0a57ff977b2495731b136a`.
