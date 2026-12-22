# Experiment 21 — Real geometry and scalable diffuse lighting

**Decision. Keep Visibility frozen as v1. Keep the mesh backend, paging tests
and Vulkan fixture. The sparse solver fails the replacement criteria.**
With one room visible, about 1,000× more triangles cost 3.4% more average
lighting time in this sweep. Showing more rooms at a fixed memory budget
can erase the indirect light in the very room where the lamp is moving.

The next design needs a coarse solution for the surfaces that supply light,
including off-camera ones. Reserve that storage before refining visible
surfaces. A fast update that turns a lit wall black fails.

## What runs

- [Mesh solver](../../src/integration_testing/gilab/meshgi) accepts indexed or
  non-indexed triangles, shares a TinyBVH Wide8 tree per unique mesh and
  uses a top-level tree for placements. Rigid transforms can change between
  updates. The standalone GLB reader supports a static subset with diffuse
  colors. No textures, skinning, or full production material model.
- A camera grid discovers surfaces. Each 4 × 4 page is addressed by
  instance, oriented dominant normal axis, depth slab and world-space grid
  coordinates. This makes storage independent of triangle subdivisions.
  It also lets nearby surfaces compete for one slot. Normal and plane
  rejection protect against some leaks at the expense of holes.
- Recent pages stay active. Visible samples can request off-camera donors.
  Donors beyond this first ring use the resident set. A missing donor
  contributes zero. Eviction increments a generation to reject stale paths.
  A moving instance clears its pages and invalidates paths ending there or
  crossing its new bounds. Several moves between updates reset the pool.
  Camera changes rediscover surfaces. Geometry stays resident throughout.
- Each receiver retains 16 ray endpoints and five diffuse bounce estimates.
  The sparse predictor groups 4 × 4 pages into parents. It processes measured
  links twice to estimate changes in first and later bounces, using coarse
  donors beyond two page widths. The flat control disables this predictor.
  The hierarchy predicts change. It cannot provide missing donor radiance.
  The display filter stays outside feedback.
- This uses existing architecture-specific TinyBVH kernels and concurrent Go
  transport. There is no hand-written SIMD for the new reconstruction.
  Borrowing the traversal query across instance boundaries removed two
  heap allocations per tested Trace + Occluded pair. The new regression
  test requires zero for that pair.
- [Native Vulkan fixture](../../src/integration_testing/gilab/meshgi/RENDERER.md)
  resolves samples in the fragment shader. Run `tools\gi-mesh.cmd` from
  the checkout. Keys **1**, **2** and **3** select direct, combined and
  indirect lighting. **Space** pauses camera motion. This debug fixture
  uses existing Nocturne.glb meshes in an in-memory test layout.
  No game project, editor assets or production lighting defaults change.

## Frozen comparison

Ryzen 9 5950X, Windows amd64, Go 1.27.5, default architecture path.
Times below are milliseconds. Memory uses decimal MB and counts retained
array capacities. Allocator padding, runtime stacks, transient builds and GPU
resources are separate. Timing is one local pass unless repeats are stated.
Individual substage measurements can round to zero on this host.

**Traversal control.** [Bridge method and full subdivision results](../../src/integration_testing/gilab/meshgi/bridge/README.md).
Keeping v1's charts and changing triangle traversal reproduced the original
30/80-triangle fixtures on 448 moving and 768 stopped updates. Probe errors
matched to logged precision. The paired moving update rose from 0.691 to
0.759 ms. These timings exclude preparation. The bridge still uses analytic
camera addresses, shutter tests and cached blocker shortcuts. Its independent
camera check found 37 address differences in 401,408 rays at 1,003,520
triangles. At 9,680 triangles two updates differed in work. Expanding internal
seams by up to 20 µm helped on planar rectangles. The mesh solver uses raw
triangles.

**Replacement test.** Two rooms and Flashlight, seven trajectories apiece,
192 warm-up updates, 32 moving updates, eight 96-update stops, the existing
4,096-path probe references and Experiment 20 post-stop budgets. The test
asserts per-update equality of fresh and replayed hemisphere counts in all
three modes. The first motion update has no change metric. Uncovered probes
score black. All original comparison probes had a lookup. The v1 rows
match the bridge baseline on error, change and work for all 1,216 updates.

| Moving, 448 updates | RGB MAE | Change error | Mean ms | P95 ms | Direct evaluations/update | Lighting MB* |
|---|---:|---:|---:|---:|---:|---:|
| v1 Visibility | .003577 | .001645 | 1.017 | 1.509 | 3,499 | 1.99 |
| Sparse hierarchy | .005706 | .001993 | 3.311 | 4.201 | 4,209 | 10.14 |
| Flat control | .007071 | .002106 | 2.514 | 3.443 | 4,209 | 10.14 |

