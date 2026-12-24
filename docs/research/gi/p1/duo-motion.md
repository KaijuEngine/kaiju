# Independent Surface Duo 2 motion replay

**R5-id passed pixel repeatability and missed all three short cost targets.** Its 720p tour added 3.455 ms mean and 11.158 ms paired P95. Stationary GI added 2.069 ms. The separate R7 pressure test reached 28.57 MB of estimated tracked storage. These builds have different executable and data hashes. The R7 peak does not qualify R5-id memory. See the [R4 sustained trial](duo-r4-endurance.md) for the earlier build's 30-minute result.

## Identity and provenance

The [evidence ZIP](resume-duo-motion.zip) has SHA-256 `6be7244f2e7078a1e57d23873b56c8bf6e6e7bde143cb92b43de88f59f71ba76`. All 119 unique entries passed CRC. I matched 83 files byte for byte to the local captures. All 36 filtered logs retained their original markers and timing rows in order. Each omitted three startup lines including a machine path. I replayed the moving checks, GPU pass summary and memory ledger directly from the ZIP. The APKs are separate. I hashed each local APK and its embedded game.dat and compared them to the manifests and corresponding local data files.

| Artifact | SHA-256 |
|---|---|
| R5-id session APK | `15c25ddf34e4d207dcb6036f79e3d1bbc6d16bf00cc042353ade3b0464afee7a` |
| R5 game.dat | `90508a78903634a0725bcd64d55d8686d05b66889793c26a7ec0131e4a57436e` |
| R7 peak APK | `9b455683d4f4bdfff427967def1d08165ef5fd46bf4455ce068f85bc5995dfc0` |
| R7 game.dat | `deafc2de0ace6d0bb6ff2a633420372f9b52b0c9369f157c846ba9e1d9e6f177` |

Motion, idle and short timing all identify the same R5-id research package and build. The phone reports Android 12, Adreno 660, temporal16, six subdivisions and a 1280 × 720 window and raster. The earlier R5 motion attempt in the ZIP has a different APK, the same game data and one empty launch. The collector timed out before receiving a usable stream. The [session change](../../../../tools/gi-production/gameplay/session_android.go) delays the moving pixel header to tick 8, leaving simulation and readback times unchanged. The empty record cannot establish why the original launch failed.

## Moving and stationary pixels

I independently checked four fresh launches in off, shared, shared, off order. All 1,452 samples covered ticks 10–372 with unique launch tokens, valid build and view markers and matching per-launch SHA-256 end records. Each launch had 360 distinct view matrices by digest, one projection and 360 distinct renderer RGB digests. Camera and lamp positions matched the authored sinusoidal paths within 0.000002 world units. Ticks 370–372 repeated 10–12 exactly. At tick 361 both modes matched their corresponding idle renderer hash.

| Digest of the 363 ordered binary RGB hashes | SHA-256 |
|---|---|
| Off | `61e7804545a85d2e478e9016689ef111a26e0aa043cd2df1a91776c12dfe0173` |
| Shared | `da87fc3d86b4e172c207aad0e2b6e1c625737a089615e94d3cf0dbfb81f75f05` |

Every position repeated across launches within each mode. All 36 blackout samples at 325–360 matched off byte for byte by digest and sum. All 327 lit samples increased the RGB sum. Gains ranged from 37,307,561 codes at tick 240 to 118,311,441 at tick 41. Relight at tick 361 added 107,910,350. Shared reported 276 faces, 6,228 sites, 10,048 donors, 16 orders, no skips and no fallback. The update count held at 325 during blackout and advanced to 326 at relight. Hashes and sums establish repeatability and an aggregate response. They cannot locate a leak or establish radiance accuracy.

All 48 idle renderer and 12 display samples matched [R4](resume-r4-verification.md). Each launch repeated across its 12 renderer and three display checks. The second off launch reproduced the first. Shared and frozen lookup were identical. The reported shared display difference from off was 895,806 pixels, including 895,699 above one code with a maximum of 115. These are saved summaries and hashes. The original display pixels were unavailable for an independent difference map.

