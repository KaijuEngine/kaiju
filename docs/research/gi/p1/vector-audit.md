# Vector tap loads on Surface Duo 2

**Retire this layout.** The moving short trial passed its mean and P95 screens, while the stationary increment exceeded the 0.3 ms limit by more than six times. After scaling each block to the same combine cost, all four opaque increments were slightly higher than R8. The differences are small relative to trial variation. There is no demonstrated saving to justify the additional storage.

## Evidence and scope

I checked the [vector archive](resume-vector.zip) against the local inputs and the [R8 control](resume-triangle-duo.zip). I did not implement the vector cook or collect its timings. I previously contributed to the original triangle control and uniform material path. This review uses saved records. It cannot independently confirm foreground state or live GPU frequency.

| Vector artifact | SHA-256 |
|---|---|
| Archive, 114 unique entries | `1cb2764218f51a2fabfd197ff816f18dfa2f725ef1a2e727f5472f74c210ac3c` |
| Diagnostic and timing APK | `1bce91137b9ccafad300450a75b1a83c9d85c09da4e4034b23756ab16ce51e4f` |
| Embedded and Windows game.dat | `1da4ef5347004a6561e4e5afe95a8e93ec1d32f10f2b09e26040203ebaf7500b` |
| Windows game.exe | `b8e3e7d82d9beb734e05b584449e105eedb37b7fd0ee9d25c245b2f9e1324a92` |
| Windows blocks.zip | `28fc7c4f685fb9d9c9415436821c48b770aded82611904c4d8ce82058bc51726` |

Both archives passed CRC. All 78 vector files outside the launch logs matched byte for byte. The 36 logs matched after newline conversion. R8 matched in 82 files and 36 logs after removing the three startup lines omitted by that archive. I compared each local APK and its embedded game.dat against the manifests and motion ledgers. All 80 phone launch tokens across the two builds were unique.

I reran the [SPIR-V inspection](../../../../tools/gi-production/vector_cook.py) on the five saved Gallery materials in each local project and matched the archived counts. Both ordinary and uniform fragments have 12 enabled paths. Each fell from nine scalar tap loads to three vector loads, from 24–26 integer operations to 16–18, and from 91–106 instructions to 71–86. Conditional counts stayed at 3–4. The 16-byte disabled range requires no tap reads. The complete uniform fragment grew from 3,579 to 3,605 instructions including fallback code. These are intermediate shader instructions. Actual device fetches and cache traffic remain unknown.

## Matched output

All 1,542 local Windows PNGs matched R8 byte for byte across off, shared and shared-indirect. Each mode had 363 tour and 151 door captures. The ZIP contains the replay summary and omits those full image sets.

On the phone, each build had four fresh off/shared/shared/off processes with 363 consecutive submitted frames each. I verified launch and end records and compared all 1,452 matching rows. Every RGB digest, sum, eye, lamp, view and projection matched R8. All GI counters matched except uploaded and retained GPU bytes. All 36 blackout poses matched off. The smallest lit increase was 37,307,542 RGB codes at tick 240. These hashes preserve the R8 images, including their known [contact errors](star-audit.md). They cannot establish visual quality or phone door behavior.

## Short timing and calibration

Both builds used the Adreno 660 on Android 12, the same 1280 × 720 window and raster, 6,228 sites and 16 orders. I replayed all 72 phone blocks, checked the logged CSV lines and pass totals, and paired each arm with off by trial, mirrored occurrence and tick. Every block has ticks 34–153, sequences 33–152, 120 selection-free frames, no drops or explicit pacing and 120 calls each to opaque, combine and blit. P95 uses the 684th sorted difference out of 720 per arm. The vector results below are measured milliseconds.

| Route and arm | Host mean | Host change | Paired P95 | GPU change | Opaque change | Combine mean |
|---|---:|---:|---:|---:|---:|---:|
| Tour off | 22.343 | — | — | — | — | 7.978 |
| Tour frozen | 23.897 | 1.554 | 2.404 | 1.553 | 1.553 | 7.978 |
| Tour shared | 23.905 | 1.562 | 2.246 | 1.564 | 1.545 | 7.996 |
| Idle off | 21.724 | — | — | — | — | 8.210 |
| Idle frozen | 23.630 | 1.906 | 4.778 | 1.911 | 1.781 | 8.339 |
| Idle shared | 23.664 | 1.941 | 6.894 | 1.940 | 1.802 | 8.347 |

The shared tour mean fell 4.112 ms from [R8](triangle-duo.md), but off fell 7.299 ms. R8 tour combine averaged 10.389 ms off and 9.234 ms shared. The vector tour combine times clustered around 8 ms. Even the fastest R8 shared tour combine block, 8.190 ms, was slower than the slowest vector shared block, 8.014 ms.

As a sensitivity test I calculated `8 ms × opaque NS / combine NS` for each 120-frame block, then subtracted the identically scaled off block. The 8 ms value is a common unit near this run's stable combine time. Any positive common scale yields the same ranking. The first two columns average six block differences. The last two show the individual mirrored trial means.

| Route and arm | R8 ms | Vector ms | R8 trials | Vector trials |
|---|---:|---:|---|---|
| Tour frozen | 1.544 | 1.557 | 1.700, 1.560, 1.373 | 1.533, 1.595, 1.543 |
| Tour shared | 1.464 | 1.512 | 1.658, 1.420, 1.313 | 1.475, 1.537, 1.525 |
| Idle frozen | 1.489 | 1.502 | 1.413, 1.559, 1.494 | 1.499, 1.594, 1.412 |
| Idle shared | 1.418 | 1.510 | 1.380, 1.503, 1.371 | 1.502, 1.646, 1.382 |

Pooling the six blocks before division preserves the same result. Shared tour rises from 1.454 to 1.512 ms and idle from 1.414 to 1.513 ms. The calibration assumes common scaling across passes. Even scaled off opaque moved from 14.737 to 14.323 ms on tour. With no frequency trace and only three mirrored trials, the data cannot resolve a small regression. The separate [R8 sustained miss](triangle-endurance.md) remains open. No vector endurance was measured.

## Windows and storage

On the RTX 4080 SUPER I checked all 48 vector CSVs and their original-triangle counterparts. The 36 vector off, frozen and shared launch logs confirmed selection-free rendering. The vector shared host increments were 0.674 ms mean and 0.820 ms paired P95 on tour, 0.011 and 0.084 ms idle. Shared tour opaque rose 12.40 µs over off against R8's 12.32 µs. Idle opaque rose 11.54 µs against 11.50 µs. The original executable's tour GPU mean was 0.241 ms in both collections. The Windows blocks do not resolve combine independently.

The 280-word header already aligns to 16 bytes. One extra word for each of 6,228 sites adds 24,912 bytes per updated slot, matching the observed upload change from 74,736 to 99,648 bytes. Full door uploads on Windows changed from 75,856 to 100,768 bytes. Phone steady GPU storage increased from 472,016 to 596,576 bytes, a five-slot increase of 124,560 bytes. Windows increased by 74,736 bytes across three slots. Phone reported CPU storage stayed at 7,967,990 bytes.

**The 128 KiB retained limit is unproven through replacement.** The [slot guard](../../../../tools/gi-production/testdata/vector_upload.go.txt) counts slots in the current field. The R8 phone peak ledger in `gi-bary8-peak2/door.log` shows five previous slots still retiring at prepares 41–45 while one through five new slots are live. At the same lifetimes, the extra vector payload alone would reach 149,472 bytes at 41 and 249,120 at 45. This projection excludes allocation rounding. There is no vector phone peak ledger to settle that risk.
