# Mobile execution and preliminary cost model

**These are engineering limits to test, not predicted timings.** No paired production measurement yet exists. The old [Direct control](HISTORICAL_AUDIT.md) alone used 47.978 ms per short Fold 4 travel interval. Saving all bounce work in that renderer still misses a 33.33 ms game frame. Reusing normal rendering removes that duplicated workload from the design. Its actual replacement cost is unknown.

## Hardware and operating points

Use the Fold 4 and RTX 4070 to iterate. Candidate 2020 checks are the original [OnePlus Nord](https://www.oneplus.com/uk/nord-specs) with Adreno 620 and [Galaxy A51](https://news.samsung.com/za/samsung-galaxy-a51-the-mid-range-smartphone-that-feels-like-a-premium-device) with [Exynos 9611 and Mali-G72 MP3](https://semiconductor.samsung.com/processor/mobile-processor/exynos-9611/). Verify regional variant, driver, features and cooling on each. Start with one physical midrange device, seek a second architecture before generalizing. No equivalent performance is assumed. Neither was connected for the review.

At 720p output, 30 FPS leaves 30.33 ms for everything else at a 3 ms incremental mean. At 60 FPS it leaves 13.67 ms. Test the unmodified game first. A slow base renderer remains a game delivery problem even if GI meets its target. Measure desktop at specified modern extents including 1440p and a 4K scaling run.

## Time allocation for an ordinary moving frame

Initial accounting allowances in milliseconds assuming serial exposure. Keep the measured CPU and GPU timelines separate and also measure the actual incremental critical path. Sum of allowances is a design check. Overlap, bubbles and changed scheduling must be measured. P95s cannot be added.

| Additional work | Mobile | Desktop | Early instrument |
|---|---:|---:|---|
| CPU scene changes, discovery, refit preparation, recording | 0.25 | 0.09 | Workers, main thread and render thread |
| Transfer, page management, cross-pass dependencies and waits | 0.20 | 0.06 | Actual bytes, bubbles, retirement |
| GPU acceleration updates, invalidation and visibility repair | 0.80 | 0.25 | New segments, nodes, misses and overflow |
| Donor shading, direct visibility and emissive updates | 0.45 | 0.15 | Exact-hit fraction, hidden shadow queries |
| First gather, later bounces and validation | 0.55 | 0.17 | Active rows and sweeps, backlog age |
| Atlas publication, filtering and history rejection | 0.25 | 0.09 | Touched texels, additional passes |
| Receiver shading and material response | 0.25 | 0.09 | Increment versus identical disabled draw |
| Unassigned margin | 0.25 | 0.10 | Replace with measurements |
| **Total** | **3.00** | **1.00** | P95 objectives 5.00 and 1.50 |

A settled view leaves roughly 0.05 ms mobile or 0.01 ms desktop for everything beyond that receiver allocation. Cache clean dispatch decisions, skip unnecessary writes and measure background validation over a whole cycle. A 0.3 ms unchanged target at 720p permits very little per-fragment cost. Test textured overdraw, skinned materials and an ALU-heavy case. If even the lookup fails, test a cheaper layout, vertex evaluation on suitable meshes or reuse of existing lighting data. Check interpolation error and displaced work before promotion.

## Account for the peak, in bytes

Use decimal MB for qualification. This trial partition is a pressure test for feasibility, not a capacity promise. Use actual memory requirements, allocator granularity, alignment and lifetimes. The caps apply across resident regions and all views on the device.

| Pool | Trial bytes | Derivation or limit |
|---|---:|---|
| Site identity, frame, material, state | 1,572,864 | 32,768 × 48 B |
| Link samples | 4,194,304 | 8 per site × 16 B. Four packed words for hit handle, primitive and flags, local barycentrics and proposal metadata. Reconstruct direction from the sequence where possible. |
| Two incident-light arrays | 524,288 | 2 × 32,768 × 8 B |
| Filtered atlas and guards | 1,048,576 | 131,072 RGBA16F texels including padding, confidence and coarser fallback |
| GI-only geometry, hierarchy and motion | 6,000,000 | Include any extra copies and vertex splits |
| Source data and material samples | 2,000,000 | Include texture tiles, visibility, proposals and light lists |
| Dependencies and queues | 2,000,000 | Spatial batches, downstream masks, active lists and overflow |
| Chart coordinates and mapping | 2,000,000 | Topology, addressing, residency, generation indirection |
| CPU-only data | 3,000,000 | Indices, mirrors, staging preparation and worker scratch |
| Uploads, temporary builds and in-flight retirement | 2,000,000 | All actual frame slots and simultaneous streaming |
| Extra reconstruction / confidence | 1,000,000 | No dedicated pair of full-resolution histories |
| **Assigned** | **25,340,032** | **6,659,968 B remain to 32,000,000** |

The remainder must cover any new descriptors, pipelines, driver overhead, spills, extra lighting versions and peak overlap. Existing allocations count if enlarged, duplicated, newly pinned or kept alive longer. Avoid counting a single shared allocation twice. Report measured physical peaks, attributable reservations and uncertainty separately. Trace growth over eviction, pause and repeated reload. If fields or alignment break a packing assumption, revise the ledger before use. Bound the entire system, including build scratch. Desktop starts with the same layout, increasing density or precision only against measurements within 128 MB.

## Work implied by these limits

- A fully visible 32,768-site cache at 720p averages 28.125 pixels per site even before hidden surfaces. At 50% visible the average doubles. Measure the footprint distribution and seams. Spend more sites near sharp lighting boundaries. A larger cache is useful only if the working set and timing fit.
- One full sweep reading 16 B of link and 8 B of radiance per edge and writing 8 B per row issues 6,553,600 logical bytes. Four such sweeps in 3 ms imply 8.74 GB/s before geometry and other work. At 10% active, one sweep is about 0.655 MB. Reorder donor and receiver accesses and measure actual external traffic. With a hypothetical independent 64 B line miss per donor the donor reads alone reach 16 MiB per sweep. See [Qualcomm's memory guidance, §3.2.4](https://docs.qualcomm.com/doc/80-NB295-11/80-NB295-11_REV_C_Qualcomm_Snapdragon_Mobile_Platform_Opencl_General_Programming_and_Optimization.pdf#page=17). Verify the actual Vulkan device.
- A 4 B reverse entry for eight traversed cells per link costs another 8 MiB. Prefer conservative batches and a bounded scan over unbounded reverse lists. Measure false positives and include source shadows, escape and failed paths.
- Rebuilding every link over four 3 ms frames takes 21.85 million segments/s even with the whole budget available. At the 0.80 ms repair allowance it takes 81.92 million/s. A 1% change in one frame needs about 3.28 million/s. These exclude additional rays and assume equal work per segment. Measure rates by scene, hit distance and divergence. A broad lamp change should reuse geometry. A destructive geometry change must prove a cheaper coarse response or record a miss.
- One extra bilinear sample per 720p pixel in 0.3 ms implies 3.072 billion samples/s in isolation. At the [G72 peak rate, §8.1.1](https://documentation-service.arm.com/static/64d496db4a92140bb31d7bd5#page=40), three cores would need 1.024 GHz each for that isolated load. This is texture occupancy, not an incremental time floor. Existing shader work may hide the cost. Extra taps, overdraw and misses make it worse.

## Execution constraints

1. Use compact CPU change packets. Test SIMD/NEON refit or small visibility batches against GPU work with identical inputs. Preserve the scalar reference. E31 CPU visibility was expensive for a whole screen. Its small refits justify testing sparse work. No synchronous return of GPU queries is required for the normal frame.
2. On the normal Vulkan queue, batch independent repair early. Schedule current shadow consumers after writes and before opaque reads. Scope barriers to the actual producer and consumer, protect prior readers and signal publication without waiting for the queue to idle. Verify order in a GPU trace. Test overlap explicitly. [Arm's synchronization analysis](https://developer.arm.com/community/arm-community-blogs/b/mobile-graphics-and-gaming-blog/posts/vulkan-synchronization-how-pipeline-barriers-map-to-mali-gpu-hardware) explains why unnecessary dependencies can serialize frames.
3. Keep sampling inside existing shading where possible. Avoid a new attachment round trip. One additional RGBA16F write and read at 720p is 14,745,600 logical bytes per frame. [Khronos attachment guidance](https://docs.vulkan.org/samples/latest/samples/performance/render_passes/README.html) and [Arm's subpass study](https://developer.arm.com/community/arm-community-blogs/b/mobile-graphics-and-gaming-blog/posts/vulkan-subpasses-the-good-the-bad-and-the-ugly) motivate testing tile stores, pass merging and cache pressure on each GPU.
4. Probe storage limits, filterable formats, timestamp bits, compute queues and workgroup sizes. Start with ordinary 32-bit indexing and accumulation and compact stored data. Validate packed range, precision, HDR, low light and grazing intersections. Optional FP16 arithmetic and [subgroup operations](https://docs.vulkan.org/guide/latest/subgroups.html) require actual feature, stage, size and operation support. Sweep workgroup sizes on coherent and divergent batches. Never hardcode a wave width.
5. Measure [memory counters](https://developer.android.com/android-performance-analyzer/analyze/mem-efficiency), frame pacing, clocks, [thermal headroom](https://developer.android.com/games/optimize/adpf/thermal) and power where available. Keep the tested tier fixed for qualification, then separately test adaptive behavior. Report automatic downgrades. Do not change device settings to improve scores.
