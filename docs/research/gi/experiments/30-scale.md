# 30 — Quality and scalability

Compare per-hit shadows against E29 at identical room poses and independent reference rays. Check divider, held and moving views, disocclusion and convergence. Use the existing Nocturne import and connected city with indoor/outdoor traversal, measured eviction, local edits and 32 active movers and lights from thousands. Record desktop and physical Android timing and storage including preparation. Preserve both previous demos.

## Implementation

A runs on native Windows and in the Android Activity, using Kaiju offscreen Vulkan compute. Desktop draws the result through an opaque screen quad. Both use actual camera hits and three diffuse orders. The gallery is E28's imported Nocturne placement. The spatial index for the city materializes eight buildings around a street, with 32 local animated light and geometry pairs. Subagents handled the city, platform presentation and independent pixel oracle. The coordinator implemented the Vulkan integrator, occlusion guards, fixture integration and cross-device evaluation.

The first image filter incorrectly assumed a common triangle implied connectivity. It leaked into 799 dark pixels initially and 800 on subsequent updates. The final filter checks right and down edges in world space and follows only connected rows and columns on the same triangle. Both desktop divider modes now report zero dark-side leaks with all 32,000 lit controls present. The measured cost warrants keeping the 29 alternative. Only A was used. No further architecture slots were needed. These changes are based on fa7f4538f.

## Visual evidence

These are [native gallery](30/gallery.png), [room](30/room.png), [direct shadows](30/shadow.png), [inside](30/inside.png), [doorway](30/door.png) and [street](30/street.png) captures at 640×400 internal resolution in a 1280×720 window. The low-resolution pairs below are direct Vulkan readbacks at 320×200.

| Diagnostic | Previous lattice | Per-hit renderer |
|---|---|---|
| Room shadow visibility with sky disabled | ![Previous shadows](30/combined-shadow-29.png) | ![Per-hit shadows](30/combined-shadow-30.png) |
| Imported gallery with three indirect orders | ![Old gallery](30/gallery-combined-29.png) | ![New gallery](30/gallery-combined-30.png) |

## Shadow and bounce accuracy

The [independent CPU reference](../../../../src/integration_testing/gi30/quality_test.go) uses a separate binary BVH. Direct tests include every camera hit. Edges require neighboring samples on the same face with differing visibility and at least six display codes of mean contrast. Sky is disabled for this shadow diagnostic only. Numbers are mean absolute channel differences after the same tone curve on a 0–255 scale. This tests hard shadows cast by points and a directional sun. Pixel stair steps and stochastic indirect noise remain.

| Windows view | Visible hits | Edge pixels | Prior all | 30 all | Prior edges | 30 edges |
|---|---:|---:|---:|---:|---:|---:|
| Room | 53,394 | 2,301 | 2.500 | <.001 | 14.065 | <.001 |
| Motion | 53,394 | 2,690 | 2.761 | <.001 | 14.052 | <.001 |
| Camera cut | 46,038 | 2,521 | 2.727 | <.001 | 12.342 | <.001 |
| Nocturne | 51,428 | 2,260 | 51.640 | .004 | 48.188 | <.001 |

The room control uses 29's 8 intervals and 32 directions. Gallery uses the same lattice implementation at 28's gallery density of one interval and 24 directions. Both use the same tone curve and camera as 30. Compare independent three-order paths at a 32×20 grid of actual hits, two streams of 1,024 per hit. Split measures disagreement between those streams on indirect light. The 29 report used normalized linear luminance, so use these matched reruns for display comparisons.

| Windows view | Probes | Split | Prior indirect settled | 30 indirect at 1 / 4 / 32 / 64 | Combined first, prior → 30 | Combined settled, prior → 30 at 32 |
|---|---:|---:|---:|---|---|---|
| Room | 540 | 2.186 | 3.497 | 6.623 / 3.741 / 2.328 / 1.881 | 2.877 → 3.104 | 2.734 → 1.106 |
| Motion | 540 | 2.478 | 3.840 | 7.736 / 4.244 / 2.640 / 2.110 | 3.060 → 4.063 | 2.858 → 1.367 |
| Camera cut | 464 | 2.545 | 4.004 | 7.626 / 4.157 / 2.689 / 2.142 | 3.153 → 4.266 | 2.779 → 1.474 |
| Gallery | 512 | 2.019 | 21.895 | 12.872 / 7.257 / 3.340 / 2.704 | 57.137 → 3.542 | 56.986 → .958 |

