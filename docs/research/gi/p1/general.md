# Ordinary materials and arbitrary geometry

P1 remains open. These are correctness runs from the restart at `97ec07f8d` on Windows and the physical Surface Duo 2. All new fixtures use ordinary material maps. The live device inspection found R8 already restored, matching the preserved APK SHA-256 `8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192`. Only the separate research package receives test builds.

## Saved fixtures

| Fixture | Meshes | Faces | Entities | Components | Editable / total project materials |
|---|---:|---:|---:|---:|---:|
| Gallery | 23 | 276 | 25 | 5 | 5 / 5 |
| [Textured pair](../../../../tools/gi-production/textured.py) in a separate Gallery | 25 | 916 | 27 | 5 | 6 / 6 |
| [Nocturne](../../../../tools/gi-production/nocturne.md) | 14 | 36,308 | 16 | 4 | 2 / 2 |

All three passed disk validation. The two new fixtures also passed live Stage validation. Nocturne preserves the source's vertex paint and repeated mesh addresses. The pair shares one curved mesh with repeated material UVs. It compares stock PBR with a Studio graph using the same nonconstant maps. The built-in stock reference is separate from the six project materials.

In the textured pair, reimport changed the width of both instances from 0.92 m to 1.00 m and back. The lamp stroke edit from 1.25 to 0.35 moved Play Z from 3.347 to 2.450. Edited and restored Play matched their corresponding production previews. Nocturne's live lamp edit moved Play Z from 2.349 to 1.450 and restored it. Keep P1 authoring open until the enabled path passes too.

Each ordinary Windows GI-off tour yielded 363 RGB records at 1280 × 720 with matching raster, 360 distinct hashes and exact repeats at ticks 370–372. This verifies motion and the wraparound. It does not establish parity against the pre-GI engine.

## Original material texels and local shadows

The opt-in Vulkan path retains complete constant RGBA8 textures in a bounded storage buffer and reads the wrapped UV address. All varying images stay on the ordinary filtered samplers. No channel overrides or substituted material values. The three projects use the same engine and shader generator. [Raw control records](general-controls.zip) include the failures, representative build IDs, image digests and cube markers. Reproduce the frozen chart controls with `AFTERLIGHT_POINT_SHADOWS=1` and `AFTERLIGHT_MATERIAL_TEXELS=1` on Windows. For the chart APK and `receiver_pixels.py`, pass `--point-shadows --material-texels` and specify the corresponding verification scene. Archive SHA-256 is `bf5fedac9215068e8e6e41c9ab4caa45c3594cc44f4175dec16de4f2cab11ad8`.

| Fixture | Mirrored images / bytes | Group headers | Windows moving frames matching disabled and zero | Duo 2 stationary | Placement pixels changed on display |
|---|---:|---:|---:|---|---:|
| Gallery | 3 / 49,152 | 2 | 363 / 363 | Pass | 895,714 |
| Textured pair | 4 / 65,536 | 4 | 363 / 363 | Miss | See failed record |
| Nocturne | 3 / 49,152 | 1 | 363 / 363 | Pass | 741,755 |

The first trial omitted the preloaded white map. Both disabled launches disagreed. The corrected upload retains 16,384 initial CPU bytes until promotion, edit or retirement. The extra fourth image on the pair is a stock default loaded before the instance override. These counts describe storage. Actual draws still use the varying albedo, normal and roughness maps. The GPU allocation was 2,097,152 bytes. One 512² D16 point cube accounted for another 3,145,728 bytes on Windows or 3,194,880 on the phone. Measure both separately from GI, including incremental costs if GI requires them.

Independent offline verification matched all 1,089 moving disabled frames to the shadowed image controls and the same 1,089 zero frames, with placement gains on every frame. Run `python -B tools/gi-production/verify/chart_tour.py textured .cache/gi-buffer2-textured --point-shadows --material-texels --original-off .cache/gi-cube4-textured-off-tour.log`. Use cube3 for Gallery and cube4 for Nocturne. The three stationary phone trials supplied 144 valid pairs of material and shadow records. The textured pair failed despite stable display samples. At tick 65 the first disabled launch changed 190 pixels by up to 110 codes. At tick 90 the second changed 43 by up to 60. Both rectangles intersect the Studio ceramic near its base. This alone cannot establish the failing shader operation.

With `KAIJU_TEST_VULKAN=1` run `go test -count=1 -v -run '^TestMaterialTexelEditVulkan$' ./rendering` from src. Queued and raw edits on the RTX 4080 SUPER and AMD Radeon Graphics verified 128 actual bytes before and after edits and reload, invalidation on the same image, descriptor fallback, requalification and eviction. No fragment shader executes during this test.

## First mobile controls

Each launch samples the same stationary view at ticks 60–69, 90 and 120 and three displayed frames. Each pair below reports the number of distinct hashes in the first and second disabled launch. The pixel column is the worst count differing from tick 60 within either launch. A valid result requires each arm to stay constant and both launches to match.

