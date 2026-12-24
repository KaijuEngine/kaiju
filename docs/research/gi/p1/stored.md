# Reuse of the stored opaque and combined passes on Windows

**Both short desktop trials met the measured cost limits and matched R8 exactly.** The hardened trial (`stored`) averaged −0.010 ms incremental host time at idle and +0.739 ms during motion. Every measured moving frame executed both passes. This trial targets stationary cost. It establishes neither sustained qualification nor the [Surface Duo 2 budget](../ACCEPTANCE.md).

## What was checked

I inspected the two private SDKs and compared each application executable and data file to the hashes in its nested timing ZIP. All 25 generated file hashes per SDK matched its own manifest. Both used the R8 data and the same four pinned SPIR-V modules. The two executables differ. The first (`combined`) checked the stored render pass and logical output. The second also recorded the actual native framebuffer creation parameters and renewed its generation on recreation. It requires the exact framebuffer, render pass, single attachment view and extent. It also separates output, pipeline and instance rejection reasons. Four source hashes changed, including the fixture.

| Artifact | SHA-256 |
|---|---|
| [Evidence ZIP](resume-stored.zip) | `ad2b2a9dfd62918fd043c34b30eaeb67f84ec3c4339a2117ae9d8f49ac412d94` |
| Both game.dat files | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |
| First executable | `b07f466ea54e1da4ceef1125257de617e03351123ff3df755f2d2a69ce506844` |
| Hardened executable | `3f0ac71f0c147f5b5ad93193812ff1f4781e658f0aaf56be1493834ddfd0dcb7` |
| First blocks.zip | `9ba729f1af899c2e9544875058c52c984579ce964c5ed29111d3d07ff5857de7` |
| Hardened blocks.zip | `3bf4dc3a7c4ccd48e5a559811875c492c9acc8a641b396370e2aec0d49e281c8` |

### Image and transition evidence

For each build I compared all 1,542 PNGs byte for byte against the R8 files. No byte differed. The full summaries, including all six RGBA digests, matched `gi-bary8-replay.json` in the [R8 archive](resume-runtime.zip). Each route ran off, shared and shared-indirect. The door used orders16 and the tour used temporal16, both with 168 directions when enabled.

* Each door arm recorded 139 hits out of 151. Ticks 41–43, 81–83 and 121–123 rejected opaque reuse. Ticks 44, 84 and 124 drew cold before reuse resumed.
* All 363 tour ticks per arm missed on changed globals. The lit 327 frames retained positive response, the 36 dark frames matched off, and no indirect light appeared in 51,746 sampled metal pixels on the tour or 88,320 on the door.

### Cost and timestamp evidence

The private Windows Vulkan runs used an RTX 4080 SUPER at 1280 × 720. Each build had 36 launches with 120 timed intervals each. Three trials per route mirrored the three modes, reversing their order in trial two. I paired by trial, half and tick, then computed mean and nearest-rank P95 on the 720 paired host differences per enabled arm. Lookup freezes lighting. All numbers below are milliseconds.

| Trial and route | Off mean | Lookup mean | Shared mean | Lookup Δ mean / P95 | Shared Δ mean / P95 | Shared GPU Δ mean |
|---|---:|---:|---:|---:|---:|---:|
| First idle | 0.3817 | 0.3666 | 0.3787 | −0.0150 / 0.1042 | −0.0030 / 0.1306 | −0.00006 |
| First tour | 0.4210 | 0.4107 | 1.1578 | −0.0103 / 0.2422 | +0.7368 / 1.0940 | +0.01238 |
| Hardened idle | 0.3937 | 0.3878 | 0.3841 | −0.0059 / 0.1113 | −0.0096 / 0.0960 | −0.00005 |
| Hardened tour | 0.3525 | 0.3552 | 1.0919 | +0.0027 / 0.1002 | +0.7395 / 0.9247 | +0.01216 |

