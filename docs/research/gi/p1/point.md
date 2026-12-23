# Direct point shadow trial

**Scope.** A disposable Gallery build tests one shadow-casting point light on the same 276 fixed, opaque triangles with GI off and with live GI. Both settings use the same depth image, original vertex positions and one Studio fragment sampler at binding 14. This leaves the saved project, shipped renderer and old [relaxed control](relaxed.md) intact.

## Why the lamp needed its own check

The [Gallery](../../../../tools/gi-production/stage.lua) requests shadows. The regular [light record](../../../../src/rendering/light.go) starts with shadow index −1. Only the first eligible directional caster [gets a raster index](../../../../src/rendering/global_shader_data.go). The [Vulkan descriptor writer](../../../../src/rendering/gpu_device_drawing_vulkan.go) binds fallback cubes. The [PBR function](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_lighting.glsl) returns full visibility at −1. Hardware [ray receiver variants](../../../../src/rendering/ray_effects_vulkan.go) cover three native PBR shaders. They omit this Studio graph. Separate donor-to-light queries in GI cannot shadow the receiver's direct light.

## Fixed geometry diagnostic

[RasterPointShadow](../../../../tools/gi-production/testdata/point_shadow.go.txt) clips two-sided triangles to six perspective faces, fills convex scanlines and interpolates inverse axial depth. At a projected distance z the raw linear RGB bytes hold the nearest 24-bit integer to 16,777,215 / (64z), least significant byte first. The atlas measures 768 × 512 texels and has no mipmaps. Zero means clear. The axial near plane clips at 1/64 m. A code step costs approximately 0.38 mm at 10 m and 9.54 mm at 50 m. A single nearest texel covers about 7.8 cm at 10 m.

The [publication script](../../../../tools/gi-production/point.py) captures the fixed geometry for both modes. It checks the selected lamp's shadow flag and updates on changes to the captured scene, bound image, active status or active lamp position. The transfer recorder consumes the queued image on the same frame. The isolated cache allows only one view and one active point light. A zero-intensity or non-shadowing lamp clears the image. Unrelated shared renderer code stays unchanged.

[Tests](../../../../tools/gi-production/testdata/point_shadow_test.go.txt) compare every face texel, including seams, against direct ray-triangle intersections on an asymmetric room with an oblique occluder. All 393,216 entries matched within one code. Reversing depth order, opening and reclosing a wall, clipping at the near plane, clearing and rejecting invalid inputs passed. The real Gallery at ticks 0, 45, 101 and 135 matched within one code across 64,896 additional texels sampled every five pixels.

The CPU raster alone averaged **4.663 ms** with a 7.000 ms P95 over 720 changing poses on a shared Windows Ryzen 9 5950X. No heap allocations occurred inside those calls. The desktop cache reported 1,586,208 CPU bytes, 1,572,864 bytes of GPU image payload and 1,572,864 bytes transferred per changed shadow image. Three shared transfer slots retained 6,291,456 bytes in total. Count those slots once. Shared GI already includes them in its GPUBytes value. The cache ledger excludes the shared source meshes and material data, setup scratch, allocator overhead and driver memory. This comparison isolates a costly baseline correction. It cannot establish the GI timing targets.

## Why the first projection failed

The first [shadow comparison](point-first.png) used the perturbed material normal and limited plane correction to 6 cm. On oblique surfaces the center of a shadow texel can be much farther from the lamp than the fragment. The shader darkened strips of the west wall although its direct path was clear. Correcting the receiver uses the unperturbed interpolated normal of each flat face. The [shader](../../../../tools/gi-production/testdata/point_shadow.glsl.txt) compares the light-space plane at the sampled texel center, with one code and 0.5 mm of margin. The projected ray offset is bounded by √2 / 256. For an absolute normal projection of at least 1/16 the maximum axial displacement is under 9%. At grazing angles it falls back to a bounded one-texel bias. Sloped or smooth geometry beyond these planar test surfaces remains unverified.

