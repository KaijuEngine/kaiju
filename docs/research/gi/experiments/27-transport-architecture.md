# Experiment 27 — Primary transport operators

Can persistent diffuse transport replace the recurring fine Monte Carlo solve? See [mission](../MISSION.md), [roadmap](../ROADMAP.md) and [qualification](../ACCEPTANCE.md). No shipping changes. Keep v1 and E26 intact.

## Qualification decision

**Hold all five designs. Change how the first bounce is represented before E28.** The experiment met its evidence threshold for changing direction. No single configuration passed qualification. Keep the operators as opt-in research controls, with E26 available for comparison. Do not enable them in the renderer.

Think of the solver as remembering where light can travel. The measurements suggest that this approximation is useful for light that has already bounced several times. The first surface a ray hits may be in direct light while its neighbor is in shadow. Substituting that neighbor discards information. Computing the same approximation more quickly cannot recover it.

## Main measurements

All times below are milliseconds of CPU update, excluding surface lookup. Android tails are medians of each trial's nearest-rank p95. Spatial errors are percentages on desktop. Sweep is the average of eight normalized errors. Turn is a 180° view after moving around the gallery. Primary and turn share a single build. Other static views rebuild independently. The CSVs include Android quality, p99, maxima, brightness, jump response, working storage and failed checks.

| Operator | Desktop moving | Phone moving | Phone p95 | Primary | Side | High | Off-axis | Turn | Sweep |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| E23 energy | 1.677 | 3.142 | 4.12 | 30.57 | 39.83 | 28.90 | 31.65 | 58.20 | 49.87 |
| E24 differential | 2.199 | 4.742 | 5.96 | 30.57 | 39.83 | 28.90 | 31.65 | 58.20 | 45.24 |
| E26 indexed | 2.094 | 4.536 | 5.80 | 30.57 | 39.83 | 28.90 | 31.65 | 58.20 | 46.14 |
| A float synchronous | 2.033 | 21.927 | 33.54 | 32.49 | 46.80 | 30.00 | 35.39 | 29.36 | 33.48 |
| A sparse | .779 | 1.309 | 1.76 | 32.49 | 46.81 | 30.00 | 35.38 | 29.36 | 33.54 |
| B compressed | .667 | 1.590 | 1.72 | 27.92 | 38.73 | 44.09 | 42.69 | 93.87 | 31.31 |
| C preview | 1.053 | 5.984 | 14.90 | 37.88 | 55.98 | 42.05 | 48.73 | 60.54 | 40.24 |
| C full | 4.130 | 10.026 | 14.97 | 27.56 | 32.18 | 26.24 | 29.87 | 53.65 | 28.97 |
| C hybrid | 1.444 | 5.822 | 14.90 | 27.56 | 32.18 | 26.24 | 29.87 | 53.65 | 30.01 |
| C fine | 2.600 | 8.210 | 8.37 | 14.39 | 25.63 | 12.61 | 21.50 | 41.14 | 17.93 |
| D cascade | .751 | 1.971 | 2.31 | 14.39 | 25.63 | 12.61 | 21.50 | 27.66 | 35.24 |
| E residual | 1.368 | 3.321 | 4.95 | 31.69 | 47.33 | 28.11 | 34.21 | 29.10 | 33.10 |

[Desktop data](27-desktop.csv) · [Android data](27-android.csv) · [Audit](27-audit.csv) · [Repeats](27-repeat.csv) · [Independent confirmation](27-sensitivity.csv)

### Cost transferred elsewhere

| Android | Idle | Orbit | First update | First 32 total | Retained MB | Initial allocation MB¹ | Fresh to 32 | Fresh/moving | ns/lookup |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| E26 | 1.611 | 3.777 | 48 | 627 | 14.03 | 14.05 | 541,947 | 354.4 | 452 |
| A | .0006 | .0006 | 384 | 384 | 1.25 | 2.12 | 354,592 | 0 | 2,488 |
| B | .0005 | .0005 | 472 | 472 | 2.17 | 12.27 | 452,857 | 0 | 828 |
| C hybrid | .0013 | .0009 | 2,165 | 2,165 | 5.71 | 7.15 | 2,469,888 | 0 | 765 |
| C fine | .0007 | .0008 | 3,854 | 3,854 | 10.96 | 13.38 | 4,730,880 | 0 | 777 |
| D | .0014 | .0013 | 5,576 | 5,576 | 12.42 | 15.71 | 5,085,472 | 0 | 1,106 |
| E | .0161 | .0362 | 398 | 405 | 1.51 | 2.39 | 356,640 | 64 | 2,519 |

