# Experiment 26 — Spatially indexed ray dependencies and incremental visibility

**Keep E26 opt-in and Visibility frozen as v1.** The repeated tests
on Android cut update time by 53–61% for a small blocker and 20–22%
for the moving gallery statue. The wide reflector took 22–26% longer.
Lighting results matched E25 in the measured fixtures.

This experiment targets one rigid instance
changing pose between lighting updates. Imagine sliding a statue to the
left. A ray that points away from both placements cannot have gained or
lost a hit on the statue. [E25](gi_selective_experiment.md) reconstructed
every surviving ray to find out. [E26](../../src/integration_testing/gilab/meshgi/indexed.go)
can rule out most of them in groups.

## Three kinds of work avoided

- **Indirect rays.** Each surface has a rotating history of 16 rays.
  At launch, classify the direction against nine planes through its origin.
  Three split space along the coordinate axes. Six compare pairs of
  coordinates along the diagonals. Each plane gets one 16-bit word. For
  every plane that strictly separates a padded instance box from the
  origin, keep only rays pointing toward that box. Combine the two
  placement masks with OR. The filter can let extra candidates through.
  Each candidate still follows E25's exact rule for a former hit on the
  moved instance or an infinite ray intersecting its new bounds.
  Hits with no donor slot are always invalidated. Two more words record
  live slots and those missing donors. That makes 22 bytes per allocated
  surface. Overwrites, compaction, invalidation and reuse maintain the
  masks. We still visit every surviving origin and scan the regional
  links. This index reduces work within an origin.
- **Camera rays.** For a fully sampled stationary perspective view, project
  the eight corners of each padded box and refresh the enclosing rectangle
  with a pixel margin. A new view, incomplete prior coverage, custom camera
  basis or bounds reaching the eye plane uses full discovery on the edit.
  We still resolve visible samples across the view.
- **Direct light.** An established point light and a surviving surface
  define a fixed shadow segment. Reuse its value when the segment misses
  both boxes. New surfaces, moving lights, changing shutters, extended
  emitters and an unfinished staggered light update use the ordinary
  estimator. Direct counts include other contributions, so savings vary.
  Multiple missed edits or a reseed still reset the graph.

The existing TinyBVH kernels handle intersections. The new index uses
Go integer masks and bit operations. No new assembly was added. All
timed updates include index maintenance. Retained links and fine ray
histories are distinct. A ray check counts an individual candidate,
including a forced invalidation. It need not result in a new ray trace.

## What was compared

Windows amd64 Ryzen 9 5950X and Android 16 ARM64 Samsung SM-F936U1,
Go 1.27.5. The host test sweeps used default concurrency. The repeated
motion benchmark, native drivers and phone used four Go workers. Unless
specified, times in this report are CPU solver milliseconds. Short
Windows updates sometimes timed at zero. The longer repeated benchmarks
are preferable for judging speed. Sequential trials on one phone also
include thermal and scheduling variation.

### Matched light and shutter motion

Each solver ran 14 trajectories of 32 updates and eight 96-update
stops, 1,216 frames per platform. All 6,080 archived control rows per
platform passed comparison with the previous run. The 448 moving frames
used 734,012 fresh and 5,290,564 replayed hemisphere rays per solver.
There were zero misses at 43,232 probes. E24–26 matched direct and
discovery work too, including 1,440,558 direct samples during motion.
These fixtures let us compare to the frozen analytical solver. Only
the mesh solvers can run the gallery, scaling and real geometry edits.

| Solver | Motion MAE | Temporal error | Desktop mean / p95 | Android mean / p95 | Stops passed |
|---|---:|---:|---:|---:|---:|
| Frozen v1 | .003577 | .001645 | .902 / 1.512 | 2.497 / 3.184 | 8/8 |
| E22 Persistent | .006349 | .001976 | 1.386 / 2.504 | 4.148 / 5.819 | 1/8 |
| E23 Energy | .006018 | .001991 | 1.499 / 2.508 | 4.897 / 6.322 | 1/8 |
| E24 Differential | .003693 | .001016 | 1.574 / 2.512 | 5.766 / 7.838 | 3/8 |
| E25 Selective | .003679 | .001019 | 1.686 / 2.511 | 5.844 / 8.044 | 3/8 |
| E26 Indexed | .003679 | .001019 | 1.667 / 2.518 | 5.956 / 7.879 | 3/8 |

