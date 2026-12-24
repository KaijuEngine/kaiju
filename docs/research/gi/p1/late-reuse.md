# Windows audit · deciding opaque reuse at submission

**The private R8 build preserved all 1,542 control images and omitted opaque work only on eligible submissions.** The measured idle route had 2,160 hits and the moving route had 2,160 redraws. Shared GI added 0.00543 ms at idle and 0.77551 ms in motion, with a moving p95 of 1.0287 ms. This clears the [desktop numerical limits](../ACCEPTANCE.md) in short 1280 × 720 trials on the RTX 4080 SUPER. Production lifecycle, sustained performance and other resolutions remain open.

## Reproduction

I regenerated the [diagnostic changes](../../../../tools/gi-production/late_retention.py) in memory using the recorded `--android-present` option. All 23 generated files matched the manifest and the private SDK. Both archives passed CRC checks with 10 and 73 unique entries. The [archive](resume-late.zip) contains the corrected door and tour logs, manifest, replay statistics, sampler record and timing archive. I checked those against disk, including all 24 timing sampler lines and all 36 log and CSV pairs. The original PNGs were compared locally. The ZIP contains their combined digests.

| Artifact | SHA-256 |
|---|---|
| resume-late.zip | `c130fc61c17621734b5b0e2e50ad68ff369ae482bff5fb88dde8e95283ed7c71` |
| gi-late-timing/blocks.zip | `2c6eadc975ea5c91789f6502783b08a6daf3403409f62295ee4b49aa21edf93e` |
| game.exe | `445e43292f26daf4ed35ab2fb18b71f10f38b50f4c5c8fb4e63e7882b03e2fd5` |
| game.dat | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |

The timing manifest matched the executable and data on disk. The separate image launches lack a per-launch executable digest. After extracting both archives, set `$timing` to the directory containing blocks.zip and `$blocks` to the extracted CSV directory. I ran the timing replay and the additional submission checks on all 36 blocks. The second command below checks one block.

```powershell
python -B tools/gi-production/retention_measure.py "$timing/blocks.zip"
$block = "$blocks/idle-0-2-shared"
python -B tools/gi-production/late_retention.py --check "$block.log" --csv "$block.csv" --route idle --mode shared
```

## Safety review

The [earlier bypass](retention-audit.md) could panic when an invalidation arrived after the draw was omitted. The new path records the four ordinary primary command buffers, including opaque. An early key match permits an extra pair of timestamps around the combine input transitions. The draw decision occurs after the fence reset, immediately before the graphics queue call.

* The code checks the actual sorted submit structure, producer queue, frame slot, acquire and render-finished semaphores, wait stages, fence, four distinct ordered command handles and primary and secondary recorder completion. Partial readback submission invalidates the predecessor. Pipeline statistics and extra profiling queries disallow omission.
* Both 44,440-byte keys fit the 64 KiB per-key cap. Eligibility still requires the pinned shader pair, one selection-free scene, stored attachments and matching sampled resources. At submission the code rechecks mapped globals except the audited unused clock, target identities and layouts, descriptor and write generations, sampled textures, sky and surface revisions, and pending work. It checks timestamp command, pool, physical pair, name and exactly one end per scope.
* On rejection the queue call retains the original pointer and count. On a verified hit it receives commands 1–3, leaving both backing lists intact. Only successful submission changes the query read range. A failed present, aborted frame or late tracked write severs continuity. The old post-omission panic path is gone.

**Limits.** I found no unsupported omission in this Gallery evidence. The review relies on the renderer owning the recorded resources. The late check compares captured per-draw values and tracked publications. It cannot detect arbitrary writes behind a mesh, instance, lattice or descriptor revision. A recorder failure prevents omission but does not repair the underlying failed Vulkan command. The [synthetic tests](../../../../tools/gi-production/testdata/late_retention_test.go.txt) exercise rejection, unchanged submission pointers, timing, abandonment and failed submission or presentation. I reviewed the fixtures offline. These captures do not inject real device loss, failed fence reset, resize during submission, or concurrent external writes. Real-driver recovery and safe resource mutation remain release requirements.

## Image evidence