\* v1 reports its existing cache byte count including analytic traversal.
Mesh storage covers the entire allocated lighting pool, scratch and view
at 112 × 56, 512 pages and 0.20 m spacing, excluding its separate geometry.
Both mesh modes reserve the same space. Timing includes v1 preparation and
mesh display filtering. It excludes initial warm-up, scoring and drawing.
The two representations sample different surface locations and directions.
Moving averages were 1,638 fresh and 11,809 replayed samples. Direct-light
tests, discovery and allocation policies differ, so total work differs.
The hierarchy cut motion error by 19.3% versus flat and cost 0.797 ms more.
Against v1 it had 59.5% higher error and took 3.26× as long.

| After stopping | Mean MAE over first 16 | Mean over 96 | At update 96 | Paths settling within 96 |
|---|---:|---:|---:|---:|
| v1 | .003440 | .002882 | .002582 | 8/8 |
| Sparse | .006411 | .004779 | .003707 | 0/8 |
| Flat | .008074 | .005876 | .004380 | 0/8 |

Settling uses three consecutive updates below the archived Experiment 20
threshold for each path. v1 took 7–59 updates. A miss can indicate a
persistent brightness bias even when the image has stopped changing.

## What scales

One indexed five-panel room, fixed view and material, 80 × 45 discovery,
512 pages, 0.20 m spacing, 64 steady updates after the cold update followed
by 96 moving-light updates. Each moving update uses 2,250 active samples,
1,125 fresh and 7,875 replayed directions. The solver retains **9,924,592
bytes** in every row. Construction excludes generating the input vertices.

| Triangles | Geometry + trees MB | Build ms | Steady ms | Moving ms | Moving p95 ms |
|---:|---:|---:|---:|---:|---:|
| 1,000 | .166 | .52 | 1.581 | 1.881 | 3.002 |
| 10,240 | 1.327 | 3.04 | 1.707 | 1.926 | 2.714 |
| 100,000 | 13.706 | 19.53 | 1.693 | 1.992 | 3.047 |
| 1,004,890 | 134.215 | 239.34 | 1.739 | 1.945 | 3.043 |

All 120 fixed wall and floor probes had coverage. At maximum tessellation
mean moving RGB drift from the 1,000-triangle run was .000012318.
Repeating one shared 1,000-triangle mesh 1/16/256/1,024 times with the same
near view gave 1.881/1.934/1.946/1.869 ms. At 1,024 instances the shared
geometry and trees occupied .694 MB. Neither sweep proves that arbitrary
unique meshes fit phone memory.

**Moving the camera.** Cut every two updates through 64 rooms and back over
256 updates. With 64, 160 and 512 pages, visible admission misses were
61.2%, 6.2% and 0% respectively. The 512-page case evicted 22,528 pages,
averaged 4.511 ms and had a 5.655 ms p95. Hidden requests still failed.
An initial run lost visible samples when the pool filled halfway through
discovery. Victim selection now starts at first overflow. A regression test
covers that cut. Only lighting streams in this experiment.

## What breaks

The same 64-room grid and one moving light remain loaded. Zoom from one to
64 rooms with 80 × 45 discovery. Compare 60 fixed points on the original
lit wall with their one-room values over 64 moving updates after 32 warm-ups.
Brightness is the ratio of mean indirect luminances, a consistency test
against the small view. Spacing is set per shot. There is no automatic
level transition. A missed lookup counts as black.

| Visible rooms | Spacing m | Pages | Visible discovery misses | Wall lookups missed | Wall brightness | Mean ms |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | .2 | 512 | 0% | 0/60 | 100% | 1.737 |
| 4 | .2 | 512 | 0% | 0/60 | 53.9% | 4.262 |
| 16 | .2 | 512 | 19.4% | 36/60 | 0.52% | 3.495 |
| 64 | .2 | 512 | 76.2% | 60/60 | 0% | .710 |
| 4 | .4 | 512 | 0% | 0/60 | 91.4% | 1.928 |
| 16 | .8 | 512 | 0% | 0/60 | 95.5% | 2.396 |
| 64 | 1.6 | 512 | 0% | 0/60 | 0% | 1.823 |
| 64 | 1.6 | 1,536 | 0% | 0/60 | 78.2% | 2.793 |

At 64 rooms and 0.20 m the apparent speedup comes with **zero usable
transport edges**. At 1.60 m the smaller pool retains the wall yet loses
its illumination. More capacity recovers much of it. The largest run
averaged 665 parent regions, beyond the old 128-region limit. Global page
pressure, deterministic admission order and zero-valued missing paths are
risks. These controls do not isolate a single cause.

## Real mesh and dynamic object

The imported gallery has 36,308 triangles, 14 instances and 6.10 MB of
retained geometry and trees. A 32 × 18 screen grid sampled separately from
discovery produced 474 primary hits at the initial view. Each reference
uses 1,024 independently sampled five-bounce diffuse walks. Geometry and
point-light shading are shared with the solver. The half-difference between
two 512-path estimates averaged .000496 RGB. These are noisy references.

