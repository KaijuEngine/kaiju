# Gallery glossy reference and CPU work counts

## Visibility-aware rectangle partitions

The [new CPU comparison](../../../../tools/gi-production/verify/glossy/partition.txt) recovered all 24 moving trials with positive panel reference, up from zero with whole-face guidance. It also found all 72 fixed and eight previously held-out positives. No trial with zero panel reference added a positive. These are existing cases, so they no longer supply independent unseen trajectories.

Run `python -B tools/gi-production/verify/glossy/run.py --partition --check` and then `--partition` without the check flag. The guide splits candidate faces at projected blocker boundaries, up to 16 × 16 cells each. Cell centers estimate visibility from the lamp and receiver. The sampler uses the retained cells' probability masses and solid angles in the mixture. Actual proposals still trace to the first hit and test visibility to the lamp. Tests check boundary handling, overlapping proposals, unequal masses and the GGX limit.

| Set | Normalized absolute luminance error | Mean brightness ratio | Panel misses |
|---|---:|---:|---:|
| Original | 6.087% | 1.02169 | 0/96 |
| Fixed | 5.096% | 1.02998 | 0/72 |
| Moving | 15.259% | 0.94505 | 0/24 |
| Earlier held out | 6.887% | 0.98260 | 0/8 |

The moving subset remains dim and exceeds the initial diffuse error screen. No glossy limits are approved. The original 6,912 proposals required 275,544 auxiliary receiver rays, 101,208 lamp rays and 5,873,160 auxiliary box tests. A guide used 131,208 bytes before candidate and cut scratch. The 32 final proposals alone would severely understate cost. There is no evidence of equal-time superiority or a real-time glossy implementation.

## Earlier controls

**The 32-direction control missed the hidden reflector in 45 of 72 trials.** It also produced 6.58% normalized luminance error across the tested points. A total energy metric alone can hide missing directional information, especially on polished surfaces where a particular reflector contributes little. These results characterize a reference and a sampling control. Glossy targets remain subject to owner review.

## Reproduce

Run from the repository root with Python and the engine Go toolchain. The [driver](../../../../tools/gi-production/verify/glossy/run.py) builds temporary sources under the engine module's Go environment. The first command checks the BRDF and scene hashes. The second also runs the full controls.

```powershell
python -B tools/gi-production/verify/glossy/run.py --check
python -B tools/gi-production/verify/glossy/run.py
```

The [recorded run](../../../../tools/gi-production/verify/glossy/reference.txt) includes the input, material and geometry hashes, each point's direct specular luminance, indirect RGB, reflector component, convergence and single-update errors. It used the desktop CPU and the working tree based on `853204c7b`. No game assets or renderer settings changed.

## What the test measures

The [reference](../../../../tools/gi-production/verify/glossy/paths.go) follows one path from an opaque horizontal floor to a directly lit donor. It reconstructs the authored Gallery boxes independently in FP64, checks the first hit and the segment to the moving point light, and evaluates both donor lobes. The receiver integrates just the glossy lobe. It samples GGX half vectors with density D(h) times N·h, accounting for the reflection Jacobian 4 V·h. Misses and invalid directions contribute zero. No diffuse atlas or previous frame enters the result.

