# Experiment 25 — Selective transport invalidation and sparse propagation

**Keep Visibility frozen as v1.** E25 can preserve the learned lighting
graph when one triangle instance moves. It reduces the work of propagating
a moving light, with a small accuracy cost in the gallery. The whole
update still misses the mobile budget.

## What changed

In [E24](gi_differential_experiment.md), moving one statue erased every
learned relationship in a room. In E25 each link remembers a box containing
the sampled paths between two groups of surfaces. If the statue's old
and new locations are both outside that box, the link can survive.

- [Geometry](../../src/integration_testing/gilab/meshgi/geometry.go) records
  both world bounds. A teleport need not clear the empty space in between.
  The two discrete positions are what matter for this renderer.
- [Link repair](../../src/integration_testing/gilab/meshgi/selective.go)
  removes links incident on the moved instance and those whose path boxes
  overlap either placement. These boxes cover actual fresh hit points
  and launch positions with a ray offset margin. They can overestimate the
  affected set. A retained link keeps its normalized weight. An affected
  receiver with more than 128 launches scales surviving weights and its
  denominator down together to allow new samples to matter. Removed
  contributions initially count as black. Released bins are reused and
  survivors are compacted. Multiple unobserved edits or a source reseed
  still require a full reset.
- [Propagation](../../src/integration_testing/gilab/meshgi/differential.go)
  visits reverse links from a source only when an RGB channel changes
  by more than .00002 on hop one or .00030 on hop two. A moving analytical
  shutter also activates previously lit sources, including unchanged ones.
  Receiver changes above .00038 or .00016 respectively schedule a compact
  list of mature histories. Other histories still get their regular fine
  measurements. These thresholds apply in the single emitter's original
  response units. They need checking across other exposure ranges.
- Omitting steady sources can inflate relative corrections. Half the
  observed regional mean of prior fine irradiance sets a floor under
  the old signal. On refit, positive changes per channel are capped at
  10% of the previous value plus .0001 and losses at 25%. A pilot without
  the irradiance guard and with a looser positive limit regressed when
  both the light and panel moved. Multiple changes landed together.
- Link repair still scans the bounded link array and rebuilds the
  reverse index. Source selection scans the bins. Existing fine ray
  invalidation and camera discovery still run on refit. The sparse
  portion is the propagation and correction. Existing TinyBVH SIMD handles
  intersections on amd64 and ARM64. The new code is Go.
- The extra bounds and scheduling scratch replace unused legacy projection
  storage in this mode. The solver keeps the 1,536-region and 24,576-link
  limits. Tracked lighting memory was 13,762,264 bytes standard and
  15,459,368 bytes peak, below 16 million. This excludes geometry, GPU
  storage, transient allocations and process overhead.

## Six-way matched comparison

Windows amd64 Ryzen 9 5950X and Android 16 ARM64 Samsung SM-F936U1,
Go 1.27.5. Default host concurrency for test suites, four Go workers
on the phone and in native drivers. CPU times in ms. MAE measures
indirect lighting error against the independent reference. Temporal
error measures errors in the change between consecutive updates.

| Solver | Motion MAE | Temporal error | Desktop mean / p95 | Android mean / p95 | Settled |
|---|---:|---:|---:|---:|---:|
| v1 Visibility | .003577 | .001645 | 1.375 / 2.124 | 2.270 / 3.233 | 8/8 |
| E21 Sparse | .005706 | .001993 | 4.134 / 5.528 | 12.610 / 34.720 | 0/8 |
| E22 Persistent | .006349 | .001976 | 1.992 / 3.014 | 6.573 / 18.222 | 1/8 |
| E23 Energy | .006018 | .001991 | 2.478 / 3.525 | 4.815 / 6.401 | 1/8 |
| E24 Differential | .003693 | .001016 | 2.440 / 3.599 | 7.000 / 22.245 | 3/8 |
| E25 Selective | .003679 | .001019 | 2.367 / 3.518 | 8.896 / 24.245 | 3/8 |

Each platform matched 6,080 archived controls from E24. Per solver,
two scenes × seven trajectories × 32 updates plus eight stops × 96
updates give 1,216 frames. The six solvers had identical fresh and replay
counts per measured update. Motion used 734,012 fresh and 5,290,564
replayed hemisphere rays with zero misses over 43,232 probes. E24 and
E25 also matched direct and discovery counts throughout, including
1,440,558 direct evaluations during motion. Other controls differ on
those counts. Warm-up is separate.

