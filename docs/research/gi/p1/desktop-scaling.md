# Independent Gallery desktop scaling replay

**R5 preserved the 720p images. Its short moving tour passed the desktop host targets at all three resolutions. The separate 720p scaling run missed idle, and the first door opening still stalled.** The solver-only restart preserved all images. A simultaneous change to the isolated view failed the sealed-door check.

This review used the [declared comparisons](resume-trials.md), saved Windows Gallery artifacts and [acceptance limits](../ACCEPTANCE.md). I launched no builds, trials, editor sessions or device commands. These are short development results. The short intervals stop before the tour blackout and cannot establish recurring relight cost, sustained performance or mobile behavior.

## Matched inputs and controls

The original source tar identifies revision `c5c04c9b6f7a8e74a7b0d1eb0271c6fa90dd6488`. I resolved mesh and material indices, replaced generated IDs by project paths and entity names, and compared source data excluding compiled material Program fields. Original, [R4](resume-r4-verification.md) and R5 agree on all 25 Gallery entities and five Studio materials. Gallery.obj, Stone.png and the bench, capture, door, tour and base Go sources agree byte for byte. Original and R5 author logs report five editable materials of five, five components, one Stage and no validation issues. This comparison covers disk state. Inspector, Play and live editor validation are separate checks.

| Local artifact | SHA-256 |
| --- | --- |
| gi-base/build/game.exe | `3ddcc0a3850e250e9cd571ce0d6f02efb94f14c54ddf5287c52d2b315a676c5d` |
| gi-base/build/game.dat | `dda315c0f679c60928d90b21207c65838085c7be5c9a481301fd3307b96d1bf5` |
| gi-r5/build/game.exe | `02fda5feaf3ee9cf80fc5658d36c107965856b3a72b9e62566b520bead91b338` |
| gi-r5/build/game.dat | `90508a78903634a0725bcd64d55d8686d05b66889793c26a7ec0131e4a57436e` |
| gi-r5/build/scale.exe | `91142f730bc24c440dbf094cdc3ec412a9cac4b05fcac448d12294946b4f0b90` |
| gi-r5/build/restart.exe | `c4acf0228715d7b38de65080724b5c359ba48a6764c492f6843ff5b3284aaff0` |
| gi-r5/build/restart2.exe | `53c0db5150970c2ca80c8674b11d1d743f13399608137e4c1e10d6aa6f89e71c` |

The original and R4 binary and data digests also match `.cache/gi-base-time/summary.json`. R5's resolution provider and two restart builds share the R5 build directory. The timing headers identify actual window and raster, mode, route and GPU. They do not authenticate the binary or archive at launch. The 720p resolution-provider run remains separate from ordinary R5.

## Image replay and restart

