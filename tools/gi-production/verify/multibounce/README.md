# Independent multi-bounce controls

**The guided field passes these static CPU probes.** The original field overlit the narrow opening by 16.87%. Guidance reduced this to 1.02% with the same 168 directions per site. The lab controls demonstrate later-order energy and immediate removal on the CPU. They do not establish a playable P2, temporal convergence on display, full-view equivalence, streaming, startup or sustained cost.

## Replay

Use the engine Go toolchain and Python 3 from the repository root, outside timing. [run.py](run.py) sets `GOMAXPROCS=2` and compiles in a temporary directory. It uses no GPU or device. The reference integrator runs serially. The original comparison intentionally exits nonzero on the aperture. The guided commands both passed.

```powershell
$dir = "tools/gi-production/verify/multibounce"
python -B "$dir/run.py"
python -B "$dir/run.py" --candidate
python -B "$dir/run.py" --guided
python -B "$dir/run.py" --guided --probes "$dir/holdout.json"
python -B "$dir/run.py" --candidate --synthetic --cell .01 --n 32
```

The first command calculates only reference energy. Use `--synthetic` to omit Gallery probes or `--probes` to supply another list in the [development format](gallery.json). The [held-out list](holdout.json) was frozen before production measurements with SHA-256 `eb09bf93d1475eb0d1a81da07018f1117beff8f9edec888d2abe341919ec04d2` on the Windows checkout. It is now exposed. Reserve fresh coordinates for future tuning. Replay the larger [worst-point cross-check](beyond.txt) by passing `--n 192 --probes` followed by a JSON file containing only the last record of that list.

## Reference and controls

The [FP64 integrator](transport.go) uses the [P1 closed-box intersections and limestone decoder](../truth/reference.go). It reconstructs the Gallery from source and checks the P1 runtime hashes of its 276 triangles and materials. The path estimator queries only original box geometry, material data and the point lamp. Each term ends at a diffuse hit with a new shadow test toward the lamp. Earlier hits multiply throughput by local linear diffuse reflectance. Output is linear incident irradiance divided by π before the receiving material. Direct light on the receiver is excluded. There is no sky, emission, glossy transport or display transform in this test. Panel RGB sums paths terminating on the off-camera Vermilion surface.

The first projected disk sample is stratified in squared radius and angle. Later samples use an independent cosine stream. Escapes and occluded directions retain their denominator. The two synthetic opening tests instead sample area with the exact projected solid-angle weight. Source radiance is white with intensity 12 and denominator `1 + 0.05r + 0.45r²`. [Fixture definitions and analytic checks](controls.go) cover the following.

- **Aperture.** The receiver at (2,0,0) faces the opposite reflector at x = −2. Both have reflectance 0.70. A black 0.10 m thick wall at x = 0 contains a 0.24 × 0.24 m hole. The point lamp at (−1,0.70,0) is hidden. Sample the center plane of the opening and test both jambs. The far reflector's visible half-width is 0.12 × 4 / 2.05 m. A separate 256² midpoint integral over that patch gives first-order Y = 0.005437526. Blocking the hole or blackening the reflector gives exactly zero.
- **Hidden.** A black receiver at (0,−0.5,0) faces +X. The only visible reflector is the east wall. A screen hides the lamp from the entire east face. Light reaches it via the west face through the upper gap. Only the two parallel 2 × 2 m faces can scatter, so sample the opposite face by area on each step and test the full segment. The first term must be exactly zero. Closing the gap removes every order. This control detects a spurious first term even when total brightness looks plausible.
- **Cavity.** Six walls bound [−1,1]³ with 0.80 diffuse reflectance. The production comparison uses the central point lamp. Separately, substituting unit direct irradiance divided by π at each hit reproduces the analytic sum `4 × (1 − 0.8^d)` within 1e−12 through every order d from 1 to 64. Removing the source gives zero.
- **Gallery.** The P1 camera and line-of-sight checks apply before tracing. The open Control uses the same coordinates as sealed with the partition moved up 10 m. Open and sealed geometry use separate field builds. This leaves incremental geometry repair untested.

Each fine point uses eight independent batches of 96² paths to depth 64. The independent coarse estimate uses eight batches of 48² paths to depth 32. A resolved value requires coarse and fine Y agreement within 2%, two fine standard errors at most 2%, and for the long-path result a fine 32-to-64 change within 0.5%. All 98 distinct point/depth comparisons resolved. These are sampling diagnostics, without a mathematical bound on the remaining tail.

