# Interval memory diagnostic

Use a separate Gallery test project with the current SDK, gameplay files
and the same cooked archive as the matched control. Preserve that control.
The `gipeak` build calls `runtime.ReadMemStats` on every preparation. Its
times are invalid for scoring. It never needs image readback.

Run these commands from `tools/gi-production`. Each collection needs a
fresh output directory and process. Use `tour`, then `door` for ordinary
edits. The optional `pressure` route also moves the partition on successive
ticks, disables GI for 20 frames, then reenables it. Collect one route at a
time. A run is incomplete until the shutdown records replay successfully.

## Windows

Build a separate game.exe with `surfacegi,gipeak` and the normal release
flags. Use 23, 25 or 27 and supply `--faces 916` for the textured project.
Omit `--prepared` for runtime construction. Supply the control's matching
geometry file to price loading and subsequent edits. The runner hashes
the executable, archive and optional geometry. It selects the ordinary
1280×720 desktop path with stationary reuse, point shadows and no mirror.

```powershell
python -B interval_peak_run.py --project $project --selector 23 --route door --prepared $geometry --output $out
python -B interval_peak_run.py --replay $out
```

## Surface Duo 2

Use only the reviewed research package. Recheck device state, identity,
installed hash and review status before any install or launch. Stop for
owner review on a prompt. The runner never installs an APK. Follow the
existing session installation procedure using `--receiver intervalpeak`
and the exact model. This build excludes pixel capture and accepts only
dedicated CPU transfer 24 peak requests at 720p. The first tour writes
the unlit geometry under its private build identity. Repeat the tour for
the loaded case. A door move must trigger the runtime builder.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE='1'
python -B android/build.py session --project $project --reuse-archive --visible --visible-requests 24 --peak --material-texels --opaque-depth --stationary reuse --point-shadows --output-dir $build
python -B interval_peak_run.py --serial $serial --apk $apk --selector 24 --route tour --output $out
python -B interval_peak_run.py --replay $out
```

## Accounting

* All sizes are bytes. Every GPU allocation gets a distinct serial, its
  Vulkan memory requirement and a generation keyed by first prepare.
  Generation zero covers shared shadow cubes and material texel buffers.
  Address, replacement mesh, transfer, atlas, upload and staging blocks
  remain live until the actual Vulkan free, including retired generations.
  `peak_retiring` is a subset of `peak_gpu`. Mapped buffers count once.
* `peak_core` is the largest simultaneous subset observed. It sums live
  GPU bytes and retained operator capacity including guards, taps and
  CPU field. The new operator is charged before the old one releases.
  For device packing it also includes overlapping host offsets and the
  full reserved word capacity at handoff. Per-generation records give
  used terms, allocated bytes and loaded versus generated status.
* `gross_estimate` is the maximum over preparations of peak live GPU
  bytes during the preparation plus the larger of the resulting CPU
  ledger and preceding CPU ledger plus new inputs plus process-wide Go
  allocation traffic. It charges freed temporaries, unrelated workers
  and observer overhead. Do not add it to the core or treat it as RSS.
  Shared shading requirements are charged in full. Driver-private
  allocations, allocator slack, stack peaks and allocations outside
  preparation still require separate evidence. A low core alone cannot
  qualify a memory target.
* Raw filtered ledger replay is also available through `interval_peak.py`
  with `--selector` and optional desktop `--no-mirror`. Only the runner's
  directory replay checks route, session, render size and completion.
  Existing temporal16 `GI_PEAK` records still use `android/peak.py`.