| Test | Renderer | Display | Changed pixels | Result |
|---|---|---|---:|---|
| Ordinary Gallery | 10 / 11 | 3 / 3 | 401 | Miss |
| Explicit gradients | 9 / 9 | 3 / 3 | 361 | Miss |
| Nocturne | 1 / 1 | 1 / 1 | 0 | Pass for this disabled pose |
| Textured pair | 5 / 5 | 2 / 3 | 217 | Miss |
| Trilinear, all anisotropy off | 9 / 10 | 3 / 3 | 315 | Miss |
| Early fragment tests | 10 / 11 | 3 / 2 | 368 | Miss |
| Reordered material slots | 10 / 7 | 3 / 3 | 265 | Miss |
| Only constant shadow indices | 10 / 9 | 3 / 3 | 2,935 | Miss |
| Nearest at mip zero for solid images | 9 / 9 | 3 / 3 | 345 | Miss |
| Pipeline optimization disabled | 9 / 11 | 3 / 3 | 412 | Miss |
| Wrapped UV with original gradients | 11 / 12 | 3 / 3 | 2,057 | Miss |
| Single mip for solid images | 10 / 11 | 3 / 3 | 284 | Miss |
| Single mip with linear tiling | 4 / 3 | 2 / 2 | 35 | Miss |
| Graphics fence before each return | 11 / 7 | 3 / 3 | 330 | Miss |
| No GI instructions or bindings | 12 / 12 | 3 / 3 | 2,081 | Miss |
| Only final 1 × 1 mip of solid images visible | 7 / 9 | 3 / 3 | 338 | Miss |
| Single-sample shading disabled | 12 / 8 | 3 / 3 | 506 | Miss |
| Gallery with endpoint channels forced by view | 1 / 1 | 1 / 1 | 0 | Diagnostic only |
| Textured pair with same endpoint treatment | 1 / 1 | 1 / 1 | 0 | Diagnostic only |
| Alias equal channel reads | 11 / 10 | 3 / 3 | 440 | Miss |
| Integer texel fetch on terminal mip | 12 / 12 | 3 / 3 | 1,636 | Miss |
| Terminal mip read at vertices, disabled and zero arms | 1 / 2 | 1 / 2 | 48,380 | Miss |
| Mutable BGRA view with inverse swizzle | 5 / 4 | 3 / 1 | 33 | Miss |
| Distinct images in one allocation | 7 / 11 | 3 / 3 | 483 | Miss |
| Checked copy submission and transfer-to-host synchronization | 9 / 10 | 3 / 3 | 374 | Miss |
| Same, with bound image and mip verification | 9 / 11 | 3 / 3 | 532 | Miss |
| Shared layered image, individual views and verified mip bytes | 11 / 10 | 2 / 3 | 412 | Miss |
| Point shadow cube, all four arms | 7 / 7 | 3 / 2 | 550 | Miss |
| Gallery with chart interface and restored shadow slots | 10 / 8 | 3 / 3 | 264 | Miss |

The gradient comparison reproduced the [earlier failure](resume-verification.md). It changed all 363 desktop frame hashes and did not stabilize Android. The temporary shader edit was reverted. Nocturne has no authored texture coordinates. Its result alone cannot explain the cause of the other failures.

The trilinear build changed Vulkan sampler creation only, keeping the ordinary Gallery archive. For the early-test trial the Studio compiler emitted `early_fragment_tests` for every opaque PBR surface. The slot trial reordered the four Studio layout entries after sorting, moving emission last and keeping the generated selector and binding metadata together. The first slot trial lost PID verification and was discarded. Both complete launches on retry failed. Restore the standard sort. Neither change altered a Windows tour digest.

The raster light producer assigns shadow indices only to the directional caster. An independent audit found that the generated PBR module could still dynamically index two shadow arrays even though logical device creation does not request that feature. Omitting the two unreachable local shadow branches changed Plaster fragment SHA-256 from `59689ac695fa7150e668c8b147e1f4987fade12c6bb90acad98d1ff6299f200e` to `ec069f7c696ae2d3e4c891eb4b0d4e8b923ef286989ce87cc812604c12b5a832`. Disassembly retained all four material indices and six constant cascade accesses. All 363 desktop frames matched. The mobile failure persists. No general point-shadow fix is implied.

The shader binding regression caught the missing point and spot branches. Restore both with static sampler indices for all 20 valid slots and retain the ordinary light loop. The seven native variants passed SPIR-V validation. Opaque module size grew by 9.9%. Time and the missing local shadow producer remain open. The first GI-free capture lost launch verification. Only the complete retry appears in the table. The endpoint comparison used a Vulkan view mapping of zero and one only for byte-verified uniform uploads. This can remove all physical color reads and mask edits. It stays diagnostic.

The vertex comparison was a four-launch chart test. Its displayed counts above pair the two disabled launches, while the worst change was in the zero arm. Inspect each mode in the archive. In the allocation test the first launch logged the white, textured, black and normal images in one 2 MiB block at offsets 0, 45,056, 159,744 and 204,800. Every range was disjoint and 4 KiB aligned. This rules out distinct allocations as a necessary cause. The original shader still sampled all four textures.

The [ordinary readback](../../../../src/rendering/gpu_device_texture_vulkan.go) now checks submission, explicitly makes transfer writes visible to host reads and restores layout in one submission. In the subsequent measurement the first proof lost 111 descriptor markers. Discard it. Losslessly packed records validated 360 descriptor slots in each launch, the exact four base images and 29 mip levels across processes. The later layered test kept the same active sampler objects and placed the three 64² maps in distinct layers of one physical image with one ordinary view per layer. The varying 128² map used its own array. All bytes passed again. Added image storage was 1,277,952 bytes, or 1,365,376 with readback. These diagnostics rule out corrupt upload, separate allocations and distinct 64² images as necessary causes.

## Ordinary point shadows