Motion MAE measures error in indirect light. Temporal error measures
error in the change between frames. Both columns use desktop values.
Android agrees to within .00000005. Against v1, E26 has 2.86% more
spatial error and 38.1% less temporal error. It passes the 10% spatial
tolerance. The Android p99 for E26 was 8.751 ms. All six missed the
2 ms Android mean target.

E25 and E26 matched every recorded output except memory and timing on
both devices. With no mesh refit, the index still has to record new
directions. It has no opportunity to save checks. The successful stops
first passed three consecutive updates at 49, 84 and 47 for Flashlight
forward, Flashlight shutter and Two rooms crossing. They stayed within
tolerance from 62, 84 and 54. Five paths failed to settle by 96.

A second run disabled the signed lighting correction with the same
sample schedule, graph training and filtering. Motion MAE rose from
.003679 to .007738, and no stop passed. E26 with correction took
1.684 / 5.798 ms on desktop / Android versus 1.374 / 4.871 without.
E25's Android p95 reached 20.159 ms in this repeat while E26's was
7.939. Their medians were 5.251 and 5.416. The reversal in mean
timing between the two runs reinforces the need to separate the
moving-geometry benchmark from the static-geometry controls.

## Correctness during geometry edits

The [paired audit](../../src/integration_testing/gilab/meshgi/indexed_audit_test.go)
compares every camera hit, the active list, each active ray ring, sample,
sequence and lighting history on each update. The 329 updates include
a reflective panel, a simultaneous moving lamp, rapid motion, a stop,
two skipped edits and recovery, the gallery Sentry, a small blocker and
a room-spanning reflector. E25 and E26 agreed exactly within each device.
The skipped edit triggered a full refresh. Separate regression tests
cover grazing rays, ring overwrites, camera motion, custom bases, eye-plane
crossings, rotating alternate objects, area lighting and changing shutters.
The fallback counter records explicit projection failures and geometry
resets. A new camera or incomplete view requires normal full discovery.

The moving panel uses 60 wall probes and 2,048 independent walks per
probe. E26 saved 83.2% of individual checks on the regular panel,
84.2% during simultaneous lamp motion and 74.7% during rapid movement
on desktop. Direct work stayed unchanged when the lamp moved. Rapid
motion narrowly missed the 75% pruning target. With the lamp fixed,
camera rays fell from 3,600 to 304 for the regular panel.

| Wall MAE | Panel | Lamp and panel | Rapid | Stopped | Two edits | Recovery |
|---|---:|---:|---:|---:|---:|---:|
| E24 | .021971 | .029453 | .017865 | .017644 | .066143 | .006400 |
| E25 and E26 | .021221 | .028661 | .015914 | .017457 | .066143 | .006400 |

In a separate power and shutter audit, 824 steps matched E25. Wall
MAE was .007892 with 256 fresh rays of 2,048 and .008109 on replay
alone. Single-source power changes still reached 99% in one update.
The units and response are the same as [E24](gi_differential_experiment.md).

### Repeated full updates

Four workers, 64 warm updates, median of three 256-update runs. Each
iteration includes the instance transform and the entire solver update.
The moving object makes two round trips. Scene load, construction and
warm-up are separate. The goal was at least 75% fewer individual checks,
at least 50% less time, no more than 5% additional MAE and tracked lighting
storage under 16 million bytes. Positive savings mean lower cost.

| Scene | Desktop E25 → E26 | Android E25 → E26 | Time saved, desktop / phone | Checks saved | Camera saved | Direct saved |
|---|---:|---:|---:|---:|---:|---:|
| Sentry | 9.154 → 5.908 | 22.416 → 17.880 | 35.5% / 20.2% | 89.2% | 90.7% | 61.0% |
| Small blocker | 3.529 → 1.305 | 8.767 → 4.136 | 63.0% / 52.8% | 93.1% | 99.4% | 99.8% |
| Wide reflector | 3.662 → 3.770 | 8.465 → 10.705 | −2.9% / −26.5% | 4.8% | 0% | 0% |