¹ Maximum cumulative Go bytes allocated during construction plus first update, including retained allocations. This does not measure peak RSS. Geometry adds 6,101,560 bytes outside lighting. No GPU copy. Reported cold is the median of nine new operators in a running process with the scene loaded. It excludes loading, BVH construction and process startup. Idle and orbit often just check state. Lighting lookup remains per hit. Windows near-zero spans can fall below clock resolution.

- A and B have already spent fewer hemisphere rays and less time than E26 at frame 32 in the main run. E does too. They take much longer to show their first image. A trades a packed 14-bit RGB gather and staggered visibility for full float and synchronous testing. The control changes both, so the speedup cannot be attributed to packing alone. B uses 112 receiver directions and 24 four-hop suffix paths per source with quantized weights.
- C hybrid, C fine and D need respectively 5,440, 11,819 and 12,820 additional moving frames just to recover the initial hemisphere count against E26. C hybrid and fine have no Android time payback at these rates. D needs about 1,930 uninterrupted moving frames after warmup, excluding stops and lookup. Divide extra warm-start cost by per-update savings, rounding up. No serialized bake was used. A scene revision or a changed divider forces reconstruction. A and C can also rebuild on large or obstructed light relocations.
- Zero fresh hemisphere traces still permits direct shadow work. B evaluates 1,536 direct sources on a moving update. C fine updates 3,072 of 12,288. A and D refresh analytic direct factors across 2,600 with rotating visibility. E adds up to another 2,600 endpoint evaluations. One high-flux path per row takes 41 batches to revisit the whole cache. E cuts fresh moving hemisphere traces 81.9% yet barely changes sweep error.
- A's three Android means were 1.248, 1.309 and 7.337. Repeating the fastest candidates in a changed order gave A 7.519, B 1.828, E26 6.376. Operating conditions changed. Thermal service status stayed 0 at the checkpoints, which cannot establish constant CPU frequency or sustained performance. Do not rank A as reliably faster on mobile.
- Reusing C's full field for a stop is costly. D's first stopped Android updates cost 31.71, 33.10 and 102.54, and the separate jump cost 62.02. Its worst sweep sample reached 64.79% error and 138.69% brightness. The sampled jump settled immediately at 18.93% error, still above target.

## Gate review

| Gate | Result |
|---|---|
| Android stationary ≤.2 ms and moving ≤1.5 ms | Every new operator meets idle. Only A meets moving in the main medians, and misses on repeat. |
| ≥80% fewer moving hemisphere rays and ≤16 MB retained | All new candidates pass both within the fixed layer. See startup, extra direct tests and allocation above. |
| ≤15% spatial error per view | All fail. Even C fine has 25.63% side error at zero misses. On turn, unrepresented hits alone cost 22.57% of reference light. D reduces that missing share to 2.40%, with 27.66% total error. |
| 95–105% brightness per view | All fail. C fine reaches 95.39% on primary and 68.27% on turn. D reaches 90.71% on turn. C fine's primary brightness is borderline under the independent stream below. |
| First response and four-update lag | New candidates respond in the correct direction on both wall steps. Residual lag relative to each solver's own frame 32 is ≤1.15% by frame four. E26 has 8.34% and 10.88% lag. Zero lag can coexist with a biased result. No candidate establishes accurate convergence on all scenes. |
| Energy, isolation and coverage | B, C and D pass the independent audit. A and E produce black for the dark room but have no covered dark probes in at least one direction. Isolation there remains unproven. E26 shows remaining light after the divider closes with both screen and mesh blockers. |

The independent audit uses a 60-hit wall, two disconnected diffuse cavities (1,728 probes per side), colored light, power changes, blackout and opening/closing a divider. Require a lit open control and coverage of the dark side. Cavity channel bound tolerance is relative 1e-5 plus 1e-6 absolute. Integral and wall brightness tolerance is 5%. RGB linearity tolerance is 1e-5. Tests cover sampled states only. Lifted visibility segments can miss very thin obstacles. Sealed tests cannot prove universal isolation.

