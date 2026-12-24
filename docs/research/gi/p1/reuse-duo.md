# Surface Duo 2 · stationary opaque reuse

**The corrected diagnostic skipped opaque rendering on every measured idle submission, including GI off.** All moving submissions redrew. The short idle shared mean was −0.312 ms relative to off. One of three mirrored trials reached +0.832 ms, and frozen lookup averaged +0.461 ms. The pooled shared number clears the numerical [0.3 ms screen](../ACCEPTANCE.md), but stationary cost remains unresolved. The moving comparison missed p95 at +6.657 ms.

## Collection and controls

The [evidence archive](resume-reuse-duo.zip) has SHA-256 `b03e3b65133d98377d9c2649ed1b8aa68a318d33fd4e1a05f752f1ff945832d7`. All 121 unique entries passed CRC. I matched 83 byte for byte and 38 after normalizing line endings. Extract it to a fresh directory and point `$evidence` at that directory. These offline commands replay the corrected motion check and one retained block. I checked all 36 corrected timing blocks with the reuse reader and separately reconstructed the metrics.

```powershell
python -B tools/gi-production/retention_phone.py pixels --replay "$evidence/gi-reuse2-motion.json"
$block = "$evidence/gi-reuse2-short/idle-0-2-shared"
python -B tools/gi-production/retention.py --reuse --check "$block.log" --csv "$block.csv" --route idle --mode shared
```

I checked the three APKs on disk, the embedded data, Android version markers, all 19 files in the corrected source manifest and the original [triangle R8 evidence](triangle-duo.md). All APKs passed ZIP CRC and contained the same game.dat. The corrected APK identifies `session-temporal16-c110318ebcc14f3c9a933bf8e60cf21f`. The Surface Duo 2 reported Android 12 and Adreno 660. Both comparisons used 1280 × 720 window and raster, six subdivisions and temporal16. The short arms were off, lookup frozen after the first lit solve, and shared with adaptive temporal propagation.

| Artifact | SHA-256 |
|---|---|
| Original R8 APK | `8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192` |
| First reuse APK | `bf23108c5cc663c1ffc0d45274a5306e4762a0bb13e66b585651af1b79967e89` |
| Corrected reuse APK | `d397b505bb3b2fb402533cd8c639b567e3cc093f46d2a83931998e5aa1f1871b` |
| Shared game.dat | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |

The first build's initial tour-off attempt reported `reject_present` on all 120 sequences. A second attempt lost the foreground or process with no records. A third retained 118 proof rows, missing sequences 138 and 139. I excluded all three. The corrected trial separately rejected two empty starts during the first tour block, lookup and shared, before completing fresh launches. No rows from interrupted attempts were joined.

## What proves reuse

The private SDK now accepts a Vulkan SUBOPTIMAL presentation only when both drawable dimensions are positive and match the swapchain extent. The usual swapchain handler checks the dimensions again and recreates on a change. The diagnostic records that condition on the GPU timing slot. Every corrected sample had this marker. Delays introduced to protect the Android log occur while reporting completed blocks, after measurement.

I checked each CSV against the launch log, timing header and elapsed sum, extent, session token, build ID, route and mode, GI counters, selection counters, pass totals and completion. For each build, 36 distinct accepted launches yielded 4,320 consecutive rows. Each block covers host ticks 34–153 and GPU sequences 33–152. Pairing uses the same trial, occurrence within the mirrored block and tick. The corrected logs also give every sequence's decision, reuse flag, key size, presentation result, dropped count, selection-free count and ordered GPU queries. All per-pass sums and counts agreed. No samples were dropped.

* All 2,160 idle submissions reported `same_extent_hit`, one reuse and successful presentation. Each recorded `retained-inputs`, combine and blit. Opaque time was zero with no opaque query. The first query averaged 186–196 ns across the three arms. This measures retained input transitions, excluding CPU key comparison. All active idle launches reported one GI update by tick 60.
* All 2,160 tour submissions reported `same_extent_globals`, zero reuse and successful presentation. Each recorded opaque, combine and blit in order. The active shared run had 60 GI updates at tick 60, compared with one in lookup and zero off. The original R8 had opaque work in every arm on both routes.

