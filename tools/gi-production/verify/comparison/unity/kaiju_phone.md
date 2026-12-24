# Android U5 Kaiju diagnostic

Use this only to compare the calibrated [desktop U5](README.md#inverse-square-diagnostic) and Android linear responses. Time spent reading back, validating and sending pixels invalidates all performance data. The ordinary APK and engine sources remain separate.

## Offline checks

The checkout must contain [unity-linear.zip](../../../../../docs/research/gi/p1/unity-linear.zip) and [resume-triangle-duo.zip](../../../../../docs/research/gi/p1/resume-triangle-duo.zip). Python needs NumPy. The tests send all 56 archived grids through a simulated transfer and exercise several corruptions and interruptions.

```powershell
$d = 'tools/gi-production/verify/comparison/unity'
python -B "$d/test_kaiju_phone.py" -v
python -B "$d/kaiju_phone.py" replay .cache/gi-u5-phone.zip
```

## Prepare and build

Use a fresh project name and output directory per attempt. The source is the original Windows calibration project at `.cache/gi-match-light`. Its game.dat SHA-256 must be `b1c99cf6633852e79bf42db6f453be834dadf626688a7d5d5eafc97186cd6d6d`. Preparation verifies the imported geometry, materials, Stage, inverse-square light and original code trees. It copies the authoring project, bindings, archive and private SDK. It then modifies only the diagnostic session, sampler selection and pixel reader in the copy. The existing [Android builder](../../../android/README.md) must reuse the archive.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE = '1'
.\kaijuengine.com.exe validate --project .cache/gi-match-light
python -B "$d/kaiju_phone.py" prepare .cache/gi-u5-phone
.\kaijuengine.com.exe validate --project .cache/gi-u5-phone
python -B tools/gi-production/android/build.py session --project .cache/gi-u5-phone --output-dir .cache/gi-u5-apks --reuse-archive --temporal16 --uniform-maps --verify-pixels
```

## Capture

Set `$serial` to the verified Surface Duo 2 serial. Use only the existing `org.kaiju.afterlight.research` package. Preserve its prior APK for restoration. The installer and collector both check the installed hash. The collector accepts only the expected calibration archive, exact process IDs, fresh launch tokens, the build ID and the 720p window and scene raster.

```powershell
$apk = (Get-ChildItem .cache/gi-u5-apks/*.apk).FullName
python -B tools/gi-production/android/session.py install --apk $apk --serial $serial --model 'Surface Duo 2' --receiver temporal16
python -B "$d/kaiju_phone.py" capture .cache/gi-u5-phone.zip --apk $apk --serial $serial
```

The four fresh processes run tour off, tour shared, door off and door shared. The shared tour uses rolling 16-order propagation. The shared door uses the independent 16-order solver. The original opaque readback checks for 1280 × 720 RGBA16F and identical presentation images across the read. The app checks every half for finiteness and nonnegative values and records full-frame RGB peak and hashes. Every eighth pixel starting at (4, 4) is retained in top-down order. Each zlib payload carries its tick, launch token and offsets. The terminal digest covers the exact frame lines including each grid hash.

The host stores the raw half grids under `linear-{tour,door}-{off,on}/NNN.rgba16` alongside `Gallery.json` and `host.json`. The latter retains the startup, view, frame and completion lines. After verifying their contents, the host discards the redundant compressed payload lines. A failed capture can leave a partial archive, which must remain excluded. Replay checks controls and reports per-grid errors against desktop Kaiju. The matched mobile comparison requires the separate Android Unity captures.