## What would change the decision

Keep the four later indirect terms identical. At each receiver sample 1,024 new directions. For each hit compare the nearest donor's outgoing light to the same value with its direct term replaced by actual direct lighting at the hit, including at unmapped endpoints. The latter still uses zero for missing later bounces. This isolates one approximation. Compare separately to the cached display result, which also uses different directions, interpolation and sample count.

| View | C fine error | Fresh gather with snapped donor | Same gather with exact direct | Exact brightness | Phone paired ms |
|---|---:|---:|---:|---:|---:|
| Primary | 12.69% | 8.31% | 7.13% | 96.51% | 394 |
| Side | 23.81% | 20.30% | 10.69% | 98.53% | 426 |
| High | 11.18% | 9.79% | 7.55% | 95.94% | 460 |
| Off-axis | 18.82% | 15.63% | 8.24% | 95.73% | 573 |
| Turn | 40.63% | 15.12% | 10.66% | 89.73% | 576 |

These Android results use the second independent 8,192-walk reference. C fine primary brightness falls to 94.89%. The initial 1,024-walk comparison also favors exact endpoints in all five views. At 16 directions per receiver, exact-endpoint errors still range from 29.4% to 56.1%. The cost above is a single timing of both estimates over just 373–512 receiver hits, excluding cache build and reference. The diagnostic cannot qualify as a replacement. Its orbit still fails brightness.

**Next decisive test.** Compare a geometry-aligned representation of first-hit direct illumination and visibility to a light-driven distribution of reflected flux over the same surfaces. Reuse a coarse persistent operator for later bounces in both. Cover surfaces outside the initial view explicitly. Use the late-gather diagnostic as a quality control, preserve all gates, and require a new held-out scene and rendered lookup cost before committing to the fixed layer. Reject any design that still needs a per-pixel high-sample gather. Defer reversible dynamic overlays until this decision.

SIMD and GPU execution can change time. They cannot restore missing contributions with the same representation. TinyBVH uses existing platform kernels where supported. A packs independent color channels into one integer sum. No new assembly or compute shader was needed to establish this failure. For perspective, C fine's synchronous five-bounce evaluation reads 7,864,320 donor IDs, 15.73 MB of indices alone before source gathers, per full solve. That is a logical count, not a DRAM measurement. Any GPU test should keep transport resident, include synchronization and shade real pixels. No Vulkan frame, 2020 phone, 30-minute thermal run or head-to-head Unity or Unreal test is claimed.

## Investigation log

- Start from b415a8cc8 with research program f9d604a44. Sparse investigator owns A, compression investigator B, independent verifier the audit. Coordinator owns C, integration, synthesis and matched measurements.
- A stores 128 fine directions and 64 per parent, gathers packed RGB with integer arithmetic and staggers shadow tests. Compare to float and synchronous visibility together. B partitions surface charts and compresses their response. C stores donor IDs, estimates a 24-direction prefix and periodically measures the signed difference to 384 on the same input. Compare against the short estimate alone and full synchronous evaluation.
- The first B and C prototypes passed through a closed divider when replacing path endpoints with nearby donors. Check the segment to the substituted donor. Lifting endpoints a bounded distance along their normals prevents convex surface chords from absorbing much of the light. Keep independent screen and geometry closure tests. B gallery error before the check was 26.2%, then 49.2% with the tiny offset and 27.9% with bounded lift. Unsafe variants discarded.
- C at 12,288 sites achieved 14.39% error in the primary view. Side error reached 25.63% and a camera turn missed 86/452 probes. A misses only 11/452 on that turn and its initial median Android relight was 1.31 ms with a slow outlier. Test D combining C's detail with A's wider coverage and changes in illumination. Charge both fields, extra queries, preprocessing and discontinuities. Compare lag at four updates to the solver's own settled image with 5% tolerance. Always report absolute error separately.
- D uses a fine stationary anchor, sparse incident changes through a stored mapping, and sparse fallback for missing queries. On the desktop turn misses fell from 86 to 9, yet peak moving error reached 64.8%. The anchor cannot follow displacement of the main lit regions. To isolate this, keep C fine as the later-bounce field and gather anew at each query. Compare snapped and exact directly lit endpoints on the same sampled directions at 16, 128 and 1,024 samples. This is a diagnostic with all costs visible, outside the primary gate comparison.
- The Android repeat reversed A and B's speed ranking. A went from 1.309 to 7.519 ms, B from 1.590 to 1.828 ms and E26 from 4.536 to 6.376 ms. No reliable 1.5 ms win. The 1,024-direction diagnostic got side error down to 14.66% compared with 23.19% snapped, but took 551 ms on the phone for both estimates. Check the quality conclusion on desktop and Android with an independent 8,192-walk stream before deciding. This sensitivity check does not replace the original comparisons.
- A second 8,192-walk reference confirms the side and orbit deficits. Exact first-hit lighting materially improves them. E tests whether this insight survives a budget of 64 fresh rays per update (80% reduction allows 70.89). Revisit a rotating cohort of sparse receivers, replace its most energetic direct contribution with a measurement on the actual path and retain each measured endpoint. Reevaluate the direct terms of retained pairs on light motion so no old radiance persists. Charge extra visibility tests and settling work.

