# Afterlight on Android

The examples assume the default `.cache` directory. If you set
`KAIJU_ENGINE_CACHE`, substitute that directory for `.cache` in explicit
paths. The tools use it automatically for default inputs and outputs.
Keep required evidence outside volatile storage.
The Android debug signing key stays in the checkout under `.cache/gi-android`.

For the SCF3 cost breakdown only, `--visible-requests 5` with `--cache vertex` suppresses the fragment read. Selector `6` with `--cache direct` reads an all-zero atlas without following splits. Both keep the request tree active. Never score them as mapped zero or as lighting. Use separate projects and save their own manifests.

Run from the Kaiju checkout on Windows. Use Python 3.11+, Go 1.27+, a JDK,
Android SDK platform `android-37.0` or `android-36`, build tools `36.0.0`
or `36.1.0` and Android NDK r27. The script looks in `%LOCALAPPDATA%/Android/Sdk` and
`.cache/gi-android/android-ndk-r27d`. Override these with `--sdk` and
`--ndk`. The NDK must contain the LLVM Windows toolchain and NativeActivity
glue. Verify the Windows archive against the official SDK repository metadata
before extraction.

Use two separate saved projects created with [author.py](../author.py).
Build the original project with the editor from revision `c5c04c9b6` in
`.cache/gi-original`. Keep that project's SDK and shader products together.
Build the other project with the editor from the checkout being evaluated.
The default project paths are `.cache/gi-production` for the original and
`.cache/gi-live` for all other modes. Use `--project` and `--engine` to
choose a different project and its matching Kaiju checkout.

## Surface cache comparison

