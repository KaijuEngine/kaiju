# Unity 6.7 Gallery on Surface Duo 2

This is a source-only Android diagnostic for [U4](../../../../../docs/research/gi/p1/unity-replay.md) and the optional [U5 linear control](../../../../../docs/research/gi/p1/unity-linear.md). The offline tests use synthetic runs. The [Duo 2 capture](../../../../../docs/research/gi/p1/unity-duo.md) records the verified APK and mobile results. The short timing window alone cannot establish sustained performance, GPU cost, memory or an engine ranking.

## Build in an isolated project

Use a licensed Unity 6000.7.1f1 editor with its bundled URP 17.7.0 blank template, Android support, OpenJDK, SDK with API 36 and the matching NDK. Use a short, fresh project path. The Gallery argument is the saved unjoined Kaiju triangle project used by U4. Run from the repository root. Use a new log path per invocation and wait for each process to exit. Do not run the editor during phone trials because editor shutdown can restart the ADB server.

```powershell
$d = "tools/gi-production/verify/comparison/unity"
$editor = "C:/Program Files/Unity/Hub/Editor/6000.7.1f1/Editor/Unity.exe"
python -B "$d/android_test.py" -v
python -B "$d/android.py" prepare $editor $project --gallery $gallery
& $editor -batchmode -nographics -quit -buildTarget Android -projectPath $project -executeMethod Afterlight.GalleryAndroidEditor.Create -logFile "$project/create.log" | Out-Host
& $editor -batchmode -nographics -quit -buildTarget Android -projectPath $project -executeMethod Afterlight.GalleryAndroidEditor.Build -logFile "$project/build.log" | Out-Host
```

Use an absolute path for `$project`. Check both exit codes and logs before continuing. Require the saved scene check with 23 meshes, four finishes and 360 tour inputs, then the Android verification line and `Android/Afterlight.apk`. The preparation script assigns Android to the template's PC quality level, excludes Mobile and preserves the PC renderer. It adds Android JNI and a narrow IL2CPP linker description for the diagnostic observer. The first editor invocation saves Vulkan, IL2CPP, ARM64, raw mesh access and static batching off. The second reopens the scene and checks the PC renderer, Forward+, HDR, unit render scale, single sampling, Medium Surface Cache GI, multiple bounces, secondary patch allocation and player defines.

Unity's installed Android ARM64 release flags include `SURFACE_CACHE_SUPPORTED` and `INCLUDE_UNIFIED_RAYTRACING_COMPUTE_BACKEND`. URP's `SurfaceCacheGISupport.cs` checks the active player defines. `SurfaceCacheGIRendererFeature.cs` tries inline ray tracing first on the hardware backend and then on the compute backend. Core's `RayTracingContext.GetCapabilities` also checks device support. The flags do not guarantee that the driver can compile and run the kernels. Reject absent support, fallback, shader or allocation errors, a missing pass, a wrong camera descriptor or a missing response. Preserve the failure and keep the original player and runner intact.

## Automated collection after installing the verified APK

Set `$d` to this directory, `$project` to the isolated Android project and
`$adb` and `$serial` to the authorized device settings. Use a new output
folder. Keep Unity Editor closed while measuring on Android.

```powershell
python -B "$d/phone.py" $project .cache/urp-duo --adb $adb --serial $serial
python -B "$d/android.py" replay .cache/urp-duo
```

Add `--linear` to include calibrated readback before timing. To check only
captures, pass `--captures-only` to collection and replay. The collector
does not install or remove any packages. It checks the APK and launch
identity, requires the app to reach the foreground, checks session markers
and pulls the session folder. It verifies the paired captures before
opening any timing process. Preserve rejected results separately. A Unity
player error can appear in `failure.json`. Review the device diagnostic
before sharing it.

## Run one fresh process per arm

Choose a new `$out` directory name. `plan` only writes local files. Add `--linear` for the optional U5 captures in the same APK. The ordinary plan has six captures followed by 24 timing launches.

```powershell
python -B "$d/android.py" plan $project $out
$plan = Get-Content -Raw "$out/plan.json" | ConvertFrom-Json
Get-FileHash -Algorithm SHA256 "$project/Android/Afterlight.apk"
```

Verify the APK against `apk_sha256`, the serial against the designated Surface Duo 2 and the application ID against `org.kaiju.afterlight.urp`. Keep the Kaiju installation intact. Record the installed APK hash before and after the series. Install the comparison APK only in its own package. The following example launches the first session. Use the plan's subsequent records in order. Preserve launch and device logs outside the pulled session folders.

```powershell
$s = $plan.sessions[0]
$component = "$($plan.package)/$($plan.activity)"
adb -s $serial shell am start -W -S -n $component --es gallery $s.intent
```

The extra is `action:route:mode:token` with 16 lowercase hexadecimal characters for the token. Capture uses tour, door and idle. Linear uses tour and door. Measurement uses tour and idle. Only `off` and `on` are accepted. The default activity is `com.unity3d.player.UnityPlayerActivity`. Require the exclusive frame-10 `started.txt` record with the verified launch PID, exact `AFTERLIGHT_ANDROID <token> start` message and matching build and backend. Require a single corresponding `complete` event in logcat, no failed marker or player error, and a foreground session without interruption. Check the process and thermal state externally. Wait for completion before pulling or starting the next session. If interrupted, keep the partial folder and retry with fresh tokens.

```powershell
adb -s $serial pull $s.remote "$out/$($s.name)"
python -B "$d/android.py" replay $out --name $s.name
```

The pull destination must be absent. Expected data is under the application's external files directory in `gallery/<token>`. Only a complete launch writes `done.json`. After all capture arms, run `python -B "$d/android.py" replay $out --captures-only` and inspect the motion, GI response, blackout and resealed door before timing. After all 24 timed launches run `python -B "$d/android.py" replay $out`. Offline replay cannot independently establish device identity, the installed package, launch order, thermal state or foreground continuity. Keep those records with the results.

## Interpretation

* The camera renders to a 1280 × 720 target with fixed 16∶9 projection. Both arms copy it to the physical display every frame. The native window dimensions are logged separately and scaling to its aspect may stretch the presentation. Use the camera pixels for image analysis. This copy is included in timing.
* Capture checks every graph from tick 10 onward. The observer requires the world update and screen lookup with a valid irradiance texture on the active arm, and the explicit black binding without those passes on the disabled arm. Recorded work alone does not prove completed transport. Replay checks the per-tick camera and lamp transforms, partition height, sampled positive response, repeated off poses and exact disabled-light controls.
* Capture saves sparse, bottom-up 720p RGBA8 frames on the U4 point light and display settings. U5 saves linear little-endian RGBA16F with range 100 m and intensity divided by π. Each capture also logs frame count and monotonic host ticks at end of frame. Replay reports the average of RGB components and excludes alpha. Compare only like formats. Inspect any retained light at blackout or resealing separately. Capture clocks include diagnostic work and must stay out of timings.
* Measurement keeps the U4 light and camera target and disables the graph observer and pixel readback. Each fresh launch records 120 Update intervals beginning at tick 34, then drains through tick 169. Three alternating mirrored blocks on each route give 720 matched intervals per route. The player requests the display refresh rate and records it. Android presentation and pacing can limit the measured rate. Polled Unity CPU and GPU reports can be delayed, repeated or zero. Replay scores host intervals only.
