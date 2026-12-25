# P1 · Visible receiver demand

**The [two-endpoint ramp](#two-endpoint-ramp) fit 32,768 sites and passed dense repeats of the sampled failures.** Windows CPU tests based on `97ec07f8d` measured visible demand while hidden geometry supplied and blocked light in world space. Full-image quality, device cost and runtime transport remain open.

## Demand after live integration

The [live game](visible-game.md) rules out its dense full-resolution receiver update on the Duo 2. Test a different cost model in which original geometry and barrier topology stay resident. Allocate guarded surface patches only for the current view. [Frustum-only bounds](../../../../src/rendering/gi/charts/visible_frustum_test.go) retain overdraw and all newly exposed surfaces. A second [depth check](../../../../src/rendering/gi/charts/visible_depth_test.go) tests projected bounds against the farthest distance in each current 4×4 block. Any uncovered pixel leaves the block open. Compare to per-pixel nearest-hit membership at the same 28 public poses. Hidden donors and blockers cannot be removed from transport.

| Peak per scene | Frustum, conservative sites | Depth, conservative sites | Exact visible cells, conservative sites | Depth, private 2×2 texels |
|---|---:|---:|---:|---:|
| Gallery | 4,555 | 2,308 | 2,224 | 4,064 |
| Textured | 5,021 | 2,647 | 2,531 | 6,193 |
| Nocturne | 87,714 | 53,385 | 43,140 | 225,668 |

The CPU depth estimate omitted no observed cells in these 84 views. Nevertheless Nocturne exceeded 32,768 sites in 23/28 conservative poses and 21/28 even with exact cell activation. It exceeded 131,072 private filtered texels in 24/28 conservative poses. At tick 12 the conservative count reserves 42,207 uncertain spans. Reject this whole-cell allocation. Removing uncertainty checks or assuming every connected domain has a valid interpolation point is unsafe. The figures exclude the depth pass, classification, lifetime and residency overhead. These are design screens, independent of the owner's actual memory and timing limits.

After setting the saved inputs as below, run `go test -count=1 -v -run '^TestVisibleFrustum$' ./rendering/gi/charts` from `src`. Repeat with `KAIJU_GI_CURRENT_DEPTH=1`. With depth enabled, the inner columns refer to the observed camera cells and the outer columns include conservative projected coverage. The implementation counts geometry in FP64 and uses an FP32 depth bound. These diagnostic margins have no hardware precision claim.

## Individual requests

[Per-region requests](../../../../src/rendering/gi/charts/visible_requests_test.go) charge the union of the four shared corners for intact cells and one private site per occupied clean region elsewhere. Each near-edge, missing or uncertified pixel pays for one isolated sample. The same sweep uncertainty, inverted edges and area residual tests apply. The CPU locator assumes perfect current depth rejection and free indexing. Repeat with `go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleRequests$'` and the saved inputs below.

| Scene | Peak active at tick | Uncertified pixels at that tick | Over 32,768 | Peak if certificates were free, excluding missing |
|---|---:|---:|---:|---:|
| Gallery | 51,671 at 271 | 50,692 | 5/28 | 2,161 |
| Textured | 101,336 at 271 | 100,352 | 23/28 | 2,310 |
| Nocturne | 387,164 at 124 | 382,968 | 25/28 | 14,585 |

Reject this fallback. Most of the difference comes from propagating numerical uncertainty anywhere in a projected cell to every hit on it. Even the tick 12 lookup left 1, 1 and 4 hits respectively outside the located regions. The last column cannot establish transport support or certify a shader. All three return pairs repeated their counts in each scene.

## Original triangle requests

Keep the area on the plane of each original placement and triangle. The [public CPU test](../../../../src/rendering/gi/charts/visible_primitive_demand_test.go) uses the longest edge as one axis, a perpendicular unit axis and 25 cm square bins. Use the covered pixel closest to the bin center. Charge one private sample per pixel outside the radius, intersecting a cut or failing separation from an ambiguous or coplanar triangle. Check every shared connection with a separate lifted world segment. Run `go test -count=1 -v ./rendering/gi/charts -run '^TestVisiblePrimitiveDemand$'` with the saved inputs.

| Scene | Global bin indices | Peak occupied | Peak with exceptions | Blocked links / audited |
|---|---:|---:|---:|---:|
| Gallery | 32,996 | 1,734 | 2,880 at 123 | 0 / 25,757,869 |
| Textured | 33,828 | 1,981 | 2,902 at 123 | 0 / 25,751,635 |
| Nocturne | 173,300 | 11,953 | 28,748 at 61 | 0 / 16,650,867 |

All 84 public poses fit the active sample allocation. Global indices are separate metadata and need explicit pricing. Tick 12 Nocturne paid for 10,748 contact exceptions, 4,590 uncertain pairs and one over-radius pixel. The CPU uses unquantized selection costs. Shader score precision and contact margins may increase demand. A single value over a large cell may cause discontinuities. Verify with the actual moving game.

## Reproduce

Use the [saved projects](general.md#saved-fixtures) in `.cache/gi-general-textured` and `.cache/gi-general-nocturne`. The textured project's `Content` must contain Stone, Glaze and Finish PNGs. From the repository root in PowerShell, export the inputs once, then run the [CPU tests](../../../../src/rendering/gi/charts/visible_tour_test.go).

```powershell
python -B tools/gi-production/verify/chartcheck.py
$env:KAIJU_GI_CHART_INPUT="$PWD\.cache\gi-chartcheck"
$env:KAIJU_GI_VISIBLE_REF="1"
$env:GOMAXPROCS="2"
Set-Location src
go test -count=1 -v ./rendering/gi/charts -run '^TestVisible'
$env:KAIJU_GI_VISIBLE_FULL="1"
go test -count=1 -v ./rendering/gi/charts -run '^TestVisible(Camera|Tour)$'
```

The public [tour](../../../../tools/gi-production/gameplay/tour.go) covers ticks 10–372 at 1280 × 720. Eye, view, projection and lamp digests match the saved `gi-bare3-<scene>-duo.json` controls, including the three repeated poses. Gallery uses the 23 unchanged room placements from the textured export. The textured run adds stock and Studio ceramic instances. Nocturne uses all 14 placements with vertex paint. Field of view is 60° in Gallery and textured, 55° in Nocturne. No held-out poses were used.

## Capacity and isolation

Using 8 × 8 tiles required 35,572 tile/face pairs in idle Nocturne. At 16 × 16, each view groups pixels by placement and original triangle, chooses a covered pixel near the group centroid and splits at finite contacts. Raw counts cover all 363 ticks per scene. The 24 extreme and cut poses matched reference pixel owners and FP64 depths, including a forced 10 → 213 → 370 jump. Zero of 19,519,856 accepted lifted segments were blocked. Anchor distances still reached 88 cm.

The [detail check](../../../../src/rendering/gi/charts/visible_detail_test.go) caps distance at 25 cm. It isolates pixels inside ambiguous or coplanar counterpart triangles expanded by 10 µm plus a scale allowance, and rejects segments entering those regions. It covers the 28 predeclared public ticks plus distinct full-tour extrema. No blocked segments or missing assignments across 80,841,228 hits and 79,890,166 lifted rays.

| Scene | Faces | Raw peak | Peak before distance limit, audited | Detail poses | Detail peak @ tick | Max sites per tile |
|---|---:|---:|---:|---:|---:|---:|
| Gallery | 276 | 4,722 | 4,735 | 33 | 4,858 @ 129 | 11 |
| Textured | 916 | 5,933 | 5,941 | 33 | 6,055 @ 62 | 18 |
| Nocturne | 36,308 | 18,961 | 19,332 | 32 | 24,173 @ 10 | 256 |

Assuming one in-place R32 owner/index, D32 depth and 48 + 8 bytes per site, the sampled peak costs **8,726,488 bytes**. Reserving all sites costs 9,207,808 bytes. Geometry, contact data, hidden donors, scratch, overlapping frame lifetimes and driver overhead are additional. CPU test duration cannot price another raster pass or the worst fully split tile.

Thin walls, disconnected arms and the U-shaped courtyard preserved separation. The forced single-tile emitter retained all 60 sealed and 120 open positives with exact blackout and no leaks. **Both states missed the error screen.** Sealed absolute error / brightness went from 30.00% / 76.91% to 17.71% / 82.67%. Open went from 30.31% / 84.51% to 15.64% / 98.04%.

## First-bounce spatial error

The [coarse comparison](../../../../src/rendering/gi/charts/visible_error_test.go) divides each of 28 views into an 8 × 6 grid and samples one foreground pixel per occupied cell, weighted by coverage. Trace 4,096 cosine-weighted directions each at the pixel and its assigned anchor. Apply the original pixel's diffuse reflectance to both. Linear indirect luminance uses geometric normals, original paint, UVs, saved maps and authored material factors. It excludes normal maps, specular, post and later bounces. All nine blackouts were zero.

| Scene | Pixel pairs | Aggregate normalized absolute error | Brightness | Lit views missing [screen](../ACCEPTANCE.md#judging-quality) |
|---|---:|---:|---:|---:|
| Gallery | 1,344 | 0.952% | 100.147% | 0/25 |
| Textured | 1,344 | 1.056% | 100.178% | 0/25 |
| Nocturne | 971 | 9.284% | 96.649% | **11/25** |

The [dense repeat](../../../../src/rendering/gi/charts/visible_paired_test.go) kept the same layout. Each of six seeds used 300 equal foreground-rank strata and 8,192 matched ray directions per pair. All 240 original-position spot checks matched [chartref](../../../../src/rendering/gi/chartref/evaluate.go) exactly. Intervals are approximate 95% Student t half-widths across seeds, excluding systematic bias.

| Nocturne tick | Foreground pixels | Coarse error / brightness | Dense error | Dense brightness | Weighted ray standard error, paired / independent |
|---|---:|---:|---:|---:|---:|
| 12 and 372, identical | 741,804 | 22.708% / 90.038% | 7.203 ± 2.629% | 98.530 ± 2.747% | 1.382% / 1.868% |
| 121 | 754,261 | 11.695% / 91.080% | 5.832 ± 1.858% | 100.338 ± 1.050% | 1.115% / 1.533% |
| 214 | 3,922 | 26.009% / 75.220% | 3.464 ± 0.355% | 99.891 ± 0.251% | 3.590% / 6.359% |

Tick 214 had only two occupied coarse strata and mean foreground luminance 0.00203. Its dense error is comparable to ray uncertainty. At tick 12 one seed still measured 93.586% brightness. Seven coarse misses lack dense repeats. Per-direction first-hit luminance variance at tick 12 was 0.000890 at the receiver and 0.000886 at the anchor, falling to 0.000366 for their paired difference.

## Proximity split rejected

At tick 12 the 10.11% of area where over 10% of rays changed first-hit placement accounted for 52.13% of error. Distances over 10 cm captured only 8.45%. The [proximity test](../../../../src/rendering/gi/charts/visible_near_test.go) cast up to eight fixed cosine-weighted rays per shared anchor, stopping once two hits within 25 cm were certain or impossible. Two hits added the farthest covered member as a second anchor. Closer members still had to pass every visibility guard.

The sealed emitter used 155 short rays, 33 splits and 67 sites. Error / brightness at 16,384 directions improved to 5.39% / 94.99%. Six independent seeds at 65,536 directions gave 5.362 ± 0.022% / 95.029 ± 0.028%. The open emitter sits 75 cm above an empty floor. All 133 short rays missed, leaving 31 sites and **15.684 ± 0.032% error**, above 15%, at 98.081 ± 0.049% brightness. Positives, blackout and isolation passed. This failure ended the comparison before the public sweep. Reproduce with `KAIJU_GI_VISIBLE_REF=1` and `-run '^TestVisibleNear(Proof|Confidence)$'`.

## Two-endpoint ramp

For groups extending over 8 cm from their original anchor, [interpolate](../../../../src/rendering/gi/charts/visible_ramp_test.go) between covered pixels at opposite extremes of the widest world axis. Each contributing endpoint must satisfy the same primitive, 25 cm, contact and uncertainty guards. A failed check keeps the original anchor. Count each used endpoint and retained anchor once. No proximity rays. Reproduce with the environment above and `go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleRamp'`.

Six seeds at 65,536 directions gave **0.812 ± 0.029% error and 100.447 ± 0.024% brightness sealed**, **3.582 ± 0.020% and 101.460 ± 0.026% open**. The five phases used 64 and 63 sites respectively. All 60 sealed and 120 open positives survived. Blackout, thin walls, disconnected arms and courtyard isolation passed.

| Scene | Peak sites @ tick | Max additional sites per frame | 28-view coarse error / brightness | Lit misses |
|---|---:|---:|---:|---:|
| Gallery | 8,699 @ 11 | 3,997 | 0.742% / 100.027% | 0/25 |
| Textured | 9,468 @ 357 | 3,636 | 0.866% / 99.990% | 0/25 |
| Nocturne | 30,904 @ 16 | 6,765 | 8.705% / 99.570% | **8/25** |

Across the same 98 capacity poses, 297,048 ramps added 360,507 sites and 5,371,335 finite contact tests. There were 40,104,816 blended pixels and 3,685,653 fallbacks. All 81,173,238 additional lifted audit rays were clear. Two 16-bit site IDs, one FP32 weight and D32 depth plus 56 bytes per site require **12,789,824 bytes** at the observed peak, 12,894,208 at capacity, with the same exclusions as above.

The original constant missed ticks 10–12, 121, 123, 181, 213, 214 and 370–372. The ramp still missed 121, 123, 181, 213 and 214 and added 31, 211 and 271. All nine blackouts were exact. Repeat the union at 200 foreground strata per seed to allow three world queries per sample under the same ray cap. Six seeds with 8,192 shared directions produced mean errors 3.131–7.416% and brightness 99.606–100.706%. All approximate 95% intervals fell within the screen. All 588 original-position checks matched chartref, and the three returns repeated exactly.

Worst dense error was 7.416 ± 1.744% at 12 and 372. Tick 213's two coarse strata gave 53.449% error and 153.449% brightness. Dense estimates over 4,025 foreground pixels were 3.131 ± 0.167% and 100.174 ± 0.323%, with paired ray uncertainty of 3.553%. Treat that near-dark result cautiously. The next check must price actual GPU coverage, endpoint evaluation and reconstruction alongside hidden donors. Any missed positive, cross-contact contribution, overrun or verified quality or frame-budget miss blocks promotion.