I compared each encoded PNG byte for byte with [R8](replay-r8.md), preserving off, shared and shared-indirect separately. Both complete route summaries, including metal, sealed and blackout checks, matched the corresponding R8 records.

* The tour used temporal16 at 168 directions. All 363 ticks per arm, 10–372, redrew for changed globals. Every one of the 1,089 images matched.
* The accepted door used orders16 at 168 directions from `gi-late-orders/door`. Each arm reused 139 of 151 frames. For transitions at 41, 81 and 121, the next four decisions starting at each transition were three opaque rejections followed by a cold redraw. The other 417 decisions across the three arms were hits. All 453 images matched.
* The earlier `gi-late-images/door` attempt used temporal16. I excluded all 453 frames from the sampler-matched result even though the PNGs also matched exactly. Pixel equality alone would have missed this setup difference.

## Timing and query coverage

Each route used three mirrored blocks with two launches each of off, frozen lookup and shared, reversing the starting order in the middle block. For all 4,320 rows I checked elapsed sums, consecutive host ticks 34–153, GPU sequences 33–152, positive durations, zero drops and pacing, successful presentation, one selection-free scene and the ordered pass list. The extra record and present values matched the CSV. Every submit time was positive. The CPU submit interval includes the late choice, queue operation and completion bookkeeping.

The three physical slots rotated 0, 1, 2 in each launch. Each supplied 720 reads per route. Every read used six timestamps. Idle began at query 2, 130 or 258, excluding the unsubmitted opaque reset and pair. Every idle row measured retained input transitions, combine and blit, with zero opaque time. The tour began at 0, 128 or 256 and measured opaque, combine and blit. No sum of pass durations exceeded its frame duration.

| Mean ms | Host | GPU | CPU record | CPU submit | CPU present | GPU opaque | GPU combine |
|---|---:|---:|---:|---:|---:|---:|---:|
| Idle off | 0.32292 | 0.11851 | 0.15948 | 0.07611 | 0.05297 | 0 | 0.10642 |
| Idle lookup | 0.32305 | 0.11848 | 0.15654 | 0.07478 | 0.05245 | 0 | 0.10639 |
| Idle shared | 0.32836 | 0.11851 | 0.16026 | 0.07579 | 0.05332 | 0 | 0.10644 |
| Tour off | 0.32794 | 0.21520 | 0.15259 | 0.08169 | 0.05590 | 0.09860 | 0.10319 |
| Tour lookup | 0.31747 | 0.22722 | 0.14510 | 0.08089 | 0.05233 | 0.11080 | 0.10313 |
| Tour shared | 1.10346 | 0.22714 | 0.91712 | 0.08128 | 0.06160 | 0.11084 | 0.10296 |

I subtracted off at equal trial, occurrence and tick. Each p95 is the 684th sorted difference among 720 pairs. CPU and GPU intervals overlap.

| Change from off, ms | Host mean / p95 | GPU mean / p95 | CPU record mean | CPU submit mean |
|---|---:|---:|---:|---:|
| Idle lookup | +0.00013 / 0.0547 | −0.000032 / 0.001280 | −0.00295 | −0.00134 |
| Idle shared | +0.00543 / 0.0745 | −0.000001 / 0.001312 | +0.00078 | −0.00033 |
| Tour lookup | −0.01047 / 0.0631 | +0.012015 / 0.013984 | −0.00749 | −0.00080 |
| Tour shared | +0.77551 / 1.0287 | +0.011938 / 0.013920 | +0.76453 | −0.00042 |

Shared host differences by trial were −0.00473, +0.01193 and +0.00909 ms idle, +0.73632, +0.77912 and +0.81110 ms moving. Most of the moving increase appeared in recording. Shared submission was close to off in both routes. The near-zero idle GPU difference reflects reuse in both arms.

The previous early-bypass trial averaged 0.24338 ms host off and 0.25135 ms shared at idle. Here those means rose by 0.07955 and 0.07700 ms, with similar GPU durations. The moving means also rose, by 0.06736 ms off and 0.11973 ms shared. These separate trials cannot isolate the cost of the additional recording and checks. They show why the low incremental GI number alone is insufficient to claim a faster renderer.