## Reproduce

Base b415a8cc8 plus f9d604a44 and this E27 working tree. Go 1.27.5, stock test build, four workers, Windows 10.0.26100 amd64 Ryzen 9 5950X and SM-F936U1 Android 16 arm64 via ADB. Default Nocturne fixture, 36,308 triangles and 14 instances. Battery temperature snapshots ranged from 32.2 to 36.7 °C across the named Android logs. The phase driver takes 32 updates including construction, then 120 measured frames per phase, reversing order between three trials. The mean uses the whole loop. Lookup uses 16 passes over independent gallery probe hits after the phase. Reference and audit work are outside these intervals. There are 19 quality samples per mode including eight light positions, return and jump frames. [Measurement conventions](../BENCHMARKS.md) cover error and noise.

Run from repository root with PowerShell, Go, Python 3.10+ and adb. Each device can run separately. Use a fresh output directory to exclude stale optional logs. The combined and correction runs also record explicit stop and jump timings. Those counters were added after the first three groups. The diagnostic now also logs the fine field for context.

```powershell
$out = "$env:TEMP/kaiju-gi-27"
foreach ($device in 'desktop','android') {
    $options = @{Output=$out}
    if ($device -eq 'android') {
        $options.Phone = $true
        $options.Adb = "$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
    }
    $run = './tools/gi-operators.ps1'
    & $run @options -Name baseline -Modes "energy,differential,indexed,sparsefull,sparse"
    & $run @options -Name transport -Modes "hybrid,fine"
    & $run @options -Name basis -Modes "compressed,preview,full"
    & $run @options -Name combined -Modes "cascade"
    & $run @options -Name resolve -Modes "fine" -Suite resolve
    & $run @options -Name repeat -Modes "compressed,sparse,indexed" -Suite speed
    & $run @options -Name sensitivity -Modes "fine" -Suite sensitivity
    & $run @options -Name correction -Modes "residual"
    $p = "$out/$device"
    python -B src/integration_testing/gilab/meshgi/compare27.py "$p/baseline.txt" "$p/transport.txt" "$p/basis.txt" "$p/combined.txt" "$p/correction.txt"
    if ($LASTEXITCODE) {throw 'Incomplete comparison'}
}
```

The comparison validates disjoint groups, configuration, reference matches, expected trials, frame counts, quality decomposition and independent audit completeness. A test binary PASS means it collected data successfully. Inspect failed_checks in results27.csv to see failed gates. The archive includes raw logs, both analyzers, regression logs and derived CSVs. Summary CSVs here preserve compact results after temp cleanup.

From src/integration_testing/gilab, default tests and vet covered ./... and ../../tinybvh/..., purego and race covered ./meshgi/... and ../../tinybvh/..., and F64 covered ./meshgi/.... The GI texture test ran on .. with debug,editor,filedrop,rawsrc. All passed, including the final meshgi rerun after adding E. The frozen analytical solver cannot load this GLB. See [prior controls](21-26-mesh-transport.md) for previous tracks. No E28 dynamic performance claim.
