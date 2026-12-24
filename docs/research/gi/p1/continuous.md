# Continuous receiver weights

**The corrected rule passes the CPU safety and improvement checks on these inputs.** It still misses nearly 30% of the light on the floor beside Control. The display estimate for the main floor edge is three codes in calibrated U5. The two-code requirement applies to the regular game and still needs an actual capture. No general geometry or performance verdict follows.

## Frozen CPU screen · 2026-12-24 UTC

Use the [U5 samples and walks](unity-walks.md), [archived fields](resume-contacts.zip) and [three reported transitions](contact-audit.md) on the `dd381ee5d` checkout. Keep the captured direct light, geometry, material response, available RGB taps, sample selection and 16-order reference unchanged. Compare the original interpolation, the rejected per-cell mask and two continuous variants on CPU. No new renderer, device, timing or visual verdict. Do not alter the archived controls.

* For each chart vertex classify the actual inset, lifted sample origin against every other closed box. A vertex buried or touching another solid loses weight. Use one decision across all adjacent microtriangles and the matching vertices on both sides of the coplanar quad diagonal. Treat either buried diagonal copy as buried.
* Let d be the total ordinary weight at buried vertices and s the weight eligible to receive a boost. Start from the ordinary three weights. Multiply each buried weight by 1−s/max(s,0.25) and each eligible weight by 1+d/max(s,0.25). Other weights stay unchanged. The fixed 25% transition limits the maximum gain and returns continuously to the ordinary weights at zero support. Each vertex's state is independent of the querying triangle.
* A allows all unburied vertices to gain. Reject any boost to a tap whose segment from an exposed receiver crosses a foreign solid. If A misses, test one correction B. Allow boosts only when the existing convex plane test permits that vertex in every incident microtriangle on both sides of each shared chart edge. A fully unsupported incident triangle vetoes a boost at all three vertices. Leave unburied ineligible weights unchanged. Require nonnegative weights summing to one with no newly positive taps. Test weight increases above 10⁻¹², including existing opposite-side taps. Report pre-existing crossings separately.
* Use independent segment checks on all 28 U5 sample sets, plus a planar unit cell cut by 1 mm dividers with and without a buried vertex, straddling bright and dark sides. Sample exposed positions inside these cells and both incident sides of a shared edge. Check all chart cells and exact common-edge limits. Test the two floor pairs and the Plinth pair from the audit as separate one-pixel diagnostics. A display estimate cannot verify the regular game.
* Require smaller normalized Y error than original in both reliable groups and both contact groups. Report energy, changed support, coverage, storage at two bits per lattice site and exact black controls. Reject any new through-wall boost or discontinuity regardless of the scores. Require the recorded floor wedge to differ by at most two codes in a paired production capture before acceptance. The remaining renderer checks in [CURRENT](../CURRENT.md) are unchanged.

The file before measurement had SHA-256 `df15bdbb7609dc8e217b251adab2aaedecf5b8f66583b16ff89b1080b47b4332`. I wrote the U5 tracer, first CPU mask and this diagnostic. The [earlier visual audit](contact-audit.md) found the transitions independently.

## What failed

**Reject A.** The thin-wall fixture uses two triangles on a unit square, a 1 mm wall between x = 0.4995 and 0.5005, and a solid covering one corner. On a 100 × 100 grid, 9,975 positions were exposed. Redistributing the covered corner's weight boosted 4,925 taps through the divider. The maximum weight increase was 0.735. No new vertex became positive, yet an existing wrong-side contribution gained energy. With the wall or corner alone, no through-wall increase occurred. The test compares individual coefficients, equivalent to illuminating each offending source independently and leaving the rest black.

**Reject the incomplete implementation of B.** A seam sample can carry the mean of two different transport origins. Requiring each diagonal copy to pass its own incident cells misses a segment to the other copy. In the VaultFloor triangle with taps 4457, 4456 and 4450, original weights (0.98, 0.01, 0.01) became (0.9016, 0.0492, 0.0492). The sample at (5.195, 0, −0.02) has an unobstructed path to 4450, yet the path to its twin 4489 at about (5.204975, 0, −1) crosses 0.38878 m of Control. Testing the U5 sample pixels alone missed this. Testing the whole chart caught it.

**Correction.** Recompute each cell's plane test twice. Keep the chart points fixed and substitute the opposite transport origin for every diagonal tap on the second pass. Union both sets of rejected bits before reducing over every cell incident to the shared vertex. The original classification reproduced all 8,088 saved masks in each geometry. The second test removed permission to boost sites 4450, 4452, 4489 and 4498 in both. The curve and 25% transition were unchanged.

I separately bounded possible [padding destinations](../../../../src/rendering/gi/incident/padding.go). A destination must be interior at subdivision level ≥7 with every integer barycentric coordinate ≥2. At that point shifted by four geometry epsilons along the normal, a foreign solid must contain it. I expanded the boxes by one epsilon for this audit and ignored the remaining exclusions. All 37 potential destinations in each pose were already buried. Their weights can only stay unchanged or decrease, including when the stored color came from a neighbor. Other geometry needs the actual source chain or a fresh proof before allowing gains.

