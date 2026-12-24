# Independent R8 replay

**Pass for the saved 720p Gallery regression.** Both corrected builds preserved every ordinary image from their own predecessor. Only the isolated door view changed. The visible sky gaps and broad contact shadows still need work. These checks do not qualify performance, mobile behavior, other scenes or other render paths.

## Images

I used a separate Python and OpenCV reader on the original PNGs. Inputs under `.cache` were `gi-r6-images` against `gi-r8-images` and `gi-bary-images` against `gi-bary8-images`. Each set contained all 363 tour ticks (10–372) and 151 door ticks (10–160) in off, shared and shared-indirect. The executable and data hashes of the two corrected builds matched [the build record](resume-results.md#r8-occupancy-check).

| Test | R8 | Triangle R8 |
|---|---:|---:|
| Off and combined PNGs byte-identical to own control | 1,028 / 1,028 | 1,028 / 1,028 |
| Isolated tour PNGs byte-identical | 363 / 363 | 363 / 363 |
| Changed isolated door frames | 80 | 151 |
| Cleared pixels per open / sealed frame | 305 / 0 | 316 / 3 |
| Total cleared pixels | 24,400 | 25,493 |
| Other changed RGB pixels | 0 | 0 |
| Metal pixels differing from off, tour / door | 30 / 160 | 0 / 0 |

I enumerated the changed coordinates before checking their colors. Each was RGB (206, 202, 196) in the previous isolated PNG and black in the corrected one, with (170, 196, 215) at that coordinate in the combined PNG. This identifies sky by its known colors in this scene. There is no independent depth or occupancy attachment in the archive. Matching the controls does not establish correct coverage everywhere.

In each build the 36 blackout frames (325–360) and 71 sealed frames had zero isolated RGB and zero combined difference from off. All 327 lit tour and 80 open door frames brightened. Even the weakest frame had a peak positive combined channel change of at least 53 codes and an isolated peak of at least 177. Tour frames 370–372 repeated 10–12 byte for byte in every arm. The fixed metal masks contained 51,746 tour and 88,320 open door samples. All isolated values there were zero and the largest combined change was one code.

At the Gallery floor sample (206, 671), door ticks 41 and 121 gave identical off RGB (44, 48, 50) for both builds. R8 combined and isolated values were (123, 108, 96) and (79, 50, 36). Triangle R8 gave (106, 85, 76) and (81, 51, 37). Both returned to zero isolated at tick 81. This is the original Gallery, distinct from the separate joined-room seam control. Comparing each build to its own control matters.

## Moving comparison

The [triangle comparison](resume-triangles.mp4) decoded to exactly 514 frames at 1920 × 408 and 30 fps. SHA-256 `4df7a21464b340f8a3e2a256bdf221dbb1c367c6489f1e62b0c00963ca119fcb`. I excluded the top 48 label rows and compared each of the three 640 × 360 panels to the corresponding triangle R8 PNG reduced by area averaging. Tour comes first, then door.

| Mean absolute RGB error in codes, average / worst frame | Off | Combined | Isolated |
|---|---:|---:|---:|
| Tour | 1.39 / 1.57 | 1.57 / 1.74 | 1.39 / 1.68 |
| Door | 1.05 / 1.06 | 1.22 / 1.38 | 0.74 / 1.40 |

The off panel alone was closer to the preceding frame by absolute RGB error at tour ticks 213–216 during a slow turn. Comparing squared grayscale error over all three panels favored the intended source in all 732 comparisons against distinct adjacent frames, with at least 0.93 squared codes per pixel to spare. Repeated identical door poses cannot establish unique source order within a hold.

I reviewed tour ticks 27, 148, 324–325, 360–361 and 372, then door ticks 10, 41, 81 and 121. The matte plinth and floor warm up while the metal remains black in isolation. Blackout and relight occur on the expected frames. The open door exposes a dark diagonal floor join, a broad dark patch under the block and a narrow bright vertical gap in the ordinary view. The video is useful for these transitions. Use the source PNGs for one-pixel checks and the separate timing traces for cadence.

## Archived evidence

The audited [runtime ZIP](resume-runtime.zip) had SHA-256 `9c59553199ec78680addf859448eb7ca5159ca4cbabe34f030d4b894da83db9a`. All 480 distinct entries passed CRC. I matched 328 files byte for byte against their cache copies. The other 152 were logs. Six differed only in line formatting, 140 omitted one line and six omitted four. Every retained line matched its source in order. No absolute user paths or serial fields appeared in the checked records.

I streamed decoded RGBA bytes in tick order to SHA-256. All 12 corrected stream digests matched the archived replay reports. Both coverage totals also matched. The ZIP contains summaries for these images and earlier timing controls. It omits the source PNGs, the movie and the subsequent corrected native and timing trials. Reproducing the full visual comparison requires the image directories or fresh captures using the [recorded commands](resume-results.md#r8-occupancy-check).

## Native resolution follow-up

I independently parsed all 8,224 RGB records from `.cache/gi-native-images` and `.cache/gi-native-r8`. These are R5 and R8 diagnostics respectively. The older native run uses a different control from the R6 comparison at 720p. Each set used the same baseline executable and game data. All diagnostic executable and data hashes matched the corresponding manifests. The native comparison covers the regular receiver only.

At each size, all 514 original and off pairs matched by digest and RGB sum. All original, off, combined and isolated tour records were unchanged across builds. The original, off and combined door records also matched across builds. Both the submitted and raster dimensions matched the declared resolution throughout. All four tour streams repeated their first three poses after 360 ticks. No adjacent tour images repeated outside the isolated blackout.

| R5 minus R8 isolated RGB sum per frame | Sealed, 71 frames | Open, 80 frames |
|---|---:|---:|
| 2560 × 1440 | 0 | 756,812 |
| 3840 × 2160 | 7,248 | 1,713,548 |

R8 matched the independently computed SHA-256 of a black RGB buffer on every sealed and blackout frame, and combined matched off. Every open and lit frame had positive isolated RGB and a higher combined sum than off. The earlier 4K sealed failure repeated on all 71 frames. The reductions above equal 0, 1,253, 12 and 2,837 times the 604-code sky value measured at 720p. These sums are consistent with sky removal. Digests cannot localize the differences or rule out offsetting changes within an altered frame.

## Four-arm timing replay

I checked the [follow-up archive](resume-r8.zip), SHA-256 `4381f9732c85ff84ef6a1624d0bec3b325362426b30f569f2f162f201f55aff5`. All 193 unique entries passed CRC. Of those, 125 matched the local records byte for byte, including both timing ZIPs. The other 68 were logs with six formatting-only differences and 62 single-line omissions. Retained lines matched in order.

| Nested archive | SHA-256 |
|---|---|
| `gi-r8-blocks/blocks.zip` | `f18ac742fb02210c264c0f805d397be29959a7ace3a5ac53668d7821164bef69` |
| `gi-bary8-blocks/blocks.zip` | `7492078a1c4c65848ad0a31f7e9e3ba399b4126fa2c5cc6b8a87dae8892e16d8` |

I ran the [four-arm scorer](../../../../tools/gi-production/verify/comparison/gallery.py) with `--replay` on each ZIP. Both JSON outputs matched the archived reports. Separately I parsed all 96 local CSV files and logs, checked that every CSV was archived unchanged and that the 72 non-original tick-60 records were reproduced exactly. Original logs were empty. The full local logs also confirmed the tick-10 state, 120 selection-free frames per instrumented block, no skips or fallback and 59 live tour updates at the tick-60 marker. Lookup and stationary shared held one update. The two build pairs matched the recorded executable and game data hashes. Both reproduced the original/off 514-PNG parity digest `ae095fe33a6ed3141f8b797866a4870c34f1307bce671c29997a31c26c36af5f`.

All 11,520 rows had contiguous host ticks 34–153 and GPU sequences 33–152. Header elapsed time equaled the sum of the 120 host intervals in each block. There were no dropped records or pacing intervals. All blocks used a GeForce RTX 4080 SUPER, 1280 × 720 submitted and raster, 64 timestamp bits and a 1 ns period. I paired matching ticks by trial and first or second occurrence in the mirrored order. Independent host and GPU summaries, paired contrasts, trial means and interval endpoints agreed with the scorer within 0.000001 ms. With three trials the whole-trial resampling interval spans just the observed minimum and maximum trial means.

| Full paired data, ms | Live − off mean | Paired P95 | Difference of host P95s | Lookup − off GPU mean | Live − off GPU mean |
|---|---:|---:|---:|---:|---:|
| R8 idle | 0.030069 | 0.1962 | 0.0511 | 0.028102 | 0.027935 |
| R8 tour | 0.760616 | 1.0032 | 0.8409 | 0.028306 | 0.028321 |
| Triangle R8 idle | 0.010975 | 0.1897 | 0.0080 | 0.011545 | 0.011402 |
| Triangle R8 tour | 0.705036 | 0.9289 | 0.7784 | 0.012284 | 0.012061 |

**The negative triangle lookup host cost is unstable.** The largest triangle off intervals occurred at tick 61 in both `tour-1-5-off.csv` (18.1231 ms) and `idle-0-1-off.csv` (1.6355 ms). The tour GPU sample took 0.212288 ms. Dropping just the matching tour pair as a sensitivity check changes lookup minus off from −0.011174 to +0.013393 ms, and live minus off from 0.705036 to 0.729194 ms. The full figures above retain every observation.

The current [status callback](../../../../tools/gi-production/gameplay/surface.go) formats and prints at tick 60 inside the [measurement window](../../../../tools/gi-production/gameplay/bench.go). Original has no corresponding output. Across the twelve triangle off blocks, median host intervals at ticks 60, 61 and 62 were 0.240, 0.431 and 0.086 ms. This pattern warrants deferring status output in a future trial. The cause of the large excursion remains uncertain.

As a second sensitivity check, excluding ticks 60–62 uniformly in every block left 702 pairs per route. R8 live minus off averaged 0.029501 ms idle and 0.760046 ms moving, with paired moving P95 of 1.0032 ms. Triangle R8 averaged 0.012510 ms idle and 0.729604 ms moving, with paired moving P95 of 0.9289 ms. Triangle tour lookup minus off became +0.013318 ms. Both live paths pass the short desktop screen under either treatment. The timed tour omits the blackout, the four-arm blocks omit door motion and no short trial establishes sustained qualification.
