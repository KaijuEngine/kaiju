# Virtualized Geometry

Kaiju automatically prepares eligible static mesh assets during import and selects detail independently for each placement and viewport. This replaces the old whole-mesh auto-LOD generator and the `showlods` console command.

## Editor workflow

1. Open **Settings → Project → Virtualized Geometry**. Close Settings to apply the changes.
2. In **Content**, open **Folder settings** to set the default for a folder and its subfolders, or select a mesh to override it for every placement of that asset. **Inherit** uses the nearest folder override, then the project policy. **Enabled** bypasses the project switch and size threshold for supported sections. **Disabled** uses the source triangles. Folder choices are saved in the existing `.kaiju.json` under `defaults.virtualizedGeometry`. Choosing **Inherit** removes that field.
3. Open **Virtualized Geometry** in the upper right of a Stage pane. Choose **Clusters** and **Show statistics**. Move the camera and watch the submitted triangle count. Use **Freeze selection** to inspect the current detail from another angle and **Resume selection** to follow the camera again.
4. Compare **Shaded** with **Original** to judge the result at the target viewing distance. Each split pane has separate controls.

| Project setting | Default | Effect |
| --- | --- | --- |
| Enabled by default | On | Automatically cook eligible assets that inherit project settings. |
| Minimum triangles | 8,192 | Count eligible triangles across the asset. |
| Target screen error | 1 px | Lower values request finer detail. This is a selection threshold. A cold cache or tight budget can leave a coarser surface visible. |
| Geometry memory budget | 128 MiB | Shared pool for streamed GPU detail across views, up to 1,024 MiB. |
| Upload budget per frame | 2 MiB | Caps detail uploaded across all views per frame, up to the pool size. |

Changing the default switch, size threshold, folder setting or asset override rebuilds affected products synchronously. Large projects may pause while this runs. Error and budget changes apply without recooking. A smaller pool can flush existing detail.

### Stage views

| Mode | What to look for |
| --- | --- |
| Shaded | Regular material and selected geometry. |
| Clusters | Individual triangle patches in distinct colors. |
| Groups | Patches that participate in the same refinement and share a page. |
| Detail | Red marks the finest level. Coarser levels shift toward blue. |
| Error | Green to red shows projected error, saturating at four times the target. |
| Residency | Orange indicates detail above the error target. Green indicates the target is met. |
| Culling | Green indicates groups intersecting the selection frustum. Freeze selection and move the camera to see rejected roots in red. Whole-object culling still applies. |
| Original | Full source topology with the original material. This may allocate an extra full-resolution GPU mesh. |

Statistics count Virtualized Geometry draws in the view. Page totals include pinned roots. The memory budget excludes roots, hierarchy metadata, command buffers, source data and any full-resolution comparison buffers.

## Implementation and limits

The Go cooker in `src/rendering/virtual_geometry` partitions each section into clusters of up to 128 triangles and 128 vertices, then groups up to 16 clusters per page. A finer group can replace multiple coarse patches only when all parents participate and its page is resident. Missing detail leaves the coarser surface visible.

Cook version 2 separates connectivity from the authored corner attributes. Coincident corners can share a topology vertex when all normal pairs are within 25 degrees and every other attribute matches. The pairwise test prevents a chain of similar normals from crossing a hard crease. Boundaries, locked material borders and incompatible attributes remain protected. A collapse selects an existing destination corner for each affected face and includes a normal-change estimate in the refinement error. The finest cut keeps the original attributes. This policy changes the editor mesh product key without changing the archive layout.

### GPU traversal and streaming

On supported Vulkan devices, `virtual_geometry.comp` runs one workgroup per shaded placement. A shared 16 MiB storage buffer caches immutable bounds, errors, level offsets, parent links and cluster ranges. Each level visits groups in parallel and synchronizes before the next level. The shader tests the view frustum and projected error, checks every parent, and leaves the coarser patch in place when any dependency is missing. Finest-level clusters share one contiguous index span.

Per-frame storage contains camera and placement transforms, page addresses, selection results and output commands. After the swapchain slot fence, the CPU reads missing-page scores, refreshes residency and merges requests from different views. The readback uses coherent storage and adds no fence wait. Selection and request statistics describe the last completed slot. During startup they can be zero until the first feedback arrives. Residency and submitted batch counts describe the current frame.

