# Experiment 22 — Persistent hierarchical light transport

**Keep Visibility frozen as v1.** Protecting the surfaces that supply light
fixed the disappearing wall in Experiment 21. It also cut CPU time and
lighting storage. The new estimator still loses too much energy on real
geometry and trails v1 during motion. Use it as a research option.

## Architecture

[Persistent storage](../../src/integration_testing/gilab/meshgi/persistent.go)
reserves one third of the surface slots for an emitter-centered graph.
Up to 4,096 sphere rays seed it at startup. Subsequent hemisphere hits
expand the graph. The second pool refines visible surfaces and can recycle
individual cells. A departing child transfers part of its per-bounce
history into its parent. A returning child can inherit that history.
Camera motion alone cannot evict the parent layer. Source relocations
over six world units, point-light crossings of an intervening surface and
batched geometry revisions rebuild the graph.

[Transport](../../src/integration_testing/gilab/meshgi/flow.go) uses 16 cached
endpoints per receiver, five diffuse bounce estimates, a spatial average
of compatible children's direct light, two resolution levels and a
[regional estimate](../../src/integration_testing/gilab/meshgi/project.go) of
changing area-light flux. A screen can mask stored links. The screen test
uses the donor representative position. Unrepresented donors contribute
zero. The base is bounded and does not guarantee coverage of every surface.

[Single-object repair](../../src/integration_testing/gilab/meshgi/refit.go)
retires samples on a moved instance. It invalidates links to retired donors
and rays intersecting the new bounds. An infinite-ray test conservatively
includes some occluders beyond the old hit. This still scans the bounded
cache. [TinyBVH refitting](../../src/tinybvh/update_instance.go) builds
a reverse index on the first move and then updates the leaf, its ancestors
and the corresponding wide lanes. The first move pays setup costs.

Filtering uses neighbors on compatible planes, independently of bounce
feedback. Zoomed-out camera samples wider than a base element skip the
extra blur. The 1.6 m control retained 94.52% before this change and
96.69% after. Its absolute brightness moved from 99.03% to 101.26% of
the path reference. This control is included in the results archive.

## Acceptance criteria

Desktop used Windows amd64, Ryzen 9 5950X and RTX 4070. The connected
Samsung SM-F936U1 ran Android 16, ARM64. Go 1.27.5 on both. The phone
used four Go workers. Desktop uses host defaults except for the four-worker
gallery driver. Times are milliseconds. The same thresholds apply on both
platforms. The qualitative requirement of approximately constant dynamic cost
was operationalized as at most 20% growth from one to 1,024 rooms, including
refit. Timing criteria use means. Check the tails separately.

| Requirement | Desktop E22 | Android E22 |
|---|---:|---:|
| Retain ≥95% with 64 rooms at .20 m | Pass 99.93% | Pass 99.93% |
| Retain ≥95% at 1.60 m | Pass 96.69% | Pass 96.69% |
| Retain ≥95% at 1.60 m, triple capacity | Pass 96.89% | Pass 96.89% |
| Lighting ≤16 decimal MB, including large controls | Pass 15.00 | Pass 15.00 |
| Moving lamp ≤2 ms, slowest geometry sweep mean | Pass .644 | Fail 2.442 |
| Moving lamp ≤2 ms, fixed 64-room view | Pass 1.062 | Fail 4.101 |
| Moving lamp ≤2 ms, coarse 64-room view | Pass .359 | Pass 1.206 |
| Moving lamp ≤2 ms, matched trajectories | Pass 1.407 | Fail 3.256 |
| Gallery relight ≤2 ms, four workers | Pass 1.811 | Fail 5.237 |
| Motion MAE within 10% of v1 | Fail +77.52% | Fail +77.52% |
| Sealed room remains black with positive control | Pass | Pass |
| Reach all eight settling targets | Fail 1/8 | Fail 1/8 |
| Moving lamp and panel, ≤20% growth | Pass +7.31% | Fail +22.31% |