The 30 gallery restores the previously dark floor. The [first moving estimate](30/combined-first-30.png) uses one path per pixel. On the motion pose its indirect error worsens from 4.384 to 7.736 compared with 29's first estimate. Any edit resets the image, which prevents stale illumination but discards valuable samples. A twelve-pose movement and camera-cut sequence matched forced restarts and held poses remained identical beyond 64. Do not infer two-frame convergence from immediate response.

## Residency and limits

The [streaming fixture](../../../../src/integration_testing/gi30/city.go) walks from one of sixteen rooms per building into the street and through successive cross streets. Eight nearby buildings are generated from descriptors and recycled. The street has a visible finite end at the resident boundary and distant light is omitted. The 32 active moving pairs are selected among 16,384 room candidates in the normal run. The query checks 128 candidates. [Tests](../../../../src/integration_testing/gi30/city_test.go) compare the selection with exhaustive discovery at fourteen poses, including turns. Local animation alters eight triangles and one light. Crowd changes 256 triangles and 32 lights. Both rebuild the resident hierarchy, so a local edit still costs work across the entire window.

The full 32×32 CPU traversal sampled 2,229 steps. It visited 1,024 buildings and evicted 1,016 before returning. The [Vulkan scale test](../../../../src/integration_testing/gi30/scale_test.go) also renders 558 positions along the entire route with 32 active pairs. The first image after cold return must be identical. A separate paired test rotates the order of three city sizes and checks every local frame byte-for-byte against its counterpart, including warm-up. Resolution is 96×60 to isolate the effect of city size while still charging query, geometry updates, compute and readback. This test excludes UI and display.

### Full-route results

| Buildings | Rooms and candidates | City bytes | CPU prep µs Windows / ARM | Local render ms Windows / ARM |
|---:|---:|---:|---:|---:|
| 64 | 1,024 | 45,272 | 6.94 / 15.77 | 2.467 / 42.968 |
| 1,024 | 16,384 | 75,992 | 6.81 / 12.47 | 2.485 / 42.536 |
| 4,096 | 65,536 | 174,296 | 6.84 / 8.85 | 2.490 / 40.468 |

CPU preparation includes checks and uses each size's whole traversal, so the number of steps varies. Local render is the median of three 120-frame means. ARM tests run from adb independently of the Activity. Individual ARM trial means span 36.915–44.063 ms, so the small differences do not support a speed ranking. All frames agreed within each device as world size grew. The 32-side traversal reached every building on both platforms. It did not attempt to render every building simultaneously. Relative to the 64-update image, errors at updates 1 / 4 / 32 measured 3.166 / 1.700 / .592 indoors, 5.334 / 2.947 / .904 at the doorway and 5.350 / 2.658 / .801 on the street on both machines. These are convergence diagnostics, not independent accuracy scores.

The ARM64 reference run reproduced the Windows room results at the displayed precision. Android gallery edge error went from 48.2093 to .0001, combined from 57.024 to .960. The divider passed in both modes on every one of eight frames on both machines, with light restored after removal. Desktop native presentation matched independently interpolated compute readback within .158–.204 mean code error across the gallery, room, direct, inside and street. No channel differed by more than three codes across those five tests. Return and inside PNGs matched exactly. This exercises the new presentation path. The historical 29 native material discrepancy remains specific to that older path.

## Storage

The solver reserves capacity for the largest fixture, the existing Nocturne GLB with 36,308 triangles. The portable Vulkan buffer and matching host array, private triangle and light snapshot and index scratch total 17,688,944 bytes at 320×200 or 34,584,944 at 640×400. A separate 864-face city-only allocation would require 5,921,536 bytes at 320×200. It is not used by the multi-scene demo. The fixture keeps at least 1,742,784 bytes of imported triangle values plus capacity slack, the room and the city. The latter uses 43,224 bytes plus two bytes per logical room. Android presentation adds 768,000 bytes, including a 256,000-byte image transfer per submission. Desktop staging and texture payloads each require 4 bytes per pixel. These are explicit buffer counts. Peak import allocations, driver and window buffers, process overhead and GPU residency need separate measurement.

## Platform measurements