For Sentry, 99.19% of regional links survived. E26 reduced 78,826
individual checks per update to 8,500. It still traced 5,582 fresh
hemisphere rays and replayed 17,085 on desktop and 17,086 on the phone.
The small blocker retained 95.65% of links. The wide diagonal reflector's
box spans the room. Only .85% of links survived and 8,272 fresh rays
per update still had to be traced.

| Sentry stage | Desktop E25 → E26 | Android E25 → E26 |
|---|---:|---:|
| Construction | 1.002 → 1.002 | 3.518 → 1.978 |
| 64 warm updates | 301.3 → 343.9 | 882.6 → 876.7 |
| Preparation per edit | 4.214 → 1.404 | 9.971 → 3.581 |
| Tracing and differential transport | 3.712 → 3.192 | 9.468 → 10.711 |
| Propagation and filtering | 1.228 → 1.314 | 2.964 → 3.567 |

Stage medians need not sum to the median total. Removing all remaining
preparation would still leave the phone well over 3 ms on this mesh.
The wide reflector and small blocker phone trials varied substantially.
For example, E26's three small-blocker runs took 3.70, 4.14 and
12.06 ms per update.

We repeated the same sizes with E26 and E25 interleaved in the order
26, 25, 25, 26, 26, 25 in separate processes to check sensitivity to
solver order. The device, worker count, warm-up and iteration count
stayed fixed. All three comparisons kept the same direction.

| Repeat | Desktop E25 → E26 | Android E25 → E26 | Time saved, desktop / phone |
|---|---:|---:|---:|
| Sentry | 7.988 → 5.158 | 23.006 → 17.917 | 35.4% / 22.1% |
| Small blocker | 2.948 → 1.126 | 8.869 → 3.478 | 61.8% / 60.8% |
| Wide reflector | 3.212 → 3.377 | 9.260 → 11.317 | −5.1% / −22.2% |

The small blocker passed both savings targets on both machines in both
runs. Sentry passed the check-count target only. The wide case stresses
the cost of maintaining the index when little can be rejected. The
timings include scheduling variation. They do not isolate the cost of
mask maintenance from other parts of the update.

A separate 1,024-update desktop CPU profile of Sentry shows where
the work went. Inclusive CPU samples in the fine-ray refit worker
fell from 30.2% to 9.9% and camera discovery from 12.5% to 1.5%.
E26's direction classification was .81% and candidate masks 2.49%.
BVH intersection fell from 8.99 to 5.88 sampled CPU seconds but
rose from 32.8% to 39.6% of the remaining total. Counters include
setup and warm-up. Inclusive shares overlap and are not wall time.

E26 used 14,032,680 tracked lighting bytes at the standard gallery
setting, including 270,368 for the index, compared to 13,762,312 for
the paired E25 build. The larger control peaked at 15,774,840.
This excludes scene geometry (6,101,560 bytes in the gallery), build
scratch, process overhead and GPU memory. The small and wide panel
tests both allocated 180,256 index bytes, irrespective of coverage.

### Gallery run and scaling

This is the original gallery sequence. It includes camera motion
before Sentry starts moving. The table uses 64 rigid solver updates
per solver. It has a different history and concurrency from the
repeated profile. E22–23 use their native estimators. The frozen
solver has no triangle transport.

| Solver | Desktop mean / p95 | Android mean / p95 | Desktop relight MAE | Moving lamp brightness | Static gallery brightness |
|---|---:|---:|---:|---:|---:|
| E22 | 4.111 / 5.097 | 20.678 / 29.262 | .004206 | 58.31% | 57.82% |
| E23 | 4.359 / 5.513 | 21.588 / 44.218 | .003719 | 95.75% | 94.06% |
| E24 | 5.847 / 6.949 | 26.471 / 37.130 | .003307 | 96.55% | 94.06% |
| E25 | 5.566 / 6.512 | 31.778 / 43.816 | .003366 | 96.70% | 94.06% |
| E26 | 4.715 / 5.521 | 23.074 / 49.078 | .003366 | 96.70% | 94.06% |

