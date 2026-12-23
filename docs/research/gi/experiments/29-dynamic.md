# 29 — Dynamic lighting and geometry

## Scope and controls

First keep the E28 room running and implement a complete rebuild control. Test a persistent static graph with a reversible dynamic overlay at equal direction counts. Fixed slots keep sample identity stable through removal and reinsertion. Require finite bounded outputs, immediate response, no stale donors, safe resource use, direct-only and stationary reuse, lit and dark controls. Check rigid motion, deformation, insertion and deletion, several simultaneous edits, stops, camera disocclusion, material changes, moving point lights, emissive faces and directional sun and sky. Compare per-site indirect error and brightness against fresh rebuild and verify independent physical responses. Measure frame cost, update work, retained storage and start-up. Keep desktop and Android interactive, and report presentation boundaries. Production misses belong to 30–32.

## Implementation checkpoint

The desktop opaque draw and Android compute path now show identical moving faces. Initial desktop display parity differed by .107–.348 of a display code on average over nonblack shots. In the independent single-lamp test 2,793 visible gem pixels received both components. Removing the black gem uncovered 16,111 exterior direct shadow pixels, and changing its reflectance affected at least 45,344 exterior indirect red values. Reinstating the same geometry restored the images. The analytical and mixed-edit tests cover the static and dynamic sides of the exchange.

## Delivered system

