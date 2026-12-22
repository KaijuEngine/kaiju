# Experiment 24 — Persistent differential light transport

**Keep the correction as a research option. Keep Visibility frozen as v1.**
E24 is the first mesh candidate within 10% of v1 motion error in the two
shared fixtures. It also improves the moving lamp in Nocturne. It misses
the speed and settling targets and cannot carry its learned links through
a moving triangle instance.

## How it works

Imagine a lamp sliding away from a white wall. The floor needs to lose the
light that used to bounce off that wall. A ray from the floor that reached
the wall last frame already tells us a little about that connection. E24
remembers many such connections and runs them backwards when light changes.
It can send a decrease to the floor and an increase to another surface in
the same update.

- [Differential field](../../src/integration_testing/gilab/meshgi/differential.go)
  groups surfaces by instance, normal side, tangent cell and depth slab.
  Fresh hits add the actual hit reflectance to a source-to-receiver link.
  All launches, including escapes, count in the receiver denominator.
  Replays do not train the matrix. Each row stops learning after about
  8,192 launches. Capacity is at most 1,536 regions and 24,576 links.
  Missing regions skip prediction. Missing links lose their numerator
  mass. The fine estimator still runs. Both losses have counters.
- A source changing from L to L′ behind a shutter changing transport from
  T to T′ contributes `T′ (L′ − L) + (T′ − T) L`. This includes the
  simultaneous change in light and visibility. Regional visibility uses
  a ramp across a centroid segment. The fine path uses exact rectangular
  shutter tests. Regional visibility is an approximation.
- The first hop follows reverse links from lit or changing sources.
  The second scans the links and skips empty sources. Mature fine
  histories receive bounded signed updates for these two bounces and a
  damped relative estimate for the other three. The
  [five-bounce gather](../../src/integration_testing/gilab/meshgi/energy.go)
  continues to correct the result. Stopped lights need no link traversal.
  A geometry refit clears the matrix and skips prediction on that update.
- For one diffuse emitter, each RGB channel scales linearly with power.
  Keep a fixed response at the original power and scale the output,
  including through a blackout. This keeps computing while dark. Nearby
  extended sources use four stratified pieces for direct lighting.
  Both features are also active in the correction-disabled control.
- Existing TinyBVH SIMD handles intersection on amd64 and ARM64.
  The new propagation is Go. No new assembly or GPU solve was added.

## Matched motion and settling

Windows amd64 Ryzen 9 5950X and Android 16 ARM64 Samsung SM-F936U1,
Go 1.27.5. The phone uses four Go workers. Desktop uses host defaults
except the four-worker driver. Times are CPU milliseconds per update.
Error is lower when predictions track the reference more closely.
Temporal error measures error in the change between consecutive frames.

| Solver | Motion MAE | Temporal error | Desktop mean / p95 | Android mean / p95 | Settled |
|---|---:|---:|---:|---:|---:|
| v1 Visibility | .003577 | .001645 | 1.339 / 2.000 | 2.081 / 2.888 | 8/8 |
| E21 Sparse | .005706 | .001993 | 3.756 / 5.007 | 12.595 / 36.970 | 0/8 |
| E22 Persistent | .006349 | .001976 | 1.982 / 2.579 | 5.917 / 16.050 | 1/8 |
| E23 Energy | .006018 | .001991 | 2.177 / 3.001 | 5.119 / 16.931 | 1/8 |
| E24 Differential | .003693 | .001016 | 2.268 / 3.016 | 5.481 / 12.194 | 3/8 |

Two scenes × seven trajectories × 32 motion updates plus eight stops
of 96 updates give 1,216 measurements per solver on each platform.
Each measured frame matches fresh and replayed hemisphere counts across
solvers. Across motion each used 734,012 fresh and 5,290,564 replayed
rays. No lookup misses in 43,232 probes. Both archives reproduced the
4,864 earlier control rows per platform within the comparison tolerances.

**Total work differs.** E24 used 1,440,558 direct samples versus 1,023,621
in E23 and 1,567,385 in v1. Fresh hemisphere, direct and discovery samples
totaled 2,174,570 versus 1,757,633 and 2,301,397 respectively. These are
upper bounds on new traversals because direct calls can exit early.
Warm-up is separate. E24 averaged 19.8 changed regions out of 118.6,
6,710 link contributions and 4,257 corrected histories per motion update.
Almost every active receiver was touched. The second-hop scan also reads
links that send nothing.

E24 lowered motion MAE on all 14 trajectories against E23. The two-room
crossing went from .01243 to .00500. The two-room forward path still
missed v1 by 34%. Overall E24 was 3.26% above v1 MAE and 38.2% below
its temporal error. Both platforms missed the 2 ms mean target.

