# Radeon #19 DepthSun pass review

Independent read-only review, 2026-12-26. No builds, hardware runs or interventions. Retain the [verified build and attempt history](DUO_RENDERER.md).

## Where the time goes

Recomputed from `D:/KaijuSCGI-Scratch-261226-1615/rad13/off-measure-DepthSun7/report.json`, native 1920×1080 Shared red GI off. Means in ms from IntervalNS, GPUNS and pass durations. Sum light_offscreen durations per frame, including zeros.

| Frames | Wall | GPU | Opaque | Shadows | Transparent | Combine | Blit |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| All 456 | 39.79 | 30.06 | 18.78 | 5.39 | 0.20 | 4.76 | 0.88 |
| First 96 | 60.03 | 42.52 | 24.42 | 11.91 | 0.46 | 4.79 | 0.85 |
| Last 360 | 34.39 | 26.74 | 17.27 | 3.65 | 0.13 | 4.75 | 0.88 |
| 289 without shadow draws | 33.61 | 23.71 | 17.86 | 0 | 0.15 | 4.75 | 0.88 |

Even frames without shadow draws exceed 16.67 ms in opaque alone on average. CPU wait removal alone cannot reach 60 FPS. The 9.72 ms wall/GPU difference includes possible overlap and work outside pass timestamps. Attribute it with a timeline.

## Priorities for matched tests

1. **Measure repeated geometry first.** Follow `rad13/DepthSun/overlay.json`. In `accounting/hold12/timed/C/material_visibility_vulkan.go` eligible solids fill private depth then repeat for occlusion queries before a fence. Visible solids can then draw twice more in `DepthSun/gpu_device_drawing_vulkan.go`. The biased conservative prepass and strict LESS shading share one render pass. Private LEQUAL visibility excludes cutouts and cannot substitute for main depth. Timestamp both private phases, fence wait, descriptor updates, main depth and shading separately. Count executed draws and triangles per phase. Check buffer ownership across submissions before sharing CPU preparation.
2. **Isolate normal writes.** Opaque color, position and normal total 66.36 MB per full write at 1080p before depth, including 16.59 MB for normal. Compression and overdraw leave actual traffic unknown. Shared disables contact, skylight and screen GI. Prove zero normal consumers each frame, including debug, post, temporal, other views and readback. Keep valid descriptors and fall back on any uncertainty. First test location 2 write mask zero in a separate eligible shading pipeline after original eligibility checks. Verify independent blend support. Preserve CLEAR/STORE and check prepass and selection counters. `selection_clear.go` requires all four stores and `opaque_depth_vulkan.go` requires original full masks. A later normal-only store exception needs its own proof.
3. **Trace composition destinations.** Keep position and flags for occupancy and atmosphere, color and depth for transparency. Transparent already skips separate combine. Count actual swapchain draws and fitted blits. Consider suppressing destination reads only with proven full coverage, alpha one and matching formats. Transient transparency stores have low priority.

Compare separate diagnostics against #19 on identical motion, all 456 poses, exact pixels, unchanged visibility and shadows. Repeat uninstrumented timings and check live fallback transitions before acceptance.
