# Experiment 23 — Energy-preserving hierarchical light transport

**Keep Visibility frozen as v1.** Keep the endpoint representation for
the next mesh solver. The new method preserves substantially more diffuse
light, particularly after two bounces. It still fails the general accuracy
and motion criteria. Energy preservation is the objective. The spatial
approximations and motion predictor do not guarantee conservation.

## What changed

Think of a white floor beside a red rug. Both can see the same overhead
light. Sharing their already colored brightness paints the floor red.
Instead, store the light arriving at the floor and let the surface that
the ray actually hit determine the reflected color.

- [Storage](../../src/integration_testing/gilab/meshgi/persistent.go) keeps
  E22's protected source layer, camera layer and five bounce histories.
  It allows up to three distinct surface representatives per address
  to separate folds and discontinuities. The finer layer gets lookup
  priority, including when the base has finer spacing than the camera.
  The total vertex ceiling is 14,336. A 1,536-page request therefore
  has an effective cap of 896 pages for E23. This bounds the measured
  four-ray configuration. Other resolutions, ray limits or F64 builds
  can have different memory costs.
- [Transport](../../src/integration_testing/gilab/meshgi/energy.go) stores
  irradiance divided by pi. Each of 16 directions remembers reflectance,
  normal, distance and a packed HDR direct sample. A cache rejection
  retains its measured direct bounce. For later bounces, use the local
  average incident light of represented surface hits with the rejected
  hit's own reflectance. Sky and shutter hits contribute zero. This is a
  biased approximation when missing surfaces see different illumination.
  Rejected admissions still count as drops. No reference-dependent gain
  or image brightness normalization is applied.
- Stationary point and spot lights use direct samples at fresh endpoints.
  Point-light first bounces accumulate fresh samples without counting
  replays twice. Slower bounces discount incomplete initial estimates.
  Small point translations update alternating halves. A nearby moving
  camera refreshes one eighth of the discovery grid per update. A cut
  or stop refreshes the whole grid. The native schedule fills 96 directions
  over time before reducing steady maintenance to one of 16 cohorts.
  A fresh cut or change can cost much more than the steady average.
- [Motion](../../src/integration_testing/gilab/meshgi/relay.go) reconstructs
  the actual ray endpoint for the shutter, records old and new visibility
  once, and propagates the measured change through two regional hops.
  A pre-repair run overpredicted the moving gallery at frame 255 by 77%.
  Unpaired hits were counted as a positive lighting change on every refit.
  The final solver limits prediction to paired hits, disables point
  extrapolation on refits and keeps a small prior when motion stops.
  Frame 255 now reaches 93.7% of reference, frame 223 only 75.6%.
  After 64 stopped updates the ratio is 92.4%. The archive includes the
  earlier run under `before-repair`. Several changes landed together.
- The GPU uses the hit material and the same layer order. Folding high
  hash bits into the table index reduced incremental desktop GPU time from
  .742 to .402 ms in a separate ABBA test on an interim E23 build.
  The four indirect captures were byte-identical. TinyBVH traversal uses
  existing amd64 and ARM64 SIMD kernels. Reconstruction is Go.

## Matched motion and settling

Windows amd64 Ryzen 9 5950X and Samsung SM-F936U1 Android 16 ARM64,
Go 1.27.5. Android uses four Go workers. Desktop uses host defaults
except for the four-worker gallery driver. CPU times in milliseconds.

| Solver | Motion MAE | Temporal error | Desktop mean / p95 | Android mean / p95 | Settled |
|---|---:|---:|---:|---:|---:|
| v1 Visibility | .003577 | .001645 | .843 / 1.114 | 2.164 / 3.122 | 8/8 |
| E21 Sparse | .005706 | .001993 | 2.739 / 3.705 | 8.320 / 27.292 | 0/8 |
| E22 Persistent | .006349 | .001976 | 1.339 / 2.080 | 3.764 / 4.631 | 1/8 |
| E23 Energy | .006018 | .001991 | 1.463 / 2.245 | 4.193 / 5.299 | 1/8 |

Two scenes × seven trajectories × 32 moving frames, followed by 96
stopped frames on eight trajectories, yield 1,216 updates per solver.
The 448 moving frames used 734,012 fresh and 5,290,564 replayed hemisphere
rays per solver with zero misses across 43,232 probes. Every measured
update, including stops, has identical fresh and replay counts. All 3,648
control rows on each platform matched archived quality and work checks.
Direct evaluations during motion were 1.57M / 1.89M / 1.97M / 1.02M
respectively. Discovery, warm-up and direct work are measured separately.

