# Matched production comparison

This host-only tool reads archived frames and linear samples. It supports short timing and quality comparisons for one device, workload and feature at a time. The [Unity desktop diagnostics](unity/README.md) include matching camera poses and a calibrated matte-light comparison. Whole-game scores against Unity and Unreal remain open. A compatibility gap never earns a win. Follow the [benchmark playbook](../../../../docs/research/gi/BENCHMARKS.md), [acceptance contract](../../../../docs/research/gi/ACCEPTANCE.md) and [comparison configuration notes](../../../../docs/research/gi/PRIOR_ART.md).

## Reproduce the measured controls

From the repository root run the following commands. No editor, device, GPU session or Python dependencies are needed.

```powershell
$d = 'tools/gi-production/verify/comparison'
python -B "$d/test_compare.py"
python -B "$d/compare.py"
```

Without manifests the scorer verifies SHA-256 on the [desktop ZIP](../../../../docs/research/gi/p1/stable-desktop.zip) and [phone ZIP](../../../../docs/research/gi/p1/stable-duo.zip). It recomputes the paired statistics from 72 CSV blocks and 8,640 measured frames. The tests independently compare both host and GPU results to published statistics. The material substitution, original baseline omissions and instability of this particular trial remain in [the run report](../../../../docs/research/gi/p1/stable.md). Those submission intervals are only short screens.

| Retained control at 1280 Ã— 720 | Motion mean Î” ms | Motion paired P95 Î” ms | Motion difference of P95s ms | Idle mean Î” ms |
|---|---:|---:|---:|---:|
| RTX 4070 | 0.244166 | 0.843200 | 0.297200 | 0.046408 |
| Surface Duo 2 | 1.165656 | 13.976928 | 5.736353 | 1.770982 |

The three mobile motion trial means were +4.554345, +0.335692 and âˆ’1.393069 ms. Repeated runs are essential. The scorer reports trial means and a two-sided percentile bootstrap interval formed by resampling whole trials for three through five trials. With three trials this interval reaches the observed extremes and is a weak uncertainty estimate. For larger groups it leaves the interval null and preserves all trial means. Percentiles use nearest rank. CPU and GPU spans can overlap.

## Supply a new comparison

Pass one JSON file per engine and quality configuration. A point requires a timing archive and corresponding linear reference samples. Matching includes the entire workload dictionary and the actual ordered reference values, labels and sample weights. Missing evidence yields an unsupported comparison. Invalid points are listed separately. Inspect the rejection list before using the scores.

```powershell
python -B "$d/compare.py" path/to/kaiju.json path/to/unity.json path/to/unreal.json
```

Use these fields for each manifest. All digest fields are lowercase SHA-256. Preserve the original projects, audit evidence, capture commands and full ordered records with the manifests.

- Set `engine` to `Kaiju`, `Unity` or `Unreal`. Supply a unique `id` and nonempty `version`, `renderer`, `trace_mode`, `tier`, `compiler`, `build_tags`, `off_policy`, `baseline_changes` and `coupled_costs`. State explicitly when there are no changes. Record any static preparation, build, import and reflection coupling costs.
- Supply `project_sha256`, `build_sha256`, `settings_sha256` and independent checks of `off_verified`, `held_out`, `supported_on_device`, `independent_reference` and `full_frame_boundary`. All five checks must be true. These declarations require manual verification. The scorer verifies the timing and quality files themselves. It cannot authenticate a hardware, build or artistic claim.
- Each of `timing` and `quality` has `file` relative to the manifest and `sha256`. Use separate timing archives for every point. Preserve failed runs separately.
- Inside `workload`, set `platform` to `desktop` or `duo`, `device` to the actual machine or `Surface Duo 2`, and `feature` to `diffuse` or `combined`. Supply `cpu`, `gpu`, `os`, `driver`, `display`, `raster`, `display_mode`, `timing_boundary`, `preparation`, `seed`, `exposure`, `aa`, `upscaling`, `warmup` (at least 32 ticks) and a numeric `black_tolerance` agreed in advance. State units and conventions. Use canonical source fingerprints for `scene_sha256`, `assets_sha256`, `trajectory_sha256`, `lighting_sha256`, `shadows_sha256`, `material_response_sha256`, `post_sha256`, `streaming_sha256` and `reference_protocol_sha256`. Freeze animation, jitter, units, masks and feature exclusions within these inputs. The trajectory includes the deterministic simulation sequence, including cuts and returns.

## Timing ZIP

Use one CSV per block named `ROUTE-TRIAL-SLOT-MODE.csv` at ZIP root. Number trials and slots from zero. Include at least three complete trials on both `tour` and `idle`. Start each route with `original`, `off`, optional `lookup`, `shared` and optional `glossy`, then run the reverse order. Reverse the starting order on odd trials. Original uses the unchanged shipping profile. Off includes all new baseline requirements with diffuse disabled. Shared is fully updating diffuse. Glossy adds its own work to diffuse. Provide identical simulation ticks, measured lengths and sequence origins across arms. The first line has this form, followed by the CSV header and at least 120 measurements.

