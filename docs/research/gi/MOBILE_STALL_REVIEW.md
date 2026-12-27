# Mobile renderer stalls on the Shared route

Offline review, 2026-12-26 UTC. The main GPU work alone exceeds the
frame budget on both devices. CPU recording includes a wait for earlier
GPU work. **Measure the wait inside recording before optimizing draw
submission.** Eight poses also show a distinct streaming-related delay.

## Measured

Each row pools two uncaptured runs of 456 intervals after 48 warmup
frames. All six reports match on pose, edits, lights and 1920×1080 raster
and output. No timestamp drops. Times are arithmetic means in ms.

| Device and build | Wall | Main GPU | Opaque | Patches inside opaque | CPU Record | CPU Fence |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Duo 2 renderer14, off | 98.789 | 87.530 | 78.455 | 0 | 84.018 | 0.020 |
| Radeon DepthSun 1/2, off | 38.237 | 29.358 | 18.324 | 0 | 36.700 | 0.003 |
| Duo 2 renderer4, Low | 1099.192 | 1054.188 | 1027.926 | 843.713 | 1079.912 | 0.020 |

These are separate baselines. DepthSun has no verified Duo result.
The phone rejected the earlier depth bound at index 9. Renderer4 Low
predates later composition and shadow changes. Subtracting rows would
mix mechanisms. See [renderer history](DUO_RENDERER.md).

The earlier desktop texture reserve trace recorded uploads at indices
37, 79, 81, 82, 84, 86, 89 and 91. The same indices contain all 12 Duo
off intervals of at least 200 ms. On both devices CPU Record is much
longer there, while opaque cost changes little.

| Off cohort | Intervals | Wall | Main GPU | Opaque | Record | Wall less prior GPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Duo, eight positions | 16 | 217.190 | 96.236 | 76.213 | 211.081 | 122.189 |
| Duo, elsewhere | 896 | 96.675 | 87.375 | 78.495 | 81.749 | 9.112 |
| Radeon, eight positions | 16 | 114.656 | 37.031 | 20.562 | 112.720 | 73.799 |
| Radeon, elsewhere | 896 | 36.872 | 29.221 | 18.284 | 35.343 | 7.657 |

The last column uses adjacent samples within each run, excluding index
zero. It includes other submissions and CPU work, so it cannot measure
idle time. Outside these positions Pearson correlation of Record with
the preceding main GPU duration is 0.969 on Duo and 0.985 on Radeon
(894 pairs each). The upload positions come from a different GPU.
Direct per-frame upload counters are absent in these runs.

## Interpretation and priority

1. **Separate queue waits from CPU work.** In `src/rendering`,
   `gpu_device_drawing_vulkan.go` calls `hiddenMaterials` before descriptor
   writes. `material_visibility_vulkan.go` submits two depth phases.
   `endSingleTimeCommandsImpl` in `gpu_device_vulkan.go` waits on the same
   graphics queue before reading queries and freeing hidden images.
   DepthSun's hold12 availability check retains that fence. The earlier
   [Duo controls](DUO_BASELINE.md) measured 3.00 ms visibility GPU work
   versus 111.47 ms inclusive CPU time. Time submission, fence wait,
   readback and CPU processing separately. Any overlap must preserve
   current-frame visibility, shadow references and image lifetime.
2. **Trace the eight positions.** Measure asset read, PNG decode,
   texture setup and transfer waits inside `material_stream_vulkan.go`.
   Test bounded decode ahead of demand only after attribution. Retain
   current-frame fallback, the 256 MiB hidden-image reserve and memory
   guard. Full residency on mobile is unverified.
3. **Keep geometry and bandwidth separate.** The earlier Duo control
   submitted 191,414 opaque triangles on average. Reducing coverage and
   triangle count together cannot isolate geometry. Measure attachment
   stores, texture traffic and primitive counts separately. Neither
   CPU waits nor elapsed GPU time establish memory bandwidth saturation.
4. **Low has an additional synchronization point.** Across 50 shifts,
   refits and rebuilds, wall time averages 1656.515 ms versus 1066.865
   elsewhere. Preparation averages 1623.300 ms inclusive, but the timed
   BVH step averages 2.695 ms. `surface_patches_vulkan.go` waits for
   device idle before reusing the mapped block. Separate that wait,
   history migration, grid packing and allocation. Reported upload is
   128.105 MB per change, 3.203 GB per run including ordinary updates.
   These count logical bytes, with no physical traffic measurement.

## Reproduction

Read `Samples` in `report.json` from `.cache/scgi/renderer14/off-red-measure-renderer14{,w}`,
`.cache/scgi/renderer4/on-red-measure-renderer4{,w}` and
`D:/KaijuSCGI-Scratch-261226-1615/rad13/off-measure-DepthSun{1,2}`.
Use `IntervalNS`, `GPUNS`, `OpaqueNS`, `PatchesNS`, `CPU.Record` and
`CPU.Fence` divided by one million. For the reserve cohort subtract 50
from the timed frame IDs in `.cache/scgi/independent-renderer3/trace.txt`
under raster-check. Low change frames have nonzero `PatchHistoryCopies`,
`PatchRefits` or `PatchRebuilt` in `Stats`. No intervention or new run.
