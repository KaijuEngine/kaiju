# 31 — Hardware optimization

Use 30 as control. Compare at 320×200, four workers, aligned poses and measured time. Preserve the gallery, city, dynamic room, hidden donors, divider and exact direct shadow oracle. Test full versus reduced diffuse sampling, direct alone, residency, CPU SIMD and transfers. Record CPU and GPU split, quality curves, startup, byte counts and presentation. Aim for 30 minutes of continuous end-to-end travel per available device with thermal and power telemetry. The available SM-F936U1 does not qualify 2020 hardware. No additional milestones.

## Implementation and verification log

A adds explicitly device-local storage with a coherent staging buffer and copies only the active input prefix and final pixels. B runs four CPU visibility workers and compares CPU lighting to a GPU lighting dispatch. C splits hard direct shadows, diffuse work and shared-memory reconstruction. Full shades all paths. Fast schedules one of four interleaved pixel sets per update. All profiles keep the 30 scenes and the direct, indirect and combined views. No synthesis used.

The first desktop byte comparison found one, two and three one-code pixel differences between 30 and the split kernel in the three room views, zero in the gallery. Require byte equality for a memory-only change and for full versus sparse hard shadows, record differences across compiled kernels, check total absolute delta against one code per thousand image pixels and compare both to 30's independent shadow oracle. Both split modes passed 8 successive combined and indirect divider tests with zero dark-side leakage, positive left side, removal and blackout. Invalid submissions now close the draw callback to retries after an uncertain device state. The first matched median of three runs gave 2.887 ms per desktop travel interval and 65.328 ms per paced phone update.

## Matched measurements

Windows Ryzen 9 5950X and RTX 4070, Go 1.27.5 debug editor and physical Samsung SM-F936U1 Android 16. Same four Go workers, 320×200 compute image, 1280×720 desktop window, 32 warm then 120 measured updates per block as [30](30-scale.md). Three independent launches for Fast on each device, median of each per-run statistic, ms. Control profiles are single launches. Frame includes scheduling and native presentation on Windows. Android measures through bitmap submission and intervals between submissions. Neither measures photons on the panel. Draw includes discovery, scene update, tree, transfer, Vulkan wait and readback. These are complete demo intervals, not incremental cost inside a shipped game.

| Workload | 30 desktop | Fast frame / p95 / p99 / max | Draw | 30 phone | Fast paced / p95 / p99 / max | Request / draw |
|---|---:|---|---:|---:|---|---|
| Room motion | 6.081 | .890 / 1.058 / 1.836 / 1.863 | .728 | 54.324 | 54.978 / 60.424 / 61.945 / 63.109 | 49.619 / 46.634 |
| City local | 8.703 | 2.397 / 2.906 / 3.281 / 3.293 | 2.239 | 136.347 | 58.146 / 67.131 / 70.608 / 72.909 | 53.318 / 50.924 |
| City crowd | 11.028 | 2.422 / 2.703 / 3.070 / 3.339 | 2.267 | 136.721 | 58.735 / 67.723 / 71.186 / 72.288 | 53.760 / 51.358 |
| City travel | 9.820 | 2.887 / 3.397 / 3.779 / 3.805 | 2.719 | 168.326 | 65.328 / 70.985 / 72.364 / 73.470 | 59.817 / 57.320 |

Held room and gallery have 32 further accumulating steps then 88 cached steps. Desktop frames active → cached were .832 → .776 and 1.752 → .683 ms. Phone draws were 19.994 → .062 and 39.486 → 1.825 ms. Gallery still scans the input geometry each time. In launch one gallery import plus fixture setup was 40.91 ms desktop and 81.92 ms Android, first gallery draw 36.82 ms desktop and first gallery request 156.24 ms phone. First phone room request including startup was 261.11 ms.

## Movement of data

The desktop storage and staging memory flags were 1 and 14, the phone 1 and 15. Both used the requested device-local allocation. After initial full upload the header is 960 bytes. A geometry edit uploads that plus 32 bytes per occupied node and 60 per nondegenerate triangle. Room sent 7,336 bytes and gallery 3,002,704. Each active draw returns 256,000 bytes at 320×200. Vulkan commands include the transfer, compute barriers and completion wait. Copying those pixels into Go for the first room update fell from 4.886 ms mapped to .008 ms Full on the desktop. The final desktop texture still consumes another 256,000 bytes. The Android pipe still carries 256,000 bytes but the RGBA path removes the extra 256,000-byte integer array. These are payloads, not measured DRAM traffic.