Use the [Windows images](general-shadow.zip) and [control logs](general-controls.zip). Set `$env:AFTERLIGHT_POINT_SHADOWS="1"` with the charts receiver for each matched arm. The renderer records six 512² D16 faces for each of up to two requested points. Each complete cube used 3,145,728 allocated bytes on Windows. Keep this in the general rendering ledger. No box, material-name or light-index assumptions enter the renderer. Static instance batches, unready geometry and older caster programs require explicit fallback. The original depth program expects only a signed cascade. Optimized Studio shaders removed the name of a replacement push block, so the second build correctly fell back but failed the comparison. The third uses an unsigned selector in both native and Studio depth shaders and reproduced all three first-build Gallery images.

| Windows idle frame 012 | Pixels darker than ordinary unshadowed off | Brighter with frozen bounce | Mapped zero equals shadowed off |
|---|---:|---:|---|
| Gallery | 73,562 | 895,565 | Yes |
| Textured | 142,639 | 897,586 | Yes |
| Nocturne | 102,629 | 551,964 | Yes |

Run `python -B tools/gi-production/verify/point_shadows.py --control .cache/gi-resolve1-gallery --shadow .cache/gi-cube3-gallery`. The independent Gallery comparison matched all 791,521 nonmetal interior classifications. Across all light-facing pixels, 886 expected shadows showed no visible decrease and 306 extra pixels darkened. The model reproduced all but 336 decisions, 333 on metal. Depth bias and quantization remain significant. The pose exercises only three cube directions. The 363-frame Gallery tour matched off with zero at every tick and changed all placement frames. Use `python -B tools/gi-production/verify/chart_tour.py gallery .cache/gi-cube3-gallery --point-shadows`.

On Android add `--point-shadows` to both the chart session build and pixel verifier. The first package lost its link flag when choosing a session and failed validation. The corrected `cube3b` trial produced 48 complete cube markers at 3,194,880 bytes. Both off and both active arms flickered. Keep mobile shadow appearance and performance open.

## Mapped Windows controls

Use [the comparison declarations](general-trials.md). One frozen RGBA16F atlas and a per-instance table feed stock and Studio opaque PBR. The vertex shader supplies a perspective-correct address and flat center bounds. Only conflicting mesh vertices split. The fragment shader clamps once and uses one level-zero bilinear lookup. For these controls the runner's `live` name selects **zero** and `lookup` selects repeating linear RGB placement markers. Neither solves light. A brighter frame proves that some coverage is active. It cannot prove individual placement identity or visibility.

| Windows build | Faces | Texels | Zero matches off | Marker brighter | Off differs from earlier game |
|---|---:|---:|---:|---:|---:|
| chart2 Gallery | 276 | 19,132 | 363 / 363 | 363 / 363 | 0 |
| chart1 textured | 916 | 19,360 | 363 / 363 | 363 / 363 | 44 |
| chart3r Nocturne original geometry | 36,308 | 112,172 | 363 / 363 | 363 / 363 | 297 |

The early chart1 build predates the restored local shadow slots. The textured difference repeated exactly over two full captures. Fifty pixels on the stock ceramic differed by one code in one channel. An independent control rebuilt the original stock shader pair at `97ec07f8d` with the current compiler and updated only the associated metadata. The original executable and authored assets stayed identical. Its off frames matched chart1 off **363 / 363**. The packaged control archive hash is `938478d0a67ac68b0d27cc3f3e1ce93a526b54f17f49137aa17ed65ea0190ae9`. The preserved stock opaque fragment has 47 fused multiply-add instructions and a fresh compile has zero. This isolates recompilation drift. It does not attribute the drift to a specific instruction.

The initial Nocturne attempt failed explicitly on virtual geometry. The full-source comparison selects the built-in original view in all arms. It retains hidden placements and uses the original vertex and index data in both the receiver and rasterizer. Its differing frames against ordinary paging still need resolution. The first Android source run changed up to 107 off pixels by tick 69 and then failed on projected overlap. Desktop replay of each possible fused product in the 2D orientation test reproduced the failure on a shared edge. Preserve exact endpoint ties and round both products before subtraction.

Run `python -B tools/gi-production/verify/chart_tour.py SCENE PREFIX` on the saved off, live and lookup logs. Include `--original-off FILE` to require a specific original. Use `gallery .cache/gi-chart2-gallery`, `textured .cache/gi-chart1-textured` and `nocturne .cache/gi-chart3r-nocturne` for the rows above.

## Address and filter controls

At 4 texels/m the [chart builder](../../../../src/rendering/gi/charts/layout.go) welds exact positions within each placement, projects connected consistently oriented faces and checks projection overlap before packing. The compact version clamps to the first and last texel centers at level zero instead of allocating an extra ring. The CPU check covers chart bounds, orientation, packing, original index coverage and placement isolation. It does not establish GPU filtering precision, tap visibility or lighting quality.

| Input | Faces | Charts | With rings | Compact |
|---|---:|---:|---:|---:|
| Curved pair alone | 640 | 12 | 484 | 228 |
| Pair in Gallery | 916 | 150 | 26,664 | 19,360 |
| Nocturne | 36,308 | 6,987 | 238,398, rejected | 112,172 |

Nocturne has 3,303 minimum 2 × 2 charts. A 512 × 256 image leaves 18,900 unallocated texels after compact packing. The larger diagnostic surface only sized the rejected candidate. At eight bytes per texel the allocated image costs 1,048,576 bytes before driver alignment. This does not provide one transport site for every texel within the illustrative 32,768-site allocation.

The [independent filter test](../../../../src/rendering/gi/charts/isolation_test.go) supplies exact center values on 192 probe positions. Disjoint patches and opposite thin walls reproduced the binary controls. A continuous floor under a divider leaked as much as 0.84375 of unit illumination, or lost as much on the positive side at a different placement. The connected U lost and leaked 0.375. Atlas allocation isolation alone cannot address these errors.