Windows Ryzen 9 5950X and RTX 4070 with the debug editor, physical Samsung SM-F936U1 running Android 16, Go 1.27.5 and four Go workers. Matched 320×200 compute images, 1280×720 desktop viewport. Three launches per device, six blocks in fixed order, 32 warm and 120 timed steps per block. This yields 2,160 timed frames on each. Report the median of the three per-run statistics in milliseconds. Tests use the same renderer and controls for all poses. Subsequent manual control edits extended travel to the full route and reject stale Android touch responses, without changing the timed trajectories.

Desktop measures uncapped Kaiju update intervals with GPU drains at boundaries. Android paced time spans Activity bitmap submissions, request spans command to bitmap, draw covers the child scene update through synchronous Vulkan readback. No panel scanout. Thermal status 0 at all checks, battery level 79%, temperature 31.5 to 34.6 °C. Startup pauses and one mid-run interruption triggered automatic restarts. The summary accepts only the last complete uninterrupted sequence per process, checking all 912 frames. Android imports took 52.7–80.3 ms and first room requests 253–327 ms. Switching to gallery took 309–319 ms on the phone and 40–43 ms for the desktop draw.

| Workload | Desktop frame | p95 | p99 | Draw | Android paced | p95 | p99 | Request | Draw |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Room held | 2.156 | 6.011 | 6.323 | 1.544 | 17.522 | 43.073 | 49.810 | 12.394 | 9.776 |
| Room motion | 6.081 | 6.384 | 6.902 | 5.902 | 54.324 | 62.195 | 67.476 | 49.044 | 45.938 |
| City one animated pair | 8.703 | 10.595 | 11.014 | 8.527 | 136.347 | 148.358 | 150.851 | 131.088 | 127.773 |
| City 32 animated pairs | 11.028 | 12.314 | 13.699 | 10.838 | 136.721 | 149.168 | 154.258 | 131.399 | 128.048 |
| City travel | 9.820 | 11.101 | 11.304 | 9.639 | 168.326 | 179.248 | 206.309 | 154.989 | 151.511 |
| Gallery held | 2.627 | 8.206 | 8.649 | 2.180 | 43.967 | 143.788 | 146.679 | 39.658 | 37.191 |

Both held blocks include 32 active timed steps followed by 88 cache hits. The desktop room and gallery frames during active accumulation average 5.970 and 7.795 ms, falling to .769 and .757 ms cached. Phone draw only averages 36.408 and 133.752 ms active, .091 and 1.804 ms cached. Travel changes both camera and animated pairs. The phone spends 151.511 ms of 168.326 ms in the draw and 1.073 ms writing pixels. The median per-run maximum interval is 206.792 ms. Removing the bitmap bridge alone cannot deliver interactive game budgets.

A separate single 640×400 desktop trial measured 35.069 ms mixed, 44.382 ms local, 44.058 ms crowd and 43.679 ms travel. Gallery active took 39.427 ms. Resolution has a large impact. 29's 10.301 ms desktop and 45.981 ms phone mixed results ran at different resolutions and with a different pipeline. Do not infer a matched speedup. This is a quality path and stress control for 31, with no 2020 handset, power, sustained or competitive qualification.

## Reproduction

PowerShell from repository root. Use a Vulkan 1.1 device, Go 1.27.5, JDK, Python 3 and the Android SDK. Default platform android-37.0 and build-tools 36.0.0 can be overridden. Use one authorized ARM64 phone. Keep the debug signing key private and reuse the same output path for updates. The app packages the unmodified existing Nocturne GLB and reads it from its private cache. Close the interactive desktop window before rebuilding. Run each device's timing jobs serially.

