# Live first-bounce control in the game

24 December 2026, local changes on `97ec07f8d`. P1 remains open. [Side-by-side Gallery](visible-game.mp4) shows disabled on the left and the live first-bounce path on the right. Each half is 1280×720. The 363 frames play at 30 fps for inspection. Capture includes synchronous readback outside the benchmark. Playback speed conveys no performance result.

## What plays

An opt-in Vulkan [owner pass](../../../../src/rendering/surface_ownership_vulkan.go) rasterizes original rigid triangles in draw order with placement-specific IDs. [Compute](../../../../src/rendering/surface_visible_vulkan.go) groups covered pixels into guarded ramps of up to two sites on each compatible piece of a 16×16 tile. At most 32,768 sites query the current world, including off-screen faces, using 32 fresh cosine directions, actual material samples, visibility to the light and separate sampling of emitters. The result replaces the address and weight planes with FP16 incident light. Ordinary stock and graph PBR consume those planes before post and presentation. This path retains geometry across a turn. It has no persistent lighting field yet. A partition move rebuilds the full scene.

Same game archive across the two platforms per scene. The Windows vis1 capture uses ordinary material samplers. The Android vis3 research build also mirrors eligible constant texels in a 2 MiB buffer in both arms. Varying textures remain sampled. Both arms include six-face point shadows. Neither enables the experimental prepass, opaque replacement or stationary reuse.

| Platform and scene | Powered gains | Exact blackout | Retired sites | Live GPU bytes |
|---|---:|---:|---:|---:|
| Windows Gallery | 327/327 | 36/36 | 4,123–8,784 | 16,460,064 |
| Windows textured | 327/327 | 36/36 | 4,123–9,513 | 16,731,088 |
| Windows Nocturne | 327/327 | 36/36 | 91–31,213 | 25,836,816 |
| Duo 2 Gallery | 327/327 | 36/36 | 4,121–8,771 | 16,017,744 |
| Duo 2 textured | 327/327 | 36/36 | 4,121–9,508 | 16,288,720 |
| Duo 2 Nocturne | failed | unmeasured | unavailable | unavailable |

The test pairs ticks 10–372 with matched view, projection, lamp, original geometry and shadow state. Every powered frame has a positive increase in summed RGB codes. All 36 blackout hashes match off. Tick 361 gains light immediately. Each arm returns to its first three frame hashes at 370–372. No failed site reported. Site totals in this diagnostic are asynchronous. The CPU upload is 2,208 bytes per warm update. The live GPU figures exclude the shadow cube, material mirror, capture inputs, build and staging peaks, retired resources and driver overhead. They cannot establish the memory pass.

**Partition.** On Windows, the 71 sealed frames matched disabled exactly and the 80 open frames each gained 37,249,289 RGB codes. The image switched on ticks 41, 81 and 121. The retired counters lagged by three ticks, then showed 6,039 closed or 7,322 open sites. The Duo 2 replay also passed all 71 sealed and 80 open frames with the same switch ticks, 37,175,610 added codes per open frame and five ticks of feedback delay. The replacement upload was 175,936 bytes closed and 174,528 open. The rebuild is a remaining blocker for dynamic worlds.

**Nocturne device failure.** The 32-ray vis3 phone build completed all 363 off frames. At the first live capture (tick 10), the texture read submission returned Vulkan −4 (device lost). The research process then reported repeated unsuccessful frame waits and was stopped. The saved partial log is a failure, with no valid live images or timings. Isolate the receiver load with a zero-field run before attempting a lower-work transport update. The error alone does not establish a watchdog timeout or the cause of the failure.

**Visual failure.** Gallery shows diagonal discontinuities across coplanar triangles and block boundaries in motion. At the EastPier world point (1.54, 0.98, −2.325) the red contribution changed from 54 to 31 to 54 at ticks 142–144 while off stayed at (100,106,106). The first-hit shader changes its sample sequence across each original triangle. Require a comparison against this failure and separate the sampling contribution from reconstruction. [Independent film review](../../../../tools/gi-production/verify/visible_film.py) verified all 726 native PNGs before comparing projected surfaces. At EastPier the P95 jump was 13 codes across the triangle diagonal versus 1 on nearby parallel controls. Across tile boundaries inside the same triangle, it was 5 versus 1. The return had 459 out of 46,490 triples reaching 8 codes of temporal curvature. Quantization, lamp motion and nearest-pixel reprojection remain in the metric. A positive full-frame sum cannot establish correct placement, isolated color transfer, specular preservation or agreement with linear reference energy.