Hardened shared idle differences by trial were −0.0542, +0.0189 and +0.0064 ms. The negative overall mean is within that variation. Both enabled and off frames benefited from reuse. The moving trial means were +0.7140, +0.7611 and +0.7434 ms. The hardened moving record stage alone increased 0.7385 ms on average. The timer intervals can overlap, so adding CPU and GPU costs would double count.

For each build the raw CSV and proof rows agreed on 4,320 measured updates. Every launch showed 120 selection-free frames, ticks 34–153 and GPU sequences 33–152, no drops and zero explicit pacing. Slots cycled 0, 1, 2 with 720 uses each per route. The candidate decision was stable across off, lookup and shared.

* All 2,160 idle intervals hit. For slot `f` the two physical timestamp pairs start at `128*f+2` (input transitions) and `128*f+6` (blit). The skipped opaque and combine primaries never reset or wrote their queries. The reader makes two separate reads and publishes only after both succeed.
* All 2,160 moving intervals missed. Their three pairs start at `128*f` and are contiguous. The opaque durations matched the CSV. The measured GPU span exceeded the pass sums on all frames. The remaining gap (minimum / median / maximum ns) was 2,048 / 2,272 / 4,320 idle and 5,120 / 6,496 / 12,768 moving in the first build, then 2,016 / 2,240 / 4,096 idle and 5,152 / 6,496 / 10,304 moving. These gaps stay in the full GPU measurement.

## Safety and limits

I found no unsupported omission in the captured single-view Gallery path. All four primary command buffers are recorded. Immediately before queue submission, the selector checks their order and completion, frame slot, same graphics queue, acquire wait and stage, signal and fence. Only a confirmed hit selects the two original transition and blit commands. Rejection leaves the full batch intact. Timing is compacted only after successful submission. Failure to present breaks the predecessor chain. Both private builds enabled the same-extent suboptimal-present option. No such marker appeared in these Windows timing rows.

The proof keys cost 44,704 bytes **each** under the 64 KiB per-key bound. Two rotating keys use 89,408 bytes before bookkeeping. This is separate from the images, staging, query pools and other renderer memory. The checks cover publication and texture revisions, raw writes, descriptor generation, exact globals apart from the audited unused clock, opaque draws, stored attachment identity, the recorded quad and blit source. Post effects, temporal buffers, extra passes or side jobs are ineligible. The combined output must be distinct from its inputs, material maps, fallbacks, fitted target and swap images. The wider invariant that a fitted or swap destination cannot itself alias a retained opaque input or material map relies on independent construction in this path. Arbitrary externally aliased images would need an explicit cross-check.

The hardened test log reports eight passing top-level retention tests, including stale query ranges, either query read returning not ready, framebuffer recreation, discard, output alias, changed mapping, post state, missing quad or blit and failed submission or presentation. The case named `clear` in the combined fallback test actually changes the old raster height. Composite clear bytes participate in exact output comparison but that case does not exercise them separately. There is no separate saved test transcript for the first build.

## Replay

From the repository root, with Python 3.11+ and assertions enabled, extract the [evidence ZIP](resume-stored.zip) to a fresh directory. The two `--measure` arguments below are saved archives and select offline replay.

```powershell
$out = Join-Path $env:TEMP ('stored-' + [guid]::NewGuid().ToString('N'))
Expand-Archive docs/research/gi/p1/resume-stored.zip $out
python -B "$out/replay.py" docs/research/gi/p1/resume-runtime.zip
python -B tools/gi-production/combined_retention.py --measure "$out/combined/blocks.zip"
python -B tools/gi-production/combined_retention.py --measure "$out/stored/blocks.zip"
```