## Checks on the corrected rule

Every retained tap with increased weight must share an exterior half-space with the entire relevant visible portion of each incident cell for each foreign convex solid. The mask test first accepts an exterior plane separating all chart points and origins. Otherwise, a boosted origin must be outside all planes through which any point of that cell might be exposed. This handles a thin slab with two possible exits by withholding the increase. At zero eligible support, all three original weights survive.

The two geometric states each contain 6,228 sites including 774 diagonal pairs. There were 666 buried sites and 5,266 eligible sites when sealed, 576 and 5,458 when open. Seven positions on each of 10,860 shared edges in each state had exactly matching common weights. All 19 archived lighting fields had equal RGB at the paired diagonal sites. The fade tends continuously to ordinary interpolation and preserves unit weight. It cannot remove existing leaks by itself.

I sampled each cell at its centroid and the three permutations of (0.98, 0.01, 0.01). I excluded starting points inside or touching foreign solids, then intersected segments to both potential origins with each open box interior. A crossing counts once per receiver and tap even if both segments cross.

| Geometry | Exposed positions | Existing positive crossings | Boosts in cell mask | Boosts in A | Boosts in incomplete B | Boosts in corrected B |
|---|---:|---:|---:|---:|---:|---:|
| Sealed | 29,284 | 1,287 | 1 | 18 | 1 | 0 |
| Open | 29,681 | 910 | 1 | 18 | 1 | 0 |

Using only the nominal origins missed one crossing per state and gave 17 boosts for A. The corrected rule also gave zero increases on all three independent divider and corner cases. All eight dark U5 views stayed exactly black in added light. Of 26,243 sampled records, the original interpolation had 1,529 positive crossing taps. The correction changed weights in 712 records and increased none of those crossing weights. These are geometry risks. Some donor values are zero.

## Error and display

The table compares CPU predictions on the archived fields. Each entry is normalized absolute Y error / energy. The 34 floor points and 56 West points use the previously recorded local groups from door 41 and tour 221.

| Set | Original | Rejected cell mask | Rejected A | Incomplete B | Corrected B |
|---|---:|---:|---:|---:|---:|
| Reliable tour, 11,404 | 3.62% / 98.71% | 3.22% / 99.35% | 3.19% / 99.36% | 3.23% / 99.30% | 3.23% / 99.30% |
| Reliable open, 6,498 | 5.97% / 96.81% | 3.53% / 99.58% | 3.32% / 99.71% | 3.91% / 98.98% | 4.51% / 98.31% |
| VaultFloor | 60.28% / 39.72% | 5.47% / 101.16% | 9.09% / 94.51% | 13.42% / 89.35% | 30.35% / 70.49% |
| West | 28.56% / 71.65% | 8.51% / 104.66% | 7.82% / 105.80% | 9.25% / 102.87% | 9.25% / 102.87% |

The worst corrected view errors were 3.96% touring and 4.51% open. Of the reliable tour points, 143 improved and 18 worsened. The open samples include six repeats and had 294 improvements and no regressions. Four West points worsened, while 23 floor points improved and the rest were unchanged. The corrected floor result still misses both local quality screens.

The [replay](../../../../tools/gi-production/verify/comparison/unity/continuous.py) uses six saved half-float off values checked against the U5 full-resolution frame digests. It applies the [ACES and sRGB functions](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/kaiju.glsl) at unit exposure to the sum of off and predicted added RGB. It omits other passes and intermediate precision changes.

| Adjacent pixels | Corrected added Y | Estimated max U5 code gap before / cell mask / corrected |
|---|---|---:|
| Door 41 (523,621) → (523,622) | 0.004783 → 0.003464 | 0 / 94 / 3 |
| Door 41 (523,635) → (524,635) | 0.007739 → 0.008465 | 1 / 90 / 1 |
| Tour 160 (1030,495) → (1031,495) | 0.066115 → 0.066608 | 0 / 37 / 0 |

The main edge is no longer a mathematical discontinuity. Its remaining slope may still exceed the ordinary two-code limit. Inspect the actual regular and U5 captures and both full sequences. The CPU comparison cannot validate selection eligibility, unrelated coverage or presentation.

## Replay

Use the repository root, Python 3.14.3, NumPy 2.5.4 and Pillow 13.0.0. The second command also verifies the six retained off values when the full U5 planes are available.

```powershell
python -B tools/gi-production/verify/comparison/unity/continuous.py
python -B tools/gi-production/verify/comparison/unity/continuous.py --linear .cache/gi-match-light-images
```

The [input field archive](resume-contacts.zip) SHA-256 is `aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62`. Two bits per site, bit zero buried and bit one eligible, take 390 little-endian words (1,560 bytes) including trailing zeros per state. This is a storage estimate before any address tables, scratch, copies or residency. Packed SHA-256 values are `93c1555088de6ca64325d444d49eec5deb93278d0d6a54dd0b0ba11a9a987110` sealed and `0f5e83b5834d0bcdaf2418997d1a152b655752c8fd937524bce5552b39e74897` open.
