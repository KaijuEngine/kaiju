# Independent desktop review of interleaved updates

**The short RTX 4070 timing screen passes. Exact image repeatability remains open.** The disabled game changed 88 pixels across nine frames against both earlier controls. The active game repeated its return poses exactly and matched disabled rendering throughout blackout. The observed differences from the relaxed build never exceeded one display code.

The [worker change](../../../../src/rendering/gi/incident/donor.go) distributes consecutive groups of 32 donors and receivers across four lanes. Each receiver still accumulates its links in their original order. The generated game retains the [relaxed material cook and acquisition overlap](relaxed.md). This review used saved data and independent CPU checks. It covers one fixed Gallery, one lamp and a 1280 × 720 desktop raster.

## Timing

I checked the [36 CSVs and 36 logs](balanced-desktop.zip) against the working files byte for byte and recalculated every [summary](balanced-desktop.json) entry. All 450 reported statistics matched. Each route and mode had six blocks of 120 consecutive submissions after warmup. The 4,320 records cover ticks 34–153 and sequences 33–152 with zero drops and correct elapsed sums. The timing blocks cover only part of the tour, before blackout.

| Mode | Mean host ms | Paired mean Δ ms | Paired P95 Δ ms | GPU mean Δ ms |
|---|---:|---:|---:|---:|
| Idle off | 0.975390 | — | — | — |
| Idle lookup | 1.023537 | +0.048147 | +0.6041 | +0.094921 |
| Idle shared | 1.035263 | +0.059873 | +0.6420 | +0.106756 |
| Tour off | 1.036532 | — | — | — |
| Tour lookup | 1.050903 | +0.014371 | +0.3910 | +0.018848 |
| Tour shared | 1.253759 | +0.217227 | +0.7411 | +0.025979 |

Pair by route, trial, first or second occurrence in the mirrored order, tick and sequence. Use the [same nearest-rank rules](compact-verification.md#timing) on differences taken before rounding. Tour shared trial means were +0.241690, +0.174388 and +0.235604 ms, with P95 values +0.7999, +0.5908 and +0.8011 ms. All three fit the 1 ms mean and 1.5 ms P95 limits. The idle host increment stayed below 0.1 ms in each trial, though the pooled GPU increment was +0.106756 ms. GPU work overlaps host intervals. The improvement over the earlier acquisition run spans separate process launches and does not isolate CPU speedup.

## Counters and worker correctness

- At ticks 10 and 60 in every moving shared block, both `EarlySolves` and `Updates` read 9 and 59 respectively. Both reached 179 at capture tick 180. Idle shared logs stayed at one for each counter. Frozen lookup reported one update and zero early solves. Off reported zero for both.
- `Recomputed` stayed zero at every logged tick, with no skips or fallback. The render path joins the early worker before publication and rechecks the selected point light. The counters are cumulative through the logged ticks. They cannot exclude a later recomputation during the remainder of the tour.
- Shared motion reported 6,228 sites, 10,026 donors, 147,456 uploaded bytes per sampled update, 8,160,520 retained CPU bytes and 1,171,168 GPU bytes including staging. Idle shared reported 646,880 GPU bytes and zero uploads at sampled ticks. These counters exclude peak and driver overhead.
- Independent tests on a disposable copy of the generated incident code confirmed that every index was visited once at worker limits 1–4 and sizes 0, 1, 32, 128, 129, 130, 255, 256, 257, 6,228, 10,026 and 65,536. Two opposing triangles at levels 11 and 13 with varying reflectance, two lights and a blackout produced bit-identical compact and dense shared results over 1,280 updates. This crossed both refinement modes and direction counts 2, 3, 7, 16, 32, 41, 64, 167, 168 and 257.

## Motion and drift

The [video](balanced-motion.mp4) decodes to 363 side-by-side H.264 frames, off left and shared right, at 2560 × 720 and 30 updates per second. FFmpeg's minimum per-frame average PSNR was 49.25 dB against the matching source pairs stacked and converted to YUV420p. Exact comparisons use the [PNG counts](balanced-frames.txt) before video compression.

| Comparison | Differing pixel observations | Frames affected | Largest channel difference |
|---|---:|---:|---:|
| Off versus area or relaxed off | 88 | 9 | 1 |
| Shared versus relaxed shared | 97,478 | 19 | 1 |
| Off versus earlier overlap off | 1,599 | 209 | 2 |
| Shared versus earlier overlap shared | 595,931 | 149 | 2 |
| Shared versus same-build off during blackout | 0 | 0 of 36 | 0 |

Off differs from the relaxed control only at 364–372. Its last three frames differ from 10–12 by 7, 10 and 10 pixels. Shared repeats those three frames exactly. Differences between shared and relaxed shared occur only at 148–155 and 310–320. Ten of those nineteen frames match the previous overlap shared capture exactly, including frame 310 where 6,251 pixels differ from relaxed. Drift also occurs when the solver is disabled, so the comparison cannot attribute all changes to worker scheduling.

All 327 lit poses change at least 825,626 pixels by more than one code versus off. The lamp goes out at 325 and returns at 361 with 894,315 pixels again changing by more than one code. No consecutive frames repeat. At 148 and 310 the matte plinth is visibly warmer while the monolith remains blue. All 44,030 checked interior plinth pixels change and none of 22,305 interior metal pixels changes. The half-open plinth rectangles are (470,485)–(644,620) and (494,420)–(652,550). Metal rectangles are (560,180)–(610,409) and (550,211)–(615,378). Jagged edges and weak contact shading remain visible. This checks selected surfaces and the full loop, without establishing whole-image accuracy or sustained qualification.

## Reproduction

Use the [relaxed cook](relaxed.md#reproduction) with the interleaved incident code, then run in fresh output directories. Keep the graphical capture separate from timing. For a saved timing replay, extract the archive into an empty folder and pass that directory to `receivers.py` with `--published --reuse`.

```powershell
python -B tools/gi-production/publish.py .cache/gi-balanced --relaxed --stream --overlap
python -B tools/gi-production/receivers.py .cache/gi-balanced/build/game.exe .cache/gi-balanced-desktop --published
```

Use the [capture procedure](recovery.md#reproduction) with receiver `published` and modes `off` and `shared`. Decode frames 010–372 as opaque RGBA8 and follow the [pixel rules](compact-verification.md#motion-and-blackout). The first comparison uses area off. The relaxed and overlap columns compare the same mode at the same frame. The four coordinates bound the shared pixels differing from relaxed by more than one code. Inverted bounds mean none. Loop columns use an offset of 360 frames.

| Artifact | SHA-256 |
|---|---|
| game.exe | `1ba2eb3473810a0237dabee6d1f43be99071d49003a6601feaa1acdaf3cbf9e0` |
| game.dat | `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa` |
| donor.go | `5b5ca3ebd2533ba1b066db76efb2219865c884bd6cce369550c049e5573688a9` |
| Summary | `9fe7da02305e7e7b8078c45bbe042de59c4c579bb3f5948222f9c8f9218a67c2` |
