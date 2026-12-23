# Compact regional response and streaming

[Decision](#results) · [Next assignment](#next-decision) · [Mission](../MISSION.md) · [Acceptance](../ACCEPTANCE.md) · [Roadmap](../ROADMAP.md) · [Shared visibility](shared.md)

## Predeclared comparison

Base 5723c93b9. Hold E28. Can camera-independent, oriented surface records represent an entire volume of light positions? Compare continuous quantized local curves (continuous agent) against coarse source interpolation with sparse records (sparse agent). The verifier isolates the effect of lamp sampling at true receiver locations with packed RGB and no learned compression. Coordinator owns common training, spatial refinement, streaming and GPU display. The sparse investigator also implemented the empty-cache trace. Meshgi regional* files and both tools/gi scripts, captures under $env:TEMP/kaiju-gi-regional.

- Nocturne light box from (−3.6,.8,−3.4) to (3.6,2.8,1.6), including every standard move, jump and change of height. Use all triangle sides, 8×3×6 unit sources, budget 16 or 32 words per site. Withhold actual evaluation positions. Preserve albedo at the receiving hit. Separate angular accuracy, receiver location, source reconstruction and compression. Test the two codecs, uncompressed interpolation, higher precision, connected and disconnected support, sparse spatial refinement and a combined design. Challenge failures with an independent high-resolution reference.
- Preserve 17 views, motion and stationary return, hidden donors, near-wall positive and negative tests and partial shadows. Require normalized absolute luminance error ≤15% and energy 95–105% per view, finite nonnegative, RGB and bound residual ≤10⁻⁵, exact blackout and no divider leaks. No redistribution of blocked energy. Test real 720p Vulkan lookup and parity including camera cuts, return, cold, upload and eviction. Separate imported and empty operation. Charge indices, bytes and latency including geometry edits.
- Four workers and one timing workload per device. 32 warm and three 120-step timing blocks on desktop and foreground Android, cold and intentionally expensive interventions separate. Moving solve ≤1.5 ms, stationary ≤.2 ms, frame ≤3 ms phone, ≤16,000,000 lighting bytes, one-frame response and four-frame recovery. No change to fixed or production gates. A first-term survivor needs all five orders and live display. If even favorable residency fails, quantify why, test a material alternative and change direction before E28.

## Investigation log

Initial layout. Area-weighted 4-density subdivision produces 177,708 oriented sites. Including 8 bytes per triangle and 4 bytes per instance start, packed storage is 11,663,900 bytes for the 16-word record and 102,650,396 at 144. The initial source-only side result is 32% error. The extra Velvet study at z=.63 rejected a zero-signal case inside the prop on both devices. Preserve the failed verify logs and repeat as source at z=1.27 outside it. Running source then quality. Continuous stores an RGB scale plus a 3-bit index at each lamp. Sparse stores adaptive binary splits. The synthetic continuous ramp missed a 10% exploratory target. Keep the primary 15% contract unchanged. Next check real Vulkan 720p paging and empty runtime edits.

Both devices give 7/17 Curve16, 1/17 Tree16, 8/17 joint and 9/17 exact lamp at 128 directions. The verifier gives 10/10 gallery cases at true lamp and receiver, 2/10 at 8×3×6 and 8/10 even at 32×12×24. Challenge the joint spatial and lamp limit using a learned local RGB gain per fine location over a shared parent. Test both an ideal accurate parent (optimistic, billed separately) and compressed resident data against independent hits. Require connected support. Cost actual escape addresses for discontinuities. Recheck the difficult new Velvet views at higher accuracy. GPU testing the complete 16-direction atlas, full residency and a 256-page stream.

The phone built the full atlas (177,708 records, 16 directions, 366,346,080 donor direct evaluations) in 88.22 s. Full 720p initial upload 9.05 ms, stream priority held 79.62% of resident energy in 256 pages. Pixel decode took 11.55 ms moving. Challenge the cost with a two-pass dispatch over unique records and resolved pixels with the new path first. Keep 16-direction matched quality, report all copies. Windows wall clock had sub-millisecond quantization, so repeat with the platform high-resolution timer. On the higher-accuracy desktop verifier, grid width 32 still gives 110.8% on Velvet1 and 105.9% on the slit. Width 64 resolves both in that test.

Cold four-record phone refill costs 3.78 ms at 16 directions or 16.80 ms at 128 across 124 steps including discovery. Frame four misses 95.79% of reference light. The gain trial requires 197,368 private records to keep disconnected children apart, 26.94 MB in total before GPU copies. To check whether the cost is dominated by CPU address discovery and the framebuffer, add a final optimistic foreground GLES raster trial. Bake the address into a subdivided triangle stream and decode once per vertex using the 16-direction table. Pair direct and indirect raster, motion and orbit, inspect actual pixels. This deliberately omits the runtime segment guard. A cost result cannot qualify it for sealed rooms.

The staged Vulkan pass lowers foreground moving display from 11.07 to 6.05 ms (three 120-frame trials in the same run). No light step skipped, all five cut images agree with CPU within 0.054% normalized RGB discrepancy. Matched 16-direction quality fails all eight gallery views. Mandatory empty-operation, accuracy and storage gates are independently missed. Desktop import built in 33.68 s. The phone gain, near-wall and raster results follow below.

## Results

**Change direction.** Keep the staged decoder and explicit partition tests. Retire a separate 3D light-response table at every surface sample as the main mobile solution. There are independent accuracy, memory and empty-operation failures. The first reflection is the predeclared screening test for this decomposition. No five-order system or engine default was promoted.

[Comparison](regional-summary.csv) · [Per-view results](regional-sscore.csv) · [CPU refill](regional-rcold.csv) · [Vulkan timings](regional-rates.csv) · [Reproduction](#reproduction)

### What fits and what survives

A light at any point in the box blends eight surrounding unit-white responses. Multiply by the actual lamp spectrum and receiver material once. A face has two oriented charts. Each side has n² subtriangles, n = ceil(density × √area), at least one. The chart index is independent of the camera. Test the segment from the actual hit to the site with the existing normal offset. A rejected lookup contributes black. A triangle by itself is insufficient to prove visibility.

At density 4 this gives 177,708 sites for 36,308 triangles. For each site sample 144 lamp locations using the same projected-disk first hits and exact shadow queries. The RGB at the true lamp is an extra control and excluded from all fits. Test hits select addresses after chart construction. The controlled CPU sweeps evaluate only requested records. The Vulkan run actually builds every record on both machines. The held, pleated and fluted tests use separate fixed source boxes covering their lamps. [Layout](../../../../src/integration_testing/gilab/meshgi/regional.go) · [Sizes](regional-rcount.csv) · [Work](regional-rwork.csv).

- [Curve](../../../../src/integration_testing/gilab/meshgi/regional_continuous.go) preserves all knot addresses. At 16 words, each site has a peak RGB value, six scalar levels and 3 bits per lamp. All levels share one chromaticity. At 32 words it has 14 RGB centroids plus black. Both decode in linear light. The nonlinear synthetic ramp measured 10.98% and 5.40% knot error. The short version missed the investigator's initial 10% diagnostic expectation. Its unit test checks the 15% study target and a separate 1% integrated consistency condition.
- [Tree](../../../../src/integration_testing/gilab/meshgi/regional_sparse.go) partitions the source volume along the plane with the largest squared RGB error reduction. Leaves replace the coarser mean. A dark-support bitmap takes five words when needed. These sparse changes are economical in flat regions but average together important source variation. Joint selects the lower absolute RGB loss at the training knots only, plus one selector bit per site.
- The base address budget includes two uint32 values per triangle, instance starts and a short header. At 16 words this is 11.664 MB, at 32 words 23.037 MB. One packed word per knot would use 102.65 MB. The grid quality diagnostic grants floating-point values. These figures exclude query scratch, build arrays and duplicate GPU data. All MB here use decimal bytes.

| First term | Passes of 17, desktop / Android | Worst error, both | Brightness range | Desktop 512 directions, passes / worst |
|---|---:|---:|---:|---:|
| Site at actual lamp | 9 / 9 | 42.47% | 86–101% | 9 / 33.61% |
| Grid, no compression | 8 / 8 | 60.24% | 79–102% | 8 / 43.38% |
| Curve16 | 7 / 7 | 64.97% | 75–102% | 8 / 47.46% |
| Tree16 | 1 / 1 | 74.57% | 69–122% | 5 / 65.60% |
| Joint | 8 / 8 | 64.91% | 76–101% | 8 / 47.39% |
| Curve32 | 8 / 8 | 61.47% | 79–103% | 8 / 44.67% |
| Tree32 | 4 / 4 | 61.57% | 67–100% | 6 / 45.77% |

The first columns use 128 directions against an independent 4,096-sample reference. The last uses a separate 8,192-sample reference, so the difference includes reference noise. Guard16 also rejects blocked lamp stencils and ties Curve16 on the main views. No candidate passes any of ten sampled moving and returning light states. Curve16 peaks at 41.64% error, with exact aggregate return. Changing the hidden reflector recovers 97.16% of the signal at 15.77% spatial error. Curve32 gives 97.68% at 11.37%. [Hidden change](regional-rhidden.csv).

The [shared study](shared.md) used these same 17 fixtures and independent streams. Safe64 reached 17/17 with 14.25% worst desktop and 11.74% phone error, at 123.65 ms per phone relight and query of 474 hits. Tier16 and Basis16 reached 17/17 with 14.09% and 14.10% worst desktop error. Those paid for newly sampled, finely spaced source cells or assumed availability. Tier16's phone crossing took 858.42 ms at median. The new table removes crossings throughout the box by sacrificing source and spatial detail. The work units and retained regions differ. Frozen v1 has no mesh loader.

### Independent limits

[Source-only verifier](regional-rverify.csv) uses the actual receiver, 1,024 directions, direct queries and packed unit RGB. It computes only the needed knots at each resolution. No camera displacement, quantizer fit or stream misses enter this test. The extra Velvet pair changes the lamp across a prop in a shifted view. Exact lamp passes 10/10 on each device. At 8×3×6 knots only two pass, even with source subdivision on obstructed interpolation cells. At 16×6×12 and 32×12×24, eight pass. The latter passes the eight inherited views and misses both new ones. Refinement on obstruction cannot see every rapid change in a clear cell.

Repeat the new pair and center strip with 4,096 directions, a fresh 32,768-sample reference for the prop and independent analytic quadrature for the strip. Desktop Velvet1 at width 32 moves to 13.29% error but still receives 110.80% energy. Strip brightness reaches 105.89%. At width 64 all three pass, including phone errors 5.75%, 5.25% and 3.10%. This sensitivity test grants 64×24×48 = 73,728 possible source positions per receiver. A uniform RGB word per knot at 177,708 sites would take 52.41 GB. This is a size calculation for one layout, with no claim that every cell requires that resolution.

**Divider.** In the first attempt a lamp inside Velvet's bounds produced zero reference energy. The ratio was undefined. The separate [absolute test](regional-rblack.csv) keeps that position. The raw coarse grid lights all 105 dark receivers. Masking and refinement keep them black. Moving the extra test lamps to z=1.27 outside the prop supplies the positive controls.

In the [audit](regional-raudit.csv) an unpartitioned table lights all 480 dark observations per codec across eight wall clearances. Rejecting entire obstructed stencils also loses the lit side. Two source boxes ending .001 from the known divider with density-32 fallback for blocked surface connections keep Curve16's dark side black and pass all eight lit tests. At .015 receiver clearance, splitting alone still loses one whole lit side. Fallback recovers 60 receivers, reducing that side's error from 100% to 2.71% desktop. This uses known partition geometry and extra data. On the partial strip, raw Curve16 delivers 125.16% at center. Rejection blacks out the first and returning state. Blackout, RGB linearity and the strip's diffuse ceiling stay within tolerance. A bound on a peak permits substantial integrated bias.

### Spatial sharing and exceptions

[Hybrid test](../../../../src/integration_testing/gilab/meshgi/regional_hybrid_test.go) fits a positive RGB gain at each fine location from 12 predetermined source knots. A coarse parent supplies the changing lamp response. Density 2 parents and density 16 children give 100,028 and 1,830,548 records. One 4-byte gain per child and a Curve16 per parent would take 14.31 MB including both chart indices. Testing every child to parent segment finds 197,368 disconnected children on desktop and 197,358 on Android. The devices differ at ten connections, so the index is not bit-identical across platforms. Granting a private 64-byte record to each raises this to **26.94 MB**, even assuming the escape address fits the gain word. This is a storage model with exhaustive connection counts. Only addressed gains and their responses are evaluated. [Counts](regional-rgain.csv).

The high-quality parent control uses 1,024 directions. Even granting the true lamp at the parent, fitting the gain drops desktop coverage from 10 to 9 passing views. The encodable version using a 128-direction Curve16 parent passes 7 and peaks at 90.74% error. A 32×12×24 source grid with 1,024 directions at fine locations passes 14, worst 27.34%. Giving the fine site the actual lamp passes 13, worst 27.28%. Shadows and narrow triangles within a cell still matter. The sparse rescue variant chooses private responses when disconnected or if training error exceeds 10%. It needs replacements on 362 of 474 gallery hits, reaches 11/17 and still misses the high view by 27.93%. This rescue also grants the expensive fine source values. [Exceptions](regional-rescue.csv).


### What the phone displayed

Ryzen 9 5950X, RTX 4070, Windows build 26100 and Samsung SM-F936U1, Android 16 arm64, Adreno 730. Go 1.27.5 with four workers. The CPU uses existing SIMD TinyBVH kernels. No new assembly. All phone runs use the focused disposable activity. GPU timing includes submission and completion fences with one workload on each device. No game, swapchain or presentation. Means are medians of three 120-step means after 32 warm steps each. Tails are medians of within-block percentiles, peak is the largest observation. CPU builds, page changes and the empty-cache trace are separate single runs.

The [Vulkan test](../../../../src/integration_testing/gilab/meshgi/regional_gpu_test.go) constructs every 16-word curve with 16 projected directions per site. That costs 2,843,328 hemisphere traces and 366,346,080 donor direct evaluations, including fast rejections. Setup writes a 2,777-page file, syncs it and reads pages into a mapped buffer. Reads can hit the OS cache. Desktop builds took 34.14 / 34.07 seconds and phone builds 88.22 / 98.13 seconds. The second phone run spent 123 ms writing and syncing. [Build](regional-rbuild.csv) · [Allocation](regional-rsetup.csv).

Each 720p frame takes a real guarded address plus packed albedo per pixel. Full decodes eight weights for each accepted pixel. Stream keeps only the 256 pages with most pixel demand, retaining intersections and returning black on unavailable pages. Staged decodes each unique accepted site in one dispatch, then resolves each pixel from the resulting RGB in a second dispatch. In the opening image this reduces repeated blends from 689,318 to 7,501. Per frame the CPU checks the lamp stencil and updates the weights and power. No moving step skipped due to a blocked lamp. CPU versus GPU sum of absolute channel differences averaged over RGB and divided by CPU luminance stays below .054% over the captures. Every return reproduces the opening energy. [Cuts](regional-rcut.csv) · [Trials](regional-rgpu.csv) · [Summary](regional-rates.csv).

| Resident 720p, second run | Desktop mean ms | Phone mean ms | Phone p95 / p99 / peak ms |
|---|---:|---:|---:|
| Full stationary | .417 | 12.106 | 14.75 / 15.34 / 16.99 |
| Full moving | .422 | 11.069 | 14.04 / 14.50 / 15.97 |
| Stream stationary | .100 | 10.686 | 13.29 / 13.80 / 14.80 |
| Stream moving | .106 | 9.810 | 12.08 / 12.53 / 14.88 |
| Staged stationary | .347 | 5.943 | 7.77 / 9.41 / 10.33 |
| Staged moving | .388 | 6.055 | 7.80 / 9.08 / 11.42 |

The 45% phone reduction is a component result. All timings exclude finding the hits. The CPU moving setup itself took .090 ms in staged mode and timed blocks reported zero additional Go heap bytes on the phone. First run used a coarser Windows timer, then the platform high-resolution timer for steady blocks. Windows single-frame submillisecond observations can round to zero. The first phone full and streamed moving means were 11.55 and 9.86 ms. Do not rank noisy desktop differences. No timing at 16 directions demonstrates the 128-direction quality scores. The [matched test](regional-sscore.csv) uses the actual 16-direction construction, quantized receiver material and same source guards. It passes **0/8 gallery views**, including 52.0% primary error and 71.29% side error.

| Phone, streamed | Needed pages | Loaded / evicted | Page IO ms | Missing pixels | Resident energy retained |
|---|---:|---:|---:|---:|---:|
| Initial | 856 | 256 / 0 | 1.22 | 93,083 | 79.62% |
| Small move | 832 | 24 / 24 | .48 | 92,540 | 81.19% |
| Quarter turn | 491 | 143 / 143 | 1.01 | 11,983 | 98.04% |
| Reverse | 303 | 142 / 142 | .69 | 500 | 99.89% |
| Return | 856 | 168 / 168 | .82 | 93,083 | 79.62% |

Initial useful records occupy 480,064 bytes but their 856 scattered 4 KiB pages touch 3,506,176 bytes. Stream reloads 688,128 bytes on return. Full reads 11,374,592 bytes at startup in 7.19 ms on the second phone run. Both upload 7,372,800 bytes of hit data at each cut. Staged also sends four bytes per active address. These are payloads, with no physical bus counters. The full mapped allocation including input and output is 26,131,428 bytes, staged 28,974,756 and streamed 15,805,412. Even the smallest plus the 290,684-byte chart metadata exceeds 16 MB if charged together. The CPU harness adds a 73,728,000-byte hit buffer, an input copy, atlas, zero-initialized upload mirror, validation snapshots, geometry (6,101,560 bytes) and working arrays. This diagnostic exceeds production working memory. The second staged phone run spent 775–875 ms discovering primary rays and 469–510 ms classifying the images, then .77–1.89 ms uploading. It cannot sustain a moving camera.

| Android full residency | Android 256-page pool |
|---|---|
| ![Opening view](regional-full-0.png) | ![Opening view, missing records](regional-stream-0.png) |
| ![Reverse](regional-full-3.png) | ![Reverse with 256 pages](regional-stream-3.png) |

The coarse, faceted variation in the first reflection exists even with the full data. The missing patches on the right are on top of that error. No direct light or later bounce is shown.

### Empty runtime, edits and recovery

[Direct-address pool](../../../../src/integration_testing/gilab/meshgi/regional_runtime_test.go) starts empty and permits four new records per step in a fixed permutation of requested hits. A second run fills all requested reachable records synchronously. Both include discovery, addressing, receiver checks, fresh directions, lamp evaluation, fitting and lookup at sparse probes. They omit display and source guards. Results favor refill. Indexed CPU data and scratch use approximately 14.78 MB before scene, transient fitting and uploaded copies. [Storage](regional-rinit.csv) · [Every step](regional-rcold.csv) · [Reference checks](regional-rcheck.csv).

| Directions | Synchronous desktop / Android ms | Bounded desktop / Android mean ms | Phone p95 / peak ms | First synchronous error |
|---|---:|---:|---:|---:|
| 16 | 47.60 / 90.20 | 1.51 / 3.78 | 5.56 / 8.81 | 51.42% |
| 128 | 375.32 / 718.95 | 7.29 / 16.80 | 26.57 / 29.86 | 29.69% |

The initial 474 hits require 378 distinct records and lose 52 hits to the surface guard. At four records per frame this is at least 95 frames to populate even those reachable hits. The bounded trace responds in frame one with less than 0.5% of target brightness. At frame four it misses 95.79% of the reference energy through missing support. Four steps after the cut (31), absorbing shutter insertion (61) and removal (81), missing energy is 89.75%, 96.55% and 96.27% respectively. Geometry edits invalidate every resident record, so none survives incorrectly. After motion stops at 120, the 128-direction version rises from 39.84% brightness at 121 to only 43.78% at 124. Missing support remains 56.70%. There is no qualified amortization period.

### Fused Android raster

The [GLES control](../../../../tools/gi-probe/Raster.java) removes the CPU hit image and the per-pixel reconstruction buffer from a real moving view. Bake the two chart addresses into each triangle corner and select the correct side in the vertex shader. All three corners read the same unit response. Every draw has the current lamp and camera. The shader uses the current fixture's fixed-height relight and orbit ranges. It omits both the receiver-to-site segment test and source reachability. It cannot guarantee wall isolation.

The desktop [import](regional-rimport.csv) costs 33.68 s at 16 directions. Android loads 11,374,592 bytes into an integer texture. File read, texture transfer and GPU wait take 19.15 ms within 94.41 ms total graphics setup. Building and writing the [subdivided stream](regional-rmesh.csv) on the phone takes 74.53 ms. The original 36,308 triangles expand to 88,854 and 11,728,728 bytes of vertices. The graphics resources alone total 23.10 MB before depth, color or CPU staging. This arm pays no ongoing atlas upload for fixed geometry.

[Draw blocks](regional-raster_blocks.csv) use offscreen 1280×720 GLES, real triangle coverage, depth and an unshadowed direct point light. Both arms use the subdivided mesh. Reverse block order on the second trial. Median within-trial GI minus direct is +.67 ms for relighting and +.37 ms for orbit. The individual deltas are +.71, +.67, −.24 ms and +.37, −.36, +.38 ms. Negative deltas indicate noise and changing device speed. These measurements do not establish a reliable incremental win. Total GI-enabled draw medians are 3.66 and 3.43 ms. This control has no runtime refill, segment guards, extra orders, scene updates or presentation.

The [RGBA8 readbacks](regional-rpixels.csv) give 67.72% and 64.24% error at the two light extremes and 42.09% after reversal. The first two brightness ratios are within 4% of reference. The errors are spatial. CPU at the same unguarded sites agrees to 1.69–2.20% normalized RGB discrepancy, including raster and quantization differences. All three images miss the spatial gate.

| Direct only | With first reflection | First reflection alone |
|---|---|---|
| ![Direct lighting](regional-direct.png) | ![Combined](regional-lit.png) | ![Indirect](regional-indirect.png) |

[Reversed camera](regional-reverse.png) · [Moved lamp](regional-moved.png). These use square-root display encoding, distinct from the Vulkan exposure.

The phone disconnected after display and before the optional interleaved original-mesh control. Its Java shaders passed glslang validation. The harness compiled with javac and the gisplit Go tests and vet passed. The additional device run is unverified. Reconnect the test phone and run the following from the root after import, then repeat the analyzer. The extra mode alternates three draws on each pose, including the original direct mesh, to charge subdivision and reduce timing drift.

```powershell
./tools/gi-probe.ps1 -Suite regionaldisplay -Name pairs -Modes pairs -Output "$env:TEMP/kaiju-gi-regional" -Adb "$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
```

## Qualification

- **Missed accuracy and energy.** All three compact choices fail the main spatial and brightness requirements. The known split is effective locally. The general representation either leaks or loses positive signal at discontinuities. Partial illumination and high-frequency changes remain unresolved. Finite, nonnegative output, blackout, linearity and the measured strip bound pass their narrow controls.
- **Missed cold and edit response.** Resident data respond immediately and return consistently. Empty supply and invalidation fail four-frame recovery. Static decoded lighting needs no fresh hemisphere rays on lamp movement. No ≥80% saving at matched quality against E26 has been demonstrated. Startup cannot be amortized into a qualified path.
- **No simultaneous cost pass.** The CPU lamp setup alone is small. GPU resolve, empty refill, indexing, scratch, mesh expansion and copies prevent a joint stationary, moving, display and memory pass. No full .2 ms stationary solve, 1.5 ms moving solve or 3 ms incremental mobile GI result. The 16 MB lighting and 32 MB complete working-memory targets remain open.
- **Unmeasured.** The necessary first reflection failed. Five orders, general dynamic participants, live engine integration, sustained 30-minute power and thermal testing, 2020 hardware and matched Unity and Unreal comparisons remain open. The phone is newer than the target. Nothing changed in the shipping renderer.
- **Checks.** All nine regression commands passed, including the lab, TinyBVH, vet, purego, F64, gisplit, race, editor GI texture and Vulkan readback. The opt-in device experiments are separate from ordinary regression coverage. [Conditions](regional-conditions.csv) show 13 completed foreground groups at 34.7–37.8 °C battery temperature and thermal status 0 at the endpoints. Each successful log has the focus and completion markers. No phone settings changed. The test package was removed.

## Next decision

**Make the next milestone a renderer-first feasibility decision.** Stop fitting another per-scene table. The question is whether a small, live set of observations can reconstruct the current frame across unseen geometry within a real phone budget. Place a strict limit on total work first. Keep the quality gates unchanged. Decide the fate of this line of research in one milestone.

1. Measure incremental cost against a matched direct-only draw on the original mesh. Reuse information the renderer already produces, including depth, normals, material and current shadow maps. Include any additional targets, passes, barriers, history, uploads and retained storage. Test real moving cameras from the start. Do not grant the solver a free hit buffer or a stationary prepass.
2. Compare a geometry-guided multiscale gather of live radiance against a small scene-independent predictor driven by the same measurements. Use synthetic training fixtures disjoint from every benchmark. Give both a bounded world-space source of off-screen radiance and independently remove it. Protect disconnected surfaces explicitly. The novelty must be reconstructing an integral from current physical evidence across scenes. Previous sparse final-color pooling, six-lobe probes and camera-only radiance failed.
3. First measure the available information with accurate live inputs at several fixed budgets and measure the untrained renderer cost floor. Challenge identical visible scenes with different hidden donors, moving shadows, rapid cold cuts and edits. A cheap estimator that cannot distinguish these cases cannot qualify. Then replace privileged inputs with real observations and require five orders, runtime-only supply and the complete acceptance contract together.
4. If either information or measured cost still rules this out, produce a budget versus quality frontier and a program-level scope decision. Do not automatically append another fixed-layer codec milestone. Keep the 2020 target, runtime-only mission and comparison requirements explicit. E28 remains gated on a demonstrated fixed path.

## Reproduction

Use Windows PowerShell at repository root with the [Android foreground prerequisites](area.md#reproduce), glslc, Go 1.27.5 and Python 3.10+. The desktop import must finish before display. Keep timings serialized within each device. Capture names serve as group names in the tables. Keep the temporary Android package's default removal behavior. No changes to Android settings.

```powershell
$out="$env:TEMP/kaiju-gi-regional"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$jobs=@(
 'counts regionalio counts'
 'source regionalverify verify'
 'quality regional all'
 'gpu regionalgpu full,stream'
 'black regionalverify verifyblack'
 'check regionalverify verifydeep'
 'cold regionalcold all'
 'audit regionalaudit all'
 'motion regional motion'
 'near regionalaudit near'
 'deep regional deep'
 'matched regionalhybrid gpu'
 'staged regionalgpu staged,full,stream'
 'gain regionalhybrid gain'
 'import regionalimport curve16'
 'display regionaldisplay curve16'
)
$byName=@{}
foreach($job in $jobs){
 $name,$suite,$modes=$job.Split(' ')
 $byName[$name]=@{Name=$name;Suite=$suite;Modes=$modes;Output=$out}
}
foreach($name in 'counts','source','quality','black','audit','motion','gpu','check','cold','near','deep','matched','staged','gain','import'){
 $params=$byName[$name]
 ./tools/gi-operators.ps1 @params
}
foreach($name in 'source','quality','gpu','black','check','cold','audit','motion','matched','staged','gain','near','display'){
 $params=$byName[$name]
 ./tools/gi-probe.ps1 @params -Adb $adb
}
python -B src/integration_testing/gilab/meshgi/compare_regional.py $out --publish "$out/record"
```

Run in a fresh directory for a new experiment. During development the initial GPU job preceded the high-resolution steady-state timer and the new staged pass. Both remain in the data. Original failed zero-reference logs are under verify, separate from the valid absolute black measurement. Use checks.txt in the local archive for exact regression commands. Vulkan readback used KAIJU_TEST_VULKAN=1. Source, compact evidence and this protocol are the durable record. The raw archive is a local convenience. It contains the logs, device conditions, capture files, desktop import, analyzer, changed code and regenerated tables. Use base 5723c93b9 for unchanged fixture and engine code.
