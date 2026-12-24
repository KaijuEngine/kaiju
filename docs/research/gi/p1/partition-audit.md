# Independent review of the glossy partition

**The recorded CPU comparison passes its diagnostic checks.** The [result](../../../../tools/gi-production/verify/glossy/partition.txt) supports further sampling research. It establishes neither equal cost nor a production glossy path.

I reviewed the [sampler](../../../../tools/gi-production/verify/glossy/partition.go) and independently summed all 42 case rows in `.cache/gi-partition.log`. The seven lines of `.cache/gi-partition-check.log` matched its prefix. After excluding partition additions, all 100 lines between the Gallery header and timing section of [the prior control](../../../../tools/gi-production/verify/glossy/guided.txt) matched exactly. The serialized Gallery digest changed from `b102e785…` to `a1cf6b17…`. Runtime material and geometry digests match. I did not establish why the serialization changed or rerun the executable.

| Set | Whole-face → partition normalized Y error | Panel misses |
|---|---:|---:|
| Original 36 cases | 7.791% → 6.087% | 24/96 → 0/96 |
| Moving subset | 18.712% → 15.259% | 24/24 → 0/24 |
| Fixed subset | 6.610% → 5.096% | 0/72 → 0/72 |
| Six earlier holdouts | 11.711% → 6.887% | 6/8 → 0/8 |

All 18 sealed and blackout cases stayed zero. No positive appeared against a zero panel reference. A sampled zero can miss a narrow path. All 24 moving positives came from three authored cases with eight rotations each. Their summed mean panel Y reached only **57.6%** of reference. Error in total glossy luminance rose in all six authored moving and fixed cases, from 11.543% to 14.189% in aggregate. Both polished holdouts also worsened.

## Inputs and weights

I found no proposal dependence on reference values, panel identity or holdout labels. The [two floor locations](../../../../tools/gi-production/verify/glossy/comparison.go) were already published. Blind tuning cannot be inferred. Cell selection uses the reference harness's FP64 box intersection routine on scene geometry. The [final paths](../../../../tools/gi-production/verify/glossy/paths.go) independently test first hit and lamp occlusion in the triangle BVH.

Cell selection uses normalized mass and remaps the residual within the selected cell. The denominator sums each face's mass-weighted solid-angle density, including overlaps, plus the remaining GGX count times its reflected-direction density. At least 24 GGX slots remain. Rejected paths stay in the count. The fixed radial strata can still bias this quadrature.

## Cost and a bounded follow-up

Across 216 original builds, 11,930 final BVH queries accompanied 376,752 auxiliary visibility segments, 5,873,160 box tests and 1,424,205 cell density tests. The guide dropped 10,656 cuts at its cap. Its 131,208 bytes exclude 520 bytes of candidates and 288 bytes of cuts. These counts cannot predict phone time.

Test ranking up to eight distinct donor IDs per requested chart site from [existing diffuse links](../../../../src/rendering/gi/incident/donor.go) before propagation overwrites direct radiance. Cap at 256 sites per view, or 4,096 bytes of 16-bit IDs plus separately charged metadata. Sample the donor's containing lattice triangle with its actual area density. Share rankings across camera changes only while geometry, materials and lights match. Keep exact path checks and fall back to GGX on overflow. Require zero extra guide rays, unchanged diffuse output and a replay of the detection and error checks, including authored cases. Charge ranking, lookup, invalidation and storage to glossy.
