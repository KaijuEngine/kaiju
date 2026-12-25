# P1 · Sparse first-bounce transfer

## Conforming cells

[Native game comparison](transfer-fans-textured.mp4) at 30 fps playback. No changes to the triangles, lamp path or shadow renderer. Select the overlapping clipped cells whose four physical sample identities differ. Keep one-sided vertices at cuts and insert matching edge intersections. The normal bilinear field supplies lattice corners and a private polygon centre. The shader chooses a triangle and linearly interpolates. On degenerate projected areas it retains the original lookup. In textured and Gallery respectively 9 and 7 polygons collapse when encoded in FP32.

The textured control has 1,332 disputed cells, 3,501 convex pieces and 15,457 triangles in the lookup. 7,296 new sites at FP32 coordinates and 852,796 more interval words bring the totals to 38,874 and 5,596,971. A fresh centre per polygon as well as these vertices would require 42,375 rows. Do not exceed 40,000. Gallery 1,320 cells, 3,272 pieces and 14,157 triangles, 35,232 rows. The atlas directory regenerates after reading the original geometry and alias list. Both atlas round trips matched. The first independent tally used inexact zero-area classification and undercounted two cells in each scene. Keep the final FP64 counts.

Build the fans overlay from PLAY.md. Editor b9b3e18b. Both copies passed disk and headless validation. Textured 6/6 and Gallery 5/5 editable. Opened, validated, saved and reopened each Studio graph, restored Plaster roughness 0.86 → 0.38 → 0.86 in independent sessions. Restored hashes bc6e0013 / 807bbb52. No component or Stage edits. No new attached Play evidence. At 585,728 bytes free cleared only the full R: build cache. The first textured player 7480c317, archive c4afe91a, prepared 34127a2b reported reject_opaque. Exclude this timing. Verified the stock vertex 676b5911 SPIR-V passes location 14 to flat uint 1. Fragment 7187954b reads it, ORs 0x40000000, bitcasts to float and stores w in output 1. Added exactly this pair to the existing stock proof. First retry could not replace the earlier PNG folder. A subsequent digest-only run refused the partial JSON. Use the fresh correct-tour.json, fixed-cost directory and raw fixed-cost.log (a log tail command looked under the wrong name after collection).

Corrected c3e755da, 726/726 off and live images match, all stationary decisions valid. Diagnostic PNGs on the earlier player. Independent raw ABBA verifies +0.493852 / +0.591600 / +0.044434 ms motion mean / P95 / idle mean, GPU +0.684915, opaque +0.685435. 950,832 CPU and 26,182,256 GPU bytes reported. 0/1,200 lost positives and 98.178% relative luminance, 2.683% NMAE. At 241, 0/1,800 lost, 96.9408 ± 0.3431% luminance and 3.5049 ± 0.3664% NMAE.

**Fails continuity.** At 361 the 6,120 floor crossings include 88 linear jumps over 0.015, down from 431. The plinth remains continuous. The independent 16,384-ray check also found 65 large jumps at internal grid boundaries and 352 inside cells. At x374 y644→645 the regular field weight drops from 79% to 8%, giving 0.11169→0.06580 vs reference 0.04685→0.06151. x908 y644→645 off RGB sum +3 becomes −31 in live. Upper wall ripples worsen. 214 (800,59) and the two missing floor contacts stay black. Changing only the interior cannot correct different endpoint values on shared edges.

**Gallery.** 55788de5, archive f11e0e68, prepared e8b43bc3. All 595 off images identical. All 71 sealed diagnostic frames hash to black and all 80 open frames have positive sum 109,819,659. Normal door stalls 36.847 / 36.624 s, diagnostic 38.846 / 39.052 s. Short +0.377527 / +0.499100 / +0.031232 ms. Pedestal median 0 over 58 columns. Upper-wall ripples persist without the ceramics. At 361 x519 rows 120→121 off −2, earlier separated indirect 0, fan indirect −61, combined −22. At x521 rows 382→383 off +2, earlier indirect +1, fan indirect +57 and combined +18.

## Perimeter interpolation

Changing the interior alone cannot fix a discontinuous edge. The independent [archive](transfer.zip) includes the arithmetic-mean trial and the transition test. In the textured CPU test, 32 of 2,978 crossings from a patch to the ordinary grid differed by more than 0.015 at a common edge point. Worst difference 0.026261. Apply the same linear functional to the centre as to the positions of the polygon vertices, and reproduce the ordinary bilinear limit at every edge knot touching a regular cell in its own piece. All 2,978 tested transitions now agree to 8.6e−8. All 1,267 adjacent fan transitions agree to 3.8e−8. This does not establish continuity between arbitrary leaves. Six steep steps remain on internal grid boundaries and 16 inside cells. Check slopes and contacts separately from continuity. The resulting player keeps the full interval and site arrays including rows made redundant at the boundaries. The ring editor 841f2c02 and stock module 8de0d0d3 use the same vertex and selection output as the fan comparison. New checks limit light-cell allocation, edge and junction work, ring size and invalid offsets.

[Textured movie](transfer-ring-textured.mp4) and [Gallery movie](transfer-ring-gallery.mp4), all 363 720p poses at 30 fps playback, off / isolated / combined. Matched unlit controls. Desktop EXE, archive, geometry digests bdcb7dfb / 0c9df7ae / 34127a2b and 5f1674b7 / 0ec267fb / e8b43bc3. Studio round trips as above with all 6/6 and 5/5 editable, restored Plaster d9a80bc7 and a7181646, no scene or component edits. Both validations clean. No new attached Play verdict.

| RTX 4080 SUPER short comparison, ms | Off → live | Paired mean / P95 | Idle | GPU / opaque change | Reported CPU / GPU B |
|---|---|---|---|---|---|
| Textured | 0.434524 → 0.944874 | +0.510350 / +0.578700 | +0.037867 | +0.713207 / +0.709849 | 950,832 / 26,182,256 |
| Gallery | 0.422687 → 0.812164 | +0.389477 / +0.477300 | +0.031923 | +0.587727 / +0.589135 | 870,472 / 15,477,652 |

Independent ABBA replay, two moving pair means 0.515597/0.505103 and 0.404476/0.374478. 960 measured submissions per build including stationary, no drops. Original off parity through the prior controls, 363 and 595 images. Tour 327 positive and 36 exact blackout with immediate return. Gallery fixed lamp 63 positive and 18 equal, redraw at 19/37/55/73. Sealed 71 exact equal and isolated RGB black, open 80 gain 37,921,865 and isolated sum 109,819,005. Switches 41/81/121. Opening stalls 37.040/36.868 s in live, 36.900/38.974 s diagnostic. Restore 60.729 and 75.136 ms respectively. This is an edit failure. No sustained or peak inference.

Textured 1,200/1,200 retained, 98.105% luminance, 2.719% NMAE, 97.756% red. Both ceramics 97/97, 2.616% NMAE. Dense 241 all 1,800 positive, 96.9591 ±0.3519% luminance, 3.5203 ±0.3500% NMAE. At 361 floor cuts over 0.015 fall from 431/6,120 to 27, five erroneous by more than 0.015. No pedestal step. x373 and x908 at y644→645 now change in the direction of the reference. x860 rows 633→634 goes the wrong way, Y 0.0935→0.0746 against 0.1138→0.1164. x521 rows 382→383 is partly real, +0.0396 vs +0.0238. Upper-wall code residual RMS relative to neighbors 12 columns away drops 11.81→5.96 and 12.07→5.84. Still visible. All 691/661 earlier losses and 400/437 gains against the original isolated player persist. No change in nonzero mask vs fans. Keep ring as a visual control and close both comparisons. See both ring audits, reference, seams and 24 Go / 207 Python checks in [evidence](transfer.zip).

## Fragment ownership

Probeview editor f789c29a, player 0af400fe, archive 5a423647, stock 8571eac5, identical 34127a2b. Original stock recompilation with probe disabled retains 8de0d0d3. 6/6 editable, valid before and after, Studio Plaster restored a2c90606. 363 diagnostic frames, no timing. At 13 (895,644) and 361 (878,638) the GPU hits player face 7 but the lookup refuses it despite positive CPU bands. At 241 (471,682) and (630,661) it hits floor 6, where the independent ray found wall 56 and 39. At 214 (800,59) it refuses the key as well. All five fail before incident or material evaluation. Do not extend this result to all holes. Display processing can shift individual codes, particularly on the upper wall.

## Conditional donor experiment

TestConditionalEndpoints, 60 public samples in each of 12, 61, 124, 181, 213, 214 and 271. Grant exact receiver first hits and unshadowed lamp weights over 65,536 cosine endpoints per receiver. Order by primitive and barycentric Morton code. Stratify the weighted CDF, measure actual lamp visibility at the selected endpoints. Eight independent jitters of the same pool. Separate 65,536-ray reference. All 420 positions positive. Full pool Y errors 0.373–1.635%, no losses. Two samples give 12.210–22.197%, 148/3,360 lost. Sixteen give 4.270–7.871%, 16 lost. At 181 (778,679), public face 12041, only 43 of 22,990 positive candidates reach the source, 96.22% chance of complete loss even at 16. At 297 ns/segment and four workers the 5 ms optimistic allowance funds fewer than two two-segment draws per 17,336 sites before any other work. Reject importance before source occlusion. This is an estimator diagnosis, no device cost claim.

## Joint visibility cost

The four-child attribution already intersects visibility on both legs at the same point. Raising density with a wider bit mask repeats this mechanism. Instead, bound the demand for continuous clipping where the two segments are separately nonuniform. TestOverlapCost in the original compact 0583edd2 fixture, same placement order and public probes. Count a polygon as mixed only when actual endpoints prove different visibilities, including an interior facing blocker. Undetected slivers remain possible.

| Tick | Taps | Jointly useful pairs mixed on either leg | Mixed on both | Both by distinct stratum | Lamp mixed polygons / 65,535 | Their Y share |
|---|---|---|---|---|---|---|
| 61 | 125 | 159,256 | 44,221 | 142,685 | 3,803 | 12.92% |
| 91 | 119 | 147,266 | 41,128 | 130,880 | 3,769 | 16.50% |
| 123 | 145 | 178,398 | 52,628 | 175,489 | 3,685 | 21.75% |
| 181 | 66 | 138,485 | 43,859 | 154,585 | 3,769 | 13.25% |

Only 114–153 ns per doubly mixed stratum even at four workers and 5 ms with free selection on this small subset. Extrapolation to 17,336 sites at the observed tap densities gives 48–92 MB at 8 bytes per doubly mixed pair alone. No universal lower bound on other representations. Reject per-pair continuous clipping. The separate 181 witness has 737 jointly useful pairs, 166 mixed at the receiver, 11 at the lamp, none proven mixed on both. Fixing overlap alone would leave the sampling question.

## Camera centre and one-sided boundaries

Independent replay of the fragment probe confirmed that at 214 the display attenuates all channels. The only compatible result under a common scalar gain 0.35–1 is face 29 with branch 2. Among the 691 previously positive isolated-bounce pixels since planar sharing, 682 are on face 71 with positive incident and response before display. Nine are refused by the address calculation. A different detector finds 1,083 isolated zero gains in the combined picture. Of 1,039 outside the calibration strip, 868 have exact branch 2 and 110 more have consistent attenuated blue. See probeview-audit.

The subpixel test samples 16 first-hit directions on each of four rings. At 13, radius 1/512 pixel, 11/16 rays hit the same floor, but only two are in the centre band. At 1/16, all eight same-floor samples have a different key. A dark sliver could lie between every offset. Reject voting by nearby pixels or even nearby first hits. On the original camera raster, recompute the mathematical centre with a compensated plane solve only on a refused key. Keep both height tests. For an actual outer edge, allow a one-sided limit in a certified clear strip. The CPU clearance test removes overlapping tangential extents over the full swept height, including one-ULP intrusions and the larger lift at 20 m. At 241 the two camera rays project 5.452 and 23.453 µm outside the selected floor. Their strip limits have keys 17 and 16. At 214 the exact position lies 32.160 µm inside, rounded FP32 31.948. The same ordinary key 251 is valid on both sides of that numerical change.

First diagnostic f72cc183 / 08d83f4b, 34127a2b. Original vertex 676b5911, stock fragment 31cff190. Pre/post validation and restored Studio Plaster 19a505ca, 6/6 editable. Gains on 671 pixels across 269 powered frames, zero changes to prior positives, all five witnesses restored. Isolated zero-gain count 1,083 → 447. **Excluded from timing.** Stationary checker rejected an unrecognized opaque output, then isolated inspection also found unsupported precise arithmetic and an undefined loop value. Independent review found no general clearance proof for corrected positions re-entering ordinary leaves. Retain diagnostics and enforce a tighter admission rule. The boundary rectangle proves interior clearance, not general visibility from an arbitrary camera.

### Guarded centre

[Corrected comparison](transfer-centre2-textured.mp4), editor 38c84d18, stock 595a989b, player bd668ba4 and archive be3fec4c. Preserve 34127a2b. Validate and round-trip all six editable graphs, restored Plaster a4841f04. In the Studio proof recognize only the additional pure arithmetic signatures, explicitly initialize both loop results and eliminate early exits with undefined loop values. Verify the literal selection store, stock flags, complete bindings and all cooked materials. No exemption from the reuse check. 24 package results and 207 Python tests passed. Review selection proofs again after compiler changes.

A corrected point can only select an ordinary leaf in the certified strip. Require same-side eye, subpixel projected displacement, conditioned screen solve and the original triangle. Interior contact bands require a unique match with additional slack. The strictly guarded comparison recovers 531 pixels across 237 powered frames against ring, no prior lit value changed. Recovered both vase-base contacts and both room edges. 214 remains black. 570 isolated zero gains remain, down from 1,083. Camera-visible subpixel ownership is unproven in general. Do not use this diagnostic as a complete anti-aliasing method.

Textured off/live 0.449216 → 0.967683 ms, +0.518466 moving mean / +0.615200 paired P95, +0.059703 idle mean. GPU +0.713037, opaque +0.717482. Pair means +0.540247 and +0.496686. GPU change from ring −0.000170 ms is within launch variation. 80,608 B additional GPU address data. Headless validation does not replace final attached Stage and Play checks.

**Gallery.** [Paired movie](transfer-centre2-gallery.mp4). fc8fbdac / fea85c1e / e8b43bc3. 5/5 editable in the isolated copy, pre/post and headless clean, restored Plaster 83b9d337. All 595 off frames identical to ring. Of 301,363,200 powered pixels, 544 recovered positive bounce across 240 frames. No prior positive pixel changed. Isolated zero gains 1,123 → 599. The ceiling sample at 214 remains black. The independent ray regression now explicitly checks 7, 7, 56, 39 and 29 against raster owners 7, 7, 6, 6 and 29. All 81 lamp and 151 door live digests match ring. Sealed all zero in 71/71 isolated frames. Each of 80 open frames sums to 109,819,005 RGB codes.

Door changes appear on the first submitted frames 41, 81, 121 but open stalls 36.629 / 36.655 s, close 62.605 ms. Concurrent CPU work disqualifies diagnostic times. Matched short desktop off/live 0.427496 → 0.839214 ms, +0.411718 / +0.493000 motion mean / P95, +0.065335 idle mean. GPU +0.590608, opaque +0.592831. 870,472 / 15,501,940 B reported CPU / GPU including 24,288 B additional address data. No peak or sustained inference. Retain the guarded pair for comparison.

## Direct point shadow comparison

Independent geometric first-hit diagnostic, 5,314,763 samples over six textured views. Simulate front-facing D16 raster from actual lamp position, near 0.01 m, far 50 m and six 512² faces. Compare diffuse visibility, excluding texture normal and specular changes. Hard nearest → projected nearest → bilinear projected with 1.5 D16 codes → same with 0.55. RMSE 0.005451 / 0.005421 / 0.004450 / 0.005284. Y normalized absolute error 0.0741 / 0.0685 / 0.0947 / 0.1310 percent. Majority disagreements 16,517 / 12,117 / 11,100 / 11,846. On 225,332 stable ceramic interiors, majority false dark 969 / 300 / 220 / 276. On stable blocked fronts, original to 1.5-code bilinear gives fewer majority false positives (290 → 155) but more equivalent false light (290 → 1,134 pixels). These are sampling estimates. Assess actual player contact separately.

[Original and filtered player](transfer-pcf-textured.mp4). The first validation failed at full R: cache and succeeded after clearing the build cache. Exclude archive dbbb7782. Its Studio shaders lacked the geometric plane and the unchanged-binary check caught this before play. Corrected editor 077465a3, stock 89d8da5c, player 347241b5, archive 6078fe05, geometry 34127a2b. All six materials recompiled, 6/6 editable and valid, restored Plaster edc38259. Original ring SPIR-V still 8de0d0d3. The opt-in uses four raw comparisons in the reflected cube basis, with a plane solve per actual texel and three-way corner sharing. No new image. No GI segment change.

RTX short motion +0.512822 / +0.615800 ms, idle +0.047259 ms, GPU +0.699809. Separately mirroring the two builds with GI off gives +0.022286 GPU / +0.021398 opaque and +0.000609 host mean. With GI live, −0.019061 / −0.014867 / −0.018890 ms. Small changes in both directions, no speedup claim. The floor outline softens, while conspicuous bands remain near (400,488) on the left ceramic at 361.

Across the full textured player, 363/363 isolated PNGs match centre2. All 36 blackout equal. All 327 powered off and live frames differ as expected. At 361 adjacent row RMS summed live RGB x348:378 y543:560 falls 34.77 → 2.20, x392:418 y482:502 falls 29.09 → 10.64. At 61 x83:132 y665:681 still 15.48 from 20.48. At 25 x266:289 y607:625 RMS nearly unchanged and peak rises 62 → 72. Test the actual camera samples. The direction of all four strongest changes agrees with independent FP64 light segments. See pcf-textured-audit and point-vase in the [replay data](transfer.zip). 361 faces 408/409 have physical cosine −0.00096 to −0.00089. Of 968 fragments with a positive interpolated cosine, 460.28 equivalent pixels light incorrectly. Luminance differences within each face correlate 0.932 and 0.811 with the projected samples. They alternate between missing the ceramic and shadowing against it. 61 also includes positive grazing incidence 0.000356.

Gallery e12ea8d4 / fcc26e5f / e8b43bc3. 5/5 valid editable, restored Plaster ce6a39f4. Independent comparison with centre2. 363 identical isolated tours, 151 identical isolated door images including 71 exact black and 80 open positives. Lamp, blackout and return match. Still 599 isolated holes. Normal opening 36.586 / 36.648 s, closing 63.672 ms. Exclude diagnostic elapsed time due to concurrent compilation and audit. Short motion +0.415797 / +0.500200, idle +0.029539, GPU +0.580091 ms. Wall shadow edge adjacent-row RMS at 361 x1220:1244 y470:484 falls 9.98 → 3.35. At 135 the plinth has visible scallops. Unblocked centres (405,688) and (423,689) dim from off summed codes 469 → 337 and 437 → 375. The filter includes adjacent blockers. No contact approval. No new Stage or component edits or attached Play.

### Geometric light limit

[Shadow comparison](transfer-horizon-textured.mp4) at 30 fps. Editor 1036cff1, stock 2efbd79e, game 22bba7e6 / a9db063d, geometry 34127a2b. 6/6 editable and valid, restored Plaster 3be2d4bb. All seven modules first failed reuse on FaceForward. Permit GLSL.std.450 instruction 70 with three input values, as for Fma. Reran full shader proof successfully before archiving. Verified stock flat input 491, unsigned OR 0x40000000 and bitcast 6886 to output 486.w at location 1. Orient the true plane to the chosen lighting side and ease from zero visibility at the geometric horizon to one when its projected area reaches that of the shading normal.

**Reject for faceting.** Live adjacencies on faces 411/378 at 361..370 jump by 35–57 summed RGB codes instead of 5–7. The step stays 25–36 on 10..19. At 361 x361 y540→541, both points have clear direct segments. The step grows from 5 to 68 despite the stripe metric falling from 10.64 to 0.68. Off lost 6,212,974 pixels of summed brightness relative to projected filtering. 363 isolated frames unchanged, same 570 holes. RTX short motion +0.502195 / +0.630100, idle +0.046682 and GPU +0.704429 ms. Compared separately to centre2 GPU +0.024119 off and −0.018245 live with mixed block signs. No graphics speedup claim. Keep both controls opt-in. Do not extend the second filter to Gallery. The next direct approach must respect smooth appearance and blocker contacts at the same time.

## Geometry windows

The 181 receiver is on the thin side of a marble tile. Of 22,990 facing candidates, 22,945 lie within 25 cm. All are blocked. The remaining 45 include **43 clear**, on 17 triangles at 5.38–14.33 m. A 1 mm angular perturbation at 25 cm retains 2,612/2,752 paths. At 5 cm it retains 115. Check the source segment through every verified pair of complementary axis-aligned triangles before selecting from the candidate pool. No snapping. The independent replay grants free knowledge of actual receiver hits and rectangle occlusion. 7,994/36,308 paired triangles, zero known positive paths removed. The witness improves to 43/43. Across all seven views and 420 probes, two draws still lose 73/3,360. Sixteen lose eight, all at tick 124. At that view two draws give 15.441% Y error with a 101.506% brightness ratio. Worst stratum 168 on face 33635, positive mass only 0.838% of what survives the filter. Of 24,724 residual blockers, 22,059 are the receiver triangle itself. See conditional-paths and conditional-barriers in [evidence](transfer.zip).

The actual Windows players run an isolated survey alongside ordinary lighting. EXEs 7e04e7c8 and 92526eed, original Nocturne 17 and Gallery centre2 archives e804b857 / fea85c1e, unlit inputs 0583edd2 / e8b43bc3. Before/after and headless valid with 2/2 and 5/5 editable. No asset changes. First unflagged lamp run returned only tick 12. Use lamp-fixed with AFTERLIGHT_LAMP_CHECK=1. Independent verifier matched all 958 visible and RGB records exactly to the controls, excluding nine warm updates per launch. No timing claim. Both full and rectangle trees run in the diagnostic. Neither produces the displayed result.

Deduplicate the exact face and FP32 position. Screen by front-facing sample centre in the current frustum, choose at most 256 stratified indices and check actual visibility to the eye. Do not confuse this set with all necessary taps. For each visible centre sample 32 cosine directions and check front hits towards the actual lamp. Separately classify the actual reusable donor pool. All 276 Gallery faces pair. Nocturne across 327 powered ticks has 37,682 sampled rows, 600,912 hits including 149,492 unpaired (3.967 per row, 8.129 at 91, 1.086 at 181). Over two on 241 ticks. Even among 348,976 clear facing endpoints, 71,712 are unpaired. After exact wall filtering 47,235 additional light segments fail, leaving 658 rows that would falsely appear positive. No full-tree contradictory rejections. At 12 the separate donor pool has 32,156 facing, 8,117 pruned, 8,096 residual blocks and 15,943 clear. The remaining 24,039 lamp rays alone cost a projected 1.785 ms at 297 ns and ideal four-way scaling.

This rejects individual fallback on every unpaired first hit in this sampling policy. A paired hit still needs proof against other blockers. There is no general lower bound on alternative quadrature or sharing. Preserve the successful isolation of the narrow exit.

### Coherent lamp checks

Nocturne 090d4f6f and Gallery 30527050, same unlit data. [Raw survey and audit](transfer.zip). Both diagnostics reproduced the original 958 live images. These count real segment decisions, without changing the displayed solution. Divide each original-order stream into chunks of at most 32,768. Sort by cube face and 14-bit Morton direction from the lamp or by 10-bit-per-axis Morton world position. Original index breaks ties before any use of visibility. Two eight-byte arrays cost 524,288 B. Grant free visibility for any uniform group of eight. Charge a full traversal for each member of a mixed group.

