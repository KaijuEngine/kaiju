# Surface Duo 2 endurance check

**The published receiver met the 3 ms incremental mean target. It missed both the 5 ms paired P95 target and the 30 updates/s floor.** This is one off run and one shared run in the 1280 × 720 Gallery tour on Android 12. The later 16-order APK has separate pixel evidence. Its timings cannot be inferred from this pair.

## Independent replay

I decoded the base64 records directly from the two logs in [white-long.zip](white-long.zip), checked all 2,346 CRC-32 checksums and offsets, and compared the concatenated bytes with each binary. Both SHA-256 digests matched. The build identifiers, launch tokens, mode, route, output and raster dimensions agree. Frame and GPU sequence numbers increment by one throughout, with positive GPU durations, increasing host timestamps and zero reported pass overflow.

I unpacked five little-endian unsigned 64-bit values per record, differenced adjacent host timestamps, checked complete 360-update laps and independently recomputed the two per-mode summaries, telemetry and joint statistics. The archived JSON values and [white-long.json](white-long.json) agree. The last row closes the final interval. Shared reports 325 updates at the start and 46,475 at the end, a gain of 325 per lap. The [tour](../../../../tools/gi-production/gameplay/tour.go) extinguishes the lamp during the final tenth of each lap.

| Host interval metric | Off | Shared |
|---|---:|---:|
| Complete laps | 151 | 142 |
| Intervals | 54,360 | 51,120 |
| Elapsed seconds | 1,803.864 | 1,810.725 |
| Updates/s | 30.135 | 28.232 |
| Mean ms | 33.183658 | 35.421074 |
| P95 ms | 40.390677 | 42.298907 |
| P99 ms | 41.865521 | 43.588594 |
| Maximum ms | 45.016354 | 63.094167 |
| Over 1/30 s | 24,112 (44.36%) | 31,968 (62.54%) |
| First complete laps within five minutes, mean ms | 33.168532 | 34.520070 |
| Last complete laps within five minutes, mean ms | 32.515486 | 35.033619 |

## Which comparison answers the target?

Pair the first 142 complete laps by update index and subtract off from shared. The faster run contributes nine more laps to its standalone distribution. Upper percentiles use nearest rank.

| Increment in ms | Mean | P50 | P95 | P99 | Maximum |
|---|---:|---:|---:|---:|---:|
| 51,120 paired intervals | 2.203303 | 1.704739 | 10.673333 | 13.012187 | 22.761615 |
| 360 differences of per-pose means across all laps | 2.237416 | 2.403266 | 2.876428 | 3.002755 | 3.179801 |
| Difference between separate whole-run statistics | 2.237416 | 3.006823 | 1.908230 | 1.723073 | 18.077813 |

Only the first row measures the distribution of matched update differences. Averaging each pose smooths out variation between laps. Subtracting separate P95s compares two potentially unrelated observations. Neither lower P95 clears the [acceptance criterion](../ACCEPTANCE.md).

There were 16,421 paired increments above 5 ms (32.12%) and 15,295 below zero (29.92%). As a sensitivity check, I slid the 142-lap comparison across all ten contiguous 142-lap windows of off, preserving the pose index. Mean increments spanned 2.174–2.222 ms and P95s 10.070–11.325 ms. Every window gave the same pass and miss. These overlapping windows are highly correlated. They do not provide ten independent trials or a confidence interval. The separate executions have different elapsed time at the same pose. Scheduling, pacing and thermal drift can affect the tails, so these observations cannot isolate individual GI operations. Host updates also do not count physically presented frames.

## Memory and thermal limits

After the initial ten-second exclusion, both sets of 30 telemetry samples report a constant battery reading of 45 °C and thermal status 0. This sparse telemetry cannot rule out throttling. One off reading at 1,150.61 s lacks both process memory fields. The summary correctly uses 29 off and 30 shared samples. Average process PSS rose from 164,407 to 223,649 KiB and RSS from 261,181 to 302,747 KiB. Those increases of 60.66 and 42.56 decimal MB warrant investigation. They are alternative process measurements with different sharing rules. They cannot be added or assigned entirely to GI. The tick-60 shared counters of 8,160,520 CPU bytes and 1,715,360 GPU bytes cover only tracked resources. The 32 MB working-memory objective remains unverified.

## Pixel record cross-check

The [white pixel record](white-pixels.json) matches the endurance manifest's APK, asset archive, receiver and build version. The [decay16 record](decay16-pixels.json) has the same asset archive and receiver but a different APK and version. Within each build all three renderer hashes at ticks 60, 90 and 120 agree per mode. All three display samples agree with each mode's display digest. Off equals repeat-off, lookup equals shared, both builds have identical off records, and their lit records differ. Renderer and display hashes are compared within their own capture paths.

| Idle display difference from off | Changed pixels | Above one code | Peak delta |
|---|---:|---:|---:|
| White | 896,547 | 894,243 | 43 |
| Decay16 | 896,564 | 895,705 | 96 |

