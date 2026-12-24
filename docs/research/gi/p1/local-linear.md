# Windows U5 replay of the constrained Gallery mesh

**Five integrated builds recover the two sampled contact groups. The first still fails the moving-image check.** The [full replay](local-edges.md) records 399 newly black pixels over 160 moving frames on the first build. Tour 149 at (468, 2) falls outside the 28 HDR poses. A correct sparse score cannot clear that defect on any build.

## First integrated build

This test uses the [U5 calibrated copy](unity-linear.md) with inverse-square light, atmosphere disabled and 1280 × 720 opaque linear readback. The original column uses the archived U5 Kaiju response. The prediction uses [strict fields](localfield.md) and the packed CPU chart. The capture column uses the new SDK's signed shared minus off, with RGB converted to Rec. 709 luminance after subtraction. No display transfer or negative clamping enters this comparison. Each pair is the sum of absolute luminance errors divided by the [16-order walk](unity-walks.md) reference sum, followed by the ratio of summed brightness to the same reference.

| Set | Samples | Original | Predicted | Captured |
|---|---:|---:|---:|---:|
| Lit tour, reliable cells | 11,404 | 3.617% / 98.674% | 2.303% / 99.787% | 2.303% / 99.751% |
| Open door, reliable cells | 6,498 | 5.977% / 96.775% | 2.988% / 100.436% | 2.983% / 100.399% |
| West, tour 221 | 56 | 28.581% / 71.624% | 2.501% / 99.453% | 2.503% / 99.418% |
| VaultFloor, door 41 | 34 | 60.290% / 39.710% | 4.069% / 103.145% | 4.039% / 103.100% |

All 20 lit views passed the 15% error and 95–105% brightness screen on reliable cells. Their maximum error was 2.984% and brightness ranged from 98.378% to 101.262%. Including the 91 samples excluded by the existing walk precision test gave 2.311% / 99.734% on the tour and 2.985% / 100.403% at the door. Repeated door samples use the same reference. West selects wall points with z above 4.4. The floor group selects VaultFloor in cell 12. They are diagnostic subsets and do not provide independent noise bounds.

The CPU check rebuilt packed chart IDs and barycentric weights for all 17,993 lit primaries and applied the matte material response to the strict incident field. It shares chart construction and the frozen camera masks with the predictor. The independent walk is the lighting reference. The largest per-view sum of absolute RGB disagreements divided by the predicted RGB sum was 0.0660% at tour 160. The largest channel discrepancy used 95.65% of a diagnostic allowance of max(shared, off) / 1024 plus 0.00001 at tour 221. This allows for two separately rounded half-precision values and interpolation. It measures implementation agreement on this grid only.

At the [prior wedge](star-audit.md) on door 41, added linear red at y = 675 for x = 565, 620, 660, 725, 780, 830 was 0.12946, 0.12740, 0.12586, 0.12344, 0.12539, 0.12005. The large middle dip disappeared. The old adjacent floor pair at (523, 635) and (524, 635) gave 0.132881 and 0.132889. At the **new** bench edge, x = 62, 63, 64 and y = 579 gave 0, 0.05158, 0.03075. These are extra samples from the full planes. They cannot establish surface continuity or a two-code display limit.

## Footprint correction

The second SDK moves close free sites toward the solid footprint and admits a bounded raster miss at the exposed edge. Rebuilding the packed CPU directories in the scorer matched the fixed closed and open digests for the corresponding [corrected fields](resume-snap.zip). The reliable masks, counts and direct images remain unchanged.

| Set | Predicted | Captured |
|---|---:|---:|
| Lit tour, reliable cells | 2.307% / 99.800% | 2.308% / 99.764% |
| Open door, reliable cells | 2.989% / 100.449% | 2.985% / 100.412% |
| West, tour 221 | 2.501% / 99.455% | 2.503% / 99.420% |
| VaultFloor, door 41 | 4.075% / 103.153% | 4.040% / 103.105% |

The correction slightly raised aggregate absolute error relative to the first integrated trial. The full lit set including the 91 excluded samples gave 2.315% / 99.747% on tour and 2.987% / 100.415% on door. All 20 reliable view scores passed, with brightness from 98.385% to 101.288%. The largest RGB disagreement with the corrected fields was 0.06555% per view and 93.25% of the diagnostic channel allowance.

On door 41 the added red at (63, 579) and (64, 579) converged to 0.022072 and 0.022331. The value at (62, 579) stayed zero. The tour 160 pair at x = 1030 and 1031, y = 495 changed from 0.107544 and 0.101196 to 0.105469 and 0.106079. The old y = 675 wedge samples stayed within 0.00013 of the first trial.