Across 327 powered Nocturne frames, 1,002,671 sampled camera-clear centres and 12,248,636 facing endpoints. Angular and spatial order retain 4.842 and 3.510 mixed lanes per centre. Both exceed two on every lit view. Actual sampled peaks 23,472 and 18,416, below 34,672. The overrun comes from scaling to 17,336 rows, no full-stream timing inference. Gallery 5.801 and 1.680 per centre. Door open 6.142 and 2.089. Spatial order wins both Gallery streams on every view.

TestConditionalPacketOracle independently replays 60 densely sampled receivers per public pose using 65,536 exact directions. Within 32,768-entry chunks sort by original triangle then barycentric Morton, no cross-primitive packets. Even with uniform groups free, 54,650–108,189 mixed lanes for receiver-major input, 54,237–151,881 ray-major. Reject this specific mixed group policy. The mobile 26 lamp capture on physical Duo 2 matches 24 across all 162 images. Gains 53,533,190 / 0 / 53,533,190 / 56,051,374 on 19/37/55/73. Research game stopped. USB connected, battery still discharging at 11%.

## Runtime first hits

[Off, isolated and combined](transfer-hit-gallery.mp4), 363 consecutive native frames scaled for review at 30 fps. Gallery 04e65697, same fea85c1e archive as fc8fbdac. [Raw records](transfer.zip) under hit-gallery-repeat, hit-gallery-only, hit-gallery-door2-bounce, hit-gallery-cost, hit-gallery-reference and hit-audit. Disk before/after and headless Stage pass 5/5. No content edits. Build 66fa0da5 failed before capture because the module name was missing from the built-in layout registry. Added it and extended TestBuiltinComputeLayouts. The checker initially rejected runtime elapsed reports, then passed after a fresh run. Prepared loads still forbidden.

One original closest hit per cosine stratum and tap. Six words store miss or face, barycentrics and current light. No unlit link file. Evaluate original material and lifted shadow at the hit on every lamp change. The independent verifier matched 595 disabled images, all 327 powered gains, 36 exact tour blackouts, 63 positive and 18 black lamp pairs, 71 zero isolated door images and 80 open positives. Door initial / open / close / reopen builder times 1.036 / 0.960 / 1.035 / 0.963 s vs 0.056 / 36.629 / 0.063 / 36.655. Closing got substantially slower. All edit ticks current after the stall.

RTX 4080 SUPER, short 720p test, 240 measured pairs per route. Motion 0.464529 → 0.489153 ms, +0.024624 / +0.127001 mean / P95. Paired halves −0.013628 and +0.062877. GPU +0.185640 / +0.206112. Idle host +0.021722. Reported 704,248 B CPU, 29,931,168 B GPU before 3,145,728 B cube, 64 B mirror and unknown transient and retired allocations. 29,399,648 B uploaded on close, 128 B per moving update. No sustained or mobile claim.

**Reject.** Overall gain rises 0.42% while the 37,373 hidden pixels lose their red cast. Mean displayed live R−G falls from 1.33 to −0.06. Isolated spatial red SD 3.50 → 10.46. At 361 the diagonal through (865,300) steps by 13 summed codes vs one before. Strong mottling stays on the wall and bench. The independent CPU reconstruction of the same rule gets 98.60% brightness and 4.954% Y error at 48 ordinary probes. It loses 44 of 2,048 hidden positives with no address failure. Vermilion-minus-black red 31.714%, Y 31.754%, error 69.486%. At 110 and 314 each 32-direction set expects only 0.598 and 0.596 lit hits on weighted support. Giving each success its true mean energy still yields 81.99 and 81.39% vs 35.46 and 30.08% with actual lamp variation. Dense same-tap reference 99.04 and 98.78%. Neither texture nor half storage explains the loss. CPU evidence is separate from shader parity.

### Adaptive light cuts

TestVisibleCutBound, public tick 12. Starting with the earlier world-median trees, permit omitting 5% of current sampled luminance. At each pair minimize the cost of dropping all clear mass at price λ per unit, keeping one integral and paying for each blocked exception, or splitting either side. Subtract λ times the omission allowance at the root and maximize over prices. Subtract 2,048 individual exceptions once. Grant free classification and exact integration. Gallery lower bound 6,886 interactions, Nocturne 24,237, inconclusive against 30,000. One near pair carries 32.22% of Nocturne's unbounded projected point estimate. A separate sensitivity normalizes every positive row and allows 5% loss on average. Gallery requires at least 23,286 and Nocturne 197,847. Reject that disjoint representation for the latter constraint. These bounds concern sampled point masses, not continuous reference light or other groupings.

## Balanced area and solid angle

[Same Gallery sequence](transfer-balance-gallery.mp4), no prepared geometry, 7731d71d / fea85c1e, shader eeab16ca. Allocate at least one point on every original face. Stratify the remaining area with deterministic Hammersley samples. Relight the resulting 1,984 positions from the actual lamp. Give each of 64 lanes at each receiver 31 visibility bits and a valid bit. On first use test all front-facing paths to the original faces and cache 32 independent cosine hits. Both proposals use the same weight, projected density divided by area density plus 32 times projected density. Limit gain including black terms, without increasing undercoverage. One workgroup per receiver. [Evidence](transfer.zip) balance-gallery, balance-reference, balance-audit and balance-cause. Reproduction in [Play](../../../../tools/gi-production/PLAY.md).

**Visible improvement and remaining miss.** Independent replay matched 595 off images. Same 327 powered gains, 36 exact blackouts, immediate edit ticks and exact return. All 71 isolated sealed images zero, 80 open positives. Recovered all 728 isolated pixels lost by the hit cache. At the hidden patch red spatial SD 10.46 → 3.74 versus centre2 3.50. Fixed-point consecutive RGB RMS 0.493 → 0.272 vs 0.250. Seam at (865,300) 13 → 3 vs one summed code, 598 isolated holes persist. At 179 (794,0) indirect sum 91 vs centre2 501. No evidence from display codes alone which is correct there. Stage and disk validation 5/5. No new asset edits.

**Cost.** Same short paired RTX screen, 960 submissions, 720p. Motion 0.431358 → 0.602998 ms, +0.171640 / +0.250900 ms mean / P95. GPU +0.373362 / +0.399072 ms. Idle +0.038688 mean. Door initial/open/close/reopen builder 1.039 / 0.969 / 1.033 / 0.967 s. Steady CPU 704,256 B, GPU 25,573,360 B plus 3,145,728 B cube and 64 B mirror, no peak verdict. Closed upload 25,041,840 B. 128 B per moving update. Cold 69,900,288 pairs. Only 4,217,130 visible. Dense masks and individual angular shadows preclude a general or phone solution.

**Reference.** Independent CPU model TestBalanceGalleryReference recovered all 2,048 hidden positives. 48 standard probes 98.558% Y with 1.483% error, hidden red **113.692%** and Y 113.413% with 14.118% error. 9,786 gains limited, peak 1.09657. TestBalanceGalleryCause at 110 and 314 puts 14.36 and 18.28 percentage points excess on original public face 38, negligible on 39. Lamp-lit area correct at 13.68 m². Sparse mean intensity high by roughly 3%, receiver-clear fraction high by 4.3%. Covariance between visibility and the illuminated geometric term adds a factor 1.072 / 1.106. Dense same-site red 100.78 / 100.43%. Do not tune exposure. The raw site screen lost one of 54 positives. Row 29367 on the floor is inside FootLeft. Ray 1445 of batch seven exits through its back face just 14.94 µm away, yet the old FP32 BVH returned a wall 6.236 m away. Preserve original miss and correct that reference before relying on it.

**Edit diagnosis.** Two TestConformCells runs with the same exported Gallery geometry, CPU profile 2.39 s sampled. 2.18 s in planar sharing, including 1.55 s in clearance and 0.60 s in generating packet strata. Profiling this test does not measure edit latency. Fan conflict detection assumed the aliases of the four-point packet shader even though runtime first hits and balance evaluate private point queries. Test private ownership directly.

### Corrected near intersections

The original scalar barycentric decisions on adjacent triangles 168 and 169 both failed with small negative weights. [Double-precision reference](../../../../src/rendering/gi/chartref/intersection.go) traverses the same hierarchy with FP64 slabs and projected edges for both segments. The direct ray now hits face 168 at 14.94207271 µm. Raw balance result 0/53 positives lost, 98.419% Y with 1.988% error, plus a geometrically black control. Eight independent 65,536-direction seeds now give zero at that contact. The independent Nocturne 181 opening stays positive, red 35.89 ±2.85 × 10⁻⁶ (one estimated SE). Older reference measurements use the historical intersection unless marked otherwise. The paired and reference paths share an intersection routine as before, retaining separate ray construction, materials and accumulation. Production GPU and TinyBVH robustness remain separate dependencies.

## Private receiver rows

[Moving Gallery comparison](transfer-private-gallery.mp4) c7d12cb1, same archive and GPU module. Receiver coordinates are private within each clipped piece. Do not credit a share from the old four-point solver. Closed layout initially exceeded 40,000 sites, causing visible fallback. Reject door2-bounce and only. Skipping sites replaced by ordinary edge interpolation still required 40,589 in the count-only run. Preserve vertex position, use bilinear interpolation in that piece if a corner already carries at least 15/16 weight. No new cross-piece samples. Successful ringonly and door3-bounce, 38,219 closed / 37,566 open, 5/5 editable. [Audit](transfer.zip) private-audit, edit-audit, edit-dependencies and raw trials.

All 595 off images unchanged, 71 sealed zero, 80 open positive, 327 powered tour and 63 powered lamp gains, 54 exact blackout pairs. No changes in positive masks with 598 holes remaining. At 148 (1060,173), isolated spike 63/98/65 becomes 63/63/63. At 310 under the bench the step goes from 20 isolated and 16 live to one each. Across 70 views, 599 new vs 7,243 removed isolated steps, 10 vs 333 live. Counts include real gradients. In particular the entrance corner at 148 (715,95) rises from 3/2 to 23/10. The wall seam persists. No evidence of improvement to hidden bias from this change.

Short RTX +0.202245 / +0.272800 ms host mean / P95. GPU +0.399335 / +0.403008 ms. Idle +0.028864 ms. Reported CPU 704,256 B and GPU 27,879,756 B before shared and retirement. Builder 68.238 / 65.525 / 67.681 / 66.452 ms. Faster but visible. Host upload 27,348,236 B closed and 26,901,232 B open per switch.

### What the edit costs in play

77831913 / fea85c1e, same compiled controls and Gallery partition. Enable the Windows no-readback timing route on the ordinary scripted edit. All 484 submitted state records including boundaries match private-gallery-door by sequence. Four ABBA runs, 120 consecutive submissions each. Three 40-submission windows starting eight before each switch. One edit adds **86.69–89.89 ms** in each matched window. Record 65.24–68.04 ms and GPU 6.73–6.85 on the changed submission. Host updates peak at sequence +1 by CSV index with 65.53–68.40 ms. Also +4 with 10.07–12.95 ms and +11 with 8.55–9.72. The latter two have corresponding reused GPU slots under 0.117 ms, recording under 0.364 ms. All disabled intervals under 0.637 ms. A ten-cycle deferred buffer retirement is consistent with the later interval. No causal or input-to-display latency inference. Retain all stalls. Replay now checks exact pass order, opaque duration, baseline, selection, probe ticks and repeated resource states following separate manual verification.

TestPartitionDependencies on actual placements, same +10 m authored lift. Upper bounds on reuse in separate multisets. 29,926 rows retain face and exact reconstructed point, only 802 retain address and 172 retain angular phase. 186 of 276 faces have unchanged support after stripping packing, covering 18,416 rows. Just 11 of 23 placements retain all their faces, 8,490 rows. 138 grids within placements, no active burial witnesses in this test. Geometric coincidence does not imply a reusable light path. A remote blocker can intercept either leg.

The sorted census (edit-dependencies-sorted) finds unchanged geometry, bands and obstacle multiset on 210 faces. 43 sets changed order, 17 with changed support. Matching groups on 202 faces cover 21,588 old rows. This is an opportunity for stable identity, with no visibility reuse implied.

## Sparse area integration

