# Independent donor grouping audit

**The corrected byte table passes the desktop regression and short timing checks.** The original 16-bit table consumed all 131,072 scratch bytes before the extra pointer and flag in the builder. The correction preserves all 1,542 grouped images exactly and reduced measured update cost in all eight CPU pairs. Open-scene construction remained expensive.

I checked all 31 entries in the [grouped evidence archive](resume-grouped.zip), SHA-256 `ab0c7920e1cf92e286335b8878e376f81135acc8bf07b7a5a01d1e616611bb82`. All CRCs passed. The source copies, logs, nested timing archives and image summaries match disk. Both field manifests match their raw files. The comparison below used those local field dumps and PNGs. The package retains digests and summaries for these large inputs.

## Mechanism and controls

I checked the [private generator](../../../../tools/gi-production/group_rows.py), [row construction](../../../../tools/gi-production/testdata/group_rows.go.txt) and two generated game SDKs. Their modified donor and field files match the corresponding CPU overlays. Only the slot width and its guard changed between the two versions. The regular game data and shaders stay fixed.

The worker hands a completed window to the serial consumer before reuse. Every hit still goes through the original representative selection and occlusion check. Within a row, a one-based position maps each exact 16-bit donor ID to its first appearance. Later occurrences add their RGB weights there. The write position cannot exceed the current read position. Clearing only the recorded IDs at row end isolates subsequent rows. One table serves the whole builder. It adds no per-worker table. The original ray count still sets the denominator. The normalization formula and contraction test still run on the completed rows.

On Windows amd64 the two new fields increase the builder from 56 to 72 bytes. The initial table plus metadata occupied 131,088 bytes. The correction uses 65,536 + 16 = 65,552 bytes per builder before allocator rounding. This is a source accounting of extra scratch. The allocation totals in the benchmarks cannot establish peak process memory. Guided rows use at most one entry per direction, 168 here. The [width test](../../../../tools/gi-production/testdata/group_rows_test.go.txt) exercises a full 255-entry row followed by repeated ID zero, then the uncombined path at 256. Unguided rows use the original path. The first unrestricted attempt failed the unguided compact visibility test. A subsequent run stopped at the digest reader despite matching printed values. Neither run contributes timing evidence.

## Census and numerical replay

| Field | Sealed | Open |
|---|---:|---:|
| Rows / empty rows | 6,228 / 1,781 | 6,228 / 1,472 |
| Donors | 10,048 | 10,616 |
| Links before → after | 465,521 → 329,488 | 495,292 → 380,962 |
| Reduction | 29.22% | 23.08% |
| Longest row before → after | 167 → 161 | 168 → 166 |
| Field bytes before → after | 7,829,914 → 5,925,452 | 8,269,060 → 6,668,440 |
| Retained field reduction | 24.32% | 19.36% |

Each reduction equals the counted repeated IDs multiplied by 14 bytes. Both poses clear the 20% **link** screen. The smaller percentage for the whole open field includes other allocations. The alternative RGB dictionary needed 374,854 and 417,343 unique coefficients, exceeding 16-bit addressing.

I compared the canonical SHA-256 records from the [order check](../../../../tools/gi-production/verify/truth/order_test.go). Both grouped builds and their controls agree on the ordered donor records, propagation taps and contraction decision.

| State | Canonical digest |
|---|---|
| Sealed | `d8c1a90f6226f6b43536cde7d5d33a3928564292f06df7234217956ed96dd135` |
| Open | `06cb32ac095b979e4f84bc9b429df6aa0295b8e9c2ace9362527c92c9322102d` |

The log stores the resulting digests. It omits the serialized donor streams, so I could audit the digest inputs and compare the logged results only. The digest excludes row weights and normalization factors. Adding weights before multiplication changes FP32 rounding and can change the rounded row sum.

I independently parsed the four files in each of `gi-group3` and `gi-group4` as 363 records, each containing a little-endian unsigned feedback age and 6,228 RGB float triples. Every corresponding file across the scratch correction matched byte for byte. Relative to the uncombined controls, the largest absolute channel error was 0.000001073 in each state, below 0.0001. The summed absolute error divided by summed reference values was 8.03 × 10⁻⁸ sealed and 7.64 × 10⁻⁸ open. Every value was finite and nonnegative. All ages and zero-support masks matched, including the additional rebases in the open field. Records 325–360 were entirely dark and 361–363 reproduced 1–3 exactly.

## CPU timing

I parsed the raw benchmark records in base/group, group/base, group/base, base/group order. These are arithmetic means of four independent launch means per arm on the Ryzen 9 7900X with four Go execution contexts. The update benchmark repeatedly moves one light along a 28-step path. Cold construction excludes the scene and adaptive-level preparation.

| Variant and pose | Advance control → grouped, ms | Cold control → grouped, ms |
|---|---:|---:|
| Original table, sealed | 0.685023 → 0.614924 | 96.73 → 96.00 |
| Original table, open | 0.686994 → 0.640338 | 99.85 → 98.81 |
| Byte table, sealed | 0.686375 → 0.639586 | 97.60 → 97.55 |
| Byte table, open | 0.689595 → 0.646575 | 99.93 → 100.98 |

The corrected update means fell by 6.82% and 6.24%. Cold open cost increased by 1.05 ms, with three of four pairs slower. Only 14 open constructions per arm contributed to those corrected means. These measurements establish no cold-start improvement.

## Windows images