The 36,308-face capacity uses 17,688,944 original host and mapped bytes including builder and snapshots. Fast and Full add 512,000 bytes across host and staging and one 7,575,152-byte storage allocation. On the phone both Vulkan allocations round up by 16 bytes each. Total 25,776,096 desktop or 25,776,128 Android. Count the 1,742,784-byte imported triangle slice, city 75,992 bytes, room, driver, presentation, pipelines and temporary build memory separately. At 640×400 the trace estimate is 34,584,944 + 2,048,000 + 16,791,152 = 53,424,096 bytes. This is not a process memory cap.

## Controls and interpretation

| Profile | Desktop room | Desktop travel | Phone room | Phone travel |
|---|---:|---:|---:|---:|
| Base, 30 kernels, mapped | 6.022 | 9.968 | 53.635 | 168.567 |
| Staged, 30 kernels | 1.211 | 4.746 | 54.231 | 168.322 |
| Full, split, device-local | 1.154 | 4.760 | 51.345 | 163.653 |
| Mapped, sparse | 5.670 | 12.456 | 52.248 | 64.660 |
| Fast, sparse device-local, median | .890 | 2.887 | 54.978 | 65.328 |
| Fast with old phone bridge | — | — | 54.938 | 66.121 |
| Direct with sparse sky | .723 | 1.457 | 32.550 | 47.978 |

One launch per control. Sequential profiles are sensitive to clocks and temperature. Base keeps 30's kernels with the shared contiguous geometry packing, and legacy phone bitmap conversion. Staged on Android uses the new bridge with a CPU channel permutation. Full and Fast write RGBA directly. The sparse memory-placement comparison isolates the storage change. Desktop needs the cached transfer. The phone appears comparatively insensitive to staging. The fast bridge demonstrably saves one array but its timing difference is too small to call reliable. A full-density update is preferable in the phone room. Travel benefits from reducing diffuse work. The direct diagnostic retains the first hit, hard shadows, connectivity guards, sky visibility and presentation. Against Fast the difference in travel means is 1.430 ms desktop and 17.350 ms Android. This is an indicative cost in separate runs and cannot certify an incremental production budget.

The 640×400 desktop Fast launch measured 1.562 / 4.485 / 4.492 / 5.820 ms for motion, local, crowd and travel versus 35.069 / 44.382 / 44.058 / 43.679 in 30. Gallery active 2.790 ms versus 39.427. This comparison changes the sampling rate. Do not attribute it all to faster transfers.

## Example views

| Full, first update | Fast, first update | Fast, update 32 |
|---|---|---|
| ![Full motion](31/full-motion-first.png) | ![Fast motion](31/fast-motion-first.png) | ![Fast held](31/fast-motion-held.png) |

[Native gallery](31/gallery.png) · [room](31/room.png) · [street](31/street.png). These are 640×400 compute results presented at 1280×720. The three comparison PNGs above use unscaled 320×200 readbacks.

## Quality at a time budget

The readback suite reused the independent 30 CPU oracle, two independent 1,024-walk estimates per visible grid hit. Error is absolute RGB display-code error per channel from 0 to 255. Times are cumulative ms with geometry already submitted, from input checks through readback. These curves isolate shading, transfer and reconstruction at a held pose after a change. They exclude scene loading and presentation. Phone clock ramp after pauses affects first samples. The [complete results](31/results.txt) include 1, 4, 8, 16 and 32 updates.

| Pose | Full combined 1 → 32 | Fast combined 1 → 32 | Full indirect 1 → 32 | Fast indirect 1 → 32 |
|---|---|---|---|---|
| Room | 3.104 → 1.106 | 6.385 → 1.411 | 6.623 → 2.328 | 13.849 → 2.887 |
| Motion | 4.063 → 1.367 | 7.958 → 1.595 | 7.736 → 2.639 | 15.838 → 3.166 |
| Cut | 4.266 → 1.474 | 8.679 → 1.716 | 7.626 → 2.689 | 16.186 → 3.084 |
| Gallery, phone | 3.539 → .960 | 7.188 → 1.513 | 12.833 → 3.342 | 25.984 → 5.079 |