Detail pages use device-local blocks when available. Each active slot owns a recyclable staging buffer. Once streaming starts, each active slot reserves space for a page when its fence completes. Transfers run before shadow and main draws on the graphics queue. Block-relative indices are rebased once on upload. Placements in a batch share a page address table and feedback scores. The compute shader emits contiguous indexed runs in block order across placements. Each call respects the device's multi-draw limit.

Directional shadow draws use the light frustum and exclude camera depth history. Casters outside the camera can contribute. Repeated placements with only pinned roots can use direct instancing. CPU selection remains available for diagnostics, frozen views, meshes with host-mapped detail, unsupported devices and capacity limits. Each command arena starts at 2 MiB and grows after its fence based on demand, up to the smaller of 32 MiB and the device storage limit. Inspect `ArenaFallbacks` and `ShadowGPUPlacements` to distinguish CPU fallback from GPU selection.

On physical devices reporting Vulkan 1.2 or newer with `VK_KHR_draw_indirect_count` and its entry point, compute appends nonempty indexed commands to a separate stream for each geometry buffer. Each stream reserves its worst-case capacity. The GPU reads the actual count when drawing. An oversized batch or insufficient room for the counter selects fixed-length indirect draws. `CompactCommands` and `CompactCapacity` count emitted and reserved commands in the completed camera batches that used count draws. Verification compares the complete commands per buffer regardless of append order.