I checked ZIP CRCs, extracted and ran all three readers. The independent reader verified 72 blocks and 3,084 capture records. It rejected nine deliberate mutations covering slot, query range, decision, pass, key size, missing row and an unsafe door hit. `checks.json` records paired and absolute values as [mean, P95] in milliseconds, except the separately labelled gap statistics. `images.json` records counts, total bytes and SHA-256 over the concatenated PNG bytes in ascending tick order. The ZIP includes filtered logs, both manifests, nested raw timing archives and a digest ledger. It excludes images and executables, so offline replay compares recorded image summaries and cannot repeat the original file-by-file comparison. I checked all 23 outer and 146 nested entries for personal paths, serials and machine identifiers.

### Additional fallback test

After the original audit the test source split the prior height and clear-word changes into separate cases. A Go overlay on the same stored SDK passed both mutations and all eight test groups. This changed no game or timing binary. The archived test record predates that correction.

## Independent blit destinations

I reproduced two unsafe omissions with a swap image sharing an opaque image and a fitted target sharing depth. In both cases the old synthetic selector lost the full fallback. The new private build (`disjoint`) checks any live image, view or memory handle of every swap and fitted destination against the combined output, the four opaque attachments, both fallbacks and each active draw's maps. It retains the original commands on a conflict. A swap image without an exposed memory handle still works. External storage hidden behind unrelated native handles remains unsupported.

Nine Go test groups passed, including both earlier failures and twelve individual handle collisions. The keys still cost 44,704 bytes each. An independent replay of the [new archive](resume-disjoint.zip) checked the same 25 generated files, 4,320 timing rows and all 1,542 images. The 2,160 stationary rows used retained inputs and blit. All 2,160 moving rows drew both passes. The three door arms each reused 139/151 frames and rejected all three changes. Every PNG matched R8. The short Windows shared increment was +0.71188 ms mean and +0.8988 ms P95 on tour, and −0.00773 ms mean at idle. The idle means +0.00031, +0.00044 and −0.02394 ms indicate noise. Run the same archive reader as above on the new blocks.zip. SHA-256 of the outer ZIP is `2ac37c9b568a23110532480bcddc9afa9b193da78dff46c3c92a5267614ae683`.

## Surface Duo 2 stationary and moving checks

**This R8 variant passed the short mobile cost screens.** It preserves the original R8 contact limitations. The Hints and point-shadow builds have distinct renderers. The [phone evidence](resume-disjoint-duo.zip) is SHA-256 `5b64804b016d73b2bc35241d505f273775238d0aa3558fa4735140809e4c928f`. Run `python -B tools/gi-production/verify/disjoint_duo.py docs/research/gi/p1/resume-disjoint-duo.zip` from the checkout. The reader cross-checks the [R8 phone archive](resume-triangle-duo.zip) automatically. The signed research APK SHA-256 is `ae6387e352a47731344a7b692a72151cd5a7a3ca71f1194dc940b3b90ffb1bde`. The embedded data matched Windows.

All 1,452 tour samples matched R8, including pose and illumination. The 36 dark ticks matched off and all 327 lit ticks responded in both repetitions. At rest, 48 renderer samples, 12 display samples and 44 zero deltas matched the reference. There were 44 accepted launches and no rejected starts. The Duo 2 used Android 12, Adreno 660, temporal16 at 1280 × 720 window and raster. USB charging was reported at 51% and 37 °C before the pixel checks and 49% and 43 °C near the end of timing.

| Route | Off mean | Lookup mean | Shared mean | Lookup Δ mean / P95 | Shared Δ mean / P95 |
|---|---:|---:|---:|---:|---:|
| Tour | 22.5125 | 24.0729 | 24.0620 | 1.5604 / 2.3925 | 1.5495 / 2.2468 |
| Idle | 0.6519 | 0.6946 | 0.6729 | 0.0428 / 0.4273 | 0.0210 / 0.3929 |

All times in ms. Three mirrored blocks of 120 intervals per launch produced 720 paired differences per enabled arm and route. Shared moving trial deltas were 1.5322, 1.5688 and 1.5476. No moving interval exceeded 33⅓ ms or paired increase exceeded 5 ms. Every moving frame executed both passes. Shared GPU increased by 1.5547 ms. Recording averaged 9.592 ms shared and 1.963 ms frozen, while present averaged 13.797 and 20.176 ms. The similar whole-frame times conceal this CPU difference.