Across both archives' entire grids, 58,157 of 403,200 positions changed added luminance. None switched between zero and positive and none were negative. The largest absolute change was 0.043871 at tour 121 (324, 420), where the camera ray meets Plinth. Luminance fell from 0.113716 to 0.069846. This sample lies outside the walk subset, so the change alone cannot identify the more accurate value.

## Flipped interior edges

The third build retains the snapped sites and changes triangle connectivity. Rebuilding both charts from the [flipped fields](resume-flip.zip) yielded 21 closed and 19 open edge flips. The packed directories matched the recorded digests at 50,468 and 36,864 bytes. All 28 direct hashes and eight dark controls remained exact. Both off logs were identical to the previous build's.

| Set | Predicted | Captured |
|---|---:|---:|
| Lit tour, reliable cells | 2.314% / 99.837% | 2.314% / 99.802% |
| Open door, reliable cells | 2.992% / 100.470% | 2.988% / 100.432% |
| West, tour 221 | 2.501% / 99.462% | 2.501% / 99.428% |
| VaultFloor, door 41 | 4.095% / 103.180% | 4.058% / 103.138% |

The 20 reliable view scores passed. Brightness ranged from 98.438% to 101.311%. Including the previously excluded points gave 2.321% / 99.785% on the tour and 2.990% / 100.436% at the door. Relative to the footprint correction, aggregate errors rose by 0.006 and 0.003 percentage points respectively on reliable samples. The largest per-view RGB disagreement with the new predictor was 0.06458% at tour 160. The largest channel discrepancy consumed 94.69% of the allowance at tour 372.

Added red at (63, 579) and (64, 579) on door 41 measured 0.022041 and 0.022331. The old tour 160 pair gave 0.105591 and 0.106079. Comparing all 403,200 grid positions to the footprint correction found 155,450 changes in added luminance, no negative values and no transitions between positive and zero. The largest change was on Atrium at tour 60 (500, 556), from 0.061745 to 0.084306. This Limestone receiver has no matte walk score. The 28 poses also omit tour 59 and 69, which contain the disputed FootLeft gradients. The whole-motion test remains decisive there.

## Finite blocker edges

The fourth build changes the incident sample origin radius using distances to finite edges. It retains the exact flipped directory hashes. The new [field archive](resume-finite.zip) has 9,290 and 9,838 donors when sealed and open, six more in each case. The scorer requires these counts only for this build. The 28 off hashes, both off logs and all eight dark comparisons remain exact.

| Set | Predicted | Captured |
|---|---:|---:|
| Lit tour, reliable cells | 2.309% / 99.847% | 2.309% / 99.812% |
| Open door, reliable cells | 2.991% / 100.479% | 2.988% / 100.442% |
| West, tour 221 | 2.501% / 99.463% | 2.501% / 99.428% |
| VaultFloor, door 41 | 4.098% / 103.185% | 4.063% / 103.143% |

All 20 reliable views passed. Brightness ranged from 98.461% to 101.329%. All lit points gave 2.316% / 99.795% on the tour and 2.990% / 100.446% at the door. The maximum per-view RGB disagreement was 0.06447% at tour 160. The largest channel discrepancy used 93.79% of the allowance at tour 221.