The last three columns come from separate quality tests against
independent walks. The lamp path has eight measurements. The split-half
noise estimate is .000511. Without signed corrections E26's gallery
MAE rises to .003822. E24 remains slightly more accurate on this path.
The side, high and off-axis views for E26 reached 96.90%, 90.54% and
95.26% on desktop. High and primary still miss the 95–105% guard.
Per-bounce brightness was 96.42%, 89.75%, 90.29%, 61.81% and 76.69%.

On Sentry the mean fell 15.3% on desktop and 27.4% on Android. The
phone's p95 rose 12.0%. The first Android edit took 93.29 ms for E25
and 55.82 ms for E26. Excluding that edit, means were 30.80 and
22.56 ms. The desktop version averaged 87,451 versus 9,376 individual
checks, 3,600 versus 336 camera rays and 5,843 versus 2,285 direct
evaluations. E26 retained 98.79% of learned links. The index did not
change the fresh or replayed hemisphere rays. MAE remained .004630
and .005425 on desktop at steps 223 and 255. After 64 stopped updates the error
was .004560 and brightness 91.73% of reference.

Including the transform, Android averaged 31.790 versus 23.086 ms
over the same 64 edits. All 832 measured Sentry and locality edits
kept regional links and corrected histories. E25 and E26 matched over
2,855 scale updates, 3,840 wall probes, 768 room edits, 11 gallery
quality rows and eight relight samples per platform when excluding
timing, storage and the intentionally reduced visibility work.

### One moving panel in a larger world

The original locality scene uses a larger panel than the small-blocker
profile. Pooled means include the transform across three 64-update
trials per size. The test increases the number of rooms while keeping
the same visible change. It measures one local edit in otherwise
separate rooms.

| Rooms | Desktop E25 → E26 | Android E25 → E26 | Desktop / Android time saved |
|---:|---:|---:|---:|
| 1 | 2.290 → 1.961 | 9.947 → 5.248 | 14.4% / 47.2% |
| 16 | 2.369 → 1.888 | 11.069 → 5.681 | 20.3% / 48.7% |
| 256 | 2.272 → 1.815 | 10.182 → 5.666 | 20.1% / 44.3% |
| 1,024 | 2.444 → 2.110 | 10.595 → 5.866 | 13.6% / 44.6% |

All sizes saved 83.8% of individual checks and 92.1% of camera rays.
Link retention was 81.50%. Every size missed 50% time savings. Using
the original median of trial means, 1,024 versus one room cost 9.8%
more on desktop and 12.1% more on Android. Both meet the 20% growth
limit. This result does not establish scaling to a dense open city.

The slowest triangle or instance motion sweep averaged .860 / 8.099 ms
on desktop / Android. All 4,768 isolation samples passed. With 64
rooms the fine wall reached 99.29% of independent reference and retained
100.69% of one-room brightness at 1.017 / 4.414 ms. Coarse reached
98.08% at .394 / 1.464 ms. Motion and the 512-page streaming run
had no discovery misses. Streaming took 2.443 / 9.751 ms. Under
deliberate memory pressure both E25 and E26 missed 1,948 visible
samples per update on average.

## Native gallery driver

The Nocturne gallery has 36,308 triangles and 14 instances. Each phase
starts a new cache and runs 32 warm and 120 timed updates. These are
medians of three means, with fixed scene, camera orbit and moving lamp
in that order. Geometry stays fixed. These are throughput tests with
each solver's own schedule.

| Solver | Desktop stationary / orbit / lamp | Android stationary / orbit / lamp | Lamp p95 desktop / Android |
|---|---:|---:|---:|
| E22 | .928 / 3.687 / 1.897 | 2.772 / 34.733 / 4.917 | 2.515 / 5.159 |
| E23 | .579 / 1.278 / 1.583 | 1.557 / 3.366 / 4.567 | 2.513 / 5.809 |
| E24 | .705 / 1.306 / 2.225 | 2.041 / 4.533 / 6.709 | 3.508 / 8.018 |
| E25 | .694 / 1.402 / 1.931 | 2.082 / 4.053 / 7.028 | 3.001 / 8.943 |
| E26 | .711 / 1.323 / 1.971 | 2.060 / 3.879 / 6.417 | 3.015 / 7.910 |

