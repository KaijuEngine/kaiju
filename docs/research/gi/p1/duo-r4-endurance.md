# Surface Duo 2 sustained replay · R4

**R4 missed both moving cost targets.** At 1280 × 720, live GI added 3.328 ms on average and 12.175 ms at the paired 95th percentile. The [limits](../ACCEPTANCE.md) are 3 and 5 ms. The live run averaged 35.74 host updates per second, but 20 of 179 laps averaged below 30. Peak memory and displayed frame pacing remain unverified. These measurements concern the R4 APK and supersede its [short moving screen](resume-r4-verification.md). They do not measure subsequent builds.

## Evidence and timing boundaries

I independently decoded both Android logs in the [saved trial](resume-r4-long.zip). The 1,625 off batches and 1,433 shared batches had consecutive offsets, valid base64, correct lengths and matching CRC-32. Each batch contains 45 records except the final single closing record. The assembled bytes reproduced both binaries. All ten ZIP entries passed CRC and matched the collection directory after normalizing CRLF to LF in the two logs. The coordinator progress log is local only. Its start, 31 progress samples and completion per arm agree with the records.

| Artifact | SHA-256 |
|---|---|
| resume-r4-long.zip | `cf3f74c5bd5242d23970e3e9196defe62947dec687b2a2479fea8241a7eb747f` |
| APK | `95c746baba9d46b7fbc24ad54a2007e851a60b017a46b77a10ae24ce5920db03` |
| Embedded game.dat | `4120c78f61994ec812dc8fcea785b5e43fc1bd154daf1cf8bd3ed869b544ce75` |
| off.bin | `de319c27e411b31646125d5bf9550f2a8a7c2ae80a2db14831067d142ac91035` |
| shared.bin | `c8aecd3323f94c61e3893beb2a42501daf02b6341f3b88577fde28e5ad9dcf0d` |

I hashed the local APK and its embedded data and matched the long, short and pixel manifests. The distinct launch tokens and build markers identify the same Android 12 research package, temporal16 receiver, six subdivisions, 168 directions and 16 orders. Window and raster both report 1280 × 720. At tick 60 shared had 276 faces, 6,228 sites, one light, 10,048 donors, 60 updates and no skip or fallback. Off reported zero GI work. Shared advanced from 325 to 58,500 updates, exactly 325 per measured lap.

The [camera](../../../../tools/gi-production/gameplay/tour.go) samples before updating the pose. After a 360-update warmup the [recorder](../../../../tools/gi-production/gameplay/sustain.go) starts on camera tick 361, host ID 362. I read five little-endian 64-bit words per row, differenced the consecutive host timestamps and retained the final boundary. The first timestamps were 2,604 ns off and 2,552 ns shared. The closing timestamps in the logs include those offsets. Both arms ended on the first full lap beyond 1,800 seconds. Their preceding boundaries were 1,795.317 and 1,793.216 seconds. Neither stream had a missing host ID, nonpositive interval, absent GPU timing, repeated or skipped GPU sequence, or pass overflow.

| Host measure | Off | Shared |
|---|---:|---:|
| Laps | 203 | 179 |
| Intervals | 73,080 | 64,440 |
| Elapsed seconds | 1,804.217425 | 1,803.069992 |
| Updates/s | 40.505 | 35.739 |
| Mean ms | 24.688252 | 27.980602 |
| P95 ms | 31.152604 | 36.595573 |
| Worst ms | 37.888489 | 67.103542 |
| Intervals above 33⅓ ms | 1,054 (1.44%) | 9,141 (14.19%) |
| Longest consecutive run above 33⅓ ms | 111 (3.91 s) | 173 (6.46 s) |
| Slowest lap, mean ms | 31.511 | 35.248 |
| Mean of latest GPU samples, ms | 24.683461 | 27.892519 |