The [production adapter](measure.go) uses adaptive levels, 168 directions and 0.35 m sharing cells. It reconstructs both triangle interpolation and the bilinear receiver field before quantization. Every tested diagonal agreed. The primary comparison uses bilinear samples. For each configured depth it checks finite nonnegative values throughout the field, unchanged idle output, zero after removing the lamp and exact restoration on the first update after reinsertion. Black controls require exact zero in both reconstructions. A miss is more than 15% absolute luminance bias against the corresponding reference depth, or at depth 16 more than 15% against depth 64 or missing later energy on a positive control. The additional ±5% brightness check is diagnostic. Depth counts are spatial transport orders within an update. They do not measure elapsed frames.

## Evidence

The [original replay](original.txt), [guided comparison](guided.txt) and [held-out comparison](guided-holdout.txt) used incident SHA-256 `29ad7a6539480a283c8a4991347bb1695f8dc6361e76bc024a17d9aaab39b496`. The replay matched all earlier original rows including the [separate hidden fixture](original-hidden.txt). In the [smaller-cell diagnostic](original-small-cell.txt), reducing the cell from 0.35 to 0.01 m raised donor count from 265 to 5,922 without changing aperture first-order Y = 0.006356210. Its 32² quick batches were for attribution. The full results below use 96². The guided field narrowed area proposals while retaining the same first-hit visibility test.

| Point | Reference Y at 1 | Reference Y at 64 | Guided Y at 1 | Guided Y at 16 | 16 vs 64 |
|---|---:|---:|---:|---:|---:|
| Aperture-open | 0.005439 | 0.005439 | 0.005494 | 0.005494 | +1.02% |
| Hidden-open | 0 | 0.007616 | 0 | 0.007747 | +1.72% |
| Cavity | 1.478631 | 6.995773 | 1.470600 | 6.797216 | −2.84% |
| Plinth | 0.222603 | 0.453274 | 0.217507 | 0.444039 | −2.04% |
| Floor | 0.064009 | 0.211111 | 0.063361 | 0.210270 | −0.40% |
| EastPier | 0.095942 | 0.294531 | 0.097526 | 0.293261 | −0.43% |
| Control-open | 0.038002 | 0.160899 | 0.038865 | 0.156399 | −2.80% |
| Freestanding, held out | 0.220974 | 0.454181 | 0.221586 | 0.449480 | −1.04% |
| Limestone, held out | 0.068200 | 0.224112 | 0.069065 | 0.224922 | +0.36% |
| Reveal, held out | 0.090484 | 0.280704 | 0.088532 | 0.275126 | −1.99% |
| Beyond, held out | 0.036890 | 0.153751 | 0.037854 | 0.147316 | −4.19% |
| All three sealed controls | 0 | 0 | 0 | 0 | exact |

Hidden-open first becomes positive at order two, Y = 0.007669 versus 0.007536. The Plinth reference panel contribution is RGB (0.186191, 0.011201, 0.003474). Four guided orders understate cavity energy by 40.42%, and eight still understate it by 16.65%. Comparisons at equal order alone would hide this deficit. At order 16 the guided closed Gallery field reports 8,386,812 retained bytes and 10,048 donors. That excludes construction memory, GPU publication and other renderer costs.

Across the Gallery development points, summed brightness is 98.585% of reference with 1.415% normalized absolute Y error. Across the held-out points the corresponding values are 98.571% and 1.575%. These are sparse point sums. Beyond had the largest luminance deficit. Increasing only that point to 294,912 fine paths yielded Y = 0.153261 ± 0.000224 standard error. The guided deficit was then 3.88% in luminance and 5.50% in red. The color deficit remains visible in the linear data.

[Guidance](../../../../src/rendering/gi/incident/opening.go) only clips axis-aligned rectangular strips covering the donor from edge to edge, with two sweeps and at most one quarter of the original area remaining. At least two area proposals are required and [fields over 512 triangles fall back](../../../../src/rendering/gi/incident/propagation.go). A tilted, partial, more complex or crowded opening can retain the original sampling failure. Other lighting types, dynamic geometry, exposure and a moving full-frame comparison remain separate checks.
