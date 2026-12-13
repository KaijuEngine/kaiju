# Jungle Ruins benchmark

The fixture has three distinct workloads. The CPU benchmark counts conservative frustum survivors in the full Intel Jungle Ruins scene. Its terrain experiment cooks one tile with the existing virtual geometry builder. The Vulkan integration test renders the textured pyramid on its own. Keep those timings separate when comparing revisions.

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

## Run the benchmarks

Set `KAIJU_JUNGLE` in each new shell. Skip extraction for an existing dataset. Run each timing workload separately, keep the window size fixed and record the GPU, driver, build tags and power settings alongside results. The commands below refresh the local reports.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:CGO_ENABLED = "0"
Set-Location src
go test ./tools/jungle/... ./rendering ./rendering/virtual_geometry ./engine/cameras ./registry/shader_data_registry
go run ./tools/jungle/cmd/junglebench -loops 3 -out "$env:KAIJU_JUNGLE\visibility.json"
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VERIFY_GEOMETRY = "1"
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
Copy-Item "$env:KAIJU_JUNGLE\pyramid.json" "$env:KAIJU_JUNGLE\pyramid-verified.json"
$env:KAIJU_VERIFY_GEOMETRY = "0"
.\kaijuengine.com.exe -integrationtest=jungle-pyramid
```

The standalone tests use small generated data and do not require Blender or the archive. The CLI verifies binary hashes, sizes, texture presence, mesh references, material section totals, placement frequencies and the known frame-0 census. The archive SHA-256 identifies the source used to extract the data.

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

The stationary screenshot matched the Phase 1 PNG byte for byte. A separate verification run checked 837 GPU command frames. All 303,580 triangles still came from 356 indirect pages. The split-normal simplification issue remains open. These runs measure one isolated asset and cannot establish a speedup over another engine.

### Allocation regression checks

Set `KAIJU_JUNGLE_REQUIRE_ZERO=1` to fail after writing the report if even one Go heap allocation occurred during idle. Counts include the scheduler, audio, UI and background work. They exclude native driver allocations. The process-wide idle check still fails even when individual warmed paths pass allocation tests. `KAIJU_JUNGLE_WARMUP` overrides the 120-frame default for startup diagnostics. A separate 5,000-frame warmup still left one 112-byte allocation during idle. Keep warmup, render thread mode, verification and scheduler settings identical across comparisons.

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