Kaiju uses fixed-length indirect draws on Vulkan 1.1 even when the [count extension](https://docs.vulkan.org/refpages/latest/refpages/source/VK_KHR_draw_indirect_count.html) is advertised. On a Vulkan 1.1 implementation, submission with generated counts returned `VK_ERROR_DEVICE_LOST`. Fixed commands completed the same workload. The 1.2 cutoff is a conservative renderer policy. The fixed path keeps GPU selection and page streaming on devices with multi-draw, indirect first instance and the required compute resources. It zeroes unused commands, which can increase draw processing for sparse batches. Check `IndirectBatches` and `ResidentPages` for activity even when `CompactCommands` is zero. Original mesh mode remains available separately.

### Static placement batches

For a fixed mesh or a cooked mesh whose groups are all roots, create a set with `rendering.NewStaticInstances(mesh, worldMatrices)`. Assign it to `Drawing.Static`, use the same mesh and supply one shared shader instance. Leave `Transform` nil. Destroying that shader instance retires the batch. This path supports opaque and masked world materials with no additional per-instance buffer bindings. Use ordinary drawings for refinable meshes, animated content and blended transparency.

Each view owns fenced streams. The GPU classifies spatial leaves, tests individual boxes where needed, compacts the visible matrices with shared material data and writes indexed indirect commands. Unchanged camera planes and shader data reuse the previous stream for that slot. The Original view and graphics-only fallback use CPU spatial ranges and direct instancing. `GeometryStats.Static` reports placement and draw counts, compute dispatches and visible placements from the previously completed slot. These allocations are separate from the streamed detail budget. Chunking bounds individual storage bindings, while aggregate memory still scales with placements, views and in-flight slots.

Large device-local instance chunks release their initial upload storage after its fence. Each slot then maps only the camera, material, command and counters. For a 24-word vertex instance record the header takes 284 bytes regardless of placement count. The full stream remains on the GPU. Direct CPU comparison draws can temporarily require a full mapped stream.

#### Compact paged placements

On supported Vulkan pipelines, `NewPagedBand` uses a four-byte model reference per surviving placement for PBR, masked PBR and directional shadows. The compute shader writes an absolute word offset. Bit 31 selects the mapped fallback until promotion. The vertex shader reads the aligned matrix from set 1, binding 0 (device) or 1 (host). Both buffers live as long as the prototype. The pass does not upload matrices again when the camera moves.

Sections placed on the same band share visibility within a pass when their source, leaf list, detail band, frustum, shadow repair strips, depth input and dispatch phase agree. Sections with matching index counts can consume the same GPU-generated indexed command. Mesh buffers and material attributes stay private. Different cascades, cameras and early/late depth work retain independent cuts.

Each paged dispatch sequence batches header uploads by source and destination buffer pair. The leaf list travels with the header only when first used or rebuilt. A second batch copies counts to the leader's fenced header, camera followers for statistics and shadow sections requiring a separate command. Both batches reuse the same region storage. For a different mesh size the renderer can also reuse a matching command from the four most recent private commands in the copy list. `StaticPageStats.ShadowSharedCommands` counts shadow sections borrowing a fresh command.

A cached shadow redraw reads the leader's completed count and uses the section's own index count. A zero count skips its mesh bindings and draw. When a section stops borrowing a command, it invalidates its private selection key. A different frame slot might already have restored the same visibility cut while the old private count still refers to an earlier stream.

#### Spatial ranges in one paged mesh

For a large rigid triangle list, group nearby triangles into disjoint contiguous index ranges. Call `mesh.PlaceSpatial(band, firstIndex, indexCount, localBounds)` for each range. The offset and count are in indices, both multiples of three. The ranges must cover the mesh once starting at zero. Compute each local box from all referenced corners. Give each drawing its own shader instance and the same mesh, material and placement band. [Jungle Ruins](jungle_ruins_gpu_profile.md#phase-8e-spatial-foliage-culling) shows the full setup.

Call `SetDepthOccluder(true)` before registration for ranges intended to contribute early depth. Compact paged PBR draws without depth history can refine the frustum test for these ranges. The original prototype still determines placement visibility and detail. The range test needs an affine model and a positive pixel scale. Other paths draw the same index ranges with whole-placement visibility. Each independently culled range requires its own compact stream, so choose large ranges where enough triangles can be rejected to cover the extra dispatches.

To preserve a whole-mesh shadow caster, use `PrepareStaticSection(mesh, false)` before upload and assign it to every cascade on the first drawing with `SetShadowSection`. Set `SkipShadows` on all remaining drawings. The first range reports the logical placement counts for the group. Triangle counts include each submitted range.

`StaticPageStats.VisibilityDispatches` counts submitted compact jobs. `SharedDispatches` counts sections that consume a newly dispatched result. Reusing a settled result increments neither. `ArenaBytes` measures reserved output and mapped header slabs, separate from source buffers and virtual geometry. See the [Jungle traversal checks](jungle_ruins_benchmark.md#phase-7f-compact-placement-visibility).

Set `KAIJU_STATIC_SHARE=0` before launch to isolate compact IDs without section sharing. `KAIJU_STATIC_IDS=0` selects legacy matrix compaction. Unsupported shader layouts and missing optional variants retain matrix streams. The compact path requires split instance support and follows the existing platform exclusions.

#### Shadow depth during refinement

With static caching and incremental directional shadows enabled, the renderer tracks the last successful full virtual geometry selection per cascade. A pending page request can persist for many frames under a tight geometry budget. Repeating that request requires selection work, but the existing depth remains valid until the resident cut or another input changes.

* On an exact match during refinement, the renderer reruns the virtual geometry selectors using the captured caster models. This retains page priorities and last-use tracking. GPU jobs use the ordinary fenced feedback buffers and timestamp interval. The cascade keeps its depth and origin, skipping static compaction, the clear and rasterization. This does not advance graphics warmup.
* For a compatible integer page shift during warmup or refinement, the renderer retains the overlap and rasterizes the exposed strips. Static caster queries use the strip frusta. Virtual geometry still selects against the entire new cascade so pending requests outside the strips continue to arrive.
* The previous selection must belong to the preceding frame. A partial virtual selection or a relevant residency change prevents these shortcuts. The settled cache, bounded damage and delayed strip repair rules still apply independently. See [Phase 7G measurements](jungle_ruins_benchmark.md#phase-7g-shadow-depth-during-refinement).

#### Caster changes and receiver coverage

Each paged band retains the coalesced leaf ranges last seen by the renderer. A restage with the same members leaves the shadow revision unchanged. For changed ranges, the renderer checks removed placements at the previous detail eye and added placements at the current eye. All sections and cascades see the same changes for the frame. Generated cards can extend beyond their common prototype, so each section expands its repair bounds by the transformed overhang.

When the detail eye changes under a compatible light projection, the ordered placement tree uses per-node squared radius and distance ranges to skip subtrees whose LOD decisions cannot change. Potentially changed casters expand a page-aligned repair rectangle. A single-axis scroll can share that repair. A changed depth mapping, incomplete predecessor data or exhaustion of the 12,000-unit search budget takes the conservative fallback. The shader continues to use one shared detail eye.

The geometry pool records up to 128 uploads and evictions each frame. Each cascade checks mesh ownership, projected error and caster visibility, including the old footprint during scrolling. Overflow invalidates reuse. A camera-only residency change outside the shadow selection no longer forces a redraw.

Enable `RenderView.SetShadowReceiverCulling(true)` for the standard perspective directional receiver with conservative caster bounds and incremental scrolling. This option defaults to off. Full draws clear the complete attachment, scissor rasterization to the projected camera slice and restrict paged static visibility to that area. The query covers temporal jitter, filter taps and the full upstream depth range. Virtual selection continues across the entire cascade. The cache records the valid rectangle in logical pixels, translates it with the grid and repairs a newly exposed edge when possible. Unsupported lenses and render targets use the full footprint.

`GPUFrameTiming.ShadowCache` reports the draw outcome and simultaneous input changes for each cascade. `Feedback` is a subset of `Cached`. A change such as `Membership` can accompany a cache hit. `Coverage` means the requested receiver region extended beyond valid depth. Full draws still count all cleared pages even when the scissor reduces shading work. See [Phase 7H measurements](jungle_ruins_benchmark.md#phase-7h-caster-changes-and-receiver-coverage).

#### Retaining pages across depth changes

The receiver cache also records the deepest valid light-space Z. For standard paged static depth passes, the renderer rejects casters wholly before Vulkan's near plane or behind all possible receivers. It rounds the farthest jittered receiver outward to a multiple of 1/32 of the cascade depth range, allowing for D16 quantization, floating-point error and proxy overhang. Overlapping views add two steps of headroom. A new view or a jump beyond the map starts with a tight bound. The renderer rebuilds depth if a later receiver exceeds the retained limit. This optimization requires an unclamped, unbiased depth pipeline with the standard less-than comparison.

An arbitrary translation in Z changes the rounding of each D16 sample. Adding a constant to stored depths cannot recover the discarded precision. On a compatible depth change, the cache projects the union of the old and new caster volumes into the new page grid. It keeps clear pages outside that footprint. The repair rectangle includes both disappearing and arriving casters plus any exposed scroll strip. All occupied pages inside the rectangle are cleared and drawn with the current light matrix and current LOD. The receiver and virtual feedback use the same matrix.

The query covers all possible detail levels. Large in-memory virtual meshes build an extra CPU spatial index over blocks of up to 32 triangles within each cluster. This costs construction time and CPU memory. Archived meshes use their conservative mesh bounds without paging in the source. Static sections share the existing placement index. A 16,384-unit budget bounds tree visits and ordinary instance checks per attempted repair. Incompatible keys, incomplete residency history, unsupported pipelines, diagonal scrolls, exhausted budgets or a repair as large as the receiver crop fall back to the ordinary redraw path.

`GPUFrameTiming.ShadowCache[i].Persistent` counts depth changes accepted for reuse. Check `Cached` or `Partial` on the same submission for the outcome. `DepthExtent` counts invalidations when the old receiver depth interval is insufficient. See [Phase 7I measurements](jungle_ruins_benchmark.md#phase-7i-depth-page-reuse).

### Shared cascade classification

On a receiver-culled swapchain view, the renderer queues a compute command buffer ahead of the first cropped full shadow draw. It finishes recording that buffer after collecting the consecutive cascade passes. The first cascade's GPU interval includes this shared work. Compare total frame time across builds because the timing boundaries between cascades changed.

When three full draws select the same resident leaf list, source, version and detail band, `scene_casters.comp` tests the detail band once per placement. It tests each cascade separately and compacts model IDs into three independent indirect draws. Material followers keep their own command counts and tails. Partial updates, host-backed leaves, incompatible streams and missing shader support retain the single-output path. Set `KAIJU_SHADOW_CLASSIFY=0` before launch for the control.

On Vulkan 1.1 devices with basic and ballot subgroup operations in compute, each subgroup votes on visibility and reserves one contiguous range per nonempty cascade. Each visible lane writes its model ID at the corresponding prefix count. A short final leaf still participates with inactive placements voting false. The shader makes no assumption about subgroup width. Missing support, a missing shader or `KAIJU_SHADOW_BALLOT=0` selects the original shared-memory implementation. `StaticPageStats.ShadowBallotDispatches` counts the fused dispatches using subgroup votes.

For compatible depth pipelines, three additional planes bound the perspective receivers extruded toward the sun. The support calculation includes camera jitter, filter taps and depth precision. A page of extra margin allows small movements. On a full redraw after the light grid shifts more than a page with the same anchored eye, the renderer drops this extra margin and considers axis-aligned cuts inside the outer pages. This reduces vertex work but can force earlier redraws. Proxy overhang expands the planes per section. The cache checks the retained planes against incoming receiver corners even when the rectangular coverage still fits. A failed check contributes to `DepthExtent`. Both fused and single-output compact dispatches apply the retained planes to full crops. The split header reserves separate modes for oblique planes and diagonal strip repairs.

### Compact shadow vertices

Call `PrepareStaticSection` before uploading an immutable mesh. On supported desktop Vulkan paths it marks the mesh for a second vertex stream alongside the ordinary interleaved data. The paged directional depth pipelines fetch a 24-byte record containing position, vertex alpha and UV. The four-component color input overlaps position because the stock cutout shader consumes only its fourth component. Both paths use the same shader modules, instance data, projection and opacity sampling. The camera continues to use its original vertices and indices.

The upload step tries to share identical shadow vertices across normal and tangent seams, including small instanced sections. It preserves the bits of every depth input, including signed zeros. A remapped triangle list uses 16-bit indices up to 65,536 unique vertices and 32-bit indices beyond that. The renderer keeps the remap if the resulting vertices, indices and padding together are smaller than one compact record per source vertex. Connected triangles are grouped and vertices are numbered on first use. Every triangle keeps its winding and original corners. The shadow command keeps its original index count.

One staging submission uploads the original vertices and the optional shadow stream. The standard mesh lifetime retires both. A vertex update disables the shadow stream because shared corners can diverge. Recreate the mesh to rebuild it. Non-paged draws and unsupported pipelines use the interleaved layout. The reordered variant requires the stock depth-only triangle list with strict depth testing, depth writes, no stencil and no primitive restart.

Set `KAIJU_SHADOW_STREAM=0` before launch for the interleaved control. `StaticPageStats.ShadowVertexBytes` reports extra resident mesh payload including any remapped indices, separate from the placement arena. `ShadowStreamDraws` counts draws submitted with the compact stream this frame. With GPU statistics enabled, `GPUFrameTiming.Statistics.Cascades[i]` splits the directional totals into solid and masked work for each cascade using the same queries. See the [Jungle Ruins measurements](jungle_ruins_benchmark.md#phase-7k-far-cascade-costs-and-compact-shadow-vertices).

### Per-cascade shadow sections

For affine paged placements, prepare a second immutable mesh with `PrepareStaticSection`. Call `SetShadowSection` on the **placed** field before registering its drawing. The cascade index starts at zero. Unconfigured cascades use the original mesh.

```go
draw.Static = cameraSection.Place(band)
draw.Static.SetShadowSection(2, coarseSection)
host.Drawings.AddDrawing(draw)
```

Both sections must share local coordinates, UV conventions and opacity material. Keep both meshes alive and immutable for the drawing's lifetime. Supply prototype bounds enclosing every mesh, including shadow proxies. The renderer pads internal crops and damage estimates for overhang, but the outer cascade clips against the shared placement bounds. Oversized cards can leave stale depth at a scrolling edge.

The GPU still selects one placement band with the existing thresholds. Its depth drawing uses the chosen mesh's index count, compact stream and bounds. The replacement shares the original page list, placement buffers and spatial index.

### Independent shadow detail for paged placements

For prototypes with independent shadow proxies, call `SetShadowDetailScale` on each paged band before registering any drawings. Use one scale across the entire prototype. The selector compares the band thresholds with the placement's bounding radius times this scale divided by distance to the shadow anchor. This is an angular detail budget. It stays fixed across viewport changes. It differs from the orthographic texels per world unit used to refine virtual mesh clusters. Leave the scale unset for geometry whose silhouette must follow the camera mesh for self-shadowing.

Stage the two sets of candidate leaves separately. After `ResetPages`, walk their union once in ascending placement order. Use `IncludePages(first, count, true)` for a shared range, `IncludePages(first, count, false)` for camera-only leaves and `IncludeShadowPages(first, count)` for shadow-only leaves. A range can move between bands independently in each pass. Finish each band with `PrepareShadowPages` after staging and before the next capture. [Jungle Ruins](../../src/integration_testing/jungle_traversal.go) uses [conservative block masks](../../src/tools/jungle/placement_blocks.go) for the residency window.

The depth draws and incremental cache repairs use the same scale for each band. This includes both moved anchors and changes to the shadow leaf list. A mixed pass still tracks camera scale in its cache key for the sections that require matching silhouettes.

This mapping is fixed at registration across views. Choose meshes against the finest light grid expected for each cascade and verify their silhouettes in motion. The renderer places no automatic bound on lost opacity. See the [Jungle grass comparison](jungle_ruins_benchmark.md#phase-7l-grass-shadow-detail).

### Opaque stem shadows

The [Jungle traversal](../../src/integration_testing/jungle_traversal.go) keeps each tree in its camera-selected band. At load time it cooks a second mesh for qualifying opaque sections in that band. The middle and far cascades share this mesh through `SetShadowSection`. The nearest cascade still receives the camera geometry. Placement IDs, residency, material bindings and incremental page repairs use the existing paged path. No stem processing runs during a frame.

[ShadowStems](../../src/tools/jungle/shadow_stem.go) expects regular tubes with U around the circumference and V along the stem. It welds coincident positions across UV seams for depth, separates connected components and checks the rows, cap connections and triangle diagonals. It keeps the end rings and splits a span wherever a corner would deviate too far from its corresponding longitudinal edge. Measure deviation against the original rings to avoid accumulating error as segments merge.

The traversal uses a tolerance of 0.002 in prototype space. Placement scale multiplies that distance. It bounds the distance of removed corners to their chords, with no guarantee on projected depth or pixel differences. Verify the intended light, placement scales and cascade range in motion. A band needs at least 96 triangles and a reduction of at least 10% to justify a separate mesh. Alpha-tested materials always keep their original UV seams and silhouettes on this path. See the [Phase 8B measurements](jungle_ruins_gpu_profile.md#phase-8b-opaque-stems).

### Pass scheduling

The renderer compiles pass order when a pass or shader group is added. Named attachment imports, material prepasses and shadow receivers create ordering dependencies. The sort value breaks ties between ready passes. Uploads precede graphics work, and each view submits its passes in compiled order. Vulkan attachment layouts and barriers remain explicit. The scheduler does not alias transient attachments.

### Depth occlusion

#### Current-frame rigid mesh occlusion

On Vulkan, the default shaded view can use its rigid depth prepass to cull opaque geometry before surface shading. This applies to rigid Material Studio draws with only resident root pages. The renderer requires a compatible single-sample pass, a full-size raster, compute and indirect draws. It skips the extra pass when there are no occluder draws or fewer than one candidate triangle per four pixels. Set `KAIJU_ROOT_HIZ=0` before launch to disable this path. Explicit instance or history modes described below take precedence.

The GPU builds a depth pyramid from this frame's large opaque triangles. It projects each local cluster box using the current placement and jittered camera. A cluster survives near or far plane crossings, gaps and depth ties. Only fully covered boxes behind the farthest depth in the padded rectangle can be rejected. Each indirect command covers up to four consecutive clusters of 48 triangles. The GPU trims hidden clusters at either end, preserving draw order. No previous-frame visibility or CPU readback is needed. If a shader or buffer is unavailable, the renderer keeps the original draw ranges.

Geometry selection statistics describe the candidate cut. To measure actual triangles, enable `KAIJU_GPU_STATS=1` with GPU timing and compare opaque pipeline counts, including the depth prepass. The `opaque-depth`, `opaque-cull` and `opaque-late` intervals are part of the enclosing `opaque` time.

#### Current-frame instance occlusion

Set `KAIJU_HIZ_CURRENT=1` before launch to cull dense static instances using this frame's opaque depth. It takes precedence over both history flags. This is opt-in because storing and reloading attachments and recompacting every frame costs time even with few hidden objects.

Set `KAIJU_HIZ_CURRENT=adaptive` to let the default shaded swapchain view skip that work when little geometry is hidden. Each completed frame slot contributes the visible and rejected counts from its late GPU streams. Three consecutive samples with fewer than 10% of post-frustum, post-detail instances rejected (including empty samples) start a cooldown. The next 30 eligible passes use ordinary visibility, then one pass rebuilds fresh depth to probe again. A probe rejecting at least 20% ends the cooldown once its slot completes. These thresholds use instance counts as a cost estimate. They do not account for the pixel coverage or triangle count of each instance.

Camera movement and jitter preserve the schedule. Changing the view, layer mask, extent or temporal history revision resets it. Call `RenderView.ResetTemporalHistory()` on a camera cut, even with TAA disabled. This makes the first eligible pass test current depth again and prevents late feedback from the previous shot from starting another cooldown. Toggling TAA also changes the revision.

No earlier depth sample can hide a newly visible instance. On bypass the renderer uses the ordinary frustum and detail stream, invalidating the previous late stream on the transition. `RenderView.OcclusionTotals()` counts actual depth splits, bypasses and probes across submitted work. Probes are included in splits. Take differences with `Since` after draining the render queue at the boundaries of a measurement window.

Run `current-depth` with both `1` and `adaptive`. It covers and uncovers 4,225 cards, checks the first displayed frame after each move and waits for fenced counts. Add `KAIJU_HIZ_MEASURE=1` to time 360 steady exposed frames and require zero Go allocations. The GPU summary trims eight samples at each boundary. See the [Jungle comparison](jungle_ruins_benchmark.md#phase-6-comparative-benchmark) for the dense workload.

The default shaded swapchain view draws a prefix of the registered draw list, builds a GPU min/max depth pyramid, compacts eligible instances, then resumes the same draw sequence with all attachments loaded. The split is before the first eligible group following an ordinary group. Only the already drawn prefix supplies occluders. There is no duplicate depth prepass or CPU visibility readback on the critical path.

Use `pbr_opaque.material` for fully solid surfaces. It ignores alpha, writes depth early and disables blending. With current depth enabled, registration places ordinary solid world groups ahead of dense candidates within each equal sort priority of this material. This can change the winner of coplanar depth ties. Keep `pbr.material` for the legacy alpha behavior and `pbr_masked.material` for two-sided cutouts. The split preserves the registered order.

Call `StaticInstances.SetDepthOccluder(true)` before registration for large projected tiers that rarely benefit from occlusion. It keeps them out of late compaction. Submit these groups before the split if they should contribute depth. Static visibility tests the visible part of each projected box against at most 4 × 4 depth cells, including one pixel of padding. Boxes crossing the near or far plane survive. Virtual geometry keeps its original 2 × 2 check.

Eligible groups contain at least 1,024 static placements with affine transforms and prototype bounds enclosing their mesh. The renderer accepts the rigid stock PBR vertex transform with opaque or masked PBR fragments, blending disabled, forward Less depth testing and depth writes. Keep custom displacement and fragment-depth overrides in separate shader modules. CPU range culling remains active. Shadows, virtual geometry selection, comparison views and render targets do not use current-frame rejection. Unsupported passes and devices keep the original draw path.

The GPU projects each world-space box with the actual raster matrices, including temporal jitter. Boxes crossing a clip plane stay visible. A rejection requires the nearest corner to be behind the farthest depth across the full one-pixel-padded rectangle, including a depth bias. A clear sample prevents rejection. The camera and occluders can move independently. Even with a fixed camera the late jobs rebuild their counters and compacted streams every frame. `Static.Occluded` and `Static.Visible` are delayed by the same frame fence.

With this mode enabled, run `.\kaijuengine.com.exe -integrationtest=current-depth` to verify a moving sphere hides, reveals and hides 4,225 cards. The test checks the first frame after each move and the settled GPU counters. It requires no external scene data.

#### Stationary history experiment

Set `KAIJU_HIZ=1` before launching to build a min/max pyramid after the default opaque pass on supported single-sample depth attachments. Set `KAIJU_HIZ_STATIC=1` as well only when occluders are static. The renderer cannot detect all changes to object visibility, vertex deformation, material coverage or streamed silhouettes. Leave this option off in dynamic scenes. The test requires matching camera and projection matrices, viewport dimensions, layer mask and view identity in the completed frame slot. Virtual clusters crossing any clip plane stay visible. Static instances can be clipped to the viewport in X and Y, but survive crossings of the near or far plane. Rejection requires the entire padded rectangle to lie behind the farthest covered depth, with a bias. Moving cameras fall back to frustum and error selection.

The same depth pyramid can reject opaque and masked static placements after frustum and detail tests. The static dispatch cache includes the projection and history dimensions. Shadow draws and direct CPU comparisons exclude this test. Compare `Static.Visible + Static.Occluded` against the reference frustum and detail count for the completed slot. The offscreen ID checker uses the single-buffer shader.

The paged variants read each view's active leaf IDs from binding 0. Bit 31 selects the host-visible source at binding 3 until the entire leaf is available in device memory at binding 1. Both sources use identical offsets for leaf records, bounds and matrices. Binding 2 remains the optional depth pyramid. Run these commands from the embedded renderer directory to rebuild the compute shaders.

```powershell
glslc -O src/scene_cells.comp -o spv/scene_cells.comp.spv
glslc -O -DKAIJU_STATIC_HIZ src/scene_cells.comp -o spv/scene_cells_hiz.comp.spv
glslc -O -DKAIJU_STATIC_PAGED src/scene_cells.comp -o spv/scene_cells_paged.comp.spv
glslc -O -DKAIJU_STATIC_PAGED -DKAIJU_STATIC_HIZ src/scene_cells.comp -o spv/scene_cells_paged_hiz.comp.spv
glslc -O -DKAIJU_STATIC_PAGED -DKAIJU_STATIC_IDS src/scene_cells.comp -o spv/scene_cells_ids.comp.spv
glslc -O -DKAIJU_STATIC_PAGED -DKAIJU_STATIC_IDS -DKAIJU_STATIC_HIZ src/scene_cells.comp -o spv/scene_cells_ids_hiz.comp.spv
glslc -O src/scene_casters.comp -o spv/scene_casters.comp.spv
glslc --target-env=vulkan1.1 -O -DKAIJU_SHADOW_BALLOT src/scene_casters.comp -o spv/scene_casters_ballot.comp.spv
glslc -O -DKAIJU_PAGED_VERTEX src/pbr.vert -o spv/pbr_paged.vert.spv
glslc -O -DKAIJU_PAGED_VERTEX src/depth.vert -o spv/depth_paged.vert.spv
glslc -O -DKAIJU_PAGED_VERTEX -DMASKED src/depth.vert -o spv/depth_masked_paged.vert.spv
# Rebuild this consumer too when changing depth_occlusion.glsl.
glslc -O src/virtual_geometry.comp -o spv/virtual_geometry.comp.spv
glslc --target-env=vulkan1.1 -O src/root_occlusion.comp -o spv/root_occlusion.comp.spv
```

`GeometryStats.IndirectPages` counts page records submitted for compute selection, including records that resolve to empty draws. `IndirectBatches` counts the corresponding multi-draw calls. `ShadowBatches` includes direct and indirect virtual geometry batches across cascades. The original comparison mode uses the source mesh in both the shaded and shadow passes.

- **Eligible assets** include opaque static triangle sections imported through the GLB, glTF, OBJ and FBX pipelines. Animated, skinned, morph-target and blended sections keep their original geometry.
- **Static foliage** can opt into masked-section cooking with `MeshConfig.Foliage` set to true. The normal eligibility threshold and asset overrides apply. `virtual_geometry.BuildFoliage` keeps small connected cards together and limits simplification to planar interiors with affine UVs and constant vertex alpha. Some assets retain every triangle. Alpha testing, cutoff and face culling depend on the material.
- **Editor and debug builds** retain the source geometry and cooked hierarchy in the mesh product. The editor uses source geometry for snapping and picking data.
- **Packaged stages** open metadata and coarse roots first. Desktop archives read individual checksummed group pages asynchronously from disk. Android retains its existing in-memory archive backing. A failed detail read leaves that region coarse. The package retains the original mesh product for fallback, increasing disk space and peak packaging memory.
- **Programmatic meshes** can use `virtual_geometry.Build` and `MeshCache.MeshWithGeometry`. Pass a map of shared positions to the cooker when preparing adjacent sections. Ordinary `MeshCache.Mesh` calls keep the supplied topology. Updating vertices through `MeshCache.UpdateMeshVertices` switches a virtualized mesh back to the source topology.

## Verification

Run from the repository root in PowerShell. The optional GPU verification flag requires a Vulkan device supporting the indirect path. It compares every generated command and the triangle, cluster, group and request counts with a CPU reference after the frame fence.

```powershell
$env:CGO_ENABLED = "0"
Set-Location src
go test ./...
go test -tags="debug,editor,filedrop,rawsrc" ./...
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VERIFY_GEOMETRY = "1"
.\kaijuengine.com.exe -integrationtest=virtualized-geometry
.\kaijuengine.com.exe -integrationtest=stage-virtualized-geometry
.\kaijuengine.com.exe -integrationtest=virtualized-geometry-settings
```

The first test cooks the two-section Adventure arch with 2,097,152 triangles. It captures each view, compares coverage and color with the original, then forces page eviction. The Stage test exercises the viewport menu, statistics, freeze and split views. The settings test changes project and asset policies through the editor and checks the rebuilt mesh.
