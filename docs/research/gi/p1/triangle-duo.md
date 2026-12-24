# Surface Duo 2 · Triangle R8 replay

**The moving P95 missed the 5 ms target at 9.356 ms.** The shared tour and idle means passed the numerical short screens, but the off baseline moved substantially between trials. Frozen lookup added 2.311 ms at idle. This evidence leaves stationary cost unresolved. The separate pressure run reached 27.88 MB of tracked storage. A [subsequent sustained replay](triangle-endurance.md) supersedes this short comparison for moving host cost.

## Identity and archive checks

I checked the [triangle archive](resume-triangle-duo.zip) against its local records and the [earlier archive](resume-duo-motion.zip). R5-id supplies the earlier image and timing comparison. R7 supplies the earlier peak measurements. The phone was a Surface Duo 2 on Android 12 with Adreno 660. All sessions used temporal16, six subdivisions, 16 orders and a 1280 × 720 window and raster.

| Artifact | SHA-256 |
|---|---|
| Triangle ZIP | `0cf6ab55a2b2ae836952c639b0db6b9b1d65cdf09b27fbc5f06cfe7fbd5974c9` |
| Earlier ZIP | `6be7244f2e7078a1e57d23873b56c8bf6e6e7bde143cb92b43de88f59f71ba76` |
| Triangle pixel and timing APK | `8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192` |
| Triangle peak APK | `2843ce55e5df878805c7672807fc5b06555bc894804cc78eb30dfc902731d444` |
| Triangle game.dat | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |

All 118 unique triangle entries passed CRC. I matched 82 files byte for byte and 36 logs in order after omitting three startup lines each. The motion, pass and peak readers replayed directly from those entries. I checked the local APK and embedded data hashes against both manifests. Peak and timing used different executables with identical game data. The local APKs and the interrupted peak attempt are outside the ZIP.

## Renderer checks

I independently checked the four tour launch identities, end hashes, frame order, pose equations, light and update counters and 1,452 samples. Each launch covered 10–372. The camera, lamp and projection matched R5-id at every tick. Both modes repeated exactly across fresh launches and on returning to ticks 10–12 at 370–372. The 360 distinct view hashes and RGB hashes per launch rule out a stationary replay. At tick 361, the first relit frame, both renderer hashes matched their corresponding idle samples.

All 363 off frames matched R5-id. Shared and off matched at all 36 blackout ticks. Every lit shared sample increased the RGB sum over off, by at least 37,307,542 codes at tick 240. **All 327 lit shared hashes differed from R5-id.** The new minus earlier RGB sums ranged from −1,905 to +8,776. Sums can hide offsetting changes, and hashes cannot establish spatial error, exact seam coverage or light leakage. The logged GI counters agreed except for CPU and GPU storage. Shared reported 7,967,990 CPU and 472,016 GPU bytes, a change of +148,672 and −674,736 bytes respectively.

All 48 idle renderer and 12 display records repeated within their launches. The two off launches matched each other and R5-id. Shared matched frozen lookup. The shared display summary reports 895,792 pixels changed from off, 895,698 by more than one code and a maximum channel change of 98. The saved idle record contains hashes and summary counts. It cannot reconstruct the image.

## Short timing

I recomputed all 4,320 frame rows from 36 mirrored blocks. Every block had matching session and build markers, 120 measured ticks (34–153), GPU sequences 33–152, correct host sums and consistent pass counts and durations. All 120 frames per block were selection-free, without drops or explicit pacing. The tick-60 shared snapshot reported 60 tour updates or one idle update. No skip or fallback appeared. I paired each arm to off by tick, trial and mirrored occurrence and used nearest-rank P95.

| Route and mode | Host mean ms | Paired mean ms | Paired P95 ms | GPU increment ms | Opaque increment ms |
|---|---:|---:|---:|---:|---:|
| Tour off | 29.642 | — | — | — | — |
| Tour lookup | 29.761 | 0.118 | 7.643 | 0.115 | 0.734 |
| Tour shared | 28.017 | −1.625 | 9.356 | −1.617 | −0.452 |
| Idle off | 26.981 | — | — | — | — |
| Idle lookup | 29.291 | 2.311 | 8.504 | 2.308 | 2.156 |
| Idle shared | 26.416 | −0.564 | 5.457 | −0.543 | 0.274 |

Shared tour averaged 35.69 host updates/s. Of 720 shared intervals, 49 exceeded 33⅓ ms. The three off block pairs averaged 24.821, 30.405 and 33.701 ms. Shared minus off averaged +5.061, −3.179 and −6.757 ms. All 115 paired tour increments exceeding 5 ms came from the first trial. The shared idle trial increments were −3.507, +3.419 and −1.606 ms. The measured tour ends before blackout.

Compared with [R5-id](duo-motion.md), the triangle tour off host mean rose 4.074 ms and the shared mean fell 1.006 ms. Absolute shared opaque GPU time fell from 19.531 to 18.707 ms, while off opaque rose 2.643 ms. Within the triangle run, shared opaque increments were +3.990, −1.479 and −3.866 ms by trial. Shared also spent 1.155 ms less than off in combine on average. The measurements lack clock and thermal telemetry. This variation prevents attributing the negative mean to the receiver or establishing a repeatable speedup.

## Peak and interruption

The first local attempt completed tour and drained all six allocations. Its estimate was 10,640,360 bytes. The collector then lost foreground, leaving an empty door log and no pressure run. I used only the second complete three-route collection in the table. Its 122 events had ordered sequence numbers, matching route hashes, expected rebuilds and balanced teardown. I reconciled the 92,736-byte geometry and 75,904-byte slot allocations through final free.

| Route | Allocations / frees | Reuses | Peak GPU bytes | Estimate bytes | Earlier R7 estimate bytes |
|---|---:|---:|---:|---:|---:|
| Tour | 6 / 6 | 0 | 472,256 | 10,648,416 | 11,317,016 |
| Door | 26 / 26 | 4 | 851,776 | 19,421,006 | 20,093,278 |
| Pressure | 21 / 21 | 5 | 1,155,392 | 27,883,610 | 28,565,514 |

Pressure peaked at prepare 43 with 16,387,794 starting CPU bytes, 3,048 incoming bytes, 10,792,800 gross allocated bytes and 699,968 interval GPU bytes. The estimate was 681,904 bytes below the R7 pressure result. Maximum retiring storage was 683,136 bytes. The ledger accounts for rounded GPU allocation requirements, which can exceed the ordinary renderer's reported capacities. Driver and other untracked costs remain outside the estimate.