I compared individual PNG SHA-256 values against the preserved [R3 digests](resume-r3.zip), in door 010–160 then tour 010–372 order, off then shared then shared-indirect per route. All 514 original frames in `gi-base-images` match the corresponding R4 off frames. R4, R5 and the corrected `gi-restart2-images` have exactly the same 1,542 digests. SHA-256 over their concatenated binary digests is `9fe915e48f56b2e7fddf720825b90f48139c556ff417170319b716c3ea527bc0`. This preserves the [moving controls and limitations](resume-r4-verification.md#identity-and-image-checks), including all 36 blackout frames, the relight at 361 and returns at 370–372. Every off and combined comparison passed in both restart attempts.

The first restart overlay also changed `surface_gi_lattice.go`. All 1,089 tour files and 382 of 453 door files still matched. In every sealed isolated image, three pixels at (418,503), (441,479) and (464,455) changed from black to RGB (206,202,196). Off is (170,196,215) there. I decoded the changed pairs and counted 213 differing pixel samples across 71 frames. The discrepancy follows the threshold seam. This violates the black control irrespective of cause. The open isolated sample at (206,671) stayed (79,50,36) in all 80 open images for R5 and both restart builds. The separate [1 mm joint](threshold.md) uses different geometry.

The corrected overlay lists only donor.go, field.go and propagation.go. The image regression disappeared. The reported tour CPU counter rose from 7,819,318 to 7,968,910 bytes, a difference of 149,592. The two-field door counter rose from 15,983,066 to 16,282,250 bytes. Each increment is 120 bytes per field above the 6,228 × 24-byte payload. The largest sampled GPU counter remained 997,248 bytes. These sampled counters cover only part of the working set. Unchanged output cannot establish a restart cache hit or speedup.

## Short host intervals

I parsed the raw CSVs in `.cache/gi-base-time`, `gi-r5-time/{tour,door}` and `gi-r5-{1280x720,2560x1440,3840x2160}`. All 174 blocks contained 120 records, totaling 20,880 intervals. Windows and rasters matched each requested size. The device was an NVIDIA GeForce RTX 4080 SUPER with 64-bit timestamps at 1 ns. Ticks 34–153 and GPU sequences 33–152 were consecutive. Elapsed totals matched exactly, with no dropped samples or pacing delays. The original's 12 empty logs are expected. The other 162 blocks each reported 120 selection-free scenes, consistent with one per frame in the single-scene fixture. I checked the GI snapshots with the [replay checker](../../../../tools/gi-production/verify/gallery_replay.py). No skipped faces or fallback appeared.

I paired equal ticks by arm occurrence within each of three mirrored trials, ranking signed differences by nearest rank. Tour and idle each have 720 pairs, door has 360. I reproduced the saved numerical summaries and the R4 tour and idle results from raw records. All times below are milliseconds. Overheads are relative to the matching off launch.

| Executable and route | Off mean | Frozen mean | Updating mean | Increment | Paired P95 | Paired maximum |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| R5 ordinary 720p tour | 0.277290 | 0.276884 | 0.987370 | 0.710080 | 0.9508 | 14.7954 |
| R5 scale 720p tour | 0.251602 | 0.278821 | 0.956078 | 0.704477 | 0.9113 | 1.4401 |
| R5 scale 1440p tour | 0.789129 | 0.843024 | 1.017556 | 0.228428 | 0.5434 | 1.1222 |
| R5 scale 2160p tour | 1.717694 | 1.808938 | 1.803562 | 0.085868 | 0.6521 | 1.3358 |
| R5 ordinary 720p idle | 0.241711 | 0.282093 | 0.270096 | 0.028384 | 0.1089 | 0.4216 |
| R5 scale 720p idle | 0.258487 | 0.277351 | 0.384605 | **0.126118** | 0.4425 | 8.2407 |
| R5 scale 1440p idle | 0.764357 | 0.813127 | 0.803563 | 0.039206 | 0.3037 | 0.7236 |
| R5 scale 2160p idle | 1.654009 | 1.735474 | 1.739361 | 0.085351 | 0.7686 | 1.2407 |
| R5 ordinary 720p door | 0.246876 | — | 1.421081 | **1.174205** | 0.4584 | 139.1214 |

- Original versus R4 off is a separate matched 720p control. Idle fell from 0.273906 to 0.243611 ms, a paired mean of −0.030295 and P95 of +0.0763. Tour fell from 0.279451 to 0.250075 ms, a mean of −0.029375 and P95 of +0.0848. All six mirrored trial means favored R4 off. Retain these engine-wide differences separately from GI.
- The **720p scaling idle miss** remains in the result. Trial increments were +0.028468, +0.277978 and +0.071907 ms. The median pair was +0.04255 ms. Eleven intervals over +1.5 ms accounted for 47.6624 of the total 90.8049 ms increment. Nine were in `idle-1-5-shared-adaptive` and two in `idle-2-2-shared-adaptive`. Their paired GPU differences were +0.0272 to +0.03328 ms. Host variability could explain the miss. The records cannot identify a scheduler, driver or engine cause.
- The ordinary tour had a +14.7954 ms pair at trial 2 slot 2 tick 61, with GPU +0.028832 ms. The opposing tail reached −9.9898 ms. Frozen mean over off was −0.000406 ms with median +0.0275 ms. Keep both tails when interpreting small differences.
- Door recording at tick 42 took 134.934–139.055 ms. The next host interval averaged +136.697 ms. Close and reopen added +0.797 and +0.871 ms. P99 was only +0.9766 ms because it missed all three first openings.

## GPU and recording costs

The [desktop recorder](../../../../tools/gi-production/gameplay/bench.go) exports total GPU, opaque, CPU record and present spans. It cannot separate combine from the other non-opaque passes. Total GPU includes all passes. Columns below are mean times in ms. Deltas use updating minus off.

| Case | GPU off | GPU frozen | GPU updating | GPU delta | Opaque delta | Record delta | Present delta |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ordinary 720p tour | 0.211802 | 0.240041 | 0.239834 | 0.028032 | 0.028132 | 0.759972 | 0.008426 |
| Scale 720p tour | 0.211589 | 0.239925 | 0.239766 | 0.028177 | 0.028332 | 0.750299 | 0.002321 |
| Scale 1440p tour | 0.725780 | 0.775017 | 0.759205 | 0.033425 | 0.038800 | 0.793657 | 0.009324 |
| Scale 2160p tour | 1.648697 | 1.733691 | 1.733792 | 0.085095 | 0.077798 | 0.812295 | 0.003240 |
| Ordinary 720p idle | 0.204888 | 0.232695 | 0.232688 | 0.027800 | 0.027970 | 0.002842 | −0.002021 |
| Scale 720p idle | 0.205076 | 0.232768 | 0.233558 | 0.028481 | 0.028511 | 0.030376 | 0.016073 |
| Scale 1440p idle | 0.700144 | 0.746874 | 0.740139 | 0.039995 | 0.042354 | 0.003421 | −0.002149 |
| Scale 2160p idle | 1.585670 | 1.657172 | 1.665760 | 0.080090 | 0.073407 | 0.003733 | −0.002356 |
| Ordinary 720p door | 0.207158 | — | 0.230538 | 0.023380 | 0.022600 | 1.161258 | 0.006713 |

From original to R4 off, GPU fell 0.029220 ms at idle and 0.029425 ms on tour while opaque rose 0.003661 and 0.003798 ms. R4's updating tour added 0.027918 ms in opaque. R5 ordinary added 0.028132 ms, so this desktop comparison shows no opaque saving from the header change. The host increment fell from 0.719066 to 0.710080 ms amid the tails above.

At 4K, off GPU cost alone reached 1.649 ms. The smaller host difference is consistent with CPU and GPU work overlapping. Recording still added 0.812 ms. Adding these spans to the host interval would double count work. High-resolution rows establish reported extents and timing only. No matched high-resolution image sequences were supplied.

## Saved replay

Run from the checkout root with the local captures retained. Substitute `gi-restart-images` in the second command to reproduce the rejected sealed control. The archived R3 hashes provide the common 720p reference. For scaling and original, the checker expects ordinary adaptive 720p headers, so replay the raw intervals using the pairing method above and the requested size and mode from each filename and header.

```powershell
python -B tools/gi-production/verify/gallery_replay.py --door .cache/gi-r5-images/door --tour .cache/gi-r5-images/tour --door-timing .cache/gi-r5-time/door --tour-timing .cache/gi-r5-time/tour --check-composite docs/research/gi/p1/resume-r3.zip
python -B tools/gi-production/verify/gallery_replay.py --door .cache/gi-restart2-images/door --tour .cache/gi-restart2-images/tour --check-composite docs/research/gi/p1/resume-r3.zip
```
