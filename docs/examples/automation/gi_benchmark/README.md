# Baked GI route benchmark

Run in a fresh project on each engine revision. Keep the editor executable, source checkout, SPIR-V and exported material programs on the same revision. The examples use Windows, PowerShell 7.4 or newer, Go and Vulkan. Start at the checkout root. Substitute an unused application ID for each installation.

```powershell
$dir = '.\docs\examples\automation\gi_benchmark'
$project = '.cache\gi-bench\Outdoor'
& "$dir\setup.ps1" -Project $project -ApplicationId com.kaijuengine.giprobe.benchmark.outdoor -Repeats 4
.\kaijuengine.com.exe build --project $project --release
& "$dir\desktop.ps1" -Project $project -Adapters '1002:164e','10de:2702'
```

Choose the Vulkan vendor and device IDs actually installed. The script checks them against the running game. Each adapter gets a new results directory under the generated project. Select the GPU manually with `KAIJU_GPU_ID` for a visible run. The game writes under `KAIJU_GI_RESULTS` or defaults to `benchmark` in its working directory. It exits automatically.

Use the default `-Presentation auto` for the primary run. To diagnose a frame rate near display refresh, rerun the same game with `-Presentation immediate` on Windows. This requests unsynchronized presentation and may tear. The driver can fall back to another policy. Check each run's `Presentation` field for the active policy. `WallOver25MS` counts update intervals longer than 1.5 frames at 60 Hz. Run one game at a time after finishing all builds. Keep resolution, window mode and display configuration fixed.

The setup script refuses an existing directory. It validates the blank project, saves two editable PBR graphs through Material Studio, changes and reopens the Plaster roughness at 0.62 and 0.82, then saves the Stage and its Lighting settings. It bakes the Stage and an Android override in separate operations and validates again. CPU is the default with 32 samples, one bounce, seed 42 and budgets of 32 MiB and 8 MiB respectively. Use `-Backend compute`, `hardware` or `auto` to exercise another baker. To measure an older checkout, point `-Editor` to its matching binary, run from that checkout and pass `-Baseline` to omit GI commands and components.

## Scenes

* The default outdoor route crosses two overlapping volumes under a masked canopy. The banks are Mesh Terrain, the ground is an editable walkway and the white sphere moves across the red wall. The floor has a deliberate exclusion below it.
* Pass `-Scene hall -Lamps 1` and `-Scene hall -Lamps 100` on two separate projects. A density volume pins refinement over all fixtures. Compare the probe counts, bytes and live light counts, then check the Mixed spotlight, metallic moving sphere and shadow atlas. The live run restores the fixtures as real-time direct lights.
* Pass `-Scene room` for the sealed cell, red wall and a separate passage with a moving door. The sphere travels past the coverage edge. Generate a second project using `-Scene room -PanelOff` for the control. From `src`, run `go run ../docs/examples/automation/gi_benchmark/compare/main.go ROOM_DIR CONTROL_DIR` with both absolute paths. The comparison reads the verified Stage products through the CPU reference sampler and checks 60 covered points against 1% of the exposed reference patch's linear red change.

The Route camera and moving meshes have inspectable `bench.Route` and `bench.Move` components. Move their linked end markers to change the path. Adjust Repeats on Route. The path interpolates by frame and returns to its origin. Save Stage and bake again after changing static inputs. The scripts only create benchmark content in the new project.

## WebGPU

Create a fresh project with the setup script above, then run the following
from the checkout root with Python Playwright and Edge installed.

```powershell
.\kaijuengine.com.exe build --project $project --target web
python "$dir/web.py" "$project/build/web" --output .cache/web-route
python "$dir/web.py" "$project/build/web" --output .cache/web-long --width 1920 --height 1080 --sustain
```

The runner serves the export on loopback, records the adapter returned
to the game and collects the frame report and a browser screenshot.
On Windows, pass `--adapter-luid HighPart,LowPart` with the current
decimal DXGI adapter ID to request a particular Edge GPU. Check
`WebAdapter` in the report. IDs can change across reboots.