The standard gallery pool retains 8.53 MB and the standard room pool
6.37 MB. These are array capacities plus solver structs. Geometry, GPU
resources, runtime overhead, build temporaries and allocations outside
the solver are separate. The 1,004,890-triangle room alone requires about
134 MB of geometry and acceleration data.

## Matched comparison

Two rooms and Flashlight, seven trajectories each, 192 warm-ups, 448
moving updates, eight 96-update stops and 4,096-path references.
All 1,216 measured updates per solver matched fresh and replayed
hemisphere counts within each platform. The desktop controls reproduced
the 2,432 archived v1 and E21 rows for work and error. Small differences
between platforms affect post-stop budgets. Each uses its local v1 schedule.

| Moving | MAE | Change error | Desktop mean / p95 | Android mean / p95 |
|---|---:|---:|---:|---:|
| Frozen Visibility | .003577 | .001645 | .877 / 1.349 | 1.751 / 2.468 |
| E21 sparse | .005706 | .001993 | 2.774 / 4.030 | 5.901 / 7.366 |
| E22 persistent | .006349 | .001976 | 1.407 / 2.161 | 3.256 / 4.342 |

Motion used 734,012 fresh and 5,290,564 replayed samples per solver.
Direct evaluations differed, averaging 3,499 / 4,209 / 4,390 per update.
Source and view discovery are reported separately. Sphere discovery
occurred during warm-up in these trajectories. Equal counts do not mean
equal total work or sample positions.

| Stopped, desktop | MAE over 16 | MAE over 96 | Final MAE | Settled |
|---|---:|---:|---:|---:|
| Frozen Visibility | .003440 | .002882 | .002582 | 8/8 |
| E21 | .006411 | .004779 | .003706 | 0/8 |
| E22 | .005209 | .004031 | .003410 | 1/8 |

E22 reached the existing three-consecutive-update threshold on Two rooms
crossing at update 91 on both devices. The reference solver uses analytic
surfaces. It has no equivalent arbitrary-mesh, streaming or gallery pass.
See [Experiment 21](gi_mesh_experiment.md) for the separate traversal control.

## Scaling and physical checks

Only the camera framing changes in the 64-room experiment. The light stays
in the first room. Ratios compare the mean luminance at 60 fixed wall
locations over a 64-update trajectory to that solver's one-room run.
Independent 4,096-path walks at eight lamp positions check absolute energy.

| View | E21 retention | E22 retention | E22 vs walks |
|---|---:|---:|---:|
| Four rooms, .20 m | 53.9% | 99.14% | 104.05% |
| 16 rooms, .20 m | .52% | 99.45% | 104.37% |
| 64 rooms, .20 m | 0% | 99.93% | 104.91% |
| 64 rooms, 1.60 m | 0% | 96.69% | 101.26% |
| 64 rooms, 1.60 m and 1,536 pages | 78.17% | 96.89% | 101.53% |

All 60 fixed wall probes had coverage with E22. High mean retention still
allows local errors, with .01918 RGB MAE at fixed resolution. E21's
lower fixed-view time at 64 rooms coincided with zero wall illumination.

| CPU workload | Desktop E21 → E22 | Phone E21 → E22 |
|---|---:|---:|
| 1,000 triangles, moving lamp | 1.581 → .512 | 3.665 → 1.954 |
| 1,004,890 triangles | 1.865 → .584 | 4.535 → 2.227 |
| 1,024 instances, 1,024,000 triangles | 1.692 → .644 | 3.981 → 2.442 |
| 512-page camera cuts through 64 rooms | 4.385 → 1.734 | 13.951 → 5.318 |
| Moving gallery character | 5.396 → 4.006 | 25.498 → 19.817 |

Camera cuts missed zero visible discovery requests at 512 pages on both
E22 runs. Geometry stays resident. The locality test moves the same panel
and lamp for 64 steps in three trials with reversed ordering. Median total
cost at one and 1,024 rooms was 1.912 and 2.052 ms on desktop, 6.662 and
8.148 ms on Android. E21 used the original full refit in this control.
The desktop refit microbenchmark at 1,024 instances dropped from 534.4 µs
to .723 µs per move over 1,000 moves. The index occupies about 29 KB.
The phone timings varied between workloads and runs, including an E21
outlier at 10,240 triangles. The archive includes the full sweeps.