All 2,160 idle rows submitted only the retained input transition and blit. Both split query ranges and the five-slot wrap were checked. GPU mean was 0.0817 ms shared and 0.0821 ms off. Shared host trial deltas were 0.0073, 0.0522 and 0.0035 ms. All measured frames took the private same-extent presentation path. Submission intervals do not establish physical display cadence, battery power, general swapchain safety or 30-minute qualification.

Individual increments still vary. Of 720 shared idle pairs, 49 exceeded 0.3 ms and the maximum was 3.514 ms at tick 133 of the second occurrence in trial zero. The 0.021 ms result is the mean. This path has yet to prove smooth presentation.

## Windows endurance with disjoint output checks

**Moving mean and P95 passed.** The RTX 4080 SUPER ran GI off then shared at 1280 × 720, with 360 warm updates, continuous temporal16 tours and ordinary presentation. This uncapped measurement counts host updates. No image capture ran during timing. There were seven intervals over 33⅓ ms on shared lap 638 at positions 228–234, between 235.764 and 236.362 seconds. They ranged from 55.229 to 179.165 ms. They remain in the score. Completed GPU measurements near the interruption are sparse. They cannot identify its cause.

| Quantity | Off | Shared |
|---|---:|---:|
| Duration in seconds | 1,800.082 | 1,800.244 |
| Complete laps | 14,879 | 4,892 |
| Host updates/s | 2,975.66 | 978.27 |
| Host mean / P95 in ms | 0.33606 / 0.4402 | 1.02222 / 1.3070 |
| First → last five minutes mean ms | 0.32771 → 0.34438 | 1.02887 → 1.01425 |
| Unique completed GPU mean ms | 0.20053 | 0.31932 |
| Mean GPU clock / board W / °C | 2,685 / 236 / 66.8 | 1,622 / 69 / 39.3 |
| Peak working set / private maximum MB | 158.42 / 464.50 | 185.27 / 491.75 |

The first 1,761,120 matched intervals gave **+0.69117 ms mean, +0.98250 P95, +1.22010 P99**, with 2,621 above +1.5. Across 30 contiguous groups, mean ranged from +0.642 to +0.729 and P95 from +0.851 to +1.156. The first matched off window lasted just 583.017 seconds. Pairing at the end instead gives +0.68219 / +0.97660. Weighting each position equally over the full runs yields +0.68616 mean. Fixed order, unequal throughput and different clocks limit causal inference. The memory and board polls cannot establish incremental GI peak bytes or energy per displayed frame.

An [independent reader](../../../../tools/gi-production/verify/disjoint_sustain.py) checked all frames, 200 progress records, both file identities, zero overflow and 179 telemetry rows per arm after startup. Polls repeat or skip completions. There were 406,414 / 406,413 repeats / skips off and 59,467 / 59,466 shared. Across 1,587,330 shared sequence IDs, paired unique GPU differences were +0.11899 / +0.16266 ms mean / P95. These delayed samples cannot be assigned to a specific pose.

[Compact desktop record](resume-disjoint-desktop.zip) SHA-256 `8a0f9c03e7b697c1580c7436dc2c7e10ef6ec3de89e52449b8ba63cb566b0ccb` contains logs, telemetry, both summaries and hashes. Raw timing buffers remain local. To repeat use an unused output directory and preserve the launch log.

```powershell
$d = '.cache/gi-disjoint-endurance'
$build = '.cache/gi-disjoint/gallery/build'
# Fresh run only
python -B tools/gi-production/sustain.py "$build/game.exe" $d | Tee-Object "$d.log"
# Read completed files
python -B tools/gi-production/analyze_sustained.py $d
python -B tools/gi-production/verify/disjoint_sustain.py $d --launch "$d.log" --build $build
```