The E22 Android orbit means ranged from 11.29 to 35.08 ms and E25's
from 3.79 to 7.67. The full phone runs reported thermal status zero and
38.1–38.2 °C battery temperature before and after. These snapshots do
not guarantee a constant clock. With no edits, E25 and E26 have the
same direct and hemisphere work and no visibility pruning. Do not
attribute the phone lamp timing difference to the new index.
E26 desktop `purego` took 1.209 / 2.521 / 4.233 ms. That build comparison
includes existing acceleration paths across the solver.

| E26 Android profile | Orbit mean / p95 | Lamp mean / p95 | Primary brightness |
|---|---:|---:|---:|
| Standard, 768 pages, .24 m, 80 × 45, 4 rays | 3.879 / 4.621 | 6.417 / 7.910 | 94.06% |
| Reduced, 256 pages, .36 m, 48 × 27, 2 rays | 1.502 / 1.837 | 2.013 / 2.443 | 89.42% |
| Compact, 384 pages, .16 m, 64 × 36, 3 rays | 2.961 / 4.761 | 3.664 / 4.513 | 81.00% |
| Dense, 384 pages, .16 m, 80 × 45, 3 rays | 3.565 / 4.678 | 4.345 / 5.157 | 89.68% |

Only reduced meets both 3 ms mean budgets, at 5.21 MB of tracked
lighting storage. All four profiles miss the primary brightness guard.
The reduced profile samples fewer directions and a coarser grid.
Its times cover only the CPU solver on fixed geometry.

### Desktop Vulkan

RTX 4070, 1280 × 720. Paired ABBA, 192 frames per mode. The direct
lighting and static shadows are shared. Only the camera moves. Import,
compilation and initial shadow setup are excluded. A positive delta
is extra time above rendering the same scene with direct lighting alone.

| Solver | Combined mean / p95 | Frame delta | GPU delta |
|---|---:|---:|---:|
| E22 | 2.956 / 4.164 | 2.325 | .559 |
| E23 | 1.999 / 2.476 | 1.393 | .362 |
| E24 | 2.140 / 2.551 | 1.541 | .371 |
| E25 | 2.182 / 2.600 | 1.579 | .357 |
| E26 | 2.300 / 2.739 | 1.625 | .375 |

Direct captures match. Combined and indirect captures are byte-identical
across E23–26. E26 averaged 450 camera checks and zero refit checks,
with no dropped entries or clipping. CPU versus GPU MAE was .1996 on
the 8-bit scale, with 197 channels over eight levels across 11,627 hits.
All missed the 1 ms incremental frame target. This test measures the
cost of maintaining the index during an orbit. It cannot show a saving
on a moving mesh.

The Android runs were headless CPU tests. We did not measure mobile
Vulkan, sustained power or performance on a 2020 device. There is no
direct comparison against Unity or Unreal in this experiment.

## Decision

Keep the E26 index available for localized motion. Keep E25 as the
full-scan reference and do not promote E26 to the default. The small
blocker is the favorable case. Broad edits still require nearly all
visibility work, and the ray index cannot eliminate work on every
unaffected surface. Measured parity establishes agreement with E25,
including its brightness and stopping errors.

The next useful test is to reduce the **number of surfaces that need
fresh transport**. Measure whether actual finite path endpoints can
rule out edits behind an existing hit and whether unchanged regions
can retain their lighting through the propagation pass. Use full
refit as the control. Guard the first edit, p95, broad edits, moving
reflectors, stopped brightness and the same memory ceiling. The
Android tracing stage alone exceeds the entire target on Sentry.

## Reproduce

Run in a fresh PowerShell from the repository root with Go, Python
3.10+ and an authorized ARM64 device. The scale parser uses E21 for
a legacy control. The matched benchmark compares v1 and E22–26.
Use the platform's archived E25 matched.csv as `--baseline` for
compare26.py or `-Baseline` for the first Android command if available.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-26'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH = '1'
go test -count=1 -v -run '^TestIndexedComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
python -B meshgi/compare26.py "$out/matched.txt"
go test -count=1 -v -run '^TestIndexedAblation$' . | Set-Content -Encoding ascii "$out/ablation.txt"
python -B meshgi/ablation26.py "$out/ablation.txt"