**Authoring.** The saved vis1 scenes passed disk validation with 5/5, 6/6 and 2/2 editable project materials respectively. Textured includes a separate stock reference. Earlier Stage and Play checks on the controls do not certify live editing for the new build.

**Lower-work phone check.** Vis5 Nocturne with one direction per site finished all 363 pairs. All 327 powered frames gained RGB, all 36 blackouts were exact and both return sequences matched. The smallest gain was only 912 codes over the full image. Report this separately from the failed 32-direction arm. This diagnostic has no quality or timing pass. The package checksum and inputs are in `gi-vis5-nocturne-r1-duo.json`.

## Hidden reflector

On a validated copy of the Windows vis1 project, change only the Vermilion instance tint from (0.91, 0.065, 0.022, 1) to (0, 0, 0, 1). Keep the shared editable graph and the recess untouched. The same executable ran both projects. Only the Stage payload changed among 382 entries. The first packaging attempt rebuilt the player. The rerun copied and verified the original binary after archive generation. Source and copy passed validation, and the inspector script read the saved tint on disk.

**All 220 frames with the reflector fully outside the camera had identical disabled hashes.** The [independent check](../../../../tools/gi-production/verify/visible_donor.py) selected a plaster patch on EastPier at x = 1.40–1.90, y = 0.98–1.54, z = −2.325. Its direct lamp paths cross the Monolith interior. Exact geometry and the simulated point cube both put the patch in shadow. Compare the difference between live and disabled with each tint. Require mean red and red excess over each other channel above one RGB8 code in each of ticks 110, 120, 130, 140, 294, 304, 314 and 324, plus exact zero at 325.

All eight powered views passed. Across 37,373 samples the isolated mean was **+9.183 red, +0.690 green and +0.231 blue**. Red was positive in 37,053 samples. All 3,420 blackout samples were exact zero. With the panel visible at 212, its disabled mean red fell from 234.64 to 36.08, verifying a real material change. This establishes a causal off-camera color contribution on Windows. It does not measure linear energy or prove that every path is correct.

Prepare the black arm with `python -B tools/gi-production/controls.py prepare --project RED --work NEW --editor EDITOR --visible-black`. Use `NEW/idle-black` as BLACK. Capture a 32-direction tour manifest as `PROJECT-tourA.json` and native PNGs under `PROJECT-tour-off-a` and `PROJECT-tour-live-a` for each project. For those images run each project's `build/game.exe` from the project directory with `KAIJU_GI_VISIBLE=1`, `KAIJU_GI_VISIBLE_RAYS=32`, `AFTERLIGHT_RECEIVER=charts`, `AFTERLIGHT_POINT_SHADOWS=1`, `AFTERLIGHT_ROUTE=tour`, `AFTERLIGHT_MODE=off` or `live`, `AFTERLIGHT_RESOLUTION=1280x720` and `AFTERLIGHT_CAPTURE` set to the absolute destination. Leave digests and measurement variables unset. Run `python -B tools/gi-production/verify/visible_donor.py RED --black BLACK`. The evidence zip retains the summaries and raw digest reports. The native images, archives and executable remain local and are required to recompute the spatial verdict.

## Matched timing screens

The first vis3 timing attempt failed a real combine eligibility check. The new fragment used unsigned integer division, which the Studio output analysis did not handle. The native shader digests were stale too. Disassembly of both stock stages confirmed the flags still pass from vertex input 14 to flat 1 and then into the position alpha with the occupied bit set. After updating the checks, 13/13 real Studio programs passed, and the stock path retained instance checks. The vis4 SDK also verifies that the loaded shader pair preserves undeformed positions and understands the visible binding. These builds differ from vis1. Compare within each executable only.

RTX 4080 SUPER, Windows, vis4. Per route, off/live/live/off, 32 warm frames and 120 measured submissions per launch, no synchronous capture. Increments pair identical ticks. One short block per route. All three summaries reproduced independently.