E23 lowers E22 motion error 5.2% but exceeds v1 by 68.3%, outside the
10% tolerance. Its sole passing desktop stop is the two-room crossing.
It reached the three-frame criterion at update 78 and stayed inside
from 95. The 2 ms matched budget passes on desktop and fails on Android.
Mean brightness across motion is 101% of reference. That average conceals
large local errors, particularly when light and occlusion change together.

## Real geometry and energy

The frozen solver has no arbitrary mesh interface. All mesh results below
use native schedules, with different ray counts, against an independent
five-bounce random walk with 1,024 paths per hit. The walk shares the
scene intersector and direct-light function. Misses count as black.

| Desktop view at update 64 | E21 | E22 | E23 | E23 target 95–105% |
|---|---:|---:|---:|---|
| Gallery | 59.50% | 57.82% | 94.06% | Fail |
| Side | 53.98% | 70.18% | 96.90% | Pass |
| High | 34.20% | 46.30% | 90.54% | Fail |
| Off-axis | 53.46% | 75.19% | 95.26% | Pass |
| Reduced profile | 41.93% | 49.67% | 89.42% | Fail |

Side and high informed development. Off-axis was added after those pilots.
The standard gallery MAE fell from .004241 to .002461, a 42% reduction.
Among 474 hits, 38 misses account for 2.69% of reference light.
Deficits on covered hits are 15.56% and excesses 12.31%. A .16 m grid
with the larger requested pool reaches 96.2% and .002099 MAE. At the end
of the orbit E23 has higher MAE than E22 (.003934 versus .003331).

The [diagnostic](../../src/integration_testing/gilab/meshgi/audit23_test.go)
separates filtered output into individual bounces. These are ratios of
summed luminance to the corresponding reference bounce.

| Bounce | 1 | 2 | 3 | 4 | 5 |
|---|---:|---:|---:|---:|---:|
| E22 | 66.0% | 39.4% | 30.0% | 12.7% | 8.6% |
| E23 | 96.4% | 89.8% | 90.3% | 61.8% | 76.7% |

The first bounce supplies 73.3% of the reference. Missing or incompatible
donors interrupt 31.55% of E22 reference energy and 17.94% of E23 energy.
The direct fallback and estimated continuation recover part of that loss.

## Scale and cost

The single-room geometry sweep covers 1,000 to 1,004,890 triangles.
The instanced sweep reaches 1,024 rooms and 1,024,000 triangles.
All 4,768 sealed-room checks were black on each host and the positive
control lit. The 512-page streaming case had zero discovery misses.
The constrained pressure test can still miss samples.

| E23 measurement | Desktop | Android | Criterion |
|---|---:|---:|---|
| Slowest moving lamp sweep mean | .668 ms | 1.660 ms | ≤2 ms |
| 64 visible rooms, .20 m | 1.122 ms | 4.188 ms | ≤2 ms |
| 64 visible rooms, 1.60 m | .430 ms | 1.334 ms | ≤2 ms |
| .20 m wall retention / absolute | 101.1% / 103.7% | 101.1% / 103.7% | ≥95% / 95–105% |
| 1.60 m, both pool sizes | 102.3% / 105.7% | 102.3% / 105.7% | ≥95% / 95–105% |
| Moving panel and lamp, 1 → 1,024 rooms | 2.312 → 2.389 ms | 7.558 → 8.366 ms | ≤20% growth |
| Standard / largest measured solver | 12.76 / 14.54 MB | 12.76 / 14.54 MB | ≤16 MB |

The panel had at least 70 samples each frame. Total cost including refit
grew 3.3% on desktop and 10.7% on Android. Bounded growth is useful,
but 8.37 ms still leaves little frame budget for the game. The standard
gallery lighting pool grew from 8.53 MB in E22 to 12.76 MB. Memory counts
include allocated solver arrays and exclude scene geometry, GPU storage,
temporary allocations and process overhead.

Four-worker gallery driver, median of three 120-update means following
32 untimed warm-up frames per phase. Each phase starts a new solver.
Times are CPU milliseconds for stationary camera / orbit / moving lamp.