Use a [matching Windows archive](../PLAY.md#surface-cache-comparison-on-windows)
and the separate research package on the authorized Surface Duo 2.
Check the installed package and any Play Protect dialog before replacing
the research build. A pending review requires the owner before installing
or launching. Keep the original app untouched. Use a fresh directory for
each control. Set `$serial` and `$ndk` as in the research procedure.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE = '1'
$a = 'tools/gi-production/android'
$scene = 'gallery'
$control = 'zero'
$selector = @{zero='3'; frozen='4'}[$control]
$out = ".cache/gi-cache-$scene-$control-" + [guid]::NewGuid().ToString("N")
python -B "$a/build.py" session --visible --visible-requests $selector --visible-rays 32 --point-shadows --material-texels --project ".cache/gi-cache-$scene" --reuse-archive --ndk $ndk --output-dir $out
if ($LASTEXITCODE) { throw "Build failed" }
$apk = (Get-ChildItem "$out/afterlight-session-visible-*.apk").FullName
$phone = @('--serial',$serial,'--apk',$apk)
python -B "$a/session.py" install @phone --receiver visible --model 'Surface Duo 2'
if ($LASTEXITCODE) { throw "Check installation and owner review" }
$arm = @('--scene',$scene,'--cache',$control,'--material-texels')
python -B "$a/visible_pixels.py" @phone @arm --output "$out/tour.json"
if ($LASTEXITCODE) { throw "Inspect the paired capture before timing" }
python -B "$a/visible_cost.py" @phone @arm --screen --output "$out/cost"
```

Repeat with `$control = 'frozen'` using the same archive. Verify each
off/lookup pair against its own APK. Compare the two sets of counters
and off hashes using `visible_pixels.py --replay ZERO.json --compare-frozen FROZEN.json`. Add
`--opaque-depth` to build, capture and cost commands together for a
depth-first trial. Both controls have tracing disabled. Never run the
32-direction live Nocturne workload on the phone. Replay with
`visible_pixels.py --replay FILE.json` or `visible_cost.py --replay DIRECTORY`
without contacting a device. The [Windows checks](../PLAY.md#surface-cache-comparison-on-windows)
describe the image and timing requirements.

Use the same [cache counter definitions](../PLAY.md#surface-cache-comparison-on-windows)
on both platforms. A new lookup log must have positive, four-byte-aligned
draw-header transfers. Both extra counters must be zero in the off arm.

For a separate timing diagnostic, add `--demand-timing` to both
`build.py` and `visible_cost.py`. This enables the Android
`surfacedemandtiming` tag and requires one `surface-demand` GPU timestamp
range inside opaque on each of the 120 lookup submissions per launch.
The off arm must have none. Read `results.tour.lookup.surface_demand`
and `results.idle.lookup.surface_demand` in `summary.json`. Each has
ordered `samples_ns` in launch order and `stats_ms`. The range is
already included in opaque and frame time. Pass totals exclude the
nested entry to keep comparisons with ordinary builds meaningful.

## Live first-hit sessions

Use a current [Windows project and archive](../PLAY.md#live-first-hit-tour).
Set `$serial` to the authorized Surface Duo 2 and keep the same side-by-side
package setting throughout. Use `gallery`, `textured` or `nocturne`.
The dedicated APK accepts 720p off and live sessions. Interactive play
supports tour and idle without image readback. The pixel command separately
records the raw off and live tours for offline verification.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE = '1'
$a = 'tools/gi-production/android'
$scene = 'gallery'
$out = ".cache/gi-visible-$scene-" + [guid]::NewGuid().ToString("N")
python -B "$a/build.py" session --visible --visible-rays 32 --point-shadows --project ".cache/gi-general-$scene" --reuse-archive --output-dir $out
$apk = (Get-ChildItem "$out/afterlight-session-visible-*.apk").FullName
$phone = @("--apk", $apk, "--serial", $serial)
python -B "$a/session.py" install @phone --model "Surface Duo 2" --receiver visible
python -B "$a/session.py" play @phone --model "Surface Duo 2" --receiver visible --mode live --route tour --size 720p
python -B "$a/visible_pixels.py" @phone --scene $scene --output "$out/tour.json" --rays 32
python -B "$a/visible_pixels.py" --replay "$out/tour.json"
```

When comparing the original triangle paths, append `--visible-requests 1` (constant bins) or `--visible-requests 2` (guarded filtering) to the visible session build command. This sets the same gameplay selector as the Windows `KAIJU_GI_REQUESTS` option at link time. Omitting the option preserves the original tile control. Keep the APK hash with the choice, since all three use the visible session protocol. Capture with `--zero` at 32 directions before live testing. Use a fresh output file for every comparison.

Add `--material-texels` to both build and capture for the alternate texture
control. Keep ray counts identical. Replaying a failed or partial JSON
report preserves the failure. This diagnostic does not measure frame time.

## Stationary surface chart checks

Use a fresh, validated project with its matching SDK and current gameplay
files. Keep one APK per scene for all four launches. Set `$serial` to the
authorized Surface Duo 2. Use `gallery`, `textured` or `nocturne` for the
scene. The host checks 276, 916 or 36,308 captured faces respectively.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE = "1"
$env:Path = "C:\Program Files\Android\Android Studio\jbr\bin;" + $env:Path
$a = "tools/gi-production/android"
$ndk = "$env:LOCALAPPDATA\Android\Sdk\ndk\27.0.12077973"
$scene = "gallery"
$out = ".cache/gi-general-$scene-charts-" + [guid]::NewGuid().ToString("N")
python -B "$a/build.py" session --charts --project ".cache/gi-general-$scene" --output-dir $out --ndk $ndk
$apk = (Get-ChildItem "$out/afterlight-session-charts-*.apk").FullName
$phone = @("--apk",$apk,"--serial",$serial,"--receiver","charts")
python -B "$a/session.py" install @phone --model "Surface Duo 2"
python -B "$a/receiver_pixels.py" @phone --scene $scene
```

`--charts` enables pixel verification. The runner checks the APK digest and
launch identity, then samples 12 fixed ticks and three displayed frames per
launch at 1280 × 720. The two disabled launches and the frozen zero atlas
(`live`) must agree exactly within each capture method. Frozen placement
colors (`lookup`) must change the image. Both active arms require positive
site counts, complete geometry, one update and no fallback. These controls
check addressing and disabled parity. Transport and timing remain untested.

## Surface Duo 2 research package

Use the [resumed Windows build](../PLAY.md#reproduce-the-resumed-gallery)
to prepare the shared archive. Set `$serial` to the authorized Surface Duo 2.
Use the same package setting in each shell, including during verification.
The research ID is `org.kaiju.afterlight.research`. This leaves the existing
`org.kaiju.afterlight` app and its data alone. Check the package identity
before replacing any earlier research install.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE = "1"
$env:Path = "C:\Program Files\Android\Android Studio\jbr\bin;" + $env:Path
$a = 'tools/gi-production/android'
$ndk = "$env:LOCALAPPDATA\Android\Sdk\ndk\27.0.12077973"
python -B "$a/build.py" session --temporal16 --uniform-maps --verify-pixels --reuse-archive --ndk $ndk --project .cache/afterlight-test --output-dir .cache/afterlight-apk
$apk = (Get-ChildItem .cache/afterlight-apk/*.apk).FullName
$phone = @('--apk',$apk,'--serial',$serial,'--model','Surface Duo 2','--receiver','temporal16','--size','720p')
python -B "$a/session.py" install @phone
python -B "$a/receiver_pixels.py" --serial $serial --apk $apk --receiver temporal16 --paired
python -B "$a/tour_pixels.py" --serial $serial --apk $apk --output .cache/afterlight-tour.json
python -B "$a/session.py" short @phone --output .cache/afterlight-short --modes off lookup shared --routes tour idle
python -B "$a/passes.py" .cache/afterlight-short --output .cache/afterlight-short/passes.json
python -B "$a/session.py" long @phone --output .cache/afterlight-long
```

Inspect each command's exit and evidence before proceeding. Use a fresh
output path after an interrupted trial. Diagnostic readback is separate
from timing. The R4 control predates the moving pixel action.

### Mobile pressure replay

Prepare a fresh Gallery and its matching SDK, including the current gameplay
files. For the isolated triangle experiment use `python -B tools/gi-production/triangles.py .cache/tri`
and set `$project = '.cache/tri/gallery'`. The optional `--face-only` argument
tests removal of the unused spatial fallback on the private mask variant.
Neither private layout is compatible with a stock SDK. For the ordinary
temporal16 test set `$project` to the current ordinary Gallery project.

The pressure APK uses a separate build tag. It refuses play, pixel and timing
requests. Use the side-by-side environment above throughout. Preserve the
ordinary research APK path in `$apk` and its arguments in `$phone`.

```powershell
python -B "$a/build.py" session --temporal16 --uniform-maps --peak --reuse-archive --ndk $ndk --project $project --output-dir .cache/afterlight-peak-apk
$peak = (Get-ChildItem .cache/afterlight-peak-apk/*.apk).FullName
python -B "$a/session.py" install --apk $peak --serial $serial --model 'Surface Duo 2' --receiver temporal16 --size 720p
python -B "$a/peak.py" --serial $serial --apk $peak --output .cache/afterlight-peak
python -B "$a/peak.py" --replay .cache/afterlight-peak
python -B "$a/session.py" install @phone
```

Check the exit of each step. Retain partial outputs on interruption and rerun
in a new directory. The [peak ledger](../../../docs/research/gi/p1/peak.md)
explains the allocation estimate and its exclusions. Restore the regular
research build even if the pressure check fails.

## Reuse one Afterlight APK

Use the current project with its matching SDK and shader archive. Install
one session build on the authorized, unlocked phone. Set `$apk` to the
unique path printed by the build and `$serial` and `$model` to the exact
test device values. Keep the original engine control as a separate APK.

```powershell
Copy-Item tools/gi-production/gameplay/*.go .cache/gi-live/src/gameplay/
python -B tools/gi-production/android/build.py session --project .cache/gi-live --output-dir .cache/gi-session-apks
$runner = 'tools/gi-production/android/session.py'
$phone = @('--serial', $serial, '--model', $model, '--apk', $apk)
python -B $runner install @phone
python -B $runner play @phone --receiver adaptive --mode shared --route idle --size 720p
python -B $runner short @phone --receiver adaptive --size 720p --output .cache/duo720
python -B tools/gi-production/android/passes.py .cache/duo720 --output .cache/duo720/passes.json
python -B $runner long @phone --receiver adaptive --size native --output .cache/duo-native-long
```

Only `install` can replace the test package. It checks the installed base
APK's SHA-256, skips an identical build and attempts one ordinary installation
otherwise. Stop for owner review if Android displays Play Protect. After
review, the same command can verify an installation that completed in the
meantime. Other commands verify the hash and launch a fresh Afterlight process
for each arm. The activity keeps the screen awake only while resumed. No
command changes display settings or grants a device permission.

The launcher icon starts an interactive shared tour with the spatial
receiver, six subdivisions and the native window. The runner passes two
string extras, `afterlight` and `size`. The first is a colon-delimited
action, mode, route, receiver, subdivision count and 16-digit hex run ID.
The app reads and validates a process-bound request in private storage
before loading Stage content. A reused intent cannot change an active
run. Activity recreation, a paused trial or an invalid request invalidates
that attempt. Use the runner to start another fresh process.

- Select `spatial` or `lattice` with `--subdivisions 6` or `13`. The
  adaptive receiver takes the default 6 and computes its own refinement.
  The current gallery has 7,728 and 28,980 uniform sites respectively,
  6,228 adaptive sites and zero when disabled.
- The default `native` profile uses the normal window. The Surface Duo 2
  comparison requires 1892 × 1344. The separate `720p` profile requests
  a centered 1280 × 720 application window. Check both the actual window
  and scene raster. Reject a mismatched extent, even if the device ignores
  the request. Never combine different extents in one comparison.
- `play` and `short` support off, lookup, shared, live, indirect and
  shared-indirect on tour, idle, lamp and vault. Use `--mode` and `--route`
  for interactive play. Use `--modes off shared` and `--routes tour`
  for a narrower comparison. The default short run uses off, lookup,
  shared and live on tour and idle, with three mirrored trials per route.
  Each launch warms 32 ticks and reports 120 timed frames. Only short
  trials support `--resume`, with identical APK and options.
- `passes.py` checks launch IDs, GI state, extents, frame sequences, the
  CSV and GPU totals against each raw log and pass sidecar. It reports
  each pass's total invocation count and mean milliseconds per frame,
  the GPU time outside opaque and the difference between total and summed
  pass times. Shadow page and cache counters are totals. These aggregate
  records cannot recover per-pass percentiles. Use `--partial` to inspect
  complete mirrored trials while a run is in progress.
- `long` runs off and shared on the same deterministic tour. It uses the
  warm lap, 30 minutes per arm, log stream checks and telemetry described
  below. The APK stays installed. Use `play` to return to the game.

Run `python -B tools/gi-production/android/test_session.py` for host-only
checks of request validation, log parsing, resolution and installation guards.

## Filtered lookup diagnostic

Use this only with the matching diagnostic shaders, game archive and SDK.
The application ID and ordinary launcher controls stay the same. The
version name starts with `session-filtered-`. An additional Go linker
marker enables the diagnostic and the app echoes its run ID in the log.
An ordinary session APK cannot run this receiver.

```powershell
python -B tools/gi-production/android/build.py session --filtered --project $project --engine .cache/gi-filtered-engine --reuse-archive --output-dir .cache/gi-filtered-apks
# Set $apk to the new filtered build and refresh $phone with its exact path.
$phone = @('--serial', $serial, '--model', $model, '--apk', $apk)
python -B $runner install @phone
python -B $runner short @phone --receiver filtered --modes off live lookup shared --size 720p --output .cache/duo-filtered
python -B tools/gi-production/android/passes.py .cache/duo-filtered
```

Only with `--receiver filtered`, off draws normally, live remaps geometry
without lighting, lookup samples the texture and shared supplies a zero
texture for the first-frame blackout control. The game overrides the
default subdivision selector with one interval and uses 32 directions.
Each active arm must report 276 faces, 828 sites and one update. This is
a receiver cost diagnostic. Exclude it from GI quality and sustained claims.

For a separate display check on the authorized Duo 2, run
`python -B tools/gi-production/android/receiver_pixels.py --serial $serial --apk $apk`
after short trials with the filtered session APK still installed. The script
launches each idle control and checks the foreground app before and after
capture. It compares the centered 1280 × 720 region with FFmpeg and retains
only hashes and aggregate differences. Remapping and the black atlas should
match off. The filled texture should change the displayed image. This check
leaves the final test running. Stop Afterlight after capture.

For repeated checks, include the current `gameplay/pixels_android.go` and
`gameplay/session_android.go` in the diagnostic project. Add `--verify-pixels`
to the filtered session build and run the installed APK with
`python -B tools/gi-production/android/receiver_pixels.py --paired --serial $serial --apk $apk`.
This workflow enables synchronous readback in 720p diagnostic idle play.
Timed runs skip it.

Each launch hashes the renderer's composite RGB at ticks 60, 90 and 120 and
then hashes three successive RGB crops from the displayed window. The script
checks each source separately because Android may transform the display.
It rejects changes during a launch or across repeated off launches, a
remap or zero atlas that differs from off, or a filled atlas that matches
off. A stable renderer with varying display hashes calls for inspection of
presentation and capture. Varying renderer hashes require investigation
before drawing conclusions about display parity.

## Published surface illumination

Start with a working [dedicated shader build](../filtered.py) and its
matching archive. [publish.py](../publish.py) copies that cook into a fresh
project and replaces the static texture with runtime publication. Keep the
generated gameplay sources and SDK together.

```powershell
python -B tools/gi-production/publish.py .cache/gi-published-game
python -B tools/gi-production/android/build.py session --published --verify-pixels --project .cache/gi-published-game --reuse-archive --output-dir .cache/gi-published-apks
# Set $apk to the printed APK path.
$runner = 'tools/gi-production/android/session.py'
$phone = @('--serial', $serial, '--model', $model, '--apk', $apk)
python -B $runner install @phone
python -B tools/gi-production/android/receiver_pixels.py --receiver published --paired --serial $serial --apk $apk
python -B $runner short @phone --receiver published --size 720p --output .cache/duo-published
python -B tools/gi-production/android/passes.py .cache/duo-published
```

The APK version starts with `session-published-`. The game reports that exact
version and the launch token for comparison with the manifest. Use the runner
to launch this build. The updated session supports `published` play, short
and sustained off/shared tour requests. Rebuild the session to enable the
long route. The first diagnostic APKs accepted play and short only.
Off uses the ordinary shader. Lookup freezes the first lit field update. Shared
publishes changes as the lamp moves. Both active modes use 168 directions
and 6,228 sites on 276 original faces. Require one lamp and a positive
donor count in the tick 60 launch check and in every paired renderer sample.
Check idle lookup and shared against
each other, then check that both differ from off. Run the paired image
check separately from timings. The installed APK hash, game archive hash,
configuration and per-launch log identities guard against mixing trials.

The physical Surface Duo 2 is the mobile qualification device. For a
sustained comparison use the same verified package, display configuration
and launch identity for the pair. Each arm warms up before collecting at
least 30 minutes of motion. No still-image capture runs in this mode.

```powershell
python -B $runner long @phone --receiver published --size 720p --output .cache/duo-published-long
```

The frozen filtered diagnostic remains excluded. Sustained timing alone
cannot establish quality, repeatability or the scope of material support.

## Recover a missing shared launch

The session runner now starts the tagged log stream before launch. It accepts
only the launched process and the expected session identity. For a failed
shared launch after an entire completed off run, keep the source folder
unchanged and use a new destination with the identical APK, phone, rendering
settings and package environment.

```powershell
python -B $runner long @phone --receiver temporal16 --size 720p --completed-off .cache/previous --output .cache/repeated
python -B tools/gi-production/analyze_sustained.py .cache/repeated
python -B tools/gi-production/cadence.py .cache/repeated
```

The recovery rejects completed pairs, differing manifests, unexpected
startup identifiers, incomplete batches, checksum or byte mismatches, and
changed summaries. It copies the complete off stream and its telemetry.
No part of a rejected shared arm is reused. Document the gap between
processes. The cadence diagnostic shows paired raw differences, identical
poses on separate laps of one arm and within-run uncertainty. These
statistics never change the raw score. It requires a continuous GPU sequence.

## Moving temporal16 pixel check

Use a Gallery session built with `--temporal16 --verify-pixels` and the current
[`pixels_android.go`](../gameplay/pixels_android.go) and
[`session_android.go`](../gameplay/session_android.go) in the game project.
Keep the archive, shader options and APK identical to the trials under review.
For example, add `--uniform-maps` to the session build if the tested archive
uses that option. Use the matching `AFTERLIGHT_SIDE_BY_SIDE` setting.
After installing the reviewed build as above, leave the unlocked Surface Duo 2
untouched in landscape and run this check separately from measurements.

```powershell
$tour = 'tools/gi-production/android/tour_pixels.py'
$evidence = '.cache/duo-tour-pixels.json'
python -B $tour --serial $serial --apk $apk --output $evidence
python -B $tour --replay $evidence
python -B -m unittest discover -s tools/gi-production/android
```

Only `--output` contacts the phone. It verifies the installed APK and launches
off, shared, shared and off in separate processes. The final off tour keeps
running. Use a new output filename for each attempt. The JSON retains the
filtered session markers even on failure. Replay and the tests run offline.
Tests use archived desktop PNG digests, Gallery lamp states and phone GI
records as fixtures. They exercise the checker without claiming a mobile run.

The tour emits its launch and build identity on update 8, ahead of the
first sample. Replay requires the matching identity for every process.
An empty startup log or missing header invalidates that launch.

The dedicated `pixels` action advances the tour one tick per update and
requires a 1280 × 720 window and raster. It reads the preceding RGB composite
on ticks 010–372, aligned with desktop capture. The runner streams the process
log while the game runs and checks ordered ticks, launch tokens, build,
per-launch SHA-256, camera and lamp paths, projection stability, light
counts and solver revisions. A missing startup marker, dropped readback,
pause, fallback or incomplete stream invalidates the capture.

Require 360 distinct views and RGB hashes per launch, identical repeated
arms and exact returns at 370–372 to the poses and images at 010–012. Shared
must equal off on every tick 325–360 and differ on all 327 lit samples.
Every lit sample must also increase the sum of the 8-bit RGB codes over
off. The report includes the smallest increase and its tick, plus SHA-256
of each arm's ordered binary frame digests. The sum measures net brightness
in code values. Linear energy, local correctness, display composition,
frame pacing and cross-platform parity need separate evidence.
Keep using `receiver_pixels.py --receiver temporal16 --paired` separately
for the stationary renderer and display controls. Existing diagnostic
archives and ordinary play, short and long launches need no tour markers.

## Separate builds and original control

```powershell
python tools/gi-production/android/build.py original
python tools/gi-production/android/build.py live
python tools/gi-production/android/build.py original --reuse-archive --measure
python tools/gi-production/android/build.py off --reuse-archive --measure
python tools/gi-production/android/build.py lookup --reuse-archive --measure
python tools/gi-production/android/build.py live --reuse-archive --measure
python tools/gi-production/android/build.py shared --reuse-archive --measure
python tools/gi-production/android/build.py shared --reuse-archive
```

The first two commands regenerate the game's release bindings, desktop
executable and `build/game.dat`. Afterlight uses the same components on
both platforms. Omit `--reuse-archive` whenever the SDK, shaders, project
content or component schema changes. Existing generated release outputs
are replaced. The Android build links Go's ARM64 shared library against the
stock Kaiju bridge and NDK glue, then packages the archive into the APK.
The small project activity provides native window dimensions and fullscreen
presentation. It omits the editor template's AndroidX document picker.

The script signs and verifies each APK and prints SHA-256 hashes for the
archive and APK. The local debug key under `.cache/gi-android` is only
for these test builds. Keep the key private. All modes share application ID
`org.kaiju.afterlight`. With an authorized test device, install the desired
build and launch it from the foreground.

```powershell
$adb = "$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
& $adb install -r .cache/gi-android/live-tour.apk
& $adb shell am start -W -n org.kaiju.afterlight/.MainActivity
```

`--route` selects `tour`, `idle`, `lamp` or `vault`. The additional
`indirect` mode isolates the transported contribution. With `--measure`,
the APK name ends in `-log.apk`. Launch a fresh process for each timing
arm. Capture `KaijuEngineLog` from logcat and check the `AFTERLIGHT` rows,
frame IDs, fallback and drop counts. Discard interrupted or background
runs. The [benchmark protocol](../../../docs/research/gi/BENCHMARKS.md)
governs comparisons and sustained qualification.

For the mirrored short comparison, build all ten `--measure` APKs (original,
off, lookup, shared and live with both `--route tour` and `--route idle`)
and the playable shared tour. Supply the authorized test device's serial
and exact model to the runner. It replaces only the Afterlight package on
that device, records the matching process log, and restores the playable
shared build after completing both routes.

```powershell
python -B tools/gi-production/android/trials.py .cache/gi-duo01 --serial $duo --model 'Surface Duo 2'
```

Use `--resume` with unchanged APKs and the same device after an interruption.
Discarded attempts can indicate a portrait surface at startup or lost
foreground rendering. Verify that accepted frames have consecutive host
ticks and GPU sequences and identical extents.

## Sustained mobile comparison

Use an authorized, unlocked test phone. Keep the same display and orientation
throughout both runs. Copy the current `gameplay` sources to the live
project before building. Build one archive for both APKs. Run only one
timing job on the phone.

```powershell
Copy-Item tools/gi-production/gameplay/*.go .cache/gi-live/src/gameplay/
python -B tools/gi-production/android/build.py off --sustain
python -B tools/gi-production/android/build.py shared --sustain --reuse-archive
python -B tools/gi-production/android/long.py .cache/gi-long --serial $serial --model $model
python -B tools/gi-production/analyze_sustained.py .cache/gi-long
```

Set `$serial` and `$model` to the exact test device values. Each run requires a
new output directory. The runner checks the model and lock state and installs
only the Afterlight APKs, one at a time, using the same test app ID. It leaves
the shared measurement build installed. Launching this APK again starts a new
30-minute run. To return to interactive play, install the regular shared APK
on the same selected device.

Each build follows the deterministic tour, ignores manual controls and warms
up for 360 simulation ticks. Recording continues for at least 30 minutes and
finishes at a full lap boundary. The game sends 45 little-endian 40-byte rows
per logcat batch and one final boundary row. CRC32, row offsets, frame IDs,
elapsed times, GPU sequence and the final record count guard against missing,
corrupted or reordered samples. Interrupted streams leave a partial file.
Keep failed runs and repeat in a fresh directory.

The runner checks foreground, process identity and lock state about every ten
seconds. Shorter interruptions can escape detection. It samples battery
temperature, Android thermal status, app PSS and RSS and system available
memory roughly once a minute where reported. These readings describe the
device and process. They cannot establish GPU board power, GPU temperature or
GI-only memory. Collection and logging costs are present in both arms.

`manifest.json` records package and shared archive hashes. Each arm gets a
raw log, ordered binary samples, a telemetry CSV and a summary. The combined
`summary.json` uses the desktop analyzer. Its host intervals pair by simulation
pose. Repeated or skipped GPU results are counted separately. This captures
update throughput. Display pacing and input-to-display latency need separate
evidence.