I checked all 1,542 original grouped PNGs against the [triangle R8 captures](replay-r8.md). I used byte equality for exact matches and OpenCV per-channel differences at full resolution for the others. I also converted every grouped frame to opaque RGBA and hashed each chronological stream independently. All six digests matched the saved replay.

| Route and arm | Frames changed / total | Pixels changed | R / G / B channel counts | Most changed pixels in a frame |
|---|---:|---:|---:|---:|
| Door off | 0 / 151 | 0 | 0 / 0 / 0 | 0 |
| Door shared | 80 / 151 | 480 | 240 / 80 / 160 | 6 |
| Door isolated | 80 / 151 | 720 | 320 / 320 / 80 | 9 |
| Tour off | 0 / 363 | 0 | 0 / 0 / 0 | 0 |
| Tour shared | 308 / 363 | 913 | 371 / 299 / 243 | 11 |
| Tour isolated | 327 / 363 | 2,524 | 874 / 847 / 803 | 17 |

All 514 off files matched exactly. Each of the 4,637 changed pixels differed by **one code in one channel**. The 71 sealed and 36 blackout frames had black isolated RGB and the combined image equaled off. The open door repeated precisely and the three loop-wrap frames matched the first three. No adjacent moving image repeated outside the expected isolated blackout. The fixed metal masks covered 88,320 door and 51,746 tour samples, all black in isolation with no combined change from off. All 2,108,571 sampled matte pixels showed a positive red response.

The full capture markers matched triangle R8 except for CPU byte counts. Shared CPU storage fell from 7,967,990 to 6,063,528 bytes on the tour, and from 16,281,330 to 12,776,248 bytes with both door states resident. Those differences agree exactly with the field census. The GPU storage and upload figures stayed fixed.

I then compared all 1,542 files in `gi-group4-game-proof` to `gi-group-game-proof`. Every PNG matched byte for byte. Their combined SHA-256 is `6086bfca05e73cbab32fcc1b62fe2cc90669475203d3efa660113dfd8cf1230a`. Hash the concatenation of binary PNG SHA-256 digests in door then tour order, with off, shared and shared-indirect at each increasing tick. Both full replay summaries agree. The four finishes and all 23 game Go files match triangle R8. Of 735 renderer Go files only `incident/donor.go` and `incident/field.go` changed.

## Desktop blocks

I checked the files under the following three run names in `.cache`. Each ZIP contained 85 distinct entries with valid CRCs. The manifests matched the executable and data hashes. Each preserved the original/off 514-image parity digest. All 144 CSV files matched disk. Each of the 108 instrumented launches recorded the expected tick-60 state and 120 selection-free scenes in 120 frames. The original executable has no such markers.

| Run | SHA-256 of blocks.zip |
|---|---|
| `gi-group-blocks` | `8e20c68af9a9cc90caddbde797315b32154e7ed1911d59ca867b242a5b7f6b23` |
| `gi-group4-blocks` | `5cd59ea367dd26d98ba7b33e36b45e3976c220f28959a6b724e9657c2ea91854` |
| `gi-group4-clean` | `8c7c8653bc0e5d45b237c3588b6e85280fbaccbecf234b9675a4797892551f05` |

I read all 17,280 rows independently. Host ticks 34–153 and GPU sequences 33–152 were contiguous, elapsed time equaled summed host intervals and there were no drops or pacing delays. All used the RTX 4080 SUPER at 1280 × 720 with a 1 ns GPU period and 64 timestamp bits. I paired corresponding ticks by trial and first or second occurrence in each mirrored order. For all five contrasts, means, percentiles, trial means and interval endpoints agreed with the saved results to within 0.000001 ms. There are 720 pairs per route per contrast. Three trial means support only a limited estimate of variability.

**Use the clean repeat.** During the first corrected run I compared images and hashed local files for about three seconds while collection was still running. The work may overlap idle trial 2 and tour trial 0. The table preserves that entire run separately. Excluding those two trials only as a sensitivity check gives idle and tour host means of 0.010699 and 0.629304 ms. The repeat measured the same binaries without that overlap.

| Shared minus off, ms | Host mean / P95 | GPU mean / P95 | Opaque mean |
|---|---:|---:|---:|
| Original table, idle | 0.009651 / 0.1082 | 0.010407 / 0.013056 | 0.011004 |
| Original table, tour | 0.639359 / 0.8162 | 0.012030 / 0.013824 | 0.012282 |
| First corrected, idle | 0.015370 / 0.1474 | 0.011669 / 0.013664 | 0.011680 |
| First corrected, tour | 0.629857 / 0.7886 | 0.011979 / 0.013856 | 0.012271 |
| Clean corrected, idle | 0.007937 / 0.1379 | 0.012000 / 0.014304 | 0.011990 |
| Clean corrected, tour | 0.627575 / 0.7876 | 0.012114 / 0.013920 | 0.012233 |

The clean idle host means by trial were +0.01275, +0.01658 and −0.00552 ms. Keep the negative value as noise. Tour means were +0.62404, +0.64327 and +0.61542 ms. The clean lookup minus off means were 0.006900 ms idle and 0.013618 ms moving. The earlier triangle R8 live tour mean was 0.705036 ms with a large off outlier. As a sensitivity check, uniformly excluding status ticks 60–62 gives 0.729604 ms for triangle R8 and 0.627647 ms for clean grouping. These are separate collections. The controlled CPU pairs provide the stronger evidence that grouping reduces update work. Short Windows blocks omit blackout, door movement, the Surface Duo 2 and sustained qualification.
