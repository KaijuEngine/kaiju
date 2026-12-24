# Independent Afterlight endurance replay

## Method and limits

I read the coordinator's saved [sustained runs](../../../../tools/gi-production/gameplay/sustain.go) separately from [the repository analyzer](../../../../tools/gi-production/analyze_sustained.py). Each arm starts after 360 warm updates. Every little-endian record contains five 64-bit values for host frame, nanoseconds, last completed GPU sequence, GPU nanoseconds and pass overflow. The final record closes the previous interval. Host frame 362 starts lap zero. I checked consecutive frame IDs, strictly increasing timestamps, positive GPU times, monotonic sequences, identical GPU times on repeated polls and zero pass overflow. Both desktop arms end at the first complete 360-interval boundary after 1,800 seconds.

The primary comparison subtracts off from shared at the same lap and update, starting at the beginning of each run. I used nearest-rank percentiles on those differences. Whole-run pose means use all laps. The first and last five minutes include complete laps only. The telemetry totals exclude the first ten seconds of process startup. Host updates measure game progress. They do not establish physical display cadence, image accuracy or resource peaks.

## Desktop R2

**The sustained moving host comparison meets the desktop mean and P95 thresholds. Every lamp return after blackout shows a separate cost spike.** I checked [R2](resume-verification.md#r2-diagnostic-and-desktop-replay) on the saved RTX 4080 SUPER results, driver 621.47, 1280 × 720 window. The short replay established matching raster size. The desktop endurance log records window size only. The local `.cache/gi-r2/build/game.exe` and `game.dat` hashes match the coordinator's launch identity.

| File | SHA-256 |
| --- | --- |
| game.exe | `ba85ac92212eb90a52c133bb2212f4be9f414091e676dac625f5a8c7c51e21b3` |
| game.dat | `c690be50cdb1d031ed3fb11ce3e6927b3cf179b0bf10433b49794b9af39d7418` |
| .cache/gi-r2-long/off.bin | `9accd5f808a9571e831b87d0614175abe88ccb239aeece3de6e4fb2fe71a1e0b` |
| .cache/gi-r2-long/shared.bin | `8f61bd2cf016991b00dcbe6eb451e8de324acabd48dee6d0438500493ca29f56` |

| Host metric | Off | Shared |
| --- | ---: | ---: |
| Complete laps | 19,188 | 5,709 |
| Intervals | 6,907,680 | 2,055,240 |
| Seconds | 1,800.011322 | 1,800.297015 |
| Mean ms | 0.260581 | 0.875955 |
| First five minutes mean ms | 0.260409 | 0.868907 |
| Last five minutes mean ms | 0.260030 | 0.891815 |
| P95 ms | 0.310400 | 1.111600 |
| P99 ms | 0.358600 | 1.334400 |
| Worst ms | 16.661000 | 8.596900 |
| Repeated GPU polls | 32,480 | 195,056 |
| Skipped GPU sequences | 32,480 | 195,055 |

The latest GPU sequence lagged the host ID by five or six. No gap skipped more than one sequence. Repetition affects 0.47% of off and 9.49% of shared intervals. A skipped poll is not evidence of a dropped display frame. Pairing the raw GPU durations to current host updates would be misleading.

| Shared minus off in ms | Mean | P50 | P95 | P99 | Worst |
| --- | ---: | ---: | ---: | ---: | ---: |
| First 5,709 laps of each | 0.614814 | 0.637700 | 0.854400 | 1.075500 | 8.338900 |
| Last 5,709 laps of each | 0.615851 | 0.637100 | 0.853400 | 1.074800 | 8.350400 |
| All laps averaged by pose | 0.615373 | 0.669270 | 0.679752 | 0.683320 | 3.893002 |

The primary pairing compares 536.707 seconds of off against all 1,800.297 seconds of shared. As a sensitivity check I split the first 5,709 matched laps into 30 consecutive groups, the first nine containing 191 laps and the remainder 190. Mean increments spanned 0.590–0.685 ms and paired P95 spanned 0.788–1.004 ms. Both alignments and every group give the same [screen](../ACCEPTANCE.md) result. These observations are correlated and come from one sequential pair. They cannot supply independent trial confidence intervals.

### Recurring relight penalty

The [tour](../../../../tools/gi-production/gameplay/tour.go) switches the lamp off at phase 324, then on at phase zero. All 193 off and 59 shared progress records matched the raw timestamps, window and face counts. Shared advanced by exactly 325 lighting updates per lap, consistent with 324 moving lit poses and the initial clear. During startup it reported 276 faces, 6,228 sites, 10,048 donors, 16 orders, zero skips and no fallback.

At interval 1 of each lap, starting at host frame `363 + 360k`, every one of 5,709 paired differences exceeded 3 ms. Their mean was 3.892178 ms, P95 4.576300 ms and maximum 6.910000 ms. This position accounts for 5,709 of the 6,143 differences above 1.5 ms. The preceding and following positions averaged 0.049015 and 0.704651 ms. The slowdown starts one host interval after the lamp turns on, consistent with the [field](../../../../src/rendering/gi/incident/field.go) requiring a full solve when the previous light list is empty. These records cannot separate solver cost from other work at that update or prove the visual response frame.

### Desktop telemetry and controls

The [sampler](../../../../tools/gi-production/sustain.py) polled roughly every ten seconds. After startup there were 179 observations in each arm. Mean board readings fell from 318.48 to 90.52 W, mean GPU temperature from 73.12 to 40.55 °C and mean graphics clock from 2,624 to 2,207 MHz. The shared arm ran far fewer updates per second. These values reflect different device utilization and cannot establish isolated GI energy savings.

Peak working-set counters reached 153.944 and 185.516 decimal MB. Maximum sampled private bytes were 459.391 and 488.706 MB. The peak working-set difference was +31.572 MB. Shared startup reported 8,600,888 tracked CPU and 997,248 GPU bytes. Neither the process differences nor these snapshots account for all driver, staging and scratch allocations. The 128 MB limit remains unverified.

Desktop controls use the environment to select fixed-step mode. In this build the input guards check the separate `Sustain` and `Measure` strings. No intervention is evident in the recorded lamp progression. Camera transforms and manual inputs were not logged. Retain that limit on pose claims.

From the checkout root, run `python -B tools/gi-production/analyze_sustained.py .cache/gi-r2-long` to reproduce the primary statistics. For a fresh trial set `AFTERLIGHT_RECEIVER=adaptive` and `AFTERLIGHT_SAMPLER=temporal16` and use `python -B tools/gi-production/sustain.py GAME NEW_DIR`. The two large desktop binaries remain in the local evidence directory.

## Surface Duo 2

**The isolated uniform-map APK missed all three sustained moving screens.** Shared ran at 28.85 host updates/s. Its paired mean exceeded the 3 ms target by 1.683 ms and P95 exceeded the 5 ms target by 10.087 ms. These results supersede the [short motion screen](uniform-verification.md#short-timing-replay) for this APK. They do not qualify the separate runtime alternate or any later rendering changes.

I checked the [phone archive](resume-phone-long.zip) against the short and pixel manifests. The same APK, game.dat, session version, research package, temporal16 receiver, six subdivisions, 168 directions, 16 orders and 6,228 sites were used. Both successful launches have distinct session tokens, Android 12, 1280 × 720 window and raster. Tick 60 reports 60 shared updates, one light, 10,048 donors and no skips or fallback. Shared advances from 325 to 47,450 updates, exactly 325 per lap.

The first shared startup timed out before any accepted rows. Its log and partial binary are empty. Two process polls at 1.67 and 62.885 seconds cannot identify the cause. The separate retry ran uninterrupted. The [collector](../../../../tools/gi-production/android/long.py) gated the active process and foreground during collection. The stored logs permit independent checks of launch metadata and timing continuity but omit those live probes.

I decoded every base64 batch and checked offsets, lengths and 2,490 CRC-32 checksums against the logs. The 1,329 off and 1,161 shared batches reassemble to the two exact binaries. Both runs end at the first complete lap beyond 30 minutes. The last batch contains the single closing record. My independent statistics and telemetry match both arm summaries and every joint summary field. I also reran the repository analyzer from the archive. All 14 entries passed CRC and byte comparison, including the rejected attempt and coordinator progress log. The archive contains no serials, user paths or application payload.

| File | SHA-256 |
| --- | --- |
| resume-phone-long.zip | `b3e9b9603e8cd1882d6ca07c5ee25ffab0a518ac3a64a02838d87f610224f3c3` |
| off.bin | `a928200240662a9d036d52f29cd974ecbc095b89b45937761e8f173446b95fb2` |
| shared.bin | `1fb6c473f26e829d443bc968a75ddc785036d6b0ca838dd32403505812557e77` |

| Host metric | Off | Shared |
| --- | ---: | ---: |
| Complete laps | 166 | 145 |
| Intervals | 59,760 | 52,200 |
| Seconds | 1,801.093042 | 1,809.239778 |
| Updates/s | 33.180 | 28.852 |
| Mean ms | 30.138772 | 34.659766 |
| First five minutes mean ms | 28.536326 | 34.711297 |
| Last five minutes mean ms | 31.057863 | 34.551830 |
| P95 ms | 36.643542 | 45.772969 |
| P99 ms | 42.338906 | 49.024270 |
| Worst ms | 55.648437 | 67.392552 |
| Intervals above 1/30 s | 9,434 (15.79%) | 26,731 (51.21%) |
| Laps below 30 updates/s | 15 | 74 |

GPU sequence increments were exactly one, always seven behind the recorded host ID, with no repeated polls, gaps or pass overflow. Mean polled GPU durations were 30.134 ms off and 34.589 ms shared. These include common work. The sustained records lack the per-pass breakdown needed to attribute that difference.

### Sensitivity and relighting

| Shared minus off in ms | Mean | P50 | P95 | P99 | Worst |
| --- | ---: | ---: | ---: | ---: | ---: |
| First 145 laps of each | 4.682698 | 3.801094 | 15.086615 | 18.881354 | 43.109635 |
| Last 145 laps of each | 4.243162 | 3.266095 | 15.337448 | 18.566354 | 44.160729 |
| All laps averaged by pose | 4.520993 | 4.737054 | 5.187330 | 5.373425 | 26.041831 |

The first 145 off laps took 1,564.803 seconds. Across all 22 possible contiguous off windows of that lap count, paired means range from 4.212 to 4.683 ms and P95 from 14.640 to 15.836 ms. **Every alignment misses.** The windows overlap. They test sensitivity to which part of off is used, without controlling for differences in thermal history or workload between arms.

The worst repeated phone interval occurs at phase 0, host frame `362 + 360k`, on relight. All 145 paired increments there exceeded 5 ms, averaging 26.216 ms with P95 34.211 ms. Overall 21,636 pairs exceeded 5 ms and 9,137 were negative. Even eliminating the entire phase-zero penalty would save only 0.073 ms of the paired mean. Excluding phase zero for diagnosis leaves a 4.623 ms mean and 14.962 ms P95. The full verdict includes every interval.

### Phone telemetry and limits

The 30 post-startup polls per arm read 43–45 °C battery off and 44–45 °C shared with thermal status zero. No chip clocks, chip temperature or power measurements were recorded. A constant thermal status alone cannot exclude throttling. Of those polls, 18 off and 29 shared contain memory values. Average PSS rose from 167,112 to 189,116 KiB (+22.53 decimal MB). Average RSS rose from 245,243 to 280,432 KiB (+36.03 MB). These overlapping process measurements have different sharing rules and uneven coverage. The tick-60 counters of 8,600,888 CPU and 1,146,752 GPU bytes omit untracked allocations. The 32 MB working-memory limit remains unverified.

To replay offline from the checkout root, use a fresh extraction directory.

```powershell
Expand-Archive -LiteralPath docs/research/gi/p1/resume-phone-long.zip -DestinationPath .cache/gi-flat-long-replay
python -B tools/gi-production/analyze_sustained.py .cache/gi-flat-long-replay
```