Mean motion error fell 0.38% against E24. Temporal error rose 0.25%.
E25 clears the 10% spatial tolerance at 2.86% above frozen v1. Average
link contributions fell from 6,710 to 5,250 and corrected histories
from 4,257 to 2,855. Pruning counts skipped source columns per hop.
The edge counter measures contributions sent and excludes the repair
scan. Smaller counts do not translate directly into frame savings.

Android medians were 5.123 ms for E24 and 5.473 ms for E25. The E25
p99 reached 31.390 ms. Slowdowns clustered in a few trajectories.
These sequential runs have substantial timing variability. Both miss
the 2 ms target. The separate correction control kept the same rays,
discovery, training and filter. Disabling correction raised E25 motion
MAE from .003679 to .007738. Desktop E24 / E25 cost reversed in that
repeat at 2.179 / 2.280 ms. Android E24 / E25 means in the repeat were 5.819 / 9.263 ms,
medians 5.588 / 5.828 and p95 8.079 / 26.272. Both phone comparisons
show a larger cost at the slow end for E25.

E25 first reached three consecutive passing stopped updates at 49
(Flashlight forward), 84 (Flashlight shutter) and 47 (Two rooms crossing).
It stayed within the thresholds from 62, 84 and 54 respectively.
The other five still missed the deadline. E24 reached shutter at 85.
Mean error over the first 16 stopped updates on desktop was .004593
versus .004595 for E24 and .003440 for v1.

## Real moving geometry

The fixed-camera [reflective panel test](../../src/integration_testing/gilab/meshgi/selective_audit_test.go)
measures the wall behind a moving colored triangle panel. It uses 60
probes and 2,048 independent walks per probe. Both solvers saw the same
sample counts, including direct and discovery work, on all 137 updates.
Links are counted before any new observations can recreate them.

| Phase | Updates | E24 MAE | E25 MAE | E25 links retained |
|---|---:|---:|---:|---:|
| Panel alone | 12 | .021971 | .021221 | 71.46% |
| Lamp and panel | 12 | .029453 | .028661 | 77.54% |
| Rapid reversals | 16 | .017865 | .015914 | 71.60% |
| Stop | 32 | .017644 | .017457 | No edit |
| Two edits before one solve | 1 | .066143 | .066143 | 0% |
| Recovery | 64 | .006400 | .006400 | No edit |

Across the 40 single-edit updates E25 retained 18,946 of 25,828 prior
links and lowered mean error by 5.51%. It corrected histories during
all 40 updates. E24 discarded every link on each edit. The two-edit
case exercised the conservative reset. Both modes then recovered
identically. A separate shutter and power audit reproduced E24 wall
MAE of .007892 with 256 fresh of 2,048 rays and .008109 with replay
only. Both solvers reached 99% of each off/on step in one update
because they share E24's single-emitter response scaling.

Nocturne has 36,308 triangles and 14 instances. The frozen solver
supports the matched fixtures only. Independent five-bounce gallery
walks share scene intersection and direct-light evaluation with the
solver. Each relight snapshot uses 1,024 paths per hit across 474 hits.
Misses count as black. Timing excludes reference walks.

| Solver | Moving lamp MAE | Moving lamp energy | Static primary energy |
|---|---:|---:|---:|
| E21 | .004230 | 58.03% | 59.50% |
| E22 | .004206 | 58.31% | 57.82% |
| E23 | .003719 | 95.75% | 94.06% |
| E24 | .003307 | 96.55% | 94.06% |
| E25 | .003366 | 96.70% | 94.06% |

Over eight positions on a single lamp trajectory E25 gave up 1.78%
MAE versus E24. The split-half noise estimate was .000511. This is
a small paired difference on one fixture. Both bypasses gave .003822.
E25 retained E24's static results. The desktop side, high and off-axis views
reached 96.90%, 90.54% and 95.26%. The high and primary views still
miss 95–105%. The per-bounce measurements matched E24.

During the 64 Sentry moves E25 retained 1,033,963 of 1,046,607 desktop link
observations (98.79%) and corrected 269 histories per update on average.
Android retained 1,034,081 of 1,046,727, also 98.79%.
E24 rebuilt on every move. At indices 223 / 255 the E24 errors were
.004625 / .005485 versus E25 .004630 / .005425. After another 64
stopped updates E25 reached .004560 versus E24 .004597. E25 recovered
91.73% of reference brightness at that point versus E24 92.43%.
Retention alone does not restore missing light.