go test -count=1 -v -run '^TestMeshWallReference$' ./meshgi | Set-Content -Encoding ascii "$out/wall-ref.txt"
foreach ($id in 21..26) {
    $env:KAIJU_GI_PERSISTENT = [string][int]($id -eq 22)
    $env:KAIJU_GI_ENERGY = [string][int]($id -eq 23)
    $env:KAIJU_GI_DIFFERENTIAL = [string][int]($id -eq 24)
    $env:KAIJU_GI_SELECTIVE = [string][int]($id -eq 25)
    $env:KAIJU_GI_INDEXED = [string][int]($id -eq 26)
    go test -count=1 -v -run '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' ./meshgi | Set-Content -Encoding ascii "$out/e$id-scale.txt"
    go test -count=1 -v -run '^TestMeshEnergyValidation$' ./meshgi | Set-Content -Encoding ascii "$out/e$id-validation.txt"
    go test -count=3 -run '^$' -bench '^BenchmarkGeometryRefit$' -benchmem -benchtime=1000x ./meshgi | Set-Content -Encoding ascii "$out/e$id-refit.txt"
    if ($id -ge 23) {
        go test -count=1 -v -run '^TestMeshEnergyCompact$' ./meshgi | Set-Content -Encoding ascii "$out/e$id-compact.txt"
        go test -count=1 -v -run '^TestMeshEnergyDense$' ./meshgi | Set-Content -Encoding ascii "$out/e$id-dense.txt"
    }
}
go test -count=1 -v -run '^TestMeshMobileProfile$' ./meshgi | Set-Content -Encoding ascii "$out/mobile-quality.txt"
go test -count=1 -v -run '^TestMeshRelightQuality$' ./meshgi | Set-Content -Encoding ascii "$out/relight.txt"
$env:KAIJU_GI_AUDIT = '1'
go test -count=1 -v -run '^TestMesh(Loss|Differential|Selective|Indexed)Audit$' ./meshgi | Set-Content -Encoding ascii "$out/audit.txt"
Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_AUDIT, Env:KAIJU_GI_PERSISTENT, Env:KAIJU_GI_ENERGY, Env:KAIJU_GI_DIFFERENTIAL, Env:KAIJU_GI_SELECTIVE, Env:KAIJU_GI_INDEXED
go test -cpu=4 -run '^$' -bench '^BenchmarkIndexedRefit$' -count=3 -benchtime=256x -benchmem ./meshgi | Set-Content -Encoding ascii "$out/profile.txt"
$parser = Resolve-Path meshgi/scaling26.py
Push-Location $out
python -B $parser
Pop-Location
Pop-Location

$adb = "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe"
.\tools\gi-mesh-tests-android.ps1 -Indexed -Adb $adb
.\tools\gi-mesh-tests-android.ps1 -Indexed -Adb $adb -Suite ablation
.\tools\gi-mesh-tests-android.ps1 -Indexed -Adb $adb -Suite profile
python -B src/integration_testing/gilab/meshgi/audit26.py "$out/audit.txt" "$out/android/audit.txt"
python -B src/integration_testing/gilab/meshgi/audit26.py --profile "$out/profile.txt" "$out/android/profile.txt"
```

Use the [native driver](../../tools/gi-mesh-android.md) for the
independent throughput profiles and the [renderer instructions](../../src/integration_testing/gilab/meshgi/RENDERER.md)
for paired captures. Launch `tools\gi-mesh.cmd -indexed` for the gallery.

The accompanying results archive includes raw logs, CSVs, CPU profiles,
captures, control data and the parsers. After extraction run
`python -B verify.py` to regenerate the comparisons and check them
against the stored tables. The extra interleaved runs are in
`crossover` and `android/crossover`. To repeat them after the commands
above, run the archive's `interleave.ps1` from the repository root,
then repeat with `-Phone`. The phone run reuses the existing Android
profile binary.
