# Independent contact mask audit

**Reject the first private mask renderer for visual use.** The two target contacts and all 20 lit U5 views improved in aggregate. The mask also created conspicuous triangular edges on the floor beside Control. I reproduced those edges from the mask values alone. A separate loss of the selection-free combine path affects comparisons with the earlier triangle build.

## What changed on screen

I compared every 1280 × 720 RGB PNG in `gi-mask2-proof` against `gi-bary8-images`, then both arms of `gi-mask-linear` against `gi-match-light-images`. All 514 off PNGs matched byte for byte in each comparison. Each shared arm changed on the 80 open and 327 lit tour frames. The isolated arm of the regular build changed on those same 407 frames. The 71 sealed and 36 blackout frames had zero isolated RGB and shared equaled off. Tour frames 370–372 repeated 10–12 exactly. There were two distinct images in each door stream.

The regular open-door frame changed at 50,578 combined pixels and 49,797 isolated pixels. In the old combined image the floor darkened gradually around Control. The new image has a straight horizontal cut and two dark wedges. At door frame 41, pixels (523, 621) and (523, 622) are on the same VaultFloor face, 8.2 mm apart in world space. Both off values are RGB (82, 91, 98). Combined RGB changed from (89, 94, 100) and (89, 94, 101) to **(165, 146, 140) and (89, 94, 101)**. Coordinates below are zero-based from the upper left.

| Adjacent pixels on one face | Mask values | U5 old added Y | Mask predicted Y | U5 new added Y |
|---|---|---|---|---|
| Door 41, floor (523, 621) → (523, 622) | 6 → 7 | .00344 → .00346 | .06917 → .00346 | .06916 → .00346 |
| Door 41, floor (523, 635) → (524, 635) | 7 → 1 | .00773 → .00739 | .00774 → .07127 | .00773 → .07125 |
| Tour 160, Plinth (1030, 495) → (1031, 495) | 5 → 0 | .06610 → .06657 | .17760 → .06661 | .17759 → .06657 |

I selected these examples by searching the full linear captures for increased neighboring differences under nearly unchanged direct light, then checking triangle identity. They are diagnostic examples outside the registered score. The two floor edges switch to or from unsupported interpolation. The Plinth example shows that eliminating unsupported cells alone would leave a problem. The two adjacent triangles can retain different taps along their shared edge. Their normalized weights need to agree there. The sparse eight-pixel archive grid cannot resolve these exact one-pixel transitions.

## U5 reference and predictions

I read all 56 new RGBA16F planes and their U5 originals, checked finite nonnegative RGB and original hashes, and matched the old [U5 sample archive](unity-linear.zip) at rows and columns 4, 12, 20 and so on. All 28 full-size off planes matched. All five sealed and three blackout shared planes were identical to off. Blackout off was black. The six open samples are byte-identical repeats in each build.

I independently intersected camera rays with the exported triangles, reconstructed the grouped face order and barycentric coordinates, packed and decoded the mask words, and evaluated the three-tap interpolation and matte response. The sample IDs agreed with the saved [diffuse walks](unity-walks.md). I used the two-seed, 32-batch cell filters and the order-24 depth check on the order-16 reference. Error is summed absolute Y difference divided by summed reference Y. Energy is summed Y divided by summed reference Y. The prediction gap uses absolute predicted minus measured Y with the same denominator.

| Set | Count | Old measured error / energy | Predicted error / energy | New measured error / energy | Prediction gap |
|---|---:|---:|---:|---:|---:|
| Reliable tour | 11,404 | 3.617% / 98.674% | 3.221% / 99.355% | 3.218% / 99.319% | 0.0404% |
| Reliable open door | 6,498 | 5.977% / 96.775% | 3.527% / 99.580% | 3.528% / 99.543% | 0.0374% |
| VaultFloor, door 41, cell 12 | 34 | 60.290% / 39.710% | 5.474% / 101.161% | 5.462% / 101.116% | 0.0455% |
| West, tour 221, z > 4.4 | 56 | 28.581% / 71.624% | 8.510% / 104.656% | 8.482% / 104.615% | 0.0433% |

Including rejected cells gives 3.224% tour error and 3.531% open-door error. The original floor defect at (540, 644) rose from .01176 to .06940 against .07118 reference. West at (940, 92) rose from .16222 to .39587 against .42768 reference. These are linear added-light values. The regular game's lighting differs from the calibrated U5 point source.

