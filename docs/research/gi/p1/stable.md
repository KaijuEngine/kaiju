# Constant input comparison in Afterlight

**The 720p desktop timing screen passes. The Surface Duo 2 misses P95 and idle.** The label `stable` identifies a build hypothesis. Its disabled phone image repeats, but the active game still changes at a fixed camera pose.

## Matched motion and idle

Both arms use the [same verified emission, normal and ORM values](parity.md). The base map stays sampled. The live arm retains 276 triangles, 6,228 receiver sites, 10,026 donors and 168 directions. Its 720p motion sequence costs the following additional milliseconds over the disabled arm. There are 720 matched sample pairs per route and comparison, collected in three mirrored trials. P95 is taken over paired differences. Subtracting the two standalone P95 values gives a different statistic.

| Platform | Moving off mean | Moving live mean | Mean Δ | P95 Δ | Idle mean Δ |
|---|---:|---:|---:|---:|---:|
| [RTX 4070](stable-desktop.json) | 0.997 | 1.241 | 0.244 | 0.843 | 0.046 |
| [Duo 2](stable-duo.json) | 29.489 | 30.654 | 1.166 | 13.977 | 1.771 |

The phone's frozen lookup alone added 0.839 ms moving and 0.574 ms idle. In the [GPU totals](stable-passes.json), moving live added 0.995 ms to opaque and 0.155 ms to combine. At rest these rose to 1.149 and 0.625 ms. The common combine pass also varies between blocks. Pass averages cannot attribute a particular P95 spike. Raw blocks are available for [Windows](stable-desktop.zip) and [Android](stable-duo.zip). These short trials do not establish sustained frame pacing.

## Quality and memory

[Watch the desktop tour](stable-motion.mp4) with disabled lighting on the left and live on the right. The [independent check](stable-verification.md) found all 51,746 selected metal samples unchanged. Across the 36 dark frames, 293 pixel comparisons differed by one code. [Phone repetition](stable-pixels.json) failed with both live and frozen lighting. The [active probe](parity.md#active-sampler-replay) found variation in the base texture sample while illumination coordinates, illumination samples and source image bytes stayed constant. All tests with attachment readback are outside timing.

The [single-level sampler control](../../../../tools/gi-production/controlled.py) disabled anisotropy for images without a mip chain. The [same paired test](linear-pixels.json) still found 124 changed renderer pixels in the frozen arm at tick 120 with a peak difference of 179 codes. The displayed shared and frozen images differed. Retire this change as a solution. In particular, the standard uploader can generate mip chains even for constant inputs. This condition alone cannot rule out anisotropy on multi-level images.

[Eight fresh Windows processes](stable-working-set.json) gave a 17,970,176 byte mean increase in peak working set and 18,659,328 bytes in sampled peak private memory. [Raw polling data](stable-working-set.zip) includes process logs. At moving tick 60 on the phone, retained CPU storage reported 8,160,520 bytes, GPU including staging 1,715,360 bytes and a 147,456 byte upload. These counters overlap with other measurements and omit driver peaks. One tour log recorded 60 early solves, 60 changed publications and no redundant solve.

## Reproduce

Start with the [relaxed cook](relaxed.md#reproduction) and fresh output directories. In PowerShell from the repository root run the following.

```powershell
$d = "tools/gi-production"
python -B "$d/publish.py" .cache/gi-stable --stream --relaxed --overlap --inline
python -B "$d/receivers.py" .cache/gi-stable/build/game.exe .cache/gi-stable-desktop --published
./tools/gi-production/working_set.ps1 -Game .cache/gi-stable/build/game.exe -OutputDirectory .cache/gi-peak-stable
python -B "$d/android/build.py" session --published --verify-pixels --project .cache/gi-stable --reuse-archive --output-dir .cache/gi-stable-apks
$apk = (Get-ChildItem .cache/gi-stable-apks/*.apk).FullName
$phone = @("--serial", $serial, "--model", "Surface Duo 2", "--apk", $apk)
python -B "$d/android/session.py" install @phone
python -B "$d/android/receiver_pixels.py" --paired --receiver published --serial $serial --apk $apk
python -B "$d/android/session.py" short @phone --receiver published --size 720p --output .cache/gi-duo-stable --modes off lookup shared --routes tour idle
python -B "$d/android/passes.py" .cache/gi-duo-stable --output .cache/gi-duo-stable/passes.json
python -B "$d/controlled.py" .cache/gi-stable .cache/gi-linear --single-level
```

Set `$serial` to the authorized device per the [runbook](../../../../tools/gi-production/android/README.md). For the sampler control repeat the build, installation and pixel check with `gi-linear` in place of `gi-stable`. An independently regenerated cook needs its verified archive digest after `--inline`. The original measured game executable and archive hashes are in the working set summary, the measured APK hash in the phone result. The local package `.cache/Afterlight-Stable-Windows.zip` includes launchers for off, frozen lookup and live shared lighting. This diagnostic recognizes only the verified Gallery material set.