| Scene | Moving GPU off | Moving mean Δ | Moving paired P95 Δ | Moving GPU Δ | Idle mean Δ |
|---|---:|---:|---:|---:|---:|
| Gallery | 0.205 ms | 1.206 ms | 1.751 ms | 1.245 ms | 1.303 ms |
| Textured | 0.217 ms | 1.477 ms | 2.334 ms | 1.531 ms | 1.902 ms |
| Nocturne | 0.417 ms | 7.827 ms | 9.465 ms | 7.634 ms | 8.037 ms |

Every scene missed every desktop time limit. The live path recomputes on idle. Nocturne exceeds the entire moving budget nearly eightfold. On its own, smoothing across diagonals cannot recover that missing margin. Use the [Windows runner](../../../../tools/gi-production/desktop_visible_cost.py) with `--replay DIR/gi-vis4-nocturne-costA` or the other two scenes. No sustained claim.

## Zero-field control

In vis5, lookup mode has the same graphics binding, owner pass, address and ramp construction, feedback, resolve and post. Only the world transport dispatch is absent. The renderer initializes the full results range to zero once and counts those bytes in the initial upload. The actual lamp and direct shadows stay enabled. The trial also rejects off-camera unsupported opaque blockers and checks loaded modules on culled draws. A new test exercises an active unlit wall, deactivation and UI isolation.

All 1,089 Windows frames matched disabled in the three tests. The same test passed on the physical Duo 2 in Nocturne with 91–31,133 sites, 25,394,576 live GPU bytes and 363 identical pairs. This narrows the device loss investigation. It does not determine its cause. Use `--zero` on the tour and short timing commands with vis5.

| Windows zero | Moving mean Δ | Paired P95 Δ | GPU mean Δ | Idle mean Δ |
|---|---:|---:|---:|---:|
| Gallery | 0.685 ms | 1.020 ms | 0.682 ms | 0.665 ms |
| Textured | 0.694 ms | 1.068 ms | 0.724 ms | 0.626 ms |
| Nocturne | 0.701 ms | 1.190 ms | 0.691 ms | 0.720 ms |

**Duo 2 zero-field cost.** Nocturne off measured 58.942 ms GPU moving, including 50.429 ms opaque, and 56.018 ms GPU idle. Even without tracing, the mapped arm added **118.833 ms moving mean, 121.079 ms paired P95 and 135.163 ms idle**. Its GPU increments were 118.770 and 134.989 ms. Same APK and archive, six point shadow faces, mirrored constant texels, 32 warm frames and 120 timed frames per arm in each off/lookup/lookup/off block. Replay with `android/visible_cost.py --replay DIR/gi-vis5-nocturne-zero-duocost`. Reject this full-resolution ownership and address path for production. The regular renderer also needs work to meet 30 fps.

The Windows zero run leaves at most 0.299 ms mean in Nocturne before the desktop limit, and the stationary limit is already exceeded. Vis4 and vis5 are separate executables, each compared to itself with GI disabled. Do not subtract their separate measurements as an exact pass time.

## Replay

Extract [the evidence](visible-game.zip) into an empty directory. From the checkout, run the following with the extracted paths.

```powershell
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis1-gallery-tourA.json
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis1-textured-tourA.json
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis1-nocturne-tourA.json
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis3-gallery-duo.json
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis3-gallery-door-duo.json
python -B tools/gi-production/android/visible_pixels.py --replay DIR/gi-vis3-textured-duo.json
python -B tools/gi-production/android/visible_door.py --off DIR/gi-vis1-gallery-door-off-a.log --live DIR/gi-vis1-gallery-door-live-a.log
```

For a fresh run use the [project instructions](../../../../tools/gi-production/PLAY.md) with a new SDK export, original archive and the current gameplay scripts. Keep build identities distinct. Use `desktop.py live --receiver charts --project PROJECT --build-only` then `android/visible_pixels.py --scene gallery --project PROJECT --rays 32 --output NEW.json`. For the Duo 2 use `android/build.py session --visible --visible-rays 32 --point-shadows --material-texels --reuse-archive` with the project, NDK and fresh output directory. Install only the separate research APK. Run `android/visible_pixels.py --serial SERIAL --apk APK --scene gallery --rays 32 --material-texels --output NEW.json` and repeat with `--door` for the partition-enabled build. See [Android session setup](../../../../tools/gi-production/android/README.md).