Among 629 reliable samples with some taps removed and support left, 554 improved and 75 worsened. The repeated door pose contributes six copies. West at (924, 652) on frame 221 fell from .25191 to .19504 against a reference of .26850. The independent seed values were .26880 and .26819. Eight of the 56 West contact samples worsened. The 852 reliable fallback samples remained at 19.31% error and 80.81% energy. The per-view averages conceal both the local regressions and unsupported regions.

## Construction and packing

I rebuilt the classification for all 23 boxes from the exported mesh vertices, using separate FP32 local coordinates and translations, scene centering and the lifted, inset transport origins. Comparing the six signed axis distances independently reproduced all 8,088 microtriangle masks in each state. The slow and accelerated exports matched exactly for both masks and for all 19 level and lighting arrays. All padding nibbles were zero.

| State | Ordinary / partial / unsupported cells | Faces with stored masks | Additional packed bytes per atlas | First optimized call | Paired optimized / full median |
|---|---:|---:|---:|---:|---:|
| Sealed | 7,036 / 149 / 903 | 74 | 2,668 | 2.376 ms | 1.999 / 26.520 ms |
| Open | 7,216 / 157 / 715 | 64 | 2,256 | 2.000 ms | 1.001 / 26.018 ms |

The full CPU output is 276 × 22 words or 24,288 bytes per state. Each face gets a second address word in the packed atlas. Only faces with nonzero masks store the extra mask words. Logs agree with the packed increment on the CPU and three times that increment on the GPU. The timings are three comparison pairs per state from the standalone exporter. They exclude full scene reconstruction, shader cost, scratch peaks and device upload. The tests cover thin dividers, shared edges, invalid shells and the last level-13 nibble. The disjoint-bounds shortcut requires actual axis supports. This audit establishes the Gallery box case only. It does not inspect resident GPU memory directly.

Across the 28 views, 5,901 positive tap weights were rejected before fallback and 1,451 of 26,243 sample records fell back. I also checked strict segment intersections from reconstructed chart points to the actual inset tap origins, counting each of the 19 distinct poses once. Of 16,003 records, 737 fell back. None of 45,247 positive retained segments entered another box's open interior. **728 of 2,211 fallback segments did**, affecting 579 records. These crossings indicate geometric risk. They do not by themselves establish visible light through a wall. Zero dark controls alone cannot certify these fallback choices.

## Timing and evidence

I verified the [contact archive](resume-contacts.zip) against disk, including the exported fields, build identities, 1,542 frame digests, full linear capture hashes, 28 sampled planes and nested `blocks.zip`. The nested SHA-256 is `122e5031e2d9304a9937283a1d080bfd84ecf4eb0f206b0d14175af6ab02d743`. All 85 nested entries passed CRC. The original/off parity digest matched all 514 pairs. All 48 CSV files matched and all 36 archived status lines matched the corresponding full logs.

I rebuilt all five paired contrasts from 5,760 rows at 1280 × 720 on a GeForce RTX 4080 SUPER. Each route had three mirrored trials, with 720 pairs per contrast. Host ticks 34–153 matched GPU sequences 33–152 with no drops or pacing. Elapsed sums, trial means, interval endpoints and percentiles agreed with the scorer within 0.000001 ms.

| First private build, shared minus off | Host mean / P95 | GPU mean / P95 | Opaque mean |
|---|---:|---:|---:|
| Idle | .013800 / .0792 ms | .012954 / .014816 ms | .012918 ms |
| Tour | .702936 / .9265 ms | .013297 / .015232 ms | .013639 ms |

All 36 instrumented runs reported zero selection-free scenes in 120 frames. [Triangle R8](replay-r8.md) had 120 per run. The nested archive saves tick 60 only. I checked the final scene counters in the full local logs. The mask fragment used by both private builds has SHA-256 `ac89b9f8c6ce177874fb954bde649ec592bee3d3d21e8f17b323bd35e4ac8034`. Its sole location-1 output store still writes W = 2.0, but the two rejection comparisons generated one OpLogicalAnd (167). The private SDK's conservative output proof rejects that instruction, causing the general combine path. The paired costs above describe GI overhead under that common path. They cannot isolate incremental mask cost versus R8. Removing the redundant check for all taps rejected can restore eligibility while preserving the zero-sum fallback. That change alone cannot remove the visible seams.
