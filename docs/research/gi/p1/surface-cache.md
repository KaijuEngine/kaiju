# P1 surface cache trials on mobile

**Archived comparison.** Keep these builds, commands and failures for reproduction. Read [CURRENT](../CURRENT.md) for active work and the [decision table](../DECISIONS.md#six-mobile-receiver-trials) for all six outcomes. Instructions below describe experiments at the time. No production reader was selected.

## Cache6q

**Question.** Could removing the separate request pass from 6e free enough time for live light? The diagnostic skipped the entire 320×180 request render pass, including clear, binding, depth and request draws for the placements. It retained setup, allocation, barriers, the mapped-zero native material and normal presentation. The only rendering source difference between the isolated builds was `surface_cache_vulkan.go`.

Physical Surface Duo 2, Android 12, Adreno 660, Nocturne, 1280×720, ordinary depth first and point shadows. One short off / lookup / lookup / off block per route and APK. Each launch used 32 warm and 120 measured frames. No readback during timing. The table uses milliseconds. Paired differences use unrounded samples.

| Build | Moving off | Moving zero | Moving increase | Paired P95 increase | Idle increase | Moving margin to 3 ms |
|---|---:|---:|---:|---:|---:|---:|
| 6e with requests | 22.8294 | 26.3637 | 3.534345 | 4.500052 | 3.653728 | −0.534345 |
| 6q without requests | 22.7974 | 25.5591 | 2.761766 | 3.766302 | 2.839716 | +0.238234 |

Independent replay confirmed the APK and game archive digests, camera and lamp witnesses, depth, point shadows and draw bytes. All 480 timed 6q lookup rows had zero sites, rejections and failures. The 6e moving lookup reported 5,399–7,678 sites. The 0.773 ms difference in moving increments estimates the effect of skipping the pass across two short builds. It cannot isolate individual draws, a texture fetch or the cost of a different representation. **No 6q pixel captures, live lighting or sustained evidence.** The manifest's ray setting does not mean this zero arm traced live light.

**Memory at startup.** Both controls reported 20,252,812 GPU bytes and only a partial CPU count of 4,952 bytes. The following conservative reconstruction counts allocations that coexist during upload. Do not add the full GPU counter again.

| Simultaneous storage in the isolated rotated builds | Bytes |
|---|---:|
| Mapped GPU prefix including header, axes, records, stamps, queries, locals and indices | 6,392,388 + 1,742,816 + 8,453,664 + 909,852 + 131,072 + 232,784 + 366,672 = 18,229,248 |
| Host faces and materials, tree and leaf arrays, corners, axes and locals | 4,356,960 + 5,958,652 + 1,307,088 + 2,033,248 + 232,784 = 13,888,732 |
| Startup lower bound before other scratch and retirement | **32,117,980** |

Both isolated builds use cyclic index rotations and a test identity assertion. The code checkpoint `8936f983e` preserves original provoking order via an optional mesh suffix and changes the lifetime of temporary axes. It has no corresponding measured peak or player parity result.

**Reproduce from the local archives.** The two APKs embed the same `game.dat` SHA-256, `4f7f728fef4cdfcd0879a533d972a963802b4a5d70c7f1c5cace3f871a0849b7`. The 6e Windows game SHA-256 is `be55bdda70b821a60cc558aa2a8d194c55b8a51a162143b48883b68d6b9f3bcf`. Keep the local `.cache` directories. They are outside Git. Run the following offline from the repository root. The local 6q replay uses a distinct `afterlight-visible-cost-android-no-demand-diagnostic-v1` manifest and requires zero requests. Keep the standard verifier strict.

```powershell
$env:PYTHONPATH="$PWD/tools/gi-production;$PWD/tools/gi-production/android;$PWD/tools/gi-production/verify"
python -B tools/gi-production/android/visible_cost.py --replay .cache/gi-cache6e-nocturne-zero-apk/costA
python -B .cache/gi-cache6q-harness/diagnostic.py --replay .cache/gi-cache6q-nocturne-zero-apk/costA
```

| Local evidence | SHA-256 |
|---|---|
| 6e research APK | `3390406d019fc57de4dbe920cc2c4f4558e839fcf4b2c759e8a5c66b5740bd8e` |
| 6q research APK, last installed at pause | `702276b2e2ced6e671dd7f0b33bb85c0f1d73b18c7de24a72dabe5e9c8ce40a9` |
| 6e costA/summary.json | `1cc20eb88cdc71b7f99dcd0c1f37ddbb8b2c0f1a4197d2cdbe8a70e5fd437495` |
| 6q costA/summary.json | `e4194aa10f8562065deaad31c2b32115ce651ca999125d42001675c521b980d8` |
| .cache/gi-cache6q-harness/diagnostic.py | `066d7c0032b7ea82153ad64059262373eb09bcbdaac9d4a92591a95896d63a93` |
| .cache/gi-cache6q-harness/diagnostic_shared.py | `f029a97305d506c29ba113b116add0e8af71438a95c268037ced5d84a8c27a5e` |
| R8 research control, .cache/gi-bary8-id-apks/afterlight-session-temporal16-de5c8132ac484ddaaa1af71ff0962cf7.apk | `8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192` |

## Cache6e

**Cache6e result.** Reject on the first moving phone screen. Nocturne off 22.829 ms and zero 26.364 ms, +3.534 ms moving, +4.500 ms paired P95 and +3.654 idle. Windows zero +1.117 / 4.687 / 1.076 and frozen +0.539 / 1.390 / 1.458 ms, with unrelated passes also varying. No reliable ranking from that Windows block. Independent replay matched all 363 zero frames on both devices and Windows frozen against cache5. GPU counter 20,252,812 bytes phone and 20,337,324 Windows. Retained host inputs and preparation scratch are additional. Never claim the allocation counter represents peak.

See `.cache/gi-cache6e-nocturne*`, archive `4f7f728fef4cdfcd0879a533d972a963802b4a5d70c7f1c5cace3f871a0849b7`, APK `3390406d019fc57de4dbe920cc2c4f4558e839fcf4b2c759e8a5c66b5740bd8e`. Same recipe as cache2 on the isolated corrected index-only SDK with paired records. Cache6d is invalid on both devices, depth counter zero. The generated Studio fragment uses ID 384 for the position output and 384 as an unrelated constant byte offset. Fix the false alias only for the exact SPIR-V member-offset form. Cache6e uses identical shaders with this fix. Keep the invalid logs and the [regression](../../../../src/rendering/spirv/output_test.go). The isolated comparison has a diagnostic source assertion. The checkout keeps the original corner order.

## Cache6 · geometry and paired planes

**Attribution control.** Cyclic triangle rotations can assign a distinct original provoking corner to each Nocturne primitive while preserving winding and face order. See the [offline matching bound](../../../../src/rendering/gi/charts/cache_provoking_test.go). The first isolated Windows control `.cache/gi-cache6rot-nocturne-zeroA.json` failed all 363 samples. It bound the virtual root with indices for the original vertex stream. Using the very same original mesh as the descriptor check fixed all 363, including blackout. Never bind an index remap against a different source. Only consider rotations when all material outputs are invariant to the provoking corner. The textured pair needs duplicate vertices and independent coverage checks.

On the cache5 archive the corrected Windows executable `875caa7007c6f37ef0d9f22e69c84228944859befaf6a2c7c3c532bf41e8a630` and research APK `4235bb6e37ee28e6b41a4c4b217eb80dd75acec79848383d74104bc29bdd67e4` matched all prior off and zero frames. Windows frozen matched all markers. Independent replay also confirmed the request ranges and unsupported counts. Both reduced GPU allocation by 7,964,952 bytes to 22,777,420 and 22,691,020. See `.cache/gi-cache6fixed-nocturne*`. This isolated build contains a diagnostic identity assertion. No timing or general eligibility claim.

**Reader.** The [distribution replay](../../../../src/rendering/gi/charts/cache_distribution_test.go) found 43.907% of Nocturne split hits in cells with two tests sharing one gradient up to sign. Only 0.211% of split paths were purely shared-edge blockers. Use one 32-byte record for the first cut and its negative branch with both FP32 dots evaluated together. Pair packing reproduced the complete original forests and marker lights on all three public inputs. Nocturne used 8,453,664 bytes instead of 9,741,760 for the directory records. A positive chain can still need 16 reads. See `.cache/gi-cache6-pairs.log`. Preflight validates the old guard inputs and writes the first-hit prefix into its final mapped allocation, borrowing material space during BVH construction. Include retained input copies when measuring peak.

## Cache5 · reuse the request winner inside a certified square

**Rejected.** The 320×180 first hit wrote a leaf pointer and a square certified against every split line with an FP32 margin. Native fragments required the same root and strict containment or ran the full walk. The [CPU replay](../../../../src/rendering/gi/charts/cache_certificate_test.go) accepted 82.903%, 82.433% and 63.570% of split samples in Gallery, textured and Nocturne with affine projection, no wrong leaf among the tested accepts. It excludes out-of-grid endpoints while the shader permits clamped roots. Still 2,080,411 full fallbacks on Nocturne. This estimates eligibility only.

Duo 2 Nocturne zero averaged 22.353 ms off and 29.135 on, +6.782 moving, +7.857 paired P95 and +6.953 idle in one short block. RTX zero +0.127 / 0.209 / 0.116 ms and frozen +0.127 / 0.199 / 0.125. All 363 zero pairs matched on both devices. Independent Windows frozen verification matched cache4. The phone reserved 30,655,972 GPU bytes, Windows 30,742,372. The CPU node copy alone adds 4,355,600 bytes at construction. Reject both time and peak. Preserved under `.cache/gi-cache5-nocturne*`, `.cache/gi-cache5-box.log`, `.cache/gi-cache5-source.zip`. Archive SHA-256 `00443d2706101c9cabc7802052ec1bb2be2d8417a774f919568846168cb44387`, research APK `6422b1ac775fcc40ee602319a6defa71029f053de092dea1ae9e8fd326b63fd0`. Use the cache2 recipe with cache5 paths.

## Cache4 · colocated split decisions and light

**Reject the packed walk.** The GPU stores the plane coefficients and relative address of two adjacent children in 16 bytes. Terminal records hold their own light and request ID. In Nocturne the mobile zero floor was 22.022 ms off, 26.742 ms on, +4.720 ms moving, +5.813 paired P95 and +4.745 idle. Both the absolute off and lookup costs fell relative to cache3, with a larger change in off. No gain in headroom. The phone GPU counter was 29,503,972 bytes before host peaks. Windows zero added 0.124 ms moving, 0.259 paired P95 and 0.124 idle. Frozen added 0.124, 0.213 and 0.108 ms respectively.

All 363 Nocturne zero frames matched off on each device, including the previous off digests. The two Windows frozen tours with the identical repaired geometry (`.cache/gi-cache3gap-nocturne-frozenA.json` and `.cache/gi-cache4-nocturne-frozenA.json`) produced the same RGB stream hash `af8d89bdc136015d95f1df6919b61d2db49b0735b1f3019d22386eaf0bff8d4b`. The original cache3 marker changes came from the changed address enumeration. The replay used an isolated cache3 project with the cache4 `cache_regions.go`, preserving the original archive and rebuilding only the executable. Cache4 archive `9ed1ef3df72b280a7580d934cdb8a46521a2937d5c0366c18a0337e0e6e32c8c`, research APK `eb4bc169570ad58af134654806f74eec25738052c958a3d407ee0756226b9e5e`. See `.cache/gi-cache4-nocturne*` and `.cache/gi-cache4-source.zip`. Neither control uses real illumination.

The [subgrid replay](../../../../src/rendering/gi/charts/cache_subgrid_test.go) found a 4×4 second-level lookup still required 2,415,049 native tree walks in 28 Nocturne views and added 2,640,960 bytes for indices alone. Including the extra reads saved just 4.6% of logical lookups and made both other scenes worse. Reject this fixed subgrid.

Cache3 diagnostic runs share the measured archive. See `.cache/gi-cache3v-nocturne-vertex-apk/costA` and `.cache/gi-cache3d-nocturne-direct-apk/costA`. Without a native fetch the increase was 2.028 ms moving, 3.134 paired P95 and 2.035 idle. A direct fetch without branch traversal added 2.513, 3.545 and 2.571 ms respectively. These separate builds retain the original request pass. Neither produces a valid lit image. Keep selector 5 and 6 results distinct from mapped zero. The floor leaves 0.487 ms for both contact handling and transport.

After those trials a directed lifted-face test fixed the missed five-micrometer gap. The 84-view replay passed all 68,848,081 links including alternative projections with the same coverage counts. See `.cache/gi-cache3-gap.log`. Retain the exact-axis exception only for parallel lifted segments on the same transformed plane. The fixed source snapshot before changing the reader is `.cache/gi-cache3-fixed-source.zip`.

## Cache3 · hardware texture read

**Rejected on the first Nocturne read floor.** The same depth-first tour on Duo 2 averaged 22.737 ms off and 26.943 ms at zero, an increase of 4.206 ms with paired P95 5.477 ms. Idle added 4.292 ms. On Windows zero added 0.147 ms moving, 0.478 paired P95 and 0.147 idle. Frozen added 0.157, 0.515 and 0.178 ms. No live budget on the phone. The Windows pair passed cross-replay and the phone zero matched off all 363 times. Keep the controls under `.cache/gi-cache3-nocturne*`, archive SHA-256 `301cf7b2d2395fa0c81ea95ec758e95ca42408832b0ab5eecb6b9a5c9c0deb0e` and zero APK `d7631decf215149e3671f78dcbdf5e8eaa1de29ac8a890fe08797f8a4968efe1`.

The GPU counter including atlas staging was 30,186,660 bytes on the phone and 30,321,908 bytes on desktop. Even 227,433 dense leaf slots require 445 rows of 4,096 host bytes during the upload. The combined phone lower bound of 32,009,380 bytes excludes other host payloads, construction and retirement. The reported CPU counter of 4,880 bytes is partial. The camera and lamp header, enable word and visible draw headers cost 2,244–2,452 bytes per frame after startup. The retired request counts include 16,584 unsupported low-resolution samples on mobile and 16,650 on Windows over the tour. These are not native coverage measurements.

The CPU replay under `.cache/gi-cache3-regions.log` recorded 95,206 disagreements with the original guard for Nocturne. All passed independent lifted segment checks, with 23,975 native samples still unsupported. The subsequent adversarial microgap test at 5 µm failed on the measured build, motivating a directed lifted-face search. The original test log is `.cache/gi-cache3-core-gi.log`. The measured APK predates the added writer digest and padded staging check. Retain this failure. Do not use these figures to assert guard equivalence.

Use a 512-wide RGBA16F atlas in the existing material binding. Index by world cell, never filter across regions. Direct cells carry linear light. A negative alpha identifies a divided cell. The signed distance tests remain full precision in the buffer. Only the accepted leaf can supply a value. Keep all original geometry, exact donor and occluder inputs. Verify the resource peak including staging, the culling order, the two marker controls and off parity before choosing this reader.

The isolated Nocturne diagnostic used `--demand-timing` on the cache2 zero build and short cost command, with no pixel capture in the measured launches. See `.cache/gi-cache2-nocturne-diagnostic-apk/costA`. The nested bottom-of-pipe demand scope including barriers and feedback copy took 0.840 and 0.843 ms in the two moving lookup launches, 0.857 and 0.853 ms idle. Moving frame increase 4.255 ms, opaque 4.299 ms. Never add the nested sample to either. The remainder includes geometry, shading and synchronization, so this does not establish the isolated cost of a buffer fetch.

## Cache2 · inline values and depth first

SCF2 moves the face axes into flat varyings, stores RGB half values inline for unsplit cells and follows a bounded contact tree for divided cells. The high bit distinguishes a split from a nonnegative value. Live publication must canonicalize negative zero and reject nonfinite values. The lookup reads the same data for zero and frozen runs. Depth first is on for both arms everywhere. Comparing with standard Gallery therefore measures two changes together. Keep original coverage and price base work separately.

The first paired block on Duo 2 Gallery at zero averaged 18.057 ms off and 20.334 ms lookup. The paired increase was 2.277 ms moving, 3.166 ms P95 and 2.329 ms idle. Opaque added 2.296 ms moving. The depth counter advanced from 11 to 373 in both 363-frame captures. Zero matched off and the independent check matched second1. Only 0.723 ms remains for live work before other costs. Idle fails.

| Cache2, short 720p pairs, depth first | Zero moving / P95 / idle ms | Frozen moving / P95 / idle ms |
|---|---:|---:|
| RTX Gallery | 0.040 / 0.124 / 0.050 | 0.040 / 0.121 / 0.036 |
| RTX textured | 0.034 / 0.116 / 0.017 | 0.051 / 0.184 / −0.019 |
| RTX Nocturne | 0.117 / 0.348 / 0.119 | 0.125 / 0.399 / 0.118 |
| Duo 2 Gallery | 2.277 / 3.166 / 2.329 | 2.298 / 3.354 / 2.328 |
| Duo 2 Nocturne | 4.303 / 5.272 / 4.333 | Floor rejected |

Nocturne mobile moving averaged 22.818 ms off and 27.121 ms lookup. GPU added 4.325 ms, opaque 4.304 ms. The GPU counter was 28,076,032 bytes. No more uninstrumented cache2 timing after this failure. The negative Windows textured idle sample is noise, with GPU up 0.022 ms. All three Windows pairs and the Gallery phone pair passed offline zero versus frozen replay. Nocturne zero matched all 363 phone frames. One block per control only. Keep full qualification open.

The Windows Gallery frozen output differed from cache1 in 217 of 363 digests. The largest net RGB difference was 259 codes at tick 349. Keep ticks 349, 127 and 116 as regressions. The CPU projection replay changed 22, 22 and 15 addresses on the 28 views each of Gallery, textured and Nocturne. One textured and one Nocturne sample lost support. Three Nocturne samples gained support. All alternative links passed the independent segment tests. The CPU replay cannot prove that rounding accounts for every native difference.

Run `go test -count=1 -v ./rendering/gi/charts -run '^TestCacheRegions'` with the same environment as below. See `.cache/gi-cache2-regions.log`. Use the stock editor build in [CURRENT](../CURRENT.md) with output `kaiju-gi-cache2.exe` and unique project roots `.cache/gi-cache2-SCENE`. Follow [Play](../../../../tools/gi-production/PLAY.md) with `--cache zero` or `--cache frozen` plus `--opaque-depth`. On the phone use [separate research package sessions](../../../../tools/gi-production/android/README.md), `--visible-requests 3` or `4`, `--material-texels`, ordinary point shadows and identical depth policy. The trace count setting stays at its default but neither control traces. Store desktop tour JSON and sibling `-cost/summary.json`, Android `-ARM-apk/tourA.json` and `costA/summary.json`. The Gallery frozen phone capture lost ADB on A. Exclude A and repeat as B.

## cache1 comparison

Gallery on the physical Duo 2 passed 363 exact zero pairs and 363 positive frozen pairs at 1280×720. First short block, 32 warm and 120 timed frames per launch, off/lookup/lookup/off. Zero added 5.725 ms mean, 6.729 paired P95 and 5.284 idle. Frozen added 5.748, 6.520 and 5.321 ms respectively. Moving GPU increments were 5.729 and 5.745 ms. Remaining mean headroom was −2.725 and −2.748 ms. Opaque includes demand, barriers and shading. These timings cannot isolate an individual read. Keep the archived builds under `.cache/gi-cache1-*`. Reject this reader for live transport.

After the first Nocturne tree exceeded 262,144 nodes, testing finite prism intersection before splitting and distinguishing open cuts from uncertain overlaps reduced it to 208,558 nodes and 219,309 leaves. Two independent public replays agreed on 68,750,983 accepted links, no guard failures and 125,763 unknowns. Frozen markers are diagnostic, including magenta for unsupported regions. A positive sum does not certify those pixels.

| Cache1, short 720p pairs | Zero moving / P95 / idle ms | Frozen moving / P95 / idle ms |
|---|---:|---:|
| RTX Gallery | 0.042 / 0.149 / 0.004 | 0.042 / 0.147 / 0.026 |
| RTX textured B | 0.026 / 0.114 / 0.023 | 0.022 / 0.165 / 0.044 |
| RTX Nocturne depth first | 0.139 / 0.488 / 0.130 | 0.126 / 0.433 / 0.137 |
| Duo 2 Gallery | 5.725 / 6.729 / 5.284 | 5.748 / 6.520 / 5.321 |
| Duo 2 Nocturne depth first | 3.875 / 6.257 / 1.881 | 4.047 / 6.268 / 5.933 |

Nocturne mobile off averaged 25.305 ms moving and 34.430–34.971 ms idle. The frozen idle result varied sharply from zero. Retain both. No sustained claim. All five sets had 363 zero matches and 363 positive frozen frames per pair. Use textured B after correcting stale stock shader proof hashes. The first approach failed before the phone textured run. The Nocturne resident GPU counter was 27,733,752 bytes, excluding construction, retirement and CPU peaks.

The independent request replay found 26,117, 34,663 and 1,000,361 supported native pixels without a corresponding request in these scenes (0.10%, 0.13% and 5.83%). Across the entire sampled trajectory 36, 50 and 6,014 visible keys never appeared at 320×180. Keep the grid for priority only. Unsplit reads covered 90.48%, 90.66% and 66.98% of supported samples. See `.cache/gi-cache1-demand.log` and `.cache/gi-cache1-independent.log`.

Codex resumed on `70f19360f` with the handoff changes. Keep the 28 public views and saved second1 games for development. Hold out unseen paths. Test one bounded descent through contact lines in the containing triangle bin, with no screen ownership or publication planes. Compare zero and frozen on the same allocation and upload layout. Keep original winding, triangle order, full-size material inputs and a separate low-resolution request raster. Check all three projects with `kaiju-gi-second.exe validate --project .cache/gi-second1-SCENE` before generating isolated copies. Follow [Play](../../../../tools/gi-production/PLAY.md) and the [Android instructions](../../../../tools/gi-production/android/README.md).

**Original comparison plan.** Replace the full-screen assignment and publication in [second1](secondary.md). Build a small camera request pass backed by stable world addresses. First measure its complete read cost with zero and frozen values on the physical Duo 2. Keep the current player for regression checks.

## What changed the decision

The Duo 2 Gallery player added 66.560 ms moving. Even with transport removed it added **51.323 ms moving and 53.303 ms idle**. This control includes coverage, assignment, reconstruction and shading. It does not isolate a texture fetch. The live and zero blocks were separate. Saving every ray still leaves this receiver over 17 times the 3 ms moving budget.

Going back to the [frozen chart](general.md#nocturne-overdraw-on-surface-duo-2) also fails. Even with depth first it added 4.020 ms moving and 1.507 ms idle in Nocturne. Keep depth first as a matched base-renderer control. The [adaptive screen layout](secondary.md#adaptive-patches) ran out of space before accounting for all allocations. Do not keep its full-size ownership and exception planes.

## What can persist

The [coverage test](../../../../src/rendering/gi/charts/surface_cache_coverage_test.go) reuses the original placement and triangle addresses. It checks the whole 25 cm square against the existing distance, contact and prism guards once, including the area outside a boundary triangle. It independently checks each accepted pixel-to-anchor segment against the actual geometry. A rejection means this conservative test needs more detail. Some rejected areas may be safe with tighter bounds.

| 28 public 720p views per scene | Covered pixels with fixed support | Worst view needing detail | Peak fixed / other bins | Repeated fixed addresses on adjacent ticks |
|---|---:|---:|---:|---:|
| Gallery | 87.93% | 15.96% | 1,285 / 451 | 11,395 / 11,412 |
| Textured | 84.24% | 18.76% | 1,250 / 734 | 11,097 / 11,120 |
| Nocturne | 46.81% | 61.65% | 1,580 / 10,377 | 13,360 / 13,457 |

An independent rerun reproduced these counts. All 52,510,560 audited links passed the sampled checks. The three returns per scene repeated the same sets of bin addresses. Pixel shares are weighted by covered pixels. Peaks are independent. Repetition uses the ten adjacent pairs, including two repeated return pairs. No measurement of lighting reuse, GPU cost, filtering quality or invisible demand follows from these figures. A rejected bin may require many samples.

**Keep stable surface identity. Reject a design that sends every uncertified pixel back through second1.** That would affect over half the image coverage in some Nocturne views. Price fine geometry from the first build.

## What to borrow from Unity

Inspected the installed Unity 6000.7.1f1 project under `.cache/gi-unity67b/Library/PackageCache`, Core and URP 17.7.0. These are implementation observations. [Unity's overview](https://docs.unity.com/en-us/engine/6000.7/manual/lighting-overview/direct-and-indirect-lighting/lightmapping/surface-cache-gi-introduction) describes the quality tradeoffs.

* In Core `Runtime/Lighting/SurfaceCache`, `Estimation.compute` changes the sample sequence by patch and frame, gives new high-priority patches extra work and combines estimates over time. `PathTracing.hlsl` can reuse irradiance at bounce hits and request missing patches. `TemporalFiltering.compute` adds optional smoothing after initialization.
* In URP `Runtime/RendererFeatures/SurfaceCacheGIRendererFeature`, `SurfaceCacheGIRendererFeature.cs` builds a low-resolution lookup at one quarter of each dimension and upsamples for shading. Full-resolution work still exists. At 720p this gives 57,600 lookup locations. It does not imply a 16× frame speedup.
* The [Unity Duo replay](unity-duo.md) retained light after blackout and resealing. Avoid carrying old incident light across those events. Repeating the same 32 directions also cannot recover the [1,630 missed positives](secondary.md#independent-hidden-donor-check).

## Original implementation order (historical)

1. **Replace the read path.** In [the Vulkan recorder](../../../../src/rendering/surface_visible_vulkan.go), add an opt-in path that requests visible world patches at 320×180 for 1280×720. Keep the original triangle coverage and ordinary PBR at native size. Deduplicate requests by placement generation, primitive, side and local region. Keep a bounded world pool independent of camera turns. The request grid only prioritizes updates. Hidden donors and blockers stay in the world.
2. **Price the complete reconstruction.** Use the normal [stock](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_shade.glsl) and [Studio](../../../../src/materials/renderer_glsl.go) diffuse hooks. Try a compact local gather of current, compatible patch values. For thin surfaces, contacts and gaps in low-resolution demand, use a bounded same-side world lookup. Require actual support for every contributing tap, including across a divider on one face. Depth and normals alone cannot establish this. Count rejected taps, missing positives, fallback coverage, traffic and memory. No full-size per-pixel search, private-solve queue or silent dark fallback. If a cheap safe read cannot cover Nocturne, change the representation.
3. **Run the decisive comparison first.** Follow [Play](../../../../tools/gi-production/PLAY.md) and [Android](../../../../tools/gi-production/android/README.md) after the [device review](../CURRENT.md#active-integration). Extend the existing harness to identify the new path explicitly. Preserve untouched, matched off, mapped zero, frozen nonzero and live arms. Force the same allocation, address, guard and fallback work at zero. Use distinct nonzero values per placement and side to detect leaks and holes. Start with Gallery and Nocturne on Duo 2, then the textured pair and Windows. Windows integration and parity work can proceed while the phone is unavailable. Never run the old 32-ray Nocturne workload on the phone.
4. **Make the decision on total cost.** Use matched moving and idle blocks, identical geometry, point shadows, material sampling and native presentation. Charge displaced work, depth, cache maintenance, transient and retired storage. Reject changed off/zero pixels, leaks, lost positives or a cost floor leaving no live budget. Report remaining mean headroom as 3 ms minus measured mobile read cost. Verify paired P95 and idle independently. Keep [all targets](../ACCEPTANCE.md). One engineering day or two matched rounds, whichever comes first. A failed floor ends that approach immediately. A favorable floor only authorizes the live comparison.
5. **Connect live first bounce.** Reuse validated geometric hits, refresh current lamp visibility and donor shading when the lamp moves, and rotate a small sample set over frames. Accumulate only compatible estimates. Invalidate affected light before shading on closure, reopening, material changes or blackout. Preserve unrelated sources. Give newly exposed and changed patches current-frame work. Track generations, overflow, oldest debt and last GPU readers. Replay the hidden reflector, turn, first-frame switches, partition, motion, cuts and idle against second1 and independent linear references. Keep later bounces in P2.

## Reproduce this offline check

From the repository root at `70f19360f` plus this test, use the [saved public exports](visible.md#reproduce). SHA-256 prefixes for ceramic, textured and Nocturne are `7e16f0e99e2c`, `6f69015a4744` and `9da11bd9f627`. Confirm all three scenes ran. Without the input variable the Go test skips.

```powershell
$env:KAIJU_GI_CHART_INPUT = "$PWD\.cache\gi-chartcheck"
Set-Location src
go test -count=1 -v ./rendering/gi/charts -run '^TestSurfaceCacheCoverage$'
```

The initial coverage check establishes a reusable address opportunity and a large unresolved coverage cost. No image or time improvement at matched quality is claimed.
