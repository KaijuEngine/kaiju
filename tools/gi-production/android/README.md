# Afterlight on Android

Run from the Kaiju checkout on Windows. Use Python 3.11+, Go 1.27+, a JDK,
Android SDK platform `android-37.0`, build tools `36.0.0` and Android NDK
r27d. The script looks in `%LOCALAPPDATA%/Android/Sdk` and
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
Only 720p diagnostic idle play enables synchronous readback. Timed runs skip it.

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