```powershell
$o="$env:TEMP/gi30"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$env:GOMAXPROCS='4'
./tools/gi30-desktop.ps1 -BuildOnly
$env:KAIJU_RENDERER='vulkan'
$env:KAIJU_GI30_SMALL='1'
foreach($i in 1..3) {
    $env:KAIJU_GI30_CAPTURE="$o/desk$i"
    & "$o/kaiju-gi30.exe" -integrationtest=gi30
    if ($LASTEXITCODE) { throw 'desktop trial' }
}
$env:KAIJU_GI30_SMALL=$null
$env:KAIJU_GI30_CAPTURE="$o/large"
& "$o/kaiju-gi30.exe" -integrationtest=gi30
$env:KAIJU_GI30_CAPTURE=$null
./tools/gi30-android.ps1 -Install
foreach($i in 1..3) {
    & $adb shell dumpsys battery | Select-String '^  temperature|^  level'
    & $adb shell dumpsys thermalservice | Select-String '^Thermal Status:'
    & $adb shell am start -S -W -n org.kaiju.gi30/.Demo --ez benchmark true
    $processId=(& $adb shell pidof org.kaiju.gi30).Trim()
    $end=(Get-Date).AddMinutes(6)
    do {
        Start-Sleep -Seconds 6
        $log=& $adb logcat --pid=$processId -d -s KaijuGI:I
        if ((Get-Date) -gt $end) { throw "Incomplete trial $i" }
    } until ($log -match 'benchmark complete')
    $log > "$o/phone$i.log"
    & $adb shell dumpsys battery | Select-String '^  temperature|^  level'
    & $adb shell dumpsys thermalservice | Select-String '^Thermal Status:'
}
python tools/gi30/summary.py $o
$env:KAIJU_GI30_GALLERY=(Resolve-Path docs/examples/velvet/Content/models/Nocturne.glb).Path
$env:KAIJU_GI30_REFERENCE='1'
$env:KAIJU_GI30_READBACK="$o/desk3"
$env:KAIJU_GI30_IMAGES="$o/quality"
$env:KAIJU_TEST_VULKAN='1'
Push-Location src
go test -v -count=1 ./rendering/gi/trace ./integration_testing/gi30
Pop-Location
```

To repeat device checks, use a separate shell with the same adb and output paths. No game files or device settings are changed. Only temporary verification files in the unique working directory are removed.

```powershell
Push-Location src
$env:GOOS='android'
$env:GOARCH='arm64'
$env:CGO_ENABLED='0'
go test -c -o "$o/test30" ./integration_testing/gi30
go test -c -o "$o/core30" ./rendering/gi/trace
Pop-Location
$remote="/data/local/tmp/kaiju-gi30-$([guid]::NewGuid().ToString('N'))"
& $adb shell mkdir $remote
if ($LASTEXITCODE) { throw 'temporary directory' }
try {
    & $adb push docs/examples/velvet/Content/models/Nocturne.glb "$remote/gallery.glb"
    foreach ($name in 'core30','test30') {
        & $adb push "$o/$name" "$remote/$name"
        & $adb shell chmod 700 "$remote/$name"
        & $adb shell "cd $remote && GOMAXPROCS=4 KAIJU_TEST_VULKAN=1 KAIJU_GI30_REFERENCE=1 KAIJU_GI30_GALLERY=$remote/gallery.glb ./$name -test.v -test.timeout=8m" > "$o/$name.log"
        if ($LASTEXITCODE) { throw "device check $name" }
    }
} finally {
    & $adb shell rm -f "$remote/core30" "$remote/test30" "$remote/gallery.glb"
    & $adb shell rmdir $remote
}
```

Rebuild embedded shaders with `go generate ./rendering/gi/trace ./integration_testing/gi30/present` from src with glslc on PATH. Preserve both source and SPIR-V. Raw logs in the local output directory include desk1–3/frames.csv, large/frames.csv, phone1–3.log, quality.log, scale.log, core30.log, test30.log, thermal.log and regression logs. The desktop readback comparison runs only on Windows. The phone's standalone ADB tests verify accuracy and paired scaling separately from the foreground APK timings.

## Handoff

Normal desktop GI, offscreen, renderer, TinyBVH, laboratory and prior integration checks passed. F64, purego, race and vet passed for the GI and 30 packages. The ARM64 bounds, session and reference suites passed on hardware. The updated Android controls completed another full foreground smoke run outside the three timed repeats. Tapping the 32-mover city, End and Reset produced three separate 32-sample views. Initial and restored phone PNGs were byte-identical. The temporary device tests were removed and the final app remains installed. This is an opt-in renderer benchmark. It reuses one existing multi-mesh GLB and procedural test fixtures, with no authored game, Stage, material or gameplay changes. The walkthrough covers generated buildings and bounded geometric residency. General asset streaming, diverse imported environments and competitive qualification remain unproven.

Proceed to [31](../ROADMAP.md) with the [debt register](../ENGINEERING_DEBT.md). Preserve these pixel tests and compare the cost of per-hit direct light separately from indirect paths and spatial guards.