The separate one-to-1,024-room locality test retained 81.50% across
768 edits. All 768 preserved links and corrected histories. Total cost
grew 9.51% on desktop and 10.87% on Android. No missing discovery hits
in the motion and stream512 checks. All 4,768 isolation checks passed.
No region or transfer capacity losses appeared on the measured sweeps.
This does not rule out fine-cache drops. The 64-room wall reached 99.29%
of reference and retained 100.69% of its own one-room brightness. Both
coarse and larger controls reached 98.08% and retained 99.09%.

## Cost on real geometry

Each gallery driver figure is a median of three means in ms for stationary,
orbit and moving light respectively. Each phase starts a new cache with
32 warm and 120 measured updates. E21–23 use their own native schedules.
The stationary and orbit phases exercise graph maintenance without
signed propagation. The two rigid columns come from the separate
64-update moving-instance portion of the scale sweep.

| Solver | Desktop driver | Android driver | Desktop rigid | Android rigid |
|---|---:|---:|---:|---:|
| E21 | 4.367 / 5.846 / 7.053 | 10.638 / 11.330 / 15.187 | 7.722 | 24.861 |
| E22 | 1.309 / 4.025 / 2.564 | 2.851 / 12.991 / 5.007 | 5.112 | 24.149 |
| E23 | .585 / 1.412 / 1.886 | 1.654 / 3.312 / 4.399 | 5.133 | 24.400 |
| E24 | 1.062 / 1.723 / 2.547 | 2.062 / 3.830 / 7.021 | 6.088 | 26.789 |
| E25 | 1.068 / 1.376 / 2.077 | 2.235 / 4.117 / 6.692 | 6.277 | 33.165 |

Over a desktop lamp sweep E25 sent 1,920,042 contributions and corrected
162,899 histories. E24 sent 3,637,403 and corrected 668,588. Fresh and
replayed hemisphere totals were identical at 42,532 and 1,318,508.
Desktop E25 relight p95 was 3.024 ms. Its purego mean was 4.464 ms.
On the full phone driver E25 reduced relight time by 4.7%, with
p95 of 8.159 ms versus E24's 8.535. This is the real gallery lamp
sweep. The six-way matched comparison uses different fixtures and
budgets. All full-driver phone snapshots reported thermal status 0
and battery temperature 37.3 °C. These snapshots do not establish
consistent CPU frequency or sustained performance.

The worst geometry motion mean was 1.320 ms desktop and 9.530 ms Android.
The 64-room fine grid took 2.139 / 4.671 ms and the coarse grid
.828 / 1.579 ms. The 512-page streaming workload took 3.730 / 10.350 ms.

| E25 phone configuration | Orbit mean / p95 | Relight mean / p95 | Primary brightness |
|---|---:|---:|---:|
| Reduced, 256 pages, .36 m, 48 × 27, 2 rays | 1.601 / 2.075 | 1.973 / 2.462 | 89.42% |
| Compact, 384 pages, .16 m, 64 × 36, 3 rays | 10.119 / 15.034 | 3.571 / 4.243 | 81.00% |
| Dense, 384 pages, .16 m, 80 × 45, 3 rays | 3.595 / 4.918 | 4.348 / 5.279 | 89.68% |

No tested phone profile passed the 3 ms orbit and relight budget and
the brightness guards simultaneously. Compact missed three of four views
and dense missed two. Compact orbit means ranged from 2.834 to
10.181 ms across three runs. These driver runs are headless CPU measurements.

### Repeated rigid motion

[BenchmarkSelectiveRefit](../../src/integration_testing/gilab/meshgi/selective_benchmark_test.go)
moves Sentry back and forth through 2.5 m. It starts with 64 warm-up
updates and a fixed view, then performs two cycles per 256-update run.
Four workers, median of three runs. This includes the instance update
and excludes scene load and warm-up. The preparation phase includes E25
link repair. Tracing includes source lighting and differential transport.

| Solver | Desktop ms | Android ms |
|---|---:|---:|
| E24 | 8.628 | 20.287 |
| E25, correction off | 8.871 | 23.127 |
| E25 | 9.273 | 25.794 |

E25 kept 99.19% of links on desktop. All three modes averaged 5,582
fresh, 17,085 replayed and 5,837 direct samples per update. Preparation
increased from 3.649 to 4.262 ms. This accounts for most of the
increase in total time in the repeated desktop benchmark.
Android also retained 99.19% with identical work across modes
(5,582 fresh, 17,086 replays and 5,836 direct per update).
Preparation increased from 8.507 to 11.383 ms. The E25 bypass remained
slower than E24 even without signed updates.