Settling requires three consecutive updates under each established
[path threshold](../../src/integration_testing/gilab/meshgi/summarize.py).
The first passing update and the first that stayed within tolerance
through the end were 49 / 62 for Flashlight forward, 85 / 85 for Flashlight
shutter and 47 / 54 for Two rooms crossing. Five cases timed out at 96.
First-16 stopped MAE on desktop was .004595 versus .005325 in E23 and
.003440 in v1. An instant power switch is much easier than settling a
moving source.

## Isolating the correction

A separate test disables only the signed history adjustment. It verifies
all 1,216 workloads including direct and discovery counts and cross-checks
both shared solvers against the five-way run. It keeps the E24 filter,
sample schedule, light quadrature, response scaling and matrix training.

| Matched control | Motion MAE | Temporal error | Desktop mean | Android mean | Settled |
|---|---:|---:|---:|---:|---:|
| Bypass | .007738 | .001665 | 1.805 | 4.584 | 0/8 |
| Correction | .003693 | .001016 | 2.143 | 5.489 | 3/8 |

The correction reduced MAE by 52.3% across all paths and temporal error
by 39.0% in aggregate. The weaker bypass baseline makes the separate
E23 comparison essential. The measured cost difference in this control
was .339 ms desktop and .906 ms phone. Timing varies across runs.

An independent wall audit uses 60 probes, 2,048 walks per probe, a
96-update warm-up and 412 measured updates per case. It compares 256
fresh directions per 2,048 with replay only after warm-up. Both platforms
agree to the shown precision.

| Wall MAE | E23 | Bypass | Correction |
|---|---:|---:|---:|
| Full sequence, 256 fresh | .039404 | .016358 | .007892 |
| Full sequence, replay only | .042216 | .015878 | .008109 |
| Static, 256 fresh | .004266 | .004266 | .004266 |
| Lamp jump, 256 fresh | .062878 | .068765 | .025945 |
| Shutter sweep, 256 fresh | .024188 | .029227 | .010729 |

Both E24 modes reached 99% of the off and on power steps in one update.
E23 reached off in one and missed the on threshold through 64.
Power scaling explains the switch result. The signed correction explains
the additional gain on movement.

## Real geometry

Nocturne contains 36,308 triangles and 14 instances. Frozen v1 has no
arbitrary-mesh interface. Mesh tests use native schedules. The independent
five-bounce walk shares intersection and direct-light routines. Misses
count as black. The relight accuracy test samples the driver's sinusoidal
2 m lamp translation every 15th update through 120 after 32 stationary
updates. Each snapshot uses 1,024 walks at each of 474 hits. References
run separately from timing. The mean split-half noise estimate is .000511.
These are eight paired snapshots of one path.

| Solver | Relight MAE | Relight energy vs walks | Static primary energy at 64 |
|---|---:|---:|---:|
| E21 | .004231 | 58.03% | 59.50% |
| E22 | .004206 | 58.31% | 57.82% |
| E23 | .003719 | 95.75% | 94.06% |
| E24 bypass | .003822 | 98.80% | — |
| E24 | .003307 | 96.55% | 94.06% |

Both platforms show 11.1% less error than E23 and 13.5% less than bypass.
Seven of eight snapshots improve on E23. At update 90 E24 is slightly
worse (.00247 vs .00245). Bypass is closer in total brightness yet puts
more light in the wrong places. E23 and E24 relight counts match within
each platform, including 42,532 fresh rays and 1,318,508 replays.

- Static E24 matches E23. The other views reached 96.90% (side), 90.54%
  (high) and 95.26% (off-axis). Two of four miss 95–105%. The primary
  view recovered 96.42%, 89.75%, 90.29%, 61.81% and 76.69% by bounce.
- Across 64 moving-instance updates the differential matrix was reset
  64 times with zero corrections. The gallery recovered 75.64% and
  93.74% at indices 223 and 255 and 92.43% after 64 stopped updates,
  matching E23. Improving this requires retaining unaffected links.
- The one-to-1,024-room moving-panel total grew 2.26% desktop and 8.78%
  Android. This measures the fallback. Panel participation never fell
  below 70 samples. All 4,768 isolation checks passed per platform.
  Motion and stream512 discovery had zero misses. The worst mean over
  the geometry motion sweep was .974 ms desktop and 7.655 ms Android.
- The 64-room wall retained 100.69% of its one-room brightness and
  reached 99.26% of walks. Coarse and large controls both retained 99.16%
  and reached 98.09%. Desktop / Android area64 took 1.554 / 3.494 ms,
  coarse64 .632 / 1.037 ms. This passes the wall brightness guards.
- Standard / peak tracked lighting storage was 13,636,144 / 15,419,264
  bytes, below 16 million. The new arrays cost about .88 MB. No unmapped
  regions or link overflows in the measured scale suite. Fine-cache
  admission drops still occur. Geometry, transient allocations, process
  overhead and GPU storage are outside this measure.

## CPU and renderer cost

