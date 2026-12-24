# U5 independent diffuse walks

**Whole-view screen passed for Kaiju at order 16. Local lighting remains unresolved.** All 14 lit tour samples and six open-door samples met both numerical limits on the selected matte pixels. In the bottom-center door region, the floor beside the control block received only 39.7% of the reference. The rear view lost light on the exposed West wall beside the red panel. Unity missed the whole-view screen in this model and retained light after resealing and blackout. See [results](#results), [local checks](#local-checks) and [replay](#replay). Material differences, sparse sampling and history preclude a competitive verdict.

## Frozen before measurement · 2026-12-23 UTC

This pilot tests the [U5 archive](unity-linear.zip) under the [declared comparison](../CURRENT.md). Use the Windows checkout based on `dd381ee5d`, up to two CPU workers, no editor or player, no timing claim. Limit reference generation to 30 desktop minutes. These are development poses on a known scene. No competitive or qualification verdict follows.

* Verify SHA-256 of the archive (`355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160`) and its Gallery JSON (`566c9a5c0d0f8bde8f68a92c5b75d08f75460aa24a18d625b6eb599f227e345d`). Verify the geometry, normals, topology and tiled UVs of all 23 boxes. Regenerate the missing Stone texture from [gallery.py](../../../../tools/gi-production/gallery.py) and check the [input ledger](unity-replay.zip) digest `78f5b61552c78ec8cbfa8d4135de26280e9ca816592e294168dade6fb9ff52d6`. Reject unknown finishes or unverified conversions.
* Include every archived tick. Tour uses 10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221, 325, 328, 360, 361 and 372. Door uses the first eleven ticks, the fixed frame-zero light and camera orientation, eye (5.7, 1.55, 2.6), and a 10 m lift at 41–80 and 121–160. One independent solution per distinct pose with no history. Identical door poses use identical truth. Tour blackout is 325–360.
* The archive holds only 160 × 90 pixel centers of the 1280 × 720 image, at (8x+4, 8y+4). Divide the archived grid into 40 × 30 strata of 4 × 3 samples. Select one per stratum in row-major order via NumPy PCG64 seed 2026122305, one integer in [0,12), x remainder modulo four, y quotient. Keep this grid and equal weights throughout. Score only primary Plaster and Vermilion hits, selected by rays before examining output. Exclude sky, textured and metallic primary hits. Keep all opaque boxes in the walks. Also report zero controls over the complete archived grid.
* Trace fresh cosine-weighted hemisphere paths in double precision from the nearest visible point. Two independent SplitMix64 streams seeded 20261223051 and 20261223052, separately keyed by pose and pixel. Each stream runs 16 independent batches of 8 × 16 jittered first-direction strata and random further directions. Total 4,096 paths per scored lit point. Record cumulative indirect at 1, 4, 16 and 24 orders, the last as a depth sensitivity check. Blackout has zero source and an analytic zero solution. Verify fixture controls for intensity, shadowing, black response and triangle orientation before running.
* Use white point power 12 divided by squared distance, no environment, no emission, no primary direct shadow. Every indirect vertex requires actual opaque segment visibility to the lamp. For diffuse throughput use 0.96 × (1−metallic) × linear tint, multiplied for Limestone by wrapped bilinear base-level grayscale filtered before sRGB decoding. Gunmetal absorbs diffuse. No GGX, mip selection, post-processing, Unity meta-specular conversion, history or range fade enters this idealized transport. Compare the two engines' signed linear RGB on minus off to this common model. Their native responses can differ from these assumptions.
* Use Rec. 709 Y. Report sum of absolute per-point Y errors divided by reference sum, summed brightness ratio, deficit and excess, RGB error, percentiles and worst point. Screen each nonblack view at ≤15% normalized absolute error and 95–105% energy. Report the full set and the subset in reliable cells. Cells are fixed 256 × 240 screen regions. Require eight or more scored points, positive reference, independent seed means within 5% of the combined mean and 2.5 batch standard errors ≤5% of that mean. For order 16 also require the order 24 mean within 2%. Use each cell's batch means, including all sampled points, and report all excluded cells. These are Monte Carlo precision checks on a fixed sparse sample. They cannot bound unobserved pixels or model bias.
* Check exact zero reference for both closed door intervals and blackout. For these use an absolute per-channel tolerance of 10⁻⁷ on on−off, near one FP16 subnormal. Check blackout off separately. Inspect response at opening, resealing and relight. At door events use the preceding sample as baseline and the signed change of the matte mean relative to the reference change. Report the initial, fourth and final available frames separately. The sparse archive cannot prove frame-two desktop convergence or sustained recovery.

## Results

I implemented the independent tracer and scorer against the saved [Windows linear captures](unity-linear.md). I also previously contributed to Kaiju renderer research, including visibility acceleration and Studio shader work. I ran no editor, player, Go or hardware trial here. The premeasurement file, before adding the summary and results, had SHA-256 `2f75a6deea77f6932c047a780b0fda95a29889c5cd6abd87b28508b93736523d`.

The fixture checks passed before either stream ran. Over 13,753 distinct powered matte points the tracer ran 56,332,288 walks, 1,171,004,987 bounce segments and 1,059,414,218 shadow segments. Of the latter, 781,763,772 reached the lamp. No paths stopped inside a solid. Generation took 130.70 s on a Windows Ryzen 9 7900X with two single-threaded workers. All primary masks and direct values agreed with the U5 projection. The largest inter-engine off gap normalized by summed direct reference on the selected samples was 1.4123%.

Each row compares the **same signed added output** against a different reference depth. Error and energy below are ratios of sums over reliable lit samples. The thresholds apply separately to each view. The six open samples repeat the same reference, while capture history varies. The tour used Kaiju temporal16 and the door used orders16. No engine setting changed between rows.

| Route | Orders | Reference mean Y | Kaiju error | Kaiju energy | Unity error | Unity energy |
|---|---:|---:|---:|---:|---:|---:|
| Tour | 1 | 0.053625 | 154.93% | 254.73% | 72.12% | 170.77% |
| Tour | 4 | 0.118866 | 16.77% | 114.92% | 23.91% | 77.04% |
| Tour | 16 | 0.138432 | 3.62% | 98.67% | 34.10% | 66.15% |
| Tour | 24 | 0.138512 | 3.62% | 98.62% | 34.14% | 66.11% |
| Door open | 1 | 0.019129 | 250.54% | 350.24% | 61.56% | 66.77% |
| Door open | 4 | 0.053827 | 28.67% | 124.47% | 76.30% | 23.73% |
| Door open | 16 | 0.069231 | 5.98% | 96.77% | 81.55% | 18.45% |
| Door open | 24 | 0.069311 | 5.99% | 96.66% | 81.58% | 18.43% |

Neither engine met both per-view limits for any order-1 or order-4 comparison. At orders 16 and 24 Kaiju passed 20/20, Unity 0/20. These counts held with all sampled matte hits included. Order-16 tour energy ranged from 97.69% to 100.60% in Kaiju and 41.89% to 74.60% in Unity. Largest tour errors were 4.27% at 221 and 59.47% at 10 respectively. All reliable lit samples had positive added Y except 114 zeroes in Unity's open-door captures. No negative Y appeared there.

| Order 16 | Deficit | Excess | RGB MAE | P95 absolute Y | Peak absolute Y | Full-set error / energy |
|---|---:|---:|---:|---:|---:|---:|
| Kaiju tour | 2.47% | 1.15% | 0.00584 | 0.01417 | 0.26546 | 3.62% / 98.66% |
| Kaiju open | 4.60% | 1.38% | 0.00525 | 0.01981 | 0.05942 | 5.97% / 96.79% |
| Unity tour | 33.97% | 0.13% | 0.05132 | 0.10648 | 0.27789 | 34.11% / 66.15% |
| Unity open | 81.55% | 0.002% | 0.05970 | 0.07632 | 0.08970 | 81.50% / 18.50% |

**Precision.** At each depth 179/210 lit tour cells retained 11,404/11,465 points, and 84/90 open cells retained 6,498/6,528 points. Every excluded lit cell had fewer than eight points. Of the excluded tour cells, 11 were empty. Cell 10 had just one point and failed the two-seed check at tick 44 at all orders and tick 10 at orders 4, 16 and 24. For retained order-16 cells the maximum seed disagreement was 1.79%, maximum 2.5 SE was 1.33%, and largest order-24 drift was 0.17%. Summed absolute **per-point** differences between streams divided by reference sum were 1.72% tour and 2.56% open. These differences are included in the uncertainty assessment. No noise correction was applied to the reported errors.

## Local checks

The whole-view average obscures two repeatable spatial deficits. Cells use zero-based row-major indices. These are post-measurement checks of the largest Kaiju point residuals, with no changes to the masks or scoring. I rechecked the camera segments against all indexed triangle pairs and integrated the first bounce independently by midpoint area quadrature, checking both line segments against the individual face planes.

* Door 41, cell 12 (x 512–767, y 480–719) has 27.43% Y error and 74.48% energy. All six open samples give the same result. The 46 Control points have 100.48% energy, while the 34 VaultFloor points have 39.71%. The floor reference stream means are 0.066345 and 0.066475 against added 0.026371. At pixel (540,644), world (5.28149, 0, 0.16939), Kaiju added 0.01176 versus 0.07118. Even the first bounce contributes 0.01678. Area integration gave 0.01702 at 6 cm and 0.01693 at 3 cm.
* Tour 221, West at (940,92), world (−4, 3.75960, 4.51905), added 0.16222 versus 0.42768. First bounce alone was 0.21999, with 6 cm and 3 cm integrals 0.21774 and 0.22022. West points in cells 3, 8 and 13 recovered 67.01%, 72.62% and 74.34%. The nearby Vermilion surface itself recovered 97.32%, 100.59% and 99.83%. Unity's largest tour residual was at (900,268) in the same view with 0.22815 versus 0.50604.

The two Kaiju losses sit near geometry that occludes part of a receiver. Test whether interpolation spans buried samples by comparing transport at the individual visible points with the reconstructed value, holding illumination and visibility fixed. The current data cannot isolate transport, padding and reconstruction. In particular, [guarded padding](compact-recovery.md) has exclusions near triangle edges and multiple boundaries. Do not infer whole-image fidelity from these sparse per-view passes.

## Power and transitions

The fixture verified 12 at 2 m yields 3/π for a white Lambert receiver, exact halving at 6 on identical paths, zero at 0, black donor and receiver, and a 1 mm opaque divider blocking the donor segment while leaving primary direct unchanged. The real closed geometry yielded exactly zero added reference in both streams. GI-off images were exactly black in both engines at all three sampled blackout ticks. The closed door can have unshadowed direct light, so the zero check there uses only the difference.

| Sampled control | Kaiju max added channel | Unity max added channel | Unity pixels over tolerance per 14,400 |
|---|---:|---:|---:|
| Door initially sealed 10, 40 | 0 | 0 | 0, 0 |
| Door resealed 81, 84, 120 | 0 | 0.02814, 0.03010, 0.04298 | 14,400 each |
| Tour blackout 325, 328, 360 | 0 | 0.30688, 0.30640, 0.26758 | 13,991, 13,973, 13,985 |

Below, Δ is the signed difference in the sampled matte mean from the baseline tick to the listed frames. Residual is |Δadded−Δreference| / |Δreference| for order 16 on all selected points. The mask changes with geometry and camera. These describe image means and cannot establish persistent-surface recovery.

| Baseline → frames | Reference ΔY | Kaiju ΔY | Unity ΔY | Kaiju residual | Unity residual |
|---|---:|---:|---:|---:|---:|
| Door 40 → 41, 44, 80 | +0.06920 | +0.06698 | +0.00621, +0.00624, +0.01405 | 3.21% | 91.03%, 90.98%, 79.70% |
| Door 80 → 81, 84, 120 | −0.06920 | −0.06698 | −0.00864, −0.00814, −0.00604 | 3.21% | 87.51%, 88.24%, 91.27% |
| Door 120 → 121, 160 | +0.06920 | +0.06698 | +0.01043, +0.01505 | 3.21% | 84.92%, 78.26% |
| Tour 360 → 361, 372 | +0.13553, +0.12768 | +0.13629, +0.12770 | −0.00073, −0.00629 | 0.56%, 0.02% | 100.54%, 104.93% |

Tick 124 and the frames immediately before blackout are absent. The relight also moves the camera and lamp. The observed Unity residuals cannot distinguish stale history, fresh erroneous transfer and material response. No held sequence, wall-clock convergence, sustained device performance or moving-image qualification was tested here.

## Material limits

The checked scene has 552 vertices and 276 triangles with outward winding. The C++ tracer uses their equivalent closed boxes, wrapped UVs in metres, zero emission and a black exterior. Each cosine-weighted bounce multiplies throughput by that surface's diffuse reflectance. A visible point contribution at a donor is throughput times power × cosine / (π × distance²). The first segment starts at the camera hit, so direct light never enters the indirect sum there.

This common model closely follows [Kaiju's donor convention](../../../../src/rendering/surface_gi.go). Its base-level encoded interpolation and absorption by metal are consequential assumptions. [Unity's Lit meta pass](unity-replay.md) can also donate roughness-weighted specular and filter decoded sRGB. The [U5 calibration](unity-linear.md) aligns matte direct illumination, with Unity's finite 100 m range, while indirect injection, specular terms and history remain native. Neither engine's per-pixel BRDF or material LOD is reproduced here. The comparison excludes metal and textured receivers and cannot certify matching donors, glossy light, unknown materials or complete visual parity.

## Replay

Run from the repository root with Python 3.14.3, NumPy 2.5.4 and Pillow 13.0.0. The [driver](../../../../tools/gi-production/verify/comparison/unity/walks.py) verifies both input digests and face data. The [scorer](../../../../tools/gi-production/verify/comparison/unity/walks_score.py) checks all saved values in the [tables](unity-walks-tables.zip). The [local check](../../../../tools/gi-production/verify/comparison/unity/walks_check.py) uses deterministic integration at the two reported positions.

```powershell
python -B tools/gi-production/verify/comparison/unity/walks.py --replay
python -B tools/gi-production/verify/comparison/unity/walks_check.py
```

Regeneration compiles the [standalone tracer](../../../../tools/gi-production/verify/comparison/unity/walks.cpp) with MinGW g++ 15.2, C++17, `-O3 -march=native -ffp-contract=off -fno-fast-math`. Use a new output path. Other CPU instruction sets and math libraries may round differently.

```powershell
python -B tools/gi-production/verify/comparison/unity/walks.py --check
python -B tools/gi-production/verify/comparison/unity/walks.py --generate docs/research/gi/p1/unity-walks-repeat.npz
python -B tools/gi-production/verify/comparison/unity/walks.py --replay docs/research/gi/p1/unity-walks-repeat.npz
```

The [reference](unity-walks.npz) SHA-256 is `0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216`. Keys are the tour tick, 1010 for sealed and 1041 for open. Each stores flat grid IDs, mean linear RGB at four orders, per-stream point Y, 32 cell batch means and ray counts. The CSV archive SHA-256 is `9c98dc60f1c936f7a7acbcdfbec22c352637c69120d92137c7628a4822e73800`. It contains 384 view, 1,680 cell and 22 zero-control rows, with all exclusions preserved.