Nocturne required 95 extra vertices over 58,196 distinct originals. FP32 preserved winding. UNORM16 collapsed 231 faces and reversed 39. The corrected contact clipping found 26,404 touched cells and 12,620 complete parallel splits with taps on both sides. Two 2 × 2 regions per such split require 100,960 more texels. Retire that allocation. A same-side edge redirect passed the binary probe controls where supported but displaced an affine signal by up to 0.210938 m.

Direct center coverage counted 112 / 228 in the ceramic pair, 19,248 / 19,360 in the textured room and 99,757 / 112,172 in Nocturne. Of the 12,415 unsupported Nocturne centers, 31 had ambiguous nearest projections. Keep all nearest extensions separate from direct hits. The full-source run reported 6,285,168 bytes of duplicated vertex attributes alone and 6,419,300 GPU bytes including publication. The separate CPU geometry estimate is 3,084,020 prepared and 4,391,108 peak bytes. These figures omit renderer tables, base geometry displaced by forcing originals, retirement, allocation overhead and uncollected garbage. No peak qualification.

Run `python -B tools/gi-production/verify/chartcheck.py` from the repository root. Set `$env:KAIJU_GI_CHART_INPUT="$PWD\.cache\gi-chartcheck"`, then run `go test -count=1 -v ./rendering/gi/charts` from `src`. The saved input check skips if this variable is unset.

## Visibility and real contact counts

[World-cell comparison](../../../../src/rendering/gi/charts/world_cells_test.go) uses the same floor probes and a hidden downward-facing emissive square with five different divider positions. Its 16,384-ray reference per probe has a maximum estimated standard error of 0.000732. The quarter-metre directional grid leaked in 15 probes. Rejecting every blocked connection with an exact ray removed leakage and lost 12 of the 60 positive probes. With the wall removed all 120 probes were supported and positive. Blackout was exact. The same face and same normal can require two different illumination values within one cell.

The [saved geometry audit](../../../../src/rendering/gi/charts/world_cells_saved_test.go) counted 12,639 occupied cells in Gallery, 12,759 with the textured pair and 21,642 in Nocturne. The last scene has 163,407 positive-area face-cell fragments. Six unmerged lobes per fragment, double buffering and the remaining modeled pools would cost 40,405,120 bytes with RGBA16F or 32,561,584 with RGB9E5. Both exceed the estimated allowance before driver uncertainty. This rules out that primary representation. Later-bounce use needs a separate spatial and angular error check.

[Convex regions](../../../../src/rendering/gi/charts/domains_test.go) split the projected geometry at contacting segments and concavities. For rectangular floor regions each side uses its own limiting values just inside the boundary. With independently sampled taps and probes, the sealed side stayed zero. Absolute error divided by total reference light was 1.66% sealed and 2.06% open. Energy was 100.50% and 101.75%. The maximum estimated tap error was 0.000542. This checks 120 probes per state and only rectangular regions. Saved mesh results count geometry and storage before any change to the primary raster.

| Fixture | Full region triangles | Region texels | Faces split by local intersections | Local triangles |
|---|---:|---:|---:|---:|
| Ceramic pair alone | 1,424 | 596 | 0 | 640 |
| Pair and room | 1,986 | 21,716 | 25 | 1,174 |
| Nocturne | 213,065 | 362,417 | 18,355 | 160,402 |

Nocturne exceeded 131,072 texels and had three reversed or collapsed regions. The [local alternative](../../../../src/rendering/gi/charts/local_support_test.go) cuts only intersected faces. This removed the three orientation failures but yielded 44,475 common corners plus 253,671 contact corners before welding, density subdivision and conformity. Per-face local intersections have up to 0.398% relative area residual. Neither estimate resolves the 418 ambiguous and 2,107 coplanar pairs. Runs with these counts are rejections, even if the tests that reproduce them pass. Run `go test -count=1 -v ./rendering/gi/charts -run 'TestWorldCells|TestDomainEmitter|TestSavedMeshes'` with the saved input variable above.

## Frozen first-bounce images

The [reference captures](general-reference.zip) came from the same ordinary Windows 1280 × 720 games. Each off PNG also serves as its identical zero PNG. The manifest lists all three hashes. The initial reference rejected a nonzero emission scale. The corrected evaluator samples the actual emissive map as well as outgoing reflected direct light. Its CPU test covers emission with no lamps, a black donor, and a closed blocker. The Windows Gallery and textured reference reruns wrote explicit counts after release logging suppressed the informational message. Their images matched the first captures byte for byte.

| Scene | Rays per valid center | Valid | Unsupported | Positive | RMS incident / π | RMS standard error | Pixels changed vs off |
|---|---:|---:|---:|---:|---:|---:|---:|
| Gallery | 1,024 | 19,132 | 0 | 6,526 | 0.085650 | 0.000700 | 895,492 |
| Textured pair in Gallery | 1,024 | 19,248 | 112 | 6,592 | 0.084876 | 0.000731 | 897,417 |
| Nocturne, full source | 256 | 99,757 | 12,415 | 30,271 | 0.019170 | 0.000925 | 543,940 |

This isolates the first bounce with a frozen light and independent fresh cosine rays at actual projected centers. The [diagnostic evaluator](../../../../src/rendering/gi/chartref/evaluate.go) keeps no visibility graph. Its error estimate covers sampling only. It uses geometric normals and the existing base, ORM and emission tile sampling with vertex paint. It omits directional normal-map effects and cannot establish the accuracy of the full graph, filtered edges, direct shadows or later bounces. Unsupported texels stay zero for this screen. In Nocturne, 914 displayed pixels decreased in at least one channel. The visibly unshadowed direct light and unsupported centers preclude a quality pass. Never score time or residency from these CPU reference runs.

