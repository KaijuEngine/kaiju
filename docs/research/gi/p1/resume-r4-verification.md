# Independent R4 replay

**R4 preserved all 1,542 desktop PNGs and the stable phone pose. The Duo 2 missed moving P95 and idle limits. Desktop motion and idle passed the short host checks, but the first door opening still stalled.** I reviewed the coordinator's saved Gallery outputs without starting builds, games, editor sessions or device measurements.

## Identity and image checks

The desktop executable and Android APK used the same game.dat in each revision. I verified the file hashes, including the APK's embedded archive. Window and raster were 1280 × 720. Desktop used the RTX 4080 SUPER with 64 timestamp bits at 1 ns. The Surface Duo 2 ran Android 12 on Adreno 660 with 48 bits at 52.083332 ns. The timing rows do not authenticate the desktop executable.

| Artifact | SHA-256 |
| --- | --- |
| R3 game.exe | `241424d4a2d0f7a33579dfab1ec913bf4559c29b7d43c1f51372d1dc4ccf24f7` |
| R3 game.dat | `75696220305254ca031beba14c267aeb542d64e1e5f78d97cf4ddfc0819fa3d5` |
| R3 APK | `f0d1987bb597c5a6a74fb1b7b676e196eedc49e5794e0e235b84cb000987d982` |
| R4 game.exe | `296136c3a1d4b72be39dd584a3cfe4bf64c09e5245c0cb9f88f4cdc4ecae16c1` |
| R4 game.dat | `4120c78f61994ec812dc8fcea785b5e43fc1bd154daf1cf8bd3ed869b544ce75` |
| R4 APK | `95c746baba9d46b7fbc24ad54a2007e851a60b017a46b77a10ae24ce5920db03` |

Resolving Stage mesh and material tables, converting generated IDs to project paths and unique entity names and excluding compiled Program fields leaves identical R2, [isolated uniform](uniform-verification.md), R3 and R4 authoring data. All five R4 Studio materials retain the R2 portable fragment and the isolated alternate. The initial R4 SDK export logged a rename failure. The retry reports 25 entities, five components, five editable materials of five and no validation issues. Inspector and interactive Play checks remain outside this review.

I compared every corresponding file byte for byte across R3 and R4, covering off, shared and isolated in each route. SHA-256 of the concatenated binary PNG digests in door then tour order, within each route off then shared then isolated and ascending ticks, was `9fe915e48f56b2e7fddf720825b90f48139c556ff417170319b716c3ea527bc0`. I independently ran the [image and timing checker](../../../../tools/gi-production/verify/gallery_replay.py). All decoded streams and counts agree with [R3](resume-r3.md).

- Door 010–160 has 71 sealed pairs with exact off equality and black isolated light. All 80 open frames have 910,445 nonblack isolated pixels and 910,140 combined differences above one code. All 25,200 matte samples increase in red per open frame. Of 88,320 metal samples, 160 changed by one code and all had zero isolated light.
- Tour 010–372 has 36 exact blackout pairs at 325–360. All 327 lit frames have at least 826,057 combined differences above one code. Of 51,746 metal samples, 30 changed by one code and all had zero isolated light. Both ordinary streams contain 360 distinct frames. The loop at 370–372 repeats 010–012 exactly.
- I inspected aligned triplets through the turn, return and adjacent transitions. The matte plinth warms, the monolith keeps its cool highlight, the indirect panel goes black at 325 and returns at 361. Door changes at 041, 081 and 121 show the same broad contact shading and open threshold seam as [the R3 sequence](resume-r3.mp4). At door 041 the shared pixel (464,455) is still (170,196,215). The [separate extended-floor experiment](threshold.md) cannot supply the original Gallery's image or timing evidence. I checked sampled motion visually and the whole sequence numerically. Playback smoothness and linear lighting accuracy remain unverified.

## Desktop intervals and scene counters

All 42 R4 blocks had 120 intervals, host ticks 34–153, GPU sequences 33–152, correct elapsed sums, no drops and no pacing entries. Every log reports `frames=120 selection_free=120`, totaling 5,040 eligible scenes for 5,040 frames. The [counter](../../../../tools/gi-production/gameplay/scene_counters.go) sums scene occurrences per block. This supports one eligible scene per frame in this single-scene fixture. It cannot establish per-frame coverage in a multi-view workload. R3 desktop logs lack the counter. No eligibility markers occur in the visual captures.

