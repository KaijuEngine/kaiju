# Surface Duo 2 sustained replay · R8 triangles

**R8 missed both [moving GI limits](../ACCEPTANCE.md).** The paired increase was **3.410 ms mean and 11.438 ms p95** against limits of 3 and 5 ms. All 23 possible contiguous alignments of whole laps missed both. The first frame after blackout improved substantially from [R4](duo-r4-endurance.md). The remaining cost extends throughout the lit tour. The phone averaged 34.11 host updates/s with GI, with 11 of 171 laps below 30.

## Input and collection audit

The [archive](resume-triangle-long.zip) has SHA-256 `7eb1e00a358ca316609afe0f1b5e23cf2852ee8ceb804b20045b7a8389f97822`. All 24 unique entries passed CRC. I compared 23 files byte for byte against the original collections and independently recalculated the remaining file, `cadence.json`. After extraction, run `python -B tools/gi-production/cadence.py <directory>/complete`. I also decoded the underlying batches independently and reproduced the R4 and R8 summaries from raw records.

| Artifact | SHA-256 |
|---|---|
| Local R8 APK | `8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192` |
| Embedded assets/game.dat | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |
| complete/off.bin | `0111d0e60b8f1ac35a33b0ae095866716d3072a072f92c5624d8118e523d8a40` |
| complete/shared.bin | `f0f5114bc7470ee8f677e20cb328da44239bcd91f3ba12a1285ad7dc1a377537` |

The APK passed ZIP CRC. Its binary manifest contains `org.kaiju.afterlight.research` and `session-temporal16-de5c8132ac484ddaaa1af71ff0962cf7`. The version, APK and embedded data agree with the [short, idle and moving checks](triangle-duo.md). This covers the original triangle build only. The host collector checks the installed APK digest. The saved records allow verification of the supplied APK and launch markers, with no independent live process or foreground check after collection.

The archive preserves three stages of collection on December 23, 2026. Times below use local file creation and write times, rounded to seconds. The scores use the recorded monotonic clock.

1. `gi-bary8-id-long` off ran from 17:06:06 to 17:18:24 before log collection broke. Its 624 complete batches reconstruct `interrupted/off.partial`, with 28,080 records spanning 727.440 s. It lacks a close marker and contributes zero scored intervals.
2. `gi-bary8-id-long2` finished off from 17:33:16 to 18:03:26. Three successive shared attempts supplied no accepted identity or rows. Each retained an empty log and partial stream plus two telemetry polls under `missing-identity/`. These establish rejected starts. Filtered files alone cannot establish why the markers went missing.
3. `gi-bary8-id-long3` reused the complete off measurement. Its manifest, off log, binary, CSV and off summary exactly match the second collection. The revised collector listens before launch and filters the process, log tag and session token. Accepted shared ran from 18:09:45 to 18:40:04, about 379 seconds after off closed. Only the two complete streams count. They cover 3,605.339 measured seconds (1.0015 hours) in fixed off then shared order, with separate warmups.

The two accepted starts have distinct matching session, diagnostic and build tokens. Both used Android 12, the moving tour, temporal16, six subdivisions, 1280 × 720 window and raster, with 168 directions configured. Off reported zero faces and updates. At tick 60 shared reported 276 faces, 6,228 sites, one light, 10,048 donors, 16 orders, 60 updates, feedback age 59, no skips or fallback. The shared update counter went from 325 at the measured start to 55,900 at close, exactly 325 per lap.

## Record boundaries and pacing

I checked consecutive batch offsets, base64, CRC-32 and record lengths. Off had 1,545 batches and shared 1,369, each with 45 rows except for one final closing row. The decoded bytes reproduced the binaries above. Every 40-byte row encodes five little-endian unsigned 64-bit values. Host IDs increment by one from 362, ending at 69,842 and 61,922. GPU sequence stayed exactly seven behind host ID, durations were positive and drop counts zero, including the interrupted stream.

After 360 warmup ticks the [sampler](../../../../tools/gi-production/gameplay/sustain.go) starts at tick 361. Consecutive timestamps give one interval per tour position. The penultimate complete lap boundaries were at 1,792.131 and 1,792.139 s. Both runs closed at the first whole lap beyond 1,800 s. Each row below uses every complete interval in its arm. Host cadence does not measure display scanout.