From the root, build fresh projects with the matching SDK. For each scene use a separate folder per arm. For example:

```powershell
$env:AFTERLIGHT_CAPTURE = "$PWD\.cache\gi-gallery-reference"
python -B tools/gi-production/desktop.py reference --receiver charts --route idle --project .cache/gi-ref2-gallery
```

For Nocturne also specify `--reference-rays 256`. For the two matching controls, run `off` and `live` with `--reuse` and separate capture directories. Live here selects zero. Check for all expected faces, no fallback and one update in the reference. The runner refuses reference timing and moving routes.

## Ambient occlusion with added light

The packed ambient share has only 31 intervals. Allowing the new diffuse term to change this share attenuated pre-existing direct and specular light in some pixels. The shared PBR shader now computes the share from the pre-bounce inputs. Compare [the corrected images and logs](general-resolve.zip) to [the earlier images](general-reference.zip). The on-disk archive for the corrected set has SHA-256 `72b4959856cabf921e7ad1990cf18e7e1667db2f62928a41868acdaf0a48aee5`.

| Windows frame 012 | Changed vs previous reference | Brighter than disabled | Any channel decreased vs disabled |
|---|---:|---:|---:|
| Gallery | 829 | 895,492 | 0 |
| Textured | 804 | 897,417 | 0 |
| Nocturne | 17,650 | 545,099 | 0 |

Independent replay confirmed all disabled and zero images were unchanged, identical light estimates with unchanged standard errors and elimination of all 914 decreases. Run `python -B tools/gi-production/verify/chart_resolve.py --scene nocturne --before .cache/gi-ref2 --after .cache/gi-resolve1`. For gallery and textured add `--before-reference .cache/gi-ref3`. Four regression tests include the prior failure. This covers one frozen frame. Motion, the other material terms and the phone still require verification.

## Moving material and shadow controls

All trials use 1280×720 source geometry, native presentation, six point-depth faces on powered frames, and the same ordinary PBR programs for disabled, mapped zero, placement color and repeated disabled launches. The legacy mode name `live` means **frozen zero** in these chart captures. No updated illumination or scored performance. Each moving launch records ticks 10–372 including 327 powered and 36 dark samples. The verifier checks the camera and lamp, full geometry, fixed allocations, depth publication, actual material path counters, loop closure, exact RGB digests for zero and both disabled launches, and positive placement deltas. It cannot establish the correctness of every pixel from brightness alone.

| Duo 2 build | Observation |
|---|---|
| motion1 Gallery | All four launches passed with the texel buffer enabled. |
| motion1 textured | 10 zero and 15 repeat-off mismatches on 17 distinct ticks, 14 in blackout. Placement stayed positive but disagreed with the later two builds at tick 357. |
| motion1 Nocturne | Rejected at the first mapped frame. 112,168 sites instead of 112,172. The partial record is intentional. |
| round1 Nocturne | Rounding each normal cross product before subtraction restored the same axis selection on ARM64 and desktop. All 36,308 faces, 112,172 sites and four launches passed. |
| slots1, slotmotion1 textured | The shared shader now declares three directional and two cube samplers, matching the actual resources. All twenty light entries remain. All 48 stationary samples, 12 display digests and four moving launches passed with the buffer enabled. |
| bare1 textured resume | Identical slots1 archive and stationary digests with ordinary image samplers. The earlier interrupted attempt produced no result. |
| bare2 textured | Launch rejected before sampling. The Go request decoder still required the buffer. The corrected version accepts either setting and checks actual use separately. |
| bare3 textured | Four complete launches. All 1,452 RGB digests and sums match slotmotion1, with 22,308 ordinary slots by tick 372, no mirrored slots and a 64-byte inactive header. The regenerated archive has different IDs. |
| bare3 Gallery | All four launches match motion1 Gallery, with 20,144 ordinary slots and no mirrored slots. |
| bare3 Nocturne | Failure with ordinary samplers. Both off streams match round1. Zero differs at ticks 12, 20, 301, 304, 311 and 351 and breaks loop closure. The positive placement arm differs from round1 at 19, 31, 37, 45, 82 and 101. All 1,452 poses, cube states, slot totals and GI counters agree. |

The [moving controls](general-motion.zip) contain the successful, differing and incomplete runs, including Windows logs. SHA-256 `6c76d8dbd195af663e8223ffecdb0dc0200db6b5717ecd26ab664cd385f975ae`. To replay a moving phone stream, extract and run `python -B tools/gi-production/android/chart_pixels.py --replay gi-bare3-nocturne-duo.json --ordinary` from the checkout with the extracted file path. This example must fail. Omit `--ordinary` on mirrored captures. The earlier partial Nocturne file contains two launches. It was rejected after capture when checking the first mapped frame. To capture, build a session with `--charts --point-shadows` and install the research package as receiver `charts`. Replace `--replay FILE` with `--serial SERIAL --apk APK --scene SCENE --output NEW.json`. For the mirrored control add `--material-texels` to the build and omit `--ordinary` on capture. For Windows use `tools/gi-production/verify/chart_tour.py SCENE PREFIX --point-shadows --material-texels` on the corresponding three logs.

Independent replay confirmed agreement of every moving Gallery and textured digest with the preceding successful controls and identified the placement differences in Nocturne. The shadow table change resolves the short textured reproduction. It does not prove a specific driver or compiler fault. Keep texture edit, lifetime, multilight, binary compatibility, sustained use and moving picture review open. The stock and Studio desktop checks use 363 ticks per arm, with 276/916/36,308 faces and 19,132/19,360/112,172 allocated sites.