The default 1280×720 run measures no sampling, Automatic, per pixel, per
vertex and live lights. Each pass measures 300 frames after 120 warmup
frames. Open the export with `?sustain` or pass `--sustain` for one
uninterrupted 5,400-frame Automatic run over 18 laps. Browser timings are
wall-clock intervals between game updates. Check the actual raster size,
95th percentile and frames over 25 ms alongside FPS. A display-capped
result cannot establish the GPU's maximum throughput.

For mobile comparisons, record the maximum interval and compare a cooled
run with a back-to-back run at the same raster size. Keep the full route
and use the same sampling mode. When GPU timestamps are unavailable the
route skips the per-frame GPU records and reports that in `TimingError`.
Older fixtures kept about 12 MiB of unused timing records alive during a
5,400-frame Web run, adding work to each garbage collection. Refresh
`src/bench/route.go` from this example and rebuild the Web export before
comparing frame pacing.

## Android

For a native run leave **Settings → Project → Display → Android render scale** at 0. To test the 60 FPS profile on a separate copy, save 50 before packaging. The equivalent command in an authorized editor or headless session is `kaiju.project.set_android_render{percent=50}`. Both runs use the same probe product. Compare the recorded `Raster` and `Extent` fields and inspect HUD readability when choosing a scale for a game.

Set `$ndk` to a local NDK directory under the Android SDK and `$jdk` to a compatible JDK (tested with JDK 21 and NDK 27). The wrapper invokes the normal project Android builder. Starting with tracked template files avoids copying machine-specific Gradle and CMake caches from a working checkout.

```powershell
$game = (Resolve-Path $project).Path
$output = (New-Item -ItemType Directory "$game\apk").FullName
$template = (New-Item -ItemType Directory "$game\build\android").FullName
git archive -o "$output/template.tar" HEAD:src/editor/project_templates/android
tar -xf "$output/template.tar" -C $template
Push-Location src
try {
    go run -tags="editor,rawsrc,filedrop,debug" "..\$dir\android.go" $game $ndk $jdk $output debug
} finally {
    Pop-Location
}
```

Use a debuggable APK to collect app-private captures. A release APK uses the separate release packaging gate and requires signing to install. Confirm the exact device and that the application ID is unused before installing. Keep the screen unlocked and the same pane active for the entire run. No system display or power settings need to change.

```powershell
adb devices -l
$id = (Get-Content -Raw "$game/database/project.json" | ConvertFrom-Json).Android.ApplicationId
$serial = Read-Host 'Device serial'
$existing = adb -s $serial shell pm list packages $id
if ($LASTEXITCODE -or $existing) { throw 'Choose an unused ID and verify the device' }
adb -s $serial install --no-incremental "$output/app-debug.apk"
if ($LASTEXITCODE) { throw 'Install failed' }
adb -s $serial shell am start -W -n "$id/$id.MainActivity"
# After the app exits, retrieve only this test app's data.
foreach ($file in 'report.json','baked.png','no-sample.png','live.png') {
    adb -s $serial exec-out run-as $id cat "files/benchmark/$file" > "$output/$file"
}
```

For a pre-GI build collect `baseline.png` and `report.json`. During a multi-run test, `progress.json` records completed rounds if the app is interrupted. Only the final report indicates completion. Remove the new test package after collecting the data.

## Reading the report

Each mode warms for 120 frames, measures the same 300-frame path and waits 48 frames for timestamp readback before capturing the first iteration. The order reverses every round. Compare matching iterations. Subtract the median GPU time of **no-sample** from **baked** to isolate sampling at the same live light count. Compare **baked** with **live** for overall cost. `WallMS` measures game update intervals and includes presentation waits. It cannot isolate CPU cost. `GPUMS` measures the whole GPU frame and `OpaqueMS` the opaque passes. Missing, dropped or discontinuous timestamps produce a timing error and no GPU result. Never substitute wall time for a missing GPU sample.

Check the top-level error, each capture and timing error, the actual adapter, swapchain and scene extents. Verify steady-state upload peaks are zero, ray dispatch is false and probe resources are active in both sampled and unsampled baked runs. `BufferBytes` is the resident GPU allocation. Account separately for the matching decoded CPU field. Probe statistics reset when the field is disabled, so zeroed counts in **live** are unavailable diagnostics. Timing under simultaneous builds or varying thermals needs independent confirmation.