Run [the demo](../IMPLEMENTATION_STATUS.md) or follow the [reproduction steps](#reproduction) below. This is the E29 working tree on 8957b661c. It extends the opt-in test renderer without changing saved projects. Three subagents covered motion, Vulkan bindings and Android presentation, including independent lighting and image tests. The coordinator integrated the multi-source solver, shared fixture, desktop interaction, offline reference and measurements.

![Initial room with lamp, sky, sun, fill light and emissive panel](29/combined.png)

Compare [indirect only](29/indirect.png), [in motion](29/motion.png), [both movers removed](29/uncovered.png) and [panel emission alone](29/emission.png). These are 1280×720 native Vulkan captures. The phone ran the same scene at 640×400. Interactive phone checks covered motion and orbit, repaint, removal, isolated emission, indirect, blackout and reset.

The [scene](../../../../src/integration_testing/gi29/scene.go) uses 50 fixed triangles, 16 for a translating and rotating gem and 12 for a folding shutter. It changes the left wall and gem reflectance in place. The two point lights, emissive panel, sun and constant sky can be isolated. The shutter changes shape and the opening onto the panel. This tests an indoor scene with light escaping to the sky. Streaming through indoor and outdoor environments belongs to 30.

- A refits the BVH and retraces all active transport links and filter visibility after a geometry edit. This control preserves slots and ray seeds. Cold reconstruction from a new tree is checked separately.
- B refits the same tree, retraces moving receivers and repairs cached links and filter edges potentially affected by the old and new geometry. A lost contribution can return on removal. Albedo and light changes reuse geometry links. Both paths recompute direct shadows on edits. See the [architecture](../ARCHITECTURE.md).
- Keep B for the demo. A remains the exhaustive control and bounded fallback. No C or synthesis. Matched work uses 8 lattice intervals (45 sites per face), 3,510 sites and 32 directions each, with three diffuse orders and the E28 guarded filter. E28 used 16 intervals and 96 directions for its 64-face static room. Reducing density kept the dynamic test interactive. Neither cost nor quality changes relative to 28 isolate the new algorithm.

## Timing

Windows desktop, Ryzen 9 5950X and RTX 4070, Go 1.27.5, debug editor build, Vulkan opaque draw. Android 16, physical SM-F936U1, foreground ARM64 app and Go child, Vulkan compute and bitmap display. Four Go workers, three separate launches on each. Nine blocks per launch with 32 warm and 120 measured updates each. Medians of the three means and of each per-run percentile, in milliseconds. Each platform supplied 3,240 measured updates. The first benchmark attempt encountered a launch pause and was discarded. The Activity now restarts the entire trial on a pause. All three accepted phone launches include uninterrupted frame sequences 0 through 1367 after startup. Battery temperature rose from 31.2 to 32.7 °C and thermal status stayed at 0 at the checks. No sustained thermal or power inference.

The still block holds the default pose. Lights moves the primary point alone. Rigid moves the gem alone and deform bends the shutter alone. Mixed moves all three. Direct uses mixed motion and zero bounce orders. Rebuild uses mixed motion with A. Broad alternates the mixed scene with both movers absent and repainted surfaces. Repeat returns to mixed. Links count fresh hemisphere traces per update, excluding direct shadows, guard tests, refit and scanning. Their time is included. The direct diagnostic still maintains the visibility graph for sky and mode changes, so subtracting it cannot measure total incremental GI cost.

### Desktop

Uncapped engine frame intervals with GPU drains at sample boundaries. Solve includes pose construction, visibility, relighting and reconstruction. Pack includes geometry staging. Submit measures the render-thread upload call on the caller, not isolated GPU time. Interactive playback has a 60 FPS cap.

| Block | Frame | p95 | p99 | Solve | Pack | Submit | Links |
|---|---:|---:|---:|---:|---:|---:|---:|
| Still | 0.535 | 0.670 | 1.000 | 0.003 | 0 | 0 | 0 |
| Lights | 1.826 | 2.058 | 2.164 | 1.688 | 0.042 | 0.031 | 0 |
| Rigid | 7.780 | 8.761 | 9.186 | 7.557 | 0.042 | 0.097 | 28,088 |
| Deform | 6.791 | 7.765 | 8.176 | 6.578 | 0.042 | 0.092 | 21,132 |
| Mixed | 10.301 | 11.593 | 12.266 | 10.062 | 0.042 | 0.100 | 54,225 |
| Direct | 10.022 | 11.331 | 12.089 | 9.796 | 0.029 | 0.099 | 54,225 |
| Rebuild | 16.877 | 18.271 | 18.597 | 16.584 | 0.043 | 0.108 | 112,320 |
| Broad | 7.638 | 11.399 | 11.895 | 7.296 | 0.042 | 0.189 | 33,986 |
| Repeat | 10.280 | 11.515 | 12.255 | 10.028 | 0.043 | 0.099 | 54,225 |

### Android

Request measures the Activity round trip to bitmap submission. Paced measures successive submissions, including scheduling. Neither includes panel scanout. Vulkan includes projection, binning, dispatch and readback. Pipe times the child writing the pixels. The remaining time includes UI and interprocess work.

| Block | Request | p95 | Paced | Paced p95 | Solve | Vulkan | Pipe |
|---|---:|---:|---:|---:|---:|---:|---:|
| Still | 6.730 | 8.383 | 9.230 | 14.916 | 0.014 | 4.529 | 1.044 |
| Lights | 16.253 | 23.088 | 21.050 | 30.148 | 7.341 | 5.475 | 1.672 |
| Rigid | 33.483 | 41.996 | 38.608 | 49.031 | 23.498 | 6.798 | 1.701 |
| Deform | 31.234 | 38.022 | 36.762 | 45.796 | 21.024 | 6.667 | 1.766 |
| Mixed | 40.353 | 49.419 | 45.981 | 57.548 | 30.181 | 6.633 | 1.930 |
| Direct | 40.773 | 50.478 | 46.083 | 58.271 | 30.545 | 6.620 | 1.941 |
| Rebuild | 46.352 | 56.851 | 51.624 | 63.401 | 36.951 | 6.090 | 1.506 |
| Broad | 34.563 | 50.816 | 40.181 | 58.376 | 24.530 | 6.573 | 1.856 |
| Repeat | 40.644 | 50.027 | 46.168 | 57.395 | 30.286 | 6.715 | 1.947 |

B retraced 51.7% fewer links on both platforms. It saved 39.0% of desktop frame time, 12.9% of Android request time and 10.9% of Android paced time. The phone mixed means ranged from 45.336 to 47.523 ms paced versus 50.460 to 52.089 for A. Repeating B after A produced a similar result. The phone delivers about 22 mixed updates/s. Counting rays alone overstates the improvement. The direct diagnostic costs almost the same as combined during geometry changes. The large remaining cost is shared by both, including full dependency scans and live visibility.

### Setup and storage

- Desktop world build 13.66–14.12 ms, setup through draw registration 20.36–21.40 ms including build. A full change sends 25,272 geometry bytes and a 14,336-byte atlas. Phone world build 57.03–84.53 ms and first child response 117.61–146.68 ms including build. These exclude OS launch.
- Solver buffers and scratch total 3,185,450 bytes for B versus 930,626 for A. The 2,254,824-byte premium buys selective repair. Android adds 2,164,744 raster bytes and 3,072,000 presentation bytes, giving 8,422,194 accounted bytes for B. The pixel pipe transfers 1,024,000 bytes per update.
- The Android Activity alone reported 51,645–62,575 KiB PSS at the mixed block across launches. This separate process metric includes platform overhead and excludes the renderer child. Buffer counts do not establish peak working set, allocator cost, GPU driver residency or zero allocations. Switching controls constructs a new graph during warm-up.

## Correctness and quality

Both machines passed [motion replay](../../../../src/integration_testing/gi29/replay_test.go). Six sequences of 24 edits plus two held updates gave 156 comparisons per device. All filtered RGB site samples exactly matched A at each step, including simultaneous removal, insertion and repaint. Every change responded immediately. At the final pose the first update's indirect luminance error relative to a fresh settled graph was 3.99% rigid, 3.71% deformation, 3.11% mixed, 3.11% broad, 3.11% lights and 3.84% repaint. The second update measured zero error in each sequence. The third required no new upload and repeated the second. This establishes recovery for these inputs. A first moving frame uses only half the transfer directions.

The [offline reference](../../../../src/integration_testing/gi29/reference_test.go) traces fresh cosine walks using a separate binary tree at actual camera hits across a 32×20 grid. Two independent streams of 1,024 walks per hit include emission, points, sun and sky through three indirect orders. Compare linear site interpolation before atlas encoding. Errors are sums of absolute luminance differences divided by total reference luminance. Brightness is the ratio of total indirect luminance to reference. RGB is mean absolute indirect channel error. The last column compares the reference streams to show sampling uncertainty.

| View | Hits | Direct | First indirect | Settled indirect | Brightness | RGB | Combined | Stream difference |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Initial | 539 | 4.26% | 9.48% | 8.51% | 95.90% | .01906 | 4.84% | 5.31% |
| Motion pose | 539 | 6.34% | 10.71% | 9.57% | 96.69% | .02067 | 6.28% | 5.60% |
| Removed | 539 | 3.36% | 9.06% | 8.34% | 95.80% | .02106 | 4.25% | 5.01% |
| Paint | 539 | 4.31% | 8.98% | 8.31% | 96.28% | .01826 | 4.81% | 4.76% |
| Camera cut | 463 | 8.97% | 10.85% | 10.17% | 94.56% | .02575 | 8.28% | 4.99% |

Android agreed at the displayed precision. Its first paint ratio was .08984 versus desktop .08983. The camera cut missed the historical 95% brightness diagnostic. The absolute image error persists after history settles. Smoothing and interpolation visibly soften shadows and leave triangular changes in brightness on large faces.

[Readback tests](../../../../src/integration_testing/gi29/readback_test.go) checked eleven native images against Vulkan compute on desktop at equal resolution, with a visibility mask. Initial and returning PNGs were identical. The all-off compute image was black. Six native channels inside the mask differed by over three codes on blackout, consistent with a raster coverage discrepancy. Panel-only was the largest mean difference at .348 codes, with 48,339 of 2,073,732 channels over three. Verify these edges again in 30. The single-lamp reflector intervention on Android measured 2,793 receiving pixels, 45,342 exterior reflected-red changes and 16,111 uncovered shadow pixels. Native Windows PNG comparison was desktop-only.

Solver tests cover source units, linear addition before filtering, missing and restored donors, escape changes, sealed partitions with lit controls, invalid input, bounds and legacy parity. Windows checks included normal, F64, purego, race, vet, GI laboratory, TinyBVH, rendering, offscreen and integration controls. ARM64 checks ran on the physical phone. An additional desktop test reserved more than 2,097,152 links and confirmed exhaustive fallback when inserting a face. The fixture creates no persistent project content. No Stage or Material Studio assets were changed.

## Reproduction

From the checkout root in PowerShell with Go, Python 3, Vulkan, JDK, Android platform tools, SDK platform android-37.0 and build-tools 36.0.0. Close the demo before rebuilding. The Android script accepts SDK, platform, build-tools, serial and output overrides. Keep the local signing key private.

```powershell
$out="$env:TEMP/kaiju-gi29"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$env:GOMAXPROCS='4'
./tools/gi29-desktop.ps1 -BuildOnly
$env:KAIJU_RENDERER='vulkan'
foreach ($i in 1..3) {
    $env:KAIJU_GI29_CAPTURE="$out/desk$i"
    & "$out/kaiju-gi29.exe" -integrationtest=gi29
    if ($LASTEXITCODE) { throw "Desktop trial failed" }
}
$env:KAIJU_GI29_CAPTURE=$null
./tools/gi29-android.ps1 -Install
foreach ($i in 1..3) {
    & $adb shell am start -S -W -n org.kaiju.gi29/.Demo --ez benchmark true
    $processId=(& $adb shell pidof org.kaiju.gi29).Trim()
    $end=(Get-Date).AddMinutes(4)
    do {
        Start-Sleep -Seconds 3
        $log=& $adb logcat --pid=$processId -d -s KaijuGI:I
        if ((Get-Date) -gt $end) { throw "Incomplete trial $i" }
    } until ($log -match 'benchmark complete')
    $log > "$out/phone$i.log"
}
python tools/gi29/summary.py $out
Push-Location src
$env:KAIJU_TEST_VULKAN='1'
$env:KAIJU_GI29_REFERENCE='1'
$env:KAIJU_GI29_READBACK="$out/desk3"
go test -v -count=1 ./rendering/gi/... ./integration_testing/gi29/...
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run 'GI28|GI29'
go test -count=1 ./tinybvh ./integration_testing/gilab/... ./rendering ./rendering/offscreen
Pop-Location
```

For phone correctness, from src build with GOOS=android, GOARCH=arm64 and CGO_ENABLED=0 in a separate shell. Use `go test -c -o "$out/gi29core" ./rendering/gi` and `go test -c -o "$out/gi29test" ./integration_testing/gi29`. Push both into a unique temporary directory under /data/local/tmp using adb, chmod 700 the two files and run each there with `GOMAXPROCS=4 KAIJU_TEST_VULKAN=1 KAIJU_GI29_REFERENCE=1 ./gi29test -test.v -test.timeout=4m` substituting the binary name. Remove those two files and the empty directory afterwards. The device test intentionally skips TestDesktopReadback. Local logs include desk1–3/frames.csv, phone1–3.log, final.log and device-gi29core.log and device-gi29test.log in the output directory.

The [summary script](../../../../tools/gi29/summary.py) rejects incomplete runs and checks Android masks. Keep the phone in the foreground and record thermal status and battery temperature around runs. These timings are specific to the demo. The next milestone is [30 — Quality and scalability](../ROADMAP.md).