These records distinguish actual omission from a prediction based on stationary camera input. The [private implementation](../../../../tools/gi-production/retention.py) checks both 44,440-byte keys, resource and write generations, attachment stores, layouts, all three sampled textures, and the identities and order of submitted commands. The two keys total 88,880 bytes before allocator and bookkeeping overhead. The [desktop safety limits](retention-audit.md) still apply. A late invalidation after omission can panic, and untracked resource changes can evade the key. This trial did not inject a resize, failed presentation or device loss, and the successful presentation flags cannot establish scanout.

## Timing and common costs

I independently reproduced the complete original and corrected summaries from 8,640 raw rows. Each route used three mirrored blocks of six launches. The middle block reversed the arm order. Each increment below uses 720 pairs with off. P95 is the 684th sorted signed difference. All figures are milliseconds.

| Corrected route and arm | Host mean | GPU mean | Opaque | Combine | Host change | Paired p95 | GPU change |
|---|---:|---:|---:|---:|---:|---:|---:|
| Idle off | 10.971 | 10.963 | 0 | 10.866 | — | — | — |
| Idle lookup | 11.432 | 11.426 | 0 | 11.322 | +0.461 | +2.511 | +0.462 |
| Idle shared | 10.659 | 10.655 | 0 | 10.556 | −0.312 | +2.706 | −0.308 |
| Tour off | 23.738 | 23.744 | 15.256 | 8.401 | — | — | — |
| Tour lookup | 26.327 | 26.325 | 17.569 | 8.667 | +2.589 | +5.076 | +2.581 |
| Tour shared | 25.706 | 25.699 | 17.122 | 8.489 | +1.969 | +6.657 | +1.955 |

Original R8 idle host means were 26.981, 29.291 and 26.416 ms for off, lookup and shared. The corrected observations were lower by 16.009, 17.859 and 15.757 ms. Original opaque means were 16.815, 18.971 and 17.090 ms. The builds ran in separate sessions. Even tour off moved from 29.642 to 23.738 ms without skipping a single draw. The cross-session differences cannot isolate savings from the optimization.

The corrected idle combine pass consumed about 99.1% of GPU duration in all arms. Its shared difference was −0.310 ms, lookup +0.456 ms. Idle shared host differences by trial were −0.504, +0.832 and −1.264 ms. The recording component averaged +0.376 ms while present averaged −0.975 ms. These overlapped costs and the observed variability preclude treating a negative total as free GI. Off itself ranged from 9.499 to 12.667 ms across launches. Comparing the second off launch against the first within each block gave +3.632 ms at p95.

Tour shared host differences were +1.544, +0.910 and +3.451 ms per trial. Opaque accounted for +1.866 ms of the +1.955 ms GPU mean change. The corrected tour timings cover part of a lap and cannot replace [R8 endurance](triangle-endurance.md). There is no corrected sustained run or peak memory measurement here.

## Image controls

The coordinator reported that an initial idle capture lacked the shared session header. The archive contains the complete four-launch repeat. The missing header cannot be reconstructed from it.

The corrected idle result matched all four original R8 mode records exactly. Each of off, shared, lookup and repeated off had 12 renderer hashes at ticks 60–69, 90 and 120, plus three hashes of the cropped 1280 × 720 application window. All 44 within-launch delta reports showed zero change. Shared and lookup agreed, as did the two off launches. The display report counted 895,792 changed pixels against off, 895,698 above one code and a maximum difference of 98. The archived hashes establish repeatability separately for renderer and display. The original pixel arrays would be required to recompute those display counts.

The tour launched off, shared, shared and off with unique tokens. I checked the four terminal digests and compared all 1,452 observations, covering ticks 10–372 in each launch. Each RGB digest, RGB sum, camera view and projection hash, eye and lamp tuple matched original R8 and the first reuse build. Each arm had 360 distinct RGB frames. Ticks 370–372 matched 10–12. Off and shared matched throughout the 36 blackout ticks. Shared had a larger summed RGB at every one of the 327 lit ticks, with a minimum increase of 37,307,542 at tick 240.

| Renderer RGB stream | SHA-256 of concatenated digest bytes |
|---|---|
| Off | `61e7804545a85d2e478e9016689ef111a26e0aa043cd2df1a91776c12dfe0173` |
| Shared | `e90a62ed30992275c2aa733958c0f37cfa2683d43d61fcaf7a4aa39071856d84` |

The timed launches provide the reuse evidence. The separate pixel launches provide image equivalence. They cannot identify a reuse decision for each readback. The tour and idle routes exercise the lamp, camera and stationary view. The desktop door, cuts and resource invalidation checks have no equivalent phone trial here.