The GPU sequence was always seven behind the host ID. The polled durations include common passes and lack a pass breakdown. A row's GPU time cannot be attributed to the host update beside it. The first 1,800 seconds contain 60 disjoint 30-second windows. Shared completed only 869 intervals between seconds 180 and 210, or 28.97 updates/s. Its longest run above 33⅓ ms fell between seconds 203.268 and 209.724. Every other shared window and all off windows reached at least 900 completions. The records cannot establish scanout cadence or presented FPS.

## Lap pairing and sensitivity

I paired host intervals by lap number and position within each 360-update lap, using nearest-rank percentiles. The first 179 off laps span 1,588.602 seconds. This pairs the same route positions across separate launches at different elapsed times. Pose identity is inferred from fixed steps, counters and phase. The logs omit camera matrices and the collector's live process and foreground probes.

| Shared minus off, ms | Mean | P50 | P95 | P99 | Worst |
|---|---:|---:|---:|---:|---:|
| First 179 laps of each | 3.328180 | 2.765834 | 12.175469 | 14.788125 | 47.451510 |
| Last 179 laps of each | 3.293503 | 2.790677 | 12.458489 | 15.042345 | 47.630260 |
| First 29 laps of each | 3.895781 | 4.024480 | 13.594166 | 15.292761 | 42.485521 |
| Last 29 laps of each | 2.923358 | 2.350104 | 10.713751 | 14.490886 | 45.411979 |
| All laps averaged at each of 360 positions | 3.292350 | 3.446194 | 3.943746 | 4.132357 | 31.398723 |

All 25 contiguous off windows of 179 laps missed both limits. Paired means ranged from 3.177 to 3.328 ms and P95 from 11.430 to 12.731 ms. These windows overlap. They measure alignment sensitivity. They cannot account for trial order or establish confidence across independent runs. Of 64,440 primary pairs, 22,000 exceeded 5 ms and 17,975 were negative. Of 179 paired laps, 88 exceeded the mean limit and 101 exceeded the P95 limit. Only 76 met both. Averaging each position over many laps suppresses variation. Subtracting the two whole-run P95s gives 5.443 ms. Neither statistic replaces the paired P95.

**Relight explains the largest spikes and only a small part of the average.** The first position after blackout, host ID `362 + 360k`, added 31.382 ms on average with P95 41.643 ms. Of the 179 relights, 178 exceeded the paired 5 ms limit. Of 124 shared host intervals over 50 ms, 123 fell at that position. Excluding all relights for diagnosis still leaves a 3.250 ms mean and 12.042 ms P95. The primary verdict retains all intervals.

## Heat, memory and limitations

The summary uses only complete laps fitting within the first and last five minutes of each run. Off averaged 24.666 and 24.689 ms across 33 laps each. Shared averaged 28.594 and 27.639 ms across 29 and 30 laps respectively. Late performance improved in this pair. Off ran first and shared started warm. Each arm had 30 post-startup polls with battery temperature between 44 and 45 °C and Android thermal status zero. The record contains no chip temperature, clocks or power, so throttling remains unresolved.

Of those polls, 28 off and 27 shared contained process memory. Average PSS rose from 172,972 to 205,946 KiB (+33.77 decimal MB). RSS rose from 247,700 to 297,979 KiB (+51.49 MB). The last off poll corresponds to 73,080 rows already collected and shows a sharp decrease to 136,590 KiB PSS. Excluding the final poll from both arms leaves +32.39 MB PSS and +50.04 MB RSS. These are overlapping process metrics with uneven sampling. They cannot establish GI's allocation peak. The tick-60 counters of 7,819,318 CPU and 1,146,752 GPU bytes cover only tracked storage.

## Offline replay

My independent calculations matched both arm reports and every joint summary field. The repository analyzer reproduced the saved summary as well. From the checkout root, choose a fresh extraction directory.

```powershell
Expand-Archive -LiteralPath docs/research/gi/p1/resume-r4-long.zip -DestinationPath .cache/gi-r4-endurance-replay
python -B tools/gi-production/analyze_sustained.py .cache/gi-r4-endurance-replay/gi-r4-long
```
