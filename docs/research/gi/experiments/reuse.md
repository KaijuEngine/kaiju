# Verified path reuse

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Acceptance](../ACCEPTANCE.md) · [Previous decision](response.md)

**Decision — stop sparse final-value reuse.** Four designs and two budgets fail independently on transport variance, visible coverage and mobile display. Keep the controls and the existing production defaults. Test finite-area integration before dynamic overlays.

Base 2baa4c683. Can verified light paths serve the actual receiving geometry within foreground mobile budgets? Hold E28 and keep production defaults unchanged.

## Contract before results

All [fixed gates](split.md#predeclared-qualification) and [response guards](response.md#contract-before-measurement) apply simultaneously. First measure foreground costs of actual hits, direct shadows, visibility and sparse display. Use Nocturne, 32 warm, three 120-frame runs and four workers. Separate moving lamp, orbit, first stop, cold including scene extraction, edits, full rebuilds and upload. Require ≤1.5 ms moving solve, ≤.2 ms static and ≤3 ms incremental mobile frame. Use a disjoint 32×18 reference and the held-out rooms, two new Nocturne views and the pleats. Require ≤15% normalized spatial error on each settled view and 95–105% total, first and later energy. Keep closed-room and near-divider tests, jumps, hidden reflectors and rapid cuts. Misses count black. Report exact-hit and display losses separately. Charge hidden and visible paths, verification, discarded support, knot refresh, memory, initialization and interpolation. Compare equal path origins and measured costs. Predefine independent sample sensitivity to establish the quality ceiling. Change estimator if required checks or samples cannot fit.

## Investigation log

- Coordinator owns foreground calibration, independent actual-hit sampling, hidden and camera hit distribution, lookup, integrated raster, analysis and decision. Reconnection and Knot investigators own independent verified estimators. A third investigator owns exact-hit sensitivity and adversarial visibility. Code in [meshgi](../../../../src/integration_testing/gilab/meshgi), tools/gi-probe and the two PowerShell runners. Output under $env:TEMP/kaiju-gi-reuse. Use one workload per device.
- Foreground preflight measured .369 ms for 448 changing primary rays, 1.044 ms for 2,048 hemispheres, .760 ms for 2,048 direct candidates and .886 ms for 2,048 segment queries. The earlier retained texture lookup was around the timing noise floor on orbit. Budget one independent five-bounce origin per real sample and use sixteen as the stress control. Use a 28 × 16 grid distinct from all reference grids, plus up to 96 stable oriented hidden hits. Keep independent and shared directions paired. The prior [foreground rendering measurement](response.md#fused-foreground-raster) leaves little room for interprocess communication. Measure the same output with real fresh uploads. Run tools/gi-probe.ps1 and tools/gi-operators.ps1 with budget, controls, reuse, verify, stream and reverse speed groups.
- Desktop exact-hit tests at 16 paths still show 25–29% best total error on low and upper. The independent 256-walk stream on upper still misses the spatial gate. Add Bridge, a paired first-order mixture of lamp and receiver sampling with verified connections and Solo camera tails, counting extra lamp work. Also isolate lookup with high-sample transport at the actual sparse sites versus exact receivers. Reconnection investigator owns Bridge and verifier owns the ceiling. Compare real 720p foreground draws with four screen taps, actual pixel positions and a live table on both moving lights and camera orbits.
- Bridge HQ lowers exact low/upper error to 22.20/27.93% on desktop. High-count receiver intervention using 4,096 paths scores 2.49/3.32% at those exact hits. Applying the same estimator at the sparse locations gives 47.88/61.34%, with 30/90 and 24/94 unsupported. Check real per-pixel application on both GPUs with synchronized live Vulkan, then fused Android raster. Track differences between verified world lookup and fast screen filters. The coordinator owns coherent replay in rendering/offscreen, with the verifier coding the compute measurement. Neither display shortcut is eligible to inherit the world's visibility guarantees.
- Desktop Vulkan captures reproduce the CPU screen approximation to within 0.1% normalized luminance disagreement. This stencil covers more points yet Knot HQ still exceeds 51% error. Test a final allocation counterfactual on desktop. Spend 7,168 nominal visible path starts on 28×16 at 16, 56×32 at 4 or 112×64 at 1. Exclude sky, record hidden work separately, and also evaluate 1,024 paths per hit at each density. Score four screen taps with and without verification against the independent 32×18 primary, moving and opposite views. Keep offscreen paths. Check the fast display filter against a known sealed partition. This diagnostic cannot qualify the solver.
- At 112×64 the verified primary still loses 16.61% of reference energy to misses alone. On an isolated lit/dark pair at z = ±.1 with a wall at zero, the display stencil transports .29166666 across the wall. A receiver segment check returns 0 blocked and 1 lit. Render disjoint panels for the reference, Knot HQ and both high-count filters. The first Android draw passed the foreground and readback checks.

## What ran

The cache stores unit-receiver responses at actual intersections. Deterministic triangle-centroid pins on both sides of 48 faces provide a limited hidden pool. Paths can visit any off-camera surface, even if it has no pin. Refresh discovery and all paths on a changed camera, screen or geometry revision. An arbitrary query scans compatible hits of the same instance, takes the four closest by distance, plane offset and normal, and tests finite segments. No supported neighbor means black. Apply receiver albedo once. All variants expose orders one, two through five and one through four. Recover fifth by subtraction for diagnostics. The independent sums can leave roundoff on tiny fifth-only terms (down to order 10⁻⁷ normalized). Preserve the signed diagnostic with a 10⁻⁵ tolerance there. Emitted total must remain finite and nonnegative.

| Design | Mechanism | Costs and limits |
|---|---|---|
| Solo | Cache actual vertices of five-bounce cosine paths. Evaluate point-light visibility at every non-escape vertex. | Primary view has 360 visible and 96 pinned sites. 1,061 fresh hemisphere traces, 698 direct candidates at one path. |
| Swap | Partition position and orientation by median to at most 16 sites. Exchange entire path suffixes between pairs where both cross connections are visible. Use the expected Metropolis acceptance, capped at one, weighted by partner proposal probability. Keep the remainder on self. | Symmetric mixing conserves group weights. Include pair rejection, cross visibility and self terms. Escapes remain zero. Stop black paths early. |
| Knot | Swap with exact first term. Reuse four unit-power suffix responses on a tetrahedron in source space, .5 pitch and .1875 shift. Verify source-to-corner visibility, evaluate any blocked weight at the actual lamp. | Four slot replacements on a cold fill. Across one phone sweep, 48 refills, 480 corner checks, 48,984 direct candidates vs 83,760 for Swap. Peak 1,181 vs 698. |
| Bridge | Keep Solo's higher orders. For the first bounce combine paired camera proposals with shared isotropic lamp proposals. Weight both by camera area density divided by the sum of both densities. Verify the moving lamp's actual finite support. | 32 shifted light groups. Add 32 or 512 light rays per moving frame, plus finite connections. Over 120 lamp updates the two budgets required 22,508 and 307,523 extra segment tests. Random MIS weights do not guarantee a per-realization diffuse bound. |

Each HQ arm uses 16 paths per hit. Primary HQ has 16,650 fresh traces. Pair path indices and receiver sets across all arms. Count direct *candidates*, since some backfacing or blocked queries terminate early. [Build and cuts](reuse-cut.csv), [moving work](reuse-motion.csv) and [exact-hit work](reuse-work.csv) use different site sets. Rejection counts are per pair for Swap, plus blocked corners for Knot, and unsupported lamp proposals for Bridge. The latter's extra emission rays are in the summary's light_rays column. All four estimator families use existing TinyBVH SIMD traversal and scalar Go transport. No new assembly. Cost and error at exact sites rule out solving this with a faster arithmetic loop.

## Matched CPU measurements

[Android](reuse-android.csv) · [Desktop](reuse-desktop.csv) · [Reverse timing](reuse-repeat27.csv) · [Frame probes](reuse-quality27.csv)

Four Go workers on Windows build 26100 amd64 Ryzen 9 5950X and Samsung SM-F936U1 Android 16 arm64. Go 1.27.5. Nocturne GLB, 36,308 triangles, 14 instances. Desktop standalone, Android disposable foreground child, no game workload. Same trajectories and 32 warm, three trials of 120, median of means. p95 and p99 are medians of within-run percentiles. Windows CPU driver individual intervals can quantize to zero or about 1 ms. Prefer long-block means and high-resolution Vulkan timings. Orbit includes changed camera, lookup is separate. A tiny orbit for Fine reflects a view-independent representation. Temperatures and focus in [conditions](reuse-conditions.csv).

| Mode | Desktop light ms | Phone light ms | Reverse order ms | Phone orbit ms | Sweep error | Worst settled error | Peak CPU lighting MB |
|---|---:|---:|---:|---:|---:|---:|---:|
| Indexed E26 | 1.927 | 7.495 | — | 4.566 | 46.14% | 56.91% | 14.03 |
| Fine E27 | 2.602 | 6.144 | — | .001 | 17.93% | 41.13% | 10.96 |
| Solo | .146 | .602 | .616 | 2.937 | 117.09% | 166.12% | .214 |
| Swap | .134 | .593 | .631 | 4.303 | 115.38% | 166.12% | .311 |
| Knot | .108 | .460 | .448 | 5.765 | 115.68% | 192.65% | .364 |
| Bridge | .239 | .998 | .897 | 3.269 | 115.30% | 127.98% | .224 |
| Solo HQ | 2.086 | 7.498 | 7.351 | 34.766 | 78.57% | 91.38% | 1.68 |
| Swap HQ | 1.671 | 5.770 | 5.323 | 41.884 | 78.19% | 90.69% | 2.92 |
| Knot HQ | 1.099 | 3.664 | 3.578 | 53.455 | 78.31% | 91.58% | 3.76 |
| Bridge HQ | 2.746 | 9.878 | 9.017 | 34.992 | 75.92% | 76.07% | 1.72 |

Errors, orbit and storage above are from Android. Error is summed absolute indirect luminance difference divided by reference energy. It can exceed 100% when light is in the wrong place. The eight-position sweep and settled views use independent five-bounce reference walks, 1,024 per hit on 32×18. Return and jump are included. No hidden normalization or dropped misses. Fine is more accurate at less solve time than Solo HQ and Bridge HQ. Knot cuts relighting by 22% vs Swap on the phone, 36% for HQ, with worse camera cost. The small Solo/Swap ranking reverses on repeat. Neither speed nor the receiver gains justify shipping.

## Discriminating tests

1. [Actual hits](reuse-hit.csv) bypass interpolation. Paired Solo HQ → Swap HQ → Knot HQ → Bridge HQ scores 26.46 → 25.31 → 25.89 → 22.20% low and 30.35 → 30.32 → 28.63 → 27.93% upper on the phone. Bridge HQ recovers 99.78/92.45% of energy there. A separate nested random stream at 1/16/64/256/1024 paths gives low error 133.35/46.35/15.70/11.49/6.57%, upper 142.67/44.20/29.20/17.69/6.39%. These two 8,192-walk references have split sensitivities 2.07/2.70%. The first passing sampled prefix for both spatial tests is 1,024. This is a sensitivity study, no universal lower bound.
2. [High-count placement](reuse-ceiling.csv) tests 11 views. At 4,096 paired walks per point low and upper score 2.49/3.32% at actual hits, 47.88/61.34% through the sparse world cache. Unsupported points alone lose 28.71/56.72% of reference. Half-split disagreement after lookup is just 1.37/1.64%. At 1,024, the simple held room front is 3.93% sparse while the fluted front is 19.83%. A good result in one room does not generalize. [Live sparse placement](reuse-sparse.csv) changes both the samples and their neighborhoods.
3. [Density](reuse-alloc.csv) trades paths for locations. Hold nominal visible starts at 7,168 with one, four or sixteen times the sites and 16/4/1 paths. Actual starts differ with sky and extra pins. Verified four-tap primary error is 84.25/82.68/128.34%. At **1,024 paths per site** these become 72.64/51.39/26.06%. The final case already spends 5,922,816 visible starts plus 98,304 hidden. It passes reverse at 7.00% while missing moved at 26.67%. Even dropping segment tests gives 17.44/18.21% primary/moved and permits the demonstrated leak. These are offline interventions, with no claim of interactive speed.

## Rendered evidence

![Reference and path filter comparison](reuse-panels.png)

Same exposure, lamp frame 29 and 320×180 ray grid. **Top left** shows 1,024 independent walks per pixel. **Top right** applies the four-tap Knot HQ display filter on CPU. **Bottom left** gives each sparse slot 4,096 paired walks from a separate stream. **Bottom right** adds geometric segment checks to that high-count result. Look at the noisy floor and then the missing areas on the figures. These are diagnostic renders. See actual synchronized framebuffer measurements below.

### Phone raster

[Timings](reuse-raster.csv) · [Inputs](reuse-raster-build.csv) · [Readback](reuse-raster-quality.csv) · [Parity](reuse-raster-parity.csv)

Focused activity on Adreno 730, EGL ES3 pbuffer. Same direct shader, mesh, depth and trajectory with GI off/on, reverse blocks in trial two. Use a 24,576-byte padded RGBA32F texture and 4,792,656-byte vertex stream. Interpolate four screen neighbors by instance, normal, distance, plane and bilinear weights. Solve, pack, pipe from the Go child, upload, draw and wait for completion. Include live camera rebuild on every orbit step. Direct is an unshadowed timing control. Readback and PNG encoding are outside timed blocks. No presentation.

| Mode | Live ms | Added light ms | Added orbit ms | Live p95 ms | Light 29 / 89 error | Reverse error |
|---|---:|---:|---:|---:|---:|---:|
| Solo | 12.06 | 8.54 | 11.55 | 14.29 | 99.53 / 111.37% | 105.62% |
| Knot | 10.46 | 7.68 | 13.40 | 13.21 | 98.17 / 105.83% | 95.00% |
| Bridge | 12.45 | 8.66 | 11.99 | 14.98 | 100.13 / 107.07% | 111.09% |
| Knot HQ | 17.91 | 14.99 | 48.08 | 28.29 | 51.72 / 60.37% | 33.48% |

Added time is the median of within-trial differences of means. p95 is for the full arm, not a difference of percentiles. Knot's median solve and pack is 2.21 ms in the live draw, 2.97 ms through upload, versus .46 ms for the isolated CPU solve. GPU work and scheduling matter. Do not subtract unmatched CPU runs. For Knot the separate load, solution, mesh preparation and GL initialization were 36.60, 4.37, 15.49 and 36.89 ms. This excludes APK and process startup, file handoff and first draw. The high-quality arm recovers 96.88% brightness in reverse with 33.48% spatial error. Quantized raster and CPU screen prediction differ by at most 1.64% there and at the two lamp positions.

### Vulkan

[Setup](reuse-gpusetup.csv) · [Trials](reuse-gpurun.csv) · [Quality](reuse-gpuquality.csv)

RTX 4070 desktop and foreground Android. A 720p primary G-buffer is constructed once with real hits. One mapped coherent storage buffer of 18,453,648 bytes holds static input, slots and linear half-float output. Live updates copy 21,520 bytes per step. Replay skips the CPU and upload entirely. Wait for each dispatch. Three 32+120 live and replay blocks plus two extra readbacks give 914 submissions per mode. Compare with the same CPU screen approximation. The fixed view excludes rebuilding the primary G-buffer and final shading. Full allocations, snapshots, host mirrors, GL driver and renderer memory cannot be charged as a single CPU cache.

| Mode | Desktop live ms | Android live ms | Android replay ms | Android live p95 ms |
|---|---:|---:|---:|---:|
| Solo | .284 | 16.39 | 10.52 | 18.47 |
| Knot | .232 | 15.15 | 12.48 | 17.89 |
| Bridge | .377 | 18.48 | 12.08 | 20.61 |
| Knot HQ | 1.238 | 22.60 | 10.66 | 30.25 |

The phone's Knot live median includes about 2.55 ms solve, .135 ms stage and copy, 12.52 ms submission through completion. Fixed hits required a separate 437 ms primary trace. Replay even without a solver costs over 10 ms here. All replay arms use the same shader. Variation across them cautions against ranking small differences. This experiment includes synchronization on host-visible memory. It does not isolate device execution, prove all Vulkan paths slow, or establish a mobile hardware lower bound. GPU vs matching CPU screen disagreement stayed below .15% on both devices. That agreement includes the filter's errors. All 16 phone runs completed in the foreground, battery readings 37.6–39.0 °C, reported thermal status zero at boundaries. The temporary package was removed.

## Qualification

| Gate | Finding |
|---|---|
| ≤.2 stationary, ≤1.5 moving Android solve | All stationary pass for new paths. All small variants pass isolated moving. All HQ miss. Knot .460 mean, .796 p95, .884 p99, 1.187 peak. First stop .003 ms. |
| ≥80% hemisphere reduction | All eight use zero new hemispheres for lamp motion vs 354.43 per Indexed update. Including emission, Bridge adds 32, HQ 512 and misses the combined gate. All use fewer hemispheres through warm step 32 than Indexed's 541,947. Against the initial 10,596 alone, HQ adds 6,054 before warm-up. At 354.43 saved per step that is 18 moving updates, ignoring E26 warm-up. Any camera change rebuilds everything. |
| Spatial, brightness, order terms | **All fail.** [Terms](reuse-terms.csv) show Knot HQ only 52.23% first and 54.06% later in gallery. Its high view is 38.32% first, 45.13% later. Every live configuration misses at least one new [disjoint view](reuse-disjoint.csv). |
| Hidden energy and cuts | All show positive hidden response in [paired rooms](reuse-blind.csv) and [direct intervention](reuse-donor.csv). [Simple rooms](reuse-held.csv) can look good. Best phone HQ worst fluted error 20.52%. Primary world lookup misses 170/474 with 1,833 segment queries. Arbitrary query cost 9.25–10.15 microseconds on phone. Knot single cut 6.28 ms and jump 1.98, HQ 48.72 and 16.08. |
| Visibility, nonnegative radiance, diffuse bound, blackout and RGB | [CPU audits](reuse-audit-summary.csv), [cycles](reuse-cycle.csv) and [near-wall tests](reuse-divider.csv) show no new solver closure leaks or sampled bound violations. Same-side controls lit at least 23/60. Cavity ratios .978–1.039. RGB and black tests pass. The fast display stencil **fails** the isolated connectivity counterexample. No production guarantee. |
| First frame, recovery by four | Changes immediately and holds the new value. All eight have zero fourth-frame residual to their own settled result. Phone first projection .34–1.23. Best jump error still 74.24% vs reference at step four. Absolute convergence fails. |
| Retained lighting and maintenance | CPU caches pass 16 MB, 0.21–3.76 MB peak. [Rebuilds](reuse-stream.csv) match fresh solutions within 10⁻⁵. Phone scene storage 6,101,560 bytes. Sampled build heap upper estimate reaches 19.24 MB. Knot edited pleats rebuild 8.65 ms, screen 5.40 ms. A sweep allocates about 173–223 kB across 120 steps. Full device working set unqualified. |
| Total cost and production | 3 ms incremental mobile and 5 ms p95 objective missed by measured paths. Complete desktop frame, stationary draw, 30-minute endurance, frame pacing, power, 2020 hardware and matched Unity/Unreal comparisons unmeasured. GPU and raster controls cover the independent, fastest small, bidirectional and detailed hybrid cases. Swap and other HQ modes already fail before display. No moving geometry overlay or game integration. Frozen generation one remains analytical only. |

## Next decision

Change the estimator. A lamp illuminates a *patch* of a wall. A receiver sees some fraction of its projected area. Test integrating the illuminated footprints directly at the receiving point. Begin with independent, high-quality outgoing radiance on finite areas. Compare analytic polygon solid angles clipped to the visible hemisphere, directional integration with nearest-visible depth and a sampled area control. Measure partial visibility and overlap on thin dividers, disconnected rooms, pleats, low and upper views. Include a uniform enclosure, off-camera reflectors and a newly revealed view. This differs from the rejected triangle-centroid scatter in the [fixed layer](fixed-layer.md).

First determine whether the **first term** can pass the 15% spatial and 95–105% energy guards at a measured affordable number of projected regions and visibility checks. Report the oracle donor cost separately. Reject if that fails even with ideal donors. If it passes, remove the oracle, evaluate all five orders, live edits, camera motion and fused foreground rendering under the same gates. Do not enable E28 until one fixed design qualifies. No additional sampling schedule, temporal smoothing or assembly pass can restore the absent surface support by itself.

## Reproduce

PowerShell from repository root. Use an empty destination. Requires Go 1.27.5, glslc, Python 3.10+, JDK with jar and keytool, Android SDK platform android-37.0 and build-tools 36.0.0. Desktop uses default builds with gisplit for Vulkan. All Android tests use gisplit, arm64, CGO disabled. Each phone run builds a temporary no-permission package, requires foreground completion, captures only its own output and uninstalls it. Use one timing workload per device. Raw traces, analyzer, sources and draws in %TEMP%/kaiju-gi-reuse/verified-reuse.zip are disposable. Regenerate from 2baa4c683 with the accompanying research changes. The durable CSVs here are the generated files prefixed reuse-, with both-device tables concatenated desktop then Android with a leading device column. The per-device summaries are reuse.csv. No shipping renderer setting or game content changes.

```powershell
$out="$env:TEMP/kaiju-gi-reuse-new"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$main='solo,swap,knot,solohq,swaphq,knothq'
$combo='bridge,bridgehq'
$draw='solo,knot,bridge,knothq'
$controls='indexed,fine'
$groups=@(
    "budget solo budget","controls $controls fixed","trial $main reuse",
    "verify $main verify","stream $main stream","combo $combo reuse",
    "check $combo verify","replace $combo stream","recheck bridgehq,bridge speed",
    "repeat knothq,swaphq,solohq,knot,swap,solo speed","blind $controls blind"
)
foreach($job in $groups+@("ceiling solo pathceiling","allocation solo allocation","vk $draw pathgpu")){
    $name,$modes,$suite=$job.Split(' ')
    & ./tools/gi-operators.ps1 -Output $out -Name $name -Modes $modes -Suite $suite
}
foreach($job in $groups+@($draw.Split(',')|ForEach-Object {"draw-$_ $_ pathdisplay"})+@("vk $draw pathgpu")){
    $name,$modes,$suite=$job.Split(' ')
    & ./tools/gi-probe.ps1 -Adb $adb -Output $out -Name $name -Modes $modes -Suite $suite
}
$env:KAIJU_GI_BENCH_GLB=(Resolve-Path docs/examples/velvet/Content/models/Nocturne.glb).Path
Push-Location src/integration_testing/gilab/meshgi
python -B compare_reuse.py "$out/desktop" "$out/android"
$env:KAIJU_GI_27='1'
$env:KAIJU_GI_PANELS="$out/desktop/panels.png"
go test -count=1 -v -cpu=4 -run '^TestPath(Panels|StencilDivider)$' .
Pop-Location
Remove-Item Env:KAIJU_GI_27,Env:KAIJU_GI_PANELS,Env:KAIJU_GI_BENCH_GLB
```

Desktop measured budget, controls, trial, stream, verify, repeat, blind, combo, check, replace, recheck, ceiling, vk and allocation. An earlier verify without sparse pairs was superseded. The phone used the listed order. The two devices can overlap. The CPU screen prediction helper was generalized for the density and panel tests during measurement. The shader, the live timings and the direct readback scores are independent of this helper. Last-digit rounding in its diagnostic prediction may change. Run [regressions](../BENCHMARKS.md) from src/integration_testing/gilab with the measurement flags unset. Use go test -count=1 ./... ../../tinybvh/... ../../rendering/offscreen, vet, purego, F64 and gisplit, race -cpu=4, the editor-tag TestGITexture integration and KAIJU_TEST_VULKAN=1 offscreen readback. See checks.txt in the archive for the exact matrix.