## Real gallery and mobile settings

The default uses 768 pages, .24 m spacing, 80 × 45 discovery and up to
four hemisphere evaluations per active sample. The smaller trial uses
256 pages, .36 m spacing, 48 × 27 discovery and two evaluations. Each
entry is the median of three 120-update means after 32 warm-ups. The
default E21 phone column uses the baseline collected before its commit.
A repeat after E22 measured 7.728 / 11.522 / 10.118 ms.

| Four CPU workers | Stationary | Orbit | Relight |
|---|---:|---:|---:|
| Phone E21 | 7.710 | 9.250 | 11.090 |
| Phone E22 | 2.197 | 8.614 | 5.237 |
| Phone E21 smaller | 1.871 | 3.502 | 3.090 |
| Phone E22 smaller | .733 | 3.116 | 1.930 |
| Desktop E21 | 2.752 | 3.985 | 4.670 |
| Desktop E22 | .868 | 3.386 | 1.811 |
| Desktop E21 pure Go | 5.602 | 10.969 | 10.585 |
| Desktop E22 pure Go | 1.256 | 9.720 | 5.033 |

These use native scheduling. The default E22 relight pass used 83,715
fresh samples per run compared with 410,798 for E21. This contributes
to the speedup. E22's smaller phone profile met 2 ms on average, with
2.214 ms p95 relight and 3.896 ms p95 orbit. No defaults were lowered.

After 64 stationary updates the default E22 gallery missed 42/474 hits,
with .004241 RGB MAE and 57.8% of reference indirect luminance. E21
missed 47 with .004250 MAE and 59.5% brightness. The smaller E22 setting
missed 55 with .005236 MAE and 49.7% brightness in a separate desktop
check. Moving-object end error increased from .005085 to .005761.
These estimates use 1,024-path references sharing geometry and direct
shading. Visibility alone does not establish energy conservation.

The Android measurements are CPU-only. The device reported thermal
status 0 at the sampled boundaries. These runs do not establish sustained
power draw, absence of throttling, phone Vulkan costs or 2020-device
performance.

## Vulkan

At 1280 × 720 on the RTX 4070, each experiment ran the same moving-camera
direct / combined / combined / direct sequence with 192 measured frames
per mode. Direct captures were byte-identical.

| Mean ms | E21 | E22 |
|---|---:|---:|
| Direct frame | .590 | .611 |
| Combined frame | 4.227 | 2.859 |
| Incremental frame cost | 3.638 | 2.248 |
| Additional GPU time | .311 | .584 |
| CPU solver | 3.599 | 2.339 |

Both cache levels share the 512 KiB upload. No packing drops or clipping
occurred. E22 indirect readback MAE was .601 of 255 over 11,627 hits,
with 40/34,881 channel errors above eight. GPU fallback costs more while
CPU time falls. Shadows and geometry are static in this renderer fixture.
Launch with `tools\gi-mesh.cmd -persistent` and use keys 1–3 to compare.

## Reproduce

Run from the checkout in PowerShell with Go 1.27 and Python 3.10+.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-22'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH = '1'
go test -count=1 -v -run '^TestPersistentComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
python -B meshgi/compare22.py "$out/matched.txt"
go test -count=1 -v -run '^TestMeshMobileProfile$' ./meshgi
Remove-Item Env:KAIJU_GI_MESH
Pop-Location
.\tools\gi-mesh-tests-android.ps1 -Adb "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe"
```

[Scale and locality commands](../../src/integration_testing/gilab/meshgi/scaling22.py)
are at the top of the parser. [Vulkan](../../src/integration_testing/gilab/meshgi/RENDERER.md)
and [headless CPU](../../tools/gi-mesh-android.md) have separate launchers.
The full Android script installs temporary test files under a unique
debug directory and removes them on completion.

**Next decision.** Retain the protected source layer and incremental
refit. Test a better representation of outgoing light around sharp
visibility and material boundaries before expanding the light model.
Require both absolute reference energy and motion error in addition to
relative retention.