## Geometry and filter support

In `src`, set `KAIJU_GI_CHART_INPUT` to the saved chart inputs and run `go test -count=1 -v ./rendering/gi/charts -run 'TestStrip|TestFiniteContact|TestSavedMeshes/nocturne|TestSpan'`. These are ceiling and capacity diagnostics. For complete dividing chords the two trapezoids interpolate independent one-sided limits. The synthetic emitter screen gave zero sealed leak with 1.446% sealed and 2.062% open error and 100.608% and 101.747% energy. Partial chords need different support.

Nocturne exterior clipping retained 80,162 polygons. Extending lines led to 185,929 regions and 31 unresolved cells. Finite cuts through the exact hulls of 1,448,365 nearest eye and lamp samples appeared to need only 14,193 regions after four refinements. Full retained geometry still needed 258,072 regions with 959 unresolved after five. The observed hull cannot guarantee valid support at an unobserved query.

| Mask per cut cell | Mask bytes | Nearest resolved / overflow | With overdraw resolved / overflow |
|---|---:|---:|---:|
| 8×8 | 211,232 | 172,082 / 650 | 682,382 / 3,488 |
| 16×16 | 844,928 | 364,866 / 188 | 1,599,219 / 1,581 |

These are independent per-bin assignments. Even choosing the lower-count axis per cell, a separate finite trapezoid sweep needed 214,809 regions, or 220,005 samples with shared regular taps and one per exceptional region. Only 23,829 regions were touched in the nearest-hit test. 708 hits lay within the chosen side uncertainty margin. Ignoring the extra projected chart perimeter still needed 187,858 samples. Reject dense allocation per region. The count alone cannot rule out sharing within connected support.

## Frozen lookup and ordinary pass costs

[Offline evidence](general-cost.zip) SHA-256 `9285fee95b136415097dd661aacb1c7242e1e0ff2d4da0834aea1dc12f0c94e7`. The four Windows timing folders, one Duo folder and Nocturne moving capture all passed replay after extraction. The same-archive Nocturne `slots3` control restored the full RGBA8 mirror with the smaller shadow interface. Its 1,452 RGB digests and sums match round1. The 2,097,152-byte buffer remains necessary on this tested mobile path. No change to varying texture sampling.

Repeated launches at 1280×720 compare GI off and the frozen placement colors, with ordinary image sampling on both arms, no readbacks and no stationary reuse. Each route has three four-launch blocks (ABBA, BAAB, ABBA), 32 warm intervals followed by 120 measured, with 720 matched differences. Six point shadow faces, one opaque, combine and blit per submission. The first textured timing validator required the selection-free optimization even with stock PBR. Its replacement verifies the entire selection trace, full combine for textured here. Nocturne additionally dispatched sky visibility on submissions 62–64 of every moving launch. Preserve that work. The first Nocturne log was revalidated after fixing its verifier and the trial resumed. Capture separate CPU recording, presentation and pacing, with individual acquire and fence waits unresolved.

| Device, scene and build | Moving off mean | Moving Δ mean / paired P95 | Idle Δ mean | Moving / idle GPU Δ mean |
|---|---:|---:|---:|---:|
| RTX Gallery floor1 | 0.336 | 0.007 / 0.175 | 0.016 | 0.012 / 0.009 |
| RTX textured floor2 | 0.380 | 0.019 / 0.279 | 0.017 | 0.010 / 0.010 |
| RTX Nocturne floor1 | 0.564 | 0.259 / 1.060 | 0.269 | 0.219 / 0.219 |
| RTX Nocturne local1 | 0.496 | 0.027 / 0.323 | 0.029 | 0.022 / 0.019 |
| Duo 2 Gallery floor1 | 29.354 | 4.411 / 12.177 | 3.165 | 4.418 / 3.128 |

Times are ms. Gallery off GPU spent 20.154 in opaque, 8.454 in combine, 0.599 in point depth and 0.076 in blit on average in motion. Moving host differences by block were 1.702, 1.744 and 9.788. Idle off alone averaged 34.380 ms. Observable drift includes common passes. No claim about clock or temperature causation. The placement check misses both incremental and whole-game mobile targets and includes no solver.

The Nocturne device-local preference uses the same 05d20620… game archive and ordinary coherent mapping with unchanged lifetime guards. The four buffers in the diagnostic rerun used 2,245,344, 91,548, 875,256 and 1,110,000 bytes. All 1,089 Windows RGB records matched host1. GPU opaque idle Δ fell from 0.214 to 0.019 ms. Keep the fallback when a local mapping is unavailable. The sampled comparison excludes rebuilding or retiring any allocation.

**Publication proof.** Gallery publish1 produced the same 1,089 RGB records as slots2 on Windows. The new compute shader maps texels to FP32 input values and writes an RGBA16F transfer source with a compute-to-transfer barrier. The graphics submission and upload fence own descriptors and staging through completion. This implementation dispatches once at allocation and creates a private pipeline at that point. The Gallery estimate is 637,784 CPU and 2,638,016 GPU bytes including image staging. The initial submission is outside the warmed timestamp interval. It cannot price per-frame updates, dynamic lifetime overlap or live light.

