# Shared world-space visibility

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Acceptance](../ACCEPTANCE.md) · [Prior decision](area.md#next-decision)

**Decision — change direction.** Safe64 provides camera-independent first-order accuracy. The measured mobile cost of checking even a subset of its connections fails the frame budget. A separate compressed cache is fast when resident but expensive to refill. Retain the controls. Hold E28. [Next decision](#next-decision).

[Desktop comparisons](shared-desktop.csv) · [Android comparisons](shared-android.csv) · [Timings](shared-rates.csv) · [Reproduce](#reproduction)

Base 0fd3209d2. Can geometry work shared before receiving-point evaluation remove the cost of first-order visibility? Hold E28 and keep production defaults unchanged.

## Contract before results

- Compare parallel directional beams with ordered layers to a cubemap of illuminated footprints, including software rasterization, hierarchical transfer and local visibility. Build with no camera inputs. The sweep investigator owns shared_sweep*.go, the lamp investigator shared_flux*.go and the independent verifier shared_audit_test.go. The coordinator owns shared.go, paired measurement and the additional controls. Runners in tools, code under src/integration_testing/gilab/meshgi. Raw captures under $env:TEMP/kaiju-gi-shared.
- Isolate angular error with the same global directions and exact per-hit depths. Independently isolate location error with an implicit world-space triangle atlas, guarding the segment to a replacement site. Generate the requested entries on demand with accurate direct visibility. Charge the full address space and a sparse working set on camera changes before recommending any precomputation. Compare to Tight. No solver may train on the reference.
- Reuse the 17 area views and independent 4,096-direction reference, 8,192 near thresholds. Require ≤15% normalized absolute luminance error and 95–105% brightness per view, zero sealed leaks, positive controls, nonnegative finite results, blackout, RGB linearity and diffuse bound within 10⁻⁵. Include the hidden-material change, thin partial shadow, jump, return and cuts. Use 474 actual gallery hits for the optimistic live budget, charge arbitrary queries separately. No renormalizing blocked directions.
- Four workers, 32 warm, three 120-step blocks, desktop and foreground Android, one timing workload per device. Measure startup, allocations, retained bytes, live light solve ≤1.5 ms, stationary ≤.2 ms and ≤3 ms entire phone frame. Keep slow stress interventions as single observations. A passing first term must go through all [prior gates](area.md#decision-contract-before-measurement), including later orders and display. If competing families fail, investigate combining successes and quantify a change of direction including streamed versus runtime-only cost before stopping.

## Investigation log

- At true depth, eight globally shared axes pass 0/17 desktop views, 512 pass 16 and 1,024 pass all. Interpolating adjacent beam columns at 128 or 512 directions passes only three views even with over 190 MB of stored layers. Test a compact hybrid of projected face IDs, receiver-plane intersection and fallback where depth is ambiguous. Measure actual dependency on the BVH. Retain exact direct lighting.
- The 64×64 light cube passes all 17 desktop views but leaks at a wall junction (112/360 on desktop). Test conservative extension and also remove the segment checks as an ablation. Measure the actual finite segment batch on Vulkan independently of light raster and shading cost. Four workers, two lamp states, CPU parity. The verifier owns shared_gpu_test.go and shared.comp.
- For the streamed alternative, triangle grids with maximum edge 1/16 miss brightness in one view. At 1/64 the 17 desktop views pass but Nocturne has 581,469,554 oriented addresses. Test sparse, guarded interpolation between eight lamp corners on shifted .5 and .125 unit grids. Measure fresh geometry and the number of distinct addresses touched at real screen resolution, including motion and cuts, and charge refill. No future light visibility or receiver-specific fit.
- Paired scripts use the previously documented harness. The first Android oracle quality run uses shell execution and contributes no phone timing claims. All phone timing and qualification groups require foreground activity. Two early desktop launches had malformed mode lists and were superseded by complete runs.
- Desktop Flux64 passes 17 views. Extended Safe64 preserves the 17 plus the sealed test. Omitting receiver-to-footprint checks fails 15 views. The first Android Safe64 visibility-only replay costs 14.15 ms. Desktop Hybrid1024 falls back on 485,118 of 485,376 rays. Brick8 (.125 lamp cells) passes the initial desktop stream, but its 64-unit-density surface grid touches 610,464 records in the primary 720p view and over 255 MB with 4 KiB pages. Even tightly packing the needed records exceeds 16 MB.
- Challenge this storage rejection. The 16-density miss on the low gallery view loses 6% signal outright to rejected connections. Use a coarse, compact page, falling back to 64 density only on a blocked surface connection. Test the resulting guarded multiresolution address and compressed eight-corner data against independent streams. Measure the ideal deduplicated demand and page transfers, including one moving source cell over a full relight and orbit. Distinguish a free prefetch and classification oracle from a runtime implementation.
- Tier16 (1/16 surface edge, fallback at 1/64) stores 178,392 demanded records in the first 720p view, vs 610,464. Both desktop streams pass the original 17 views. The denser side view scores 15.57% against a noisier 2,048-direction reference. Retest with 8,192. Recompute only new corners as the source crosses cell boundaries on the actual gallery path. Test the entire single-cell cache over 120 steps, including indexing, cold fill, resident lookup and replacement separately.
- Additional adversarial check after observing low lit-side output. Measure the lit half itself with 16,384 independent directions as the light approaches the divider. Masking corners left only 38.52% of the expected signal at +.01. Test local contraction of the source cell until all corners connect. This recovers 100.12% in that case, at the cost of even finer data. This is a separate diagnostic. The timed stream uses the original .125 cells.
## What changed

The [previous Tight solver](area.md) could answer an accurate first reflection if we first compiled a large table specific to the camera hits. Here the world representation gets geometry and a light, with no camera, hit list, reference values or trajectory. A query supplies an actual oriented surface hit. Changing the camera reuses the same representation. Separate diagnostics intentionally preload particular addresses or segments. Those diagnostics cannot qualify as live solvers.

Use [the area reference](../../../../src/integration_testing/gilab/meshgi/area_quality_test.go) with 4,096 independently sampled directions per hit and an 8,192-direction second stream for promising cases. Count missing support as black. Report total absolute luminance error divided by reference sum, and estimated sum divided by reference sum for brightness. Apply receiver reflectance once. The 17 cases include Nocturne (gallery, side, high, offaxis, jump, turn, low and upper), pleats and two off-camera reflector fixtures. Change only the hidden wall material for the independent intervention. Geometry data stay unchanged between camera and light updates. Shutter and mesh variants are rebuilt independently. No dynamic geometry qualification.

### Directional visibility

[Sweep](../../../../src/integration_testing/gilab/meshgi/shared_sweep.go) rasterizes triangles orthographically for antipodal Fibonacci directions. A sorted list of hits partitions each beam. Each endpoint can exchange light with the adjacent surface across the gap. The lamp lights one side per layer. Query the four neighboring columns, accounting for receiver slope, direction and orientation. Check the actual finite connection before accepting light. Escaped, missing and occluded directions keep their share of the original cosine weight and contribute zero.

**Axis** traces the same directions at the exact hit, without the spatial raster. **Hybrid** stores up to ten projected face IDs per column and an occupancy mask for omitted faces. It intersects their actual planes at the requested position, falling back to the full scene when ambiguous. This tests whether preserving geometric boundaries can replace the stored layers. The [hybrid](../../../../src/integration_testing/gilab/meshgi/shared_hybrid.go) never treats an ambiguous path as visible.

| Method | Desktop passes / 17 | Worst desktop error | Gallery storage | What fails |
|---|---:|---:|---:|---|
| Sweep 8, 20² columns | 0 | 84.81% | .78 MB | Visibility and angular sampling |
| Sweep 32, 40² | 3 | 59.24% | 11.66 MB | Only 61.70% gallery brightness |
| Sweep 128, 80² | 3 | 49.49% | 192.50 MB | 3.33 million lit-layer candidates |
| Sweep 512, 40² | 3 | 48.44% | 193.16 MB | More angles leave strong occlusion bias |
| Exact-depth Axis 128 | 11 | 34.60% | .003 MB | 60,672 directions to generate per gallery query set |
| Exact-depth Axis 512 | 16 | 18.31% | .007 MB | Side view |
| Exact-depth Axis 1024 | 17 | 12.12% | .013 MB | 485,376 directions on every query set |
| Hybrid 1024 | 17 | 12.12% | 31.72 MB | 485,118 full geometry fallbacks, plus 209,552 direct calls |

The compact certificate reduces uncertainty only on 258 of 485,376 gallery rays. At 32 axes the fallback rate is still 98.32%. Angular error and spatial transfer are separate failures. With exact depth the 1,024-axis method passes both streams, but the compressed implementation adds work and still sends 99.95% of directions through the BVH. [Fallback counts](shared-hybrid.csv) · [Gallery work](shared-work.csv).

### Light-space hierarchy

[Flux](../../../../src/integration_testing/gilab/meshgi/shared_flux.go) rasterizes the nearest illuminated surface in six faces around the lamp. Each texel carries solid angle, orientation, position, reflectance and radiance. A hierarchy groups lamp power. Split large footprints near the receiver, sample within the selected subregions and verify visibility. Balance against complementary cosine directions at the receiver. Cube size is the side length, not the ray count. Flux124 uses explicit triangle projection at side 24. Flux24 casts from pixel centers. Leaf24 visits every emitting leaf without the complementary sampler.

| Method | Desktop / phone passes | Worst desktop / phone error | Phone gallery work |
|---|---:|---:|---|
| Flux8 | 8 / 8 | 47.01 / 45.31% | 384 lamp rays, 7,121 query operations |
| Flux24 | 11 / 11 | 22.97 / 23.08% | 3,456 lamp rays, 30,508 query operations |
| Flux124 | 11 / 11 | 22.97 / 23.08% | 239,753 candidate intersections, same number of query operations as Flux24 |
| Leaf24 | 9 / 9 | 46.21 / 46.21% | 321,678 query checks |
| Flux64 | 17 / 17 | 14.25 / 11.74% | 24,576 lamp rays, 109,257 query operations |
| Safe64 | 17 / 17 | 14.25 / 11.74% | Same proposal work, conservative endpoint |
| Open64 | 2 / 2 | 45.64 / 45.64% | 74,655 operations, drops donor visibility |

The cube and hierarchy for Safe64 occupy 2,089,128 bytes. The primary view uses 11,054 emitting sites. Its API handles arbitrary new hits. At the eight additional moving steps its worst spatial error stays below 10.68%, with brightness within 2.84% of reference, and the repeated start light reproduces the initial output. The second reference gives worst errors 12.21% desktop and 11.80% Android. Changing only the hidden material recovers 100.86% and 100.18% of the change respectively (4.16% and 4.40% spatial error). [Motion](shared-move.csv) · [Hidden intervention](shared-hidden.csv).

The original Flux64 passes the photometric tests but lets light reach 112 of 360 dark observations on desktop and 104 on Android. Four cube texels coincide with a wall junction. Extending the receiver segment by half the normal offset, at most .0001 world units, removes every measured leak. The conservative check could reject valid samples near other thin surfaces. Removing the test lights all 360 dark receivers. Safe64 passes the four independent thin-strip readings, including the exact return, with maximum error 3.29% on Android. The strip removes 10.01–28.30% of the reference signal. Blackout and diffuse-bound tests are exact on those cases and RGB scaling residual is below 10⁻⁵. These controls do not prove bounds for every stochastic integration. [Wall](shared-wall.csv) · [Shadow](shared-shadow.csv) · [Control summaries](shared-controls.csv).

## Independent images

![Jump view with six first-reflection estimates](shared-jump.png)

![Side view with six first-reflection estimates](shared-side.png)

| Left | Center | Right |
|---|---|---|
| 2,048-direction independent reference | Sweep32 | Flux8 |
| Open64 | Safe64 | Tier16 |

Independent 256×144 primary grids at matched exposure. Only the first diffuse reflection is shown. No camera filtering or temporal history. These are offline diagnostics. The jump view includes 29,656 real hits, the side view 26,540. Safe64 gives 10.77% and 13.32% error respectively. Tier16 gives 10.97% and 15.57%. The side reference half-stream discrepancy reaches 8.95%. A fresh 8,192-direction stream with 4.62% half-stream discrepancy yields 10.39% and 13.26%. Keep the initial miss in the record. [Dense scores](shared-dense.csv).

## Real cost of changing visibility

Ryzen 9 5950X, Windows build 26100, RTX 4070. Samsung SM-F936U1, Android 16 arm64, Adreno 730. Go 1.27.5. Nocturne has 36,308 triangles and 14 instances. Use existing SIMD BVH kernels, no new assembly. Four Go workers. Each repeated block runs 32 warm and 120 measured steps, three times. Report median of means, median within-run p95 and p99, maximum peak. Update and lookup medians are computed independently. Same 474 real hits for changing light. The orbit holds the light steady and includes discovery and arbitrary lookup, with a cut to the opening view every 30 steps. It totals 58,763 hits per trial. CPU timings exclude pixel shading, GPU transfer and presentation. Stats for slower controls include single observations only. [Rates](shared-rates.csv) · [Cold and allocations](shared-cold.csv) · [Individual blocks](shared-time.csv).

| CPU trial | Desktop ms | Phone ms | Phone update / lookup ms | Phone p95 / p99 ms |
|---|---:|---:|---:|---:|
| Axis8 relight | 1.168 | 3.387 | <.001 / 3.386 | 3.73 / 4.39 |
| Sweep8 relight | 5.488 | 15.458 | 13.368 / 2.090 | 21.68 / 22.92 |
| Flux8 relight | 2.469 | 7.401 | .490 / 6.895 | 8.47 / 9.52 |
| Flux24 relight | 9.458 | 36.401 | 4.105 / 32.296 | 39.09 / 47.13 |
| Safe64 relight | 36.166 | 123.648 | 19.686 / 103.961 | 137.59 / 141.73 |
| Sweep8 orbit | .837 | 1.852 | cached / 1.366 | 2.53 / 3.12 |
| Flux8 orbit | 2.344 | 4.649 | cached / 4.196 | 6.00 / 6.79 |
| Safe64 orbit | 29.958 | 111.145 | cached / 109.827 | 120.81 / 127.49 |

A camera cut avoids [Tight's](area.md) hundreds of milliseconds of table construction. Safe64 handles actual hit queries, pays a peak 154.93 ms on Android moving light and still needs costly work every orbit step. Its single primary phone CPU build was 1.47 ms plus 16.63 ms for cold light and 58.20 ms for first lookup, excluding scene load. With fresh sampling each frame and tens of thousands of connection checks, accelerating only the lamp raster cannot close this gap.

### Vulkan isolation

Capture the **actual** finite connections from gallery lamp frames 29 and 89 in two resident buffers within one allocation. Submit one invocation per connection using the existing stackless software BVH, toggle the frame after each fence and validate a fresh stamp per output. The 458 submissions include two extra comparisons. CPU/GPU visibility agrees on every recorded connection on both machines in both orders. The packed endpoint adjustment caused zero disagreements. See [setup](shared-gpusetup.csv) and [comparisons](shared-gpuparity.csv).

| Segment batch | Rays for each snapshot | Desktop ms, initial / reverse | Android ms, initial / reverse |
|---|---:|---:|---:|
| Flux8 | 2,415 / 2,153 | .164 / .145 | 1.806 / 2.774 |
| Flux24 | 11,646 / 11,155 | .161 / .153 | 8.356 / 4.574 |
| Flux64 | 33,930 / 31,565 | .173 / .167 | 10.262 / 5.994 |
| Safe64 | 33,930 / 31,565 | .180 / .176 | 14.154 / 5.992 |

The mobile variability is large. Do not infer that extending the segment carries a consistent timing penalty. Even the faster Safe64 order takes 3.99× the 1.5 ms budget and its p95 is 6.68 ms. This replay deliberately omits all other work, including lamp visibility, hierarchy construction, sample selection, receiver hemisphere rays, shading, capture and packing. It diagnoses the present GPU kernel. It does not establish a lower bound for hardware ray tracing or a different visibility representation. Tight's earlier 9.23–12.34 ms was a complete fixed-receiver first-term solve. These component times cannot be compared as an end-to-end speedup.

## Streaming and the runtime-only alternative

The [surface control](../../../../src/integration_testing/gilab/meshgi/shared_controls.go) divides each triangle side into equal-area subtriangles with longest edge at most 1/resolution. Address by triangle, orientation and barycentric coordinates. Only use a site's value if the offset segment along the receiving surface is clear. Compute incoming light with 1,024 projected directions at the centroid and apply the actual receiver material at lookup. Using the longest edge can oversample thin triangles. The counts below describe this layout alone.

| Resolution | Gallery addresses, both sides | Desktop passes | Worst error | Primary 720p records touched |
|---|---:|---:|---:|---:|
| 1 | 219,512 | 9/17 | 31.45% | 9,735 |
| 4 | 2,418,548 | 13/17 | 18.25% | 34,837 |
| 16 | 36,761,922 | 16/17 | 14.02% | 176,791 |
| 64 | 581,469,554 | 17/17 | 14.35% | 610,464 |

The 16-density problem is brightness in the low gallery, 93.66%, with 6.03% missing. [Brick](../../../../src/integration_testing/gilab/meshgi/shared_brick.go) tests source interpolation across eight shifted lamp positions at the 64-density sites. Half-unit lamp cells pass 16 views and .125-unit cells pass 17. The finer variant needs 18.61 GB for just one lamp cell at 32 bytes per record over both sides of all faces. Even perfect compaction to the first view costs 19.53 MB. Grouping sequential addresses into 4 KiB pages touches 255.88 MB. The first small camera change requires about 78.5 MB of new pages assuming the previous view remains resident. These are address traces, not measured IO. [Demand at two resolutions](shared-page.csv).

**Tier16** uses the coarser 16-density record and falls back to 64 only when the initial connection is obstructed. If both connections are blocked, the result is black. Store eight shared-exponent 32-bit RGB words. This reduces the first desktop view to 178,392 unique records, 4,742 of them fine, or **5.71 MB of ideal packed data**. The first camera change requests 61,963 fresh records (1.98 MB). A return after two cuts requests 160,123. The real row-order layout still touches 12,624 pages (51.71 MB) for the first view. Even finding which sites to use is expensive, with 741,774 surface pixels, 819 rejected and 136 ms to classify on desktop. The same initial address classification took 230 ms on the phone. These one-shot CPU observations omit sorting and transfer. See [the guarded trace](shared-tier.csv).

Both desktop streams give Tier16 14.09% and 12.55% worst spatial error with 17 passes. On Android all 17 initial cases also pass, with 14.09% worst error. Its smaller Tier8 counterpart misses the side view on both streams. These quality trials use on-demand evaluation of the addressed values. No global table was silently granted to a runtime solver.

**Resident versus miss.** Pack the 474 referenced records of one fine lamp cell into 15,168 bytes and give lookup precomputed indices. Resident blend costs .039 ms desktop and .141 ms phone. Preparing just those records takes 388 and 1,048 ms respectively, before any display. [Setup](shared-resident.csv) · [Steady state](shared-blend.csv). For a full 120-step light path use one Tier16 cell, reuse matching corners between updates and compute only newly exposed corners. Keep the camera and mapping fixed. Check against independent reference samples and against fresh fills for stale records. This stress trace includes the first crossing and is measured once per device, separate from the warm blocks.

| Tier16, single 120-step trace | Desktop | Android |
|---|---:|---:|
| Cold lighting ms, separate indexing | 363.37 | 702.67 |
| Frames needing four new corners | 64 | 64 |
| Median unchanged-cell step ms | .044 | .085 |
| Median changed-cell step ms | 240.72 | 858.42 |
| Mean across motion ms | 128.87 | 451.51 |
| p95 / peak ms | 247.03 / 255.91 | 898.71 / 915.67 |

All nine sampled frames including the initial state stayed below 9.87% spatial error. There was no prefetch. The measured difference between an in-cell step and a crossing is over four orders of magnitude on the phone. One-cell residency does not cover the trajectory.

Each transition asks for only 7,584 new packed bytes at this probe density. The high cost comes from generating their contents. The test charges 1,024 directions per site on refill. With a complete offline supply, that workload becomes a fetch and decompression problem. The dense view would need 2.85 MB of perfectly packed new corners per crossing at this same address density, before a camera change. This projection assumes ideal locality. [All steps](shared-stream.csv) · [Reference checks](shared-streamcheck.csv).

**The lit room is a separate requirement.** In a follow-up desktop check with 16,384 directions per hit, moving a lamp .01 from a wall kept the opposite room black but left Tier16 at only 38.52% brightness in the lit room. Some weighted lamp corners lay across the wall. Contracting the entire stencil one or two levels until its corners were connected brought all eight lamp positions within 1.57% spatial error. The new source cells require new data. A corner-visibility check alone cannot certify continuity everywhere. Quantization after applying lamp color also violated the 10⁻⁵ linearity tolerance (.000246 maximum residual). Basis16 encodes unit-source response, applies RGB power after decoding and refines the stencil for blocked corners. On desktop it passed 17/17 with worst error 14.10%, maximum RGB residual 1.49×10⁻⁸ and worst lit-room error 1.57%. This is an extra quality intervention. No mobile timing or source-data supply result is claimed for Basis16. [Lit-side comparison](shared-edge.csv).

## Qualification

- **Demonstrated first order.** Safe64 handles cuts without compiling receiver rows. It passes the measured spatial, brightness, visibility, motion, hidden and photometric controls. Tight is still a useful fixed-receiver comparator. Worst first-stream spatial errors for Tight were 14.62/14.80% desktop/Android versus 14.25/11.74% for Safe64. The two algorithms do different work. The improvement on this test is not proof of a general quality advantage.
- **Performance failure.** The resident cube is small enough for the 16 MB lighting cap in isolation. The cold BVH, packaging, copies and shading are additional. Even the cheaper GPU replay order exceeds the complete frame target just testing one subset of connections. Peak resident memory, bandwidth, zero steady allocation and amortization of all solver maintenance remain unresolved. Real moving-light and camera trials miss the 1.5 ms solve and 3 ms phone frame targets.
- **Streaming failure.** Motion can be answered immediately if data are already present. A real cell transition breaks that assumption. The 32-byte record requires new indirect lighting at four lamp positions when crossing one cell boundary. Visibility-aware source subdivision needs yet more cells. Coverage-dependent record counts exclude index storage, page management and any other light. The tiered working set figures are deliberately optimistic.
- **Unqualified.** No complete stationary solve ≤.2 ms, four-frame convergence under budget, ≥80% reduction of fresh hemisphere traces vs E26 at matched quality, or full 16 MB lighting/32 MB working set demonstration. The necessary first-order experiment failed on cost. Five-order closure, uploaded and shaded frame costs, moving geometry, deployment to a real project, 30-minute thermals, 2020 hardware and matched competitor trials remain open. Frozen analytical v1 cannot load the mesh. No change to engine defaults.
- **Verification.** All nine regression commands passed including the lab, TinyBVH, vet, purego, F64, gisplit, race, editor texture integration and Vulkan readback. The 19 Android foreground groups completed with focus, battery readings 38.2–39.5 °C and reported thermal status 0 at the endpoints. An additional shell group supplies independent quality controls only. [Android conditions](shared-conditions.csv). Device settings and clocks were left alone. Android is a newer phone than the target. No timed block includes presenting a game frame.

## Next decision

**Test whether the lighting response itself can be compact and resident over a region.** Do not add E28 or another family of per-pixel rays yet. The useful result is the separation between high-quality generation and cheap decoding. A single resident cell is misleading. Start the next milestone with an entire navigable light region and a real screen, including a cold jump and return. Require an independent renderer-visible answer and explicit memory accounting before investing in ever more accurate offline solves.

1. Use connected surface charts split at visibility boundaries. Compare a coarse physical response plus sparse spatial and source residuals against a compact continuous response fitted within each connected region. Preserve per-channel unit response, source position, receiver normal and cross-room isolation. Start from exact hit values independent of the old failed fine graphs. Validate held-out locations, discontinuities and unseen cameras. No response fitted to reference evaluation hits.
2. Test resident decoding on the GPU with real page indices, finite memory, eviction, uploads and fallback. Challenge the 1.5 ms moving, 3 ms frame and 16 MB lighting limits together. Count actual useful bytes, compulsory misses and tails. Compare to Safe64, Tier16 and Basis16. Include an optional import-built path and an initially empty runtime-only path. Measure the missing-data policy and the true rate of supplying changes on the latter. A precomputed-only solution does not meet the mission.
3. If the favorable resident case fails fidelity or resource gates, retire dense local response interpolation. If it passes, require real refill and five orders with the same interface before E28. Explicitly record any split between a static content tier and truly dynamic lighting. Do not silently relax runtime-only operation.

## Reproduction

Windows PowerShell at repository root, Go 1.27.5 and Python 3.10+, glslc and the [existing foreground prerequisites](area.md#reproduce). Use an empty output directory. No changes to Android settings. The two devices can work concurrently. Keep timing serialized on each. Desktop uses the default build except gisplit for the Vulkan test. The Android foreground package uses gisplit. The oracle phone run is a shell quality cross-check only. Preserve that distinction.

```powershell
$out="$env:TEMP/kaiju-gi-shared"
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
$jobs=@(
 'oracle shared axis8,axis32,axis128,axis512,axis1024,page1,page4,page16,page64'
 'audit sharedaudit sweep8,sweep32,sweep128,sweep512,flux8,flux24,flux124,flux64,leaf24,axis8,axis32,axis128,axis512,axis1024,page1,page4,page16,page64,tight'
 'world shared sweep8,sweep32,sweep128,sweep512,flux8,flux24,flux124,flux64,leaf24'
 'light sharedcost sweep8,flux8,axis8'
 'cut sharedcut sweep8,flux8,axis8'
 'project shared hybrid32,hybrid128,hybrid512,hybrid1024,brick2,brick8'
 'fixed sharedaudit hybrid128,hybrid1024,brick2,brick8'
 'gpu sharedgpu flux8,flux24,flux64,safe64'
 'repair sharedaudit safe64,open64'
 'paired sharedrepeat safe64,open64,flux64,axis1024,page64'
 'guard shared safe64,open64'
 'motion sharedmotion flux8,safe64,axis1024'
 'pages sharedpages page1,page4,page16,page64'
 'high sharedcost safe64,flux24'
 'orbit sharedcut safe64'
 'reverse sharedgpu safe64,flux64,flux24,flux8'
 'adaptive shared tier8,tier16'
 'tier sharedtier tier8,tier16'
 'adaptivecheck sharedaudit tier8,tier16'
 'stream sharedstream tier16'
 'adaptiverepeat sharedrepeat tier8,tier16,brick8'
 'panels sharedimages safe64'
 'edge sharededge tight,safe64,page64,tier16,refine'
 'dense shareddense safe64,tier16'
 'basis shared basis16'
 'basischeck sharedaudit basis16'
 'basiswall sharededge basis16'
)
$byName=@{}
foreach($job in $jobs){
 $name,$suite,$modes=$job.Split(' ')
 $byName[$name]=@{Name=$name;Suite=$suite;Modes=$modes;Output=$out}
 $params=$byName[$name]
 ./tools/gi-operators.ps1 @params
}
$params=$byName['oracle']
./tools/gi-operators.ps1 @params -Phone -Adb $adb
foreach($name in 'audit','world','cut','light','gpu','repair','paired','guard','motion','project','fixed','pages','high','orbit','reverse','tier','stream','adaptive','adaptivecheck'){
 $params=$byName[$name]
 if($name -in 'adaptive','adaptivecheck'){$params.Modes='tier16'}
 ./tools/gi-probe.ps1 @params -Adb $adb
}
python -B src/integration_testing/gilab/meshgi/compare_shared.py "$out/desktop" "$out/android" --publish "$out/record"
```

Desktop originally ran light before the valid audit and world jobs. Repeated initial quality controls were not used for performance rankings. The early Flux runs preceded adding the optional conservative endpoint and visibility capture. New measurements keep those paths disabled for the original modes. The instrumented GPU captures use actual live receiver segments. The Android package is temporary and removed by the script. Read checks.txt for exact regression commands. The local archive $env:TEMP/kaiju-gi-shared/shared-visibility.zip includes the raw test text and completion markers, conditions, CSVs, source changes, checks and the analyzer. Use the base checkout for the GLB and unchanged engine code. The CSVs and two PNGs under record reproduce the compact evidence here.