## Matched desktop captures

[Unshadowed](point-plain.png) · [Initial projection](point-first.png) · [Corrected shadow](point-corrected.png) · [Corrected shadow and bounce](point-shared.png) · [Remaining contact error](point-contact.png)

Each build saved 363 consecutive 1280 × 720 frames per arm. For frames 11, 46 and 101, cast one camera ray through pixel (2,2) of every 4 × 4 block and test the front-facing hit's direct path to the lamp against the [independent double-precision boxes](../../../../tools/gi-production/verify/truth/reference.go). Compare the two GI-disabled frames. A darkened sample fell by at least two display codes in any color channel. This detects a visible response and includes disagreement at subpixel edges. No sample brightened by two codes.

| Frame | Clear samples | Darkened first | Darkened corrected | Blocked samples | Darkened corrected |
|---|---:|---:|---:|---:|---:|
| 11 | 52,727 | 1,328 | 167 | 4,439 | 4,283 |
| 46 | 51,731 | 1,699 | 469 | 4,904 | 4,782 |
| 101 | 46,260 | 683 | 243 | 9,257 | 9,000 |

On the west wall, the first shader darkened 2,585 of 9,653 unblocked samples. The corrected shader darkened 319. **All 319 have an obstructed path at the center of their nearest shadow texel.** Finite resolution still produces a visible strip along the wall and pier and jagged edges under the bench. The correction removes the broad self-shadow stripes. Across all three poses 18,065 of 18,600 obstructed samples darkened. This is a diagnostic with residual leakage and aliasing. Retire the CPU raster for production timing comparisons.

At tick 60, both shadowed arms reported 60 updates, 276 captured faces and an active lamp. The shared arm reported 6,228 sites, 10,026 donors, 59 early solves and zero recomputations. Across blackout frames 325–360 the corrected shadow-only arm differed from plain off by one code at 12 pixels in total. The corrected shared arm matched plain off exactly. Both first-build arms matched plain off exactly. Readback sessions provide no display timing evidence.

## Reproduction

Use the same prerequisites as the [compact trial](compact.md#reproduction), including the existing placeholder atlas for the initial cook. Publication removes the embed and uses live data. The isolated editor validated the initial project and the saved Gallery, with 25 entities, four components, five editable materials out of five and no issues on both builds. Validation reported source round trips for Gunmetal and Gallery. Existing graph and component source were reused unchanged. This check did not repeat interactive edits or an editor Play comparison.

```powershell
python -B tools/gi-production/filtered.py engine --point
python -B tools/gi-production/author.py .cache/gi-point2-display/probe.exe .cache/gi-point2-game
python -B tools/gi-production/filtered.py gameplay --point
python -B tools/gi-production/desktop.py live --engine .cache/gi-point2-display --project .cache/gi-point2-game --build-only
python -B tools/gi-production/publish.py .cache/gi-point2 --point --stream --overlap
New-Item -ItemType Directory .cache/point-replay
tar -xzf docs/research/gi/p1/point-replay.tar.gz -C .cache/point-replay
python -B .cache/point-replay/capture.py
python -B .cache/point-replay/replay.py .cache/gi-point2-captures
```

The [evidence archive](point-replay.tar.gz) includes the original failed projection's patches, capture logs, comparison harness and CPU benchmark. Run from fresh output directories. The runner selects `AFTERLIGHT_RECEIVER=published`, `AFTERLIGHT_ROUTE=tour`, and the three combinations of `AFTERLIGHT_POINT_SHADOWS` and `AFTERLIGHT_MODE` shown by the links above. Use `off` and `off`, `on` and `off`, then `on` and `shared`. The first desktop game.dat SHA-256 was `972dc64de506cfee40f8c11e5984b18013ea2e20edb7a6dface317f25ce6e864`. The corrected archive was `e7dec6dc8e004ed097345bfea26c577c776200dd372d5771d6b63664630521f6`. A fresh authoring run produces new IDs.