Room values agree to three decimals between devices. Desktop gallery Full combined 3.542 → .958, Fast 7.188 → 1.515. Hard-shadow edge error stayed at or below .0001 on 2,260–2,690 classified edge pixels per view. Android also passed all divider and blackout checks and the split direct output matched Base exactly there. Same-face filtering and edge guards prioritize isolation. With sparse updates a thin face without an even/even sample can lose the entire sky and bounce estimate during repeated resets. Hard shadows and emission still respond. No claim of motion stability.

After a change the two split modes reach the same motion-pose error of 4.063 in one Full vs four Fast updates. That took .835 vs 2.057 ms on desktop and 39.54 vs 154.36 ms on the phone. Error 1.595 took 6.61 vs 14.03 ms desktop, 283.98 vs 1,145.34 ms phone. At a desktop budget of 7 ms the best measured motion checkpoints within budget were Base 4.063, Fast 3.028 and Full 1.595. At 300 ms phone they were 2.246, 3.028 and 1.595. No interpolation. Full also reaches 1.513 gallery error on the phone faster at 885.79 vs 1,386.40 ms. A filter radius change can raise error transiently, as in Full motion at 16. Fast optimizes time to a new image in complex motion. Full is better for isolated edits, inspection and settling. Switching mid-history is unsupported.

The desktop control marked purego initially selected AVX2 due to PowerShell argument expansion. Discard that measurement. The reporting script now rejects a mismatch between the recorded backend and a scalar label.

## Reproduction