To replay use `python -B tools/gi-production/desktop_chart_cost.py --replay DIR` for a Windows folder and `python -B tools/gi-production/android/chart_cost.py --replay DIR` on the phone folder. To collect new measurements use `--scene SCENE --point-shadows --output NEW` with `--project DIR` on Windows or `--serial SERIAL --apk APK` for the installed `session --chart-cost --point-shadows` build. Keep `--material-texels` consistent in both build and capture for the separate buffer comparison. To repeat publication use `AFTERLIGHT_CHART_COMPUTE=1` in Windows chart captures or `--chart-compute` with Android `--charts`. Preserve the source control logs and compare every RGB hash and sum across methods.

## Combine work and the disabled baseline

[Archived records](general-combine.zip) SHA-256 `a28767748cb586003c3576ac830765e99f5374ba1a71e3b5732e2bef4de6c1ec`. Replay the two Windows and three Android directories as for general-cost, then run `android/chart_pixels.py --replay gi-bound1-gallery-duo.json`. All six replays passed. Retain the first empty idle log in the rejected directory. The research activity lost foreground after all moving launches. The resumed trial used the identical installed APK. Short measurements in ms, off versus frozen placement with point shadows. No moving source update.

| Configuration | Moving off GPU | Off opaque | Off combine | Moving Δ mean / paired P95 | Idle Δ mean |
|---|---:|---:|---:|---:|---:|
| Windows Gallery bound1 | 0.226 | 0.108 | 0.043 | 0.110 / 0.996 | −0.044 |
| Windows textured stock1 | 0.287 | 0.116 | 0.104 | 0.142 / 0.755 | 0.116 |
| Duo 2 Gallery bound2 | 30.983 | 25.598 | 4.421 | 2.653 / 9.501 | 1.738 |
| Duo 2 textured floor2 | 45.985 | 26.833 | 18.206 | 4.532 / 18.702 | 0.208 |
| Duo 2 Nocturne floor2 | 82.415 | 70.142 | 9.812 | 4.600 / 33.870 | 0.478 |

The ambient occlusion bound preserved Gallery's 1,089 desktop and 1,452 mobile image records. Off combine fell from 0.104 to 0.043 on Windows and 8.454 to 4.421 on Duo 2. Off opaque on the phone rose from 20.154 to 25.598. This comparison cannot attribute the total difference to the shader. Reverse run order and check thermal state. The separate stock selection proof preserved all 1,089 Windows images of the textured pair. Every submission used the selection-free combine, reducing that pass from 0.133 to 0.104. Keep the outliers in the host timings. Nocturne used the material buffer and five sky visibility updates per moving launch on Android. All three mobile rows miss at least one target.

## Camera demand and isolation

The one-sided kernel test reduced 220,005 sites to 203,776 on Nocturne. Even connecting all positive unslit interfaces wider than twice the chosen FP32 clearance needs 135,257, exceeding 131,072. Retire the allocation for this decomposition. The 16 pixel screen tile control groups real primary hits on the same original face and placement. Its view membership expires when the camera changes. World-space donor transport must still include hidden objects.

Run `TestVisible` with `KAIJU_GI_VISIBLE_FULL=1` and the saved geometry and mobile logs. The three camera streams matched 363 poses each. Over 876,847,636 first hits the peak raw counts for Gallery, the textured pair and Nocturne were 4,722, 5,933 and 18,961. Peak tile occupancies were 9, 18 and 83. The 24 audited poses matched original CPU ownership and depth with zero occluded connections among 19,519,856 tested. Their peak guarded demands were 4,735, 5,941 and 19,332. Two 720p R32 images and 56 bytes per site would consume 8,455,392 bytes at that last peak before scheduling, hidden lighting, geometry and retirement. The single-tile synthetic stress lost about 30% in absolute luminance accuracy. Nocturne anchor radius reached 0.8842 m. Treat these as geometry counts only. Spatial accuracy, ambiguous surfaces and GPU coverage remain open.

## Reuse and overdraw

[Archived captures and command records](general-stationary.zip) SHA-256 `42a466677f32fc3cd371066388d52e8b012072591a9166ed9b9828c93b138142`. These are short controls, including failed attempts. Use [visible demand](visible.md) for the separate CPU receiver tests.

**Attachment reuse.** The Vulkan option checks shader reads and writes, every ordered caster, the current frame's packed instances, attachments, descriptor generations, sky update and atlas identity. Recheck after the last uniform flush, immediately before submitting the sorted batch. Keep the full redraw available until that choice. Even on a match, execute the original shadow faces, transitions, combine and blit. Timestamps exclude the unexecuted pair and include the transition command. Reject changed camera, light, map, mesh, instance order, program, post history, storage, view, unknown draws and failed or partial submissions. Proof is opt-in, independent of the scene. Unproven pipelines still draw.

The first audit accepted 720 idle trials on Windows but exposed a possible untracked raw texture write, a reload race and unequal storage headers across fence slots. Reject the initial design. The next stricter attempt missed 80 of 120 idle submissions per arm. Different fenced sky dispatch parameters explained all 80 in the detailed Gallery trace. Initialize padding and clear only expired dispatch metadata after the slot fence. Use one immutable header range after all rotating writes. Changed visible lists use the fenced rows and force a full draw. Windows atlas header increments were 736, 800 and 320 bytes in scene order. Two keys consume about 292 kB before driver and allocation costs.

Run `python -B tools/gi-production/verify/stationary.py PROJECT` for the forced proof and add `--reuse` for the opt-in game. This also needs the locally built EXE and game.dat matching the hashes in the logs. With the same executable and archive in each pair, redraw4 and repeat4 each recorded 120 samples per mode and route per game. All 720 stationary samples reused and all 720 moving samples redrew. Nocturne's extra sky submissions and its partial visible lists forced redraw. Across the separate three-arm moving captures, reuse4 matched all 3,267 RGB records against bound1 Gallery, stock1 textured and local1 Nocturne. The nine single idle images matched forced redraw at tick 12.