On Windows, `ProcessMSPerFrame` sums kernel and user time across game process threads over the measured interval and divides by 300. The process clock resolution, scheduling and driver workload limit precision. Treat small differences from a single run as inconclusive. Other platforms leave this metric empty.

## Radeon automatic presentation retest

On Windows, the Ryzen 9 7900X integrated Radeon (`1002:164e`) listed Immediate, FIFO and FIFO Relaxed in that order. The selector in `5004da663` chose Immediate. Commit `d155f4fd8` added explicit presentation preferences for [issue 894](https://github.com/KaijuEngine/kaiju/issues/894) and changed Auto to choose FIFO on this surface.

The pre-probe terrain renderer at `df1c38005` reproduced the timeout on Vulkan driver 2.0.353 after a Windows restart. Use `setup.ps1 -Baseline -Repeats 9` with that checkout and the current route component. Six 300-frame rounds completed at 60.19–60.20 FPS under FIFO. Round seven stalled for 33.48 seconds and stopped producing GPU timestamps. Windows logged a watchdog reset. Restoring only the old Auto fallback in that build selected Immediate and passed nine rounds with an identical capture. A 36-round repeat measured 134.39–136.13 FPS with all 10,800 timestamps. This isolates a change in exposure to the timeout. The underlying FIFO hang remains unresolved.

Vulkan Auto now prefers Mailbox, then Immediate, then FIFO on all devices. Immediate can tear. Explicit VSync and the explicit Mailbox fallback still use FIFO. The desktop script rejects runs with logged device loss or incomplete GPU timings.

The current Windows GI build requested Auto at 1280 × 720. The Radeon selected Immediate and used vertex probe sampling. All 15 standard runs had 300 consecutive timestamps apiece. Baked mode averaged 132.61–133.31 FPS outdoors, 156.42 FPS with one lamp and 156.62 FPS with 100 lamps. The 100-lamp live control ran at 45.09 FPS. A separate 7,200-frame baked run repeated the 300-frame outdoor path without pausing between loops. It averaged 132.92 FPS with an 8.92 ms p95 update interval and a 12.03 ms maximum.

A second baked run measured 18,000 consecutive frames at 132.84 FPS. The p95 update interval was 9.14 ms. One interval exceeded 16.67 ms and reached 16.83 ms. Both sustained tests used one 120-frame warmup and one final 48-frame readback period. To reproduce them in an isolated fixture, set `frames` to the desired count, use only baked mode and one repetition, and keep both motion paths on a 300-frame cycle by using `frame %= 300` and `min(frame, 300-frame) / 150` with floating-point division in `path.place`. The same binaries on the RTX 4080 SUPER selected Mailbox and completed all 15 standard runs and the 7,200-frame test. No new Windows watchdog reports appeared during the final suite.

### Earlier diagnostics

Windows reported GPU watchdog timeouts on the Ryzen 9 7900X integrated Radeon (`1002:164e`, Vulkan driver 2.0.331). Vulkan reported device loss at different calls, including image acquisition and queue submission. Waiting for graphics completion before presenting and waiting for acquisition on the CPU both failed to prevent it. Neither wait is in the renderer.

Disabling driver optimization for affected Studio material pipelines completed a 7,200-frame outdoor test at 60.01 FPS, with nine intervals over 25 ms. It also reduced the 100-lamp live control to 16.26 FPS. A variant restoring optimization for local lights recovered 42.96 FPS in the live hall but lost the device on the next outdoor test. Both experiments were removed.

The separate pixel-sampling outdoor test also failed with device loss. Automatic sampling still uses the vertex path on this GPU. The renderer now retains the first device-loss error, stops submitting frames and rejects subsequent screenshot requests. Recreating a lost Vulkan device in a running game remains unsupported.

## Earlier desktop verification with automatic sampling

Fresh Windows release builds used the same Vulkan adapters, 1280 × 720 scene and swapchain, performance preset, cameras and routes as the initial tests below. The AMD integrated GPU used vertex sampling. The RTX 4080 SUPER used pixel sampling. The report confirmed `Probes.VertexSampling` in every run. Both retained the Mixed spotlight and one local shadow face in the halls.

Times are in milliseconds per frame. The first three numeric columns give median GPU time. Sampling is the paired increase from no sampling to baked. The remaining columns describe baked mode. Each outdoor value is the median across three successful passes after the final directional shadow offset change. Each hall used one pass per mode before that change and contains no directional light. All 300 timestamps in each reported pass were consecutive with no probe uploads after warmup or runtime ray dispatch.

| GPU and scene | No sampling | Baked | Live | Sampling | GPU p95 | CPU | Wall p95 | FPS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| AMD, outdoor, Immediate | 7.624 | 7.972 | 8.259 | 0.371 | 8.561 | 0.52 | 9.03 | 123.86 |
| RTX, outdoor, Mailbox | 0.257 | 0.298 | 0.268 | 0.041 | 0.315 | 0.16 | 0.54 | 3,181 |
| AMD, 1 lamp | 6.923 | 7.193 | 6.994 | 0.270 | 7.740 | 1.67 | 20.94 | 60.18 |
| AMD, 100 lamps | 6.833 | 7.155 | 23.360 | 0.322 | 7.743 | 1.67 | 17.44 | 60.17 |
| RTX, 1 lamp | 0.117 | 0.150 | 0.116 | 0.034 | 0.163 | 0.47 | 1.11 | 1,455 |
| RTX, 100 lamps | 0.118 | 0.156 | 0.348 | 0.038 | 0.169 | 0.31 | 1.15 | 1,330 |

Both GPUs met their sampling and average throughput targets in the reported runs. The AMD outdoor test used `-Presentation immediate` and delivered 123.86–124.66 FPS, with no measured baked update interval over 25 ms. The RTX used Mailbox. FPS measures game throughput, which can exceed the number of frames displayed.

Two AMD outdoor attempts with automatic presentation failed during swapchain image acquisition with `VK_ERROR_DEVICE_LOST`. The first stalled and then crashed. The isolated retry captured all three modes before reporting device loss after 61 seconds. The harness stopped that process. Neither attempt produced a complete timing report. Before the final grazing-angle shadow offset, automatic presentation selected FIFO and delivered 60.20, 60.20 and 60.19 FPS on the same route. See the Radeon retest above for subsequent results.

The AMD one-lamp run had four baked update intervals over 25 ms. The 100-lamp live run averaged 41.94 FPS on AMD with 2.29 ms of process CPU time per frame. On RTX it averaged 939 FPS with 0.63 ms of process CPU time. CPU and wall time are sensitive to scheduling, particularly during concurrent builds.

All three fresh projects passed saved validation with two editable materials each. Both AMD hall captures matched the corresponding editor production PNGs exactly. The outdoor comparison showed small shadow differences. In the 100-lamp hall, enabling probe sampling raised mean tone-mapped RGB by about 55 levels on the floor and 48 on the rear wall on both GPUs. Vertex interpolation softened transitions at the red partition and left darker gradients near wall joints. This visual check used the same interior image patches and an 8-bit scale.

Field allocations were unchanged at 431,792 GPU bytes outdoors and 368,784 in the halls. The matched control keeps subdivided receiver geometry resident across modes. The sampling column therefore excludes mesh refinement costs. Compare total GPU times as well when budgeting for the feature.

## Initial desktop verification with pixel sampling

Windows release builds used the performance lighting preset, Vulkan, 1280 × 720 scene and swapchain, fixed exposure and disabled ray tracing. All modes captured 300 consecutive GPU timestamps. The table reports median frame GPU time in milliseconds. For the outdoor route each entry is a median across three iterations. Sampling cost is the median of the paired differences. FPS and GPU p95 are for baked mode.

| GPU and scene | No sampling | Baked | Live | Sampling cost | GPU p95 | FPS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| AMD Radeon integrated 1002:164e, outdoor | 7.234 | 9.088 | 7.754 | 1.875 | 10.004 | 58–60 |
| RTX 4080 SUPER 10de:2702, outdoor | 0.270 | 0.318 | 0.282 | 0.048 | 0.344 | 358–407 |
| AMD, 1 lamp | 5.954 | 7.483 | 6.242 | 1.529 | 8.162 | 60 |
| AMD, 100 lamps | 5.914 | 7.452 | 19.535 | 1.538 | 8.064 | 60 |
| RTX, 1 lamp | 0.116 | 0.154 | 0.121 | 0.039 | 0.170 | 575 |
| RTX, 100 lamps | 0.116 | 0.156 | 0.354 | 0.039 | 0.170 | 539 |

The AMD route missed the 0.75 ms target and did not consistently reach 60 FPS. The RTX route met the 0.5 ms and 120 FPS targets. Outdoor baked wall-time p95 varied between 21.1 and 27.1 ms on AMD and 7.5 and 8.5 ms on RTX. Concurrent builds affected wall time. The editor production camera and game showed matching terrain, masked canopy, shadows and red bounce, with minor shadow differences. Five outdoor regions used 431,792 GPU bytes plus the decoded CPU copy.

In the halls, one run per mode used identical four-region layouts with 11,520 probes and 368,784 GPU bytes. Both retained one live Mixed spotlight and one local shadow face. The metallic sphere retained a highlight. Baking 100 fixtures reduced GPU time compared with running them live, while baking a single fixture cost more. The 100-lamp CPU averages for baked and live were 1.46 and 1.56 ms on AMD and 0.16 and 0.57 ms on RTX. The benchmark recorded no steady-state field uploads or ray dispatch. It does not instrument every per-light CPU update.

The room's exposed red change was 0.51462 with no measured change at the 60 sealed samples. All five saved projects validated with two editable graphs out of two. Changing Route repeats from one to two and back survived separate saves and reopens. Packaged runs produced six and then three mode results. These checks used headless authoring operations. They do not cover every interactive inspector control, motion frame or lighting seam.

All fixtures intentionally exclude the area below the floor, so the editor warns about excluded probes. The outdoor lantern's range also extends beyond probe coverage. Inspect that boundary when changing the route.

## Surface Duo 2 with automatic sampling

The Adreno 660 used the vertex path with the original baked fields and the performance lighting preset. Both Android debug profiles presented to the same 1344 × 1892 pane using Vulkan Mailbox. Native used 1344 × 1892 internally. The 50% profile used 672 × 946, a quarter as many pixels, including the HUD. The camera, shadow range, light list and game content stayed fixed between scales. Each outdoor value is the median of three runs per mode. Each hall has one run per mode. Each run used 120 warmup frames and 300 consecutive timestamped frames.

Times are milliseconds. Sampling is the paired GPU difference between baked and no sampling with the same geometry. Comparing to the baseline below also includes the cost of refining coarse geometry and correcting directional shadows. FPS measures game frame throughput. The 90 Hz display can show at most 90 distinct frames per second.

| Scene | Scale | No sampling GPU | Baked GPU | Live GPU | Sampling | Baked wall p95 | Baked FPS | Live FPS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Outdoor | 100% | 45.82 | 47.06 | 52.49 | 1.24 | 50.05 | 21.48 | 19.34 |
| Outdoor | 50% | 13.30 | 13.83 | 15.20 | 0.53 | 14.60 | 73.40 | 66.97 |
| Hall, 1 lamp | 100% | 31.97 | 33.53 | 35.73 | 1.56 | 35.57 | 29.71 | 27.92 |
| Hall, 1 lamp | 50% | 8.72 | 9.22 | 9.71 | 0.51 | 9.66 | 108.25 | 103.03 |
| Hall, 100 lamps | 100% | 31.91 | 33.58 | 220.13 | 1.67 | 35.60 | 29.66 | 4.61 |
| Hall, 100 lamps | 50% | 8.71 | 9.24 | 60.93 | 0.53 | 9.76 | 108.07 | 16.50 |

The native outdoor sampling cost fell about 96% from 31.50 ms. The native scene still exceeded the 16.67 ms budget with sampling disabled. All three scenes met both the 60 FPS and 1 ms sampling goals at 50%. Outdoor baked runs at 50% measured 73.62, 73.33 and 73.40 FPS. No measured baked interval in those three runs exceeded 16.67 ms. All six tests reported zero steady-state field uploads and no ray dispatches. Native live lighting in the 100-lamp hall slowed from 195.24 to 220.13 ms. The live path and the costs of rendering fine geometry deserve separate profiling.

The vertex path preserved the red bounce, the light on the hall floor and rear wall, and the sphere highlight. Changes are visible at wall joints and near the red partition where gradients are softer. Check a game's HUD, narrow openings and high-frequency normal maps before selecting the resolution and sampling mode.

### Directional shadow verification

The Studio opaque preset could retain an opacity output, bypassing the former early-depth-only receiver correction. The shared PBR filter now compares the receiver depth at each actual shadow texel. A projected normal offset of up to one texel handles faces nearly parallel to the light. Performance mode still uses one gather.

Repeat the five poses below. At frame 115, compare each baked capture with its matching directional-shadows-off control, keeping the spotlight shadow enabled. Inside the sphere, sample every second pixel starting at (905, 1180), stopping before (1255, 1440). Count pixels where the mean of the three 8-bit color channels falls by more than three levels. The count went from 3,060 of 22,750 to zero. The rings also disappeared from the center with probe sampling disabled. The slatted canopy and the ball still cast shadows. This check covers the measured region and poses only.

## Surface Duo 2 baseline

Android API 32 debug APKs ran on the Adreno 660 using Vulkan (driver 2149654528). The Duo was open at 2754 × 1892 and 90 Hz. The game occupied one portrait pane. Both the scene and swapchain measured 1344 × 1892. These measurements use the performance lighting preset with fixed exposure and ray tracing disabled.

Each pass had 120 warmup frames and 300 measured frames with consecutive GPU timestamps. Outdoor values are medians across three passes per mode, with the mode order reversed in the second round. Each hall used one pass per mode. GPU times are in milliseconds. The sampling column uses paired differences with the same light list. The last two columns give average delivered FPS for each mode, using the median of the three averages outdoors.

| Scene | No sampling | Baked | Live | Sampling | Baked GPU p95 | Baked FPS | Live FPS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Outdoor | 44.68 | 76.17 | 51.64 | 31.50 | 85.99 | 13.14 | 19.37 |
| Hall, 1 lamp | 29.47 | 46.76 | 33.11 | 17.29 | 51.52 | 21.15 | 30.16 |
| Hall, 100 lamps | 29.42 | 46.71 | 195.24 | 17.29 | 51.44 | 21.17 | 5.16 |

The original pilot APK ran at 22.12 FPS with a median GPU time of 44.72 ms. It used a different outdoor scene and shadow setup. The comparisons above use controls within each current APK.

The outdoor baked passes delivered 13.17, 13.14 and 13.13 FPS. The median opaque pass rose from 34.07 to 65.55 ms when sampling was enabled. The five regions used 863,584 bytes for CPU and GPU payloads combined. Both halls used 737,568 bytes across four regions and kept one live Mixed spotlight with one shadow face. There were no steady-state probe uploads, runtime ray dispatches or missing capture files.

Only the memory target of 8 MiB passed. Baking 100 lamps cut median GPU frame time by 76%, but all three baked scenes missed 30 FPS and the 1 ms sampling target. Even with sampling disabled, the outdoor GPU time exceeded the 33.33 ms frame budget. The APKs used debug builds and rendered more pixels than the Windows runs. Profile a release build at the intended game resolution before choosing defaults.

### Close-up shadow diagnostic before the fix

Separate from the timed runs, hold both the Route camera and the white sphere at movement frames 75, 100, 115, 128 and 143. Allow 18 frames per position. With the 32 m near range, curved bands are particularly visible on the sphere at frame 115. They persist with probe sampling disabled. Disabling directional shadow cascades while keeping probes and the Mixed spotlight shadow active removes the bands. Reducing **Lighting → Shadows → Near range (m)** to 12, 8 or 6 makes the pattern finer but does not eliminate it. This isolates a directional shadow artifact. The test does not establish which depth comparison or bias calculation causes it.