```text
# mode=off route=tour size=1280x720 raster=1280x720 elapsed_ns=TOTAL timestamp_ns=PERIOD bits=BITS gpu=GPU NAME
tick,ns,sequence,gpu_ns,dropped
```

Use actual integer nanoseconds for `ns`, `gpu_ns` and TOTAL. PERIOD is the timestamp period in ns. BITS is the number of valid bits. Keep uninterrupted sequences and record dropped frames. Incomplete blocks, drops, invalid timestamps and mismatched totals invalidate the short comparison. Retain the source trace and investigate any rejected run. CPU and GPU statistics are separate. Additional columns can carry submission, pacing, display and pass evidence.

## Quality CSV and interpretation

Use this exact header for the matching tour arm, with finite nonnegative linear RGB and predeclared weights. Each tuple of tick, view, region and sample must be unique. Submit the same independent reference even for missing output. Use `supported=0` with numeric estimate fields for missing estimates. The scorer charges them as black and reports lost coverage.

```text
tick,view,region,sample,weight,rr,rg,rb,er,eg,eb,supported
```

The scorer uses linear Rec.709 luminance, weighted absolute luminance error divided by reference energy, brightness ratio, separated deficit and excess, absolute residuals for zero reference energy, RGB mean absolute error and worst luminance error. It reports each view and region separately. Keep sealed masks in separate black groups. The generic screen uses 95â€“105% brightness for nonzero views. For measured points meeting this screen, declared black tolerance and full support, each curve chooses the best available maximum per-view relative error within a time bound or the lowest time within an error bound. Time axes include incremental cost against original and whole-game cost. Missing settings yield null. Points between measured settings are never inferred. The 15% error tripwire and visual scores must be reviewed separately.

A numeric curve leaves production qualification unmeasured. The tool does not score unseen-trajectory custody, noisy or depth-limited reference bias, temporal quality, first-frame response, sustained pacing, baseline parity, peak residency, power, artist review or glossy targets. Require those separately before any production claim. Use the test fixtures only for parser regression.

## Independent gate review of the 853204c7b recovery workspace

Reviewed 2026-12-23. This review identifies the specific tested evidence and does not replace [CURRENT](../../../../docs/research/gi/CURRENT.md). The target phone is the Surface Duo 2. Keep the [architecture](../../../../docs/research/gi/ARCHITECTURE.md) and [exit conditions](../../../../docs/research/gi/ROADMAP.md) in scope across each recovery.

| Gate | Evidence and limit |
|---|---|
| P1 | The [runtime atlas](../../publish.py) and retained incident links fit the surface-based direction. The diagnostic relies on one view, known fixed geometry, selected lights and specialized materials. The [white input replay](../../../../docs/research/gi/p1/white-pixels.json) repeats the three mobile ticks. Earlier [lookup evidence](../../../../docs/research/gi/p1/parity.md) shows why this sample count can miss instability. The [point shadow](../../../../docs/research/gi/p1/point.md) is a distinct trial. Establish the same working game with stock and Studio materials, clean visual controls, authoring and lifecycle checks, mobile pacing, a peak ledger and the first integrated phone endurance run. Combining unrelated successful screens cannot establish this exit. |
| P2 | [Guided CPU propagation](../multibounce/README.md) reduced the aperture error and retained higher-order energy. Confirm persistent gameplay for multiple rooms, hidden donors, sun, emission, cuts, relighting residuals and exact versus fresh control at comparable cost. |
| P3 | [Dynamic snapshots](../../../../src/rendering/gi/incident/dynamic.go) can reuse two states. The cap omits construction scratch, caller inputs and presentation resources. A two-state opaque rebuild cannot establish selective repair under deformation and material changes, confidence-aware history or disocclusion recovery. |
| P4 | The Gallery's static map cannot establish streamed world behavior. Require eviction and refill under mixed load, hard total peak accounting and repeated uninterrupted 30-minute trials of the qualifying game per arm on desktop and phone. |
| P5 | Fixed shader overrides retain the existing editable material assets for a controlled test. They do not demonstrate general runtime graph editability, tier and fallback controls or separately qualified glossy transport. Glossy targets still need evidence and owner review. |
| P6 | Both external claims remain unsupported. This short scoring path cannot replace held-out playable comparisons, quality review, power and sustained evidence. |

The local inventory checked the project workspace, Afterlight projects, ordinary installation metadata, registered Unreal engine locations, standard editor directories and executable lookup. One registered custom Unreal Editor 5.4.3 binary was present. No matched Gallery project or current comparator build was identified in that scope. A launcher installation alone establishes no renderer capability. Neither a Unity nor Unreal comparison was run. Recheck the actual device profile, feature support, renderer baseline and launch configuration with the [comparison notes](../../../../docs/research/gi/PRIOR_ART.md) before evaluating a new submission.
