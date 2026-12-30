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

The setup script refuses an existing directory. It validates the blank project, saves two editable PBR graphs through Material Studio, changes and reopens the Plaster roughness at 0.62 and 0.82, then saves the Stage and its Lighting settings. It bakes the Stage and an Android override in separate operations and validates again. CPU is the default with 32 samples, one bounce, seed 42 and budgets of 32 MiB and 8 MiB respectively. Use `-Backend compute`, `hardware` or `auto` to exercise another baker. To measure an older checkout, point `-Editor` to its matching binary, run from that checkout and pass `-Baseline` to omit GI commands and components.

## Scenes

* The default outdoor route crosses two overlapping volumes under a masked canopy. The banks are Mesh Terrain, the ground is an editable walkway and the white sphere moves across the red wall. The floor has a deliberate exclusion below it.
* Pass `-Scene hall -Lamps 1` and `-Scene hall -Lamps 100` on two separate projects. A density volume pins refinement over all fixtures. Compare the probe counts, bytes and live light counts, then check the Mixed spotlight, metallic moving sphere and shadow atlas. The live run restores the fixtures as real-time direct lights.
* Pass `-Scene room` for the sealed cell, red wall and a separate passage with a moving door. The sphere travels past the coverage edge. Generate a second project using `-Scene room -PanelOff` for the control. From `src`, run `go run ../docs/examples/automation/gi_benchmark/compare/main.go ROOM_DIR CONTROL_DIR` with both absolute paths. The comparison reads the verified Stage products through the CPU reference sampler and checks 60 covered points against 1% of the exposed reference patch's linear red change.

The Route camera and moving meshes have inspectable `bench.Route` and `bench.Move` components. Move their linked end markers to change the path. Adjust Repeats on Route. The path interpolates by frame and returns to its origin. Save Stage and bake again after changing static inputs. The scripts only create benchmark content in the new project.

## Android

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

## Initial verification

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

## Surface Duo 2 results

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

### Close-up shadow diagnostic

Separate from the timed runs, hold both the Route camera and the white sphere at movement frames 75, 100, 115, 128 and 143. Allow 18 frames per position. With the 32 m near range, curved bands are particularly visible on the sphere at frame 115. They persist with probe sampling disabled. Disabling directional shadow cascades while keeping probes and the Mixed spotlight shadow active removes the bands. Reducing **Lighting → Shadows → Near range (m)** to 12, 8 or 6 makes the pattern finer but does not eliminate it. This isolates a directional shadow artifact. The test does not establish which depth comparison or bias calculation causes it.