For tour 10 the new archive additionally retains (762, 0) on Lintel and (763, 0) on EastPier. Reprojection verifies the object IDs and compares both captured increments to the predicted RGB. The [paired walks](local-edges.md#lintel-to-eastpier-at-tour-10) at these locations are separate from the grid. The earlier flipped pair was read from the original full planes after checking their archived hashes.

| Added luminance | Lintel | EastPier | Absolute difference |
|---|---:|---:|---:|
| Paired walk mean | 0.122162 | 0.122164 | 0.000002 |
| Flipped capture | 0.124036 | 0.096190 | 0.027846 |
| Finite prediction | 0.124071 | 0.122545 | 0.001526 |
| Finite capture | 0.124036 | 0.122537 | 0.001500 |

The remaining mismatch is larger than the walk gradient. At this tick the red incident value at EastPier slot 3338 rose from 0.225469 to 0.296011. The two Lintel slots 3478 and 3503 both moved from 0.297273 to 0.297309. The two sides still have independent interpolation support. A smaller calibrated gap cannot prove general continuity. The full display test must decide the two-code limit.

Across 403,200 grid positions, 56,745 changed added luminance versus the flipped build. None became negative or switched between zero and positive. The largest change was on EastPier at tour 361 (780, 4), from 0.102384 to 0.126608. That location is outside the walk subset.

## Publication-only boundary joins

**Reject the [first join](resume-joint.zip) at the CPU stage.** Its pair averages were correct. The remeshed transport had already changed 2,372 slots at tour 10 and 4,532 at the open door versus the finite control. Even the first 500 slots included 210 and 260 differences, respectively. See the [independent off-seam audit](local-joint-check.md).

For the correction, the [SDK cook](../../../../tools/gi-production/local_incident.py) pins the original finite transport directory, ordered vertices, levels and site routing. It reconstructs the different display directory using copy and literal ranges, without modifying the transport table. Each [boundary knot](local-joint.md) uses one previously dormant slot. After the existing seam and padding pass, that slot receives the mean of the two linearly interpolated finite edge values. It cannot supply a later knot, the rolling history or a restart.

| Charged storage in bytes | Sealed | Open |
|---|---:|---:|
| Key and transport directory | 50,500 | 36,896 |
| Exact FP32 origins encoded as byte offsets with escapes | 3,556 | 2,604 |
| Display patch | 4,868 | 6,266 |
| Map of 24 or 29 knots | 432 | 522 |
| SDK field reference | 16 | 16 |
| Total | 59,372 | 46,304 |

The 64 KiB check covers geometry and indexing per state. It excludes the ordinary transport field, build scratch, temporary decoded directory of 55,132 or 42,984 bytes and renderer allocations. The CPU overlay uses an extra eight bytes for a slice header in place of the SDK string header. No new incident rays enter the solve. Build-time visibility checks include both directions of the segments between the contributing origins and regular seam twins.

The [CPU replay](resume-display.zip) runs both temporal and full-order controls. Each lit publication reconstructs the pre-join result from unpadded scratch and compares every slot against the intended rule. The archived 19 fields additionally match every FP32 component in the earlier finite control after substituting only the computed dormant outputs. The 24 and 29 changes at keys 10 and 1041 all lie in these destinations. Blackout changes none. A separate Go test overlay reconstructed both packed tables and origins, checked every output, and rejected changed geometry or density, malformed patches, duplicate or out-of-range destinations, blocked supports and mismatched sampled reflectance. These tests cover the fixed Gallery inputs. The build-time color sample alone cannot certify equivalence of arbitrary edited materials.

### Integrated display-only result

Both off logs matched the finite build. Every direct image, dark control and reliable-view screen passed. The two original subsets retained exactly their previous scores.

| Set | Predicted | Captured |
|---|---:|---:|
| Lit tour, reliable cells | 2.303% / 99.846% | 2.303% / 99.811% |
| Open door, reliable cells | 2.993% / 100.481% | 2.989% / 100.444% |
| West, tour 221 | 2.501% / 99.463% | 2.501% / 99.428% |
| VaultFloor, door 41 | 4.098% / 103.185% | 4.063% / 103.143% |

All lit points gave 2.310% / 99.794% on the tour and 2.991% / 100.448% at the door. Reliable brightness ranged from 98.461% to 101.318%. The largest per-view RGB disagreement with the corrected predictor was 0.06448%. Peak channel disagreement used 93.79% of the allowance. Relative to finite, 6,285 of 403,200 sampled positions changed. Reprojecting these identified only the affected chart pairs of Lintel (3,224), WestPier (1,572) and EastPier (1,489). No position became negative or crossed zero. The largest absolute luminance change, 0.004311, was on WestPier at tour 120 (364, 4).

At tour 10 the archive retains two pairs of adjacent plaster samples outside the walk grid. The first pair uses the original [adjacent reference](local-edges.npz), the second the [later seam reference](local-seams.npz). Each row gives the two added luminances in increasing x order.

| Tour 10 pixels | Paired walk | Finite capture | Display prediction | Display capture |
|---|---:|---:|---:|---:|
| x = 762 and 763, y = 0 | .122162 / .122164 | .124036 / .122537 | .123350 / .123272 | .123301 / .123271 |
| x = 489 and 490, y = 72 | .163856 / .164120 | .162898 / .164571 | .163946 / .163810 | .163891 / .163813 |

The Lintel–EastPier gap decreased from .001500 to .000030 and the WestPier–Lintel gap from .001673 to .000078. Both captured gradients still have the opposite sign to the reference means. The [paired walk review](local-edges.md) found no resolved step at the latter pair. The earlier finite WestPier values were read from full planes verified against their recorded digests. The 28 poses exclude tour 294. Use the continuous display replay for its second three-code defect.

## Controls and replay

For each build the [scorer](../../../../tools/gi-production/verify/comparison/unity/localgame_score.py) checked all 56 full RGBA16F planes before subsampling at upper-left offsets (4, 4) with stride 8. All 28 off-image SHA-256 values matched U5. All three blackout and five sealed captures matched off byte for byte. Blackout RGB was zero. Both arms supplied every display marker over tour ticks 10–372 and door ticks 10–160, 1,028 in total per build. The two arms agreed on sealed and blackout ticks. Every other tick had a different display hash and a larger RGB sum, including opening and relight. The three returning tour poses repeated exactly and the door had exactly two stable states per arm. A positive image sum cannot establish positive response at every pixel.

The shared logs showed 168 directions, temporal16 on the tour and orders16 at the door, 276 faces, 6,228 sites and no skips or fallback. Status can lag the image by one submission at a door switch. The diagnostic capture branch excludes benchmark timing. The scorer rejects measurement files or markers. These runs supply no cost, thermal, mobile, arbitrary-geometry or production-material result.

The [first archive](local-linear.zip) has SHA-256 `80b2412d91d0d8a72b69ee2a44b3e4b08ddc5d6f3c063aad5e703b8aa6e3257b`. Its 61 entries are 56 aligned grids, four filtered logs and a manifest with grid and full-image hashes, peaks and extra RGB samples. Replay checks the grids and records. Rechecking every full-image pixel requires the source directory. On-disk SHA-256 values for the calibration build were `d2883faf8bd8d4d9ae95e5b13bc15c650f74d5c531276e26a4ec0378b7484fa4` for game.exe and `5912262d486b87a9470311753e970867803cee08f6aa5069be372791464418d5` for game.dat. The capture logs do not attest those binaries.

The [corrected archive](local-snap-linear.zip) uses the same 61-entry layout and has SHA-256 `4c25a729a87e0dbbdeabb345f3c55197b92f701e128695321c9698b309759d43`. On-disk calibration game.exe and game.dat hashes were `61df817ae757c56771d8b02ec990faac7f1ea8b7d46537d58ee49e10b36cbeca` and `00e37939b441d34958ea6f95a3ed6665661fc6fcc66416a803bddbacaeb972d5`.

The [flipped archive](local-flip-linear.zip) has 61 entries and SHA-256 `8fd736c11c30932f45218424b801230dc7333b2e49a4991c2061b273f8f1a1af`. On-disk calibration game.exe and game.dat hashes were `07a31cd323ee3906c0f6adf0490987afdbc4eb57ddd344c228d4fe1d6a1aa72a` and `28904cd8d477eff069d50282719cdfe6f2935afa0ab42b8f098131ef313e4da8`.

The [finite-edge archive](local-finite-linear.zip) has 61 entries and SHA-256 `3119cc82b041d333989c9a86386aa14b99c05d16a3bea7979434f68ae6cade13`. On-disk calibration game.exe and game.dat hashes were `da1f86510a1502ae8bf4cd5f3a7ff200c536da515d5d819b5f1d3368dd11fd59` and `e12f213608dde9d19c8abe55729b99af53f69464229309f02766bf3dc00a4d4f`.

The [publication-only archive](local-display-linear.zip) has 61 entries and SHA-256 `0d1d73f8e8bfb6d744cd2e4d00b4b3de245f72ac658053310132cabab22529e5`. On-disk calibration game.exe and game.dat hashes were `76522ee07818974ef27a980c9976ef1df4c339dd16765ac36297c2be60a1e523` and `71a40944f33c59e68cd8f8305fdae9c573fdec07cf7364c46fe59a0df1233044`.

Run from the repository root with the [walk dependencies](unity-walks.md) and the pinned U5, walk and corresponding field archives alongside this report.

```powershell
$score = 'tools/gi-production/verify/comparison/unity/localgame_score.py'
python -B $score --replay docs/research/gi/p1/local-linear.zip
python -B $score --snap --replay docs/research/gi/p1/local-snap-linear.zip
python -B $score --flip --replay docs/research/gi/p1/local-flip-linear.zip
python -B $score --finite --replay docs/research/gi/p1/local-finite-linear.zip
python -B $score --display-joint --replay docs/research/gi/p1/local-display-linear.zip
python -B tools/gi-production/verify/comparison/unity/test_localgame_score.py
python -B $score .cache/gi-local-linear --archive NEW.zip
python -B $score --snap .cache/gi-snap-linear --archive NEW-SNAP.zip
python -B $score --flip .cache/gi-flip-linear --archive NEW-FLIP.zip
python -B $score --finite .cache/gi-finite-linear --archive NEW-FINITE.zip
python -B $score --display-joint .cache/gi-display-linear --archive NEW-DISPLAY.zip
```

Direct collection and replay agreed for all five. The thirteen [offline tests](../../../../tools/gi-production/verify/comparison/unity/test_localgame_score.py) passed. Negative controls rejected a missing plane, a changed off hash, a changed off grid with a recomputed grid hash, lit substitutes during blackout and resealing, an incorrect lit response, timing flags and markers, a wrong state tick, a duplicate display tick, a changed sampler and skipped work. The corrected replay rejected the original archive even after relabeling its manifest. The flipped replay also rejected the relabeled earlier meshes at tour 10. The finite replay rejected the flipped field with altered donor markers and detected exchanged seam pixels outside the walk grid. The display replay rejected changes to an active source and a dormant destination.