## R5-id short timing

I checked the order, launch and completion tokens, counters, pass totals and 4,320 measured rows of 36 blocks. Each had contiguous host ticks 34–153 and GPU sequences 33–152, matching elapsed totals, 120 selection-free frames, zero drops and zero explicit pacing time. The [benchmark](../../../../tools/gi-production/gameplay/bench.go) ends capture before formatting the saved GI status. Shared tour median host intervals at 60, 61 and 62 were 28.754, 28.860 and 28.879 ms. The isolated desktop reporting spike did not recur in these medians.

I paired each mode with off at the same tick and mirrored occurrence in each of three trials. The resulting 720 intervals per arm reproduce the saved summaries. GPU and host columns are independent observations of overlapping work.

| Route and mode | Host mean ms | Paired mean ms | Paired P95 ms | GPU increment ms | Opaque increment ms |
|---|---:|---:|---:|---:|---:|
| Tour off | 25.568 | — | — | — | — |
| Tour lookup | 27.813 | 2.245 | 8.180 | 2.238 | 2.231 |
| Tour shared | 29.023 | 3.455 | 11.158 | 3.451 | 3.015 |
| Idle off | 26.007 | — | — | — | — |
| Idle lookup | 28.068 | 2.061 | 5.547 | 2.052 | 2.223 |
| Idle shared | 28.076 | 2.069 | 10.643 | 2.072 | 2.214 |

Shared tour ran at 34.46 host updates/s, with 132 intervals above 33⅓ ms. Its three paired means were −2.046, +4.652 and +7.759 ms. Shared idle means were −0.924, +9.707 and −2.575 ms. All 240 idle increments above 5 ms occurred in the middle trial. Frozen lookup still added 2.223 ms of idle opaque GPU time on average. These variable short blocks lack clock and temperature data and stop before blackout. They do not establish sustained or displayed frame rates.

## R7 tracked memory

I checked each route's log hash and launch token, all 122 sequenced events, peak arithmetic, retirements and teardown. The peak APK and ordinary R7 APK share identical data. The peak build reports allocation events separately from ordinary timing. I counted each 74,752-byte slot and each 772,992-byte geometry allocation through free. All three launches ended at zero tracked bytes after the completion marker.

| Route | Renderer prepares | Allocations / frees | Geometry reuses | Peak GPU bytes | Peak estimate bytes |
|---|---:|---:|---:|---:|---:|
| Tour | 168 | 6 / 6 | 0 | 1,146,752 | 11,317,016 |
| Door | 168 | 26 / 26 | 4 | 1,520,512 | 20,093,278 |
| Pressure | 149 | 21 / 21 | 5 | 1,819,520 | 28,565,514 |

Door restored prior solutions at prepares 81, 121 and 161. Pressure rebuilt on 41–45, restored on 42, released on 101 and rebuilt on 102 after the disabled frames bypassed preparation. Prepare 43 was the highest estimate, with 16,388,898 starting CPU bytes, 3,048 incoming bytes, 10,802,560 gross allocated bytes and 1,371,008 interval GPU bytes. Peak retiring storage was 1,146,752 bytes. This estimate clears 32 decimal MB by 3,434,486 bytes. Untracked driver, allocator and process costs remain outside the [ledger](peak.md).

## Offline replay

From the checkout root, use a fresh extraction directory.

```powershell
Expand-Archive -LiteralPath docs/research/gi/p1/resume-duo-motion.zip -DestinationPath .cache/gi-duo-motion-replay
python -B tools/gi-production/android/tour_pixels.py --replay .cache/gi-duo-motion-replay/gi-r5-id-motion.json
python -B tools/gi-production/android/peak.py --replay .cache/gi-duo-motion-replay/gi-r7-peak
python -B tools/gi-production/android/passes.py .cache/gi-duo-motion-replay/gi-r5-id-short
```