A separate 1,024-step desktop CPU profile attributed 27.9% of E25 CPU
samples to checking individual cached rays on refit, 14.1% to discovery
workers and 2.5% to repairing the regional links. The intersection routine
accounted for 42.7% including callers' work inside it. These are inclusive
CPU samples across threads, including setup and warm-up. They overlap
and do not measure wall-clock shares. The solver still regenerates ray
directions over the fine cache, rediscovers the camera grid and replaces
invalidated directions. This explains why retaining almost all regional
links does not eliminate the expensive work.

### Desktop Vulkan

RTX 4070, 1280 × 720, paired ABBA capture, 192 frames per mode.
Identical direct lighting and static shadows. Only the camera moves.
Import, shader compilation and shadow setup are outside timing.

| Solver | Combined mean / p95 | Frame above direct | GPU above direct |
|---|---:|---:|---:|
| E21 | 4.430 / 4.981 | 3.763 | .263 |
| E22 | 3.478 / 4.763 | 2.745 | .585 |
| E23 | 1.964 / 2.372 | 1.349 | .380 |
| E24 | 2.399 / 2.808 | 1.741 | .362 |
| E25 | 2.232 / 2.722 | 1.628 | .366 |

E23–25 combined and indirect images were byte-identical. All direct
captures matched. E25 uploaded 512 KiB without dropped entries or
clipping. CPU versus GPU MAE was .1996 on the 8-bit scale and 197
channels differed by more than eight over 11,627 hits. All five missed
the 1 ms incremental target. These figures do not measure moving-light
corrections. No mobile Vulkan, sustained power or 2020-class hardware
conclusion follows from this setup.

## Decision

Keep the selective link repair and the existing E24 control. There is
no consistent speed advantage across workloads. The next useful test
is whether indexing fine ray segments and camera samples spatially
can make a small geometry change cheap. Compare against full refit,
including index construction and memory, and check a wide movement that
invalidates most of the scene. Keep the lamp and panel crossing, reset,
stopped cases and gallery brightness guards. Timing a smaller link loop
alone will not establish an improvement.

## Reproduce

From the repository root with PowerShell, Python 3.10+, Go and an
authorized ARM64 device, run the following. To compare archived rows,
pass the platform's E24 matched.csv to compare25.py with `--baseline`
or the first Android command with `-Baseline`.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-25'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH = '1'
go test -count=1 -v -run '^TestSelectiveComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
python -B meshgi/compare25.py "$out/matched.txt"
go test -count=1 -v -run '^TestSelectiveAblation$' . | Set-Content -Encoding ascii "$out/ablation.txt"
python -B meshgi/ablation25.py "$out/ablation.txt"
$env:KAIJU_GI_SELECTIVE = '1'
go test -count=1 -v -run '^TestMeshRelightQuality$' ./meshgi | Set-Content -Encoding ascii "$out/relight.txt"
$env:KAIJU_GI_AUDIT = '1'
go test -count=1 -v -run '^TestMesh(Loss|Differential|Selective)Audit$' ./meshgi | Set-Content -Encoding ascii "$out/audit.txt"
Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_SELECTIVE, Env:KAIJU_GI_AUDIT
go test -cpu=4 -run '^$' -bench '^BenchmarkSelectiveRefit$' -count=3 -benchtime=256x ./meshgi | Set-Content -Encoding ascii "$out/profile.txt"
Pop-Location
$adb = "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe"
.\tools\gi-mesh-tests-android.ps1 -Selective -Adb $adb
.\tools\gi-mesh-tests-android.ps1 -Selective -Adb $adb -Suite ablation
.\tools\gi-mesh-tests-android.ps1 -Selective -Adb $adb -Suite profile
python -B src/integration_testing/gilab/meshgi/audit25.py "$out/audit.txt" "$out/android/audit.txt"
```

Use [scaling25.py](../../src/integration_testing/gilab/meshgi/scaling25.py)
for the desktop scale, streaming, validation, locality and geometry-only
refit commands. Run the [native driver](../../tools/gi-mesh-android.md)
with 32 warm, 120 frames, three repetitions and four workers for every
mode. See the [Vulkan instructions](../../src/integration_testing/gilab/meshgi/RENDERER.md)
for paired captures. Launch `tools\gi-mesh.cmd -selective` to view the
fixed-light gallery.