I paired matching ticks by arm occurrence in mirrored trial order and ranked the host differences directly. Idle and tour have 720 intervals per arm and door has 360. Times are milliseconds.

| Route | R4 off | R4 shared | Shared mean over off | Paired P95 | Worst |
| --- | ---: | ---: | ---: | ---: | ---: |
| Idle | 0.242741 | 0.270712 | 0.027972 | 0.117099 | 0.531500 |
| Tour | 0.250672 | 0.969738 | 0.719066 | 0.956600 | 1.329100 |
| Door | 0.247046 | 1.409955 | 1.162908 | 0.441400 | 135.665300 |

Updating tour means over off were 0.732375, 0.700916 and 0.723907 ms. Frozen idle added 0.028662 ms. In every trial the door's largest recording cost is at tick 42 (132.152–135.629 ms), followed by the largest host interval at tick 43. The opening added 134.367 ms on average, up from 132.999 in R3. Close and reopen added 0.819 and 0.733 ms. P99 omits all three opening stalls. The door fails the mean limit. The short tour ends before the [recurring relight](resume-endurance.md#recurring-relight-penalty).

R4 samples report 7,819,318 CPU bytes on the updating tour and 15,983,066 after opening the door. Donors rise from 10,048 to 10,616. The three trials report restored fields at 82 and 122, with 847,744 uploaded bytes at each change. These counters cover a subset of memory.

### Common desktop GPU work

The desktop CSVs expose GPU and opaque time. I subtracted opaque from GPU per interval. This residual includes combine and the rest of the frame. The savings column subtracts R4 from R3 in the same arm. Each revision was measured separately.

| Route and mode | R3 outside opaque ms | R4 outside opaque ms | Saving ms |
| --- | ---: | ---: | ---: |
| Idle off | 0.145893 | 0.113728 | 0.032165 |
| Idle shared | 0.146315 | 0.113516 | 0.032799 |
| Tour off | 0.145731 | 0.113284 | 0.032447 |
| Tour shared | 0.145516 | 0.113175 | 0.032341 |
| Door off | 0.148358 | 0.115503 | 0.032855 |
| Door shared | 0.149576 | 0.116169 | 0.033407 |

The entire range of R4 block means outside opaque is below the corresponding R3 range in each arm. Tour opaque changed by less than 0.0001 ms in each arm. This is evidence of a common saving. The incremental host cost still rose from 0.673552 to 0.719066 ms during motion. The comparison also changes [construction keys](packed.md) and uses separate executables, so it cannot assign all changes to the outline shortcut.

## Surface Duo 2

I compared all fields in the R3 and R4 pixel mode records directly against [the isolated uniform cook](uniform-verification.md). Each revision matches across all 48 renderer samples, 12 display crops, change counts, bounds and peaks. Four distinct launch tokens per revision cover all 44 required zero deltas from tick 60, with empty bounds. Shared and frozen agree, both off launches agree, and 895,699 displayed pixels differ from off by more than one code. These are idle hashes. They cannot establish in-motion parity or identify the path taken at each draw.

### Short Android results

I reconciled all 4,320 accepted rows per build with the launch markers, receiver state, CSVs, elapsed sums, GPU sequences, pass counts, per-pass nanoseconds and summary fields. Each uses 720 pairs per route. R3 logged zero eligible scenes in all 36 accepted blocks. The initial R3 shared launch at tour trial 1 slot 0 ended at tick 44 after 11 rows with no completion marker. Only the complete replacement contributes. R4 logged 120 eligible scenes in each of 36 blocks. R4 needed no retries. The single-scene limit on the counters applies here too. All accepted blocks reported zero skipped faces, dropped samples, shadow dispatches and pacing delays. No fallback was logged.

