# Experiment 21 triangle traversal control

This test isolates geometry traversal from changes to lighting policy. The two
runs use identical charts, materials, motion, probe references and the frozen
Visibility solver. TinyBVH Wide8 selects the first front-facing triangle, then
its parent surface supplies chart coordinates using v1 arithmetic. A triangle
miss stays a miss. The moving shutter and cached blocker hint still use their
v1 analytic tests. No triangle becomes a separate prediction region.

## Reproduce

From `src/integration_testing/gilab` on Windows with Python 3.10+ and Go 1.27,
run both gated tests in a single invocation. A regular Go test run checks the
small traversal fixture and skips the long measurements.

```powershell
$out = Join-Path $env:TEMP 'kaiju-gi-21-triangle-bridge'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$env:KAIJU_GI_TRIANGLES = '1'
go test -count=1 -v -run '^Test(TriangleScaling|TriangleParity|TriangleTraversal|SolverV1)$' . | Set-Content -Encoding ascii "$out/suite.txt"
Remove-Item Env:KAIJU_GI_TRIANGLES
python meshgi/bridge/summarize.py "$out/suite.txt"
```

- `bridge.csv` records builds, retained array capacity in bytes, discovery
  disagreements and warmup timings. Geometry includes the triangle soup and
  BVH arrays, including SIMD packing. Working bytes exclude traversal storage.
  Headers, allocator overhead, build scratch, measurement arrays and rendering
  are outside these counts.
- `tri.csv` records every paired update. Matching checks fresh and replayed
  rays, direct evaluations, dropped work, per-slot batch sizes and sequence
  positions. Both runs warm independently using the same analytic camera
  addresses. A separate 896 × 448 triangle camera pass measures address
  disagreements. Both use Experiment 20's Localized budgets after relighting.
- `summary.csv` aggregates the first 32 moving updates and the first 16 or
  96 subsequent stationary updates. The first 16 are included in the 96.
  Change excludes the first moving update. Delta measures absolute differences
  between signed linear RGB probe errors. Peak is the largest channel delta.
  Cache times exclude setup, camera discovery, preparation and rendering.
  They come from one alternating-order pass. P95 uses Python's exclusive
  quantiles. Small timing differences and short-window tails are noisy.

## Desktop observations

On Windows amd64, Go 1.27.5, the unsplit 30- and 80-triangle fixtures matched
all 448 moving and 768 stopped updates across 14 paths in two scenes. Both
reported motion MAE 0.003577 and temporal error 0.001645. Stopped MAE averaged
0.003440 over 16 updates and 0.002882 over 96. Mean moving time increased from
0.691 to 0.759 ms. No RGB probe differences appeared at logged precision.

The scaling sweep subdivides the same 40 surfaces in Two rooms on the shutter
path. Each case retains 84 prediction regions and 2,052,420 working bytes.

| Unmodified triangles | Geometry bytes | Build ms | Mean moving ms | Matched moving steps | Camera address differences |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1,280 | 221,220 | <1 | 0.921 | 32/32 | 0 |
| 9,680 | 1,435,068 | 2.60 | 0.950 | 30/32 | 0 |
| 98,000 | 15,102,100 | 21.14 | 0.951 | 32/32 | 2 |
| 1,003,520 | 153,856,244 | 222.16 | 1.055 | 32/32 | 37 |

At 9,680 triangles, steps 18 and 19 shifted four fresh rays between updates
and reduced the total direct evaluations by one. A separate guard control
expanded each internal subcell by up to 20 μm per axis within its original
rectangle. All guarded workloads matched. Four camera addresses still differed
at the highest density, down from 37 out of 401,408. This coplanar control
is specific to subdivided rectangles. It cannot guarantee watertight arbitrary
meshes.

The sweep demonstrates fixed lighting storage under increased tessellation.
The million-triangle traversal alone consumes about 147 MiB. Independent
changes in lit area, region count, visibility, camera residency and dynamic
geometry need separate tests.