Four workers, 32 warm-up updates and 120 measured per phase with fresh
caches. Values are medians of three means in ms for stationary, camera
orbit and moving light, in that order. Thermal status was zero in the
phone driver snapshots. Android timings show substantial variability.
The matched test, scale sweep and native driver have different workloads.

| Solver | Desktop | Android |
|---|---:|---:|
| E21 | 4.099 / 5.511 / 6.793 | 7.819 / 10.961 / 11.761 |
| E22 | 1.212 / 4.179 / 2.338 | 2.250 / 17.914 / 5.057 |
| E23 | .946 / 1.736 / 2.343 | 1.338 / 2.782 / 3.086 |
| E24 | 1.177 / 2.086 / 3.456 | 1.555 / 2.806 / 4.817 |

E24 relight median p95 was 4.525 ms desktop and 5.951 ms Android.
Desktop purego relight averaged 5.290 ms. The phone made about 30,310
link contributions per relight update and zero on orbit. Desktop Vulkan
on RTX 4070 at 1280 × 720 used 192 frames per mode in paired ABBA runs.

| Solver | Combined mean / p95 | Frame above direct | GPU above direct |
|---|---:|---:|---:|
| E21 | 4.983 / 6.508 | 3.937 | .141 |
| E22 | 4.484 / 6.145 | 3.053 | .855 |
| E23 | 2.848 / 3.679 | 1.667 | .374 |
| E24 | 3.708 / 4.991 | 2.573 | .367 |

All direct captures matched. Combined and indirect images were identical
between E23 and E24. CPU/GPU channel MAE was .1996 on an 8-bit scale,
197 channels differed by more than eight, no entries dropped or clipped,
512 KiB uploaded. Fixed lighting and a moving camera exercise maintenance
without signed propagation. All solvers missed the 1 ms incremental target.
GPU and CPU work overlap. Import and shadow preparation are outside timing.

| E24 phone profile | Orbit mean / p95 | Relight mean / p95 | Primary energy |
|---|---:|---:|---:|
| Reduced, 256 pages, .36 m, 48 × 27, 2 rays | 1.258 / 1.672 | 1.637 / 1.937 | 89.42% |
| Compact, 384 pages, .16 m, 64 × 36, 3 rays | 2.129 / 2.916 | 2.822 / 3.389 | 81.00% |
| Dense, 384 pages, .16 m, 80 × 45, 3 rays | 5.999 / 15.518 | 3.319 / 4.323 | 89.68% |

Compact misses three view targets. Dense misses two. None shows the
required brightness and speed together. These are headless CPU tests.
Mobile Vulkan, sustained thermals, 2020-class hardware and direct engine
comparisons remain unverified.

## Decision

Keep the signed correction and single-emitter power response. Prioritize
selective invalidation on rigid motion, then measure whether skipping
unaffected receivers and stable cache maintenance pays for the matrix.
Require the moving gallery and panel to improve against E23 under the
same total traversal and time budgets. Repeat the stopped cases and
off-axis views before considering promotion.

## Reproduce

From the checkout in PowerShell with Go, Python 3.10+ and an authorized
Android ARM64 device, run the following. The ablation requires the
matched CSV from the same platform and build.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-24'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH = '1'
go test -count=1 -v -run '^TestDifferentialComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
python -B meshgi/compare24.py "$out/matched.txt"
go test -count=1 -v -run '^TestDifferentialAblation$' . | Set-Content -Encoding ascii "$out/ablation.txt"
python -B meshgi/ablation24.py "$out/ablation.txt"
go test -count=1 -v -run '^TestMeshRelightQuality$' ./meshgi | Set-Content -Encoding ascii "$out/relight.txt"
$env:KAIJU_GI_AUDIT = '1'
go test -count=1 -v -run '^TestMesh(Loss|Differential)Audit$' ./meshgi | Set-Content -Encoding ascii "$out/audit.txt"
Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_AUDIT
Pop-Location
$adb = "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe"
.\tools\gi-mesh-tests-android.ps1 -Differential -Adb $adb
.\tools\gi-mesh-tests-android.ps1 -Differential -Suite ablation -Adb $adb
python -B src/integration_testing/gilab/meshgi/audit24.py "$out/audit.txt" "$out/android/audit.txt"
```

Use `--baseline` with compare24.py or `-Baseline` on the first Android
run to validate against that platform's archived E23 matched.csv.
[Desktop scaling commands](../../src/integration_testing/gilab/meshgi/scaling24.py)
include refit, wall, streaming and alternate camera tests. For the
[gallery driver](../../tools/gi-mesh-android.md) use 120 frames, 32 warm
and three repetitions per configuration. See the
[Vulkan instructions](../../src/integration_testing/gilab/meshgi/RENDERER.md)
or launch `tools\gi-mesh.cmd -differential`. The phone launcher supports
`-Suite relight` for the eight gallery snapshots separately.