| After 64 updates | Lighting MB | Missed hits | RGB MAE | Mean indirect luminance vs reference | Mean ms |
|---|---:|---:|---:|---:|---:|
| 768 pages, .24 m | 14.74 | 47 | .004250 | 59.5% | 3.097 |
| 1,536 pages, .24 m | 29.20 | 45 | .003647 | 72.1% | 4.409 |
| 1,536 pages, .16 m | 29.20 | 60 | .003791 | 61.3% | 5.518 |

Orbiting and cutting back raised misses to 77 on the return update, then
53 after 64 updates. The default cache misses fine geometry even after
warming. The sealed-room isolation test passes with a positive control.

Moving the Sentry 2.5 m over 64 updates gave **5.270 ms mean, 7.031 ms
p95** for CPU lighting, excluding refit. It receives direct and indirect
light, blocks visibility and contributes diffuse paths. About 5,042 replay
attempts per update required fresh traces. End-of-motion MAE was .005085
and reached .004714 after 64 stationary updates. Moving one instance
refits all placements. In three 1,000-iteration microbenchmarks the median
cost grew from 0.873 µs at one instance to 515 µs and 253,952 temporary
bytes per move at 1,024. This fails the goal of work proportional only to
local change. A moving lamp also triggers direct tests across the active set.

## Renderer and device boundary

RTX 4070, 1280 × 720, moving camera, static light and geometry. Four blocks
in direct / combined / combined / direct order, each 32 warm-up frames and
96 timed frames. This is a debug integration fixture. Static import and
BVH setup took 20.64 ms and shadow tracing took 40.47 ms before timing.

| Path | Mean frame ms | P95 frame ms | Mean GPU ms | P95 GPU ms |
|---|---:|---:|---:|---:|
| Direct | .625 | .825 | .491 | .519 |
| Combined | 4.350 | 4.704 | .742 | .759 |

Mean frame increase was **3.725 ms**. CPU solve, packing and submission
averaged 3.698, .447 and .103 ms. CPU and GPU overlap. Upload was 512 KiB
per frame, with zero packing drops or clipped channels. CPU lookup vs
indirect readback differed by .590 of 255 per channel over 11,627 hits,
with 66 of 34,881 channels differing by more than eight. This tests the
transfer. Dark gaps remain visible in indirect-only mode. Moving shadows,
gameplay contention and streaming GPU scene buffers are outside this run.

Four-worker CPU gallery runs, median of three 120-update means after 32
warm-ups, took 3.290 / 4.337 / 5.105 ms stationary / orbit / relight.
The pure Go build took 6.156 / 11.264 / 10.810 ms. This comparison changes
the build tag across packages. It cannot attribute the gain to one kernel.
[Android benchmark](../../tools/gi-mesh-android.md) builds in default and
pure Go ARM64 modes. No adb or attached phone was available. Device speed,
sustained power, thermal behavior and parity with other engines remain open.

## Reproduce

From the repository root in PowerShell, run the following with Go 1.27 and
Python 3.10 or later. The summary script checks row counts and per-update
hemisphere equality, and writes CSV files beside the logs. P95 uses nearest
rank. The traversal bridge has its own parser and timing definition.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-21'
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location src/integration_testing/gilab
$env:KAIJU_GI_MESH = '1'
go test -count=1 -v -run '^TestMeshComparison$' . | Set-Content -Encoding ascii "$out/matched.txt"
go test -count=1 -v -run '^TestMesh(Scale|Streaming)$' ./meshgi | Set-Content -Encoding ascii "$out/scale.txt"
go test -count=1 -v -run '^TestMeshVisibleArea$' ./meshgi | Set-Content -Encoding ascii "$out/area.txt"
go test -count=1 -v -run '^TestMeshGallery$' ./meshgi | Set-Content -Encoding ascii "$out/gallery.txt"
Remove-Item Env:KAIJU_GI_MESH
go test -run '^$' -bench '^BenchmarkGeometryRefit$' -benchmem -benchtime=1000x -count=3 ./meshgi
$parser = Resolve-Path meshgi/summarize.py
Push-Location $out
python $parser
Pop-Location
Pop-Location
.\tools\gi-mesh.cmd "$out/captures"
```

See the [bridge](../../src/integration_testing/gilab/meshgi/bridge/README.md)
and [CPU driver](../../tools/gi-mesh-android.md) for their separate commands.
The raw logs include every update. In the summary, steps 1–32 are motion,
33–48 and 33–128 are overlapping stop windows, 48 and 128 alone are
snapshots. Empty settling values mean the threshold was never reached.
`misses` in the scaling logs counts failed visible discovery requests.
`dropped` includes hidden requests and incompatible geometry. `missing`
counts failed independent surface probes in the room sweeps. Gallery probe
coverage appears separately in `quality.csv`.