The reported bounds and counts are consistent with 1280 × 720. The JSONs contain hashes and statistics only, so I could not recompute the counts from RGB bytes. These are [stationary controls](../../../../tools/gi-production/android/receiver_pixels.py). They cannot verify continuous motion, multi-bounce accuracy or every frame of the sustained run.

To reproduce the published summary without a device, extract the archive into a fresh directory and run the [analyzer](../../../../tools/gi-production/analyze_sustained.py) from the repository root.

```powershell
Expand-Archive -LiteralPath docs/research/gi/p1/white-long.zip -DestinationPath .cache/white-replay
python tools/gi-production/analyze_sustained.py .cache/white-replay
```

## Decay16 short trials

**The paired tour and idle means are negative in the archived data. They do not establish that adding GI speeds up the game.** The short shared tour meets the numerical mean and P95 screens. The pooled idle mean also falls below 0.3 ms, but the last mirrored trial misses by over 5 ms. The run-to-run variation is too large to establish a reliable stationary cost. This check is separate from the white endurance trial.

### Identity and checks

I checked all 111 members of [decay16-duo.zip](decay16-duo.zip), SHA-256 `9da1672102d114ad4d309b679cbca737f200fea61a9728b8f451f798e7d7a9bb`. The manifest agrees with [decay16-pixels.json](decay16-pixels.json) on APK digest `25616bc23328abca18f5e7d7bafdd17e69c75a0accaaf8f5dd49c7d9b92514da`, asset archive digest, published receiver and session version. The logs match that build marker. The timing archive does not contain an APK or an order count in the runtime counters. Its identification as the 16-order candidate relies on the supplied build record.

All 36 launch tokens are unique. Each appears on the expected session, diagnostic, build and completion records. Each log reproduces its CSV and pass report. All 4,320 rows cover ticks 34–153 and sequences 33–152 per launch, with 1280 × 720 output and raster, positive Adreno 660 timestamps, matching elapsed sums, no pacing entries above zero and no reported drops. Each pass block sums to the logged pass duration. GPU totals and opaque durations match the per-frame records. I recomputed every field of the [timing summary](decay16-duo.json) and [pass summary](decay16-passes.json) and checked both against the embedded JSON.

The active modes report 276 faces, 6,228 sites, 10,048 donors and one light at tick 60. Shared tour reports 60 updates and 294,912 bytes uploaded. Shared idle and both lookup routes report one update and zero bytes uploaded at that tick. The off counters are zero. None of these tick-60 samples shows a fallback, skipped placement or second solve.

### Direction of the measured differences

For each route, the first and third trials run off, lookup, shared, shared, lookup, off. The second reverses the order. Pair each occurrence by trial and tick, then subtract off from the active interval. Each row has 720 pairs across six launches per mode. Values are in milliseconds.

| Route and mode | Mean host interval | Host increment | Host P95 increment | GPU increment | GPU P95 increment |
|---|---:|---:|---:|---:|---:|
| Tour lookup | 28.531195 | +0.453226 | +7.838802 | +0.453965 | +7.707760 |
| Tour shared | 23.984461 | −4.093508 | +1.607969 | −4.111071 | +1.470573 |
| Idle lookup | 25.953650 | −0.198674 | +5.799374 | −0.208587 | +5.706302 |
| Idle shared | 25.463019 | −0.689305 | +7.056978 | −0.692590 | +7.007239 |

Off averaged 28.077969 ms on tour and 26.152323 ms idle. GPU means track host means closely. On tour the shared GPU shift includes −1.969991 ms in opaque and −2.127261 ms in combine. On idle the shared opaque pass costs +0.079964 ms while combine changes by −0.770151 ms. GPU and host intervals overlap. Do not add the columns. Subtracting already rounded pass averages changes the idle shared GPU increment by 0.000001 ms.

| Mean host increment by mirrored trial (ms) | Trial 1 | Trial 2 | Trial 3 |
|---|---:|---:|---:|
| Tour lookup | +2.446326 | −3.256647 | +2.170000 |
| Tour shared | −2.682525 | −6.972174 | −2.625826 |
| Idle lookup | −4.141405 | +0.888376 | +2.657008 |
| Idle shared | −7.069663 | −0.963828 | +5.965577 |

Even the six **off** launch means span 22.964–30.918 ms on tour and 21.704–29.253 ms idle. Two of six shared tour launch pairs have positive mean increments despite all three mirrored trial means being negative. The combine pass also shifts substantially across runs. The sample size for assessing drift is three mirrored trials per route. Adjacent updates within a launch share device conditions and do not give 720 independent repetitions. There are no concurrent clock or thermal traces in this archive to identify the cause. The stationary pixel records confirm that shared and frozen lookup produced the same sampled image even though their timings differ. Sustained qualification requires its own matched evidence on this build.

To recheck the pass totals offline, extract [the short archive](decay16-duo.zip) and run `python tools/gi-production/android/passes.py .cache/decay16-replay` with the extracted directory. The [session reader](../../../../tools/gi-production/android/session.py) validates launch markers and per-frame records before the [pass aggregation](../../../../tools/gi-production/android/passes.py).