| Windows frozen placement | Idle full GPU → reuse GPU ms | Idle frame ms | Record ms |
|---|---:|---:|---:|
| Gallery | 0.228 → 0.122 | 0.922 → 0.856 | 0.299 → 0.318 |
| Textured | 0.296 → 0.183 | 1.000 → 0.914 | 0.303 → 0.319 |
| Nocturne | 0.439 → 0.197 | 1.093 → 0.851 | 0.250 → 0.247 |

Preserve the earlier 2.150 ms Nocturne reuse4 host mean. It did not repeat under the matched executable check. One pair cannot establish a sustained benefit. Neither trial includes an updating GI solver.

**Physical checks.** Gallery's compute publication matched all 1,452 original moving digests. The separate textured stock selection trial failed the first disabled frame at tick 357, with RGB sum 260,008,239 versus 260,050,365 for zero and repeated off. The other 1,451 images matched bare3. Withhold the stock phone timing. The Gallery stationary proof initially rejected presentation. The swapchain reports suboptimal delivery with unchanged drawable extent. Follow the renderer's existing extent check and invalidate on any resize. After an interrupted ADB connection the complete restarted proof and reuse trials matched 1,500 images on one game archive. Replay with `android/chart_pixels.py --replay gi-staR3-gallery-duo.json --stationary reuse --redraw gi-retry-staP2-gallery-duo.json`. The two APKs include different revisions of dormant diagnostic hooks. Repeat on a single source revision before any release claim.

**Overdraw.** Use `KAIJU_GPU_STATS=1` separately from timings. The counts1 and depth1 Windows runs used the actual 1280×720 game. Every 120-frame record included precise sample counts and no dropped queries. The depth prepass keeps the original vertex program and order, tags strict depth winners in stencil and shades only the first equal-depth hit. All three 1,089-frame RGB checks matched. The separate proven alpha-one replacement trial likewise matched, with 4, 5 and 2 pipelines in use. The depth trial predates stricter vertex eligibility. Require another check after hardening. Never assume position invariance across pipelines on another driver.

| Windows moving | Opaque fragment invocations per frame | With depth prepass | Original input primitives |
|---|---:|---:|---:|
| Gallery | 1,425,790 | 921,600 | 203 |
| Textured | 1,554,283 | 921,600 | 843 |
| Nocturne | 3,336,104 | 743,497 | 35,983 |

Opaque primitives and vertex invocations doubled in each prepass trial. The same visible draw count does not imply the same cost. The phone trials below price this for Nocturne.

## Nocturne overdraw on Surface Duo 2

[Phone records](general-overdraw.zip) cover separate APKs using archive `05d206204856…`. All 1,452 RGB hashes in each of the depth and replacement runs match the original. Each timing build measured three four-arm trials per route, 32 warm then 120 timed frames per arm at 1280×720. Keep prepass cost inside opaque. These are frozen placement colors, with the same ordinary renderer policy in both arms of each timing build.

| Policy | Off GPU mean | Off opaque mean | Moving lookup mean Δ | Paired P95 Δ | Idle mean Δ |
|---|---:|---:|---:|---:|---:|
| Original | 81.323 ms | 69.292 ms | 11.315 ms | 33.648 ms | 4.687 ms |
| Depth first | 24.326 ms | 15.009 ms | 4.020 ms | 9.836 ms | 1.507 ms |
| Alpha-one replacement | 50.768 ms | 38.074 ms | 1.465 ms | 5.009 ms | 5.897 ms |

Depth first has the lowest observed disabled cost. Use it as a control on eligible opaque content. Neither isolation check proves the live solver can meet the phone limits. Runs on different APKs were separate. Repeat with integrated lighting, the original renderer, matched off, temperature records and actual presentation before attributing a total gain.

From the extracted directory, replay with `python -B PATH/TO/tools/gi-production/android/chart_pixels.py --replay gi-zbuf1-nocturne-duo.json` for depth, then substitute `zbase1` and `zblend1`. Use `chart_cost.py --replay gi-ztime2-nocturne-measure` for depth, `zbtime2` for original and `zrtime2` for replacement.

## Reproduction

Extract the [control records](general-controls.zip) to a scratch directory for offline checks. These contain selected frame markers, APK and archive identities, repeated disabled digests and per-frame deltas. The corrected phone orientation test verified all 36,308 Nocturne faces but changed up to 181 pixels across the four launches. The first attempt timed out during the screen capture and is excluded. The next Windows build reused source vertex arrays. Its 1,089 frame records matched chart3r exactly. The revised partial CPU estimate is 6,547,196 bytes including estimated build scratch and captured attributes. This figure and the original vertex-only figure have different accounting boundaries.

Build the ordinary editor as in [Play](../../../../tools/gi-production/PLAY.md). Use fresh project and output paths. Run `author.py EDITOR PROJECT --door`, `textured.py EDITOR PROJECT` or the Nocturne instructions. For round trips, use a separate textured project with `--check`. Follow [Android setup](../../../../tools/gi-production/android/README.md) with `AFTERLIGHT_SIDE_BY_SIDE=1`. Omit `--uniform-maps`. Build `session --temporal16 --verify-pixels` with the matching saved project. Verify the installed APK before each trial.

Run `receiver_pixels.py --serial SERIAL --apk APK --receiver temporal16 --off-only` for the two disabled launches. The output marks the scope as disabled only. Use `--paired` for the full Gallery comparison. Do not infer live coverage or score timing from these readbacks.
