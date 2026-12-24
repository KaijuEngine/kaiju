# R3 desktop replay and threshold checks

**The original Gallery retained all 1,542 R2 images byte for byte. The first door opening still added 133.0 ms. Both optional threshold changes missed a coverage check.**

I replayed saved captures and timings independently of their collection. My R3 shader work covered the SPIR-V capability check and the Studio emitter. I also worked on the earlier R2 opening index. A separate reviewer should check those implementations. I made no builds or device measurements for this review.

The [archive](resume-r3.zip) contains 130 entries including 42 CSVs and logs, capture digests and counts, the two representative door poses for all three builds, build manifests and verification results. Its SHA-256 is `d8b25c36203665334631f5779e7d72738583dcac371c950e2eeb7aec5bb6e398`. The archive passed integrity and source-byte checks. R3 used Windows, RTX 4080 SUPER, 1280 × 720 and `surfacegi,uniformmaps`. The supplied executable and game.dat hashes begin `241424d4a2d0f7a3` and `75696220305254ca`. Individual intervals do not authenticate the build.

## Pictures and motion

I compared all six decoded RGBA streams and every PNG against the [R2 archive](resume-diagnostics.zip) and local files. Each of five Studio materials had the R2 ordinary fragment and the isolated flat cook's alternate fragment. The saved desktop CSVs cannot confirm which shortcut ran on each draw. All three author logs report five editable materials of five with no validation issues. Inspector and Play checks were outside this replay.

* The 71 sealed and 36 blackout frames each matched off in combined and were exact black in indirect. Each open frame had 910,445 positive indirect pixels and a red increase on all 25,200 matte samples. Held and returned poses were identical. Every lit tour frame changed at least 826,057 composite pixels above one code. Of 51,746 tour metal samples, 30 changed by one code and all were black in indirect.
* The [30 fps comparison](resume-r3.mp4) shows the tour then the door. I inspected sampled frames and adjacent transitions and compared all 514 decoded frames against the corresponding PNGs at 80 × 45 per panel. After cropping the 48-pixel heading and area scaling, the largest panel mean absolute RGB difference was 2.925 codes. Compression and resizing limit this alignment check. The wall and plinth warm on the return from the orange panel, while the monolith retains its cool highlight. The isolated view goes dark at tour 325 and recovers at 361. The step in the floor and broad contact shadow are visible as the door opens at 041 and 121. The fixed playback rate hides the measured stall. Full linear reference and live pacing remain open.

## Paired host time

I recomputed all 5,040 intervals per build, matching tick and arm occurrence in trial order before ranking. Elapsed sums, GPU sequences, timing summaries and sampled GI logs passed. No dropped or paced rows. The [R2 comparison](resume-verification.md) and R3 use 720 pairs each for idle and tour and 360 for the door. Times are in ms.

| Route | R2 mean Δ | R3 off | R3 shared | R3 mean Δ | R3 P95 Δ | R3 max Δ |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Idle | 0.0279 | 0.2749 | 0.3056 | 0.0307 | 0.1241 | 0.6216 |
| Tour | 0.6458 | 0.2853 | 0.9588 | 0.6736 | 0.8670 | 1.3764 |
| Door | 1.1593 | 0.2894 | 1.4294 | 1.1400 | 0.4813 | 135.0718 |

Idle and short tour pass the [desktop screens](../ACCEPTANCE.md). Door mean fails. Host interval 43 added 130.296–135.072 ms across three trials. Close and reopen averaged 1.013 and 0.978 ms. Tour GPU means rose from 0.2410 to 0.2441 off and 0.2690 to 0.2717 shared. These separate builds establish no common GPU saving or causal attribution. The timed tour ends at 153, before blackout. Neither sustained performance nor mobile performance follows from this check.

## Separate threshold copies

Both variants retained a positive open matte response, black indirect on the metal mask and exact sealed combined parity against their own off frames. Their SDK and gameplay source trees matched each other but differed from R3. Neither replaces the performance control.

| Open 041 vs R3, pixels differing by more than one RGB code | Off | Combined | Indirect |
| --- | ---: | ---: | ---: |
| Slabs only (`joined/`) | 10,966 | 141,529 | 604,035 |
| Slabs and jambs (`jamb/`) | 135,382 | 269,591 | 693,754 |

The original floor gap showed background RGB (206,202,196) in 305 indirect pixels. Extending the slabs left one at (477,441) on all 80 open frames. All 71 sealed isolated images were black. Extending the jambs and overlapping the slab edges removed that pixel but exposed **four on the opposite seam** at (838,479), (861,503), (1045,695) and (1068,719). Off covered all four. Open combined showed sky RGB (170,196,215) there. Sealed combined stayed equal to off, yet sealed indirect showed all four background pixels on all 71 frames. This fails exact black and indicates a receiver coverage defect. It does not establish transported light through a wall.

## Repeat from the repository root

The timing replay needs only the archive. The image checks use Pillow and the original captures. The last command reproduces the jamb failure.

```powershell
$v = 'tools/gi-production/verify/gallery_replay.py'
$z = 'docs/research/gi/p1/resume-r3.zip'
python -B $v --door-timing $z --tour-timing $z
python -B $v --door .cache/gi-r3-images/door --tour .cache/gi-r3-images/tour --check-composite docs/research/gi/p1/resume-diagnostics.zip
python -B $v --door .cache/gi-joined-images/door
python -B $v --door .cache/gi-jamb-images/door
```