| Revision | Route | Off mean ms | Shared mean ms | Shared increment ms | Paired P95 ms | Frozen increment ms |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Isolated uniform | Tour | 29.8851 | 30.7126 | 0.8275 | 2.4816 | 1.2079 |
| R3 | Tour | 34.4832 | 35.8299 | 1.3467 | 14.6056 | 1.9306 |
| R4 | Tour | 25.9641 | 28.8693 | 2.9052 | 9.4287 | 3.1141 |
| Isolated uniform | Idle | 28.0625 | 29.3273 | 1.2648 | 2.5310 | 1.3097 |
| R3 | Idle | 30.1968 | 31.1300 | 0.9332 | 5.5932 | 2.0102 |
| R4 | Idle | 24.2487 | 25.7770 | 1.5283 | 8.0690 | 1.7216 |

Shared tour averaged 27.91 host updates/s on R3 and 34.64 on R4. R3 had 508 of 720 intervals above 1/30 s and R4 had 113. R3's mirrored trial means over off were −4.818, +9.246 and −0.389 ms. Idle means were +3.766, −2.289 and +1.323 ms. Common combine time varied from 14.46 to 22.03 ms across the six R3 tour off blocks.

R4 tour means over off were +2.164, −0.739 and +7.291 ms. Paired P95s were 4.191, 2.011 and 10.167 ms. All 228 host differences above 5 ms fell in the third trial. Of those, 223 rows also exceeded 5 ms in paired GPU duration. The third trial's two halves added 6.278 and 4.920 ms in opaque alone. R4 tour recording increased by 9.133 ms over off while present fell by 5.809 ms. The timings overlap. All trials remain in the verdict.

### Common Android GPU work

The following are measured pass means in ms. Positive savings mean a lower R4 cost in the same arm.

| Route and mode | Isolated combine | R3 combine | R4 combine | R3 to R4 combine saving | R3 opaque | R4 opaque |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Tour off | 14.618 | 16.990 | 9.012 | 7.979 | 17.382 | 16.859 |
| Tour frozen | 14.354 | 16.949 | 9.354 | 7.595 | 19.355 | 19.633 |
| Tour shared | 14.209 | 16.585 | 9.287 | 7.298 | 19.159 | 19.490 |
| Idle off | 14.391 | 15.574 | 8.957 | 6.617 | 14.533 | 15.190 |
| Idle frozen | 14.179 | 15.553 | 8.877 | 6.676 | 16.556 | 16.997 |
| Idle shared | 14.165 | 15.066 | 8.826 | 6.240 | 15.969 | 16.856 |

In the tour, R4 saved 5.606 ms of combine work with GI off and 4.922 ms with GI updating compared with the isolated cook. Opaque was 1.669 and 3.069 ms slower respectively. Those changes left net GPU savings of 3.931 and 1.842 ms. At idle, R4 saved 5.433 and 5.339 ms of combine time versus the isolated off and updating arms, leaving net GPU savings of 3.821 and 3.550 ms. Each of the 36 R4 combine block means lies below every corresponding mode and route block in both earlier builds. Separate sessions, fluctuating costs of common passes and missing device clock and temperature readings prevent a precise attribution. The gains apply to both arms. Charge the entire paired host increment to GI.

**R4 passed the short phone tour mean and missed paired P95 by 4.429 ms. Idle missed by 1.228 ms.** Idle trial means over off were +0.846, +6.139 and −2.401 ms. All 181 idle differences above 5 ms fell in the middle trial. Idle opaque added 1.666 ms with updates enabled and 1.807 ms frozen. The [sustained isolated pair](resume-endurance.md#surface-duo-2) remains a separate control. The short tests give no sustained or memory qualification.

### Replay

From the checkout root, use fresh output paths when collecting data. The following reads the saved evidence without starting a game. The pass aggregation reads the same raw logs and checks CSV correspondence. The block counters must be checked separately in each log.

```powershell
python -B tools/gi-production/verify/gallery_replay.py --door .cache/gi-r4-images/door --tour .cache/gi-r4-images/tour --door-timing .cache/gi-r4-time/door --tour-timing .cache/gi-r4-time/tour
python -B tools/gi-production/android/passes.py .cache/gi-r3-short
python -B tools/gi-production/android/passes.py .cache/gi-r4-short
```
