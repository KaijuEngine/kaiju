# Jungle Ruins benchmark

`jungle-scene` renders the Blender camera shot with virtualized terrain and architecture, instanced vegetation, PBR and three directional shadow cascades. Separate CPU and Vulkan visibility, pyramid, terrain and foliage tests isolate individual costs.

## Initial measurements

The first baseline used Blender 5.3.0, Go 1.27.0, Windows amd64, a Ryzen 9 7900X and an RTX 4080 SUPER with driver 621.14. The ZIP SHA-256 was `f6b44e81af0515161eb9e2a5cf6f7c24bb82beda439fb8e82c4e5ad479881bee`. There were 8,653,286 placements in 87,909 cells. Of 342 mesh records, 137 contained triangles and 205 were empty emitters. The surface meshes contained 15,756,794 triangles before instancing.

The following measurements used 360 samples per row. Exact timings varied between runs. Compare counts first and rerun timing tests on the target hardware.

| Workload | Median ms | p95 ms | p99 ms | Go mallocs per sample |
| --- | ---: | ---: | ---: | ---: |
| Cell scan, stationary | 122.18 | 158.75 | 189.82 | 0 |
| Cell scan, moving | 104.31 | 129.39 | 158.22 | 0 |
| Tree count, stationary | 7.03 | 8.04 | 8.56 | 0 |
| Tree count, moving | 7.53 | 9.04 | 9.71 | 0 |
| Pyramid Vulkan, 1280 × 720, stationary | 5.13 | 5.86 | 6.20 | 1,976.6 |
| Pyramid Vulkan, 1280 × 720, orbit | 5.16 | 10.53 | 13.75 | 1,978.0 |

The CPU tree took 8.33 s to build and requires an additional copy of the placement bounds. The opening view kept 615 cells, 2,631,731 candidate placements and 1,918,586 surfaces with 8,297,738,403 potential triangles. The two CPU strategies agreed on both survivor counts at every pose. The speedup concerns aggregate counts only. Neither timing predicts the cost of drawing the full scene.

The pyramid submitted all 303,580 triangles from 356 pinned pages. A separate validation run checked 837 GPU command frames by the end of the orbit. The terrain tile had 123,216 split-normal positions out of 123,221 positions and no split UVs. The authored cook retained all 244,824 triangles in 276 root pages. Zeroing only normals in the control produced nine levels, two root pages and 2,422 root triangles. The builder currently pins positions with split attributes. Future cooker work should preserve hard edges and compare silhouette and shading error before accepting any reduction.

## Extract once

Use a new directory outside the checkout. The extractor reads the supplied ZIP, unpacks the Blender project, libraries, textures, reference images and credits, and evaluates frame 0 in Blender 5.3. The USD copy is unnecessary. No add-on is required. From the repository root in PowerShell:

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$archive = "$HOME\Downloads\Renderer Stress Tests\JungleRuins_1_0_1b.zip"
& 'C:\Program Files\Blender Foundation\Blender 5.3\blender.exe' --background --factory-startup --disable-autoexec --python-exit-code 1 --python src/tools/jungle/extract.py -- $archive $env:KAIJU_JUNGLE
```

The custom render engine enumerates the **render** dependency graph. The viewport misses most scatter. The script does not render an image with Cycles or save changes to the blend file. It publishes `scene.json` last. A failed export after unpacking can reuse the same directory when the archive hash matches. A complete dataset is never overwritten by the extractor.

The original reference images are under `JungleRuins/Render_*.png` with `JungleRuins/credits_license.txt`. Treat them as artist references. They are not pixel-matched golden frames for the isolated pyramid. Preserve the credits and license with the dataset. The scene is credited to Cristiano Siqueira with additional artistic support from Charlene Teets. Follow the publication citation in the supplied credits.

The benchmark entry points use `jungle.OpenBenchmark` to check the declared archive hash, Blender version, census, camera and 120 dolly poses, material references and active world sky. The full-scene sun direction follows the exported sky links. Light intensity, color and ambient fill remain approximations. The generic `jungle.Open` accepts other datasets and paths. Run the CPU CLI to verify the binary and asset hashes. New exports record Blender 5.3 aerosol density and hash the baked linear PNGs as `linearSHA256`. Previously extracted datasets remain readable without those extra hashes.

## Run the full scene

New Blender 5.3 extractions include linear PNG copies of the two DWAA palm maps. For an older extraction missing the `linear` directory, prepare them once from the repository root.

```powershell
& 'C:\Program Files\Blender Foundation\Blender 5.3\blender.exe' --background --factory-startup --disable-autoexec --python-exit-code 1 --python src/tools/jungle/extract.py -- $env:KAIJU_JUNGLE --bake-exr $env:KAIJU_JUNGLE
```

Run the benchmark in a fresh process with the editor integration tags. The first launch caches decoded textures in the output directory. Set `KAIJU_JUNGLE_OUTPUT` to redirect the cache, screenshot and reports outside the dataset.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:CGO_ENABLED = "0"
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=jungle-scene
```

The loader scans all 8,653,286 placements once and excludes 205 empty emitters. It cooks all 104 single-placement material sections as virtual geometry, locking shared borders. A 512 MiB detail pool streams up to 16 MiB per frame with a two-pixel error target. Vegetation uses indexed indirect draws with fixed topology per detail level. The CPU stages the camera path envelope and nearby casters within 192 m. GPU compute selects detail and tests individual bounds for dense fields. Large rigid sections can also use CPU range culling. Camera and light views share the same detail thresholds. A new path requires restaging. This benchmark covers the supplied 120 poses, with no free-roaming streaming or wind animation.

At 1280 × 720 the loading window includes 3,142,364 surface placements. The independent CPU frustum scan expects 1,918,575 repeated placements in the opening pose, yielding 2,120,533 visible section instances. The test checks the completed section count against that result. `Static.Placements` includes material sections and overlapping detail candidates. `Static.Visible` counts sections after visibility and detail selection, with readback delayed by a fence slot. Virtual geometry triangle counts exclude instanced foliage.

The material adapter resolves 111 referenced materials, including 13 cutouts. It caps textures at 1024 pixels, packs metallic and roughness and samples the same alpha mask in the color and depth passes. The sun approximates the exported sky at frame zero. The PBR shader uses a fitted ACES curve and does not reproduce Blender's Filmic transform, full transmission model, subsurface scattering or custom water IOR. Thin vegetation can alias at this resolution.

### Opaque rendering and image checks

For rigid triangle lists, call `StaticInstances.EnableRangeCulling()` after constructing the instance set and before uploading the mesh. The Jungle loader does this by default. It builds local bounds over contiguous groups of 128 triangles, preserving the original index order. Large meshes with at least 4,096 triangles and up to 512 placements use CPU frustum and detail tests followed by range traversal. The renderer expands planes for jitter and merges adjacent runs into indexed indirect commands. If a placement exhausts its command budget, the final run spans the remaining gaps. Shadow casters, static Hi-Z, reference views and devices without multi-draw and indirect first-instance support keep the whole-section path. Do not enable this for vertex displacement or mutable geometry.

The opening view still selects 2,120,533 sections. `Static.ClippedTriangles` measures omitted triangles within those sections, including sections with no surviving ranges. `Static.Subranges` counts the resulting commands. Compatible opaque and masked PBR pipelines compact only a 64-byte matrix per placement and bind the material and light IDs once per draw. `Static.InstanceBytes` reports visible records, excluding shared data, reserved capacity and source records. The renderer retains interleaved inputs for other shaders and on Apple platforms.

Set `KAIJU_JUNGLE_RANGES=0` to disable range culling or `KAIJU_STATIC_SPLIT=0` to force interleaved records. Both controls retain the current PBR shader. Non-emissive instances skip the emissive texture fetch and conversion. Masked surfaces use one shadow sampling path for front lighting and transmission.

Use the same output directory, camera path, resolution and lighting for both image runs. Run the reference with the control build and the comparison with the candidate build. Both require the image harness. This mode disables temporal jitter and waits for geometry and shadow caches to settle after each cut. Timing runs retain TAA.

```powershell
$env:KAIJU_JUNGLE_OPAQUE_CHECK = "reference"
.\kaijuengine.com.exe -integrationtest=jungle-scene
# Switch to the candidate build before comparing.
$env:KAIJU_JUNGLE_OPAQUE_CHECK = "compare"
.\kaijuengine.com.exe -integrationtest=jungle-scene
Remove-Item Env:KAIJU_JUNGLE_OPAQUE_CHECK
```

`opaque-comparison.json` records full-frame RGB differences for poses 0, 30, 60, 90 and 119. A pose fails if RGB RMSE exceeds 1 on the 0–255 scale or more than 0.1% of pixels differ by over 8 in any channel. The independent timing gate `KAIJU_JUNGLE_REQUIRE_ZERO=1` fails on any idle Go allocation.

#### Current-frame occlusion

Run the same executable with `KAIJU_HIZ_CURRENT=0` for the control and `KAIJU_HIZ_CURRENT=1` for the candidate. Leave the two legacy history flags off. Save `scene-report.json` after each run. For image checks, use the control for `reference` and the candidate for `compare`. The timing check requires the opening visible and rejected counts to sum to the independent CPU section count, plus nonzero rejections at rest and in the moving sample. The two reported counts come from completed GPU slots, not a sum over the path.

Measurements on the original RTX 4080 SUPER system used 1280 × 720, TAA, incremental shadows, validation, 180 warmup frames, 360 stationary frames and the same 120 moving poses. Each moving GPU summary includes 104 samples. The opaque interval includes the attachment stores, pyramid, late culling and resumed drawing. The first control was built from `be89afe64`. The second used the updated build with current-frame culling off.

| Run | Idle GPU median ms | Moving opaque median ms | Moving GPU median ms | Moving GPU p95 ms | Moving wall median ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Control 1 | 5.134 | 5.349 | 5.771 | 8.286 | 13.31 |
| Current 1 | 3.893 | 3.591 | 4.016 | 6.594 | 10.78 |
| Control 2 | 5.735 | 6.082 | 6.557 | 9.508 | 19.28 |
| Current 2 | 6.194 | 4.795 | 5.379 | 8.865 | 13.33 |

Both enabled runs rejected 1,285,646 of 2,120,533 opening section instances, leaving 834,887. The compacted stream fell from 135,714,112 to 53,432,768 bytes. Range culling still issued 229 commands and skipped 2,357,872 triangles. The moving endpoint reported 1,279,262 rejections. All four runs measured zero Go allocations during both intervals. Moving GPU medians fell 30.4% and 18.0%. Idle timing regressed in the second pair, and unrelated passes also varied. Keep this mode opt-in and profile on the target workload.

