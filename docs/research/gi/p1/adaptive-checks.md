# Afterlight · independent adaptive receiver checks

**Keep P1 open.** The 6,228-site adaptive receiver meets the short desktop timing screens and recovers the floor in the separate [ideal panel test](ideal-adaptive.txt). The previous EastPier jump at 101–102 disappears in this run. Blackout still changes edge coverage, and the earlier Duo 2 measurements cover the spatial receiver only. This evidence does not qualify the adaptive design on mobile or resolve the low-direction lighting error.

## Paired timing review

The [offline checker](../../../../tools/gi-production/verify/adaptive.py) read 60 desktop blocks and 20 earlier phone blocks. Each contained 120 positive host, GPU and opaque intervals, contiguous host ticks 34–153, corresponding GPU sequences 33–152, exact host elapsed sums and zero dropped passes. It checked renderer state at the two logged snapshots and paired each arm with disabled at the same tick in the same half of its mirrored trial. P95 uses nearest rank. Pass durations can overlap.

| RTX 4070 at 1280×720 | Mean idle increment | Mean moving increment | P95 moving increment |
| --- | ---: | ---: | ---: |
| Adaptive, frozen exact lookup | 0.082 ms | 0.080 ms | 0.330 ms |
| Adaptive, shared lighting | 0.082 ms | 0.335 ms | 0.496 ms |
| Uniform 6, shared lighting | 0.086 ms | 0.458 ms | 0.664 ms |
| Uniform 13, shared lighting | 0.284 ms | 1.207 ms | 1.482 ms |

The adaptive shared arm added 0.076, 0.093 and 0.078 ms across the idle trials. Moving means were 0.338, 0.334 and 0.335 ms. These are short blocks. They exclude the full turn, blackout and return. The logged shared allocations of 6,449,488 CPU bytes and 993,936 GPU bytes are partial, without a peak working-set measurement.

**Earlier Duo 2 series.** At 1892×1344 the original and disabled means were 72.700 and 72.218 ms. Frozen spatial lookup added 21.704 ms and spatial sharing added 20.532 ms. The second mirrored round spans a roughly 7 h 43 min interruption between slots 3 and 4. Treat this two-round series as provisional. It does not replace three fresh uninterrupted trials. No phone activity was performed by the verifier.

## Captures and motion

- All 363 PNGs per sequence were present from frame 010 through 372 in disabled, live, indirect, shared, shared indirect and audit. Each sequence had no consecutive duplicate and 010–012 matched 370–372. Every audit PNG matched shared and both shared variants returned to their idle images on frame 361. The frozen lookup matched live at that pose. It differs from shared because the latter reuses direct illumination. Original and disabled idle matched exactly.
- All 52,770 sealed Control interior pixels stayed at or below one RGB code in indirect mode. The adaptive captures did not include matched open and black-reflector variants. All interior Plinth pixels rose by more than one code in at least one channel at idle and on frame 310. Metal feet matched exactly. Of 15,950 and 16,616 Monolith pixels, 19 and 4 respectively differed by one code. Earlier positive controls cannot establish adaptive parity by themselves.
- At blackout, 151 of 33,177,600 pixel comparisons differed by more than one code between shared and disabled. These occurred in 35 of 36 frames. The worst RGB difference was 112 at frame 326, pixel (613,219). Of 123 differences over eight codes, 117 coincided with a disabled 3×3 neighborhood varying by more than eight from its center. In 107 cases a neighboring disabled value matched the new color within two codes. Live and shared composites matched exactly at blackout, with shared indirect at most one code everywhere. The evidence points to rasterization changes. The six high differences away from detected edges remain unexplained.
- The synchronized aggregate donor error had mean 4.984% and peak 5.305% over 334 lit rows. It compares against exact hits on the same 32 directions. At the [original tracked EastPier points](../../../../tools/gi-production/verify/README.md), frames 101–102 now show the same P95 and maximum RGB steps for shared and exact. The composite measures 1 and 1, indirect alone 1 and 2. Allocation changes can move the error elsewhere.
- Across frames 10–123 and 304–324, the same upper EastPier grid produced 6,214,750 pairs of valid world projections. The largest channel change in the signed shared-minus-exact residual was three composite codes at 86–87 and eight indirect codes at 32–33. Samples can share pixels. This evaluates only the front-facing lit portions of one surface. Inspection of the approach, turn and return showed broad color bands on the pier and in the recess in indirect frame 135, a bright near-white wall at the turn in composite frame 213, and weak contact shading on return in frame 310. Full-scene linear reference quality remains open.

## Independent recommendation on the receiver

**Stop optimizing the subdivided draw.** In the separate 1280×720 Duo 2 idle pair, saved `gi-duo720/idle-0-{0-off,1-lookup}.passes.json` shows 1,335,336,943 and 1,557,943,092 ns of opaque work over 120 frames each. The frozen receiver alone adds 1.855 ms. Reaching the 0.3 ms stationary budget would require removing at least 84% of that cost before other GI work. Both arms have zero shadow dispatches. The roughly 14 ms combine pass belongs in the ordinary renderer budget. Improving it alone cannot explain away the paired opaque delta. This single pair is diagnostic.

Test a single lightmap sample on the original triangles within the [protocol](../RESEARCH_PROTOCOL.md) limit. Keep all existing positions, winding, material attributes and transforms. Duplicate original corners only where chart coordinates differ. Use an independent UV channel with perspective-correct interpolation. Compare disabled, remapped corners without the sample, a frozen nonconstant texture, and adaptive subdivision. Measure idle and motion at the same extents. Reject changed blackout coverage or a frozen lookup outside the stationary budget before investing in update machinery. Count format support, geometry, upload staging, image barriers and retired images if it proceeds.

The proposed bilinear filter has a different interpolation kernel. At a diagonal edge a fourth tap outside a triangular chart can carry 25% of the weight. Require isolated, padded chart footprints with level-zero linear filtering and no anisotropy. A common rectangular chart can cover two coplanar triangles only where the shared edge is continuous and mutually visible. Repeat the independent area test with the actual filter and stress opposite sides of a sealed boundary with contrasting adjacent texels. The [point checks](truth.txt) already show a 15.29% adaptive shared floor deficit at frame 101. Receiver addressing cannot repair missing transport samples.

## Reproduction

Run from the repository root with Python and Go. The checker reads saved local `.cache/gi-duo01`, `.cache/gi-adaptive-trial`, `.cache/gi-adaptive-images` and `.cache/gi-images` inputs. It does not launch a game. The default prints timings and image checks. Use `--timings-only` for the CSV and renderer log checks. See the [raw output](adaptive-checks.txt). Image differences are reported for review, so a zero exit does not certify pixel parity.

```powershell
python -B tools/gi-production/verify/adaptive.py
```