The CPU port follows [Kaiju's direct PBR](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_lighting.glsl) for correlated Smith visibility, GGX, Schlick Fresnel and attenuation. The [checks](../../../../tools/gi-production/verify/glossy/glossy.go) reproduce analytic dielectric and metal responses and the unit roughness, unit Fresnel normal-view white furnace result of 1 − ln 2. At oblique incidence the sampled RGB differed by 0.0000064 in Euclidean distance from direct hemisphere quadrature. The primary direct specular term remained identical before and after the indirect calculation. The shader and existing environment response remain untouched. In-game composition, reflection fallback overlap and disabled-path pixel parity still need testing.

The fixed view holds the camera at frame 1 and moves the lamp through frames 1, 46 and 101. The floor point (−1.9, 0, 1.25) is visible. The full Vermilion box is outside the left frustum. A separate moving-camera test uses (0.3, 0, −1.6) with the same three lamp positions. The sealed vault and lamp blackout returned zero for all materials and budgets. The polished test overrides receiver roughness to 0.18. The authored floor uses textured Limestone at 0.72 in the atrium and Plaster at 0.86 in the vault. The metal test substitutes the Gunmetal receiver response at 0.24 roughness and metallic 1. These substitutions are local to the integrator.

| Fixed-view receiver | Glossy Y at frame 1 | Frame 46 | Frame 101 | Vermilion Y at frame 1 | Direct specular Y at frame 1 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Polished | 0.009529 | 0.004340 | 0.013010 | 0.0000119 | 0.000145 |
| Limestone | 0.009426 | 0.006076 | 0.011122 | 0.0010381 | 0.014082 |
| Gunmetal | 0.082045 | 0.038122 | 0.111219 | 0.0005351 | 0.007375 |

## Single-update control

The fine reference uses eight independently jittered 128 × 128 batches. Peak absolute Y change from 64 × 64 was 0.0002111 and peak standard error across fine batches was 0.00005201. These are empirical convergence indicators. They do not bound the error of each small reflector contribution.

The low-count control uses FP32 TinyBVH Wide8 on 276 triangles, a 0.00001 m normal offset and a rotated golden-angle sequence. Both estimators share the BRDF, material reconstruction and half-vector mapping. The geometry queries and direction sequences differ. BVH storage alone was 36,188 bytes. Each count below covers 27 lamp-on cases including the sealed vault, each with eight rotations. Nine blackout cases short-circuit. Errors use each rotation independently, summing absolute Y error divided by summed reference Y across trials. A missing reflector means zero Vermilion contribution on a fixed-view trial with positive reference contribution.

| Directions per point | Proposals | Nearest queries | Shadow queries | Lit donors | Normalized error | Worst absolute Y | Missing reflector |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 216 | 186 | 183 | 89 | 39.57% | 0.059642 | 66/72 |
| 8 | 1,728 | 1,507 | 1,431 | 657 | 11.58% | 0.016600 | 60/72 |
| 32 | 6,912 | 5,992 | 5,674 | 2,552 | 6.58% | 0.008606 | 45/72 |

These are CPU operation counts on selected points. They exclude rasterization, temporal reconstruction, cache maintenance, dynamic geometry and presentation. There is no frame-time estimate, device qualification or production glossy implementation here. A future integrated test must preserve primary specular, account for any overlapping environment paths, and measure the glossy increment over diffuse and the combined increment over off during motion.

## One guided comparison at 32 proposals

**Keep the guided version as a diagnostic.** It found the hidden reflector on every fixed-view trial. The complete original set had higher error, the largest absolute error doubled and the host CPU spent 56% more time per point. Held-out results still contain six reflector misses. This test sets no glossy target and makes no production recommendation beyond retaining the control.

```powershell
python -B tools/gi-production/verify/glossy/run.py --guided --check
python -B tools/gi-production/verify/glossy/run.py --guided
```

The [recorded comparison](../../../../tools/gi-production/verify/glossy/guided.txt) reproduced all 46 lines of the original reference output. The [comparison harness](../../../../tools/gi-production/verify/glossy/comparison.go) repeated each estimator to check determinism, counted single updates separately and checked the old 32-path totals exactly. The sealed and blackout cases stayed black. For the held-out set it used the two pre-existing horizontal floor probes from [the independent suite](../../../../tools/gi-production/verify/truth/main.go), Tile-near at tick 64 and Tile-step at tick 110, each with all three receiver finishes. These are additional locations in the same Gallery, with no separate scene or trajectory custody.

The [guide](../../../../tools/gi-production/verify/glossy/guide.go) ranks receiver-facing box faces by the unshadowed diffuse luminance at the center times area, both projected cosines and inverse squared distance. It checks at most three faces per other box. It takes one uniform area proposal from each of the eight highest positive scores and spends the remaining budget on GGX. A fixed seed per rotation determines the shifts and area coordinates. The proposal code never reads reflector identity or reference values. It has no persistent history. Scene scanning scales with the number of boxes.

The original and guided estimators use the same triangle queries and shade both donor lobes. Only the guide uses diffuse response alone. Each surviving direction uses the actual nearest surface, even if it blocks a proposed face. The balance denominator adds the GGX proposal count times D(h) N·h / (4 V·h) and the densities of all selected faces intersected by that direction. Each area density is squared distance divided by area and absolute donor cosine. Overlapping proposals behind a blocker remain in this sum. Visibility to the lamp is checked at the actual donor. The mathematical checks cover zero-guide equivalence, off-rectangle directions and overlapping densities. The deterministic quadrature can still exhibit bias.

| Set | Arm | Normalized Y error | Worst absolute Y | Mean Y / reference | Reflector misses |
|---|---|---:|---:|---:|---:|
| Original | GGX | 6.578% | 0.008606 | 0.9773 | 68/96 |
| Original | Guided | 7.791% | 0.017395 | 1.0203 | 24/96 |
| Fixed subset | GGX | 4.978% | 0.008606 | 0.9887 | 45/72 |
| Fixed subset | Guided | 6.610% | 0.017395 | 1.0205 | 0/72 |
| Held out | GGX | 18.318% | 0.003920 | 0.9644 | 8/8 |
| Held out | Guided | 11.711% | 0.003447 | 1.0142 | 6/8 |

The original set here counts every rotation with positive reference panel energy, including 24 moving-view trials outside the fixed subset. All 24 of those still missed in the challenger. The fixed subset's summed panel absolute error fell from 0.004614 to 0.002612. On the held-out set it rose from 0.00002131 to 0.00004816. Only Tile-step with authored roughness had a positive held-out panel estimate in the fine reference. The guide found small positive panel contributions for the two other Tile-step finishes even though both reference resolutions gave zero. A zero sample count does not prove absence of a narrow path. Tile-step Gunmetal also had a coarse-to-fine Y drift of −0.000111 against a fine total of 0.001152. Additional reference precision would be necessary to adjudicate these cases.

| Original 6,912 proposals | Below horizon or invalid | Nearest | To lamp | Lit donor | Nearest without lit donor |
|---|---:|---:|---:|---:|---:|
| GGX | 920 | 5,992 | 5,674 | 2,552 | 3,440 |
| Guided | 678 | 6,234 | 5,505 | 2,787 | 3,447 |

### Host cost and memory

On Windows amd64, Ryzen 9 5950X, one Go worker, each warmed block covered the 33 non-blackout point and finish cases including the sealed controls, eight rotations and four repeats. Twelve alternating AB/BA pairs each contained 1,056 updates per arm. Median block mean was 20.42 µs per point for GGX and 31.81 µs guided. Observed block means ranged from 19.46 to 21.37 µs and 30.94 to 34.33 µs respectively. Rebuilding the guide on every update, direction generation, density evaluation, traversal, shadows, shading and a checksum are included. No other device load was controlled. No frame time or mobile extrapolation follows.

Both arms use the same 36,188 bytes of BVH arrays, 296-byte BVH header and 9,936 bytes of borrowed vertices. The extra local guide occupies 520 bytes per active solver, including its fixed eight-entry capacity. It has zero retained bytes. A separate warm process heap counter sample measured 16,896 bytes allocated across 1,056 updates in each arm. Allocation volume excludes stack use. This accounting omits common scene and texture storage, reference data, builder scratch, runtime overhead and renderer resources. It is not a peak memory measurement.


## Donor reuse after the partition comparison

From `tools/gi-production/verify/glossy`, run `python -B run.py --donors --check` and `python -B run.py --donors`. Repeat with `--diverse` instead of `--donors`. The [first guide](../../../../tools/gi-production/verify/glossy/donors.txt) discarded all linked panel samples. The [audit](donor-audit.md) checks the ranking and the original 42 cases. A replay with the new command switch reproduced every original log line.

The [diversity correction](../../../../tools/gi-production/verify/glossy/diverse.txt) ranked outgoing radiance independently of quadrature weight, preferring distinct faces before filling remaining slots. Both use existing receiver links, no separate guide rays and 32 final proposals. This is a structural count, with full final ray checks. The corrected top eight retained 15 panel representatives across 33 rows. Fixed misses fell to 0/72. All 24 moving positives and 8 holdout positives still disappeared. Overall normalized Y error was 9.929% versus 6.142% for the partition guide. Authored cases including holdouts gave 16.332% versus 14.833%. Reject both rankings. The 4,096 bytes of identifiers exclude ranking scratch, metadata, geometry and lookup records, listed in the log. The separate unobserved field agreed on 261,576 RGB triples. The unchanged-light case for an unrequested site falls back to GGX until reranking. This diagnostic does not provide runtime glossy transport or a basis for accepting glossy targets.