With jitter disabled the five settled views passed against the control. Maximum RGB RMSE was 0.087 on the 0–255 scale. At most three pixels per view differed by more than eight in any channel. See [current-frame instance occlusion](virtualized_geometry.md#current-frame-instance-occlusion) for eligibility and the separate moving-occluder test.

#### Opaque benchmark results

The control used the Phase 5 renderer with the image harness (`46ba2a1c`). All four launches used the same Blender 5.3 extraction, warm texture cache, 1280 × 720 HDR, TAA, incremental shadows, Ryzen 9 7900X, RTX 4080 SUPER and Vulkan validation. Times below are GPU milliseconds. Each launch ran 180 warmup, 360 idle and 120 path frames. The moving GPU summary uses distinct completed samples after trimming both ends.

| Build | Idle opaque median | Idle GPU median | Moving opaque median | Moving GPU median | Moving GPU p95 | Moving GPU samples |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Control 1 | 5.311 | 5.717 | 6.107 | 6.562 | 9.047 | 104 |
| Control 2 | 5.294 | 5.707 | 6.138 | 6.593 | 9.186 | 97 |
| Optimized 1 | 4.792 | 5.194 | 5.427 | 5.854 | 8.350 | 104 |
| Optimized 2 | 4.773 | 5.175 | 5.420 | 5.844 | 8.357 | 104 |

The mean of the two moving medians fell 11.4% for opaque and 11.1% for the GPU frame. Moving wall-clock medians varied from 12.88 to 24.41 ms in the controls and 12.96 to 13.65 ms in the optimized runs. These measurements do not establish an end-to-end speedup. The opening pose skipped 2,357,872 triangles and issued 229 surviving range commands. With range culling and the new shaders alone the visible stream measured 271,428,224 bytes and the opaque pass took 4.69 ms idle and 5.55 ms moving. Splitting material data halved that stream to 135,714,112 bytes, trading about 0.09 ms at idle for better moving time on this GPU.

All four launches measured zero Go heap objects, bytes and collections in both intervals. An earlier development run caught one 16-byte idle allocation. It did not recur under profiling. The final five-pose comparison had maximum RGB RMSE 0.119 and at most four pixels per pose over the channel threshold. Repeating the control against itself also produced up to four such pixels. With TAA enabled, opening RGB PSNR against control 1 was 85.77 and 85.96 dB for the optimized runs and 83.64 dB for control 2.

### Phase 4 lighting

The full shot reads the active Blender sky, approximates direct sunlight and single scattering, and uses a diffuse ground bounce. Older manifests default missing aerosol density to 1. The benchmark sets a linear exposure multiplier of 1.4 and a maximum leaf transmission of 0.30. The report records the resulting radiances and settings in `Sky`. Set `KAIJU_JUNGLE_SKY=0` to run the fixed directional light and fill control with the same updated materials, then remove the override for subsequent runs. This control still uses the new BRDF.

For another scene, compute `SkyAtmosphere.Environment` when the sun or atmosphere changes and pass its value to `RenderView.SetSkyEnvironment`. Supply the shadow-casting directional light separately, with direction opposite `SunDirection`, diffuse color `SunRadiance` and intensity 1. A zero environment disables the sky. With positive exposure the view uses the environment in place of the PBR fill terms. Lit PBR and ocean write linear radiance into the floating-point scene. The combine pass applies aerial perspective, exposure, tone mapping and sRGB encoding before outlines and UI. Custom scene shaders must also supply linear color in this mode. The opaque attachment uses RGBA16F in both modes, adding four bytes per pixel compared with the previous RGBA8 target.

The sky lighting uses a hemispherical approximation for diffuse and rough reflections. It has no local reflection probes or visibility of nearby occluders. Masked PBR uses `ShaderDataPBRFlagTransmission` to read linear transmission from the packed material texture's alpha channel. Nine cutout materials link a Blender transmission image. Other masks keep their original opacity behavior. The full scene cooker flips tangent-space normal Y to match the inverted texture V coordinate.

Run `.\kaijuengine.com.exe -integrationtest=pbr-environment` without a dataset to check the display transform. The test reads back an emissive sphere and uniform sky at two exposures, then checks a half-transparent sphere over sky. Pre-exposure clipping and duplicate tone mapping change the expected pixel values. Use the full scene for timing and memory measurements.

The camera uses 128 m of directional shadow coverage. The Jungle benchmark enables `RenderView.SetStaticShadowCache(true)` and `SetIncrementalShadows(true)` for this static scene. Both settings are opt-in in the engine. Call `InvalidateStaticShadows()` after editing a mesh, shader or opacity texture in place.

`scene.png` captures the opening view outside timing. `scene-report.json` includes 180 warmup frames followed by 360 stationary and 120 moving samples. Warmup releases the temporary cook buffers. Timed frames keep Go GC enabled and count process-wide Go heap activity with `runtime.ReadMemStats`. The strict check fails for any idle allocation. Run `KAIJU_JUNGLE_PROFILE=1` separately to write `scene-before.pprof` and `scene-idle.pprof` for allocation analysis. Use `KAIJU_JUNGLE_PROFILE=path` for `scene-path-before.pprof` and `scene-path-after.pprof`.

### Phase 5 directional shadows

Each existing 4096 × 4096 D16 cascade retains a dense grid of 32 × 32 pages, each 128 texels square. The light projection snaps to page boundaries. Half a page of travel and two filter texels fit inside the border, increasing world space per texel by about 3.2%. A depth guard of one quarter of the slice radius keeps stored depths valid during small camera moves. Shadow instance detail uses a fixed eye until the camera moves more than one eighth of the first split distance. The color pass still follows the actual eye.

On a page crossing the graphics queue copies overlapping depth once through a shared 32 MiB device-local buffer. A diagonal crossing exposes two disjoint strips. The vertical strip includes the corner. Both GPU selectors and the CPU fallback select the union of the strips with a two-texel guard and the full depth range for off-camera casters. The renderer reuses that draw stream for both restricted render areas. Each scissor limits raster writes to the corresponding clear.

For a stationary grid, changes to ordinary rigid and masked depth records automatically invalidate the page-aligned rectangle covering the old and new world-space bounds. This handles transform, opacity, activation and membership changes within a group. The renderer redraws all contributing casters inside the rectangle to restore previously occluded depth. It skips the transfer. Widely separated edits can invalidate the whole cascade.

For animation known only to a shader, call `view.InvalidateShadowBounds(sweptBounds)` before each changed frame is captured. Include the old and new poses in this world-space `geometry.AABB` and keep mesh culling bounds conservative. Each view retains 16 explicit edits so cascades and queued snapshots can consume their own intervals. If bounds are unknown, disable caching or call `InvalidateStaticShadows()`. Full refreshes also cover overwritten history, incompatible motion, concurrent grid and caster changes, lost overlap, resource or owner changes, evictions and geometry requests that cannot be traced to a single patch.

Set `KAIJU_JUNGLE_SHADOWS` before each fresh launch of `jungle-scene`. Save the report before the next launch.

* `legacy` uses the original camera-dependent shadow cache.
* `full` uses the stabilized projection and detail anchor with `SetShadowScrollEnabled(false)`. It redraws an entire cascade whenever its grid changes.
* `incremental` is the benchmark default and scrolls compatible depth pages.
* `ring` retains depth in place and wraps the exposed strips around the attachment. This mode requires receivers compiled with the current `kaiju.glsl`.

The following runs used the same Blender 5.3 extraction, warm texture cache, HDR lighting and TAA at 1280 × 720 on the Ryzen 9 7900X and RTX 4080 SUPER with Vulkan validation enabled. Each recorded zero Go heap allocations, allocated bytes and garbage collections over both intervals. An earlier development run of the full control caught one 112-byte idle allocation. It did not recur under profiling or in these four launches.

| Shadow mode | Idle wall median ms | Moving wall median ms | Moving GPU median / p95 ms | Mean shadow pass sum ms | Cached / scrolled / full cascades |
| --- | ---: | ---: | ---: | ---: | ---: |
| Incremental 1 | 9.59 | 11.99 | 6.66 / 9.15 | 0.574 | 345 / 12 / 3 |
| Legacy | 11.43 | 38.85 | 31.10 / 32.95 | 24.611 | 3 / 0 / 357 |
| Full | 12.16 | 14.17 | 6.61 / 14.06 | 1.029 | 345 / 0 / 15 |
| Incremental 2 | 10.75 | 12.82 | 6.59 / 9.14 | 0.575 | 345 / 12 / 3 |

`PathGPU` measures elapsed GPU time. `PathShadowGPU.MeanMS` sums the three shadow pass durations per sample, counting cache hits as zero. Passes can overlap. Both use 104 distinct samples after trimming eight at each end. The stabilized grid accounts for most of the median improvement. Scrolling reduced the p95 frame cost and mean shadow work relative to the full control.

`PathShadows` covers all 120 moving frames. Each incremental run reused 365,184 of 368,640 pages (99.06%). Fenced GPU counters reported 390,668 survivors out of 50,974,656 strip candidates. These count placement and detail candidates across fresh dispatches, including repeated tests of the same objects. All 1,080 idle cascades were cache hits.

#### Diagonal and local update verification

Use `KAIJU_JUNGLE_SHADOW_CHECK=refine` for a separate run through the first delayed geometry repair. This follows the original camera path without forcing early redraws that would bring the missing pages into memory. It requires a stationary partial update before the end of the path and compares it against a full refresh at the same pose. Clear the variable before timing.

Set `KAIJU_JUNGLE_SHADOW_CHECK=1` in incremental mode for a separate run with TAA disabled. The test requests a bounded update, crosses the light grid diagonally in both directions, then traverses the path forward and backward. At each comparison it forces all three cascades to redraw at the same pose. The run writes paired PNGs and `shadow-check.json`. It fails above 1 RGB RMS level on a 0–255 scale or if over 0.1% of pixels differ by more than eight levels in any channel. Add `KAIJU_VERIFY_GEOMETRY=1` to compare GPU virtual geometry commands with the CPU selection.

On the same RTX 4080 SUPER, the bounded probe refreshed 15 of 3,072 pages. Each diagonal probe refreshed 158 pages across two diagonal cascades and one single-axis cascade. All eight comparisons passed in each of two runs, including one with geometry verification. The worst RMS was 0.129 or less, and at most six pixels per 921,600-pixel image exceeded eight levels. The bounded Jungle probe changes no geometry. Run `.\kaijuengine.com.exe -integrationtest=shadow-motion` to move an actual sphere in front of a fixed receiver. This updated 16 pages, brightened 83 and darkened 83 center-column pixels, and matched the forced redraw byte for byte.

The standard 120-pose timing path includes no diagonal or local edits. A fresh incremental run with validation recorded 0 Go allocations, 0 bytes and 0 collections over 360 idle and 120 moving frames. Median GPU times were 5.72 ms idle and 6.53 ms moving, including a 6.10 ms moving opaque pass median. The mean sum of shadow passes was 0.564 ms while moving. These timings measure the existing path only. `DiagonalCascades` is a subset of `ScrolledCascades`. `LocalCascades` counts stationary partial redraws separately.

#### Copy-free scrolling

Enable `SetStaticShadowCache(true)`, `SetIncrementalShadows(true)` and `SetShadowRing(true)` on the view. The ring keeps the three dense D16 attachments. It avoids allocating the shared 32 MiB transfer buffer when no other view uses copy-based scrolling. A previously allocated buffer remains until device teardown.

Each cascade stores a two-dimensional origin in page units. On a grid crossing, subtract the signed page displacement modulo 32. Retained depth stays at the same physical address. Split newly exposed strips or bounded edits at each seam and translate the viewport for each physical rectangle. Culling still uses the original logical rectangles. `RingCascades` counts partial updates using the ring and `ShadowPatches` counts the physical render areas for all partial updates. Extra areas replay the selected draw stream and can cost more on complicated crossings.

The per-view uniform at byte 300 packs three 10-bit origins, five bits per axis. PBR computes filter weights and clamps in logical coordinates before applying the origin to a repeat-addressed gather. This preserves the footprint across physical seams. A full redraw resets the origin. Projects with older or custom shadow sampling should retain copy-based scrolling until their receivers support the mapping. Render graph shaders require both `kaiju.glsl` and `shadow_filter.glsl`.

Run `KAIJU_JUNGLE_SHADOW_CHECK=1` with `KAIJU_JUNGLE_SHADOWS=ring` to compare against full redraws, including a hold after the first diagonal move and a subsequent local refresh at the wrapped origin. Run timing separately with the check disabled.

All eight comparisons passed on the RTX 4080 SUPER at 1280 × 720 with validation enabled. The worst RGB RMS error was 0.139 on the 0–255 scale. At most six pixels per frame exceeded eight levels in any channel. The largest single-channel difference was 124. The first diagonal update split 158 pages into seven physical render areas across the three cascades. The held and locally refreshed images were identical.

The following paired launches used the same build, warm texture cache, 180 warm-up frames, HDR lighting, TAA and validation. Both recorded zero Go allocations, bytes and collections during 360 idle and 120 moving frames. Both reused 345 cascades, scrolled 12 and redrew three during movement. The ring handled all 12 crossings without transfer copies.

| Mode | Moving wall median ms | Moving GPU median / p95 ms | Opaque GPU median ms | Shadow sum mean / p95 ms |
| --- | ---: | ---: | ---: | ---: |
| Incremental | 13.31 | 6.59 / 9.20 | 6.15 | 0.583 / 2.559 |
| Ring | 12.30 | 6.81 / 8.29 | 6.38 | 0.488 / 1.457 |

The mean sum of shadow pass times fell by about 16%. The moving GPU median rose slightly in this pair and fell slightly in an earlier pair. Most frames have no shadow updates. The measurements support a reduction in shadow work and tail latency on this path, with no clear improvement in median GPU frame time.

#### Sparse shadow atlas experiment

From `src`, with the Blender extraction in `KAIJU_JUNGLE`, `CGO_ENABLED=0`, `KAIJU_TEST_VULKAN=1` and `glslc` on PATH, run `go test -count=1 -v ./tools/jungle/shadowatlas`. This isolated Vulkan test projects the 303,580-triangle Jungle pyramid along the exported sun. The GPU manages 24 physical slots for 256 logical pages, rasterizes missing depth and resolves the page table. Each page contains 8 × 8 texels with 12-bit depth stored in 32-bit words. Overflow uses the nearest depth across the page, which can over-shadow receivers.

Scripted masks test diagonal movement, moving casters and overload against 9,024 reference depths. The allocator uses one 64-lane workgroup. It protects hits, ranks each remaining slot by last use and slot number in parallel, then matches those ranks to misses in row order. A separate test seeds tied ages and simultaneous invalidations to check deterministic ownership.

`TestJungleReceivers` rasterizes camera depth on the GPU from CPU-binned triangles, reprojects the nearest surfaces and requests every page touched by the four comparison taps. The full 128 × 128 orthographic view followed by seven crops requested 167, 4, 3, 5, 6, 12, 4 and 4 pages. Independent CPU checks matched 9,837 receiver projections and 13,120 depths. Of the filter footprints, 2,281 crossed page boundaries. The shader resolves each tap through the page table and uses the same bilinear comparison function as PBR. The 32 settled submissions allocated zero Go heap objects.

The sparse path runs in an offscreen harness that waits for each submission. Production integration still needs full-view demand, a scalable allocator (the slot ranking is quadratic), safe page retirement across concurrent frames, a suitable coarse fallback and a material binding for the page table and physical atlas. The production ring is a dense addressing optimization.

### Indirect lighting, light clusters and temporal AA

These features are opt-in per render view. The HDR Jungle run enables all three and records their settings in the report. Set any of `KAIJU_JUNGLE_INDIRECT`, `KAIJU_JUNGLE_CLUSTERED` or `KAIJU_JUNGLE_TAA` to `0` for an independent control. Save each screenshot and report before the next launch.

* `SetIndirectLighting(rendering.IndirectLighting{Radius: 1.2, Strength: .9, Bounce: .4})` enables a six-direction horizon search with three taps per direction. The combine pass uses the visible world positions and normals after the HDR color resolve. The normal target's spare FP16 component stores six bits of ambient luminance share and five bits of diffuse reflectance. This approximates occlusion of the ambient term and one diffuse bounce from neighboring radiance. The receiver reflectance is grayscale. Hidden and offscreen donors contribute nothing. Transparent pixels use the underlying opaque geometry.
* `SetClusteredLighting(true)` lets PBR fragments evaluate up to the engine's 20 lights. The CPU writes 16 horizontal, eight vertical and eight depth masks, plus parameters, in 144 bytes per view. Each fragment intersects three masks and includes global lights. Perspective depth uses logarithmic slices. Point and spot lights default to 50 and 10 world units with a smooth fade over the last 10%. `Light.SetClusterRange` overrides this radius and a nonpositive value gives unlimited range. The Jungle sun alone uses the global mask. The separate five-light test exercises local assignment.
* `SetTemporalAA(true)` uses eight centered jitter offsets on the default perspective HDR view. The camera matrices used for geometry selection and shadow caching stay stable. A fixed camera accumulates subpixel coverage with neighborhood bounds. Moving cameras reproject from world positions and reject history taps by depth. Call `ResetTemporalHistory()` on a cut or scene change. There are no per-object motion vectors. Moving foliage and transparency can still alias or leave trails. Static Hi-Z verification requires identical projections, so the benchmark disables TAA when both Hi-Z switches are set.

The temporal pass runs before indirect light and display composition. Each of two device-local buffers stores eight bytes of color and four bytes of depth per pixel, totaling 21.1 MiB at 1280 × 720. Only resolved color copies back to the opaque attachment. The benchmark checks for a `temporal` GPU timing in both intervals when timestamps are supported.

From the repository root, the following tests read back rendered pixels without loading the Jungle dataset.

```powershell
.\kaijuengine.com.exe -integrationtest=pbr-indirect
.\kaijuengine.com.exe -integrationtest=clustered-lights
.\kaijuengine.com.exe -integrationtest=temporal-aa
```

### Visibility buffer experiment

With `KAIJU_JUNGLE` pointing to the Blender extraction and `glslc` on PATH, run this separate test from `src`.

```powershell
$env:KAIJU_TEST_VULKAN = "1"
go test -count=1 -v ./tools/jungle/visibility
```

The first Vulkan compute pass stores a packed instance and triangle ID plus reciprocal depth per pixel. The second reconstructs attributes for visible samples. The CPU reference checks coverage, depth, IDs and RGBA8. The 640 × 360 pyramid run used 303,580 triangles, 179,475 covered fragments and 44,151 visible samples. All 230,400 IDs and colors matched exactly. The warmed command buffer recorded zero Go allocations over 32 synchronous replays. Projection and tile binning run once on the CPU. The experiment uses opaque geometry and diagnostic shading. The full Jungle renderer still uses forward PBR, including masked foliage.

### Earlier Phase 4 lighting measurements

Four fresh debug/editor launches at 1280 × 720 on the Ryzen 9 7900X and RTX 4080 SUPER used the same Blender 5.3 extraction, warm texture cache and Vulkan validation. The control keeps the same HDR sky and disables indirect light, clustered lighting and TAA. Each run measured **zero Go heap allocations, zero allocated bytes and zero garbage collections** over 360 idle frames and 120 path frames. The table lists the runs in execution order.

| Lighting and AA | Idle wall median / p95 ms | Idle GPU median ms | Path wall median / p95 ms | Path GPU median ms |
| --- | ---: | ---: | ---: | ---: |
| Control 1 | 10.10 / 15.42 | 5.46 | 32.53 / 36.90 | 30.42 |
| Enabled 1 | 16.35 / 28.82 | 5.75 | 42.48 / 55.75 | 30.73 |
| Enabled 2 | 9.77 / 11.84 | 5.75 | 32.61 / 35.94 | 30.89 |
| Control 2 | 21.14 / 35.04 | 6.36 | 50.67 / 85.07 | 31.15 |

Wall time varied considerably. In the enabled runs the temporal pass took about 0.17 ms idle and 0.18 ms in motion. The combine pass took 0.19 ms with indirect lighting and 0.09 ms in the controls. The three moving shadow passes measured 6.21, 7.16 and 10.84 ms median in the second enabled run. This makes shadow reuse during movement a higher priority for this shot than further reducing the cost of the resolve.

The separate 20-light CPU benchmark measured 1.93 μs per grid build with 0 B/op and 0 allocs/op. On the GPU the fifth light raised the center pixel's red channel from 75 to 231, then reducing its range restored 75. The indirect lighting test measured mean red and green at 129 each before occlusion, 111.38 after occlusion and 115.00 / 111.38 with the red wall's bounce. The temporal test counted 675 intermediate edge pixels versus zero with the pass disabled.

#### Earlier HDR vertex interface comparison

At 1280 × 720 on the Ryzen 9 7900X and RTX 4080 SUPER, each launch ran 360 idle and 120 path frames with validation enabled. The first row uses the new HDR lighting with the older PBR vertex interface. The next two replace the tangent-space light vectors and per-light shadow positions with four flat light IDs. Spot projections are evaluated only for shadowed spots. Every row recorded zero Go heap objects, allocated bytes and garbage collections in both intervals.

| Vertex interface | Idle wall median / p95 ms | Idle GPU median ms | Path wall median / p95 ms | Path GPU median ms |
| --- | ---: | ---: | ---: | ---: |
| Original with HDR | 11.73 / 15.93 | 6.79 | 37.93 / 46.75 | 33.47 |
| Compact, first run | 24.31 / 34.59 | 6.20 | 61.43 / 92.65 | 30.55 |
| Compact, repeat | 11.75 / 14.74 | 5.50 | 36.62 / 44.30 | 32.56 |

The two compact captures differed from the first HDR capture by less than 0.12 RGB RMSE on a 0–255 scale. The repeated run measured 6.21, 7.42 and 11.67 ms median GPU time in the three moving shadow passes. The wide wall-time spread limits conclusions about throughput. These measurements do not establish a speedup over other engines.

### Phase 3 full-scene Vulkan results

Three fresh launches on the Ryzen 9 7900X and RTX 4080 SUPER used Go 1.27.0, the debug/editor build above, Vulkan validation, 1280 × 720 and a warm texture cache. The camera runs on the host animation callback, leaving the gameplay updater unchanged. Wall measurements span host frames. GPU timestamps cover the recorded passes within each frame.

| Run | Idle median / p95 ms | Idle GPU median ms | Moving median / p95 ms | Moving GPU median ms | Idle / moving Go allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 10.23 / 13.45 | 6.76 | 37.16 / 46.87 | 36.49 | 0 / 0 |
| 2 | 13.29 / 20.50 | 6.77 | 40.04 / 54.53 | 35.04 | 0 / 0 |
| 3 | 10.29 / 21.49 | 6.78 | 46.56 / 88.71 | 35.33 | 0 / 0 |

All 1,080 stationary and 360 moving samples together recorded zero Go heap objects, zero allocated bytes and zero garbage collections. Earlier runs caught intermittent allocations during memory reclamation, window events and worker scheduling. Keep the strict gate enabled. The measurements exclude native allocations and do not establish a speedup over another engine.

All three opening views matched the CPU section count. The renderer issued 399 indexed indirect instance draws with zero direct fallbacks, reused three cached cascades at idle, then redrew all three during motion. The moving GPU medians for the individual cascades were approximately 7.3, 8.2 and 12.0 ms. Moving shadows and the variability in wall times merit further profiling.

### Phase 1–3 review

The review used the existing Blender 5.3 dataset on the baseline machine. Two fresh debug/editor launches with Vulkan validation and a warm texture cache used the same 1280 × 720 view. Set both `KAIJU_HIZ=1` and `KAIJU_HIZ_STATIC=1` for the static occlusion run. Set both to zero for the control. Use a separate output directory or save the first report and screenshot before the second launch.

| Depth history | Idle GPU median ms | Path GPU median ms | Idle wall median ms | Path wall median ms | Idle / path Go allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| Off | 6.71 | 35.60 | 11.48 | 42.22 | 0 / 0 |
| Static | 5.81 | 31.95 | 17.75 | 60.76 | 0 / 0 |

Both runs measured zero Go bytes and zero collections over 360 idle and 120 moving frames each. Wall times varied substantially. These single runs establish correctness and allocation behavior. Repeat on an unloaded machine before drawing performance conclusions. The moving camera discarded static history and redrew the three cascades.

At rest, 663,954 visible sections plus 1,456,579 depth rejections matched the independently expected 2,120,533. The opening captures differed at four pixels out of 921,600, with RGB RMSE 0.0211 on a 0–255 scale. The camera issued 1,309 compacted virtual geometry commands out of 7,159 reserved across 238 counted batches. Static foliage issued 399 indirect draws, with no direct fallbacks or repeated instance dispatches. All three directional cascades were cached.

The isolated pyramid comparison verified 837 GPU frames through the orbit. Terrain reached 296 verified frames. Both foliage poses matched direct CPU drawing with zero interior holes and zero RGB RMSE. These comparisons use the same lighting model and do not evaluate PBR fidelity against Cycles.

### Phase 6 comparative benchmark

Use a single integration build and a new output directory. The runner verifies the extracted assets before launching nine fresh processes sequentially. It rotates the order of off, current and adaptive across three rounds, so each mode goes first, second and last once. Only the texture cache is shared between processes. The first launch decodes textures before warmup. Loading and screenshot time are outside the frame intervals.

From the repository root, after setting `KAIJU_JUNGLE` as above, run

```powershell
$env:CGO_ENABLED = "0"
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
go run ./tools/jungle/cmd/junglecompare -run ../kaijuengine.com.exe -dir ../.cache/jungle-rounds
Set-Location ..
```

The directory contains numbered JSON reports, screenshots and logs plus `summary.json`. To reanalyze existing reports from `src`, pass the numbered JSON paths as positional arguments to `go run ./tools/jungle/cmd/junglecompare -out summary.json`. Include the off control and an equal number of launches for each candidate. Avoid mixing executables or other background GPU work. The tool compares recorded settings, including the scene manifest and camera fingerprints, GPU, driver, validation state, lighting and staging counts. Each launch must have zero idle allocations and GPU samples covering at least 90% of the trimmed interval.

The launch median, minimum and maximum describe the distribution of each per-run statistic. For example, `Path.GPUP95.MedianMS` is the median of the per-launch moving GPU p95s. `DeltaPercent` is 100 × (candidate / off − 1). Negative values indicate lower time. Wall measurements include CPU and presentation waits. GPU timestamps cover recorded passes. Avoid deriving presented FPS from GPU timestamps.

Keep the five-pose image test separate from timing. Use `KAIJU_HIZ_CURRENT=0` for reference and `adaptive` for comparison. Run `current-depth` separately to exercise bypass and recovery [with a moving occluder](virtualized_geometry.md#current-frame-instance-occlusion).

The [Godot pyramid control](../../src/tools/jungle/godot/README.md) checks an isolated cross-engine workload. It cannot be compared to full-scene timings.

#### Phase 6 results

On the Ryzen 9 7900X and RTX 4080 SUPER with driver 621.14, the integration build used Go 1.27, 24 logical processors, Vulkan validation, the render thread, 1280 × 720, TAA, clustered lighting, indirect lighting, incremental shadows, range culling and split instance records. Each row summarizes three launches with 180 warmup, 360 stationary and 120 moving frames per launch. All nine runs recorded zero Go heap objects and zero allocated bytes in both timed intervals.

| Mode | Idle GPU ms | Idle wall ms | Moving opaque ms | Moving GPU ms | Moving GPU p95 ms | Moving wall ms | Moving wall p99 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Off | 5.202 | 9.195 | 5.433 | 5.853 | 8.356 | 11.567 | 24.975 |
| Current | 3.771 | 9.794 | 3.645 | 4.090 | 6.841 | 11.332 | 25.380 |
| Adaptive | 3.846 | 9.705 | 3.574 | 3.989 | 6.764 | 10.704 | 25.531 |

The adaptive mode reduced moving GPU time by 31.8% and moving wall time by 7.5% against off. Idle GPU time fell by 26.1% while idle wall time rose 5.5%. Moving wall p99 increased 2.2%. One forced launch measured 6.126 ms idle GPU and 19.218 ms idle wall. It remains in the results. Distinct GPU counts ranged from 327–344 at rest and 103–104 in motion.

Both enabled modes split all 1,440 measured frames per policy. Adaptive never entered cooldown on this path. Their moving GPU ranges overlap (3.912–4.447 ms forced and 3.973–4.103 ms adaptive). This experiment supports using current depth on this GPU workload. It does not demonstrate an advantage for the scheduling heuristic in dense foliage. Investigate CPU submission, render-thread waits and presentation before enabling it by default.

The independent unjittered off versus adaptive test passed all five poses. Maximum per-view RGB RMSE was 0.087/255 and at most four pixels exceeded eight levels in any channel. A single channel differed by as much as 94 levels.

#### Low-occlusion control and allocations

An initial exposed-card test intermittently allocated 112 bytes in both modes. A paired heap profile traced this to `sync.runtime_SemacquireWaitGroup` in `Updater.concurrentUpdate`. The engine now runs a single callback inline and still dispatches multiple callbacks through the worker pool. The nine-launch series above predates that change.

After the change, six fresh runs per policy measured 360 exposed frames each with zero allocated bytes or objects. The median GPU frame time across launch medians fell from 0.174 ms forced to 0.134 ms adaptive. Each adaptive launch used 11 probes and bypassed 349 splits. The covered field recovered after the next probe. Treat these as small synthetic GPU costs. They measure the benefit of avoiding the depth split on a workload with no rejection.

A separate final-build check ran one full-scene launch per policy after the updater change. All 1,440 measured frames recorded zero Go allocations. Moving GPU medians were 5.822 ms off, 3.877 ms forced and 4.718 ms adaptive. Moving wall medians were 12.489, 12.563 and 13.559 ms respectively. The earlier wall-time gain did not repeat. Keep these single launches separate from the rotated series.

To diagnose future allocations, set `KAIJU_HIZ_MEASURE=1` and `KAIJU_HIZ_PROFILE=1` together for a separate `current-depth` run. The profiler writes `exposed-before.pprof` and `exposed-after.pprof` to the existing `KAIJU_JUNGLE_OUTPUT` directory or the working directory. Use `go tool pprof -alloc_space -traces -base exposed-before.pprof exposed-after.pprof`. Profiling exits after the exposed interval and perturbs timing.

#### CPU submission and presentation

Run `jungle-scene` with the same executable, resolution, camera and occlusion policy for both measurements. Debug builds request Vulkan validation by default. For driver timing, explicitly suppress the engine's layer request in a separate process. Check the report's `Validation` field and avoid external layers or profilers. The opt-out leaves the other debug build features enabled. Keep validation enabled for image and correctness checks.

```powershell
$env:KAIJU_HIZ = "0"
$env:KAIJU_HIZ_STATIC = "0"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_VULKAN_VALIDATION = "1"
.\kaijuengine.com.exe -integrationtest=jungle-scene
if ($LASTEXITCODE) { throw "Validated run failed" }
Copy-Item "$env:KAIJU_JUNGLE_OUTPUT/scene-report.json" "$env:KAIJU_JUNGLE_OUTPUT/validated.json"
try {
    $env:KAIJU_VULKAN_VALIDATION = "0"
    .\kaijuengine.com.exe -integrationtest=jungle-scene
    if ($LASTEXITCODE) { throw "Driver run failed" }
    Copy-Item "$env:KAIJU_JUNGLE_OUTPUT/scene-report.json" "$env:KAIJU_JUNGLE_OUTPUT/driver.json"
} finally {
    Remove-Item Env:KAIJU_VULKAN_VALIDATION
}
```

`IdleCPU` and `PathCPU` report sample counts, medians and p95s in milliseconds. The main thread samples every automatic frame. Render-thread measurements travel with their timestamp query slot, using the same trimmed, deduplicated samples as the GPU summary. No extra GPU waits are inserted. Windows uses the engine's performance counter to resolve short Vulkan calls.

| Thread | Field | Interval |
|---|---|---|
| Main | `hostWait` | Prepare request through receipt of reusable frame storage. Includes the prior render and pending resources. |
| Main | `capture` | Transform work, view snapshots and packing draw data. |
| Render | `between` | Return from the preceding present to the next slot wait. Includes capture and thread handoff. |
| Render | `fence` | Waiting for the GPU to retire the frame slot. |
| Render | `acquire` | CPU time inside image acquisition. |
| Render | `setup` | Slot reset, feedback, uniforms and other frame setup. |
| Render | `record` | Draw preparation and recording, including compositing and the final blit. |
| Render | `submit` | Batch assembly, fence reset and queue submission. |
| Render | `present` | CPU time inside queue presentation. |

Main-thread, render-thread and GPU work overlap. Adding the three timelines double counts work. A longer fence wait can mean the CPU finished earlier while the GPU stayed busy. Queue presentation time does not measure display latency.

Uploads precede graphics in one batch with the original acquire semaphore and frame fence. This also retires the slot's upload ring. A separate wait on the upload recorder's private fence could time out when a geometry transfer followed the upload. A trial delaying the image wait to a separate final blit batch measured 3.931 ms idle wall time without validation, up from 3.823 ms in the control. The single-batch version avoids that extra submission boundary.

The request queue can hold the submitted frame and the following preparation request together. Automatic capture still waits for the render thread to return the storage, so there is one owner of the shared draw data at a time. Explicit producers can now queue two requests before backpressure. On Windows both sides use address waits around buffered channels. They recheck the channel after a late notification.

##### Matched Jungle Ruins measurements

The control used `ec5793280` with the same timing and layer controls added via a Go build overlay. Both builds used Go 1.27.0, a Ryzen 9 7900X, RTX 4080 SUPER, 1280 × 720, adaptive current depth, incremental shadows, TAA and a warm texture cache. Each fresh process warmed up for 180 frames, held the camera still for 360 and moved for 120. The table gives the median of each per-launch statistic in milliseconds. Each build had three driver runs and two validated runs. Control measurements preceded the final optimization runs, so small differences may reflect clock speeds or background load.

| Layer | Interval | Build | Capture | Record | Submit | Present | Fence | GPU | Wall | Wall p95 |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Off | Idle | Control | 0.877 | 0.899 | 0.039 | 0.077 | 1.944 | 3.779 | 3.823 | 4.663 |
| Off | Idle | Updated | 0.290 | 0.636 | 0.035 | 0.071 | 2.782 | 3.831 | 3.832 | 4.774 |
| Off | Moving | Control | 0.961 | 1.343 | 0.049 | 0.077 | 1.536 | 3.928 | 4.103 | 8.052 |
| Off | Moving | Updated | 0.340 | 1.084 | 0.052 | 0.076 | 2.462 | 3.976 | 4.096 | 7.600 |
| On | Idle | Control | 1.025 | 9.010 | 0.073 | 0.115 | 0.164 | 3.989 | 10.493 | 12.415 |
| On | Idle | Updated | 0.427 | 8.147 | 0.069 | 0.106 | 0.154 | 3.864 | 8.955 | 9.969 |
| On | Moving | Control | 1.102 | 10.762 | 0.086 | 0.137 | 0.179 | 4.154 | 12.602 | 21.471 |
| On | Moving | Updated | 0.467 | 9.532 | 0.076 | 0.115 | 0.168 | 3.979 | 10.491 | 18.457 |

Validation accounted for most of the earlier gap. Without validation, capture fell by 67% idle and 65% moving. Recording fell by 29% and 19%. The renderer reached the frame fence sooner, and acquisition took about 0.001 ms. Both wall medians stayed within 0.01 ms of the control. Moving wall p95 improved by 5.6% while idle p95 rose by 2.4%. The GPU limits throughput on this workload. The validated wall improvements of 14.7% idle and 16.8% moving apply only to that configuration.

An early run allocated eleven 112-byte objects at idle. A separate heap profile traced allocations to UI worker waits. Fully inactive managers now skip input dispatch after layout and hover cleanup. A later long profile found additional channel waits on both sides of the render handoff. With the queue and wake changes, a separate 3,600-frame idle run plus 120 moving frames recorded zero allocated objects, bytes and collections. All ten standard launches also reported zero allocations and collections in both intervals. The updated build kept 834,887 opening instances and 989 virtual groups.

After these measurements, explicit submissions gained a shutdown guard. They queue before the stop request or return an error. The automatic frame path bypasses the guard.

The rebuilt executable passed all five unjittered camera checks against the original `ec5793280` executable with adaptive depth enabled in both. Maximum RGB RMSE was 0.153/255. At most four of 921,600 pixels per view differed by more than eight levels in any channel, with a largest channel difference of 172. The moving-occluder test also passed. It skipped the depth split on 349 of 360 exposed frames, allocated zero Go objects and recovered when the occluder returned.

#### Moving-camera GPU timing

The full-scene report includes `PathFrames` in camera order on devices with timestamp support. `GPUDevice.CaptureGPUTimings` associates each submission with an entry in preallocated storage. The renderer publishes query results after the normal frame-slot fence. The benchmark waits for the tail after measurement and rejects missing, repeated or incomplete path samples. `PathGPU` still trims eight samples from each end for comparison with earlier runs.

Use `GPUMS`, `OpaqueMS`, the three entries in `ShadowMS`, and the page and dispatch counts to identify expensive poses. GPU passes may overlap. `RecordMS` and `FenceMS` belong to the same render submission. `WallMS` is the host interval while driving that pose. A slow GPU frame can raise wall time several poses later.

On the original path, pose 86 crossed a page boundary on all three cascades. The far strip requested four missing virtual geometry pages. When the feedback reached the CPU, poses 89–91 each repainted the entire 4096 × 4096 far map. The host paid for those frames several poses later. Three changes limit the cost.

* Offset each cascade's page boundaries by roughly a third of a page, in whole texels. Keep the far grid fixed. Each cascade still moves in 128-texel steps on its original texel lattice. This spreads the work on this path. Different camera trajectories can still cross several grids at once.
* Test the static placement hierarchy against the guarded repair frusta before recording a GPU dispatch. Reject a prototype only when all leaves miss both strips. The GPU still classifies and compacts individual instances for the remaining prototypes.
* Keep the last single-rectangle update and its submission frame. When matching fenced feedback requests detail, replay that area without scrolling it again. Reuse the repair while the older feedback drains. A change in residency during that wait, uncertain feedback, CPU requests, diagonal damage or an incompatible cache key takes the conservative full redraw path.

Across 120 poses, refreshed pages fell from 3,456 to 544 and fresh static shadow dispatches fell from 5,325 to 3,314. The new grid crossed 16 times versus 12 previously. One 32-page repair replaced three full redraws. The opening view retained 834,887 static instances and 989 virtual groups. Fully shadowed PBR lights now skip direct GGX and transmission after computing visibility. The timing comparison covers all changes together.

The following values are medians of four launches per build on the Ryzen 9 7900X and RTX 4080 SUPER with Go 1.27.0, 1280 × 720, incremental shadows, adaptive current-depth culling, clustered lighting and TAA. The control used `74d90db63` with the same per-submission timing instrumentation. Vulkan validation was off for timing. Each launch warmed up for 180 frames and measured 360 idle and 120 moving frames. All eight launches recorded zero Go allocations, bytes and collections in both intervals.

| Moving frame metric (ms) | Control | Updated |
| --- | ---: | ---: |
| Wall mean | 4.694 | 4.576 |
| Wall median | 4.132 | 4.409 |
| Wall p95 | 8.472 | 7.354 |
| Wall p99 | 16.764 | 8.981 |
| GPU mean | 4.533 | 4.329 |
| GPU median | 3.944 | 3.956 |
| GPU p95 | 6.691 | 6.622 |
| GPU p99 | 16.343 | 7.492 |
| GPU maximum | 16.968 | 7.778 |
| Opaque GPU median | 3.519 | 3.524 |
| Maximum render-thread fence wait | 14.327 | 6.089 |

GPU mean, p99, maximum and maximum fence wait use all 120 poses. GPU median, p95 and opaque median use the 104-sample summary. Wall p99 fell by 46% and GPU p99 by 54%. The wall median rose 6.7% moving and 4.4% idle. Opaque shading time was effectively unchanged. With just 120 frames, p99 represents the second-slowest sample. The results apply to this path and hardware.

Two more launches with the updated shadow layout and the original PBR fragments measured 3.528 and 3.571 ms for the opaque median and 4.466 and 4.207 ms for the moving wall median. The fully shadowed light shortcut has no clear timing advantage on this scene.

In separate validated runs, all five unjittered views passed against the original build (worst RGB RMSE 0.154/255 or less, at most three pixels per view above eight levels). All ten local, diagonal and path comparisons passed against forced redraws with CPU geometry verification enabled. At pose 89 the separate refinement check had RGB RMSE 0.012/255 and one pixel above eight levels. Both shadow checks also passed in ring mode. The moving-sphere test refreshed 25 pages and matched the forced redraw exactly.

#### Opaque rendering and masked foliage

The Jungle adapter now uses `pbr_opaque.material` for Blender surfaces without an alpha link. The cooker writes alpha one for these surfaces. The material disables blending, enables early depth tests and shares the existing PBR lighting model. This makes dense solid fields eligible for current-frame occlusion. The legacy PBR material retains its alpha handling. Masked foliage keeps the two-sided shader, 0.5 alpha cutoff, normal maps, shadow filtering and transmission.

The dedicated solid material registers large occluders before dense instance fields within equal world sort priorities. This can change equal-depth ties. The Jungle loader keeps tiers with a minimum projected radius of 128 pixels or more out of late compaction and gives these large cutouts priority within their masked group. This allows reuse of their static streams while stationary. Smaller fields use fresh depth each frame. A 4 × 4 depth lookup covers each visible, padded box at a finer pyramid level than the previous 2 × 2 lookup. An 8 × 8 trial rejected more sections but showed no meaningful additional speedup. Packing PBR light indices and specializing single-sun lighting also showed no consistent win.

Four fresh launches per build compared `cb026fa71` with the updated renderer on the same RTX 4080 SUPER and Ryzen 9 7900X. Both used Go 1.27.0, 1280 × 720, the same Blender 5.3 extraction, adaptive current-frame occlusion, incremental shadows, TAA and clustered lighting. Vulkan validation was off for timing. Each process warmed up for 180 frames, then measured 360 idle frames and the same 120 camera poses. The table reports medians of each per-launch statistic in milliseconds. GPU and opaque medians use the 104 interior poses. Both p99 values use all poses, so each run contributes its second-slowest frame.

| Metric | Control | Updated | Reduction |
| --- | ---: | ---: | ---: |
| Idle wall median | 4.039 | 3.392 | 16.0% |
| Moving wall median | 4.194 | 3.601 | 14.1% |
| Moving wall p95 | 7.266 | 6.038 | 16.9% |
| Moving wall p99 | 8.503 | 7.575 | 10.9% |
| Moving GPU median | 3.957 | 3.347 | 15.4% |
| Moving GPU p99 | 6.918 | 6.502 | 6.0% |
| Moving opaque GPU median | 3.538 | 2.900 | 18.0% |

All eight launches measured zero Go allocations, bytes and garbage collections in both windows. All paths refreshed 544 shadow pages and issued 3,314 fresh static shadow dispatches. Wall p99 ranged from 7.78 to 10.96 ms for the control and 6.84 to 7.75 ms for the updated renderer.

At the opening pose, the same 2,120,533 section instances passed frustum and detail selection. Current depth rejected 1,535,855 versus 1,285,646, leaving 584,678 versus 834,887. The additional visibility work raised idle static dispatches from 95 to 150. A separate control launch with the new counters measured 5,659,774 static triangles, including 3,480,902 masked triangles across 636,077 instances. The updated build submitted 4,229,588 static triangles, including 3,093,450 across 524,002 masked instances. `Static.Triangles`, `Static.MaskedTriangles` and `Static.MaskedInstances` follow the fenced instance counts. They measure work submitted after culling. These runs predate the Phase 7A fragment counters.

With Vulkan validation enabled, five poses compared against fresh control images had a maximum RGB RMSE of 0.231 on a 0–255 scale. At most nine of 921,600 pixels per pose differed by more than eight in any channel. The moving occluder test hid, exposed and hid all 4,225 cards. The PBR environment test passed. Both standalone foliage poses matched the CPU reference exactly on a passing run.

The standalone foliage test's process-wide zero-allocation check failed intermittently. Three of four updated launches recorded one to six 16-byte allocations over 360 idle frames. All three control executable reruns also failed with five or six each. A separate 1,800-frame heap trace captured a 16-byte allocation in the Go background scavenger growing its timer heap (`runtime.bgscavenge` → `runtime.(*timers).addHeap`). The check still counts runtime allocations.

#### Cross-engine check

The Godot 4.2.2 Forward+ and Kaiju pyramid captures matched all 176,585 foreground pixels in the opening silhouette. Foreground RGB RMSE was 15.47/255 against the virtualized mesh. Godot reported two Vulkan validation errors (`VUID-vkQueueSubmit-pSignalSemaphores-00067`) with mailbox presentation both with and without a separate render thread. Exclude these timings from speedup claims. The full Jungle scene has no measured cross-engine baseline yet.

## Phase 7A hardware counters and allocation checks

Set `KAIJU_GPU_STATS=1` **before starting the process** to enable Vulkan pipeline statistics on supported devices. The renderer also needs `GPUDevice.SetGPUTimingEnabled(true)`, which the full scene and pyramid already use. Launch the usual integration build with the extracted dataset and an existing output directory.

```powershell
$env:KAIJU_HIZ = "0"
$env:KAIJU_HIZ_STATIC = "0"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_GPU_STATS = "1"
try {
    .\kaijuengine.com.exe -integrationtest=jungle-scene
    if ($LASTEXITCODE) { throw "Pipeline statistics run failed" }
    $r = Get-Content "$env:KAIJU_JUNGLE_OUTPUT/scene-report.json" -Raw | ConvertFrom-Json
    $r.PipelineStatistics
    $r.PathGPU.PassMedianMS
    $r.PathGPU.PipelineTotals
} finally {
    Remove-Item Env:KAIJU_GPU_STATS
}
```

`PipelineStatistics` is `disabled`, `unsupported` or `enabled`. The disabled path uses the original timestamps without recording statistics queries. Unsupported devices can still render. Check for a complete enabled capture before using the counters. The full-scene test rejects gaps, dropped queries, missing solid or masked camera work, shadow work during settled idle, and a moving path with no shadow vertices. Use ordinary runs for timing comparisons. The extra queries can affect scheduling and timing. The comparison runner disables them and rejects diagnostic reports. Save each report before the next launch.

* `IdleGPU.PipelineTotals` and `PathGPU.PipelineTotals` sum the same distinct completed frames as the timestamp summaries. Divide by `Samples` for the mean per frame. `PathFrames[i].Statistics` retains all 120 poses, including the eight at each end excluded from the summaries.
* `EarlySolid`, `EarlyMasked`, `LateSolid` and `LateMasked` cover the camera's opaque pass before and after current-frame depth reduction. Unsplit frames record all their work as early. `ShadowSolid` and `ShadowMasked` cover the directional shadow draws. The stock masked PBR and masked depth fragment shaders identify cutouts. Other shaders in these passes count as solid.
* `Vertex` and `Fragment` count shader invocations. `Clipping` counts primitives leaving clipping. A solid depth-only draw can report zero fragment invocations. Discarded fragments can still execute the shader. Dividing camera fragment invocations by screen pixels estimates shading workload per output pixel, without identifying spatial overdraw or the cost of each invocation.
* The opaque timestamp includes `opaque-prepare` (initial compute), `opaque-early` (initial render), and on split frames `opaque-depth` (pyramid), `opaque-cull` (late culling) and `opaque-late` (resumed rendering). Each median uses only frames containing that stage. Do not add the nested timings to the parent.
* Each frame slot reserves 256 query ranges across all views. Consecutive draws of the same class share a query. Results are 64-bit and read after the existing frame fence. `Dropped` marks overflow or failed readback. Discard incomplete samples.

### Measured workload

One launch per policy on the RTX 4080 SUPER at 1280 × 720, with validation off, TAA and incremental shadows, gave these means over the 104 interior moving poses. The two policies used the same camera and materials.

| Current-frame depth | Masked vertex invocations | Masked fragment invocations | Solid fragment invocations | Masked share of camera fragments |
| --- | ---: | ---: | ---: | ---: |
| Off | 13,976,484 | 6,770,016 | 1,711,411 | 79.8% |
| Adaptive | 5,964,315 | 5,992,391 | 1,691,739 | 78.0% |

Adaptive depth cut masked vertex work by 57.3% and masked fragment work by 11.5%. The latter still averaged 6.50 invocations per output pixel. A selective masked depth prepass needs its own image and GPU time comparison to establish whether avoiding shading pays for the extra vertex and opacity work.

### Allocation boundaries

The full scene, isolated pyramid, foliage and exposed-field tests now drain prior render-thread submissions before **both** process-wide heap snapshots. A reusable FIFO barrier includes presentation and render callbacks without forcing a GPU idle wait. The wall clock intervals retain their original host update boundaries. With `KAIJU_JUNGLE_REQUIRE_ZERO=1`, any idle Go allocation or allocated byte fails the Jungle tests. No runtime or background allocations are subtracted.

The foliage benchmark releases temporary extraction and texture data with `debug.FreeOSMemory` once at warmup frame 20, matching the full scene. This lets Go finish reclaiming startup memory before frames 120 to 480 are measured. The 360-frame interval, scheduler and garbage collector remain unchanged. The test reports collections and the change in released heap memory alongside the raw counters. With statistics enabled it also verifies that the settled camera uses only masked draws and cached shadows. Run `-integrationtest=current-depth` with `KAIJU_HIZ_MEASURE=1` and `KAIJU_HIZ_CURRENT=1` or `adaptive` to check the split and bypass paths without the dataset.

In a separate development run with counters enabled the foliage test caught one 112-byte allocation. Its origin remained unconfirmed across 24,480 profiled frames. The host now uses separate locks for render callback queues and host timers so the two threads can drain unrelated work concurrently. All 16 final fresh foliage launches passed with zero objects, bytes and collections across 5,760 idle frames. Each combination of validation and hardware counters ran four times. Keep the strict check enabled to catch any recurrence.

## Phase 7B masked depth prepass

`KAIJU_MASKED_PREPASS` defaults to `off`. Set it before device and shader creation. Both opt-in modes build the same Vulkan pipeline. The Jungle scene marks eligible static fields with `StaticInstances.SetMaskedDepthPrepass(true)` before registering the drawings.

| Mode | Selection at the existing projected-radius LOD boundaries | Staged sections | Opening depth draws |
| --- | --- | ---: | ---: |
| `off` | Original single-pass shading | 0 | 0 |
| `selective` | Masked tiers from 128 up to 1000 pixels, excluding full-resolution trees | 68 | 54 |
| `all` | Every eligible static masked tier | 185 | 167 |

Selection uses the existing GPU detail decisions. The additional draws read the same compacted instance buffers, indirect commands, vertex shader and descriptors. Each replay stays in the corresponding early or late opaque phase. The unselected virtual section, debug views and shadow passes retain their existing paths. The prepass requires split static streams. The scene checks for actual replay draws in both timing and image runs to catch missing pipelines or unsupported configurations.

The depth shader shares the PBR opacity sample, vertex alpha and 0.5 cutoff. It masks writes to every color attachment. A positive constant depth bias of two units places temporary depth behind the winning surface. The original strict `Less` color draws then restore the final depth in their original order. This preserves the tie-breaking rule for overlapping cutouts. An earlier `Equal` color experiment reduced shading more aggressively but changed up to 44 pixels per selective pose and 344 with full replay. Rebuild the depth variant from `src/editor/editor_embedded_content/editor_content/renderer` with the Vulkan SDK when updating the cutout.

```powershell
glslc -O -DMASKED -DKAIJU_MASKED_DEPTH src/pbr.frag -o spv/pbr_masked_depth.frag.spv
spirv-val spv/pbr_masked_depth.frag.spv
```

### Reproduce the comparison

From `src`, use the extracted scene in `KAIJU_JUNGLE` and a fresh output directory. The runner rotates three launches of each mode with adaptive Hi-Z fixed. It disables statistics during timing and rejects changes to opening geometry, incomplete draws or nonzero Go heap counts in either interval. For existing timing reports use `junglecompare -masked off.json selective.json all.json` with equal launch counts for each supplied mode.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_VULKAN_VALIDATION = "0"
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
go run ./tools/jungle/cmd/junglecompare -masked -run ../kaijuengine.com.exe -dir ../.cache/phase7b-timings
```

For a separate diagnostic launch per mode, use the Phase 7A command with `KAIJU_GPU_STATS=1`, `KAIJU_VULKAN_VALIDATION=1` and the desired `KAIJU_MASKED_PREPASS`. Save each report separately. Sum `EarlyMasked` and `LateMasked` for color, then add `MaskedDepth` to measure total camera cutout work. The prepass and PBR fragment programs have different costs. `Static.MaskedDepthDraws` counts issued depth draw calls separately from normal draws. The original geometry counts still describe the visible scene once.

### Hardware workload

One validated launch per mode on an RTX 4080 SUPER at 1280 × 720 with adaptive Hi-Z, incremental shadows and TAA. Values are mean invocations per frame over the 344 interior idle frames and 104 interior moving poses. No query ranges were dropped.

| Interval | Mode | Masked PBR fragments | Extra depth fragments | Extra depth vertices |
| --- | --- | ---: | ---: | ---: |
| Idle | Off | 6,852,510 | 0 | 0 |
| Idle | Selective | 6,394,581 | 1,418,638 | 1,270,294 |
| Idle | All | 4,930,622 | 6,826,598 | 6,198,113 |
| Moving | Off | 5,994,479 | 0 | 0 |
| Moving | Selective | 5,533,759 | 1,321,888 | 1,259,664 |
| Moving | All | 4,389,642 | 5,944,739 | 5,964,315 |

On the path, selective replay removed 7.7% of the masked PBR fragment invocations while adding 21.1% to masked vertex work. Full replay removed 26.8% but doubled masked vertex work. The original masked color draw vertex counts were identical in all modes. Each opening pose showed 584,678 visible static instances and 4,229,588 static triangles, including 3,093,450 masked triangles.

The five settled no-jitter image checks used poses 0, 30, 60, 90 and 119 and fresh references from Phase 7A commit `9249bb2b`. A new launch with replay disabled differed by 0–6 pixels per pose. Selective replay differed by 2–6 pixels, and full replay differed by 0–9. The worst RGB RMSE across all three comparisons was below 0.154 on the 0–255 scale. All passed the existing limits. The captures were not bit-identical.

### Timing and decision

Keep the prepass **off by default**. The reduction in expensive PBR invocations did not translate into a repeatable GPU time saving on this scene and device. The additional vertex and opacity work is included in the opaque timestamp.

The control executable was built from `9249bb2b`. The candidates used the same Go 1.27.0 build tags, RTX 4080 SUPER, adaptive Hi-Z, TAA and incremental shadows. Validation and pipeline statistics were disabled for timing. Each mode ran first, second and last once over three rounds. Values in milliseconds are medians of the three launch statistics. Brackets show the range of GPU medians.

| Interval | Mode | GPU median [range] | GPU change | GPU p95 | Opaque median | Wall median |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Idle | Off | 3.320 [3.316–3.338] | — | 3.852 | 2.916 | 3.583 |
| Idle | Selective | 3.421 [3.415–3.471] | +3.0% | 3.587 | 3.018 | 3.561 |
| Idle | All | 4.418 [4.402–4.536] | +33.1% | 5.140 | 4.009 | 4.831 |
| Moving | Off | 3.361 [3.329–3.570] | — | 5.894 | 2.933 | 3.710 |
| Moving | Selective | 3.440 [3.428–3.498] | +2.4% | 5.849 | 3.005 | 3.574 |
| Moving | All | 4.440 [4.370–4.640] | +32.1% | 6.965 | 4.002 | 4.895 |

Selective replay had slightly lower median wall time and GPU p95. The moving GPU median ranges overlap, and both idle and moving opaque medians rose. Three launches per mode on one GPU do not establish a general speedup. All nine launches recorded **zero heap objects, zero allocated bytes and zero garbage collections** across 3,240 idle and 1,080 moving frames. Every launch updated 544 shadow pages over the camera path.

## Phase 7C masked shading and vegetation ordering

Two independent experiments use the existing masked color pass. Both default to off. The comparison fixes adaptive current-frame Hi-Z and disables the Phase 7B prepass.

* `KAIJU_MASKED_SHADING=1` builds a second static PBR pipeline for a sky-lit view with one directional light in slot zero. The renderer checks the uploaded lighting state for each view and frame slot. The specialized shader omits the light loop, cluster lookup, point and spot branches, and the legacy lighting fallback. It keeps every material texture, alpha cutoff, two-sided normal, transmission, directional shadow, indirect-lighting and HDR calculation. Other lighting configurations and unavailable pipelines use the stock shader.
* `KAIJU_VEGETATION_ORDER=1` makes Jungle Ruins call `StaticInstances.SetMaskedFrontToBack(true)` on static cutouts before registration. Each field stores up to 32 bounds sampled evenly in spatial leaf order. Its sort key is the nearest sampled center in camera space among samples passing the frustum and projected-radius tier. Each view reuses its last key while the projection and pose stay fixed. Empty samples sort last and ties preserve submission order. The renderer sorts indices within the same shader, opaque phase and explicit sort priority. It keeps each GPU-compacted field intact, so placements within a single draw can still overlap in depth.

`Static.MaskedSpecializedDraws` counts actual color draw commands using the sun variant. `MaskedOrderedDraws` counts draw commands inside ordered runs, and `MaskedReorderedDraws` counts those whose field changed position. One command can contribute to all three. The Jungle image and timing checks reject silent fallback and ordering that moved no draws. Shadows, virtual geometry, visibility, indirect streams and the depth pyramid keep their existing paths.

Rebuild the specialized shader from `src/editor/editor_embedded_content/editor_content/renderer` after changes to the shared PBR shader.

```powershell
glslc -O -DMASKED -DKAIJU_MASKED_SUN src/pbr.frag -o spv/pbr_masked_sun.frag.spv
spirv-val spv/pbr_masked_sun.frag.spv
```

### Reproduce the four-way comparison

From `src`, set `KAIJU_JUNGLE` to the extracted dataset and use a new run directory. The runner launches four rounds of four modes. Each mode occupies every position once, and every ordered pair occurs once in consecutive positions within a round. Each run requires zero Go heap allocations and bytes during both idle and camera motion. The comparison also checks the scene, camera, device, opening geometry, feature counters and timing coverage.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_VULKAN_VALIDATION = "0"
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
go run ./tools/jungle/cmd/junglecompare -vegetation -run ../kaijuengine.com.exe -dir ../.cache/phase7c-timings
```

To compare saved reports from different builds, pass the timing JSON files to `junglecompare -vegetation` instead of using `-run`. Use equal launch counts, including an off control. Run statistics and image checks separately with the same scene, adaptive depth and `KAIJU_MASKED_PREPASS=off`. Use the Phase 7A diagnostic command for each row below. Keep the reports separately as the integration test overwrites `scene-report.json`.

### Hardware counters and quality

One validated capture per mode on the RTX 4080 SUPER at 1280 × 720, with TAA and incremental shadows. The table reports mean masked PBR fragment invocations over 344 idle frames and 104 interior camera poses. Each mean uses the sum of `EarlyMasked.Fragment` and `LateMasked.Fragment` divided by the corresponding sample count. The shader changes work per invocation, so invocation counts alone cannot predict GPU time.

| Mode | Shading | Ordering | Idle fragments | Moving fragments | Moving change |
| --- | ---: | ---: | ---: | ---: | ---: |
| Off | 0 | 0 | 6,874,137 | 5,992,133 | — |
| Shading | 1 | 0 | 6,872,190 | 6,051,503 | +1.0% |
| Ordering | 0 | 1 | 6,949,210 | 6,135,725 | +2.4% |
| Both | 1 | 1 | 6,960,446 | 6,139,618 | +2.5% |

All four modes averaged 5,964,315 masked vertex invocations and 2,522,622 masked primitives leaving clipping on the path. Those counts matched at every interior pose, with zero dropped queries. All modes updated 544 shadow pages. The ordered modes moved 147 of 167 opening draw commands. Both reduced fragment invocations at only 13 of the 104 moving poses.

The image comparison used a fresh control built from `1ca58907d` and settled, unjittered poses 0, 30, 60, 90 and 119. A repeat control changed 0–5 pixels per pose. Shading changed 1–6, ordering 6–21 and both 7–19 out of 921,600. Worst RGB RMSE was below 0.177 on the 0–255 scale. No pose had more than 12 pixels exceeding an 8-level channel difference. All passed the existing limits. Reordering can change which surface wins at equal depth, so bitwise identity is not guaranteed.

### Timing and decision

Sixteen fresh launches used the same RTX 4080 SUPER, Go 1.27.0, 1280 × 720, TAA, incremental shadows and adaptive Hi-Z. The off executable was built from `1ca58907d`. The other three modes used a single Phase 7C binary. Both validation and pipeline statistics were disabled for timing. Each value is the median of four launch statistics in milliseconds. Brackets show the range of GPU medians. Recording is the render thread's CPU time for command recording. It overlaps GPU and host work.

| Interval | Mode | GPU median [range] | Change | GPU p95 | Opaque median | Recording | Wall median |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Idle | Off | 3.380 [3.299–3.457] | — | 3.924 | 2.948 | 1.017 | 3.600 |
| Idle | Shading | 3.219 [3.182–3.269] | −4.8% | 3.747 | 2.795 | 1.136 | 3.452 |
| Idle | Ordering | 3.313 [3.281–3.404] | −2.0% | 3.901 | 2.893 | 1.168 | 3.618 |
| Idle | Both | 3.246 [3.164–3.384] | −4.0% | 3.800 | 2.826 | 1.420 | 3.591 |
| Moving | Off | 3.438 [3.329–3.490] | — | 5.886 | 2.958 | 1.411 | 3.651 |
| Moving | Shading | 3.305 [3.236–3.447] | −3.9% | 5.753 | 2.828 | 1.652 | 3.616 |
| Moving | Ordering | 3.375 [3.312–3.510] | −1.8% | 5.821 | 2.920 | 1.839 | 3.585 |
| Moving | Both | 3.262 [3.206–3.380] | −5.1% | 5.643 | 2.831 | 1.752 | 3.545 |

All 5,760 idle and 1,920 moving frames recorded **zero Go heap objects, zero allocated bytes and zero garbage collections**. Each launch used 344 idle and 104 moving GPU samples and the same opening geometry.

As a separate TAA check, each timing launch's opening screenshot was compared with the off diagnostic screenshot. RGB RMSE stayed below 0.015 for both the control and shading alone, and below 0.047 for both ordered modes. At most eight pixels in a frame changed by more than eight levels in any channel. These checks cover the opening view and do not quantify temporal artifacts along the entire camera path.

Prefer the specialized shader for further testing. It had the lowest opaque median in both intervals and beat the control's moving GPU median in all four rounds. Combining it with ordering produced the lowest overall moving GPU median, but beat shading alone in only two rounds. The moving GPU ranges overlap. Ordering alone had higher CPU recording time, and its hardware counters showed more fragment invocations. This group-level ordering has not demonstrated a reliable overdraw reduction. Keep both features opt-in pending measurements on other scenes and devices.

## Phase 7D traversal under memory pressure

Use `jungle-traversal` to drive residency from the current camera without preselecting the union of a known track. The original `jungle-scene` remains the controlled dolly and allocation test. Both use the same Blender export, projection, materials, lighting, two-pixel geometry error and shadow setup.

Run from the repository root in a clean PowerShell session with the extracted dataset.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\jungle-phase7d"
$env:KAIJU_HIZ = "0"
$env:KAIJU_HIZ_STATIC = "0"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_VULKAN_VALIDATION = "1"
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=jungle-traversal
```

Set `KAIJU_VULKAN_VALIDATION=0` for a separate timing run. Archive `traversal-report.json` and the PNGs before reusing the output directory. Require a successful exit and `Complete=true`.

| Poses (inclusive) | Leg | Camera motion |
|---|---|---|
| 0–31 | Turn | Rotate 360° at the opening eye |
| 32–71 | Canopy | Cross the palms and the x = 640 m boundary |
| 72–95 | Foliage | Inspect a two-sided leaf crown up close |
| 96–135 | Aerial | Look back at the pyramid from 160 m elevation |
| 136–143 | Return | Hold the exact opening pose |

The camera cuts between legs and clears temporal history. For a custom replay, set `KAIJU_TRAVERSAL_PATH` to a JSON file containing 1–4,096 poses in Kaiju's Y-up world coordinates. Give each pose a position in meters and two orthogonal unit vectors. A custom replay is a single leg with one frame per pose.

```json
[
  {"Eye":[650,28,-753],"Forward":[0,0,-1],"Up":[0,1,0]},
  {"Eye":[580,8.7,-767],"Forward":[0,0,-1],"Up":[0,1,0]}
]
```

### What the benchmark measures

The loader selects potential detail bands and shadow casters around the live eye, allowing all rotations within an 8 m travel radius. Phase 7D rebuilt changed placement fields in exporter order. Phase 7E keeps the same track and switches the active spatial blocks in persistent fields.

After 180 warmup frames, pose zero flushes virtual geometry detail, including old requests and feedback. Pinned roots remain drawable. Phase 7M defers reuse and destruction until the old readers finish. The indirect verification path still drains the device. `KAIJU_TRAVERSAL_POOL_MIB` controls active detail memory (1–1,024 MiB, default 32). Add `RetiringBytes` to `PoolBytes` for physical detail storage during a reduction. `KAIJU_TRAVERSAL_UPLOAD_MIB` controls uploads per frame (1 through the pool size, default 4 or the smaller pool size). These limits exclude static vegetation, pinned roots, textures, staging and hierarchy data. For a control, set the pool to 512 and uploads to 16. The built-in track at 32 MiB or less requires real evictions after the cold flush. Larger pools and custom paths still check the budget and page accounting.

The report keeps every frame, including cold start and cuts. `WallMS` includes a render-thread barrier to associate streaming counters with each pose. `RestageMS` is the host portion spent selecting and publishing placements, already included in wall time. GPU timestamps arrive asynchronously. Per-leg medians, p95 and maxima describe this synchronized test. Use the dolly for steady-state throughput and zero-allocation checks.

For untimed checks the test restores the normal 512/16 MiB budgets and disables TAA. It checks the final pose first, then the midpoint of each earlier leg. Custom paths check the last, first and middle poses when distinct. `HoldFrames` includes at least 23 frames for feedback and shadow caches to settle. Each check compares the count of visible plus occluded repeated sections to a full-source frustum query independent of residency and LOD. This checks aggregate counts at the sampled views. It cannot rule out a transient hole or a swap between equally sized sets during motion.

The default route also compares `traversal-opening.png` to `traversal-143.png`. The test fails if RGB RMS exceeds one level on a 0–255 scale or more than 0.1% of pixels change by over eight levels in any channel. Other checkpoints write `traversal-NNN.png`.

### Phase 7D baseline at commit `2117b33e`

One 1280 × 720 run on an RTX 4080 SUPER with Go 1.27.0, validation and pipeline statistics disabled, adaptive current-frame occlusion, incremental shadows, TAA and a 32/4 MiB detail pool gave the following results. The Phase 7B and 7C experiments were off.

| Leg | Median GPU (ms) | Median wall (ms) | p95 wall (ms) | Max wall (ms) | Restages | Detail uploads / evictions (pages) |
|---|---:|---:|---:|---:|---:|---:|
| Turn | 20.28 | 18.01 | 33.74 | 45.92 | 0 | 200 / 27 |
| Canopy | 20.56 | 20.41 | 764.19 | 817.44 | 4 | 5 / 7 |
| Foliage | 19.46 | 19.92 | 780.38 | 1,042.53 | 1 | 3 / 2 |
| Aerial | 5.13 | 5.10 | 168.38 | 700.27 | 1 | 1 / 1 |
| Return | 28.65 | 27.05 | 995.54 | 995.54 | 1 | 0 / 0 |

The cold flush discarded 1,061 detail pages. The run then uploaded 209 and evicted 37, peaking at 33,554,432 pool bytes and 4,184,352 uploaded bytes in a frame. All five section counts matched. The unjittered return image had RGB RMS 0.194 and 68 of 921,600 pixels above eight levels of error.

**Region changes stalled in Phase 7D.** The opening window staged 5,823,718 of 8,653,081 surface placements. All seven restages took over 600 ms of wall time. In all, 29 of 144 frames exceeded 100 ms, including spikes several frames after publication.

A second timing run raised only the detail pool limit to 512 MiB, keeping uploads at 4 MiB per frame. This eliminated evictions and increased detail uploads to 1,835 pages. Again 29 frames exceeded 100 ms and the worst took 1,092.48 ms. Evictions alone cannot explain these delays. The runs had different detail residency during motion, and the settled screenshots only test recovery after normal budgets return.

## Phase 7E incremental placement residency

Use the Phase 7D launch commands with a fresh output directory, such as `$PWD\.cache\jungle-phase7e`. Keep validation off for timing. For the memory control change only `KAIJU_TRAVERSAL_POOL_MIB` to 512 and leave `KAIJU_TRAVERSAL_UPLOAD_MIB` at 4. For a separate idle test set `KAIJU_JUNGLE_REQUIRE_ZERO=1`. After warmup the traversal drains the render thread, measures 360 stationary frames and drains again. Any Go heap allocation fails the run. The idle interval precedes the timed route.

### Placement pipeline

1. Build one ground-plane Morton ordering per prototype on loading workers. Group 128 placements per spatial block and keep bounds on radii and centers. Material sections and LOD bands share a single immutable source. The independent visibility check retains the original bounds after releasing its copy of the transforms.
2. When the eye leaves the 8 m window, rebuild compact lists of candidate leaf ranges from block bounds. The host publishes them between render submissions. Drawings, descriptors and source buffers persist. Camera and shadow lists are separate. The compute shader tests the exact frustum and projected radius of each candidate. Paged draws use GPU compaction throughout. The optional CPU range path remains available to ordinary static drawings.
3. Promote newly selected 32-placement leaves to device-local storage with transfer commands on the graphics queue. Coalesce adjacent cells, bounds and matrices. A single 16 MiB budget covers new source copies across all views each frame. The shader can read any deferred leaf from its identical host-visible mapping until its device copy is ready. Reusing a leaf in another material or view does not duplicate the upload.
4. Allocate each view's output and fenced headers from shared buffers, growing individual output ranges on demand. After the frame safety interval, reclaim up to 256 ranges per frame. Excess empty slabs are retired through the same bounded queue as other GPU resources. The queue frees up to 64 buffer/memory pairs or descriptor batches per frame and drains fully at shutdown.

The JSON `Placements` counters are independent of `Streaming` for virtual geometry. `UploadedBytes` counts new immutable source transfers. `ListBytes` tracks active leaf IDs separately. `FallbackLeaves` counts host selections across views, including repeats. `OutputGrowths` counts new or expanded output ranges. `ArenaBytes` covers reserved output and header buffers, including unused space. `ResidentBytes` counts populated device-local placement data. These two measures do not cover total memory use. The renderer reserves source address space for the complete prototype, keeps a mapped fallback and retains promoted leaves until the source is released. This is still a memory-resident workload.

### Cold placement test

Use a custom route starting outside the scene and jumping directly into the forest. This exercises the mapped fallback during measurement. The normal traversal already warms the opening placement source before it flushes virtual geometry detail.

```powershell
$outside = @{ Eye=@(9000,500,9000); Forward=@(0,0,1); Up=@(0,1,0) }
$forest = @{ Eye=@(650,28,-753); Forward=@(0,0,-1); Up=@(0,1,0) }
$close = @{ Eye=@(580,8.7,-767); Forward=@(0,0,-1); Up=@(0,1,0) }
$env:KAIJU_TRAVERSAL_PATH = "$env:KAIJU_JUNGLE_OUTPUT\cold.json"
New-Item -ItemType Directory -Force $env:KAIJU_JUNGLE_OUTPUT | Out-Null
@($outside) + (@($forest) * 40) + @($close) |
    ConvertTo-Json -Depth 4 | Set-Content -Encoding ascii $env:KAIJU_TRAVERSAL_PATH
.\kaijuengine.com.exe -integrationtest=jungle-traversal
Remove-Item Env:KAIJU_TRAVERSAL_PATH
```

### Phase 7E results

These are individual synchronized replays on the same RTX 4080 SUPER at 1280 × 720 with Go 1.27.0, adaptive Hi-Z, incremental shadows and TAA. Validation and hardware statistics were disabled for timing. The cold flush and all seven region transitions remain in each 144-frame sample. P95 uses the nearest rank across the entire replay.

| Revision | Detail pool | Total wall (s) | P95 wall (ms) | Worst frame (ms) | Frames over 100 ms | Uploads / evictions |
|---|---:|---:|---:|---:|---:|---:|
| 7D | 32 MiB | 14.33 | 700.27 | 1,042.53 | 29 | 209 / 37 |
| 7E | 32 MiB | 2.53 | 30.55 | 36.53 | 0 | 209 / 37 |
| 7D | 512 MiB | 14.35 | 670.09 | 1,092.48 | 29 | 1,835 / 0 |
| 7E | 512 MiB | 2.41 | 30.93 | 35.83 | 0 | 1,835 / 0 |

The 32 MiB run staged 5,873,035 surface placements at the opening. The slowest host reselection took 2.54 ms. The placement arena reserved 3.96 GiB at the opening and peaked at 4.65 GiB including mapped headers. The cold placement test entered the forest in 32.52 ms. It used 911,794 fallback leaf references across views on entry and peaked at 16,777,192 bytes of source uploads in one frame, below the 16 MiB limit.

The separate validation run passed all five visibility checks. With validation disabled, both the traversal and the original dolly passed the 360-frame idle test with zero allocations, zero allocated bytes and no garbage collections. The original dolly also allocated zero bytes across its 120 moving frames. The moving traversal still allocates when lists or buffers grow.

The largest RGB RMS difference across the opening and five settled screenshots against Phase 7D was 0.622 on the 0–255 scale. At most 153 of 921,600 pixels in a frame differed by over eight levels in any channel. These checks do not measure image quality during an upload.

The improvement came primarily from removing stalls. Median GPU time in milliseconds changed from 20.28 to 22.10 in the turn, 20.56 to 22.26 in the canopy, 19.46 to 18.10 near foliage, 5.13 to 5.36 in the aerial view and 28.65 to 29.69 on return. The broader candidate lists, additional buffer reads and per-view output capacity remain costs to investigate.

## Phase 7F compact placement visibility

The traversal uses [compact paged placements](virtualized_geometry.md#compact-paged-placements). Its GPU jobs classify each compatible set of sections once per pass and emit one four-byte model reference per visible placement. Each section keeps its own material and indexed command. Different cascade frusta and repair strips still need their own visibility tests. The ordinary `jungle-scene` dolly uses the original fixed selection and serves as a separate regression check.

### Reproduce the comparison

Follow the Phase 7D build and dataset setup. Run each capture in a fresh process with validation and hardware statistics disabled, adaptive current-frame Hi-Z, TAA, incremental shadows and the default 32/4 MiB detail budgets. Keep the same hardware, driver and window size for both runs. To measure the matrix control and default candidate with one build, run from the repository root in a clean shell.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_STATIC_IDS = "0"
$env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\matrix-control"
.\kaijuengine.com.exe -integrationtest=jungle-traversal
if ($LASTEXITCODE) { throw "control failed" }
$env:KAIJU_STATIC_IDS = "1"
$env:KAIJU_STATIC_SHARE = "1"
$env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\compact-placements"
.\kaijuengine.com.exe -integrationtest=jungle-traversal
if ($LASTEXITCODE) { throw "candidate failed" }
Set-Location src
go run ./tools/jungle/cmd/junglecheck -baseline ../.cache/matrix-control -candidate ../.cache/compact-placements -require-zero -out ../.cache/compact-placements/check.json
```

The checker also accepts an archived Phase 7E traversal with matching settings and the six PNGs next to the report. It checks all 144 frames for a placement arena peak below 1 GiB, requires evidence of shared work, compares visible and rejected counts at all five checkpoints and applies the existing RGB limits to each capture including the opening. The strict idle option requires 360 frames with zero Go allocations, bytes and collections. Compare timing distributions across multiple launches. No individual timing is a pass/fail threshold. Use `KAIJU_STATIC_SHARE=0` with IDs enabled for a separate dispatch control. The checker deliberately rejects that control as a candidate.

### Phase 7F results

The Phase 7E baseline (`f1db0d7fb`) and Phase 7F each ran in three fresh processes at 1280 × 720 on a Ryzen 9 7900X and RTX 4080 SUPER with driver 621.47. Both builds used Go 1.27.0, CGO disabled and the `debug,editor,filedrop,rawsrc` tags. Each launch included 180 warmup frames, 360 strict idle frames and 144 timed poses. Times below are medians of the three per-run statistics.

| Jungle Ruins traversal | Phase 7E | Phase 7F |
| --- | ---: | ---: |
| Peak placement arena | 4,760 MiB | 280 MiB |
| Idle Go allocations, bytes and collections | 0 | 0 |
| Total wall time | 2,489.93 ms | 2,330.34 ms |
| Wall time p95 | 30.80 ms | 31.02 ms |
| GPU median | 19.36 ms | 18.03 ms |
| GPU p95 | 31.95 ms | 31.44 ms |
| GPU median, turn | 21.41 ms | 20.39 ms |
| GPU median, canopy | 21.68 ms | 19.01 ms |
| GPU median, foliage | 17.72 ms | 16.41 ms |
| GPU median, aerial | 5.26 ms | 4.39 ms |
| GPU median, return | 29.27 ms | 30.86 ms |

The arena includes reserved device output and mapped header capacity, including unused slab space. It excludes source placements, geometry residency and other GPU resources. All three runs used 280 MiB, a 94.1% reduction. The 1 GiB target is a regression check for this route. Larger scenes can grow the arena further.

With compact IDs enabled and sharing disabled (`KAIJU_STATIC_IDS=1`, `KAIJU_STATIC_SHARE=0`), the same Phase 7F binary used 408 MiB and issued 215,581 paged visibility dispatches. Sharing reduced this to 80,647 in each run, avoiding 62.6% of dispatches. Each traversal still uploaded 209 geometry pages and evicted 37.

Total wall time fell 6.4% and median GPU time fell 6.9%. The eight-frame return leg took 5.4% longer on the GPU, and wall p95 increased by 0.22 ms. The worst wall frame across launches rose from 36.96 to 68.34 ms. That spike occurred at pose 54 with 19.47 ms GPU time. The other two Phase 7F launches peaked at 36.51 and 35.14 ms.

All three candidates matched the third baseline's visible and occluded counts at each settled checkpoint. Across 18 image comparisons the largest RGB RMS error was 0.262 on a 0–255 scale. At most 26 of 921,600 pixels per capture differed by more than eight in any channel. These checks cover the opening and settled poses. Separate validation runs completed without Vulkan warnings or errors for the default, masked depth prepass and masked shading paths. The cold-entry test completed all three checks within the 16 MiB per-frame upload budget. The fixed-selection dolly recorded zero Go allocations, bytes and collections over 360 idle and 120 moving frames.

## Phase 7G shadow depth during refinement

Phase 7F redrew every cascade on all 144 poses under the 32 MiB pool limit. During the return the camera had stopped moving and no geometry pages changed, yet the outstanding refinement requests still triggered 24 full cascade draws in eight frames. The renderer now [keeps depth when the resident selection is unchanged](virtualized_geometry.md#shadow-depth-during-refinement) and runs the virtual geometry selectors separately when requests remain outstanding.

### Repeated comparisons

Use the Phase 7F setup with compact IDs and sharing enabled for both builds. Save each run in its own output directory. From `src`, repeat the two directory flags in matching order. For example, with captures in the repository's local cache, run

```powershell
$env:CGO_ENABLED = "0"
$d = "../.cache/jungle-phase7g"
go run ./tools/jungle/cmd/junglecheck -require-zero -out "$d/check.json" `
    -baseline "$d/base1" -candidate "$d/final1" `
    -baseline "$d/base3" -candidate "$d/final2" `
    -baseline "$d/base4" -candidate "$d/final3"
```

The checker keeps every pair's results. For each run it computes nearest-rank percentiles and the 95th percentile of absolute differences between consecutive frame times. The combined results use the median of each run statistic and report the absolute worst frame separately. The pose range measures the slowest minus fastest time for each identical pose across launches. Use an odd number of launches for an unambiguous middle value.

For a separate image check, set `KAIJU_TRAVERSAL_CAPTURE=1` in both builds with the capture hook. This writes 12 additional PNGs during the default route before restoring normal residency budgets. The checker applies the same RGB limits and rejects mismatched capture modes or pose lists. Readback affects timing, so leave the setting off for performance comparisons.

### Phase 7G results

The Phase 7F baseline (`8080dd033`) and Phase 7G each ran in three fresh processes. Both used a Ryzen 9 7900X, RTX 4080 SUPER, driver 621.47, Go 1.27.0, 1280 × 720, adaptive Hi-Z, incremental shadows, TAA and the 32/4 MiB pool and upload budgets. Each run covered 180 warmup, 360 idle and 144 timed frames. Validation, pipeline statistics and moving captures were off during timing.

| Metric | Phase 7F | Phase 7G |
| --- | ---: | ---: |
| GPU median | 17.99 ms | 6.46 ms |
| GPU p95 | 31.61 ms | 26.62 ms |
| GPU p99 | 33.51 ms | 33.22 ms |
| Sum of GPU frame intervals | 2,296.87 ms | 1,551.06 ms |
| Total wall time | 2,309.74 ms | 1,578.29 ms |
| Wall p95 | 31.14 ms | 26.61 ms |
| Wall p99 | 34.54 ms | 33.51 ms |
| GPU frames over 16.67 ms | 85 | 41 |
| Wall frames over 16.67 ms | 78 | 39 |
| Same-pose GPU range p95 | 1.57 ms | 1.18 ms |
| Same-pose wall range p95 | 6.18 ms | 4.28 ms |
| Adjacent GPU delta p95 | 3.85 ms | 14.27 ms |
| Adjacent wall delta p95 | 11.05 ms | 17.78 ms |
| Full cascade draws | 432 | 152 |
| Shadow pages updated | 442,368 | 159,213 |
| Peak placement arena | 280 MiB | 280 MiB |

| GPU median by camera segment | Phase 7F | Phase 7G |
| --- | ---: | ---: |
| Turn | 19.88 ms | 19.01 ms |
| Canopy | 18.82 ms | 6.99 ms |
| Foliage | 16.22 ms | 6.48 ms |
| Aerial | 4.36 ms | 4.38 ms |
| Return | 30.74 ms | 5.94 ms |

The return required three full cascade draws instead of 24. The first pose after the cut still took 31.84 ms on the GPU. The seven following poses reused all three depth maps. Across launches the worst wall frame fell from 72.08 to 35.05 ms. Same-pose repeatability improved, but consecutive frame times varied more, especially when the shared shadow LOD anchor changed and all three cascades refreshed together in the canopy.

The reported pairs exclude a baseline launch that overlapped a build and all diagnostic launches. A separate experiment staggered the LOD anchors across cascades. It exceeded the normal image thresholds at moving poses 39, 41, 52 and 84, even though all settled screenshots passed. Phase 7G retains the original common anchor.

All three Phase 7G traversals recorded zero Go allocations, bytes and collections across 1,080 idle frames. Per-pose uploaded page counts, bytes, evictions and resident page counts matched the baseline throughout all three pairs, including 209 uploads and 37 evictions per traversal. Each pair matched visible and rejected counts at every checkpoint.

All 18 opening and settled image comparisons passed. A separate diagnostic pair used the Phase 7F renderer with the same capture hook and checked six opening and settled images plus 12 moving images. Across the 36 comparisons the maximum RGB RMS error was 0.300 on a 0–255 scale. At most 40 of 921,600 pixels per capture differed by more than eight in any channel. The maximum moving-image RMS error was 0.083. A separate traversal with Vulkan validation and `KAIJU_VERIFY_GEOMETRY=1` passed.

The separate fixed-selection dolly recorded zero allocations, bytes and collections for 360 idle and 120 moving frames. The ring shadow test passed ten comparisons against forced full redraws with Vulkan validation and CPU geometry verification enabled.

## Phase 7H caster changes and receiver coverage

The traversal now enables [receiver culling and local caster repair](virtualized_geometry.md#caster-changes-and-receiver-coverage). Set `KAIJU_SHADOW_RECEIVERS=0` to isolate the receiver optimization. That switch leaves the membership, detail and residency changes active. Other engine views opt in with `SetShadowReceiverCulling(true)`.

Use the Phase 7G commands and repeat the pairs in launch order. Inspect `Frames[pose].GPU.ShadowCache[cascade]` for the decision and input changes on the same GPU submission. The flags overlap. For example, a single redraw can include a changed detail eye, light depth translation and page membership.

### Three paired traversals

Each pair launched the saved Phase 7G build followed by a fresh process running Phase 7H. The control was built from the pending work subsequently committed as `57f5fa90f`. All six launches used the same Blender 5.3 export, camera, RTX 4080 SUPER, Go 1.27.0, 1280 × 720 resolution, 32 MiB geometry pool, 4 MiB upload budget, adaptive Hi-Z, compact shared placement streams, TAA and incremental shadows. Each process warmed up for 180 frames, measured 360 idle frames and traversed 144 poses. Validation, pipeline statistics and moving captures were off. The table gives medians of the three run statistics.

| Metric | Phase 7G | Phase 7H |
| --- | ---: | ---: |
| GPU median | 6.45 ms | 6.66 ms |
| GPU p95 | 26.76 ms | 17.01 ms |
| GPU p99 | 33.19 ms | 26.58 ms |
| GPU frames over 16.67 ms | 41 | 8 |
| Adjacent GPU delta p95 | 14.05 ms | 8.56 ms |
| First return frame GPU, pose 136 | 31.91 ms | 21.17 ms |
| Sum of GPU intervals | 1,533.94 ms | 1,229.10 ms |
| Total wall time | 1,565.90 ms | 1,271.21 ms |
| Wall median | 7.27 ms | 7.39 ms |
| Wall p95 | 27.67 ms | 19.81 ms |
| Adjacent wall delta p95 | 17.64 ms | 10.01 ms |
| Full cascade draws | 152 | 141 |
| Shadow pages updated | 159,213 | 147,824 |
| Shadow dispatches | 36,165 | 37,966 |
| Peak placement arena | 280 MiB | 280 MiB |

Total wall time fell 18.8%. Median GPU time rose 3.4%. The turn improved most, from 18.97 to 13.44 ms median GPU time, while foliage rose from 6.43 to 6.81 ms. Across launches the p95 range at the same pose rose from 1.20 to 1.29 ms on the GPU and from 3.08 to 4.95 ms on the wall clock. GPU p95, adjacent GPU delta p95 and the first return frame remain above the respective 16.67, 5 and 20 ms targets.

Each 7H run recorded 192 cached cascades with feedback, 99 partial draws and 141 full draws. Of 21 membership changes, two reused depth and five needed partial repairs. Coverage expanded on 161 occasions, with 57 partial repairs. The tighter footprint reduces work per full draw but increases dispatches when new edges need depth. All 42 detail-eye changes also changed depth translation. These are included in the 89 depth changes, each of which required a full draw. The return cut still drew all three cascades, spending about 15.2 ms on shadows alone.

Per-pose upload counts, uploaded bytes, evictions, resident page counts and pool sizes matched across all pairs. Each traversal uploaded 209 pages and evicted 37. All checkpoint visibility counts matched. The three candidate launches recorded zero Go allocations, bytes and collections over 1,080 idle frames.

### Correctness and allocation checks

Holding the depth origin across LOD anchor changes failed the moving-image limits at poses 52 and 62. RGB RMS errors were 3.33 and 1.89, with 7,138 and 8,703 pixels over the channel threshold. The retained implementation uses the original depth mapping and common detail eye. It can repair individual casters only where the depth mapping stays compatible.

The three pairs passed all 18 opening and settled image comparisons. A separate pair passed six opening and settled images and all 12 moving images. Across these 36 comparisons the maximum RGB RMS error was 0.318 on a 0–255 scale. At most 35 of 921,600 pixels differed by more than eight in any channel. The maximum moving-image RMS error was 0.079.

The fixed-selection dolly recorded zero allocations, bytes and collections over 360 idle and 120 moving frames. The moving-caster test repaired 25 pages across three cascades and matched a forced full redraw exactly. A separate traversal completed all 144 poses with Vulkan validation and CPU geometry verification enabled.

The strict check found an intermittent 48-byte allocation in the first receiver implementation. A profile started at the idle boundary traced it to the camera interface assertion in `receiverLensMatches`. Capturing the projection and viewport with the typed camera removes the assertion from the cascade loop. A separate 3,600-frame idle profile of the final build recorded zero allocations, bytes and collections.

To investigate idle allocations separately, set `KAIJU_JUNGLE_PROFILE=1` for `jungle-traversal`. This diagnostic launch samples 3,600 idle frames, writes `traversal-before.pprof` and `traversal-idle.pprof` and exits before traversal timing. It retains the zero-allocation check. Profile serialization forces collections outside the sample and can change the timing of intermittent allocations. Unset the variable for timing runs.

## Phase 7I depth page reuse

The [depth repair path](virtualized_geometry.md#retaining-pages-across-depth-changes) keeps the 7H light matrix, caster detail eye, D16 format and PCF comparison. It retains clear pages outside the union of possible old and new caster footprints. It also culls paged static casters beyond the receiver depth interval on compatible pipelines. Both changes use the existing receiver-culling option, enabled in the traversal.

### Validation procedure

Use the Phase 7G repeated-pair command with the Phase 7H traversal settings. The reference for this comparison was the merged 7H renderer at `2db11449f` with only the capture harness extended. Use the same Blender 5.3 export, texture cache, camera, 1280 × 720 target, 32 MiB geometry pool, 4 MiB upload budget, adaptive Hi-Z, TAA, incremental shadows and compact shared streams for both builds. Keep `KAIJU_JUNGLE_REQUIRE_ZERO=1` and turn off validation, pipeline statistics and moving readbacks during timing.

For a separate diagnostic pair, set `KAIJU_TRAVERSAL_CAPTURE=depth` on both builds. This adds 44 moving readbacks, covering every pose with a 7H depth translation, the initial flush and all original moving comparisons. Together with the six opening and settled images, the checker validates 50 images. The original `KAIJU_TRAVERSAL_CAPTURE=1` mode still checks 18. Both use the existing RGB thresholds. The checker rejects missing or substituted poses and mismatched capture schedules.

### Design tradeoffs

Reusing an old depth origin only on apparent cache hits passed the sampled images, but changed the projection and could miss a caster crossing the upstream clip plane. The retained path always rasterizes occupied pages with the current projection. A box around an entire virtual terrain mesh was too broad to prove that any page could survive. The additional CPU index resolves this at triangle-block granularity across all detail levels.

Tightening the receiver depth limit without room for motion increased full redraws to 200 per traversal. A sloped depth boundary also caused extra refreshes. The final implementation retains a guarded interval during motion and uses a tighter limit after nonoverlapping camera cuts.

### Phase 7I results

Three interleaved pairs on a Ryzen 9 7900X and RTX 4080 SUPER used Go 1.27.0 with the debug, editor, filedrop and rawsrc tags. Each run covered the same 144 poses. The table gives the median across launches for each statistic except the two worst frames, which are maxima across all three launches.

| Metric | Merged 7H | 7I |
| --- | ---: | ---: |
| GPU median | 6.68 ms | 6.52 ms |
| GPU p95 | 16.82 ms | 16.43 ms |
| GPU p99 | 25.18 ms | 24.73 ms |
| GPU worst | 25.83 ms | 27.80 ms |
| Adjacent GPU delta p95 | 8.61 ms | 8.14 ms |
| First return GPU time, pose 136 | 21.04 ms | 19.85 ms |
| Total wall time | 1,231.00 ms | 1,178.79 ms |
| Wall median | 6.84 ms | 6.50 ms |
| Wall p95 | 18.16 ms | 17.23 ms |
| Wall p99 | 26.12 ms | 26.66 ms |
| Wall worst | 27.47 ms | 29.61 ms |
| Adjacent wall delta p95 | 11.18 ms | 10.79 ms |
| Total CPU recording time | 631.29 ms | 649.52 ms |
| Full cascade draws | 141 | 137 |
| Shadow pages updated | 147,824 | 144,744 |
| Shadow dispatches | 37,966 | 35,863 |
| Peak placement arena | 280 MiB | 280 MiB |

GPU p95 fell 2.3% and total wall time fell 4.2% by median. CPU recording time rose 2.9%. Only the first two pairs improved GPU p95 (16.37 and 16.43 ms) and met the 20 ms first-return goal (19.85 and 19.69 ms). The third pair regressed from 16.75 to 17.17 ms at GPU p95 and from 21.04 to 21.22 ms on return. All three missed the 5 ms adjacent GPU delta target. The return still redraws all three cascades.

Of 89 depth translations, 10 allowed reuse. Four needed partial repairs in the middle cascade at canopy poses 37, 42, 52 and 67. At aerial poses 111 and 126 all three cascades retained depth. The remaining 79 translations required full draws. Ten receiver depth extensions also invalidated the cache, sometimes alongside other changes. The net saving was four full redraws. Each traversal recorded 196 cached, 99 partial and 137 full cascades.

Per-pose uploads, bytes, evictions, resident page counts, pool sizes and checkpoint visibility matched across all pairs. Each traversal uploaded 209 pages and evicted 37. All 1,080 candidate idle frames recorded zero Go allocations, bytes and collections.

All 18 timing-run images passed. Separate standard and expanded comparisons passed 18 and 50 images respectively, including all recorded depth changes. Across the 86 comparisons, the highest RGB RMS error was 0.3113 on a 0–255 scale. At most 39 of 921,600 pixels differed by more than eight in any channel. The expanded moving set peaked at 0.197 RMS.

The fixed-selection dolly recorded zero allocations, bytes and collections across 360 idle and 120 moving frames. The moving caster repaired 25 pages across three cascades and matched a forced full redraw byte for byte. Vulkan validation and CPU geometry verification completed the 144-pose traversal without a reported warning or error.

A separate 3,600-frame idle profile recorded zero Go allocations, bytes and collections. The sampled Go heap before the interval attributed approximately 7.53 MiB of retained memory to `buildVirtualShadowBounds`. That CPU index is built at mesh preparation time for in-memory hierarchies even if a view leaves receiver culling off. Its storage is separate from the GPU placement arena.

### Remaining frame spikes

In the three candidate runs, 22 of 432 frames exceeded 16.67 ms on the GPU. They spent 370.21 of 467.87 ms on shadows. Nineteen redrew all three cascades. The initial six poses accounted for 18 slow frames, with the others at pose 30 and the return cut. The six largest adjacent GPU time differences occurred entering and leaving pose 136. The next sixteen occurred in the canopy. Further reductions in the cost of simultaneous redraws matter most at these transitions.

## Phase 7J shared cascade classification

The [shared cascade classifier](virtualized_geometry.md#shared-cascade-classification) reads a resident placement once and produces three receiver-specific compact ID lists. The first experiment shared classification alone. Its single launch reduced shadow dispatches to 25,105 but GPU p95 rose from 16.32 to 17.47 ms. The retained version adds oblique receiver planes and separates the cached counts for wide and tight selections. The initial version of that cache failed to restore the opening image. The corrected version passed the return check in every measured launch.

### Reproduction

Use the Phase 7F setup, incremental shadows, receiver culling, default traversal and placement budgets, and the Phase 7G repeated-pair checker. The timing control was built from the uncommitted 7I checkout before the 7J changes. With the current build, `KAIJU_SHADOW_CLASSIFY=0` selects the previous single-output shader and disables the additional hull. Set it to `1` for the candidate. Use a fresh process and save the report and images together after each launch. Leave `KAIJU_TRAVERSAL_CAPTURE` unset and set `KAIJU_JUNGLE_REQUIRE_ZERO=1` for timing.

For a separate image pair, enable Vulkan validation, set `KAIJU_TRAVERSAL_CAPTURE=all` and disable the idle interval with `KAIJU_JUNGLE_REQUIRE_ZERO=0`. Run both classifier settings and compare with `junglecheck` without the strict idle flag. This checks the opening, five settled views and all 144 moving poses. Readback perturbs the timing.

### Results

Three consecutive control and candidate pairs used the Ryzen 9 7900X, RTX 4080 SUPER, Go 1.27.0, 1280 × 720, TAA, adaptive Hi-Z, 32 MiB geometry pool and 4 MiB detail upload budget. Validation and pipeline statistics were off for timing. Each launch covered 180 warmup, 360 idle and 144 moving frames. Times are medians of per-launch statistics except for the absolute worst GPU frame.

| Metric | 7I | 7J |
| --- | ---: | ---: |
| GPU median | 6.72 ms | 6.78 ms |
| GPU p95 | 16.78 ms | 15.07 ms |
| GPU p99 | 25.31 ms | 25.18 ms |
| GPU worst | 26.34 ms | 26.13 ms |
| Adjacent GPU delta p95 | 8.33 ms | 8.43 ms |
| First return GPU time, pose 136 | 20.58 ms | 17.51 ms |
| Total wall time | 1,212.69 ms | 1,193.59 ms |
| Wall p95 | 17.58 ms | 15.83 ms |
| Wall p99 | 26.91 ms | 27.15 ms |
| Total CPU recording time | 667.84 ms | 671.04 ms |
| Shadow dispatches per traversal | 35,863 | 24,515 |
| Full cascade draws | 137 | 145 |
| Shadow pages updated | 144,744 | 152,573 |
| Peak placement arena | 280 MiB | 280 MiB |
| GPU frames above 16.67 ms across 432 poses | 23 | 18 |

GPU p95 improved in each pair, by 10.2% across launch medians. The return improved 14.9%, meeting the 20 ms goal in all three runs. The narrower validity region caused eight more full draws per traversal. Median GPU time and CPU recording time rose slightly. Adjacent GPU delta p95 still exceeds the 5 ms target. Geometry streaming counters and placement upload bytes matched at every pose. Each of the six launches recorded zero Go allocations, bytes and collections in the idle window.

The 18 timing comparisons and the 150 separate validation comparisons passed. Validation reported no warning or error. Maximum RGB RMSE was 0.261/255 rounded up, with at most 41 of 921,600 pixels exceeding eight levels in any channel. All checkpoint visibility counts matched.

Every candidate launch exceeded 16.67 ms at poses 1–5 and 136. All 18 frames drew three full cascades. The summed shadow intervals were 302.87 ms against 384.30 ms of frame time. Pass timestamps can overlap. The first cascade now includes the shared dispatches. At pose 3 the far cascade alone still took 10.52–10.86 ms. The next investigation should separate far-cascade vertex work, masked fragment work and depth bandwidth before changing the foliage representation.

## Phase 7K far cascade costs and compact shadow vertices

### Isolating the stalls

With `KAIJU_GPU_STATS=1`, each traversal pose now reports `GPU.Statistics.Cascades[0..2]`. Read the solid and masked counts separately. The traversal rejects missing statistics, dropped ranges and totals that fail to reconcile with the three directional passes. Pose 3 of the 7J control ran 17.66 million solid and 76.03 million masked vertices in the far cascade. The masked draws produced 26.02 million fragment invocations.

A separate diagnostic executable changed only the far pass. The other cascades kept the original pipelines. These one-launch experiments used the regular traversal with counters and validation off. They deliberately change shadow output and are excluded from quality and speedup comparisons. The diagnostic variants are absent from the shipping renderer.

| Far pass experiment | Pose 3 | Mean of poses 1–5 |
| --- | ---: | ---: |
| Normal | 11.51 ms | 9.55 ms |
| Clear and pass setup, no draws | 0.18 ms | 0.24 ms |
| Skip masked draws | 1.34 ms | 1.24 ms |
| Scissor to one texel | 11.14 ms | 8.58 ms |
| Rasterizer discard | 10.74 ms | 8.77 ms |
| Omit fragment stage, keep depth | 11.91 ms | 9.20 ms |
| Disable depth writes | 12.64 ms | 9.78 ms |

For the draw controls, skip submissions or set the scissor in the secondary command buffer for cascade index 2. For pipeline controls, create separate ordinary and paged pipeline variants, changing just rasterizer discard, fragment stage presence or depth writes. Bind those variants only when drawing cascade 2. The stock depth pipelines are shared between passes. Changing the pipeline based on the render pass used at creation can affect all cascades.

The masked geometry was expensive even when no fragments reached the attachment. Draw setup, vertex fetch, shader invocations and primitive processing still contribute. The depth-write experiment also changes early rejection, so it cannot establish an isolated bandwidth cost. The experiments overlap and their timings should not be subtracted to construct a breakdown.

### Geometry change

The [compact shadow stream](virtualized_geometry.md#compact-shadow-vertices) keeps the same topology, texture inputs and detail selection. The 24-byte stream alone took 8.20 ms at pose 3 in one exploratory run. Sharing identical inputs reduced total shadow vertex invocations from 3.482 billion to 2.647 billion. Grouping connected triangles and laying out vertices in first-use order brought that to 2.645 billion. Most of the invocation reduction comes from sharing. The repeated timing comparison below measures the combined change.

| Vertex shader invocations over 144 poses | 7J | 7K |
| --- | ---: | ---: |
| Near | 1,229,126,088 | 798,266,885 |
| Middle | 1,008,466,856 | 772,449,507 |
| Far | 1,244,888,248 | 1,074,479,323 |
| All | 3,482,481,192 | 2,645,195,715 |

Separate diagnostic runs reported zero dropped queries. Clipping output counts matched for both material classes at every pose and cascade. The compact mesh data consumed 100,897,968 additional bytes (96.2 MiB). The placement arena stayed at 280 MiB. The vertex and index preparation work happens during mesh upload, outside the measured traversal.

### Verification

Use the 7J instructions with shared classification on for both builds. Set `KAIJU_SHADOW_STREAM=0` for the interleaved control and `1` for the compact stream. Confirm nonzero `Placements.ShadowStreamDraws` on a full shadow redraw. Keep counters, Vulkan validation and moving readbacks off for timing. Use separate launches for hardware counters and for `KAIJU_TRAVERSAL_CAPTURE=all` with validation enabled.

All 150 image comparisons passed, including 144 moving poses. Maximum RGB RMSE was 0.2944/255 rounded up. At most 53 pixels out of 921,600 differed by more than eight levels in any channel. A separate comparison of two 7J-path captures reached 0.301/255 and 56 pixels. Neither image run reported a Vulkan validation warning or error.

### Timing results

The timing comparison used the previous 7J executable and the new renderer on a Ryzen 9 7900X and RTX 4080 SUPER at 1280 × 720, with Go 1.27.0, CGO disabled and the same debug, editor, filedrop and rawsrc tags. The three pairs alternated launch order. Each process warmed up for 180 frames, measured 360 idle frames and traversed 144 moving poses. The table uses medians of per-launch statistics except for the worst frame and total frames above budget.

| Metric | 7J | 7K |
| --- | ---: | ---: |
| GPU median | 7.17 ms | 6.58 ms |
| GPU p95 | 15.81 ms | 12.26 ms |
| GPU p99 | 27.41 ms | 19.28 ms |
| Worst GPU frame | 28.68 ms | 20.09 ms |
| Adjacent GPU delta p95 | 8.23 ms | 5.52 ms |
| Far cascade at pose 3 | 12.13 ms | 7.93 ms |
| Far cascade sum per traversal | 239.10 ms | 178.41 ms |
| Return GPU time at pose 136 | 18.70 ms | 15.53 ms |
| Total CPU recording time | 696.71 ms | 672.39 ms |
| Total wall time | 1,275.95 ms | 1,106.57 ms |
| Wall p95 | 17.55 ms | 14.69 ms |
| Wall p99 | 28.98 ms | 21.47 ms |
| Worst wall frame | 30.46 ms | 29.91 ms |
| GPU frames over 16.67 ms out of 432 | 18 | 7 |

GPU p95 improved in all three pairs. The measured far interval at pose 3 ranged from 11.77–12.23 ms in the control and 7.01–8.60 ms in the candidate. The separate diagnostics above were single launches and the absolute timings varied between sessions. Use the paired controls for comparisons.

All six launches had zero idle Go allocations, allocated bytes and garbage collections. All 18 timing-image comparisons passed. Every pose matched its control on geometry streaming, placement traffic, full redraws, shadow pages and dispatch counts. Each candidate traversal submitted 106,435 compact shadow draws, including indirect draws that can produce zero instances.

The 5 ms adjacent GPU delta target remains open. All seven over-budget frames redrew three cascades at poses 2–4. At pose 3, the far pass still ran 69.18 million masked vertex invocations. Next, measure the contribution of each foliage detail band before changing shadow detail selection. Keep the current exact-geometry path as the quality reference.

## Phase 7L grass shadow detail

### Choosing the geometry

An offline CPU replay of full cascade classification at poses 2–4 estimated the footprint of each masked detail band. It reconstructed the anchored eye, resident placement blocks, cropped light frusta and receiver planes. For each selected triangle it projected the triangle area vector onto the light grid before opacity, depth testing and clipping. Vertex estimates count compact stream vertices multiplied by placements. At pose 3 the estimated far count was 68.38 million against 69.18 million hardware vertex invocations. These estimates are less reliable for partial updates and unjoined dispatches.

At pose 3 the 128-pixel grass band contributed 22.29 million estimated vertices in each of the middle and far cascades. Its average projected triangle occupied 0.376 and 0.050 square shadow texels respectively. Applying coarser geometry to all large masked foliage failed 95 of 150 image checks. Trees can project onto distant receivers even when close to the camera.

The traversal now opts single-section masked Grass_A and Grass_B prototypes into [per-cascade shadow sections](virtualized_geometry.md#per-cascade-shadow-sections). The GPU still chooses the original placement band. The following table shows the lower pixel threshold of the mesh used by each pass.

| Camera band | Near | Middle | Far |
| ---: | ---: | ---: | ---: |
| 0 | 0 | 0 | 0 |
| 12 | 12 | 12 | 0 |
| 40 | 40 | 12 | 12 |
| 128 | 128 | 40 | 40 |
| 420 | 420 | 128 | 128 |
| 1,000 | 1,000 | 420 | 420 |

This is an authored approximation validated on this route. It provides no per-instance shadow error guarantee. Camera draws, near shadows and other vegetation retain their existing meshes. Both the exact and coarser meshes were already resident.

### Reproduction and results

Use the Phase 7K configuration with compact streams and shared classification enabled. Set `KAIJU_JUNGLE_SHADOW_LOD=0` for the exact control or `1` for the default candidate. Check `GrassShadowLOD` in new reports. Use the Phase 7G repeated-pair checker with `-require-zero`. Use separate processes for pipeline counters and for validation with all moving images.

The first control used commit `d032d908f`. The remaining controls disabled the override. Three pairs alternated launch order on the RTX 4080 SUPER at 1280 × 720. Each process covered 180 warmup, 360 idle and 144 traversal frames. Values are medians of launch statistics except for the absolute worst and total count above budget.

| Metric | 7K rerun | 7L |
| --- | ---: | ---: |
| GPU median | 6.35 ms | 6.16 ms |
| GPU p95 | 11.22 ms | 10.67 ms |
| GPU p99 | 17.45 ms | 13.06 ms |
| Worst GPU frame | 18.54 ms | 13.73 ms |
| Adjacent GPU delta p95 | 5.14 ms | 4.64 ms |
| GPU frames above 16.67 ms out of 432 | 7 | 0 |
| Middle cascade at pose 3 | 4.78 ms | 2.69 ms |
| Far cascade at pose 3 | 6.97 ms | 4.28 ms |
| Far cascade sum | 163.87 ms | 140.49 ms |
| Wall total | 1,074.53 ms | 1,008.12 ms |
| Wall p99 | 18.21 ms | 17.47 ms |
| Worst wall frame | 29.88 ms | 28.24 ms |

GPU p99 fell 25.1% against the paired controls. All three candidates met the three GPU targets, with adjacent delta p95 ranging from 4.62 to 4.96 ms. Wall time exceeded 16.67 ms on the cold flush at pose 0 in all runs and on two candidate restages at pose 45. Pose 45 had no full cascade redraw. Profile recording, restaging and fence waits separately there.

All six runs measured zero idle Go allocations, allocated bytes and collections. All 18 timing images passed. Per-pose streaming and placement counters, shadow dispatches, shadow page counts and full redraws matched. The compact stream footprint stayed at 96.2 MiB.

The separate counter run recorded 1,467,998,101 masked shadow vertex invocations against 1,892,692,139 in the 7K capture. At pose 3 the middle count fell from 51,771,065 to 19,472,891 and the far count from 69,180,983 to 29,881,596. Neither capture dropped queries. Solid clipping counts and near masked clipping counts matched at every pose.

The final validation build passed all 150 comparisons against the archived 7K compact-stream capture, including all 144 moving poses. Maximum RGB RMSE was 0.497/255 rounded up. At most 321 of 921,600 pixels per image differed by more than eight levels in any channel. The established limits are 1/255 RMSE and 0.1% of pixels. Validation reported no Vulkan warnings or errors.

## Phase 7M CPU frame spikes

The slowest 7L wall frames had two causes. Pose 0 drained the GPU and freed a 204 MiB pool. Pose 45 combined a placement change, three partial shadow repairs and a wait for a previous submission. The traversal now uses the engine's high-resolution clock for the entire moving interval and the restage within it. Each pose reports setup, acquire, command recording, submission, presentation and both fence waits. `BetweenMS` also includes host work since the previous handoff, so adding it to `WallMS` would double count time.

* A cold reset immediately drops detail residency. Submitted slots pin old storage and feedback until their fences signal. The active pool retains 32 MiB. Detached storage starts at 172 MiB and reaches zero at pose 12 on this route. Releasing all 43 excess buffers at once moved the stall to pose 2 in a development run. The render thread now releases up to four per frame. Retained storage accepts fresh uploads after the last reader finishes, and pool growth waits for the detached tail to clear.
* Placement selection runs on the existing host workers. Each prototype scans compact block bounds in the original order, builds its own preallocated page spans and prepares shadow membership differences. Only a render-thread observation commits the revision. Sections sharing a band and identical shadow padding reuse a completed damage query within one cascade and still consume the same conservative traversal budget.
* `GPUDevice.SetFramePacingBudget` is optional. With `KAIJU_JUNGLE_PACING=10ms`, a short frame can spend the remaining part of that interval after present waiting for the next slot's fence. A signaled fence returns immediately. The normal fence check still runs before reuse. A zero budget disables this behavior and is the engine default. Both waits are in wall time. The median per-run sum of start-of-frame waits fell from 100.04 to 0.43 ms, with another 112.94 ms spent after present in the candidate. The change redistributes backpressure.

### Traversal measurements

Use the Phase 7L settings with `KAIJU_JUNGLE_REQUIRE_ZERO=1`, `KAIJU_JUNGLE_SHADOW_LOD=1`, `KAIJU_HIZ_CURRENT=adaptive` and incremental shadows. Set `KAIJU_JUNGLE_PACING=10ms` for the candidate. Three launches of each build ran on an RTX 4080 SUPER at 1280 × 720 with Go 1.27.0, 24 logical processors, TAA and the render thread. The controls use 43bf9fb94 with the same host clock and CPU interval reporting. Controls ran during development before the three final candidate launches. GPU timing varied across launches. Use these results for the CPU changes on this machine.

| Metric | 7L control | 7M with pacing |
|---|---:|---:|
| Wall median | 7.03 ms | 6.64 ms |
| Wall p95 | 13.57 ms | 12.19 ms |
| Wall p99 | 18.58 ms | 13.06 ms |
| Worst wall frame across all launches | 30.85 ms | 16.21 ms |
| Wall frames above 16.67 ms out of 432 | 6 | 0 |
| Adjacent wall delta p95 | 8.58 ms | 5.67 ms |
| Wall total for 144 poses | 1,122.88 ms | 1,003.58 ms |
| CPU recording p99 | 12.19 ms | 10.34 ms |
| Pose 0 wall | 27.18 ms | 8.12 ms |
| Pose 45 wall | 18.58 ms | 12.49 ms |
| Median of seven restages | 1.75 ms | 0.43 ms |
| GPU p99 | 13.30 ms | 13.39 ms |
| Adjacent GPU delta p95 | 5.50 ms | 4.70 ms |
| GPU frames above 16.67 ms out of 432 | 0 | 0 |

Except for counts and the overall worst frame, entries are medians of per-launch values. Every moving frame counts, including the cold reset and cuts. The slowest candidate frame included 5.67 ms in presentation at pose 20. Individual restages reached 0.96 ms. Wall p99 fell 29.7%. GPU p99 was essentially unchanged.

All six launches recorded zero Go allocations, bytes and collections over 360 idle frames each. This check covers stationary rendering. The active route includes streaming, so the idle result does not establish allocation-free traversal. All 18 timing comparisons passed. Every pose matched in uploaded, evicted, flushed and resident pages, placement counters, shadow dispatches, shadow page counts and full redraws. Pool capacity differs for the first ten poses because 7M retains reusable blocks.

One additional launch of the final build with `KAIJU_JUNGLE_PACING=0` measured 11.27 ms at the cold reset and 15.48 ms wall p99. Pose 45 exceeded budget at 17.56 ms, including a 3.79 ms fence wait. Its six comparisons and strict idle check passed. One launch alone cannot isolate a throughput gain from pacing.

With `KAIJU_TRAVERSAL_CAPTURE=all`, Vulkan validation enabled and the 10 ms pacing budget, all 150 images passed against the 7L capture. Maximum RGB RMSE was 0.311/255 rounded up. At most 61 of 921,600 pixels differed by more than eight levels in any channel. Validation reported no warnings or errors. Keep these synchronous readbacks out of the timing trials.

## Phase 7N command generation and parallel shadow recording

This iteration reduces the CPU work around GPU-generated indirect commands. The GPU selects placements and emits counts. The render thread still binds individual material sections and records draw calls. A conversion to a single GPU-generated draw list would also need shared mesh storage and a way to index materials across those draws.

* The virtual geometry packer reuses page addresses and per-block command capacities across views until the heap or residency changes. Every job retains private output offsets, counts and feedback. In-memory detail uploads reuse a bounded vertex remap table. Archive reads and unbounded root assembly keep their existing paths.
* Paged visibility batches header uploads and indirect count copies by buffer pair, with a barrier on each side of compute. A single cropped cascade now uses the same three receiver planes as a fused dispatch. Material sections with identical clipping inputs can reuse the prototype intersection test. Changed leaves reuse the ordered hierarchy's radius bounds and test individual placements at uncertain thresholds.
* One persistent worker records the secondary commands for large paged shadow passes while the render thread prepares later cascades. Each job has separate scratch space and its own command pool. The render thread preserves submission order and joins the worker before shared classification. Offscreen views, multiple patches, pipeline statistics and small passes use synchronous recording. Set `KAIJU_SHADOW_PARALLEL=0` before launch to isolate the serial path.

### Unpaced traversal

Use the 7M traversal settings with `KAIJU_JUNGLE_PACING=0` on **both** builds. The control is 0549f43da. With the `rawsrc` build tag each executable must run with its own matching shader files under the working directory's `src` tree. The same Blender export and converted texture cache serve both builds. Run in pairs, alternating which build goes first. Keep compilation, validation and full image readback outside the timed launches.

Three launches per build on the RTX 4080 SUPER at 1280 × 720 used Go 1.27.0, 24 logical processors, TAA, the render thread, a 32 MiB detail pool and a 4 MiB upload budget. Each launch covered all 144 poses, including the cold flush and cuts. Numbers are medians of per-launch metrics except for the overall worst frame and counts.

| Metric | 7M unpaced | 7N unpaced |
|---|---:|---:|
| CPU recording p99 | 10.78 ms | 6.58 ms |
| GPU p99 | 14.42 ms | 14.70 ms |
| Wall median | 6.72 ms | 6.67 ms |
| Wall p95 | 12.92 ms | 12.96 ms |
| Wall p99 | 15.58 ms | 15.57 ms |
| Worst wall frame | 18.60 ms | 16.98 ms |
| Wall frames above 16.67 ms out of 432 | 3 | 1 |
| Adjacent wall delta p95 | 8.47 ms | 7.43 ms |
| Wall total for 144 poses | 1,073.12 ms | 1,065.68 ms |
| Fence wait total for 144 poses | 145.17 ms | 370.88 ms |

Recording p99 fell 38.9%. Individual 7N launches recorded 6.58, 6.09 and 6.81 ms at p99. More CPU time went into waiting for a reusable slot. Wall p99 barely changed and GPU p99 increased by 0.29 ms. The one missed frame at pose 45 included 8.59 ms waiting on the fence and 6.58 ms recording. The slowest GPU poses included 3 and 4 in every launch. Both redraw all 3,072 shadow pages. The three shadow intervals together cost 9.33–10.43 ms on those poses. The targets of recording below 6 ms p99, GPU below 12 ms p99 and zero unpaced misses remain open.

All 18 timed image checks passed. Streaming, placement counters, shadow dispatches, page counts and full cascade redraws matched per pose across the three pairs. Both builds recorded zero Go allocations, allocated bytes and collections over 1,080 idle frames each. This measures warmed stationary rendering. Streaming can still grow buffers and build new command plans.

Three additional launches of the same 7N executable with `KAIJU_SHADOW_PARALLEL=0` measured 7.24 ms recording p99, with individual results from 6.92 to 7.47 ms. The default worker reduced the median by about 0.65 ms in this comparison. These serial runs followed the main trials, so clock and load variation can affect that estimate. Most of the CPU improvement was already present on the serial path.

Separate unpaced launches with Vulkan validation and `KAIJU_TRAVERSAL_CAPTURE=all` passed all 150 comparisons, including all 144 moving poses. Maximum RGB RMSE was below 0.294/255. At most 57 of 921,600 pixels per image differed by more than eight levels in any channel. Neither validation log contained warnings or errors.

### Phase 7N shadow rasterization and GPU command sharing

The next iteration uses 25e49d399 as the control. Both builds use the same Blender 5.3 export, geometry tiers, shadow resolution, opacity test and unpaced settings above.

* During rapid turns, a full shadow redraw can discard the extra page normally reserved for future reuse. Axis-aligned cuts inside outer pages compete with oblique planes for the three available receiver planes. All cuts retain jitter, filtering, precision and mesh overhang allowances. Subsequent frames validate the retained volume before reuse.
* The shadow mesh builder considers small sections for exact vertex sharing and packs eligible indices into 16 bits. The shadow stream shrank from 100,897,968 to 93,713,984 bytes. Camera vertices and indices are unchanged.
* Sections with an identical visibility selection and index count can read the same GPU-generated draw command while binding independent mesh buffers. A cached draw reads the completed visibility count. A section returning to private commands must refresh its own count, even if another frame slot has since restored the same selection. The renderer also avoids repeated camera queries and equivalent descriptor binds within a pass.
* On supported devices the [fused shader](virtualized_geometry.md#shared-cascade-classification) uses subgroup ballots and prefix counts to compact visible placements. The diagnostic switch `KAIJU_SHADOW_BALLOT=0` keeps shared-memory compaction. Separate pipeline counter launches of the two shader paths agreed on solid and masked clipping counts in all 432 pose/cascade combinations. In three exploratory launches per variant, GPU p99 was 12.68 ms with shared memory and 12.58 ms with ballots. Variation across launches exceeded this difference. These runs preceded the final cross-slot and command sharing changes.

The final comparison used three alternating pairs on the same RTX 4080 SUPER and 1280 × 720 traversal. The candidate ran first in pairs one and three. Both sides used `KAIJU_JUNGLE_PACING=0` and `KAIJU_JUNGLE_REQUIRE_ZERO=1`. The figures are medians of per-launch values except for the overall worst frame and counts. Shadow time sums the three GPU shadow intervals across all 144 poses.

| Metric | 25e49d399 | New submission and culling |
|---|---:|---:|
| CPU recording p99 | 7.14 ms | 6.53 ms |
| GPU p99 | 14.92 ms | 14.00 ms |
| GPU shadow time per traversal | 405.42 ms | 385.87 ms |
| Wall median | 6.94 ms | 6.90 ms |
| Wall p95 | 12.96 ms | 12.49 ms |
| Wall p99 | 16.53 ms | 15.67 ms |
| Overall worst wall frame | 26.16 ms | 16.64 ms |
| Wall frames above 16.67 ms out of 432 | 3 | 0 |
| Wall total per traversal | 1,101.04 ms | 1,076.50 ms |

Shadow time fell in all three pairs, by 23.06, 19.55 and 19.06 ms. The median wall total fell 2.2%. The slowest control frame included 16.82 ms in presentation. The worst candidate frame at pose 45 included 8.96 ms of fence wait and 6.04 ms recording. The margin under 60 Hz was only 0.024 ms. Launch variation matters here. The candidate's recording p99 ranged from 6.14 to 6.92 ms and GPU p99 from 13.51 to 14.68 ms. Both remain above their 6 and 12 ms targets.

Each candidate traversal reused 28,122 fresh commands and ran 6,315 fused ballot dispatches. The 106,381 compact shadow draws still bind individual meshes. All 18 timed image checks passed. The six timed launches matched on virtual geometry streaming and measured zero allocations, allocated bytes and collections across 360 idle frames per launch.

Separate hardware counter runs showed 2,155,215,149 shadow vertex invocations in the control and 1,999,033,694 in the candidate, a 7.2% reduction. At pose 3, masked invocations fell from 13.51 to 7.00 million in the near cascade but only from 29.88 to 29.74 million in the far cascade. Tighter receiver cuts increased full redraws from 145 to 150 and updated pages from 152,573 to 157,377. The extra redraws occurred at poses 16, 19 and 20. Shadow dispatches fell from 24,515 to 23,779.

The final validation launch passed all 150 comparisons against the previous unpaced 7N capture, including every moving pose. Maximum RGB RMSE was below 0.279/255. At most 59 pixels per image exceeded eight levels of difference in any channel. The Vulkan validation log contained no warnings or errors.

## Phase 7O multi-draw shadow submission and receiver cuts

The control is `cf61e5b73`. Use the unpaced 7N traversal settings and the same Blender export and converted textures for each launch. Both 7O paths tighten the primary frustum's four sides on rapid turns while reserving three more planes for oblique cuts. Each retained plane participates in shadow cache validation. The benchmark uses the same opacity sampling, proxy geometry, light resolution and camera track.

Both experiments are opt-in. Set `KAIJU_SHADOW_RECEIVER_SIDES=1` for the receiver cuts. Also set `KAIJU_SHADOW_MDI=1` to reproduce the [multi-draw configuration](virtualized_geometry.md#multi-draw-shadow-submission). Leave both unset for the original 7N selection and submission policy. The first two timing trials preceded the final switches and the change limiting the extra transfer barrier to batches that use it. The multi-draw-only trial used the final build.

Each timing comparison alternates the launch order across three pairs, starting with the candidate. The tables give medians of per-launch statistics on the RTX 4080 SUPER at 1280 × 720. Worst frame and miss counts cover all 432 timed frames per build. Validation, counters and moving readbacks run separately.

### Shared mesh experiment

The CPU records mesh offsets and first-instance addresses. The GPU fills the live counts after visibility classification. Each traversal grouped 57,648 of 106,375 compact shadow draws into 12,020 multi-draw calls. This saved 45,628 submissions (42.9%). The live shadow payload grew from 89.4 to 93.1 MiB, with 96 MiB reserved in shared blocks. The command templates use the placement arena.

| Metric | 7N control | 7O with multi-draw |
|---|---:|---:|
| CPU recording p99 | 5.94 ms | 6.29 ms |
| GPU p99 | 12.49 ms | 13.09 ms |
| Shadow time per traversal | 351.44 ms | 359.71 ms |
| Far cascade per traversal | 137.40 ms | 144.40 ms |
| Wall median | 5.99 ms | 5.82 ms |
| Wall p99 | 13.15 ms | 15.17 ms |
| Worst wall frame | 14.82 ms | 22.52 ms |
| Frames over 16.67 ms | 0 | 3 |

The three missed frames occurred at poses 14, 96 and 98. Presentation took 11.44, 14.47 and 11.26 ms respectively. GPU work on those frames took 5.72, 4.76 and 5.27 ms. The measurements include those stalls and do not establish their cause. Shadow time increased in all three pairs, so multi-draw remains opt-in.

Against the archived 7N hardware counters, the combined changes reduced shadow vertex invocations from 1,999,033,694 to 1,976,528,049. At pose 3 the near, middle and far masked counts went from 7.00, 18.12 and 29.74 million to 6.75, 17.51 and 29.42 million. Page counts and full redraws stayed at 157,377 and 150. Pose 19 required six additional dispatches. Geometry streaming, staged placements and placement upload bytes matched the control at every pose.

All 18 timed comparisons passed. The validation run passed 150 comparisons against the archived 7N capture with maximum RGB RMSE below 0.287/255 and at most 58 pixels above eight levels of difference. The validation log was clean. The three candidate launches recorded zero Go allocations, bytes and collections over 1,080 warmed idle frames.

### Receiver cuts alone

A second three-pair test kept compact mesh storage and individual submissions. One 1280 × 1000 control launch changed the camera projection. It was discarded and the pair repeated at 1280 × 720.

| Metric | 7N control | 7O with receiver cuts |
|---|---:|---:|
| CPU recording p99 | 6.17 ms | 6.56 ms |
| GPU p99 | 13.66 ms | 13.81 ms |
| Shadow time per traversal | 357.27 ms | 376.10 ms |
| Far cascade per traversal | 140.66 ms | 149.10 ms |
| Wall median | 6.01 ms | 6.87 ms |
| Wall p99 | 14.29 ms | 16.01 ms |
| Worst wall frame | 23.15 ms | 30.51 ms |
| Frames over 16.67 ms | 1 | 5 |

The candidate missed at poses 45, 90, 3, 5 and 6 across three launches. Its third launch had a CPU recording p99 of 9.76 ms. The control GPU p99 also varied between 12.45 and 14.47 ms. Compare each candidate with its paired controls. Neither trial demonstrates a reliable improvement in frame time.

All 18 timed comparisons and 150 validation comparisons passed. The largest validation RGB RMSE was below 0.210/255, with at most 48 pixels above eight levels of difference. Vulkan validation was clean. The three candidate launches recorded zero Go allocations, bytes and collections across 1,080 warmed idle frames. Streaming, staged placements, upload bytes, updated pages and full redraws matched at every pose. The same six extra shadow dispatches occurred at pose 19.

### Multi-draw alone

With only `KAIJU_SHADOW_MDI=1`, the final binary retained 7N's receiver cuts. The same 106,381 compact draws now took 60,749 Vulkan calls. Of those draws, 57,654 were grouped into 12,022 batches, saving 45,632 calls (42.9%). Streaming, staged placements, placement upload bytes, full redraws, pages and dispatch counts matched at every pose. All 18 image checks passed. The three candidate launches had zero Go allocations, bytes and collections over 1,080 warmed idle frames.

| Metric | 7N control | 7O with multi-draw alone |
|---|---:|---:|
| CPU recording p99 | 6.97 ms | 6.96 ms |
| GPU p99 | 12.62 ms | 13.17 ms |
| Shadow time per traversal | 346.75 ms | 356.43 ms |
| Far cascade per traversal | 135.99 ms | 144.03 ms |
| Wall median | 5.88 ms | 6.13 ms |
| Wall p99 | 14.16 ms | 14.15 ms |
| Worst wall frame | 27.41 ms | 28.89 ms |
| Frames over 16.67 ms | 30 | 37 |

Both builds slowed sharply in the third pair. CPU recording p99 reached 16.28 ms in the control and 22.35 ms in the candidate. Misses by launch were 0, 1, 29 and 0, 0, 37 respectively. The cause remains unresolved. All three pairs are included. Median launch p99 can hide a slow launch.

Shadow time increased by 9.68, 8.87 and 9.53 ms per traversal. The far cascade accounted for 8.04, 6.57 and 5.89 ms of those differences. At the 47 poses using multi-draw, the median change in CPU recording time was -0.120 ms and in shadow time was +0.028 ms. For this diagnostic, take each build's median across the three launches at each pose, subtract the control, then take the median across poses. CPU recording also fell by 0.124 ms at the 33 poses without page updates. These data do not isolate a CPU gain from batching.

### Final build checks

A repeat with both switches enabled on the final binary passed all 150 image comparisons with Vulkan validation clean. The maximum RGB RMSE was below 0.252/255 and at most 52 pixels differed by more than eight levels. The same 57,648 commands went into 12,020 batches.

Separate GPU counter runs of the final binary isolated the effect of receiver cuts with multi-draw disabled. With both switches off, the renderer matched 7N's 106,381 compact draws, 23,779 dispatches, 157,377 updated pages and 150 full redraws. No shared blocks were reserved. Enabling the cuts alone reduced total shadow vertex invocations from 1,999,032,272 to 1,976,517,796 (1.13%). Far masked vertex invocations at pose 3 fell from 29,740,108 to 29,421,403. Across the traversal the far masked fragment count only fell from 1,064,024,461 to 1,061,868,490 (0.20%). Both runs passed their six image checks and 360 idle frames each with zero Go allocations.

The next experiment should measure count-copy and binding costs separately. One option is for the classifier to write survivor counts directly into persistent command records, including explicit zeroes for empty groups. That would remove the per-command copy regions. The far cascade also warrants testing a tighter foliage representation against the same opacity and moving-image checks.

## Run the isolated benchmarks

Set `KAIJU_JUNGLE` in each new shell. Skip extraction for an existing dataset. Run each timing workload separately, keep the window size fixed and record the GPU, driver, build tags and power settings alongside results. The commands below refresh the local reports.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:CGO_ENABLED = "0"
Set-Location src
go test ./tools/jungle/... ./rendering ./rendering/virtual_geometry ./engine/cameras ./registry/shader_data_registry
go run ./tools/jungle/cmd/junglebench -loops 3 -verify-all-ids -out "$env:KAIJU_JUNGLE\visibility.json"
go run ./tools/jungle/cmd/junglegpu -out "$env:KAIJU_JUNGLE\visibility-gpu.json"
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VERIFY_GEOMETRY = "1"
.\kaijuengine.com.exe -integrationtest=jungle-terrain
.\kaijuengine.com.exe -integrationtest=jungle-foliage
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
Copy-Item "$env:KAIJU_JUNGLE\pyramid.json" "$env:KAIJU_JUNGLE\pyramid-verified.json"
$env:KAIJU_VERIFY_GEOMETRY = "0"
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
```

The standalone tests use small generated data and do not require Blender or the archive. The CLI verifies binary hashes, sizes, texture presence, mesh references, material section totals, placement frequencies and the known frame-0 census. The archive SHA-256 identifies the source used to extract the data. New exports also record asset hashes, reference paths and credits. Older datasets remain readable with presence checks for these assets. Set `KAIJU_JUNGLE_OUTPUT` to an existing directory to keep integration images, profiles and reports separate from the dataset.

### CPU visibility

- The authored 1920 × 1080 camera starts at (572.5, 1.385, -766.5) in Kaiju coordinates. A deterministic 120-pose closed path moves two meters laterally and two meters forward at its extremes. Camera orientation stays fixed. The path is generated for this test.
- `Idle` and `Dolly` test 32 m cell bounds, then each candidate's transformed AABB. Four evenly spaced views are checked against a brute-force placement scan. Empty emitter records never count as visible surfaces.
- `TreeIdle` and `TreeDolly` use a separate CPU bounding volume hierarchy. Fully contained subtrees contribute precomputed instance and triangle counts. Partial leaves test up to 32 placements. Both totals must match the cell scan for every sampled pose. Build time and storage are separate costs. These passes count work before occlusion, LOD and shading. They do not generate draw lists.
- The CLI also cooks `T_E_37`. It requests all refinements with only coarse pages available, then with all pages available. The latter must recover the original triangle count. A second diagnostic cook zeros only the in-memory normals to measure the effect of attribute splits. No modified geometry is rendered or written.

### Vulkan pyramid

`jungle-pyramid` isolates `Pyramid_EmitterShell` in local coordinates. It cooks all 19 material sections with shared borders locked and uses the source base color, normal and roughness PNGs. Roughness is packed into G with neutral AO and zero metal. A fixed directional light with shadows and a 43-degree camera isolate the existing PBR pipeline. The source sky, terrain, river and vegetation are excluded.

After 120 warm-up frames, the test collects 360 stationary and 360 orbit frame intervals. It writes `pyramid.json` and `pyramid.png` next to the dataset. The verification pass checks indirect commands after fences and adds overhead. Use the second run for timing. Geometry statistics are snapshots at the end of each interval.

Frame intervals measure elapsed wall time between updater callbacks, including engine and presentation waits. These are debug/editor results with Vulkan validation. Both tools sample process-wide Go heap counters around each measured span, with sample storage prepared in advance. Divide total mallocs and total bytes by frames to get averages. At fewer than 1,000 samples the nearest-rank p99.9 is the maximum.

### Phase 2 measurements

The pyramid test enables Vulkan timestamps. Other applications can opt in with `GPUDevice.SetGPUTimingEnabled(true)`. The render thread reads each slot after its existing fence signals, without an extra GPU wait. `GPUTiming()` returns the latest completed snapshot. The report discards eight samples at both ends of each interval and ignores duplicate sequence numbers. Check `Supported`, `Samples` and `DroppedPasses` before comparing timings. A frame records up to 64 passes. The GPU interval spans the earliest recorded start to the latest end, including geometry compute inside the measured passes. Passes can overlap. Adding pass medians or subtracting the GPU interval from wall time does not give CPU time.

Two runs on the baseline machine with the dedicated render thread, `GOMAXPROCS=24`, 120 warm-up frames and indirect verification off produced these results. Allocation counts are **totals across 360 frames**. No measured interval triggered a GC.

| Run | Camera | Wall median ms | Wall p95 ms | GPU median ms | Go mallocs | Go bytes |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| 1 | Stationary | 3.56 | 4.36 | 0.69 | 5 | 400 |
| 2 | Stationary | 3.72 | 4.67 | 0.71 | 3 | 240 |
| 1 | Orbit | 3.55 | 4.34 | 0.89 | 3 | 336 |
| 2 | Orbit | 3.91 | 5.76 | 1.04 | 0 | 0 |

The stationary screenshot matched the Phase 1 PNG byte for byte. A separate verification run checked 837 GPU command frames. All 303,580 triangles still came from 356 indirect pages. The split-normal simplification issue was still open in Phase 2. These runs measure one isolated asset and cannot establish a speedup over another engine.

### Phase 3 visibility and geometry

`Static` measures a persistent index in `rendering/scene_visibility`. Each prototype has its own spatial tree. The CPU drops fully satisfied planes as it descends, emits ranges of placement IDs for contained subtrees and tests individual boxes at partially visible leaves. A view owns its output until its next query. Separate views can share the index. An unchanged camera still runs the entire query.

The three-loop run checked the exact IDs, prototype membership and uniqueness at all 120 poses against a brute-force scan. Omit `-verify-all-ids` for four exact checks. Aggregate counts are checked on every sample in either mode. The opening pose produced 1,918,586 visible placements in 11,881 ranges and 44 prototype batches. These ranges index a persistent remap.

| CPU query | Median ms | p95 ms | Go allocations in 360 queries |
| --- | ---: | ---: | ---: |
| Static batches, stationary | 1.006 | 1.544 | 0 |
| Static batches, moving | 1.008 | 1.551 | 0 |

Index and view creation took 2.49 seconds. Retained index storage was 273,443,384 bytes. Each view reserves 34,614,944 bytes for worst-case fragmented output. The benchmark also retains the older reference structures for comparison.

The separate `junglegpu` check runs `scene_cells.comp` over 395,654 spatial leaves and 8,653,081 surface placements. Each invocation can reject or accept the whole leaf before testing individual boxes. The default run checked 1,038,369,720 membership decisions, 225,106,164 compacted IDs and 9,240 nonempty indexed indirect commands across 120 poses in 76 dispatches. The older six-dispatch mask test remains available with `-masks-only`. Both runs include offscreen device setup and readback, and neither rasterizes the forest.

The `jungle-foliage` integration test uses all 90,675 authored transforms of `ShrubSorrel_07_Translucent`. It cooks the mesh with the foliage builder and draws it with the two-sided `pbr_masked` material using a 0.5 base-alpha cutoff. The source TIFF marks its fourth sample as unspecified, so the loader treats it as straight alpha only for an explicit Blender alpha link. The test compares two GPU indirect views against CPU direct rendering and checks for zero extra visibility dispatches after settling. The two views retained 1 and 383 placements respectively with zero interior errors. The masked depth passes use the foliage opacity texture and instance alpha for cutout shadows. The test excludes transmission and distant vegetation proxies.

The foliage test selects the largest two-sided alpha-linked section by expanded triangle count. The static snapshot of `RiverForest_05_Animated_Translucent` has 803,190 placements. The cooker kept all 182,873 triangles in 201 root pages and 3,206 clusters. No shared source edges crossed cluster boundaries. The directed outline and total UV area matched the source. This validates geometric preservation only. Reducing the distant canopy will require a representation that preserves projected leaf coverage and a test of its alpha-tested shading.

The version 2 cooker preserved 244,824 finest triangles on `T_E_37`. Its root cut fell from 276 pages to 82 pages and from 244,824 to 70,034 triangles. The hierarchy now spans six levels and 530 total pages. The material adapter follows active Principled BSDF socket links, including embedded grayscale maps. It treats tangent normals as raw data even for the pyramid normal map tagged sRGB. Terrain tests use local coordinates, the original 8K base color and normal JPEGs and a fixed directional light.

Each Vulkan comparison captures the selected cut, then draws the original mesh with the same camera, PBR material and light. The check excludes a one-pixel silhouette band from the interior coverage test, requires at least 1,000 shared foreground pixels and rejects any interior coverage error or RGB RMSE above 8/255. The original and selected images are saved beside `terrain.json` and `pyramid.json`.

| View at 1280 × 720 | Selected triangles | Indirect pages | Indirect batches | Shadow batches | Interior errors | RGB RMSE out of 255 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Terrain, near | 206,020 | 477 | 21 | 43 | 0 | 0.514 |
| Terrain, far | 150,708 | 485 | 21 | 50 | 0 | 1.532 |
| Pyramid, stationary | 297,542 | 371 | 26 | 70 | 0 | 0.291 |

Pages include resident groups evaluated by the GPU, even when they emit no triangles. The far view follows the near view and can retain previously streamed pages. Shadow counts cover the cascades. These are geometry comparisons against the same renderer and do not establish lighting accuracy against Blender.

The GPU verification run compared commands and feedback for 837 pyramid frames through the end of the orbit. The streamed device-local pool reached 8 MiB for the pyramid and 80 MiB for terrain. These figures exclude the pinned roots and scratch buffers. The independent two-section arch test exercised eviction with a 4 MiB pool and a 1 MiB upload budget.

To test occlusion on this static scene, run the following separately. These options leave both camera motion and selection active. The benchmark requires stationary rejections and checks the last moving sample for stale history.

```powershell
$env:KAIJU_VERIFY_GEOMETRY = "1"
$env:KAIJU_HIZ = "1"
$env:KAIJU_HIZ_STATIC = "1"
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
$env:KAIJU_HIZ_STATIC = "0"
$env:KAIJU_HIZ = "0"
$env:KAIJU_VERIFY_GEOMETRY = "0"
```

The stationary pyramid rejected eight groups and selected 290,597 triangles. No groups were rejected at the moving endpoint or in the separate terrain views. The image comparisons retained the same interior errors and RMSE as above. Leave temporal depth rejection off for changing occluders.

### Allocation regression checks

After the phase review, two separate runs of the default pyramid benchmark measured zero Go allocations and zero bytes during both 360-frame intervals. In the second run the stationary wall median was 1.524 ms and the GPU median was 0.632 ms. The foliage test also completed a 360-frame stationary interval at zero allocations. These results cover the isolated workloads on the baseline hardware. Keep the process-wide check enabled for regressions, since occasional allocations occurred during development. GPU verification and profiling have separate costs. Set `KAIJU_JUNGLE_PROFILE=orbit` for a moving-camera profile and compare `pyramid-pre-orbit.pprof` with `pyramid-orbit.pprof`.

#### Earlier phase 3 measurements

The final build used the default scheduler, dedicated render thread and 120 warm-up frames. GPU verification was disabled for timing. Each row covers one process launch and 360 stationary frames. The three default runs passed the strict check. The static occlusion run and one earlier default run each recorded a single 48-byte allocation. No measured interval triggered a GC. Zero process-wide allocations remain an open target.

| Pyramid run | Wall median ms | Wall p95 ms | GPU median ms | Total Go mallocs | Total Go bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| Default 1 | 1.530 | 2.097 | 0.582 | 0 | 0 |
| Default 2 | 1.534 | 2.159 | 0.629 | 0 | 0 |
| Default 3 | 3.874 | 7.216 | 1.036 | 0 | 0 |
| Static occlusion | 1.575 | 2.880 | 0.620 | 1 | 48 |

The default orbit intervals recorded four, five and three allocations respectively. The spread in wall and GPU times makes a single best-run comparison unreliable. These runs do not compare equivalent workloads against another engine.

Set `KAIJU_JUNGLE_REQUIRE_ZERO=1` to fail after writing the report if even one Go heap allocation occurred during idle. Counts include the scheduler, audio, UI and background work. They exclude native driver allocations. `KAIJU_JUNGLE_WARMUP` overrides the 120-frame default for startup diagnostics. Keep warmup, render thread mode, verification and scheduler settings identical across comparisons.

Run heap profiling separately. It enables full allocation sampling after loading the meshes, forces collections around profile writes and exits after the stationary interval. The profile writer itself allocates. Use the ordinary run for timing and exact counts.

```powershell
$env:KAIJU_JUNGLE_PROFILE = "1"
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
$env:KAIJU_JUNGLE_PROFILE = "0"
go tool pprof -top -alloc_objects -ignore=runtime/pprof -base "$env:KAIJU_JUNGLE\pyramid-before.pprof" "$env:KAIJU_JUNGLE\pyramid-idle.pprof"
```

## Version 1 interchange

All binary values are little endian. Geometry uses meters, right-handed Y-up, mapping Blender (x, y, z) to (x, z, −y). The exporter conjugates placement transforms by the same basis change. Material and prototype IDs index arrays in the manifest. IDs are local to one export.

| File | Layout |
| --- | --- |
| `scene.json` | Camera projection, poses, world shader graph, material nodes and socket links, relative image paths and color spaces, mesh offsets, local bounds, sections, counts and hashes |
| `meshes.bin` | At each byte offset, one float32 position XYZ, split normal XYZ and UV pair per UV layer per corner. Render UV first. Then three uint32 corner indices per triangle, grouped by material slot. UVs stay in Blender convention until Go vertex conversion. |
| `instances.bin` | 52 bytes per placement. A uint32 prototype ID followed by three rows of four float32 affine coefficients. Sorted by cell and prototype. |
| `cells.bin` | 40 bytes per cell. Three int32 grid coordinates, uint32 placement count, then float32 world-space lower and upper XYZ bounds. Prefix sums address contiguous placement records. |
| `embedded/` | Packed or generated image data referenced by the material graphs |

This interchange retains the original placement transforms and per-corner attributes for later cooking. The Go geometry adapter uses the first render UV and welds identical position, normal and UV tuples. Geometry Nodes are evaluated once. The original blend files remain available for animation and shader semantics beyond this frame.
