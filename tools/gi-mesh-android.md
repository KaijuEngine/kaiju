# Experiments 21–26 on Android

The headless benchmark runs the real Nocturne gallery through the CPU mesh solver. It requires the repository Go toolchain and an Android device with a 64-bit ARM userspace, USB debugging enabled, and an authorized connection to Android platform tools. A build alone does not establish mobile performance.

Run from the checkout in PowerShell. Use `-Adb C:\path\to\adb.exe` when adb is outside PATH, or `-Serial DEVICE` to select one of several devices. The script puts the binary and GLB in a new directory under `/data/local/tmp`, runs them and removes those two files and the directory. The build-only command prints the local executable path.

```powershell
.\tools\gi-mesh-android.ps1 -BuildOnly
adb devices -l
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 240 -Warm 32 -Repeat 3 | Set-Content -Encoding ascii device.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 240 -Warm 32 -Repeat 3 -Persistent | Set-Content -Encoding ascii device-persistent.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 120 -Warm 32 -Repeat 3 -Energy | Set-Content -Encoding ascii device-energy.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 120 -Warm 32 -Repeat 3 -Differential | Set-Content -Encoding ascii device-differential.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 120 -Warm 32 -Repeat 3 -Selective | Set-Content -Encoding ascii device-selective.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 120 -Warm 32 -Repeat 3 -Indexed | Set-Content -Encoding ascii device-indexed.csv
.\tools\gi-mesh-android.ps1 -Workers 4 -Frames 240 -Warm 32 -Repeat 3 -PureGo | Set-Content -Encoding ascii device-purego.csv
```

To run the same workload on the host, from `src` use

```powershell
go run ./integration_testing/gilab/meshgi/cmd/gimeshbench -scene ../docs/examples/velvet/Content/models/Nocturne.glb -workers 4 -frames 240 -warm 32 -repeat 3
go run ./integration_testing/gilab/meshgi/cmd/gimeshbench -scene ../docs/examples/velvet/Content/models/Nocturne.glb -workers 4 -frames 240 -warm 32 -repeat 3 -persistent
```

- Both commands default to Experiment 21. Choose one of `-Persistent` (22), `-Energy` (23), `-Differential` (24), `-Selective` (25) or `-Indexed` (26). Use lowercase flags in Go. `-Flat` is an Experiment 21 control.
- For [Experiment 26](../docs/engine/gi_indexed_experiment.md) run `.\tools\gi-mesh-tests-android.ps1 -Indexed`, then repeat with `-Suite ablation` and `-Suite profile`. Pass the previous Android E25 matched.csv to `-Baseline` on the first run to check archived controls. Results default to `$env:TEMP/kaiju-gi-26/android`. Use `python -B src/integration_testing/gilab/meshgi/audit26.py "$env:TEMP/kaiju-gi-26/android/audit.txt"` and repeat with `--profile` and profile.txt for paired refits. These include motion of the Sentry mesh, a small panel and a room-spanning reflector. The ordinary driver holds geometry fixed.
- For [Experiment 25](../docs/engine/gi_selective_experiment.md) run `.\tools\gi-mesh-tests-android.ps1 -Selective`, then repeat with `-Suite ablation` and finally `-Suite profile`. Results default to `$env:TEMP/kaiju-gi-25/android`. Use `-Baseline` on the first run for validation against the Android E24 matched.csv. Use `python -B src/integration_testing/gilab/meshgi/audit25.py "$env:TEMP/kaiju-gi-25/android/audit.txt"` to summarize power, bounce and reflective panel tests.
- The selective driver counts retained and invalidated links during single-instance updates, pruned source columns across both hops, visited links and selected histories. A stationary camera orbit with a fixed scene and lamp triggers no link repair. Use the profile suite to measure moving geometry.
- For [Experiment 24](../docs/engine/gi_differential_experiment.md) run `.\tools\gi-mesh-tests-android.ps1 -Differential` and then repeat with `-Suite ablation` in the same output directory. The second run checks the signed correction against a control with the same direct and hemisphere samples. Results default to `$env:TEMP/kaiju-gi-24/android`. Use `-Baseline` on the first run to check archived E23 matched rows.
- For the [Experiment 23 comparison](../docs/engine/gi_energy_experiment.md), use 120 frames for every solver. Run `.\tools\gi-mesh-tests-android.ps1 -Energy` to include the frozen solver, matched motion, geometry sweeps, reference quality and moving objects.
- Each repetition starts three fresh caches. After the specified untimed stationary updates, the camera and light stay still, the camera completes one orbit, or the light moves left and right once. Keep the same frames per phase when comparing builds. Increase repetitions to check for drift as the phone warms up.
- `-Pages`, `-Rays`, `-Spacing`, `-Width`, `-Height` and `-Flat` override cache size, sample budget, spacing, discovery resolution and hierarchical transport. `-Workers` sets GOMAXPROCS. `-PureGo` selects the repository's purego build tag.
- The CSV reports GLB load plus BVH construction once per process, initialization per phase, nearest-rank update percentiles and mean discovery, tracing and lighting times in milliseconds. Fresh, replayed and direct work, evictions and drops are totals over the timed updates. Peak resident and active sample counts can occur on different updates.
- `warmup_light_discovery` counts source discovery rays during warm-up. `light_discovery` and `camera_discovery` count source and camera discovery rays during measured updates. These are separate from hemisphere and direct lighting samples.
- Geometry bytes count tracked input and acceleration arrays, sharing repeated meshes. Lighting bytes count the allocated solver and its bounded arrays. Neither column measures process RSS, temporary build allocations or GPU memory. The benchmark excludes rendering, uploads, frame pacing and other game work.
- Record the device model, OS, thermal and power conditions alongside each run. This driver does not measure energy or thermal state.