[Gallery movie](transfer-cubature-gallery.mp4), 363 poses at 30 playback FPS, GI off / indirect / combined. d7eca252, fea85c1e, RTX 4080 SUPER 1280×720, option 4 in [Play](../../../../tools/gi-production/PLAY.md#runtime-first-hits-and-balanced-quadrature). Same private address construction and 32 angular hits. Subdivide each original triangle by longest edge in proportion to child counts, 2,048 equal-area children within their respective parents. Three interior nodes per child integrate quadratics on the full child. Evaluate actual visibility, material and power at each node. Store nonempty groups of 24 visibility bits and eight-bit indices. Every excess group remains in the sum by recomputing the entire row.

The CPU replay passes the sampled public checks. Tick 12 raw 63/63 positives, displayed 48/48, 99.914% Y, 0.519% error. Hidden 2,048/2,048, 96.558% red and 96.464% Y at 7.750% error. Eight red estimates 95.565–97.638%. Reference uncertainty crosses 95% at three angles. The earlier 113.692% control uses the prepared 35,232-row layout. No claim of isolated quadrature improvement on identical support or linear GPU agreement.

Independent replay (cubature-audit) checked 595 exact disabled frames. All 71 sealed frames black, all 80 open sum 108,605,915 indirect and +37,461,762 normal. Lamp at 19/37/55/73 gives +53,511,809 / 0 / +53,511,809 / +55,787,088. Tour 327 powered, 36 black, exact three-pose return. No change in isolated positive coverage vs private. 599 surrounded zeros vs 598, the extra already zero with a brighter neighbor. The 214 hole remains. Fewer new isolated jumps on the 70-pose adjacent comparison, 22 vs 153 in reverse. Tracked RMS isolated 0.284 vs 0.273 codes, peak one. Aliased direct shadow and corner faceting remain.

**Reject on motion cost.** Short ABBA +13.569 / +13.874 ms host, +13.770 / +13.949 GPU, idle +0.036 host. Six edit windows +113.13–119.52 ms. Record peaks 66.50–72.77, GPU 35.56–37.24, delayed host intervals 34.79–42.14 at +4 and 8.88–9.49 at +11. Closed CPU/GPU counters 704,256 / 28,195,916 bytes, open 710,384 / 27,748,912, 128 bytes per moving publication. Closed re-upload 27,664,396. Full peak unmeasured. CPU visibility audit 1,080,417 records, 9,655 empty rows, 8,475 exceed 64, maximum 95. This forces about 52.07M tests and 18.24M traversals per relight despite ample total capacity. Test a shared pool on the same geometry and light before changing sample identity.

## Shared visibility pool

Options 5/6, c7e06713 kernel. Preserve 64 words per row in aggregate. Two words per row distinguish cold, complete (including empty) and exhausted rows, with an offset into one generation-owned allocation. One atomic reservation per cold row, 62N−1 payload words with N≤40,000. Total requested words ≤10,240,000. Never allocate again for a failed row. Retain all 256 potential blocks on fallback. Pixel values must be independent of reservation order, work under pressure can vary. Closed CPU model uses 1,080,417 of 2,369,577 words. No GPU cursor readback or forced exhaustion yet.

Independent RTX short screens. Same archive, resolution, settings and geometry as cubature. 5/5 editable in both isolated copies. No new authoring changes. Counters unchanged. Values in ms, one matched block, not sustained.

| Windows Gallery | Motion mean / P95 | GPU mean / P95 | Idle mean | Door window |
|---|---:|---:|---:|---:|
| ead79866 pool | +0.380 / 0.461 | +0.581 / 0.601 | +0.019 | +113.46–121.74 |
| b9f170ab stable | +0.397 / 0.517 | +0.580 / 0.608 | +0.033 | +114.64–120.01 |

The allocator alone preserves 1,190 normal hashes, all 1,089 tour PNGs and all 151 isolated door hashes exactly vs d7eca252. At the same image quality it removes nearly 13.2 ms moving. Initial work still includes up to 234.8M potential pairs, record peaks 65.94–70.82 ms, GPU 34.45–37.19. No solve-only attribution. The 599 holes remain. No mobile allocation case.

Stable instead derives the angular scramble from the original FP32 point before lifting, with canonical signed zero. All 804 repeated points on the same face agree in replay. Hidden 96.695% red, 96.691% Y, 7.769% error, all 2,048 positive. Relative to pool, positive masks on tour identical but 40,394,650 combined and 118,072,761 isolated pixels change. EastPier tracked RMS 0.280, peak one. The Vermilion upper contact at 201 (1044,3) drops 452→421 live and 192→109 isolated. A stable angular sequence alone cannot fix variance at contacts. Original public textured placements exceed the private fan limit of 40,000. Keep the failure in stable-textured-capacity. No permission to alias unrelated footprints.

## Area sampling without a face minimum

The earlier Nocturne geometry has 36,308 triangles and 231,875 sites. Full storage at 656 B/site exceeds 152 MB before any other allocation. Use the actual footprint of sparse public probes with FP64 intersection for an optimistic check. Allocate complete equal-area cells to the integral part of 2,048 × face area / total area. Cut along the longest edge and sample the residual triangles jointly by stratified cumulative area. 6,144 original endpoints, common density 1.880119 per m², 32 stable cosine hits including unrepresented faces. Full original surface area differs from earlier clipped exterior. Keep material, both visibility legs and fixed 16,384-ray reference, 65,536 at the witness.

**Reject.** TestAreaNocturneReference, seeds c5be3741 / 3a41c8be. Both miss all seven views (61, 91, 123, 124, 181, 213, 214) despite all 195 positives retained. 95.212 / 96.615% aggregate brightness, 17.550 / 20.009% error. At 91 just 85.36 / 83.05% brightness, reference SE 0.815%. At 181 (778,679) red 35.89 ± 2.85 × 10⁻⁶, raw 7.37 / 107.13, reconstructed 446.85 / 561.30 in the same units, support one. No lit angular hits. 2,143 / 2,110 faces sampled, 2,966–2,980 shared shadow traces. At 124 the second sample adds 1,367 angular lamp tests for only 142 taps. A 17,336-site phone projection at that rate would need over 166,000 such tests before any cold visibility, compared with an optimistic 16,162 total at 1.2 ms. This is a projection from probes, not a timing. Separate integration and reconstruction errors before expanding any solver.

### Separating the two sources of error

TestAreaAttribution. Grant fresh dense reference at the actual taps, keep half publication and interpolated support. Alternatively evaluate both stratifications at the requested world position without interpolation. No lost probe among 195. At 61/91/123 the dense tap estimate is still only 94.71 / 94.15 / 93.51% Y, errors 7.29 / 8.18 / 12.86%. At 124 the error is 14.34% vs 9.88 / 13.25% raw. At 213/214, 16×65,536 independent directions per point produce 101.57 / 99.78% dense tap Y, error 1.57 / 0.22%. Raw estimates of 68.24 / 82.41% and 65.19 / 83.83% respectively implicate the incident estimator there.

Opening 181 at (778,679). With 16×65,536 rays the reference red is 35.46 ±0.88 × 10⁻⁶. The two lower taps measure about 26 × 10⁻⁶. Two taps 11.86 mm higher with combined weight 11.94% measure roughly 0.005. Interpolated red 618.14 × 10⁻⁶, Y 2,065.61% of reference vs raw 46.67 / 339.49%. Better integration alone would preserve a severe error.

### Local escape fraction

TestApertureReference. Separate first hits within 25 cm, including back-facing blockers. Grant the exact fraction of cosine rays reaching beyond this sphere at the requested point, including misses. Interpolate the near term and the expected far contribution per escaping direction independently. Rebuild using the local escape fraction. No transfer through an unsupported tap. Paired delete-one-batch uncertainty includes sampling error only.

**Reject the scalar correction.** At the opening no near light contributes. Lower, upper and query escape fractions are 0.1355, 0.4247 and 0.1620. Red per escaping direction differs about sixtyfold between rows. Y still reaches 841.15 ±19.97% of reference. At 124 Y error grows to 15.90 ±0.26%. At 91 a tap with zero escapes at 16,384 directions resolves to 187 of 1,048,576, probe 37 Y 97.88 ±0.91%. The 61 and 123 brightness estimates improve to 99.44 and 95.56%. A single occlusion factor cannot say which part of the lit room is visible.

## Redistributing visibility storage

[Textured stock and Studio comparison](transfer-flexible-textured.mp4). efe2d502, be3fec4c, 3dcb753c, 6/6 editable, 27 entities, 5 components, clean pre/post disk validation and headless project.validate. The 40,000 interval and fixed-slice limits are unchanged. A separate runtime allocation keeps 6,560,000 words shared by the world points, cached hit identities and visibility records. Guard at 48,000 logical sites. All 42,111 original private sites fit, leaving 2,264,677 payload words. RTX CPU/GPU reports 959,036 / 29,828,376 B plus 3,145,728 cube and 64 mirror. Cold live preparation 103.599 ms. One 1280×720 motion and idle block +0.588 / 0.680 / 0.050 ms host, +0.792 / 0.840 GPU moving. +0.070 host mean vs centre2, +3,565,512 GPU bytes. Peak, sustained and mobile open.

Independent review against centre2 verifies all 363 off hashes, 327 powered, 36 blackouts, immediate return +55,214,938 and exact three-pose repeat. No lost positives in isolated light, 682 new. Normal image 775 new positives, two previous one-code gains now equal off on green at 129 (414,92) and 140 (562,98), isolated sums unchanged at six and seven. All 570 neighbor-defined holes remain. 37,373 projected EastPier pixels, tracked isolated RMS 0.257→0.291 codes, peak one.

**Reject the spatial discontinuity.** Across all 24 poses 130–153 an isolated step of 113–133 levels persists on top of the pedestal outside the metal. At 136 across (402,436) horizontally on face 115 it is 360→243 and 612→590 combined, off 557→556. Dense camera-point truth Y 0.18450→0.18382, dense interpolation 0.19034→0.10854 and actual solve 0.19046→0.10716. Two copies of the same lattice knot (3,3) choose points about 60 mm apart on opposite sides of an artificial cut. The previous solver shared a certified packet. Re-proving a single query against the entire lifted footprint restores 0.19032→0.19018 but also smooths a real gradient at 148. Neither denser source samples nor an occlusion multiplier solves the underlying mismatch.

## Projected receivers

[Off, isolated bounce and combined textured game](transfer-projected-textured.mp4). RTX 4080 SUPER player 307584c7, same be3fec4c archive and 3dcb753c solver as flexible. Resolve the nearest point on each clipped support and move it inward only to prove FP32 ownership. 44,398 sites including 472 fallback, down from 1,221 fallback. 959,036 CPU and 29,837,524 GPU B plus 3,145,728 cube and 64 mirror, before staging, driver or overlap. Same 27 entities, 5 components and 6/6 editable. Disk pre/post and headless project.validate clean. No authored change or fresh attached Play verdict.

Independent replay of three builds, 24 launches. One ABBA each route at 1280×720 with 32 warm and 120 submitted. Motion host 0.451780 → 1.094355 ms, +0.642575 / 0.751801 mean / paired P95. GPU 0.236619 → 1.070461, +0.833842 / 0.875456. Opaque +0.830932, recording +0.027831. Idle host +0.040444 / 0.142500, GPU +0.001546 / 0.018208. 128 B upload per change. Excluded live prep 123.823–130.561 ms. Short gross timing passes. No separate solver time. GPU increment already exceeds the 0.75 ms combined allowance for acceleration, lighting, gather, publication and receiver.

All 363 off frames exact, 327 powered, 36 exact blackout, +55,168,951 on restoration, three exact repeats. 569/570 apparent live holes remain, including 214 (800,59). Five isolated positives lost vs flexible and centre2 on floor face 7. RGB sums two or three become zero with combined gains still 1–3. Five combined gains of one become zero vs flexible on bright face 769, isolated sums 237–238. Same two combined losses vs centre2 as flexible. TestProjectedEdges finds positive linear values for all floor probes, error −12.8 to +9.63% vs +44 to +79% before. Four wall contacts improve from +94 to +248% to −3.51 to +0.74%. The two far-wall probes still have positive light.

**Reject as a complete reader.** Independent audit of all 24 previous maximum pairs shows smaller steps. At 136 (402,436) horizontally, isolated 117 → 2 and combined 22 → 0 levels. Reference Y 0.18450 → 0.18382, projected 0.18397 → 0.18213. At 148 (635,443) projected 0.18388 → 0.17826 vs 0.18390 → 0.17053. One pixel farther right error +15.92%. At (651,435) horizontally a new step 199 → 231 isolated and 20 levels combined. Projected 0.08183 → 0.09903 vs reference 0.05460 → 0.05570 with SE below 0.000034. Even dense tap lighting leaves +48.28% and +77.44%. The tests for tap support and the two central pixel pairs pass. That does not qualify neighboring pixels. See projected-audit, edges and pedestal in [evidence](transfer.zip).

### Transverse refinement

Independent Nocturne CPU arm. Aim the fine axis normal to the projection of the nearest finite nonflat edge to the leaf centroid. Use at most one quarter of the perpendicular distance, clipped to 10 µm–25 cm, with 25 cm tangent spacing. Compare dense taps to the same 61/91/123/124/181/213/214 observations as area attribution. TestTransverseReference, TestTransverseSupport and TestTransverseDiagnosis. All sampled taps valid, no blocked tap link and no lost positive among 195. No frame-time evidence.

| Tick | Y % | NMAE % | Full touched leaves, old slots → new sites |
|---|---:|---:|---:|
| 61 | 98.983 | 1.931 | 819 → 7,968 |
| 91 | 103.811 | 7.375 | 764 → 9,775 |
| 123 | 101.190 | 3.851 | 876 → 11,518 |
| 124 | 105.146 | 7.861 | 889 → 11,614 |
| 181 | 129.298 | 32.720 | 671 → 7,292 |
| 213 | 103.578 | 3.596 | 136 → 1,255 |
| 214 | 100.525 | 0.578 | 193 → 1,587 |

The separate opening at 181 improves from 2,065.61% to 95.178% with 129 sites vs six. Ref/tap SE 2.413/2.390%, 16 × 65,536 directions here and at 213/214. Other probes 16,384. The full 181 failure comes almost entirely from probe 12. Weight 0.56608 on a point 36.5 mm away. The selected edge lies 91 cm away. Hits within 25 cm cover 48.95% of the tap hemisphere vs 0.632% at the probe. The 9 mm-high diagonal surface 12358 supplies 31,967 vs 214 positive directions of 65,536, and 97.84% of the tap's light. Only 0.0004% of total tap energy becomes blocked on retesting. Reject alignment to one edge per leaf. The coverage of other nearby surfaces matters even when the actual paths remain open.

### Local angular coverage

TestContactCoverageReference retains the real projected interpolation. Separate all hits within 25 cm, including black occlusion. Pool each of the two RGB integrals and their respective cosine masses at the support points, then combine the two conditional colors using true mass at the fragment. Eight batches of 8,192 directions per position. All 16 locations supported. Use coverage-remapped.log. The first run used player indices against public geometry. The corrected test checks triangle positions and retains the same random seeds. Correcting the small normal lift difference preserves the conclusion. The five face 769 pixels have positive reference and dense tap Y above 0.215. This does not establish GPU linear parity.

**Reject before adding another texture read.** At 148 (651/652,435) the near term is black and covers 48.51/47.46% of the cosine distribution. Even with perfect mass the far term is high by 32.75/53.55%, paired jackknife SE 0.072/0.082 percentage points. The near surface hides different parts of a directional far field. Accurate coverage alone cannot reconstruct the incident color. At 136 errors remain below 0.55%. Four wall errors −5.59 to +0.87%.

### Directional escape

Independent TestSlopeReference grants accurate near RGB at the actual camera point. Pick the closest nonflat finite edge, project its direction onto the receiver, and bin by slope perpendicular to the projected edge. Sixteen equal-cosine-mass intervals. Pool the far hit energy and escape mass separately for every band across the receiver's interpolation footprint. Grant true per-band escape mass at the requested point. The orientation is selected afresh at each probe. No implementation cost or reusable table implied.

At 61/91/123/124/181/213/214 brightness reaches 101.76/98.33/102.26/102.33/100.01/101.53/99.81% and Y error 2.65/3.66/3.36/4.29/1.95/1.53/0.19%. No lost positive among 195. At the separate slit near Y is zero. One pooled band gives 1,967.71% Y. Sixteen bands give 95.19% ± 3.01 percentage points at one SE, inconclusive. Red 95.54%, including four bands with no corresponding positive observation at the query. Sampled black is not proof of darkness. Nine of the 2,593 positive ordinary bands have no sampled support. Twenty-five more have escape but no observed light. Reject a fixed-band guarantee. Retain direction-dependent contact response and test an actual renderer.

## Polar contact field

A large change in incident illumination can be real over one pixel, including on a continuous surface. Keep two samples per bearing on the receiver around each qualifying rising edge. Nominal radii 2 and 125 mm in world coordinates. Project to FP32-proven locations inside the same clipped convex support, excluding bearings whose two adjacent angular sectors do not overlap. Resolve the nearest foot at the actual fragment, interpolate at 32 bearings, transition smoothly to the original projected lookup between 125 and 250 mm. No support means the ordinary lookup. No material exceptions, added buffers or lamp-dependent geometry. Up to 32 poles per leaf. The nearest-pole choice can introduce a discontinuity. The capacity test covers clipping and unique angular addresses.

[Reproduction](../../../../tools/gi-production/PLAY.md). Option 9 from a separate projected copy. The unfiltered attempt ac33e51f / a6335b42, stock 811882f6, rejected on the 48,000-site guard. Even allowing extra sites exhausted the texture after 55,288. Exclude the fallback-only output. At exactly coincident coordinates the guard gap removed every pole. The measured separations at the active corners are 29–72 µm. Use the original 0.25 mm strip width for near support and require continuity where the edge foot meets a triangle boundary. Only allocate directions overlapping the actual clipped receiver. Price the full chart cell because the failed pair lies 148–150 mm from the edge.

The new angular cook uses stock 12159c5a and archive 1dc7fc3d. All six Studio graphs saved and reopened. Plaster 0.86 → 0.38 → 0.86, restored 8b0a6708. The first player 7402d6b9 rejected stationary reuse. Both shader stages retained location 14 → flat location 1, flags OR 0x40000000 and bitcast into position.w. Review the disassembly, validate bindings across stock and all Studio programs and pin only the exact module. Exclude the original rejected tour and the early retry that encountered the previous frame directory.

**Rejected c880b3d8.** A real short cost pass +0.695/0.788 ms and +0.009 ms idle hid an addressing bug. Independent audit found 71 isolated and 73 combined losses. At tick 13 (810,624) RGB (57,41,29) became black. Appending 3,212 polar rows without incrementing nFan displaced the address of every narrow fallback band. Count each newly allocated row once, preserve reused addresses, check the complete packed table byte for byte. TestPolarRecords verifies 70 bands, 2,952 words unchanged. Keep the failing checked-tour and polar-audit logs separate from the corrected run.

**Independent scope check.** TestPolarScale, Nocturne. At both 125 and 250 mm, no qualifying endpoint reaches any of 971 sparse camera probes or the separate narrow slit. Allowing edges to cross the receiving plane instead reaches 20 and 46 ordinary probes respectively. Neither covers the slit. At 250 mm even the broad geometric disk count for that rule would touch 63,727 leaf/edge combinations before clipping or visibility. A local corner correction has no demonstrated value on this workload.

### Corrected angular lookup

[Rejected tour](transfer-polar-textured.mp4) and [repaired tour](transfer-polarfix-textured.mp4), 363 matched poses, off, isolated and combined. The latter is 9f28e7a5 / 1dc7fc3d on the same 1280×720 RTX 4080 SUPER test. Disk before and after and headless validation pass, 27 entities, five components, 6/6 editable graphs, no change to the cook. No attached Play claim. The 165 polar records occupy 94 leaves and 176,284 words. 47,610 total sites, 472 fallback, 1,414 leaves. 390 sites remain. Cold live preparation 136.667–140.393 ms. Reported 959,036 CPU B and 29,899,940 GPU B plus 3,145,728 B cube and 64 B mirror before transient and retirement costs.

Independent [replay and CSV audit](transfer.zip), polarfix-audit.log. Disabled pixels match on every pose. 327 positive, all 36 blackouts exact. Gains at first restoration and the two lamp edits. Three exact returns. Correcting nFan changed 96 isolated and 96 combined pixels over 66 poses, restoring all 71 lost positives and eliminating all 69 new apparent holes. All 569 older apparent holes remain. Two combined gains disappear compared to projected, +15 at 85 (672,383) and +14 at 98 (673,386). Both retain isolated RGB (2,2,1). Linear Y 0.002707 and 0.003000, within 9.1% and 7.7% of reference, previously 8.45× and 7.50×.

At 148 (651–652,435) the combined step falls from 20 to four, isolated from 32 to seven, linear Y errors from +49.87/+77.80% to +6.81/+10.10%. Across 15 selected pedestal pixels NMAE falls from 15.925 to 1.705% and brightness from 115.682 to 100.104%. A larger step can be correct. At 137 the reference jumps 0.06116 → 0.18582, projected 0.10823 → 0.18582, polar 0.06287 → 0.18538. Thirty-two selected probes all within 10.11%. This selection cannot establish the whole image or held-out quality. Visible ceramic faceting and shadow stair steps remain.

One short ABBA screen, same controls. Host +0.658431 ms mean, +0.737000 paired P95. GPU +0.866279 / +0.876832 ms. Idle host +0.044587 / +0.140500 ms. No sustained, mobile, peak or edit pass. Keep as a local quality control only.

## Moving source volume

TestVolumeReference uses the actual 17 Nocturne unlit data. Retain a known blocker for current retest. For clear segments collect up to eight candidate leaves over a box ±125 mm about the light. Test the precise segment on every reuse. Retain no partial list. The eight words per point pack 17-bit leaf indices and cost 2,097,120 bytes. Swept slab testing is additional work. [Evidence](transfer.zip), volume-reference.log. The compiled Windows exploratory module 49a4128f passed SPIR-V validation. Original compressed module 5b363dbe recompiled byte-identically.

**Reject before player timing.** The independent CPU implementation reproduced 10,778,318 fresh visibility decisions without error. On 334 warm powered frames median 4,172, mean 5,985, P95 15,428 renewals vs 8,000 allowed, 66 over. Public 326 P95 15,248. At tick 4, 13,027 clear proofs expire together. Initial 32,006, jump 22,173. Warm P95 1,605,314 total box tests and 70,091 triangle tests, fresh traversal 2,259,839 and 109,892. Just the 15,428 full traversals cost a projected 1.146 ms of 1.2 ms assuming 297 ns each over four ideal workers. This projection cannot establish phone speed. Reconsider which shadows change at all. No new visual result or shader parity claim.

### Independent volume replay

Exact normalized CPU replay. CPU uses a 16-epsilon expansion and continues sweeping after overflow. The eight-epsilon overlay with ordinary slabs after overflow matches the planned GPU logic. Warm P95 box tests fall from 1,605,314 to 1,350,660. Same triangle counts and renewals. The reported median is nearest rank. The midpoint median is 4,173.5. Up to the first overflow of each point, any list at least eight long must pay at least 11,772 P95 renewals. Smaller lists exceed 14,000 even treating all blocked work as free. Keep both models in the evidence. Rejected module sources under gi-transfer-volume-source in [transfer.zip](transfer.zip). Original live code restored.

## Swept shadow boundaries

For previous and current lamp positions P,Q, edge A,B and test origin y, a change of visibility requires a swept boundary or a source crossing. For nondegenerate tetrahedra express y−P in the basis A−P,B−P,Q−P. Keep the wedge with the first two coefficients nonnegative, the third nonpositive and their sum at least one. Include degenerate planes, open edges, inconsistent winding and changing face signs. Traverse an eight-point leaf tree over original lifted origins. Recover uninitialized and uncertain values from the current segment. Endpoint and FP32 boundary behavior still need broader adversarial testing.

**CPU challenge.** TestSilhouetteReference. 54,454 original geometric edges, eight without a consistent pair. All 51,203 visibility changes detected across 10,714,306 warm queries. P95 1,788 fresh tests with separate current blocker retest. At the jump 10,768 fresh. Warm P95 10,853 active edges, 1,410 degeneracies, 4,357,769 boxes and 4,799,518 points, 22,255,636 plane tests. Even one cycle per scalar test at four ideal 3 GHz workers is 1.855 ms before traversal renewals, updating brightness or gathering. Reject this scalar routing on phone. No phone measurement.

**Actual Nocturne.** b3c93fe2, da525669, e804b857, 0583edd2. The GPU uses event invalidation of both clear and blocked status, with a full refresh for a possible lamp crossing. No prior blocker retest in this version. GPU decisions and work are not independently counted. Original 34aa3531 rerun in the same session. Disk pre/post and headless Stage valid, 2/2 editable, 16 entities, four components. No edits to authored assets. [The same paired tour](transfer-compact-nocturne.mp4), independent PNG comparison byte-identical on all 726 off and live images, including 36 blackouts, 327 powered, +3,757,964 on restoration, three returns. 7,939,244 CPU and 81,195,912 GPU B plus 3,145,728 B cube and 64 B mirror before peak. 328 uploads of 192 B. First log replay rejected the additional push. Retain this log and the successful replay with three 64-byte pushes declared. [Raw logs, cost and source](transfer.zip), silhouette-nocturne, silhouette-control, silhouette-audit and silhouette-source. [Commands](../../../../tools/gi-production/PLAY.md#windows-compressed-packets).

| RTX 4080 SUPER at 1280×720 | Host mean / paired P95 ms | GPU mean / paired P95 ms | Idle host mean ms |
|---|---:|---:|---:|
| 17 fresh shadow traversal | +0.665405 / 0.769500 | +0.768751 / 0.799616 | +0.019663 |
| Moving edge routing | +2.279459 / 2.451102 | +2.385567 / 2.492992 | +0.020688 |

Reject in both orders. The added opaque work alone costs 1.619336 ms more. Independent replay of 2,880 CSV rows including the earlier 17 round. Favor a new solution that can reach the light at the actual first hit.

## Fresh world queries

[Off, 17 and 16 fresh directions in the actual game](transfer-fresh-nocturne.mp4), RTX 4080 SUPER, 363 poses reduced from three 1280×720 images to 2304×432 at 30 fps. The fixed geometry is rebuilt from the scene and relit without a visibility file. One identity instance over all original positions in primitive order. Both orientations opaque, light from front faces only. Primary rays originate at the existing lifted taps. The winning primitive provides barycentrics for level-zero texture and emission evaluation and the current lamp segment. Stable position scramble, no lighting reuse across edits. One Vulkan query dispatch before opaque, same publication and idle reuse. The optional ray device is selected for both arms. [Build and replay](../../../../tools/gi-production/PLAY.md#windows-compressed-packets).

**00920326 / e804b857 / 8868229d.** Recopying the rendering module required its matching spirv package. The old SDK build stopped at missing reader symbols. Isolated pre/post and headless Stage pass on the final copies, 16 entities, four components, 2/2 editable materials, unchanged game data. No fresh attached Play check. Geometry and material table are built live, 2,233.230 ms in the capture, 2,137.844–2,161.650 in the timing launches, excluding first submission. This avoids the 828.55 s table build but still stalls and uses 130,465 leaves, 200,997 nodes, 231,875 taps, 20,301 fallbacks and 1,061 exhausted splits. All 36,308 donor faces, 7,494,080 reported CPU B, 37,926,944 GPU B including acceleration inputs and scratch plus 3,145,728 cube and 64 mirror. 328 uploads at 64 B. Peak and retirement open. Same archive, 327 positive powered images, all 36 blackouts exact, +3,890,964 after return. The verifier identified a risk when a hit exactly at the lamp terminates traversal before another blocker. Exclude the endpoint before traversal using the preceding FP32 value. Recompiled ceb97211, player f77a9493. All 726 new PNGs byte-identical. Neither this tour nor FP64 replay proves all hit ties.

**Reject.** Original short screen, exact offline replay. Host 0.403203 → 1.716884 ms, +1.313682 / 2.821600 mean / paired P95. GPU 0.285299 → 1.630153, +1.344854 / 2.922336. Idle host +0.111287. The two orders differ considerably, host +0.935843 and +1.691520. All 13 highest GPU increments occur on the second live launch ticks 34–46, with point shadows and combine also slower. Even idle without opaque writes differs. Do not attribute this to query throughput alone or deduct it. No sustained or mobile timing.

Screen gain across the tour rises 3.10% over 17, with 11.67% fewer positive pixel instances. At 159 (772,266) on the ear, RGB gains of 98,33,44 vs 1,1,0. A nearby tracked red peak changes 82 → 45 → 9 → 82 → 88 on consecutive poses. At 158–160 a red floor lobe affects 938 / 826 / 755 pixels at eight or more excess codes. Display measurements alone cannot tell how much light belongs there.

**Independent FP64 intersections.** TestFresh16Reference. Original query positions, key, lane reduction, half publication and interpolation. No assumption of identical hardware trigonometry or tie order. All seven public views fail, 11/195 positive probes lost after interpolation and 30/195 at exact positions. At the 181 opening all four taps black, zero of 18 lamp tests clear. The reference red is 35.46 ±0.88 ×10⁻⁶. See fresh16-reference and fresh-audit in [evidence](transfer.zip).

| Tick | 61 | 91 | 123 | 124 | 181 | 213 | 214 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Y / reference % | 98.41 | 96.86 | 89.31 | 99.30 | 145.05 | 0.13 | 42.57 |
| Y NMAE % | 22.00 | 27.98 | 25.68 | 24.08 | 69.38 | 99.87 | 57.43 |

**Independent alternative.** TestFreshReference and TestFreshDivider. Grant all 4,096 current lamp rays with visibility and 16 receiver rays, at actual camera points. All 195 ordinary probes retain light. Hidden red 98.044%, Y NMAE 7.098%, no losses in 2,048. Sealed and opening controls pass. At 91 brightness 89.893%, Y error 12.246%, SE 0.815%. At the separate opening three of 442 candidate connections carry light, one accounts for 96.71% of Y. 121.689% Y and 158.327% red. Sixteen independent lamp shifts give 11.42–266.56% red. Subsampling that set alone cannot repair it.

### Guiding from successful paths

TestGuideReference. Grant visibility of all 4,096 lamp pilots and 16 angular pilots. Use the directions of successes to define a new distribution over equal-area cosine coordinates, with narrow, broad, azimuthal and uniform components. Discard the pilot values. Independently integrate new two-segment paths weighted by the inverse of their full proposal density. Exact requested world positions. All 196 positive probes retained for both shifts and sample counts, yet at the opening 64 queries give 112.60% and 64.62% Y. At 128, 122.61% and 63.86%, even with 35 and 34 lit paths respectively. At 213 the same two runs give 89.47% and 119.07%. Retire before GPU pilot routing. No claim about other continuous proposals.

### Dense angular control

Same player, full live world, 10cbfb18 / e804b857, shader b28191b6. Accumulate 32 strata per lane, 512 per receiver. Archive unchanged, 2/2 Studio graphs editable, disk before and after and headless Stage valid. Exact off, 327 powered, 36 blackout matches, +3,866,419 on restoration. [Independent freshdense audit](transfer.zip), 1,815 PNGs checked. No real-time claim. This is a controlled angular comparison at the same sampled positions. It cannot independently validate the material, geometry, raster or interpolation.

| Against 512-direction display | Fresh 16 | Compact 17 |
|---|---:|---:|
| Aggregate gain difference | +0.001% | −3.008% |
| RGB absolute deviation / dense gain | 26.016% | 11.298% |
| Pixel instances losing positive gain | 23,039,741 | 2,938,269 |
| Missing pixels with at least eight dense codes | 1,067 | 18,027 |
| Channels off by at least eight | 248,047 | 837,112 |
| Temporal difference residual | 25.912% | 14.443% |

The 159 floor patch red gain in a 33×33 crop averages 0.479 dense, 7.189 fresh 16 and 0.308 compact. None of the dense pixels in the three tracked floor windows reaches eight codes. At the ear (772,266), dense still adds 91,29,39. Its tracked red peak through ticks 149–153 is 85,45,18,86,87 vs compact six throughout. Increasing angular precision removes the floor patch yet retains a discontinuity. Need original-fragment truth at that location.

## Path differences

TestMultilevelReference. Grant a dense estimate at the strongest point in the interpolation footprint. Estimate the signed difference to the requested location with 16 directions at both points. In the second arm reuse each hit across the other origin by area density, including the visibility test to that same point. Evaluate both the signed and clamped versions. [Raw output](transfer.zip), multilevel-reference.log.

Same-direction differences at 91 raise NMAE from 8.862 to 31.641% after clipping. Across 195 ordinary positives, 21 have a negative channel before clipping, 15 lose red and eight go dark. Reprojection improves 91/123/124 to 6.270/8.489/7.945% error but retains four negative cases, three red losses and 105.248% brightness at 181. 6,240 primary rays plus 1,936 shadows and 1,459 reciprocal tests. At the opening both corrections are exactly zero. All ten eligible paths blocked, parent Y 78.076% with 2.013% SE vs 2.413% target SE.

**Counterexample from the independent review.** Two origins (−1,0,0), (1,0,0) on one +Z plane at a 10 µm lift. A unit red emissive square of half-width 1/8 at (−1,0,2) faces them. A black baffle at x=0, |y|≤1/4, z=0.5–1.5 blocks the second origin's entire view of it, leaving the line between origins clear. The square fits within projected radius 0.089 at the first, below the first cosine sample radius 0.1768 at every azimuth rotation. Both sets give zero. A positive exact estimate at the first plus this difference gives positive light at the second, and exchanging them loses the entire signal. Clamping cannot repair the failure. Reject shared signed baselines without directional support.

## Compacted front hits

Nocturne 117a4019, archive e804b857, shader 2049d862. Same 14 placements and 2/2 editable materials, Stage and disk valid. Cold GPU construction traces 1,024 directions at each of 231,875 sites. Group the actual front hits in radial order into 16 equal-count ranges and retain a representative with precise barycentrics and mass. Keep black outcomes. Re-evaluate every retained donor material and trace its shadow on each update. Host preparation 2.130–2.146 s. The 237,440,000 cold rays are outside that measurement.

At 1280×720 exact off, 327 powered frames and 36 exact blackouts. Restoration +3,868,132. Short host +1.036237/1.880999 ms, GPU +1.109308/1.899520, idle host +0.21631. CPU/GPU 7,494,080/82,446,944 B plus 3,145,728 shadow and 64 mirror, 64 push. Excludes construction and overlapping generations. [Independent audit](transfer.zip) checks 2,178 images. L1/adjacent residual vs 512 now 19.248/20.987%. Better than fresh 16 on every powered image and lit transition, worse than 17 throughout. Lost 8,353,041 positive pixel-frames vs 512. Just 905 where dense was ≥8. Floor patch gone. Ear peak still 84,61,19,84,84. At 306 (337,309) the whisker gains 1,1,1 instead of dense 25,17,8. At 304 (984,289) a warm patch on the bear gains 21,5,5 vs 1,0,1.

TestStrataReference, ratio and normalized absolute Y error in percent.

| Tick | 16 selected | All 1,024 with the same spatial taps |
|---|---:|---:|
| 61 | 102.051 / 18.297 | 93.643 / 8.217 |
| 91 | 80.552 / 27.819 | 92.869 / 9.397 |
| 123 | 84.540 / 23.907 | 93.088 / 13.462 |
| 124 | 93.394 / 22.039 | 101.577 / 14.791 |
| 181 | 78.528 / 29.474 | 93.485 / 8.439 |
| 213 | 68.442 / 31.558 | 68.442 / 31.558 |
| 214 | 61.091 / 38.909 | 61.091 / 38.909 |

One of 195 positive probes lost vs 11 with fixed 16. Dense raw passes the first five. At 181 (778,679) reference red 0.00003546, dense raw zero despite 859 front hits and 357 lamp tests. One spatial tap weighted just 4.78% leaves 1,462.017% of target for dense, 1,023.094% selected. Reject on cost and support. Test the actual covered points without world-space interpolation.

## Exact raster origins

Windows Nocturne a369da72, game archive e804b857. The isolated project passed both disk and headless Stage validation with 16 entities, four components and 2/2 editable materials. No content changes or new attached Play checks. On the same game copy as the fresh comparison, build with `-tags=surfacegi -ldflags="-X kaijuengine.com/rendering.freshOption=3"`. Run `android/visible_pixels.py` and `desktop_visible_cost.py` from tools/gi-production with `--project DIR --scene nocturne --rays 2 --output NEW`, adding `--keep-frames` for pixels and `--screen` for cost. No transfer file, opaque prepass or stationary reuse. Use TestInterleaveReference with gireference,surfacegi and the chart exports. See [raw records](transfer.zip) under gi-transfer-interleave.

1. Each covered raster point now connects to the full world with a cosine proposal and a lamp proposal. The receiver can use current samples within a guarded 8×8 window of the same original face. No previous light. The reported 74–11,888 occupied groups count 8×8 tiles.
2. RTX 4080 SUPER at 1280×720. All 327 lit pairs gained and all 36 blackout pairs matched. Restoration +3,592,602. The earlier floor patch disappeared, but a new transient bright spot on the cat at 168 (978,435) adds 92,95,72 where both compact and dense add zero.
3. Short moving mean / paired P95 +1.755686 / 2.4604 ms host, +1.728261 / 2.115616 GPU. Idle host +1.771185. CPU 11,560 and GPU 44,157,840 bytes plus 3,145,728 shadow and 64 mirror, 2,208 upload per update. Peak unresolved. No equal-cost win or phone claim.
4. Five of 195 positive Nocturne probes lost after filtering. Only tick 214 passes both initial thresholds. The additional slit at 181 is black with ten eligible taps. Gallery loses 3/2,048 hidden positives at 75.081% red and 26.504% Y error. Limiting gain before pooling biases energy down. Removing that limit cannot recover absent paths.
5. An independent replay found 24.051% display residual and 29.648% adjacent residual against 512 directions. The 512 comparison shares spatial limitations. It cannot establish truth. Reject this estimator for production.
6. Retain the original raster, material evaluation, exact segment tests and independent replay. Preserve Gallery 26, the sustained controls, compact 17, strata and the dense playback as comparisons.
7. The results justify a pivot. Reconsider only if rare joint paths survive with bounded gain, stable motion and a credible whole-frame budget on both devices. Work paused by the owner before selecting a successor.

## Separated comparison in Gallery

[Textured comparison movie](transfer-planar-textured.mp4) shows the second shared planar comparison, 363 sequential poses in off, diagnostic and combined views. Playback is independent of measured cadence. The independent textured audit identified 691 positive indirect pixels lost against the diagnostic control and 400 recovered. In both scenes the same prominent loss at 214 (800,59) changes 174/153/141 indirect to black and the ordinary on image now equals off.

Corrected Gallery 62e64dbc, archive b25fadc2, prepared 9ea3be87 (10,856,348 bytes). 28,819 sites. All 595 off frames match. All 71 sealed frames are exactly black in indirect and all 80 open sums are 109,829,530. Normal opening still blocks for 34.027 / 33.996 seconds. Closing restored in 39.167 ms. Short ABBA +0.356791 / +0.423700 / +0.034071 ms. 870,472 CPU and 13,248,524 GPU bytes reported. 661 lost and 437 recovered indirect pixels across the tour. The shared pedestal diagonal is gone. 1,123 surrounded holes remain with nine new ones. The overextended obstacle plane and receiver ownership are separate issues.

## Shared planar receiver

After two rounds retain the continuous portion of the result and reject the rectangular basis around contact. No light, pose, material or shader change. The 916-face textured player uses common planar axes on 276 triangles. Keep the display rectangles and require a common quadrature to have clear swept paths to every point of the receiving footprint. Count all 31,578 rows in the device work even when two implement the same functional. Earlier 27 used 34,564. Compare at native presentation 1280 × 720, RTX 4080 SUPER.

| Approach | Player / prepared | Aliased rows | Short mean / paired P95 / idle ms | Tick 241 relative luminance / NMAE |
|---|---|---:|---:|---:|
| Closest certified first | c4046d0f / de4c92d7 | 3,820 | +0.436155 / +0.5185 / +0.024485 | 96.9614% / 3.5190% |
| Maximum certified coverage | 1c9a80cf / a57d9c79 | 6,649 | +0.420728 / +0.5227 / +0.040076 | 96.9619% / 3.5186% |

The second test also tries separating axes from each hull chord and each finite edge. A flush axial rim must end on the exact external boundary of both receiving triangles without entering the outward half-space. Requiring the normalized normal to be bit-exact one excluded an axial rim. Corrected to test both other components for exact zero. Both 1,800-point references retained every positive. Second result red 96.8331 ± 0.2545%, noise 0.0894%, 4,744,175 intervals, 35,606,299 members. The player reports 950,832 CPU and 22,399,460 GPU bytes before other allocations. This is a short cost result only.

All 230 compared knots in 58 pedestal pairs agree. At 361 the median pedestal step drops from −9 to −1. The two floor probes at x413 and 955 change from +67/+66 to +7/−1. At x935 y642→643 the combined image now steps +46 and the indirect steps +66 where the original stepped −1. x326 y630→631 indirect rises by 79. At x221 y425→426 the extension of the reflector edge creates a wall step. Independent CPU scan over 6,120 floor transitions finds 431 jumps above 0.015 in linear luminance. The two missing ceramic contacts still render black. Of the four old tick 241 witnesses two recover. Surrounded black detections drop from 1,445 to 1,082 with ten new detections. The reference, active topology and displayed light must all be checked.

Gallery rejected an FP64 clipped area of 9.86e−32 m² with three identical FP32 vertices. Repeated export attempts obscured this error with the file-exists check. Exclude that empty file and capture. Stopped the separate no-export diagnostic after reproducing the error. The validated point fallback now covers an empty bisection only if the polygon collapses to one FP32 point. Gallery and textured prepared round-trips passed.

## Visible indirect light

[Gallery](transfer-isolated-gallery.mp4) and [textured](transfer-isolated-textured.mp4) show off, indirect and combined at the same 363 consecutive 720p samples, scaled to 768 × 432 each and played at 30 fps. These are three runs. Only the diagnostic header changes between live and indirect. The visualized term includes material, display processing and 8-bit quantization. The off arm retains the ordinary renderer including ambient. No display code is a linear radiance measurement.

Independent replay verified all 1,190 Gallery and 726 textured off/live hashes vs 27, and decoded both sets of 363 diagnostic PNGs against separate diagnostic digest launches. These builds are e3ea2315 and 8dc15bd2, archives b25fadc2 and 9d27dc22, prepared bb8d60fd and c0616e73 respectively. The manual indirect logs record the mode, not a separate EXE hash. Applied describes the authored Lighting profile, which is disabled on this manual path. An initial launch rejected the unsupported diagnostic in the project. Added explicit opt-in for supported readers in that check and reran. In each tour 36 images were all black and 327 positive including tick 361. All 71 sealed Gallery frames hash to the RGB zero buffer. All 80 open frames sum to 109,863,183 and change precisely at 41, 81 and 121. Opening took 36.64–36.69 seconds. Closing restored in 38 ms. This is first submitted frame response after a blocking wait.

| Short Windows off/live comparison | Motion mean / paired P95 | Idle mean | GPU opaque |
|---|---:|---:|---:|
| Gallery | +0.419479 / +0.5036 | +0.031578 | +0.620042 |
| Textured | +0.512360 / +0.5991 | +0.043272 | +0.712741 |

Milliseconds, one mirrored block each. Captures are separate. No peak, sustained or phone credit. Saved and headless checks passed on disposable copies with 5/5 and 6/6 editable materials. No Stage, authored graph or tuning change. No new live inspector or Play evidence.

At 361 the pedestal diagonal steps across 58 columns, median summed RGB change 0 off, −9 indirect, −2 combined. At x413, 650→651, floor RGB sum changes by +3, +67, +21. At x955, 648→649, −5, +66, +26. Original meshes show a flat panel across faces 119 and 118, while the floor cuts are inside faces 6 and 7. The cuts follow the planes of triangles 285 and 605 well outside their finite extents. Every one of 1,445 isolated zero gains surrounded by gains above ten codes is also black in the diagnostic. Of 301,363,200 powered textured pixels, 8,530,618 have zero gain and 8,530,000 are black in indirect. These include valid material responses. The six previously identified contact witnesses remain unresolved. Do not apply a screen-space fill.

## Depth election

29 keeps 26 demand, material texels, shadows, stationary reuse and the same CPU operator. A strict LESS depth pass elects the nearest sample. First equal-depth incident and PBR fragments consume distinct stencil bits in order. A local input dependency retains tile color. The second build prefers host-cached coherent memory for the small mapped address buffer with fallback. A separate Windows Vulkan test checked the 75,540-byte allocation. No change to GI off.

| Gallery RTX build | Mean / P95 motion | Idle mean | GPU opaque |
|---|---:|---:|---:|
| 26 e3d3dada | +1.945096 / +2.0891 | +0.351377 | +0.042721 |
| 29 d03c593b | +1.946950 / +2.0969 | +0.379390 | +0.030016 |
| 29 cached 751ed811 | +1.669075 / +1.8024 | +0.044628 | +0.038424 |

One short mirrored block each, ms. Both 29 players match all 1,190 earlier hashes and the door rebuild still blocks for tens of seconds. Independent CSV checks confirm host record cost moved from +1.932048 to +1.660368. The first profiling harness disturbed baseline checks and stopped. Profiling 5,370 extra frames *after* normal warm-up and measurement found 0.86 and 0.62 s flat in relayCanonical and relayRow and 0.46 s in inlined incidentTag over 5.14 s. Save the profiles separately from timings. Sequential tests do not isolate clocks. Reject the desktop CPU path for motion. Keep it as a phone comparison. APK 1da01295 predates cached memory preference. No install or timing while USB supply is insufficient.

Resumed on 83cea91f8. The original player, six rejected readers, test inputs and material graphs stay available. See [CURRENT](../CURRENT.md) for the trial, termination conditions and controls. No performance claim.

The bounds are estimates in decimal MB. Allow 4.36 for unpacked faces and materials, 6 for trace geometry and tree, 4.2 for links, 1.5 for lit donors and receivers, 1.1 for the atlas, 3.2 for fenced uploads, 4 for addressing and mesh, 4.6 for scratch and retirement. Recheck these against concurrent lifetimes. Donor visibility and first-hit links must both be guarded. A conservative filter that strands lit regions fails quality. Test camera turns independently from lamp edits.

## Transfer1

**Reject as a P1 solution.** [Paired Gallery tour](transfer.mp4) shows off on the left and live on the right. The edit plays 363 consecutive samples at 30 fps and scales the comparison to 1600 × 450. It does not represent run speed. [Raw data](transfer.zip) includes original 1280 × 720 game evidence, hashes, CSV, logs and manifests. The harness records pixel hashes and channel sums separately from timing. No image readback during timing.

Every supported texel gets 32 fixed cosine directions. A pilot selects up to 16,384 actual hit points. A substitute must share the hit face, be visible from the receiver and have a clear lifted connection to the original hit. Each changed source recomputes direct visibility, material response and gather. The normal opaque pass samples a persistent half-float atlas uploaded on the graphics queue. Nothing depends on seeing the lamp in the last frame. The cold build, including rebuilds on partition changes, is outside the short warm timings. A first-frame color change does not imply a hitch-free switch.

| Game and player | Off → live mean ms | Increment | Paired P95 | Idle increment | GPU increment | Record increment |
|---|---:|---:|---:|---:|---:|---:|
| Windows Gallery B | 0.365 → 1.481 | 1.116 | 1.551 | 0.024 | 0.006 | 1.079 |
| Windows textured C | 0.330 → 1.456 | 1.126 | 1.455 | 0.042 | 0.018 | 1.109 |
| Windows Nocturne B, depth first | 0.377 → 1.711 | 1.334 | 1.514 | 0.022 | 0.020 | 1.393 |
| Duo 2 Gallery B | 24.687 → 26.743 | 2.057 | 2.884 | 1.794 | 2.061 | 5.868 |

One off/live/live/off block per route, 32 warm and 120 measured per launch. Timings include ordinary point shadows, post and display. GPU and host intervals overlap. Do not add them. The Duo 2 stationary opaque pass alone added 1.811 ms. Windows A timing had empty submitted GI statistics and was discarded. B attached the stats to the recorded slot. Textured B refused the historical stock shader. C used a Go overlay of the reviewed `selection_stock_vulkan.go` from that exact second1 project, changing only the verified shader digests. No proof was disabled. The platform harness retains the original material mirror settings. No paired thermal verdict.

Independent replay confirmed the three Windows tours and mobile Gallery. All had 327 positive powered samples and 36 identical blackout samples, including restoration on the first powered tick. Gallery zero and frozen Windows controls covered all 363 samples. The door had 71 exact sealed and 80 positive open samples per device. Changes at 41, 81 and 121 had zero observed tick lag. Windows powered RGB increases relative to second1 were about 81%, 69% and 1.22% respectively. These sums do not establish energy parity. Dark seams and blotches appear at contacts. Gallery mobile reported 2,648,976 host bytes, 1,862,656 GPU bytes and 262,144 per changed upload plus 2,097,152 mirror and 3,194,880 cube bytes. Nocturne Windows reported about 14.28 MB host and 6.94 MB GPU. The counters omit parts of build, overlap, retirement and allocator overhead. Peak remains open.

## Separate reconstruction from transport

Tick 12 independent first-bounce incident estimates, 16,384 directions per probe, exported geometry order. Entries give normalized absolute Y error / brightness in percent. The final column skips the atlas and donor substitution. Standard error relative to reference was 0.097%, 0.119% and 1.044%. These are development probes, not full-view qualification.

| Scene | Transfer1 | Accurate light on accepted taps | 32 exact hits at probe |
|---|---:|---:|---:|
| Gallery | 19.206 / 84.221 | 15.376 / 84.717 | 6.751 / 98.366 |
| Textured | 24.962 / 78.686 | 21.253 / 78.913 | 6.347 / 99.751 |
| Nocturne | 97.862 / 2.138 | 88.657 / 11.855 | 29.584 / 85.913 |

Eight powered hidden-reflector comparisons against black cover 37,373 pixels with 2,048 probes and 4,096 reference rays each. Transfer1 returned 72.568% red, 40.765% Y error and lost 42 positives. Accurate supported taps gave 100.105%, 7.787% and zero lost. Exact 32-hit probes gave 99.936%, 109.227% and 932 lost, a warning against judging only mean energy.

The convex one-sided challenger moves boundary samples inside the original domain. Reference tap brightness rose to 98.159%, 87.796% and 13.626%. Live Gallery achieved 6.227% Y error and 97.905% brightness in the test view, yet hidden red remained at 71.769%. Across 28 views the independent segment checks found no blocked connection among 195,832,838 tested. Missing coverage was 645,385/25,804,800 in Gallery, 3,256,396/25,804,800 textured and 13,730,357/17,267,146 foreground in Nocturne. Reject convex clipping as a complete solution.

## Stationary replay

The same geometry and lighting as transfer1 now run with the existing identical-opaque proof enabled in **both** arms. A changed revision forces a draw. A submitted buffer acknowledges every recorded atlas copy. A rejected or omitted command cannot do so. Shadow, transition, combine and present work remains in the timings.

| Gallery 720p | Moving off → live ms | Increment | Paired P95 | Idle off → live ms | Idle increment |
|---|---:|---:|---:|---:|---:|
| Windows 840e630c | 0.466 → 1.418 | 0.952 | 1.149 | 0.483 → 0.515 | 0.032 |
| Duo 2 176c126e | 24.699 → 26.747 | 2.048 | 2.679 | 4.0592 → 4.0598 | 0.00056 |

Independent verification matched all 1,920 measured rows with the submitted pass records, including 960 actual stationary transitions. A single short block only. The Duo 2 idle pairs differed by +0.05049 and −0.04937 ms, with paired P95 +0.91474 ms. All 2,056 tour and partition images agreed with transfer1 by hash and channel sum. Every moving sample redrew. The partition invalidated immediately, with three conservative redraws on Windows and five on mobile followed by cold key establishment. Neither case proves reuse on animated materials, general camera effects or a moving occluder.

The separate fixed-camera test (Windows 7c12de55 and Duo 2 e909c575) moves the lamp at tick 19, switches off at 37, restores at 55 and returns at 73. Both arms redrew exactly those ticks and reused the other 77. All 18 blackout pairs matched. The first relit frame reproduced the previous powered image exactly. The initial mobile replay incorrectly expected fixed memory. Each change used a new fenced slice, increasing the counter from 815,552 to 1,864,128 bytes in four increments of 262,144. The revised replay checks the actual increments and their timing. Windows reused the same slot, 803,360 bytes.

## Clipped regions and transport

An independent ceiling fills each original per-triangle contact region with accurate light at its own interior point. At tick 12 all tested positives survive. Gallery and textured gave 1.839% / 100.284% and 2.556% / 99.772%. Nocturne gave 15.613% / 105.916%, just outside the development screen. Hidden red was 101.609%, Y error 10.871%, no missing probes. This cannot justify an unlimited array. At 25 cm, same-chart support, an incompatible subset of 55,868 out of 227,463 Nocturne leaves puts a lower bound on resident samples for one shared anchor per whole leaf. Even without blockers or normal variation this exceeds 32,768. It does not bound active visibility or general interpolation.

Three reductions of 1,024 geometric rays to 32 relighting entries per site ran with the one-sided Gallery layout. Nearest-to-centroid representatives gave 93.363% red and 13.772% Y error, a fixed draw per stratum gave 76.536% and 24.567%, shared visible donor averages gave 94.454% and 15.031%. All retained 2,048 positives. None cleared both brightness and error. Replacing a donor by an average still requires each endpoint to be reachable. These are CPU replay controls only. Construction takes seconds and the edge storage still scales with all sites.

## Variable-width player

[Paired Windows Gallery](transfer-variable.mp4), same scale, cadence and ordering as transfer1. Build 36ce1fc7, archive abc6d894, live selector 9 and matched stationary reuse. Prepare 1,024 directions per row. Pack a donor index and positive mass into three bytes. The 4.2 MB limit includes the row offsets. In Gallery this left 796,337 links for 18,277 sites and 16,384 donors. The field retained 5,647,683 bytes. Reported host and GPU counts of 6,096,279 and 1,327,648 bytes exclude mirrors, cubes and parts of startup.

Independent verification matched 726 images by hash and sum. The off arm agreed with transfer1. All 327 powered samples gained with no channel decreases, all 36 blackout samples matched. Restoration at tick 361 changed 873,375 pixels. The plinth and floor look more continuous at 104 and 184. Dark edges persist near the bench and reflector. The verifier matched 960 timed submissions. Moving mean rose from 0.462088 to 1.651972 ms (+1.189884, paired P95 +1.417300), recording +1.182286, GPU +0.162393, idle mean +0.037156. Tick 12 gave 4.331% Y error and 99.951% brightness. The hidden test missed with 108.451% red and 19.802% error, zero positives lost. Retire this reduction before a phone install.

### Why Nocturne went dark

Apply the same algorithm at all 227,463 clipped region anchors. This is a CPU diagnostic. The 232,922,112 initial directions yielded 40,746,237 front hits without accepted substitutes, 835,382 links (3.67 per row), 13,773,114 retained field bytes. The full pilot was rebuilt and compared element for element. The following results use the same 40 weighted probe rows, same denominator and same independent reference as tick 12. Older logs label the live row “live32” regardless of method.

| Stage | Y error | Brightness | Lost positives |
|---|---:|---:|---:|
| Exact 1,024 directions at each anchor | 17.079% | 105.797% | 0 |
| Keep hits only on triangles represented in the pilot | 45.134% | 61.860% | 0 |
| Also require one of four nearest candidates to pass the guards | 51.187% | 52.456% | 0 |
| Use that candidate's radiance | 51.684% | 49.985% | 0 |
| Compress the row | 50.489% | 54.605% | 1 |

Of 40,960 directions, 15,479 hit a front face, 5,339 had no represented triangle and 1,899 failed the four-candidate search. The remaining mass of 8,241 was carried by 324 links. A failed search cannot rule out another valid point. Missing triangles caused the largest drop. The independent replay reproduced all five stages.

### Can we store exchanges between surface groups instead?

The [witness test](../../../../src/rendering/gi/charts/exchange_bound_test.go) requires a stored two-way record covering each mutually visible pair of diffuse anchors on different charts. Each endpoint group stays within one chart, with diameter at most half the minimum separation. Two pairs whose endpoints differ by more than this bound on either side cannot share a record. Farthest-first spacings identify such pairs without building the whole hierarchy. On Nocturne at least 583,783 records cost 4,670,264 bytes at eight bytes each, over the 4 MB allocation. At a quarter separation this rises to 1,552,589 records. The half-separation bounds for Gallery and textured (29,093 and 29,765) are inconclusive.

The challenger permits a 16-byte mask over spatial groups of eight anchors per chart. Require a mask for each terminal pair with both a reciprocal clear and definitely blocked facing connection. No subterminal refinement or cross-terminal packing. Nocturne required at least 305,519 masks alone (4,888,304 bytes). Of 575,542 seeded blocks, 180,451 were discrete clear and 89,572 uncertain. Allowing the cheaper of masks and full interactions for the remaining witnesses gives at least 6,456,000 bytes. Gallery and textured lower bounds were 148,256 and 158,592 bytes. Independently reproduced. These are conditional storage results on discrete segments. They say nothing about all-segment clearance or other groupings.

## Relighting actual hits

[Windows Gallery recording](transfer-quadrature.mp4), selector 10, 3a44f7ae and abc6d894. The 5-byte record stores the winning triangle, the direction index out of 4,096 and the positive mass minus one. At preparation each packed endpoint must exactly reproduce the triangle and both barycentrics. Relighting repeats the primitive test, samples textures and checks the actual lamp segment. No hit-point substitution. Bins split by variance in position, normal and diffuse color. Keep at most 48 hits per row and one million overall. Gallery retained 559,038 hits for 18,277 sites, 4,933,485 bytes in the field, 5,372,077 reported host bytes and 1,327,648 GPU before separate mirrors, shadows and uncounted peaks.

The independent audit matched all 726 images and 960 measured submissions. The off arm and camera and lamp witnesses agree with variable. All 327 powered pairs gained, all 36 blackout pairs matched. Tick 361 restored 873,384 pixels. Total RGB increase over off was 2.13% greater than variable, with little persuasive visible improvement. Dark strips by the step, plinth and panel persist. Shadow stair steps are present in off too.

Moving 0.616196 → 56.831172 ms (+56.214976, paired P95 +57.410100, recording +56.094742). Idle +0.424575, with individual pairs +0.776319 and +0.072831. Reject for moving cost alone. Cost excludes cold construction. No mobile run of this solver.

### Correcting the initially favorable result

TestHitQuadrature granted free endpoints. It held feature partitions fixed when isolating the reflector and used the original center positions. The live operator reconstructs clamped barycentrics, which can change the direction scramble. A black edit rebuilds the color-dependent partition and can change unrelated samples. **Withdraw the frozen 96.262% red / 14.588% error result as evidence for the player.** At 17 hits in Nocturne, the same diagnostic gave 8.006% error / 100.309% brightness at actual probes versus 20.178% / 103.130% at the clipped anchors. This optimistic density presumes only 55,868 sites. At 227,463 sites the pool permits four. No claim of that accuracy in play.

| TestTransferEnergy, rebuild after black | Tick 12 error / brightness | Hidden red / Y error | Minimum signed red change |
|---|---:|---:|---:|
| Actual quadrature operator | 5.572 / 102.092% | 90.498 / 45.556% | 0.000244 |
| Partition by welded geometry alone | 8.340 / 105.083% | 91.325 / 16.795% | 0.004186 |

Both scored 2,048 strictly positive red changes after tightening the verifier to include negative values as failures. Both miss. These are CPU tests using the actual preparation and lighting function on exported geometry. The Windows capture above uses the first row only.

### Pricing lamp visibility

A conservative cube with 202 × 202 cells per face retained 1,958,592 bytes. An exact test of 131,072 lamp segments per scene found zero false clear or blocked classifications. It left 60.98% undecided in Nocturne, projecting to 397,475 fallback tests per million front hits in this distribution. Gallery and textured project to 35,980 and 60,464. The samples come from a separate first-hit reservoir.

The independent cone test clipped blockers against each lifted donor triangle. Testing 393,216 segments found no mismatches. In Nocturne, 17,331 facing donor triangles required 36,894,277 BVH visits and 476,101 clipped pairs. The IDs and offsets alone take 1,097,438 bytes. Retaining all four projected inequalities instead costs 22,998,084 bytes. Even with groups of endpoints the sample mix projects to 324,695 unresolved paths and 9,050,191 extra triangle tests per million front hits. Neither test establishes device throughput.

## Directional light in free space

The next comparison gave each incident field point 16,384 cosine rays per requested receiver normal with exact material and point-light visibility. It also granted free visibility for interpolation from the actual lifted receiver, only accepting outward segments to the sample. Both tests use the same tick 12 and hidden controls. No encoding, native addressing or runtime performance assumed.

| Placement | Gallery Y error / brightness | Textured | Nocturne | Hidden red / Y error |
|---|---:|---:|---:|---:|
| 0.5 m trilinear grid | 7.692 / 104.631% | 12.529 / 108.575% | 30.653 / 72.768% | 99.953 / 12.114% |
| Near surfaces, four closest visible neighbors | 2.035 / 99.907% | 6.021 / 96.105% | 24.944 / 87.463% | 101.481 / 8.301% |

The regular grid left one positive Gallery point and three positive Nocturne points unsupported. In Nocturne only 6,176 distinct positions were needed because 120,153 out of 227,463 anchors could reach no eligible corner. A further 30,922 had under 20% weight before spatial normalization. Frozen support failed within 16,175 leaves even without a cell change. A clear connection to a probe alone does not prove it sees the same narrow opening.

The second placement adds a point up to 5 cm outward, stopping halfway to the closest wall when necessary, wherever no reachable point exists within half a metre. All sampled positives survived. Gallery and textured needed 3,616 and 3,686 points. Nocturne needed 24,298 vs 8,192 allocated and still missed quality. The 32-direction check at the public lamp found positive paths at 3,995 of those positions. Zero hits cannot establish a permanently black origin.

## Shared surface response

[Gallery tour](transfer-shared.mp4) compares matched GI off on the left to live on the right. Same 363 consecutive samples and edit as transfer1. Windows player 87d20e92, archive abc6d894, Duo 2 research APK 499cc6b5, selector 11 with matched reuse. The [raw evidence](transfer.zip) includes the submitted rows, images by hash and sum, and isolated black comparison.

Start with a centroid per original triangle. Distribute up to 16,384 more points by area with regular triangular subdivisions. Trace 4,096 cosine directions per receiver and keep the full denominator. Group valid hits by donor. Store at most 128 positive weights per receiver and at most 1,250,000 links in total. A four-byte entry selects a validated point or a visible average and a mass. Re-evaluate actual lamp segments at donors on each update. Material edits leave this geometric selection invariant.

| Gallery 1280 × 720 | Moving increment ms | Paired P95 | Idle increment | Recording increment in motion | GPU increment in motion |
|---|---:|---:|---:|---:|---:|
| RTX 4080 SUPER | 1.648 | 1.951 | 0.863 | 1.293 | 1.303 |
| Physical Duo 2 | 2.044 | 2.690 | 0.003 | 5.279 | 2.044 |

One off/live/live/off block per route on each device, 32 warm and 120 measured per launch. Independent replay checked 960 submissions per device. Phone means moved from 24.702 to 26.747 ms. The two idle differences were +0.056 and −0.051 ms, paired P95 +1.384. Opaque added 1.925 ms moving. Recording overlaps device work. Desktop moving halves both failed at +1.658 and +1.638. The first live GPU block fell from around 2 ms to 0.228 in its last 30 samples. Idle halves added 0.435 and 1.291 ms despite all opaque work skipped in both arms. Combine, shadows and blit added 0.353, 0.172 and 0.051 ms. The stationary transition itself added 0.00002. Clock changes after long preparation are a hypothesis. Keep all rows.

All 327 powered samples gained on both devices. All 36 blackout samples matched. The 151-sample door sequence gave 71 identical sealed and 80 positive open pairs per device. First response on ticks 41, 81 and 121. Open mobile gain totaled 36,574,954 RGB codes. Door changes still trigger seconds of preparation outside the warm timing. There are visible dark bands along contacts and jagged direct shadows in off. The packaged Windows black control used the same player and a separate validated 5/5 editable Gallery archive with a single changed tint. All 220 hidden off samples matched. All 37,373 patch pixels gained red, with mean RGB code increases of 2.571, 0.170 and 0.063.

Gallery used 15,440 donors and 18,277 receivers, 1,242,836 allocated links and 116,735 unsupported front hits. Field 6,536,372 B, reported host 6,984,968 B. Windows GPU 1,327,648 B plus 3,145,728 B cube and 64 B mirror. Phone 1,864,128 plus 3,194,880 and 2,097,152. Nocturne retained 14,736,824 B in the field with 46,594 donors and 17,429 receivers. All omit some preparation and lifetime costs.

The rebuilt Gallery reflector test gave 97.847% red, 12.336% Y error and 2,048/2,048 positive, minimum linear red 0.004096. Tick 12 error / brightness in percent was 5.638 / 102.038, 18.574 / 84.631 and 87.758 / 12.922 for Gallery, textured and Nocturne. The latter two lost 3/48 and 28/40 positives even with reference taps. Keep this as the best tested Gallery hidden response. Reject as a complete design.

## Surface pieces

Remove the grid from contact partitioning. Split the original projected triangle into convex pieces against finite obstacles in the surface and lifted planes. The first construction missed seven textured probes on the two floor triangles and one Nocturne probe, reaching the depth limit 1,790 times in Nocturne. Splitting busy areas along their longer axis before processing local obstacles cut unknown Nocturne area from 13.090% to 1.607%. Still 1,061 exhausted splits. Of 491,337 tested interior-to-anchor segments none crossed an obstacle. 82 were skipped. Independent replay included the 5 µm lifted gap and 1 mm control.

Give small pieces one point. Larger pieces have their own 25 cm lattice with each sample placed inside the local footprint. The following compares reference taps to replay on only the selected taps with the full shared donor basis. Grant 128 entries per queried tap even where the full field cannot afford them. Same public probes, Y error / brightness in percent. The hidden column uses Y error / red energy. All sampled positives survived.

| Light at taps | Gallery | Textured | Nocturne | Gallery hidden |
|---|---:|---:|---:|---:|
| Independent reference | 0.318 / 99.852 | 0.635 / 99.615 | 9.098 / 95.718 | 8.405 / 101.834 |
| Exact 4,096 hits | 0.301 / 99.853 | 0.621 / 99.627 | 9.246 / 95.687 | 7.254 / 100.949 |
| Require visible substitute, shade original | 0.340 / 99.809 | 0.673 / 99.569 | 24.870 / 76.616 | 7.569 / 97.478 |
| Shade actual substitute | 0.446 / 100.166 | 0.667 / 99.928 | 26.363 / 74.947 | 7.593 / 97.162 |
| Packed shared response | 2.386 / 102.284 | 4.430 / 100.762 | 24.951 / 76.406 | 18.495 / 111.477 |

Nocturne loses 19.071 points of brightness just requiring a reachable replacement. Compression dominates the hidden Gallery error. The 36,308 roots, 200,997 nodes and axes already take 5,327,028 B before mesh identity. The initial three-coefficient estimate for large pieces did not represent the quality test. The actual census found 103,469 constant pieces and 26,996 larger pieces. Rectangles cost 5,542,996 B support and 3,863,664 B publication. Removing unused slots and duplicates leaves 404,206 physical samples, costing 6,723,496 and 3,233,648 B plus 6,467,296 B for separate 16-byte queries. Five MB would buy only three four-byte links per sample. Gallery and textured used 33,095 and 34,986 distinct samples. Reject this resident layout. Keep the contact and exact-light tests.

## Exposed surfaces

The exposed boundary is a useful guide to where to spend light samples. It cannot prove that a particular path is visible. All these checks retain every original ray blocker, the lifted origin, the donor-side segment and original face identity. Uncompressed CPU replay only. One public development view per game plus the hidden delta.

| Donor selection | Nocturne at represented faces | After visibility guard | Actual samples | Actual Y error |
|---|---:|---:|---:|---:|
| 46,594 regular donors, four nearest | 95.687% | 76.616% | 74.947% | 26.363% |
| Same, search whole triangle on failure | 95.687% | 76.954% | 75.414% | 25.906% |
| 65,534 exterior positions by area | 69.567% | 68.088% | 68.148% | 32.368% |
| 65,535 exterior positions with fragment coverage | 95.687% | 93.660% | 93.802% | 9.289% |

The last two use the same 80,162 convex exterior fragments, 1,151.8665 m². Split around the longest axis with balanced area, placing a representative in each resulting piece. Area alone leaves 56.6636 m² without points and only 7,712 original triangles represented. Reserving one point in the largest exterior piece of every remaining triangle and one per fragment of at least 1 cm² costs 44,838 positions before area subdivision. It covers 31,910 faces and leaves 0.1516 m² unassigned. Gallery and textured give 0.324% / 99.930% and 0.597% / 99.705%. The rebuilt hidden control gives 7.180% error at 100.986% red. No lost sampled positives. Nocturne still falls short of 95% brightness. The exact estimate on those same taps was only 95.687%. Preserve reference uncertainty. A five-vector donor record plus two RGB arrays at this count alone cost 5.50 MB, over the 3 MB trial allocation. Do not promote it.

Independently, 1,125 certified closed convex volumes allow removal of entire spatial pieces strictly contained in another solid, including the two receiver lifts. All 363 public camera near pyramids and lamp positions were separated from each certified volume. This does not prove an arbitrary eye, first hit or edited source is outside. In Nocturne this conditional reduction removes 193,812 samples and 83,100 branch nodes. The remaining 210,394 distinct points can spend only 23.76 bytes each on associations. Dense support and publication would cost 3,777,660 and 2,005,792 B before mesh streams, staging, retirement or CPU points. Neither smaller scene had any removals. The unknown 52.5087 m² in Nocturne is still unknown.

From the reproduction setup below keep both piece switches enabled. Set `KAIJU_GI_EXPOSED` to `all`, `area` or `cover` in turn and run `TestPieceLight`. The original shared control printed in those runs is unchanged. Compare the substitute line, before row compression. Use `TestExposedPieceCost` for the independent receiver count.

An independent test of the same 40 positions and coverage weights used six seeds at 65,536 rays each. Mean reference Y changed by +0.0034%. Holding the original numerator fixed gives 93.799% brightness with a 95% t interval of 93.662–93.936% including rounding. Reference sampling noise cannot explain the miss. This excludes spatial sampling, transport noise and systematic error. Run `TestNocturneReferenceUncertainty` with the same chart input and gireference tag.

## Nocturne in motion

Same archive be0b8b7f, current gameplay on isolated copies. Both disk validations passed with 16 entities, four components and 2/2 editable materials. A full Go build cache initially prevented discovery, followed by a cold validation timeout. Cleared the full R: cache, warmed component discovery and repeated. The second copy initially lacked its SDK build directory. Restoring it cleared the reported missing components. Original game content unchanged.

Selector 7 CPU transfer with 16,384 direct samples, 11,085 receiver sites, 32 fixed links each. Enable matched stationary reuse in both arms. No prior GPU tracing workload on the phone. Separate 363-sample captures with 327 powered gains and 36 identical blackouts on both devices. The first pair used Windows 3f2847f8 and Duo 2 d6bcf187. All 726 Windows images matched the prior transfer1 control. All 363 phone off images matched earlier controls. The total powered RGB gain was only 0.00847% on Windows and 0.00834% on the phone. At tick 12 just 205 Windows pixels gained more than four levels in any channel. Even at the strongest tick, 151, this was 995 out of 921,600. No convincing transfer on the carpet and figures.

| 1280 × 720, ms | Moving off → live | Mean / paired P95 increase | Idle off → live | GPU / opaque / recording increase in motion |
|---|---:|---:|---:|---:|
| Windows | 0.552 → 1.946 | 1.393 / 1.695 | 0.487 → 0.513 | 0.036 / 0.033 / 1.424 |
| Duo 2 | 58.932 → 63.980 | 5.048 / 5.699 | 8.400 → 8.343 | 5.035 / 5.010 / 8.950 |

Independent replay of 1,920 submissions, 32 warm and 120 measured off/live/live/off per route. Retained six point shadow faces, sky updates on submitted sequences 62–64 (Windows) and 62–66 (phone), and transitions in place of idle opaque. Phone moving paired halves +5.013 and +5.083 ms. The idle paired P95 was +1.119 ms. A negative mean in one short trial cannot establish savings. Opaque alone took 50.418 → 55.428 ms in motion. Phone CPU 14,277,716 B, GPU 8,000,100 B, mirror 2,097,152 B, cube 3,194,880 B sum to 27,569,848 B before uncovered peaks.

### Depth first

[Paired Windows tour](transfer-depth.mp4) at 30 fps with off left, live right. Same archive, selectors, 720p, 32 warm and 120 measured off/live/live/off. Add `--opaque-depth` to both players, replay and APK build. During redraws the depth pass rejects hidden fragments before expensive PBR. Reusing the opaque result requires identical depth pipelines as well as the stationary proof. Depth counters include recorded commands even when a submission replaces the entire pass by transitions. Independent checks matched all 1,452 pixel digests, RGB sums, camera and lamp states and all 726 Windows PNGs to the previous comparison. Phone reported 328 uploads of 524,288 B. [Raw records](transfer.zip) include both controls.

| Device and build | Moving off → live ms | Mean / paired P95 increment | GPU / record increment | Idle increment |
|---|---:|---:|---:|---:|
| RTX 4080 SUPER 2ea7a700 | 0.45752 → 1.91882 | 1.46130 / 1.61830 | 0.01850 / 1.45444 | 0.02968 |
| Surface Duo 2 c4bd58d2 | 22.66493 → 24.05289 | 1.38796 / 2.24682 | 1.46951 / 6.98689 | 0.02050 |

Phone opaque now takes 14.058 → 15.523 ms. About 1.53 ms of GPU headroom remains relative to the diffuse goal if nothing else grows. About 42 FPS live in a short trial. No sustained verdict. Neither device recovered any missing light. Desktop misses moving mean and P95. Keep this matched pair for CPU comparison.

### Why desktop missed

A separate four-worker CPU replay timed 32 warm and 120 measured ticks including worker joins, with results checked against the normal path on every tick. Host pack uses an ordinary mirror. These are separate runs, excluding graphics recording, driver, transfer and GPU. Exclude the first replay overlapping a build. Entries are means in ms.

| Scene / method | Lamp | Reduce | Gather | Pack | Independent Update + pack |
|---|---:|---:|---:|---:|---:|
| Nocturne transfer1 | 1.374 | 0 | 0.156 | 0.235 | 1.685 |
| Nocturne shared | 2.703 | 0.255 | 0.688 | 0.374 | 3.957 |
| Gallery transfer1 | 0.816 | 0 | 0.174 | 0.284 | 1.313 |
| Gallery shared | 0.560 | 0.130 | 0.685 | 0.354 | 1.738 |

Exposed basis relighting alone costs 4.104 / 4.437 ms mean / P95 in Nocturne and 2.232 / 2.614 in Gallery. Six independent 65,536-ray reference seeds in TestNocturneReferenceUncertainty give a corrected 93.799% brightness, about ±0.137 percentage points at 95% confidence due to reference noise alone. No plausible recovery from that noise. The next Windows comparison moves the unchanged sparse operator to the graphics queue to measure how many current direct samples can be afforded. It cannot repair missing spatial support on its own.

### Graphics queue

The Windows-only `--transfer device` player uses the same selected points, lifted segment, diffuse color, emission and 32 first-hit links as transfer1. The first compute dispatch tests up to 16,384 direct segments against the world escape tree, then the second gathers and packs into a permanent buffer copied to the atlas. One point light or none. Each changed frame carries two 64-byte pushes, no synchronous readback. GPU spans include both phases inside opaque. The prior CPU control remains available via `--transfer live`. Use `--stationary reuse` and, for Nocturne, `--opaque-depth`. Same archives, 720p, one short off/live/live/off block for each moving and idle route. [Raw evidence](transfer.zip).

| Player | Moving off → live ms | Mean / paired P95 increase | Idle off → live | GPU / recording increase |
|---|---:|---:|---:|---:|
| Gallery 48495be8 | 0.456150 → 0.484372 | 0.028223 / 0.109400 | 0.487208 → 0.512525 | 0.034438 / 0.025413 |
| Nocturne 99474047 | 0.442548 → 0.464588 | 0.022040 / 0.102701 | 0.419091 → 0.435117 | 0.090782 / 0.016489 |

Independent verification covered all 1,920 measured submissions and 1,452 motion frames. Both tours triggered 328 updates and matched all 36 blackout samples. The [Nocturne recording](transfer-depth.mp4) remains pixel exact. Gallery off matched, 375 individual live channels differed by one level over 40 frames. Lamp edits at 19, 37, 55 and 73 and 71 sealed and 80 open pairs matched CPU. Run `TestTransferDeviceReference` in charts with gireference,surfacegi, chart exports and KAIJU_TEST_VULKAN=1. Across three games, seven updates each including a removal and return, the GPU agreed on 94,773 clear, 99,990 blocked and 149,301 skipped. No failed FP32 comparisons, 14 positive channels one half step apart, exact black. Nocturne GPU 11,960,824 B before separate shadows, mirror and deferred lifetimes. The CPU counter includes the simultaneous operator and serialized copy, excludes parts of preparation and the temporary geometry pack (112 bytes per face minus 32, plus 28 per face for sort input).

Retain the execution path. It shortens the measured desktop critical path at equal visible quality. Gallery still has dark strips. Nocturne remains nearly black. The new contact comparison uses separate filtered rectangles and exposed endpoints. The dense version is a desktop diagnostic, already above the planned mobile association budget.

### Contact rectangles

[Nocturne](transfer-piece-nocturne.mp4) and [Gallery](transfer-piece-gallery.mp4). Off on the left, live on the right. Each edit contains 363 consecutive ticks at 30 fps scaled to 1920 × 540. Use the same public starting conditions and `--transfer pieces`, `--transfer pieces-zero`, `--stationary reuse` and, in Nocturne, `--opaque-depth`. RTX only. Keep this player for its improved coverage. Reject its transport quality. The uncompressed field cannot fit mobile.

Stock and Studio programs now read the original first corner's flat triangle frame and descend at most 16 splits in the local plane. Clamp texture filtering inside the selected private rectangle. Use one constant on small regions and 25 cm samples elsewhere. All original occluders remain. Unknown branches return black and count against quality. One point lamp, exposed donor selection with the original guard and 32 cosine directions per sample. Original editable materials recooked through Studio on disposable copies using a fresh exported SDK and converted mesh cache. Initial stale mesh and SDK errors cleared. Disk validation passed 5/5 and 2/2. The generated shader introduced three NoContraction decorations. The stationary proof now recognizes the validated arithmetic forms with negative tests. The asset round trips described below concern earlier versions.

| Build / archive | Moving off → live ms | Mean / paired P95 increase | GPU / record increase | Idle off → live ms |
|---|---:|---:|---:|---:|
| Gallery 8501df55 / c6a97b29 | 0.417186 → 0.463277 | 0.046091 / 0.1411 | 0.059651 / 0.033800 | 0.445642 → 0.482403 |
| Nocturne 8f570f51 / e804b857 | 0.407210 → 1.296398 | 0.889188 / 7.4671 | 0.734495 / 0.018778 | 0.401767 → 1.233659 |

One 720p block per route. Retain the spikes. Nocturne direct shadow and combine times drop by about 10× during the first part of each live timing. Idle opaque work and uploads are both zero. A clock ramp after long geometry preparation could account for this, but we have no clock trace. CPU replay built the Nocturne partition and donors in about 2 s and the rows in 3.1 s on four workers. The host operator alone uses 43,698,660 B, the packed buffer 43,050,720 B. Serialize directly into the mapped allocation. Reported CPU 54,680,608 and GPU 67,390,248 plus shadow 3,145,728 and mirror 64 total 125,216,648 B before other scratch and retirement. These counters include estimates and nonconcurrent ranges. No peak claim.

Mapped zero matched all 363 off frames in each game. Live gained on 327 powered ticks and matched all 36 blackouts per game. Gallery door 71 sealed identical, 80 open positive. Fixed camera lamp redrew on the same four edits. At Nocturne tick 12, 97,620 pixels now change by more than four codes in a channel, up from 205. At 151 the count goes from 995 to 103,216. Both still have sparse, jagged direct shadows.

| Scene | Sites / donors | Unresolved depth cuts | Tick 12 Y error / brightness | Lost positives |
|---|---:|---:|---:|---:|
| Gallery | 35,668 / 65,532 | 0 | 3.232% / 99.254% | 0/48 |
| Textured, CPU only | 37,911 / 65,532 | 10 | 4.183% / 99.215% | 0/48 |
| Nocturne | 438,371 / 65,535 | 1,061 | 30.564% / 82.151% | 1/40 |

Run TestPieceTransferReference, TestPieceAtlasReference and TestPieceLight with the spatial piece switch. The fixed 32-link hidden Gallery response returned 31.036% red with 70.018% Y error and 49 missing positives in 2,048. Checking the tap coordinates and weights against the previous probe-only experiment gave a maximum L1 difference below 0.00000026. At 4,096 directions nearest-four gave 100.687% red and 7.121% Y error, but Nocturne still had 93.626% brightness versus 93.802% after exhaustive search. **Stop before fitting 16 weighted links to that distribution.** The optimistic uncompressed answer already misses. No credit for cancellation after compression.

Independent audit of the contact player and the preceding graphics queue control verified 5,760 submissions and all 2,904 retained PNGs. Total powered RGB gain against off grew by a factor of 79.257 in Nocturne and 1.233 in Gallery. At Gallery tick 25 an eight-level change across adjacent pixels on the right wall is absent in off. Among 35,790 equal-off horizontal pairs in the inspected region, 206 gained jumps over two codes. This is a visible seam regression. Mapped zero moving mean / paired P95 / idle increments were 0.011610 / 0.098900 / 0.012675 ms in Nocturne and 0.026886 / 0.102200 / 0.022706 in Gallery. Preparing a replacement Nocturne field before releasing the previous one overlaps two 43,050,720 B buffers, two address tables of at least 7,328,304 B and one 28,055,744 B host link array. This alone requires 128,813,792 bytes. The path fails peak for same-size replacement.

## Projected exchange

Uncompressed diagnostic using exactly the private atlas probe positions. The actual geometry partition emits oriented convex patches and real relighting points. At each receiver, require a first hit on the donor's original face along the segment to its center. Integrate the projected solid angle of its horizon-clipped polygon by oriented great circle edges. Limit total incident transfer to one and count pre-limit excess. No sky or missing path redistribution. Challenge with four equal-area child polygons per parent, each with a new direct and indirect segment. This tests partial occlusion and within-patch shading. Run `TestPanelFactor|TestPieceLight` with gireference, chart exports, KAIJU_GI_SPATIAL_PIECES=1 and KAIJU_GI_EXCHANGE=1. For the challenger add KAIJU_GI_SUBPANELS=1. [Logs](transfer.zip).

| Anchor lighting | Gallery | Textured | Nocturne | Hidden Y error / red |
|---|---:|---:|---:|---:|
| Full projected parent, Y error / brightness | 0.355 / 99.782% | 0.643 / 99.636% | 9.622 / 95.504% | 6.920 / 101.599% |
| Four children | 0.317 / 99.804% | 0.631 / 99.633% | 10.190 / 94.828% | 6.747 / 101.059% |

All positive probes survived both. Nocturne parents accepted 641,113 connections for 125 taps and clipped two sums above unity (maximum 1.000378). Children accepted 2,553,337 and clipped one sum (1.012285). Parent support overcounted 0.01626 and missed 0.02527 projected mass per tap in the child census. The unweighted green sum before clipping on child support rose from 1.534 at parent color to 1.595 with relit children. The parent brightness margin does not survive this test. Do not treat the dense evaluation as affordable. Nocturne would start with 28.7 billion potential pairs. A 28 MB association budget after four bytes per row covers fewer than 15 weighted links per tap, mobile fewer than two. Reconsider the spatial field itself.

The independent TestPanelReferenceUncertainty rerun used one fixed numerator per method and six 65,536-ray reference seeds on the same 40 probes. Parent 95.500% [95.362, 95.640], children 94.825% [94.687, 94.963]. 95% intervals include ray uncertainty alone. The control miss survives. New separate Studio saves and reopens in the two recooked private player copies changed Plaster roughness 0.86 → 0.38 → 0.86 and NocturnePaint 0.76 → 0.38 → 0.76. Both restored file hashes matched. Before and after disk checks and each reopen passed 5/5 and 2/2.

## Ruled interpolation

Use TestPieceLight with KAIJU_GI_RULED=1, KAIJU_GI_SPATIAL_PIECES=1 and the same inputs. Sweep each convex piece along its diameter and interpolate across the chord at each station. Recheck all sample positions against the original FP32 partition. TestRuledCost counts 370,057 texels vs 438,371 in Nocturne. With full burial in a certified convex volume and exterior eye and light assumptions this falls to 179,986 and 168,226 distinct queries, 5.84 MB addressing plus a 2.10 MB image. Eleven anchor fallbacks before exclusions, none unresolved. Gallery rose from 35,668 to 42,621 and textured from 37,911 to 44,923. No GPU timings.

| Nocturne | Y error | Brightness |
|---|---:|---:|
| Independent tap light | 19.932% | 110.964% |
| Projected parent | 16.996% | 107.642% |
| Projected children | 21.431% | 110.778% |

No lost positives. Independent light gave 99.921% Gallery, 100.089% textured and 99.833% hidden red. Reject. KAIJU_GI_ERRORS=1 shows the largest absolute term on a warped contact at 328.27 vs 62.15 weighted Y. A smaller constant cost 99.97 of 222.43 weighted Y in both designs. Check the footprint integral before spending more on angular detail.

## Footprint integration

Use the same complete private rectangles. Inside each texel intersect its square with the original contact. Where that has no area, intersect the filter support instead. Small contacts use the whole polygon. Test its area centroid and average four equal-area strata at this address. Independent shadow and first-hit segments for each. No change to the real-time texture read. Run TestPieceLight as above without KAIJU_GI_RULED and with KAIJU_GI_FOOTPRINT=one or four. No positive losses and no tested fallback.

| Nocturne Y error / brightness | One | Four |
|---|---:|---:|
| Reference taps | 9.435 / 95.941 | 8.629 / 96.892 |
| Projected parent | 10.035 / 95.835 | 9.371 / 96.808 |
| Projected children | 10.461 / 94.918 | 9.936 / 95.608 |

Four passes this development screen. With children Gallery gives 0.418 / 99.801, textured 0.861 / 99.561 and hidden Y error / red 6.950 / 101.715. Nocturne red alone is still only 87.545% with children. Luminosity alone cannot establish color quality. Files foot-four-panel and foot-four-four both used children because the environment persisted. The clean parent replay is foot-four-parent. At 496 taps and 10,215,836 accepted child links, this cannot be stored directly.

### Shared visibility cuts

With four receiver strata and original parent patches, group nearby emitters in a binary hierarchy of positions and normals. Form area-weighted signals only from nodes with every donor visible to the footprint. KAIJU_GI_PANEL_CUT=full keeps the heaviest such nodes. Setting it to represent splits broad strata by mass × span and uses the largest fully visible group within each. No material or lamp data in those decisions. Allow 128 links on each smaller scene and 28 in Nocturne.

| Y error / brightness | Gallery | Textured | Nocturne | Hidden Y error / red |
|---|---:|---:|---:|---:|
| Full | 11.352 / 88.648 | 12.345 / 87.655 | 44.814 / 55.531 | 89.366 / 10.634 |
| Representative | 1.588 / 100.724 | 1.996 / 100.442 | 20.603 / 104.680 | 22.456 / 80.012 |

Reject both. The independent TestPanelMaskCensus measured 24 blocks of 16 exposed taps per scene. Nocturne averaged 314.12 distinct supports and 5,169.46 donors per block. Even allowing perfect coefficients for free within each support, paying four bytes per donor left an optimistic 28.050% / 58.800% projected mass at 345 / 1,932 bytes per block. This only bounds explicit lists for whole masks. It does not score relit energy or other ways to share work.

## Guarded player

Windows selector 15, `--transfer exposed` in the same private player commands. In Nocturne omit 57,923 whole regions strictly inside a different closed convex solid with all lifts and precision margins. Keep all blockers. Check exclusion of the camera, its near pyramid and every source from each used volume at runtime. The guard takes 1,006,656 bytes. Unsafe input rejects publication and forces a redraw. Tests cover camera intersection, jitter, source entry and return. All public tour poses passed. 231,875 taps vs 438,371. Same original contact tree with 1,061 exhausted branches. 512² atlas. Same 32 directions, so no remedy for energy or seam failures yet.

| Build and archive | Moving off → live ms | Increment / paired P95 | GPU / recording increment | Idle off → live |
|---|---:|---:|---:|---:|
| Nocturne d2fb6e3e / e804b857 | 0.392925 → 1.438702 | 1.045778 / 4.3762 | 0.965007 / 0.031587 | 0.397270 → 1.341776 |
| Gallery 2172370a / c6a97b29 | 0.439946 → 0.456982 | 0.017037 / 0.0936 | 0.059693 / 0.013338 | 0.449310 → 0.483022 |

[Records](transfer.zip). The verifier checked 2,904 source and candidate PNGs and all 1,920 measured submissions. Gallery and both off tours identical. Nocturne live differs on 292 frames, 3,639 pixels with 3,662 differing channels (1,847 down and 1,815 up), maximum one code. Failed exact agreement. Atlas address rounding after repacking is plausible but unconfirmed. No blackout difference. Gallery lamp and door all 464 records identical. CPU/GPU counters 36,277,848 / 47,057,064 B plus 3,145,728 shadow and 64 mirror in Nocturne. Peak still unresolved.

Repeated with nvidia-smi timestamp, pstate, clocks.gr, clocks.mem, utilization.gpu and power.draw at requested 10 ms intervals, no changes to clock settings. RTX moving +1.058124 / 4.1877 and idle +1.230387. The additional 960 submissions were also verified. The second run may have overlapped a CPU image audit. Approximate intervals ending at each CSV modification time show idle live at 210–270 MHz and 405–810 MHz memory, off at 2565 and 11501. Telemetry lag prevents per-frame attribution. A sharp speedup in motion still leaves failed full runs. Compare the identical geometry with optional preparation loaded at startup.

### Optional geometry preparation

One explicitly selected file produced by the same geometry builder. No materials, lights, camera states, colors or temporal results saved. Stream the unlit contact atlas, guard, donor sample coordinates and link IDs. Pin the digest, check the current geometry and order, validate data and recompute the digest while reading. Rebuild materials and the acceleration tree, test current lamp segments and run the same shader. File hashing before process launch can warm the OS cache. TestPiecePreparationIdentity, TestUnlitPrepared and the atlas tests cover geometry changes, material edits, invalid reads and corrupt streams. Reproduce with the commands in [Play](../../../../tools/gi-production/PLAY.md) on the same selector and add `--prepared FILE` to the Windows capture and timing commands. See [logs](transfer.zip). 40 MB file cap, no persistent second field for previous poses.

| Game, exe and geometry SHA prefix | Moving off → live ms | Mean / paired P95 increase | GPU / record increase | Idle off → live ms |
|---|---:|---:|---:|---:|
| Nocturne abfe4928 full runtime | 0.396052 → 1.229574 | 0.833522 / 5.0769 | 0.734881 / 0.025891 | 0.401328 → 1.615612 |
| Nocturne abfe4928 / 890136da | 0.398413 → 0.506923 | 0.108511 / 0.1801 | 0.183315 / 0.028631 | 0.392777 → 0.429012 |
| Gallery 2219abaf / e5dce15f | 0.432273 → 0.464005 | 0.031732 / 0.1148 | 0.059650 / 0.029398 | 0.451247 → 0.472079 |

Same game archives and short blocks as selector 15 above. 2,880 independent timing checks. Building and writing took 4,664.552 / 501.933 ms, 29,693,728 / 3,722,380 bytes on disk, mean loading and publication setup 178.727 / 54.770 ms. Uninstrumented runtime comparison has no separate build timer. Reported Nocturne CPU 35,944,200 B and GPU 47,057,064 B before separate cube, mirror and unknown peaks. Loading succeeds on the original Gallery door pose, rebuilds in 460.618 ms on movement, loads in 53.150 ms on return and rebuilds in 459.327 ms on reopening. The hitch fails seamless geometry changes. A first-frame change is distinct from latency.

Independent verification confirmed every tour frame (1,452), 464 Gallery door and lamp records and both 363-frame writer tours matched the guarded control by RGB hash and sum. File read counters exclude preparation overlap. Nocturne's 7,420,000 uint16 links include 280,462 unsupported hits and 22,291 all-zero rows including physical misses.

### Free-space moment matching

Replace broad tree nodes with actual first hits at each of the four strata. Preserve each placement's projected mass. Allocate at least one link per contributing placement, then favor larger mass per slot. Select equal positive terms to match the geometric cosine, falloff and visibility to 64 empty endpoints chosen from donor area and clearance. No lamp state, pixel history or reflectance in selection. Run TestPieceLight with the four-strata parent settings and KAIJU_GI_PANEL_CUT=kernel, then shifted for the independent offset.

| Endpoint offset | Gallery Y error / brightness | Textured | Nocturne | Hidden Y error / red |
|---|---:|---:|---:|---:|
| Quarter | 3.041 / 102.771 | 5.450 / 105.086 | 19.940 / 90.013 | 11.539 / 95.978 |
| Three quarters | 3.899 / 96.282 | 9.325 / 91.415 | 20.825 / 99.684 | 10.345 / 92.177 |

Reject. Even with unquantized weights, complete placement coverage and zero missing positives, the approach cannot predict within-object visibility changes. No integrated timing of this reduction.

### Masked packets

KAIJU_GI_PANEL_CUT=packet or interleave on the same four receiver strata and original donor patches. A 32-bit record gives a group of eight (13 bits), a mask of visible members and a positive aggregate weight rounded down (11 bits). Select the equal-weight subset of least squared error, admitting no unsupported paths. The unlimited version uses every group before weight rounding. The budgeted arm uses cumulative projected measure within each placement. Nocturne permits 28 groups (up to 224 directions) and the others 128 (up to 1,024).

| Group layout | Gallery Y error / brightness | Textured | Nocturne | Hidden Y error / red |
|---|---:|---:|---:|---:|
| Adjacent, unlimited | 0.446 / 99.808 | 0.891 / 99.662 | 9.146 / 96.298 | 6.969 / 101.770 |
| Adjacent, budgeted | 3.133 / 99.667 | 3.729 / 98.980 | 15.559 / 98.871 | 12.374 / 109.055 |
| Interleaved, unlimited | 2.665 / 98.559 | 3.028 / 98.095 | 9.702 / 97.083 | 8.664 / 93.705 |
| Interleaved, budgeted | 3.736 / 97.235 | 4.143 / 97.197 | 25.051 / 103.557 | 8.650 / 95.706 |

All sampled positives survived. Reject fixed-width full residency. Spreading donors within a record degrades the upper bound. The adjacent grouping warrants a separate demand calculation because the unlimited result preserves useful light.

### Paging and reverse delivery

TestPieceLight with KAIJU_GI_PANEL_CUT=paged grants 384 adjacent packets per active tap, 128 for large inputs. Gallery, textured and Nocturne Y error / brightness 1.198 / 99.312, 1.646 / 99.139, 8.890 / 96.753. Hidden Y error / red 7.505 / 99.574. No lost positive probes. Nocturne red 91.743% remains a warning.

TestExposedRowDemand, 28 public poses per scene. No missing known rows. Nocturne frustum peak 84,795, 4×4 conservative current depth 47,763 and exact visible taps 27,069. Combined with the previous pose 91,423 / 54,729 / 33,220. At 4 KiB, contiguous original rows, frustum peak and pair 50.51 / 54.55 MB with a 27.02 MB sparse jump. A separate 927,500 B directory is needed. Even the adjacent depth union at row granularity slightly exceeds the 28 MB allowance. Gallery and textured frustum pair 14.58 / 16.44 MB at 384 records. Count the CPU visibility and IO cost before adopting paging. Unknown coverage at tick 12 remains 71 / 2,102 / 1,126 pixels.

The independent TestPanelFanout on 24 blocks × 16 rows over 363 ticks estimates 3,710 mean lit packets during powered Nocturne frames. Explicit complete reverse mapping takes about 38 MB just for 16-bit block IDs. Granting the heaviest current contributions for 95% Y at 12, 46 and 136 costs 6.72–7.33 MB with masks alone before weights. Retire that explicit layout for mobile. Conditional extrapolation, no timing.

## Projected Gallery

[Gallery tour](transfer-packets-gallery.mp4) shows off left and live right at 30 fps, reduced from two 1280 × 720 images. Use PLAY.md, Windows packet transfer with stationary reuse. Player 00947788, archive c6a97b29, optional geometry 6df255b9 (56,225,664 B). Both saved copies validated with 5/5 editable materials. The first writer 61fcaf38 finished serialization after roughly 96 s but stopped on unregistered packet compute metadata. Repaired module registration, reflected bindings, dispatch and 56-byte lamp extent inside the reserved 64-byte push. Ran the loaded player and the runtime generator after movement. No cold-load parity claim.

* All 327 powered pairs rose and 36 blackout pairs matched. Four fixed-view lamp changes redrew on the correct tick, 77 reused. The black control c10d702e differs only in the reflector override. All 220 hidden off frames matched. At all 37,373 visible powered EastPier samples over eight test frames, the attributed red was positive. Mean RGB8 difference +2.655, +0.185, +0.059.
* Independent audit of 1,452 Gallery frames across the two variants. Across 176,158 projected diagonal samples, jumps of at least four codes fell from 37,378 to zero. Across 633,119 fixed-world temporal samples, residuals of at least four fell from 256 to zero. EastPier still has a mean 0.898-code diagonal difference against 0.264 on the parallel control, six large WestPier parallel outliers and visible shadow aliasing need review.
* TestPacketDeviceReference on the actual file in CPU mode found 7,259,753 positive terms, 51,133,986 members, 9,183 empty rows, maximum gain 0.999531. Checked 192,088 paths including 218 coplanar endpoint ties reproduced in the original traversal. Hidden reference 2,048/2,048 positives, 98.010% red, Y NMAE 8.198% with mean Y standard error 7.849% of reference. Standalone Vulkan replay remains unverified. Automatic approval review denied the verifier's elevated cache request.
* RTX 4080 SUPER, off/live/live/off, 32 warm and 120 measured each. Verified 960 submissions including all eight first rows. Motion 0.438502 → 1.282329 ms, mean +0.843827, paired P95 +0.957300, GPU +1.028693, recording +0.034040. Idle 0.447529 → 0.488157 ms, GPU +0.006247. A single short block gives little margin. 35,668 taps × 384 words, 65,532 donors, 1,441,160 reported CPU B, 61,666,332 GPU B plus 3,145,728 shadow and 64 mirror. Peak includes additional scratch and retired readers.
* Partition 71 sealed pairs exactly equal, 80 positive open. First changed image correct at 41, 81 and 121. **Opening stopped play for 89.757 and 94.648 seconds.** Reload on close 151.8 ms. Building a full second operator with the previous one still resident also threatens the 128 MB peak. Reject this lifetime for edits. Preserve the result as a fixed-world reference.
* Nocturne links alone would take 118.72 MB. On 2,048 sampled rows, shared high ID and mass bits, trailing-zero removal and optional run masks decoded all 262,144 terms exactly. Projected storage 48.91 MB including taps and offsets. Test selector 17 against full geometry. Keep lamp, material and depth work in the production game. A smaller file cannot resolve invalidation cost.

## Private lookup on Duo 2

Nocturne APK 87a9bc9d, archive e804b857, depth and stationary reuse. Selector 18 is exposed-zero, lookup only. Ordinary side-by-side install. No mobile solver or tracer. NDK 27.0.12077973. The first build ead4b05a failed exterior clipping after address allocation. Saved 35 failed samples and stopped the invalid run. Reuse the same signed distances for both the interval decision and the intersections, and compare signs directly. TestExteriorSignedCuts covers contact vertices and products rounded to zero. The same installed game then completed with 36,308 faces, 231,660 sites, 65,533 potential donors and no reported fallback. Device geometry counts differ from Windows.

The first capture had 11/363 different off/lookup RGB hashes. Eight off frames themselves differed from the earlier selector 7 baseline. Keep this miss open. Same motion and idle screen as Gallery, 960 timing rows total.

| Route | Off → lookup ms | Mean / paired P95 change | GPU / recording change |
|---|---:|---:|---:|
| Motion | 21.628970 → 27.981009 | 6.352039 / 7.513438 | 6.424601 / 1.558611 |
| Idle | 8.409221 → 8.382605 | −0.026616 / 0.870052 | −0.027607 / −0.015585 |

Opaque alone adds 6.431458 ms in motion. CPU 8,267,988 B, GPU 20,135,924 B, cube 3,194,880 B, mirror 64 B, 31,598,856 B total before additional scratch, retirements and live lighting. Reject the fragment tree and replacement mesh for the phone. The disabled run is already near 46 FPS. The required gain is at least 3.35 ms before relighting.

**Independent shared visibility challenge.** TestPhoneSharedRows with the spatial-piece settings. Use pilot hit identity and depth, local clustering and medoid refinement. Give each tap its best two shared groups, a private residual, free exact weights and all reachable donors. On Nocturne 6,104 rows × 128 terms plus 8 B/tap would take 4,980,248 B before free extras. At tick 12, only 22.347% brightness, 77.892% Y error, three of 40 positives lost. All four groups still miss. Textured 93.365% brightness. Gallery tick 12 passes but the hidden eight ticks have 20.621% Y error and 80.614% red. Reject this grouping even before charging the actual packing loss.

The repeat changed 12/363 pairs at different ticks. Fourteen off hashes and five lookup hashes changed between runs of the same executable. The larger errors also occurred with GI disabled. No attribution or pass yet.

**Constant material rerun.** With --material-texels, Nocturne APK fdbf991a and unchanged e804b857 archive, all four repeated 363-frame sequences gave the same RGB digest feb87624 as the previous stable off player. Independent raw checks confirm all 960 timed submissions. No drops. Motion 22.020115 → 28.518858 ms, +6.498743 mean, +7.427553 paired P95, +6.583853 GPU and +6.575770 opaque. AB and BA means +6.493 and +6.505. Idle 8.373363 → 8.348755, −0.024608 mean, +0.961771 paired P95. Mirror 2,097,152 B, total 33,695,944 B before other peaks. Keep this version for parity. The result does not identify the cause of the unmirrored instability. Reject this display before lighting work.

## Full Nocturne

[Paired tour](transfer-compact-nocturne.mp4), RTX 4080 SUPER, Windows selector 17, player 34aa3531 and archive e804b857. 363 pairs shown at 30 fps, off left, live right, reduced from two native 720p images. The solution relights 65,535 surface samples from current shadow segments, then gathers on 231,875 private addresses. Positive gain on 327/327 powered frames and exact blackout on all 36. The loaded player took 329.349 ms for initial preparation. It reported 7,939,236 CPU B, 79,973,796 GPU B plus 3,145,728 cube and 64 mirror. Additional transient, staging and retired allocations remain unqualified.

| Short block | Off → live ms | Mean / paired P95 change | GPU / recording change |
|---|---:|---:|---:|
| Motion | 0.405218 → 1.072093 | 0.666875 / 0.761600 | 0.767034 / 0.012729 |
| Idle | 0.390895 → 0.407010 | 0.016115 / 0.088100 | 0.004940 / 0.015510 |

**Construction.** Follow PLAY.md with unlit geometry export. The original 14 placements and 36,308 faces have geometry key c7509d4a. TestBuildCompressedGeometry, 10 CPU workers in 1,024-row batches, shared host load, took 828.55 seconds. Streamed 46,829,232 B to temporary storage. Table and taps add 1,855,000 B for 48,684,232 B connectivity. Packed dispatch block 59,828,572 B. Final geometry file 0583edd2, 62,610,452 B. The player can rebuild without the file, which would block on the same work. Substantial memory relief versus 118.72 MB of uncompressed links. This construction is unsuitable for edits.

**Independent rejection.** Set KAIJU_GI_PLACEMENTS, KAIJU_GI_PREPARED and KAIJU_GI_PREPARED_SHA256 to the absolute placement file, exported stream and full SHA-256. Run TestCompactNocturneReference under gireference with the chart inputs. Enable KAIJU_GI_COMPACT_DIAGNOSTIC=1 and TestCompactNocturneDonorAttribution for decomposition. Confirmed identical geometry and donor order after the clipping fix. All 29,680,000 words decoded and recoded exactly. Independently regenerated 305,920 words including every public probe tap. 12,884 empty rows, maximum gain 0.9999981. CPU return at 372 matched tick 12. These checks cover the data, not shader parity.

The sparse 28-view test fails 13 of 25 lit views. Two of 851 positives lack support. Aggregate Y error 15.777%, brightness 91.649%, worst Y error 24.712% at tick 124. At tick 61 the exact four-stratum ray result reaches 96.10% with 6.23% error. Unrestricted projected transport drops to 82.56% with 20.92% error. Packed transport gives 83.03% with 21.99% error. Relighting four children repairs one dominant loss at tick 123 but fails at 61 and worsens 91. Tick 121 already has a substantial loss before this approximation. Reject the assumption that one position represents a donor's current light. Do not spend the remaining time on word packing.

## Finite contact and first-hit check

Use the same placements, chart input and gireference tag as full Nocturne, KAIJU_GI_VISIBLE_REF=1. Independent CPU tests of geometry and radiance. No live GPU or held-out claim.

* TestFiniteHitScreen. Splitting only where finite blocker geometry intersects the lift region restored all 971 original probes. Of 17,267,146 foreground pixel centers, 9,914 remain unsupported. 261,988 rows and 170,191 leaves. All blockers remain. Four area strata per tap. With 192 cosine directions the 25 lit sparse views have 17 misses, 96.185% aggregate brightness and 13.777% Y error. At 16,384 rays per tap there are 12 misses, 96.364% and 9.067%. Neither loses a sampled positive. In 530,112 directions 197,977 hit fronts and 125,601 required lamp tests. Extrapolating those public rows gives 56.36 MB of three-byte references and 11.92 M lamp tests per source change.
* TestFiniteDenseFlight. Six independent seeds × 300 stratified foreground locations × 8,192 paired rays. 22 distinct lit views and 1,320 exact reference cross-checks. Accurate tap mixtures have 95% intervals within both thresholds on every view, 97.271–100.071% mean brightness, peak Y error 8.329±1.768%. The sparse failures remain. Thirteen of 39,595 positives have no support. Near hits account for 25.39% of area and 62.68% of error at tick 12. The 192-direction pilot loses 77 positives and fails ticks 181, 211, 213 and 214 by interval. At 213, 78.110±0.343% brightness and 25.009±0.544% error.
* TestSharedHitScreen. At each original finite row stratify 2,048 geometry-only first hits over a randomly rotated projected disk and four origins. Compare precise lamp tests at the actual endpoints to a stochastic bilinear selection of directly lit taps on each hit's own piece. Thin the latter in angular order, stratified by the number of mapped front hits. Preserve the projected weight of each group, keep unmapped samples dark. The first test exposed an invalid CPU lookup for a buried hit. Check zero-sized rectangles before interpolation, covered by TestEmptyPieceHasNoTransferTaps. The table excludes two missing receiver addresses.

| Tick | Exact brightness / Y error | Shared | Shared with 64 hits | Lost lit samples in order |
|---|---:|---:|---:|---:|
| 12 | 97.540 / 8.066 | 94.334 / 10.568 | 95.122 / 13.340 | 1 / 1 / 6 |
| 181 | 99.394 / 8.002 | 100.396 / 8.504 | 100.114 / 14.646 | 0 / 0 / 1 |
| 214 | 101.527 / 7.779 | 102.928 / 9.181 | 105.060 / 11.453 | 0 / 0 / 0 |
| 271 | 97.730 / 7.567 | 95.845 / 8.874 | 96.005 / 12.389 | 0 / 0 / 6 |

Reject the fixed 64-hit row. The dark view improved markedly before thinning. Even precise endpoint lighting can lose a small signal. An independent reverse-light challenge finds plain deposition at 32,768 hits can reach at most 131,072 distinct bilinear taps. Direct light varies faster than the indirect field. Avoid assuming shared shadow state within one leaf.

**Swept support.** TestSweptCoverage includes finite blockers at both the adaptive and 10 µm lifts. All 50,400 dense addresses survive including the 13 lost positives. Unknown centers 9,914 → 196 over 28 views, at most 14 per pose. No lost support, no intersections in 13,220,028 changed paths at either lift. The atlas grows to 340,548 taps, 173,049 leaves and 261,513 nodes with 42 depth exhaustions. The support test does not establish radiance accuracy.

**Independent mobile span check.** TestFiniteSpanDemand, original finite atlas. With free face visibility and a 4×4 depth upper bound, clipped perspective contact inequalities reduce the peak to 116,920 spans and 1,168 uncertain winners. Zero disagreement among known samples. This assumes FP64 setup, a model of raster uncertainty and omits 9,914 unknowns. 8.46 MB scratch and 15.20 MB logical accesses before geometry, depth construction and lighting. No GPU claim.

## Triangle-local address bins

19, Nocturne on Duo 2, same guards, original raster, current SDK and editor 6e894df4, archive e62623a0 and research APK 96e39645. Cook both editable materials and verify roughness 0.76 → 0.38 → 0.76 in separate Studio sessions. Restored file edb3eb99, disk and live Stage checks valid, 16 entities, 4 components, 2/2 editable materials. No Stage or gameplay edits.

A 12.5 cm grid on each split triangle preselects constant outcomes, storing only cuts that can still affect a reader, merging identical subtrees. The outer row must handle overrun. The first layout exceeded 3,145,728 words before merging. TestPieceBinParity now matches the original exposed rectangles at all 17,267,146 Nocturne, 25,804,800 Gallery and 25,804,800 textured pixel centers, including the original uncovered samples. 7,229,044 / 428,384 / 475,164 bytes before mesh and draw costs. 10,984,524 direct Nocturne results, 11,456,059 actual cut tests. The initial 74% estimate was optimistic at the edges.

One 363-pair motion comparison, exact feb87624 RGB digest for off and lookup. As in 18M, 231,660 taps. 8,267,988 B CPU + 20,045,032 GPU + 3,194,880 cube + 2,097,152 mirror = 33,605,052 B, already over budget. Short matched 960 submissions, moving 22.220376 → 28.465786 ms. Mean +6.245409, paired P95 +7.605938, GPU +6.213212, opaque +6.211390. Idle −0.064348 mean, +1.063178 paired P95. Reject. Even eliminating most branch decisions on CPU did not restore the device budget. The black atlas cannot verify the real material lookup address.

## Dedicated affine material

The [archived CPU player](#depth-first) on the physical Duo 2 uses one bilinear chart read per eligible fragment. For the second build, compile only that reader into Material Studio's opaque variants and issue it before direct light. Preserve the full Fresnel response. Use the same shader for off and live. This is an explicit isolated cook, unsuitable for other GI selectors. Both Nocturne material IDs remain unchanged. Editor fea179f6 validated disk before and after. Live reopen 0.76 → 0.38 → 0.76, 2/2 editable, restored hash e18838dd. Fragment module 76,848 → 63,420 B (70e6567e), vertex 10,876 → 7,360 B (d833850b). See [recipe](../../../../tools/gi-production/PLAY.md).

APK 6418ccd3, archive 07c7541e, selector 7 with depth, reuse and material texels, CPU lighting only. All 726 images identical to archived depth, including 36 blackouts and first return. One short ABBA trial. Motion 22.377086 → 23.332550 ms, mean +0.955464, P95 +1.882864, GPU +0.956931, opaque +0.903376. CPU recording +7.861934 overlaps GPU. Idle −0.012193 ms, paired P95 +1.143440. Absolute moving live mean 0.72034 ms lower than depth. The two short trials cannot separate scheduling, changed shaders, clocks or variance. 14,277,732 CPU, 8,000,100 GPU, 3,194,880 cube, 2,097,152 mirror, 27,569,864 B before other peaks. The same 11,085 sites produce far too little bounce.

**Independent fixed-support challenge.** TestAnalyticContactGrid, same public inputs, eight layouts, using full finite blocker prisms and single constant taps. At 25 cm with contact-aligned axes and two blockers per cell, 132,054 taps and 5.635 MB including packed display, 801,283/17,267,146 pixel centers unresolved. At 12.5 cm the best result still lacks 361,191 centers, peak 21,897, including 878 dense and 13 sparse probes. It already uses 8.52 MB before filtering and lifetime. All served anchor segments passed both lifts. Reject two tests per cell as the complete display.

## Opaque winner pass

20 reuses the exact original triangles and vertex program. After LESS, EQUAL consumes one stencil bit for a small incident stage. A fragment barrier local to the pixel feeds a 32-bit incident buffer to EQUAL PBR using a second bit. Unsupported draws keep a zero shape, and stationary reuse must skip the pair as a whole. A separate Studio cook, editor c3479a39, vertex 4406fd38 and fragment ac11f4ea. Nocturne disk and live Stage valid, 2/2 editable, both reopened. Studio roughness 0.76 → 0.38 → 0.76 in independent sessions. Restored material 2992acac. See [recipe](../../../../tools/gi-production/PLAY.md).

Original archive 09b368f4 for both tests. Android research APK 23772a8c and Windows d5be77c2. Rejected first Windows run at tick 146. It reported 61 mutable culled draws as invalid incident headers. Confirmed exactly the same ticks in 17. Reclassify valid partial rows as mutable. Retain both rejection paths and all draw decisions. Rebuilt and replayed. Added a nil-view guard after measurement. All 363 pairs per device matched the corresponding archived off hashes in both Windows runs and the phone run. No active nonzero marker. Neither the depth counter nor RGB equality proves a correct writer or address. Stop at the timing failure.

| Matched off / lookup / lookup / off, 720p | Moving mean / paired P95 increase ms | GPU / opaque / recording increase | Idle increase | Reported B including cube and mirror |
|---|---|---|---|---|
| RTX 4080 SUPER | 1.002289 / 1.253600 | 1.053442 / 0.526981 / 0.224244 | 0.481495 | 35,150,880 |
| Surface Duo 2 | 3.551212 / 4.607760 | 3.572278 / 3.581414 / 0.531035 | −0.039140 | 37,291,452 |

Independent replay checked 960 submitted rows per device. Phone motion 22.702 → 26.253 ms. Both phone opaque differences exceed 3.55 ms. RTX idle had no opaque work. Point shadows, combine and blit added 0.249, 0.356 and 0.027 ms. Clocks or load might contribute. Charge the full player, leave attribution open. One short screen per device. Reject the extra stage even before transport. The mobile lookup alone costs 2.54 times its allowance and 5.29 MB above total memory.

## Visible intervals

[Gallery tour](transfer-interval-gallery.mp4), matched off left and live right, 363 verified frame pairs presented at 30 fps. The source is 1280 × 720 per view. Original player archive c6a97b29 and the 16 geometry and material controls. 5/5 editable, disk and live checks in the copy. No authored changes. 21 integrates projected contributions over four samples of each filtered receiver. Form runs of at most 64 consecutive positive donors on one original triangle, ending at every gap. A word stores the 14-bit start, six-bit length minus one and a downward-rounded 5:7 mass. Re-evaluate material, emission and current lamp visibility, then use a double-precision prefix sum of RGB to evaluate all ranges. No camera or lighting in the geometry file.

The independent TestGalleryRunsChallenge found 78.407% red and 21.712% Y error on the hidden patch for a fixed 96 entries with reassignment. Variable runs preserved every tested positive at 99.221% red and 7.093% Y error. 1,024 sampled rows including empties projected 11.05 MB with offsets. This estimates the mechanism before verifying the player's actual links.

Windows 1a969498. Cold preparation 37.774 s. Saved 08e9cdfa, 11,844,696 B. 2,713,057 ranges, 16,380 donors, 35,668 sites, 256 × 256 atlas. Runtime construction reserves 5,250,000 words, 24,190,548 B reported host including unused capacity. Loading takes 13,895,912 host + 2,774,812 GPU + 3,145,728 cube + 64 mirror. Construction, retirement and allocator peaks still to charge. A smaller operator makes CPU work visible. Short RTX motion increase 2.684490 ms mean, 2.954800 paired P95, 2.656391 recording, 0.041552 GPU, idle +0.044211. Fails the motion target.

All 327 powered pairs gained, 36 blackout pairs matched. Stationary lamp changed at 19, 37, 55 and 73 with 77 reuses. First replay required the smaller legacy CPU upload at tick 19. Explicitly charge the full 524,288 B for this atlas and check every edit. Keep the failed log and replay of identical inputs. Image inspection shows warm reflected color around the central pedestal and bench and visibly hard shadow stair steps in both arms.

Independent TestIntervalGalleryReference reads 08e9cdfa. Tick 12 Y NMAE 3.083%, brightness 101.482%, 48/48 positive. Eight reflector views, 2,048/2,048 positive, 7.062% Y error, 99.217% brightness, 99.150% red. Per-view brightness 98.237–100.103%. No lamp visibility disagreements, 148,203 sampled members with 153 coplanar ties and none unreachable. Among 10,042 intervals checked at tick 12, 891 spanned both lit and unlit members. Approximation redistributes energy inside those runs. 9,215 rows empty. This is a desktop geometry check with half-float publication.

Duo 2 APK 9bfb0173, same archive. Pixel tour cold from device geometry, reuse the app-private unlit rows on later launches. 35,727 sites versus 35,668 Windows. 24,192,468 CPU B cold reservation, 13,932,560 loaded, GPU 3,835,576 + cube 3,194,880 + mirror 64. 31,222,988 B on the first run before build scratch. 327 powered pairs positive and 36 blackout equal. The lamp test passed four changes with 77 reuses and 18 identical dark images. Moving 22.141 → 29.814 ms in one short matched block. Mean +7.673353, paired P95 +8.805782, GPU +7.659367, opaque +7.633608, recording +11.483527 and idle +0.009017. Host work overlaps. Reject phone motion.

Partition, both platforms. 71 sealed pairs equal, 80 open positive, switched on 41, 81 and 121. Open total gain 38,276,982 Windows and 38,200,625 phone. Initial validator treated a geometry replacement as a regular lamp edit. The same records pass after accounting for the additional geometry, initial atlas, ten fenced headers and device padding. GPU bytes less uploaded bytes held at 531,648 Windows and 543,104 phone across all three replacements. Preserve both raw rejections. Windows opening builds took 44.717 and 41.484 seconds, closing load 26.023 ms. Android also stalls during construction. These edits fail playability. No sustained or cross-platform linear claim. See [replay instructions](../../../../tools/gi-production/PLAY.md).

## Local color input

22 moves incident light into the existing RGBA16F color attachment between the LESS and EQUAL draws. Retain original geometry, depth, stencil, one color writer for each passing depth sample and an explicit by-region barrier before PBR consumes it once. Require current descriptors on resize, a valid opaque pass, a fenced shape and tag and a recognized shader pair. Keep the [Khronos render pass rules](https://docs.vulkan.org/spec/latest/chapters/renderpass.html) separate from measured device behavior. The same 21 CPU field feeds it. No new lighting estimates. This is a dedicated Studio diagnostic with the [reproduction commands](../../../../tools/gi-production/PLAY.md#color-input-on-the-original-depth-winner).

Editor 9a067294, Gallery game bb33a1bf, archive 9fe9ca9d, vertex 139641b0, fragment 39ac466a. All five materials reopened and saved. Plaster roughness 0.86 → 0.38 → 0.86 in separate Studio sessions, restored material 8b313493. Live and disk validation passed, 25 entities, five components, 5/5 editable. No change to authored content or behavior. Restrict the stationary proof to this compiler output. All 24 package checks passed across plain, surfacegi and gireference with surfacegi. 118 Android, 25 desktop and 49 verification harness tests passed.

Windows, same 08e9cdfa geometry. Two tours agree. Compared with 21 all 363 off and 81 off lamp images match exactly. Live motion differs on 246 frames. Independent PNG replay found 522 one-code changes, 192 red, 190 green and 140 blue, maximum six per frame. All 327 powered gains and 36 exact blackouts. Lamp 77 reuses and four edits. Live lamp differs from 21 at 36 ticks by −1 in the channel sum. The color conversion is consistent with additional half precision rounding. The existing hard shadow steps persist.

RTX 4080 SUPER 720p, short ABBA, 960 measured rows, 0.457 → 3.353 ms moving. Increment mean +2.895576, paired P95 +3.137, GPU +0.053336, opaque +0.045717, recording +2.87094. Idle +0.352408, paired P95 +0.4387, GPU +0.000344, recording +0.342139. Disabled motion and idle means each rose about 0.022 ms relative to 21, which used no depth prepass. Loaded 19,816,516 reported bytes with cube and mirror before other peaks. Fails both desktop targets.

Duo 2 APK 70d30f2c. Against 21 the first off tour changed six frames and live changed 11. Blackouts 339, 340 and 350 lost 56,622, 3,914 and 21,215 in the RGB sum. Repeating changed seven off and 28 live digests from the first run. Blackouts 340 and 348 failed, −4,064 and −111,075. The losses are too large for the Windows rounding effect. Reject both runs before timing. Check the original constant material texels from the full mirror in the same archive.

**Full mirror on Duo 2.** Research package 1997f990, same archive 9fe9ca9d. The mirror costs 2,097,152 B vs 64 B. All 726 tour, 162 lamp and 302 partition frames match the earlier CPU player 21 on this phone. 71 sealed exact, 80 open gains of 38,200,625 each. Four stationary changes and 77 reuses. The cause of unmirrored drift remains open. Cold construction reports 33,320,076 B before scratch. Loaded 13,932,560 CPU, 3,835,576 GPU, 3,194,880 cube, 2,097,152 mirror, total 23,060,168 B.

720p ABBA 960 rows verified. Motion 17.441 → 20.315 ms, +2.873697 mean, +11.439688 paired P95, +1.717120 GPU, +1.750335 opaque, +10.133336 recording. Idle +0.011289 mean, +1.259947 paired P95. Off and live are both faster than 21 by 4.70 and 9.50 ms respectively. Different depth path, material reader and mirror settings. AB +3.189, BA +2.558. The mean fits on this short block. Reject the tail. 24/240 pairs over 5 ms, only one repeated tick. Mean live recording on those slow frames 28.85 ms vs GPU 18.74. Geometry change remains a synchronous stall outside the warm trial. Keep the color input on the phone for the next comparison.

## Graphics queue intervals

[Gallery, matched off and live on RTX](transfer-queue-gallery.mp4). Each [video](transfer-queue-textured.mp4) pairs all 363 displayed captures, disabled left and live right at 30 fps, reduced to 1600 × 450. Playback is indexed by route tick, independent of cost runs.

23 on RTX 4080 SUPER. Same unlit 08e9cdfa used on 21, 22 and 23, program f975f88d, archive c6a97b29, 1280 × 720, direct PBR reader as in 21. Two dispatches on the graphics queue. Current lamp segments and material at each donor, then direct FP32 summation of the original members of each run without subtracting prefix sums. Two 64-byte pushes per change. Record the copy and retire alongside normal opaque work. 851,336 CPU + 14,139,636 GPU + 3,145,728 cube + 64 mirror = 18,136,764 B before construction and retirement.

Matched 960 rows checked, 0.431 → 0.742 ms, moving +0.310743 mean, +0.410100 paired P95. AB +0.326, BA +0.296. GPU +0.511776, opaque +0.515543, recording +0.024662 ms. Idle +0.025268 ms, paired P95 +0.120900. [21 footage](transfer-interval-gallery.mp4) is the CPU control. Independent decoded PNG comparison confirms all off images identical. In 177 live frames, 1,765 single channel changes of one code (592 red, 566 green, 607 blue). Worst 87 pixels at tick 136. All 327 powered gains and 36 identical dark frames. 81 lamp pairs, four on-time edits. No loss of an entire visible contribution among the changed pixels. No separate linear GPU readback claim.

71 sealed identical and 80 open positive, 38,276,980 gain versus 38,276,982 in 21. Opening at ticks 41 and 121 costs 41.090 and 41.259 s. Closing reload at 81 costs 36.986 ms. Open 21,773,092 B reported. Still fails interactive changes. Gallery validation in the isolated copy passed from disk and headless Stage, 5/5 editable materials. No new material or gameplay controls.

## Compact host pages

24. The four equal spans of Gallery 08e9cdfa carry 861,221 / 463,823 / 943,688 / 444,325 words. A slow worker can hold up the entire update. Keep every row, including all offscreen material and light. Four workers claim contiguous 128-donor batches, then 64-receiver batches after prefix construction. Keep bitwise order within each row. Give each 256-row group its own exact-sized payload. Preserve the flat unlit file on disk and the immutable geometry check. The independent frustum estimate of 1.19 million active terms is an alternative, unused here.

Duo 2 research package 5be5ea30, same 9fe9ca9d material archive, complete constant mirror, opaque depth and stationary reuse. 363 off/live pairs with the same digests as 22M. First tour 14,082,840 CPU + 3,835,576 GPU + 3,194,880 cube + 2,097,152 mirror = 23,210,448 B before temporary work. The desktop copy 050e63f5 returned both 22 tour digests on the same 08e9cdfa file. Disk and live Stage 5/5 editable.

One ABBA screen, motion 17.401 → 19.278 ms, +1.877502 mean, +2.616561 paired P95, +3.442656 P99, maximum +4.885781. GPU +1.863989, opaque +1.774196, recording +6.410906, recording paired P95 +12.462032. Idle +0.016546, paired P95 +1.291146. The safety guard paused before lamp when the Android launcher had no focus. Rechecked that it was unlocked at the launcher with the expected package and no review. The fixed-camera test showed all four edits and 77 reuses. A sustained and repeated verdict remains open. No claim of peak residency. 24 package checks and 120 Android, 25 desktop and 49 verification tests passed.

Independent 24 replay matched all 1,190 tour, lamp and door images to 22M. All 71 sealed pairs equal, 80 powered openings at +38,200,625, first changed tick 41/81/121. Three cold frames, 133 reused, five batch rejections per switch. Open 24,594,856 reported bytes. No wall time pass for the geometry switches.

## Gallery sustained builds

Same hardware-specific operators and archives, instrumented releases. Both copied projects passed headless Stage and disk validation, 5/5 materials. [Commands](../../../../tools/gi-production/PLAY.md#gallery-graphics-queue-and-compact-cpu-pages). Off then live, 360 warm frames per process, at least 1,800 seconds plus the remainder of the last lap. Stream exact point-shadow counts, upload and geometry state through a nonblocking retirement observer. Check camera and lamp positions and 324 lit / 36 dark ticks per lap. Latest completed GPU timestamps can skip or repeat independently of host intervals. No readback. Exclude interrupted or mixed sessions.

Three short blocks per route, 2,880 submitted frames per device. Windows c2e75e60 on c6a97b29 and 08e9cdfa. 0.462 → 0.948 ms, +0.486003 mean, +0.976 paired P95, +0.010832 idle. GPU +0.527745. One of six pairs averaged +1.230. A one-second preflight completed seven and four laps, all 2,520 / 1,440 submissions checked. Android 12c60506 on 9fe9ca9d, 726 pixel hashes unchanged. 20.222 → 20.512 ms, +0.289582 mean, +3.294010 paired P95, +0.064889 idle. Baseline drift from 17.420 to 24.277, live 19.248 to 21.644. Pair increments +1.827, +1.309, +0.620, +2.808, −2.193 and −2.633. The small overall difference is confounded by this drift.

Long trial started 08:46 UTC on Duo 2 and 08:47 on RTX. The phone began at 29%, USB connected and discharging. Record minute samples of charge counter and voltage separately as battery measurements. Android occasionally omits process memory. Windows off had two short single-Go-worker CPU correctness checks at 08:52:02–09 and 08:55:23–47 UTC. Preserve the complete trial, including those intervals. No second GPU job.

### Sustained recovery

Original desktop off, local `.cache/gi-transfer-steadyq-gallery-long`. After timer completion and process shutdown, the checker rejected three additional ordinary point-shadow reports. Require all three shadow reports at 10, 60 and 180 with one published light and six faces, in addition to the previous six markers. Negative test for invalid shadow count. Confirm identical control manifest and absence of any live attempt. Copy manifest.json, off.{bin,csv,log} into a fresh -long-paired folder. Compare SHA-256 individually to the originals. Invoke visible_sustained.summarize using the actual off session nonce 61060db5b20e9855 for the off callback and windows_arm for live. Only after full original off verification can the second process launch. Keep the initial failed check. No joined or shortened intervals.

The three short blocks on the phone include a large speed change even on disabled frames. First vs last tour off, shadow 0.576 → 0.826, combine 3.293 → 4.700 and opaque 13.417 → 18.568 ms. Comparing dark and powered durations cannot by itself isolate the shader. To obtain per-pass totals in 26, tally each completed submission in five-minute retirement windows for lit, first blackout and subsequent dark frames. Emit totals after the timed drain and verify counts, session, order and presence of point shadows offline. The pass times overlap. Preserve the primary wall-time comparison.

### Sustained phone result

Physical Duo 2, research 12c60506, geometry 691b88d0. 1280 × 720, ordinary material mirror, depth, local color input, CPU 24, stationary reuse and point shadows. One continuous disabled arm then one continuous live arm. Replayed without overflow, skipped or repeated timestamps. [Raw manifest and summaries](transfer.zip), local files under `.cache/gi-transfer-steadyp-gallery-apk/long`.

| 30-minute arm | Laps | Frames | Seconds | Mean ms | P95 | P99 | GPU mean | FPS |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Off | 252 | 90,720 | 1801.137 | 19.854 | 25.315 | 27.633 | 19.849 | 50.37 |
| Live | 187 | 67,320 | 1801.645 | 26.762 | 31.226 | 31.837 | 26.705 | 37.37 |

**Fails.** First 187 laps paired in order, +7.010777 ms mean and +12.455417 P95. Differences between full distributions +6.908595 mean, +5.911 P95. Average CPU frame throughput exceeds 30 FPS. 160 slow live frames in the runner's over_33ms bucket vs one off, worst 50.783 ms live. No scanout or latency claim. Live power-off phases 327–358, zero-based (GPU sequence−1) mod 360, 20.37 ms vs 14.52 ms disabled. Phases 0–323 are 27.41 vs 20.44. No upload or subsequent solution work on those dark phases. Baseline clock changes remain plausible. Do not deduct them or call this an idle test.

USB connected, discharging. Battery counter at 08:48:34 and 09:15:40 UTC 1,145 → 895 mAh, 09:16:40–09:46:47 886 → 601 mAh. Battery temperature 44.93 → 45.00 °C arm means, reported thermal status 0 throughout. These are net battery readings only. Current probe unavailable. Android mean process PSS over reporting samples 213,397 → 213,711 KiB. No conclusion about GI allocation from a process total.

Independent timing replay. Of 160 live intervals over 1/30 s, 158 align with return from blackout. Mean across this phase 38.280 ms vs 14.476 off. No completed GPU duration exceeded 1/30 s. Check the CPU publication path on return.

### Sustained desktop result

Gallery 23 c2e75e60, RTX 4080 SUPER, 1280 × 720, stationary reuse, direct PBR, six point shadow passes on powered ticks. Control c6a97b29 / 08e9cdfa as above. Local folder `.cache/gi-transfer-steadyq-gallery-long-paired`. Off 4,469,400 intervals, 1800.089 s, 0.4028 ms mean and 0.4783 P95. Live 2,602,440 intervals, 1800.16 s, 0.6917 mean and 0.8008 P95. Matched from start across 7,229 laps, **+0.288727 ms mean and +0.3972 P95**, passes this one motion comparison. All-lap means differ by 0.28896 ms. Uncapped host rates 2,483 and 1,446 frames/s. These do not measure presentation rate. Most recent GPU timestamp repeats/skips 74,115/74,114 and 3,975/3,974. Means of distinct observed durations 0.1941 and 0.6576 ms. All retirements checked independently by the game. Board power averages 162.90 and 167.49 W at 54.75 and 56.68 °C, 2700 MHz. No incremental memory, latency or qualification verdict from this pair.

### Live receiver demand

26, conservative viewport test on each original plane. Keep the full private rectangle where clamped, follow FP32 ancestor cuts with outward margins and include all bilinear support. Reject only if excluded entirely by one expanded homogeneous side plane. Never cull donors. Invalidate the gathered subset at each lamp change. Gather on new exposure, even with stationary light. On no-source transitions update every receiver including emission once. Preserve submission retry rules.

TestGalleryPieceDemand, 08e9cdfa, 363 camera poses. All 78,228 required tap/pose pairs across 28 reference views retained. Existing unknown pixels remain outside this test. 347,716 B coverage + 35,668 B validity plus wrappers. Mean 1,050,865 terms on lit frames, maximum 1,588,928. 346,346,023 terms vs 889,882,696 across the full comparison including one complete blackout revision. No inference of actual device speed. Unit tests cover invalidation, camera-only cut, clamped supports, blackout, hidden donor and discarded commands.

**26 result.** Windows e3d3dada and research APK a307d74d with 9fe9ca9d. Disk and live validation passed, 5/5 editable. On RTX all 726 tour and 162 lamp results match 22. Phone tour matches 24 across all 726. 327 powered gains, 36 identical blackout pairs and exact return. Live 14,466,878 B CPU, 3,835,576 B GPU plus 3,194,880 and 2,097,152 B shared, 23,594,486 B total before peaks. Each live tour still publishes 328 half-MiB images.

Duo 2 short ABBA, 240 pairs per route, ticks 34–153. Motion 17.447 → 19.268 ms, paired +1.821001 / +2.568802 ms mean / P95. Idle +0.048438 ms. GPU +1.81693, opaque +1.79295. From 24 to 26 the incremental recording cost fell from 6.411 to 6.023 ms and absolute live recording from 11.627 to 10.470 ms. Live GPU stayed at 19.265, live host 19.278 → 19.268. Cannot credit the 61% term reduction with meaningful throughput. This screen omits power changes and heat. Phone still discharging with game closed. Hold sustained retest for sufficient power.

## Projected mass refinement

25 development comparison. First diagnose the preceding [wider rows](#wider-device-rows). At tick 12 and x=267, y=641–651 were exactly off in the live player. All 11 real floor hits had linear red above 0.266 but no chart leaf. The 16th split exhausted near the curved base. The neighbors at y=640 and 652 retained four taps each and gained 24 and 22 red codes. On tick 241, six fixed repeats of 300 originally occupied samples, ideal tap / ideal footprint / projected mass / average within each run / quantized publication produced 99.975 / 99.930 / 100.621 / 93.510 / 93.252 percent Y. The best geometry-only repartition of contiguous spans plus one extra cut per row rose to 95.089 ± 0.313 before half publication. Reject this borderline alternative.

Use finite contact prisms swept to both lifts. Preflight 34,494 sites, 1,356 leaves, 1,272 nodes, zero depth exhaustions and all 13 floor probes fully supported. Keep same faces, shadows, GPU and packet format as 23. For a candidate run of n positive members with projected mass M, a unit lighting step after k members exposes the error between the first k actual weights and kM/n. Split at the largest absolute difference over all eligible runs until that error is at most 1/8192 or 24 extra cuts have been used, respecting 1,024 total terms per row. Reject candidate cuts with unrepresentable child mass. Keep occluded gaps and face boundaries intact. Cap at 6 million words. Use a distinct swept-flux/1 geometry key. No current light, pose or display input in those choices.

## Wider device rows

[Textured tour](transfer-queue-textured.mp4) with the real stock and Studio ceramic pair. First failure in the 916-face game after 11.14 s, row 8597 needs 514 entries. Independent census of all 37,912 rows showed 1,129 above 512, maximum 576 at 24,216. Swapped 256 × 512 for 128 × 1024 in the 23 device writer, same 512 KiB scratch and global limits. 16,384 donors, 5,194,005 words, 44,184,867 member contributions. 2,933,996 singleton words. Ceramic alone takes 2,137,974 words for 1.50% of mean transfer mass. Preparation 44.198 s, file 78db2daa, 21,868,608 B. Player 1beffbd9 on archive 95b4c9e9 rejected the unchanged stock modules. A diagnostic run identified pbr_opaque.material with registered geometry and no piece reader. Refreshed stock using the editor API before packaging the copied game.

Editor 3a6be938, program 844174c7, game.dat f1ae6ea6. Opened all six graphs in Studio, saved and checked Plaster roughness 0.86 → 0.38 → 0.86 across sessions, restored 79da538a. The initial recook found stale converted import data. Refreshed project cache and SDK before repeating. Validation on disk and in headless Stage passed, 6/6 editable, 27 entities and five components. Stock is a separate built-in shader. No Stage changes. Both vases show their blue glaze and metallic stripes. Visible shadow steps, dark specks and self-shadow artifacts remain.

All 327 powered pairs positive and 36 blackout frames equal at 1280 × 720. Loaded 918,456 CPU + 24,245,292 GPU + 3,145,728 shadow + 64 mirror = 28,309,540 B before other peaks. Short RTX ABBA motion +0.377743 ms mean, +0.471800 paired P95, +0.606115 GPU. Idle +0.028494 ms, paired P95 +0.124700. No mobile memory path for this unchanged operator. Adding the extra 2.48M words to the previous phone control alone exceeds 33 MB.

Independent linear queue emulation and half publication. 25 lit views, 1,200 positives retained. Aggregate Y error 5.739%, brightness 99.323%. 97 positive ceramic probes at 4.575% error, 98.562% brightness. Tick 241 fails brightness at 92.725%. Repeated six 300-stratum tests with 8,192 rays, 93.252 ± 0.331%, Y error 8.660 ± 0.486%, 1,800/1,800 positive. South wall and Vermilion contribute 83% of that error. A separate first-hit disagreement at row 4016 was a surface behind the donor by one FP32 coordinate step. Reversing the order made the nearer blocker win for all four samples. No blanket endpoint tolerance. These tests do not read back GPU linear radiance.

## Swept contact and adaptive flux

[Textured tour](transfer-flux-textured.mp4), 363 pairs at 30 FPS off left and live right. Selector 25, Windows cd5faa78 on original f1ae6ea6, all six editable graphs and headless Stage valid in copy. [Previous 23](transfer-queue-textured.mp4). CPU construction 39.809 s under concurrent correctness work. Geometry e09d5530, 20,676,228 B. 34,494 samples, 4,920,570 intervals, 37,085,854 members, 16,384 donors, maximum 644 runs, 9,262 empty rows and maximum decoded gain 0.999896432.

Independent replay. Every off image matches 23. 327 lit, 36 exact blackouts, 370–372 identical to 10–12. 261,292 pixels previously unchanged now gain light, zero positive pixels revert to black. Across 301,363,200 lit pixels, isolated unchanged responses with four neighbors gaining over ten summed RGB codes fell 29,617 → 1,535. This is a detector, not evidence that every such pixel should change. The 11-pixel gap at 12 closed. All 25 sparse lit poses pass and at dense 241 relative luminance rose from 93.25% to 97.607 ±0.227%, Y NMAE 2.944 ±0.224%, red 97.167 ±0.181%. No losses among 1,800 positive probes.

**Reject full coverage.** TestTexturedIntervalBases over the two bases at ticks 11,12,13,324,361 identifies eight missed CPU addresses, six with unchanged live RGB. Five bright witness checks. TestContactGap finds each inside one ordinary contact guard. Three are on different sides of that blocker at the adaptive and fixed lifts. Do not widen the accepted side. Investigate separate samples for regions sharing the same classification at each height. The inherited shadow jaggies and diagonal stripes still show in the direct control.

Short matched motion 0.453492 → 0.953688 ms. +0.500197 mean, +0.589 P95, GPU +0.71436, opaque +0.718887, host recording +0.017741. Idle +0.03276. One ABBA, no sustained claim. Separate gipeak build aa0858e1, 168 preparations per tour including final release. Loaded simultaneous tracked peak 41,873,788 B, generated 46,191,508 B. GPU peak 26,247,808 B. Gross estimates 45,584,704 / 59,935,008 B. Does not bound allocator slack, thread stacks or private driver allocation. Reproduce with [the ledger](../../../../tools/gi-production/INTERVAL_PEAK.md) and --selector 25 --faces 916.

## Contact bands

[Textured tour](transfer-bands-textured.mp4) and [Gallery](transfer-bands-gallery.mp4). Off left, live right, same 363 consecutive poses at 30 fps. Review original 720p images for small contact failures. [Logs and per-image hashes](transfer.zip). Rebuild using [PLAY](../../../../tools/gi-production/PLAY.md). Selector 27, isolated editor ed0a1f8d, opaque module a786f2e9 → 55f76522. Only in separate validated test copies. Opened and saved the graphs, changed Plaster roughness 0.86 → 0.38 and back with separate reopens. 6/6 editable for textured, 5/5 Gallery. This does not prove inspector Play or complete Stage equivalence.

Retain every normal row. Add a private row for a narrow valid footprint only where the original, adaptive and 10 µm lifts have matching side signatures between sample and anchor. Keep competing or uncertain crossings guarded. Textured 4974e382 archive 9d27dc22, c0616e73 20,730,832 B in 37.725 s. 34,494 → 34,564 sites, 4,931,839 intervals. Short mean / paired P95 / idle +0.502097 / +0.5852 / +0.038422 ms. All 363 original off images exact. 327 powered gains, 36 exact blackouts and 370–372 repeat 10–12. No new positive losses. CPU dense 241 unchanged, brightness 97.6069 ±0.2265%, error 2.9437 ±0.2238%, 1,800/1,800 positives. Across 25 sparse powered views, 1,200/1,200 positives, 2.222% Y error and 98.080% red.

Independent decode of all 1,452 images from 25 and 27. Exactly 95 previously unchanged pixels revived in 66 powered poses. Four of six confirmed base gaps repaired. Two remain despite the CPU address check. On the actual Windows camera matrices the CPU predicts red 0.03354 vs 0.03341 reference at 13 (895,644), and 0.07141 vs 0.09206 at 361 (878,638). Both displayed pixels equal off. Four positive isolated zero responses at 241 remain. Do not infer missing row data from a dark pixel. Check fragment identity and actual sampled atlas before another contact change. The hard shadow stair steps at the vase bases remain visible.

Gallery cb04c4ee archive b25fadc2, bb8d60fd 11,823,272 B. Short mean / paired P95 / idle +0.456739 / +0.590 / +0.016618 ms. 63 powered lamp gains, 18 identical blackouts, 77 unchanged frames reused. 71 sealed equal, 80 open positive, first submitted response on each of three changes. The untimed door run still rebuilds geometry on each change and stalls. This is a correctness control. Short timing excludes those stalls.

A second audit matched all 1,190 Windows 24/26 images, including the 302 door captures. Both retain open gain 38,276,983 and the earlier one-code variation against 21. Door construction 41.057 / 41.499 s for 24 and 40.920 / 40.926 s for 26. 27 costs 39.031 / 36.483 s. Across all 27 and 23 Gallery tour frames the independent decode finds 28,380 formerly zero responses gain light with no reversals. Isolated unchanged pixels with four axial neighbors gaining more than ten summed RGB codes drop from 21,061 to 1,512. Total powered gain is 99.10% of 23. These are display checks only.

Textured 27, gipeak afe983de, same archive and geometry, 168 submissions and shutdown per run. Loaded peak core 41,992,040 B, gross estimate 46,577,160 B. Cold 46,264,684 and 60,402,664 B. Both GPU peaks 26,320,704 B including 22,650,624 B retiring. Separate instrumented runs, no timing claim or device-wide memory inference.

## Testing alternatives to global pair storage

TestEpipolarCoverage. Four planes through the current point light and receiver at Nocturne 12 intersect 812 triangles per plane on average. Extrapolating 30,860 sites requires 100.23 million events before lift or visibility resolution. Zero of 552 tested neighboring pairs share a plane to 10 µm. At 124, eight planes predict 213 million events. Reject on work. One eight-plane view at 213 misses but has only two reference samples and 13.36% reference uncertainty.

TestLampBundles, 2,048 uniform lamp-solid-angle samples and 16 selected links. At 12 the unoccluded proposal loses 1/40 positives, 36.308% Y error and 77.738% brightness. Granting visibility before selection yields 35.551% / 80.144%, using the entire pool 35.339% / 80.033%. At 271 exhaustive gives 49.322% / 72.853%. Even choosing whether to include an extra cosine draw with knowledge of the reference leaves 32.915% and 44.210% error at 12 and 271. Both reference errors near 1.1%. Nine of 240 combinations at 10 needed gain limiting. All sealed, opening, black and return probes passed. An isolated hidden donor with a dedicated budget is an optimistic control only. Reject before grouping visibility. Better grouping cannot recover missing spatial coverage.

### Relative projected area

TestLampMagnification, same public inputs. Assign a path to an exact near integral when the projected cosine density from the receiver exceeds 32 times the lamp solid-angle density, including lifted-only paths. This is projected mass over 1/64 per lamp sample. Grant perfect visibility, exact positions and all 2,048 samples for the remainder. At 12, 10.69% of the hemisphere carries 40.68% of Y. Error 5.585%, brightness 102.241%. But using 1/256 to include more light exceeds 256 local lit original faces even before cost, up to 291 at 10. Both split controls pass sealed, opening, black, hidden and return.

Independent 1/64 challenge. Six stratifications of 300 foreground pixels, 65,536 cosine reference rays each, both lamp scrambles at identical positions. First / second brightness, percent with conditional 95% t half-widths. At 181, 94.42 ±0.26 / 96.94 ±0.30. At 213, 92.65 ±0.20 / 99.17 ±0.18. At 214, 93.93 ±0.19 / 104.72 ±0.09. Only 4,025 and 3,922 foreground pixels at the last two, yet mean foreground Y is 0.00204 and 0.00203 against 0.00168 at 181. No dark exclusion. Error 3.63–7.35%. Second scramble at 181 misses (778,679) on public face 12041. Eight more independent estimates give red (35.16 ±2.71) × 10⁻⁶. Zero local term. Reject both distributions.

Independent sweep challenge. Projecting 1,151.87 m² of Nocturne exterior along 16 isotropic antipodal axes at 12.5 cm square pitch already predicts 589,756 hit records, 4.72 MB at 8 bytes, before hidden surfaces, order and scratch. Even allowing every receiver within 25 cm of the worldEmitter probe, the angular envelope of the expanded rectangle subtends at most 0.263 sr. Under rigid rotations, 16 axes collectively miss it at least 33% of the time by the union bound. Reject fixed axes as a complete first-frame solution.

### Desktop interval lifetime

Selector 23 instrumented fcd04ac2, c6a97b29, 08e9cdfa. Use [interval peak](../../../../tools/gi-production/INTERVAL_PEAK.md) with the prepared row file. Tour, door and pressure runs verified to shutdown. Peak core / gross estimate in B 24,086,320 / 27,399,848, 54,484,712 / 66,125,768 and 105,006,600 / 113,822,504 respectively. Pressure GPU 95,060,224 including 77,774,528 retiring. Releases at preparations 41–45, 101 and 149, disable at 101. Timing invalid in this build.

### Finite beams

TestGalleryBeamWork, same inputs as TestGalleryPieceDemand with KAIJU_GI_BEAM_COST=1, reads the actual player geometry 08e9cdfa and regenerates the exact convex bisection including every node and donor position. Optimistically use the union of four strata, one polygon per complete subtree even above 64 samples, all mixed and blocked visibility decisions free. Among unions retaining the encoded donor support, maximal visible subtrees give the minimum disjoint cover because subtrees are nested or disjoint. This is conditional on the original bisection and support. Other bases can have different costs.

Full 3,843,351 groups. 327 lit poses average 1,542,822 after frustum demand. At 12, 2,325,379 groups with 9,062,999 edges. Projected solid angle alone 840–862 ms on one Windows worker, granting one origin the whole footprint. Even perfect four-way scaling needs a further 42× reduction before mobile classification, lamp or publication. Independent bisection reconstruction matched the counts. On sampled rows resolving four strata separately requires 3.94× as many groups. At 12 a free test for at least one lit donor still leaves 1,203,204 groups. Reject direct CPU evaluation. No measured GPU speed or open-door geometry inference.

TestBeamExactWitnesses checked the separate conservative cone primitive over 4,096 configurations and both windings. 159,660 clear and 40,860 blocked certified segments, zero errors. Keep mixed and ill-conditioned cases unresolved. The certificate has no full integrated visibility parity claim.

## Gallery authoring

The disposable Gallery opened with 25 entities, five components, 5/5 editable materials and no issues in live Stage and on disk. Used an editor built from this checkout with the matching embedded SDK and imported mesh cache. The earlier editor failed to open the current Studio shader include. Separate sessions edited, saved, reopened and restored Plaster roughness 0.86 → 0.38, Stone filter Inherit → Nearest, manual binding Space → M, Track lamp stroke 1.25 → 0.35 and Plinth X −0.95 → −1.30. All five original values reopened correctly.

In the visible GalleryPartition inspector, changing Lift from 10 to 3 with Switch Every 40 produced Play heights 2, 2, 5, 2, 5 at ticks 10, 30, 50, 90, 130. Restoring, saving and reopening returned 2, 2, 12, 2, 12. The separate 2.5 / 20 test gave 2, 4.5, 2, 2, 2. The editor production Visitor preview and stationary Play checkpoint at 1280 × 720 matched byte for byte (PNG SHA-256 8883348e8a42d08906165a205afaa0389c65b15b474d39049264e435c10b4bfe). No missing scenery seen. This checks the base asset workflow. Live checks of the other two games and artist review of the final GI path remain open.

## Reproduction

Use [Play](../../../../tools/gi-production/PLAY.md) with the second1 saved projects and unchanged archives in isolated copies. These copies use the checkout engine via Go workspace and matching project gameplay harness. Keep the original embedded SDK for component discovery. The first Gallery validation without it failed. With it restored, disk validation before and after passed with 5/5, 6/6 and 2/2 editable materials. No changes to the original projects.

From `src` with the existing chart exports, run the following in PowerShell. Set `KAIJU_GI_INTERIOR=1` to reproduce the convex trial. From the repository root run `python -B tools/gi-production/desktop_visible_cost.py --replay DIR` or `python -B tools/gi-production/android/visible_cost.py --replay DIR` on extracted cost directories. Use `android/visible_pixels.py --replay FILE` for the tours and door. Full executable and archive hashes are in those records.

```powershell
$env:KAIJU_GI_CHART_INPUT="$PWD/../.cache/gi-chartcheck"
$env:KAIJU_GI_VISIBLE_REF='1'
go test -count=1 -v ./rendering/gi/charts -run '^TestTransferEnergy$|^TestSafeFootprints$'
go test -count=1 -tags=gireference -v ./rendering/gi/charts -run '^Test(NocturneVariableLoss|Exchange(Masked)?Bound|HitQuadrature|LampRaster|LampCones|FreeLight|FreeSpaceCost)$'
$env:KAIJU_GI_AIR_SHELL='1'
go test -count=1 -tags=gireference -v ./rendering/gi/charts -run '^TestFreeLight$'
$env:KAIJU_GI_WEIGHTED='shared'
go test -count=1 -v ./rendering/gi/charts -run '^TestTransferEnergy$'
$env:KAIJU_GI_SPATIAL_PIECES='1'
go test -count=1 -tags=gireference -v ./rendering/gi/charts -run '^TestPiece'
$env:KAIJU_GI_PIECE_SHARED='1'
go test -count=1 -tags=gireference -v ./rendering/gi/charts -run '^TestPieceLight$'
```

For the shared player substitute `--transfer shared` and build with `--visible-requests 11` in the commands below. For Windows compare the exported red and black tourA runs with `python -B tools/gi-production/verify/visible_donor.py RED --black BLACK`. To replay the first piece layout omit the two piece switches.

For region truth set `KAIJU_GI_REGION_TRUTH=1` alone. For the reductions set `KAIJU_GI_INTERIOR=1` and `KAIJU_GI_WEIGHTED` to `1`, `stratified`, `groups`, `variable`, `quadrature` or `patches`. Select `^TestTransferEnergy$/gallery` for the rebuilt black tests. Run `TestCacheShare` for the packing bound and `TestInteriorFootprintsSaved` with `KAIJU_GI_VISIBLE_FULL=1` for the segment audit. The saved reuse runs use `--transfer live --stationary reuse` with `--screen` on the timing scripts and separate tour, `--door` and `--lamp` pixel runs. Build the corresponding side-by-side research APK with `--visible --visible-requests 7 --visible-rays 32 --point-shadows --material-texels --stationary reuse`. No original app is modified.