| Arm | Laps | Intervals | Seconds | Updates/s | Mean ms | Median | p95 | p99 | Worst |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Off | 193 | 69,480 | 1,800.737 | 38.58 | 25.917 | 25.457 | 32.964 | 35.542 | 46.133 |
| Shared | 171 | 61,560 | 1,804.601 | 34.11 | 29.315 | 28.841 | 36.633 | 38.975 | 41.009 |

Off exceeded 33⅓ ms on 2,944 intervals (4.24%), with a longest consecutive stretch of 101 intervals (3.534 s). Shared exceeded it on 11,667 (18.95%), including a stretch of 172 (6.290 s). All off laps averaged at least 30 updates/s. The slowest shared lap was the last at 34.617 ms per update. In disjoint 30-second windows from the measured start through 1,800 s, the minimum completion counts were 965 off and 874 shared. The latter occurred at 1,170–1,200 s and was the only window below 900.

## Independent pairing and sensitivity

I subtracted off from shared at each equal lap and position, retaining all 61,560 pairs in laps 1–171. The off prefix took 1,594.661 s. The table uses nearest-rank percentiles of signed differences. Subtracting the two arm p95s instead would give 3.670 ms and obscure the tail.

| Position within 360-tick lap | R4 mean ms | R4 p95 | R8 mean ms | R8 p95 |
|---|---:|---:|---:|---:|
| All paired intervals | 3.328 | 12.175 | 3.410 | 11.438 |
| First light after blackout, 1 | 31.382 | 41.643 | 1.518 | 7.435 |
| Remaining lit, 2–324 | 3.480 | 12.282 | 3.642 | 11.667 |
| Blackout, 325–360 | 1.187 | 8.198 | 1.382 | 7.641 |
| All except first light | 3.250 | 12.042 | 3.416 | 11.445 |

R8 paired median, p99 and worst were +3.420, +13.567 and +22.627 ms. Of all pairs, 22,453 exceeded +5 ms and 15,100 were negative. Of 171 laps, 96 missed the mean limit and 112 missed p95. Only 56 passed both. R4 had 203 off and 179 shared laps, 88 mean misses, 101 p95 misses and 76 passing both. R4 shared had 20 laps below 30 updates/s. First-light misses over 5 ms fell from 178/179 to 28/171. The separate runs do not isolate any one code change.

Across every contiguous 171-lap off window, paired means ranged from +3.003907 to +3.410342 ms and p95s from +10.538 to +11.438 ms. Comparing the first 29 laps in each arm gave +4.999/+12.852 ms and the last 29 gave +3.776/+11.381 ms. Averaging each position over all laps of each arm first gave +3.397/+4.120 ms across the 360 positions, with 300 above +3 ms. This smoothing hides individual slow intervals.

## Heat, memory and GPU diagnosis

The first and last five minutes of whole laps averaged 24.248 → 26.242 ms off (34 and 31 laps) and 29.100 → 30.066 ms shared (28 and 27 laps). Among 29 off and 30 shared telemetry polls at least ten seconds after launch, off battery temperature rose from 42 to 45 °C, shared stayed at 45 °C and Android thermal status stayed zero. Mean app PSS was 171,087 versus 205,431 KiB and RSS 245,582 versus 296,496 KiB. Launch-relative polling cannot establish GI peak allocation, chip temperature, clocks or power.

After dropping the first GPU boundary, mean completed GPU duration was 25.912 ms off and 29.308 ms shared, a +3.396 ms difference across the full runs. Correlations between host and GPU lap means were 0.999930 and 0.999866. Over the first 171 laps the GPU mean increase was +3.408920 ms. The paired GPU and host lap differences correlated at 0.999906, agreeing within 0.133 ms on every lap. R4's corresponding paired GPU increase was +3.245 ms. This points to GPU work as the main place to investigate sustained cost. The delayed completed samples cannot identify a current camera pose or separate opaque shading from the combine pass.

The [cadence diagnostic](../../../../tools/gi-production/cadence.py) compares matching positions a lap apart within each arm. Even with no mode change, p95 reached +6.203 ms off and +7.153 ms shared, increasing to +8.332 and +8.928 ms half a run apart. Independently resampling circular five-lap blocks in each arm (2,000 draws, seed 381) gave a central 95% range of +2.895 to +3.957 ms for the whole-run mean difference. Fixed order, unequal lengths and heat drift limit interpretation. This is a sensitivity check only. All original intervals remain in the score.

Prioritize per-pass GPU timestamps for opaque and combine, with sequence and coverage checks, then repeat short warmed comparisons in reversed and alternating order. Record GPU clocks where supported. This would separate persistent GPU cost from variation in cadence before attributing the entire paired tail to GI.