| Profile | E21 | E22 | E23 |
|---|---:|---:|---:|
| Desktop | 3.154 / 4.302 / 4.901 | .904 / 3.467 / 1.867 | .596 / 1.197 / 1.571 |
| Desktop purego | 5.209 / 10.011 / 9.662 | 1.297 / 9.139 / 4.523 | 1.011 / 2.414 / 3.503 |
| Android | 7.821 / 11.527 / 10.541 | 2.195 / 8.471 / 3.691 | 1.443 / 3.165 / 3.631 |
| Android reduced | 1.760 / 3.485 / 3.142 | .705 / 3.058 / 1.941 | 1.042 / 1.209 / 1.224 |

Android E23 default p95 values were 1.573 / 3.799 / 4.476 ms.
Both moving means miss 3 ms, including the stricter 2 ms moving lamp
goal. The reduced 256-page, .36 m, 48 × 27, two-ray option passes the
timing goals and loses too much light. The median stationary p99 on the
default phone run was 10.67 ms. Early updates continue filling the ring
after warm-up. Short runs had thermal service status zero, with the E23
run warmer than the controls. Small timing differences are inconclusive.

Two additional phone runs held 384 pages, .16 m spacing and three rays
fixed. A 64 × 36 camera grid produced 110 missed gallery hits, 81.0%
brightness and 2.049 / 2.297 ms for orbit / relight. Restoring 80 × 45
reduced misses to 70 and took 2.761 / 2.667 ms. Its four views recovered
89.7%, 100.5%, 95.1% and 87.0%. Its p95 orbit and relight were 3.658
and 3.579 ms. No tested phone profile passes all four brightness targets
and the 3 ms means. Run `-Energy -Suite compact` on the Android test
launcher for both quality sweeps. Use the corresponding settings on
the gallery driver to measure time.

## Desktop rendering

Vulkan RTX 4070, 1280 × 720, 192 frames per mode per solver. Each run
uses identical direct rendering and its own camera orbit update schedule.
The geometry, lamp and precomputed direct shadows remain fixed. Import,
shader compilation and shadow preparation are outside the timed window.

| Solver | Combined mean / p95 | Frame cost above direct | GPU above direct | CPU/GPU MAE of 255 |
|---|---:|---:|---:|---:|
| E21 | 4.253 / 4.689 | 3.644 | .342 | .5902 |
| E22 | 2.909 / 3.875 | 2.306 | .582 | .6006 |
| E23 | 1.795 / 2.173 | 1.209 | .364 | .1996 |

E23 traces 450 camera discovery rays per update versus 3,600, with
about 632 fresh hemisphere rays versus 879 in E22. Uploads remain
512 KiB. No clipped channels or dropped GPU entries. Among 11,627
readback hits, CPU-only lit mismatches fell from 118 to seven. Channel
errors above eight grew from 40 to 197. CPU/GPU agreement measures transfer fidelity. CPU and GPU work can overlap.

## Decision

Keep the irradiance cache, endpoint fallback, reuse of shutter visibility
and improved GPU hash. The next hard boundary is dynamic accuracy at a
fixed total cost including direct tests, cold discovery, upload and resolve.
Use the moving object, shutter crossing, newly revealed detail and high
view as required cases. Evaluate conditional continuation against explicit
sampled continuation at the same total traversal budget. Require both
spatial MAE and settling before promoting the solver.

These runs do not establish sustained mobile Vulkan performance, a
2020-class phone budget or superiority over Unity or Unreal. That requires
matched scenes and settings, independent references and sustained tests
on target hardware.

## Reproduce

From the repository root with Go, Python 3.10+ and an authorized ARM64
Android device, run the following in PowerShell.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-23'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH='1'
go test -count=1 -v -run '^TestEnergyComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
python -B meshgi/compare23.py "$out/matched.txt"
$env:KAIJU_GI_AUDIT='1'
go test -count=1 -v -run '^TestMeshLossAudit$' ./meshgi | Set-Content -Encoding ascii "$out/audit.txt"
Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_AUDIT
Pop-Location
.\tools\gi-mesh-tests-android.ps1 -Energy -Adb "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe"
```

Pass `--baseline` to the Python comparison or `-Baseline` to the phone
script with the platform's E22 matched CSV for archived control checks.
[Scale commands](../../src/integration_testing/gilab/meshgi/scaling23.py)
include the geometry, streaming, refit and quality suites. See the
[gallery driver](../../tools/gi-mesh-android.md) and
[Vulkan instructions](../../src/integration_testing/gilab/meshgi/RENDERER.md).
Launch the interactive fixture with `tools\gi-mesh.cmd -energy`.