From the checkout root with the same Go, Vulkan, JDK, Android SDK and ARM64 requirements as [30](30-scale.md#reproduction). Use one timing job per machine. Keep the interactive window visible. Install the APK before launching its tests. The signed development key stays in the local output folder. The Activity uses landscape mode. During automated benchmarks leave the phone foregrounded and connected. An interruption restarts the trial. A severe thermal indication stops the Android benchmark. The launcher does not change system sleep settings.

```powershell
$dir="$env:TEMP/gi31"
$env:GOMAXPROCS='4'
./tools/gi31-desktop.ps1 -Small
./tools/gi31-android.ps1 -Install
./tools/gi31/checks.ps1
./tools/gi31/checks.ps1 -Android
```

For interactive use close the desktop demo before building again. Use `-Profile full` for quality. Omit `-Small` for 640×400. Controls match [30](../IMPLEMENTATION_STATUS.md#run-30--quality-and-scalability). Android buttons select Fast, Full or E30. To repeat the short desktop measurements, build once then use the native executable. Run in a new PowerShell shell so the capture variables do not persist in the interactive session.

```powershell
$dir="$env:TEMP/gi31"
$env:GOMAXPROCS='4'
$env:KAIJU_RENDERER='vulkan'
$env:KAIJU_GI31_SMALL='1'
./tools/gi31-desktop.ps1 -BuildOnly
function Invoke-DesktopTrial($name,$variant) {
    $env:GI31_PROFILE=$variant
    $env:KAIJU_GI31_CAPTURE="$dir/$name"
    & "$dir/kaiju-gi31.exe" -integrationtest=gi31
    if($LASTEXITCODE){throw $name}
}
Invoke-DesktopTrial desk1 fast
Invoke-DesktopTrial mapped mapped
Invoke-DesktopTrial full full
Invoke-DesktopTrial desk2 fast
Invoke-DesktopTrial desk3 fast
Invoke-DesktopTrial staged staged
Invoke-DesktopTrial direct direct
Invoke-DesktopTrial base base
$env:KAIJU_GI31_SMALL=$null
Invoke-DesktopTrial large fast
```

Phone captures require a fresh log name. The script polls only the test Activity log and records thermal and process samples during sustained travel. Keep a single adb device selected.

```powershell
$dir="$env:TEMP/gi31"
foreach($i in 1..3){./tools/gi31/measure.ps1 -Log "$dir/phone$i.log"}
./tools/gi31/measure.ps1 -Log "$dir/legacy.log" -Legacy
foreach($variant in 'Full','Mapped','Staged','Direct'){
    ./tools/gi31/measure.ps1 -Profile $variant.ToLowerInvariant() -Log "$dir/phone$variant.log"
}
./tools/gi31/measure.ps1 -Profile base -Legacy -Log "$dir/phoneBase.log"
./tools/gi31/measure.ps1 -Log "$dir/sustain.log" -Seconds 1800
```

For desktop endurance use a new shell with the previously built executable and an empty gpu.csv destination. On the tested machine use the following command. Other GPUs require their own power and temperature tooling. The script records per-frame timings on disk and process heap samples every ten seconds. End the process normally to flush the final rows.

```powershell
$dir="$env:TEMP/gi31"
$env:GOMAXPROCS='4'
$env:KAIJU_RENDERER='vulkan'
$env:KAIJU_GI31_SMALL='1'
$env:GI31_PROFILE='fast'
$env:GI31_SECONDS='1800'
$env:KAIJU_GI31_CAPTURE="$dir/long"
$job=Start-Process "$dir/kaiju-gi31.exe" -ArgumentList '-integrationtest=gi31' -WorkingDirectory (Get-Location).Path -PassThru
do {
    nvidia-smi --query-gpu=timestamp,power.draw,temperature.gpu,utilization.gpu,clocks.sm,memory.used --format=csv,noheader,nounits | Add-Content "$dir/gpu.csv"
    Start-Sleep -Seconds 5
    $job.Refresh()
} while(!$job.HasExited)
python -B tools/gi31/summary.py $dir --sustained
```

From src, `go generate ./rendering/gi/trace ./integration_testing/gi31` rebuilds embedded SPIR-V with glslc. The standalone reference suites use the same Nocturne GLB as the demos. The city and room are transient renderer tests. There are no changes to games, saved stages, materials, controls of existing demos or default rendering settings.

## CPU and GPU work division

B measures 64,000 primary queries, hard point and sun visibility and direct shading. Three trials of four measured poses each after one warm pose, median of means in ms. Wide8 uses existing TinyBVH native kernels. Scalar uses an explicitly verified purego build. CPU total includes dynamic preparation. Split adds packing, upload, Vulkan shading, wait and readback to the same CPU visibility. GPU is the mapped 30 direct Raw renderer at the same camera with black sky. It still runs its first escape query. No indirect lighting, filtering, scene generation or presentation here. This is a placement diagnostic, not a substitute solver.

| Device / scene | Scalar visibility | SIMD visibility | SIMD CPU total | SIMD + Vulkan | GPU control |
|---|---:|---:|---:|---:|---:|
| AVX2 room | 45.911 | 9.590 | 13.448 | 14.600 | 5.076 |
| AVX2 crowd | 89.899 | 21.503 | 25.878 | 26.620 | 5.768 |
| AVX2 gallery | 64.510 | 11.097 | 13.926 | 16.130 | 6.144 |
| NEON room | 76.482 | 22.628 | 27.725 | 24.327 | 29.555 |
| NEON crowd | 133.715 | 45.160 | 51.003 | 47.237 | 56.491 |
| NEON gallery | 84.361 | 28.222 | 32.082 | 29.542 | 65.924 |

The split uploads 768,896–800,000 bytes and reads 256,000 bytes each update. Desktop spends around 4.8 ms just copying the mapped output compared with .21–.24 ms on ARM. Median direct RGB code error vs the control was below .0001 in each native case. Crowd preparation with refit took .098 ms desktop and .146 ms Android compared with .679 and 1.032 ms just rebuilding the Wide8 structure. CPU queries dominate. NEON reduced visibility time by 2.96–3.38×. This is worth retaining for mobile queries. It does not justify moving the complete path tracer to the CPU. Compare against the new device-local display path before attributing the black-sky win to processor choice.

## Sustained travel

Fast, same viewport, 32 warm updates then 1,800 seconds of foreground travel, changing both camera and 32 animated pairs. Distance advances at one unit per second, reverses at the ends of the 557-unit route. Phase advances .8 radians per second. Devices follow the same time trajectory at different rates. No artificial frame cap on desktop. The Activity waits for animation callbacks. Samples include regular logging and system activity. Short tests use a different trajectory. Means below are for entire runs.

Windows completed 668,803 measured frames in 1,800.001 seconds. Frame mean / p95 / p99 / maximum were 2.691 / 3.158 / 3.485 / 27.289 ms. Draw 2.525 / 2.920 / 3.282 / 15.941 ms. Upload .098 / .117 / .209 / 14.524 ms. First and last five minutes averaged 2.697 and 2.690 ms. Whole-process Go allocations averaged 26.21 per update. Sampled heap peaked at the first checkpoint at 144.78 MB including startup allocations and ended at 42.57 MB. The RTX 4070 board averaged 83.13 W, 53.45 °C and 71.08% utilization over 355 roughly five-second samples including launch. Peak 87.07 W and 58 °C. The board includes other desktop activity. Eleven process-specific Windows GPU samples from minutes 21–29 showed constant committed storage of 466,731,008 bytes including driver and engine, and 878 handles. Board usage ranged from 1,695 to 2,651 MiB. This telemetry cannot isolate GI power or memory.

The Android Activity paused after 1,665.368 seconds logged (26,267 frames, 63.402 ms mean). The resumed renderer restarted the trial automatically. The original host logger expired at its wall-clock timeout. A second collector attached to that same Activity before timeout. The script now supports `-Attach` and a bounded grace period for one restart. Only the final uninterrupted trial is scored. The interruption itself exercised teardown and re-creation. No claim about what caused the pause.

The physical SM-F936U1 completed 26,591 measured submissions in 1,800.014 seconds after that restart. Paced mean / p95 / p99 / max were 67.693 / 82.6 / 88.7 / 112.314 ms. Request through bitmap was 62.493 / 76.1 / 80.9 / 92.443 ms. The percentiles are whole-run upper bucket edges at .1 ms precision. First and last 30 bins averaged 73.745 and 66.475 ms paced. Variation includes scene complexity. Child reporting uses independent ten-second bins. Excluding its startup bin, 26,422 samples averaged 59.946 ms draw and .888 ms pipe, with 6.86 allocations per update including the command parser. Sampled child heap peaked at 13.03 MB. Renderer RSS was 55,604–55,616 KiB. Activity PSS grew from 65,267 to 72,699 KiB over the measured bins. No Android allocation plateau is established for the whole app. Investigate framework and bitmap retention before shipping.

The phone was already warm at restart. The skin sensor measured 38.1–38.7 °C and battery broadcasts reported 36.6 °C. Android thermal status stayed 0. This does not establish GPU clock stability. Net battery current on USB reported −34 to +32 µA, median −1, at 4,165 mV, 79% throughout. These readings have insufficient resolution or scale for a meaningful power estimate. Device powerstats exposed no usable rails. Measure with an external power meter on target hardware. There was no connected 2020 phone.

## Verification

Hardware curves, independent edge checks, changed inputs, blackout, divider, capped history, odd-sized RGBA readback and callback expiry passed on both devices. The full desktop renderer, GI, offscreen, TinyBVH, GI lab and previous demo regressions passed. F64, explicitly verified purego, race and vet checks passed on the GI packages. Desktop resident replay passed Vulkan validation. The optional WGSL test requires naga, unavailable here. Recompiled embedded shaders and validated SPIR-V for Vulkan 1.1.

After endurance, run three additional six-block launches in order with Direct, Fast and Direct. Use desktop names bracketA, bracketB, bracketC with Invoke-DesktopTrial at the small resolution, and phoneBracketA.log, phoneBracketB.log, phoneBracketC.log with measure.ps1. The [recorded statistics](31/results.txt) show travel intervals of 1.480 / 2.880 / 1.454 ms desktop and 48.609 / 67.197 / 48.063 ms Android. The difference from the mean of the two direct controls was 1.413 ms and 18.861 ms. The analogous room differences were .187 and 21.951 ms. Different clock states and shared primary work still limit the inference.

On the installed Activity, switching scenes and profiles and selecting the indirect-only view produced two distinct 32-update captures. [Full combined](31/fullPhone.png) · [Fast indirect](31/bouncePhone.png). The app was stopped and left installed.

## Handoff

Select Fast for interactive city motion and Full for quality and settling. Keep 30, the memory controls and the CPU split test. Three architectures used, synthesis unused. Deliver the engineering demo with [recorded debt](../ENGINEERING_DEBT.md). The measured 2020-class production and competitive requirements remain open. [32](../ROADMAP.md) is the last authorized milestone. Start from an ordinary rendered game frame with GI disabled and measure the same frame with GI enabled. Resolve visibility and presentation costs before claiming a production lighting budget.
