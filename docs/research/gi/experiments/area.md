# Integrated finite-area transport

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Acceptance](../ACCEPTANCE.md) · [Prior decision](reuse.md#next-decision)

**Decision — end per-receiver integration as the live mobile architecture.** Guarded sharing resolves the first bounce accurately on both machines. Construction and moving shadows exceed budget independently. Keep Tight as a control. See [next decision](#next-decision).

Base 6dada7857. Can a bounded visible footprint integral at an arbitrary receiver replace sparse lighting interpolation? Keep E28 and production defaults unchanged.

## Decision contract before measurement

First falsify the first reflected term with **exact direct radiance at the donor** including a real lamp shadow ray when required. Test against an independent cosine integral. Compare to the same geometry with frozen front/back area averages. Include a uniform-radiance control, partial occlusion, overlap, disconnected rooms and sealed divider with positive controls. Track area represented, negatives, RGB linearity, amplification, escapes, coverage and leakage. Never transfer unsupported energy to the remaining terms.

Require ≤15% normalized absolute spatial error and 95–105% brightness for the first term on every tested view, plus zero sealed leaks and no amplification on the uniform controls within 10⁻⁵. Use independent 32×18 Nocturne views, shifted 16×9 low/upper, pleats, hidden rooms, fluted geometry and light relocation. Use a second stream near thresholds. Compare area sampling with analytic integration, nearest-depth directional integration, and mixtures. Count radiance preparation, checks, regions, temporary and persistent storage separately. Measure the cost of answering just the 474 real primary hits on Android, four workers, 32 warm, three 120-frame blocks where feasible. The ≤1.5 ms moving solve and ≤3 ms entire GI frame are generous ceilings for this subset. Compare optimistic visibility-only costs as well. Static precomputation must charge build, edits, cuts and actual illumination updates. If a competitive estimator passes this necessary test, remove the oracle and apply **all** [fixed gates](reuse.md#contract-before-results) to five orders including live motion, cuts, rendered display and foreground costs. Otherwise establish a numerical reason for redirecting before extending it.

## Investigation log

- Coordinator owns the shared oriented surface field, flux-weighted area control, mixture, independent reference, integration, cost measurement and decision. Polygon investigator owns horizon-clipped form factors and hierarchical gathering. Direction investigator owns projected directional bins and focused sampling. Independent verifier owns analytic occlusion, energy and divider cases. Source in [meshgi](../../../../src/integration_testing/gilab/meshgi), runners tools/gi-operators.ps1 and tools/gi-probe.ps1, logs in $env:TEMP/kaiju-gi-area. One timer per device.
- [Previous calibration](reuse-budget.csv) on the same phone measured 1.044 ms for 2,048 changing directions, .760 ms for 2,048 direct candidates and .886 ms for 2,048 segment queries. At 474 surface hits a few visibility operations per receiver already challenge the solve budget. Start with four samples or eight hierarchy proposals and measure much higher budgets separately.
- Android exact query-only medians for Area/Dir/Focus/Mix four taps 1.05/1.39/1.37/1.26 ms per 474 receivers. Poly8 4.93 ms. All fail the initial desktop quality test on every view at those counts. With exact donors the mixed proposal at 256 meets both scalar thresholds in 17/17 desktop views. Check a second 8,192-ray reference and increase the donor average from 16 to 128 taps. In the first stream even a perfect selection of the top 16 individual contributing triangles captures only 67% of gallery energy. Do not infer a bound on clusters.
- Test an alternative to repeating visibility. Hold **only** the queried receivers fixed, compile immutable projected disk visibility on true geometry, aggregate observed subtriangle hits by face, side and extent, relight through real shadow checks on CPU or cooperative Vulkan. Include the unshared limit. This is the best-case stationary-camera diagnostic before considering any interpolation. No ground-truth contributions or reference directions enter the table. Count view and mesh replacement, table bytes, donor count, live and replay cost. Direction investigator owns area_table.go, verifier owns area.comp and area_gpu_test.go, coordinator owns layout selection, CPU runs, quality and controls. Run exhaustive polygon enumeration on a fixed random 48-hit subset with a fresh 16,384-direction reference to isolate hierarchy losses.
- Desktop caching at .5 or .125 world units passes 17/17 photometric views with 1,024 bins but leaks across a bisected continuous face. Even when every initial ray is valid, a new representative hit changes visibility. Add guarded merging. Verify every altered endpoint against the mean above the surface and keep a private donor on failure. Use the same quality, cost and wall checks. Measure GPU shadow removal by substituting an offline **exact mask for each of 120 lamp positions**, separately billing construction and memory. This uses advance knowledge and is solely a diagnostic to separate moving shadow cost from transfer. No promotion of baked paths or trajectory data.
- Guarding removes the divider leak on desktop. Independent 8,192-direction checks use all 17 cameras/lights plus eight sampled updates from the moving lamp and an exact return. Run all guarded pitches and unpooled rows. Add separate 256×144 offline renders to show the effect of 4, 256 and 1,024 samples. First Android GPU median for the guarded .5 layout 9.14 ms. The offline exact mask still takes 2.18 ms, before nearly 1.2 seconds to precompute 120 lights. Reverse the GPU order to check for thermal and clock effects and run repeated Mix256 measurements.
- First GPU tests and guarded cells complete on both devices. Guard .5 gives zero leaks and worst errors 14.94% desktop, 15.77% phone. Tight .125 gives zero leaks and 14.62/14.80% but costs 35.93 ms CPU on phone. Run a 16,384-direction common-stream material intervention with all 144 primary hits identical to quantify hidden light. Independent motion checks and baseline regression passed, verifying final additions and reverse order.

## What the experiment measures

One diffuse reflection, no camera interpolation. At each surface hit integrate incoming radiance times projected solid angle divided by π, then multiply by that receiver's albedo once. A miss or blocked segment is black. "Exact" evaluates the lamp with geometry at the actual donor, without a fitted response. "Face" replaces the donor by an oriented per-triangle constant from 16 uniform area samples per side. Area, Mix and Poly use the face field as a proposal even in exact mode. Dir and Focus can work without that field. No fit uses reference samples.

- **Area** stratifies over all triangles by area times emitted luminance with a 2% area floor. **Mix** assigns half the proposals to cosine directions at the receiver and uses balance weights in area measure. A small bright triangle and a large nearby diffuse wall have very different importance to these proposals.
- **Dir** integrates sectors on a projected hemisphere with nearest-hit visibility. **Focus** changes their widths around the lamp and integrates their actual mass. **Poly** selects from a surface hierarchy, clips triangles at the horizon, integrates their projected solid angles and samples visibility within each selection. **Full** removes hierarchy selection and visits all faces. Its budget parameter controls subdivision of large contributions. Neither polygon implementation analytically solves arbitrary occlusion. Count actual traces and taps, especially for Full.
- Hold Nocturne at 36,308 triangles, 14 instances. Six 32×18 camera/light cases include a jump and turn. Two shifted 16×9 views plus three each in the pleated room, hidden room and fluted scene bring the total to 17. Ignore primary sky pixels. A black estimate on a valid surface counts fully. Reference = independent rejection samples on the projected disk, 4,096 per hit, 8,192 on the second stream and 16,384 on the seeded random subset of 48 per view. Report sum absolute luminance error divided by reference sum and total brightness ratio. The half-stream discrepancy measures reference sensitivity. It reaches 6.92% across the main suite. Keep both stream outcomes near the threshold.
- Windows build 26100, Ryzen 9 5950X, RTX 4070. Android 16 arm64 SM-F936U1, Adreno 730. Go 1.27.5, four workers, existing TinyBVH SIMD paths. No new assembly. Three runs of 32 warm then 120 measured operations with synchronized GPU completion. Median of run means, median within-run p95 and p99, maximum peak. Single-shot query timings from the quality suite have no warm-up. Phone runs use a focused activity with an offscreen child. No game contention, display, sustained power result or 2020 phone claim.

## Estimator comparison

[Desktop](area-desktop.csv) · [Android](area-android.csv) · [Timings](area-rates.csv) · [Analytic controls](area-controls.csv) · [Donor isolation](area-oracle.csv) · [Gallery work](area-work.csv)

| Exact sampled donor | Desktop views meeting both thresholds | Desktop worst error | Desktop / Android query ms |
|---|---:|---:|---:|
| Area 4 | 0/17 | 697.23% | .497 / 1.053 |
| Dir 4 | 0/17 | 174.06% | .653 / 1.391 |
| Focus 4 | 0/17 | 95.47% | .658 / 1.373 |
| Mix 4 | 0/17 | 99.95% | .581 / 1.258 |
| Poly 8 | 0/17 | 130.75% | 2.734 / 4.929 |
| Dir 16 | 1/17 | 79.02% | 2.563 / 5.234 |
| Mix 16 | 0/17 | 61.83% | 2.200 / 4.140 |
| Mix 256 | 17/17 | 12.57% | 32.285 / 103.119 |
| Dir 1024 | 17/17 | 13.85% | 154.52 / 279.58 single |
| Focus 1024 | 17/17 | 11.04% | 172.31 / 278.99 single |

Query-only means repeatedly answer 474 fixed gallery hits. Fields, distributions, movement, screen shading, later orders and history are excluded. The 16-tap-per-side field alone costs 104–110 ms in the initial desktop gallery shots and 196 ms in the first phone speed trial, for 1,161,856 direct evaluations. The 256-tap mixture still needs 60,672 hemisphere traces, about 40,960 tested segments and 31,206 direct evaluations per primary query set. A direct evaluation can reject a back-facing point without a shadow ray. The new reference stream gives Mix256 11.60% worst error, Dir1024 12.28% and Focus1024 9.18%. At 256, Dir and Focus still miss. The directional scramble hashes the exact hit barycentrics. Small CPU rounding differences can select different rays, especially at low counts. The phone and desktop scores need independent checks. The desktop scores were identical before and after the table refactor on the repeated second stream.

**The brightness constraint matters even when the averages look good.** On the analytic fixtures Mix256 exceeds the per-channel diffuse ceiling by .02461 and changes the rescaled answer by .00609. Its proposal distribution changes with RGB power. Poly512 also violates the bound. Dir1024, Focus1024 and Full512 stay within tolerance. Controls use 48 sites on each of ten cases including overlapping and swapped colored layers, analytic partial coverage, blackout, positive and sealed controls. See [audit implementation](../../../../src/integration_testing/gilab/meshgi/area_audit_test.go).

On the independent 48-hit subset Full512 passes 17/17 on both devices with worst error 5.93% desktop and 6.42% phone. It takes 1,373,803 nearest-hit queries for those 48 gallery points alone (2.03 s desktop, 3.96 s Android, single observations). The hierarchy loses this accuracy. Poly512 misses eight full views on desktop. Using triangle averages with Full fails all 17 subset cases. Even evaluating the face field at the *reference* hits gives 78.86% gallery brightness, 22.68% error. With 128 samples per side and a new reference, 78.96% and 22.01%. The problem is variation within triangles. Perfect hindsight about the top 16 contributing triangles per hit captures only 67.16% of total gallery signal (65.11% on the second stream). This statistic cannot rule out clusters or shared area integrals.

![First indirect term in Nocturne](area.png)

Top left is the independent 2,048-direction reference. Top right is Dir4. Bottom left is Mix256. Bottom right is guarded 1,024-bin pooling at .5 world units. Separate 256×144 view at light step 29, same exposure and gamma, no filtering. This offline illustration groups consecutive hits into batches of at most 474, so pooling differs from the sparse benchmark. The phone solve excludes drawing this image.

## Can precomputation rescue the accurate integral?

Compile the visible disk bins once, preserving zero for escape. Unpooled, there are 485,376 links to 168,705 valid endpoints. Merge hits within a triangle, side and bounded barycentric cell. Use their mean position and albedo, then compute fresh direct lighting once per distinct endpoint. Guarded pooling tests the offset segment from each original hit to the mean and restores the original if blocked. This is a connectivity check. It cannot guarantee the same visibility from the receiver or lamp. Fixed screen, camera, geometry and materials only. Changing the mesh revision rejects replay. A changed view or screen needs new rows. The CPU quality tests rebuild at each view. On GPU the gallery table remains resident. Three Vulkan passes advance the lamp, solve direct lighting over unique sites and reduce 64 lanes per receiving hit. A single mapped buffer includes the software BVH. At frames 29 and 89 the maximum absolute CPU/GPU channel difference across measured configurations stays below 4×10⁻⁷. This checks implementation agreement at two frames, with the full 17-view accuracy evaluated on CPU.

| Layout | Bins | Pitch | Worst error desktop / phone | Phone dark-side hits lit / 360 | Phone CPU ms | Desktop Vulkan ms | Android Vulkan ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| Tiny | 16 | .5 | 79.25 / 68.44% | 20 | .786 | .123 | 1.124 |
| Coarse | 1024 | whole triangle | 145.76 / 145.66% | 360 | 2.973 | .132 | 6.571 |
| Mid | 256 | .125 | 23.48 / 24.68% | 76 | 11.542 | .136 | 10.334 |
| Medium | 1024 | .5 | 14.91 / 15.79% | 360 | 12.209 | .138 | 10.919 |
| Fine | 1024 | .125 | 14.62 / 14.80% | 284 | 35.465 | .184 | 12.963 |
| Wide guarded | 1024 | 1 | 15.91 / 16.36% | 0 | 6.176 | .128 | 6.142 / 8.983 |
| Guard | 1024 | .5 | 14.94 / 15.77% | 0 | 12.447 | .143 | 9.138 / 8.097 |
| Tight guarded | 1024 | .125 | 14.62 / 14.80% | 0 | 35.928 | .190 | 12.344 / 9.226 |
| Unique | 1024 | none | 13.85 / 13.91% | 0 | 73.167 | .241 | 20.451 |

Two Android GPU values denote the original and reverse orders. Tight costs 6.15–8.23× the moving solve ceiling. Its Android p95 is 11.01–14.95 ms, p99 11.35–15.43 and worst observed 22.36 ms. Guard is borderline on accuracy. With 8,192 reference directions its worst is 13.23% desktop and 13.24% Android. Tight reaches 13.18% and 12.75% respectively. All four motion layouts pass eight sampled moving steps and reproduce their initial output bit for bit on return. Tight's worst sampled lamp error is 7.51% or less. The strongest independent control changes a hidden wall behind the camera without changing any of 144 hits. Using identical random numbers for lit and black references, Tight recovers 99.47% of the **difference** on desktop with 2.03% spatial error. Android recovers 99.75% with 2.03% spatial error.

A continuous mesh crosses the sealed partition. A shared endpoint can move light through a wall. Two divider types, 60 receivers per side and three lamp positions including return expose the failure. Guarded merging eliminates every measured dark-side response while preserving a positive lit side. This is a useful correctness result even for an offline reference.

**Counterfactual visibility.** Give Guard the exact shadow bit for each donor and each of 120 future lamp positions. This costs 458,768 bytes and 772–1,198 ms on the phone to build for 3,440,640 candidates. The GPU still evaluates the lamp and gathers from these donors. It falls from 9.138 to 2.182 ms and 8.097 to 2.000 ms when reversed. Desktop falls from .143 to .068 ms. Visibility dominates the live implementation, but even free production of that mask leaves this particular replay over budget. Neither timing is a universal lower bound. A faster shadow test alone leaves per-view compilation untouched.

[Wall](area-wall.csv) · [Changed light](area-motion.csv) · [Hidden material](area-hidden.csv) · [CPU build](area-prep.csv) · [Cold](area-cold.csv) · [Vulkan startup](area-gpusetup.csv) · [Parity](area-gpuparity.csv) · [Mask](area-mask.csv) · [Phone conditions](area-conditions.csv)

## Qualification and disposition

- **First term only, conditional success.** Tight and Unique pass both brightness and spatial thresholds on both streams and devices with no demonstrated divider leak. Partial coverage, RGB and bound tests pass on their underlying Dir1024 integral. Same geometry, a stationary light and arbitrary new positions after a cut still require real receiver data. No dynamic-geometry qualification.
- **Latency fails.** Tight phone CPU build 533 ms, 132.46 MB cumulative build allocation, Vulkan path CPU compilation 471 ms in the initial GPU trial plus scene, BVH, packing and initialization. Desktop Vulkan compilation 194 ms. The relighting path skips all fresh hemisphere traces after compilation, but still evaluates 76,998 phone donor candidates every update. A replacement with 474 hits needs another 485,376 bins. Even granting zero solve cost, 471 ms would take 314 frames to amortize at 1.5 ms/frame. With the measured solve there is no break-even against the target. A static no-op, E26 trace savings over a moving camera and end-to-end first display remain unqualified.
- **Storage partial.** Tight CPU retained 9,073,284 bytes including output. Unique 17,510,328 exceeds the 16 MB target by itself. Phone Tight GPU buffer 8,117,980 including 2,464,496 BVH bytes. CPU scene separately 6,101,560. One packed host copy plus the mapped GPU buffer plus CPU table can coexist during setup. The two lighting copies excluding BVH plus retained table already exceed 20 MB. CPU allocations include 213,120 bytes per typical 120-step Tight block. Peak residency was not measured. No demonstrated full 16 MB solver or 32 MB working set.
- **Unmeasured gates stay open.** No single candidate clears the necessary first-order speed and accuracy test. Stop before constructing later orders, streaming, continuous orbit, cuts with live presentation, edits, stationary frame, stop and four-frame convergence, raster cost, production p95, sustained bandwidth, thermals and competitive qualification. The earlier [Knot comparison](reuse.md) measures a different five-order and display path. Its .460 ms cached relight also missed accuracy and camera costs. Do not divide these timings into a generation speedup. The analytical v1 control cannot load this GLB.
- **Reproducibility.** All 15 Android groups finished with foreground focus. Battery readings ranged from 36.5 to 38.8 °C, thermal status 0 at each start and end. Clocks were uncontrolled. The Mix256 phone observation in the first quality run was 59.47 ms versus 103.12 ms median in the later repeated blocks. Even the faster observation costs almost 40× the budget. All nine checks passed including vet, purego, F64, gisplit, race, editor-tag texture integration and the Vulkan offscreen test.

## Next decision

**Share visibility across surfaces before computing per-hit radiance.** A new table for every possible camera hit and individual shadow rays for every sample are independent bottlenecks. Compare a world-space sweep of parallel beams through ordered surface layers against rasterization from the light with hierarchical projected footprints and conservative local refinement. For the sweep, adjacent intersections along a beam exchange projected area once in both directions. Preserve orientation, partial coverage, escape and blocked energy. For the light-driven version, store where illumination actually lands and bound occluded footprints before distributing their power. Avoid one binary visibility decision for an entire patch. Both need explicit support for newly visible surfaces, thin occluders and indirect-only rooms.

First isolate spatial and angular error with exact donor lighting, then charge actual light visibility, local conflict resolution and all touched layers. Require a new camera to sample the same world data. Test with disjoint views, the hidden material intervention and a thin moving shadow. Record build, storage, covered area, guards, redraws, foreground time and the paired quality curve. Compare to Tight at true hits. If a candidate passes this screen, require all prior five-order gates and live display together. If shared visibility cannot handle arbitrary viewpoints within the mobile budget, reassess the runtime-only working set and the cost of a streamed precomputed representation explicitly before adding dynamics. Keep E28 on hold.

## Reproduce

Start at 6dada7857 with this milestone's source changes. Go 1.27.5, Python 3.10+, Vulkan glslc, JDK with jar and keytool, SDK android-37.0 and build-tools 36.0.0. Run from the repo root in PowerShell. Use an empty destination. Desktop default tags, gisplit for GPU and panels. Foreground Android uses gisplit. The phone runner installs its own temporary package and removes it after each group.

```powershell
$out="$env:TEMP/kaiju-gi-area"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$main='area4,dir4,focus4,mix4,poly8,area16,dir16,focus16,mix16,poly64,area64,dir64,focus64,mix64,area256,dir256,focus256,mix256,poly512,area1024,dir1024,focus1024,mix1024'
$low='area4,dir4,focus4,mix4,poly8,dir16,mix16'
$ref='dir256,focus256,mix256,dir1024,focus1024,mix1024'
$layouts='tiny,coarse,mid,medium,fine,unique'
$checks='wide,guard,tight'
$pair='wide,guard,tight,unique'
$jobs=@(
 "speed areacost $low"
 "audit areaaudit $main"
 "quality area $main"
 "choice areachoice full512,dir1024,mix1024,poly512"
 "gpu areagpu $layouts"
 "table areatable $layouts"
 "rate arearate $layouts"
 "extended areaaudit full512"
 "shield areagpu $checks,mask"
 "cells areatable $checks"
 "cost arearate $checks"
 "motion areamotion $pair"
 "reverse areagpu mask,tight,guard,wide"
 "high areacost mix256"
 "hidden areahidden $pair"
)
foreach($job in $jobs){
 $name,$suite,$modes=$job.Split(' ')
 ./tools/gi-probe.ps1 -Output $out -Adb $adb -Name $name -Suite $suite -Modes $modes
}
foreach($job in $jobs + @("second arearef $ref","rescore arearef $ref","panels areaimages guard")){
 $name,$suite,$modes=$job.Split(' ')
 if($name -eq 'shield'){$name='premask'}
 elseif($name -eq 'reverse'){$name='shield'}
 ./tools/gi-operators.ps1 -Output $out -Name $name -Suite $suite -Modes $modes
}
python -B src/integration_testing/gilab/meshgi/compare_area.py "$out/desktop" "$out/android" --publish "$out/record"
```

The original desktop second run preceded gpu and rescore followed cost. Shield ran again in reverse after rescore, then motion, panels, high and hidden. Premask was the first desktop shield run before logging mask construction. The early gpu group predates mask support, hence an extra eight header bytes in a fresh run and a visibility mode branch. The results include all original trials. The two machines may run concurrently. Keep one timed workload per device. See the [benchmark protocol](../BENCHMARKS.md). Individual field, score, table, timing, allocation, wall, mask, parity and intervention CSVs regenerate beside their logs. The record directory contains the compact tables and the diagnostic image used here. Raw archive $env:TEMP/kaiju-gi-area/integrated-area.zip includes the inputs to the analyzer, source snapshot, device conditions, checks.txt and regeneration utility. Use the committed base for engine dependencies and scene data.
