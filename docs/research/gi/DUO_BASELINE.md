# Surface Duo 2 GI-off baseline

Measured on 2026-12-26 UTC after local commit `52cb5faeefc77d564745ff3308397b9eb476d51c`.
The 1080p Bistro subsection is primarily limited by **fragment shading**.
Scene density contributes through coverage, material choice, visibility
and streaming. A triangle budget alone would miss most of the cost.

## What to change first

1. Profile and simplify the directional shadow visibility and direct-light
   path for the same lighting. The visibility calculation is much more
   expensive in this scene than drawing the shadow maps. Use the
   light-switch and moving-door frames to check penumbra and response.
2. Specialize the GI-off pipeline to exclude unused receiver code, subject
   to pixel and runtime switching checks. This is a useful baseline
   improvement with limited applicability to a GI-on player.
3. Investigate the combine pass and streaming stalls as separate costs.
   Test moving decode and transfer out of the synchronous render path
   with a bounded residency policy. Keep the memory guard. Quantify any
   cost in RAM before retaining more mips or changing eviction.
4. Keep the original objects and route for acceptance. Profile mesh
   simplification by projected coverage and material in a separate
   experiment if needed. Thinning is a poor substitute for equivalent
   content with fewer vertices.

## Measurement design

Surface Duo 2, Adreno 660 Vulkan, native 1920×1080 raster and output,
Shared 702-model selection, red variant, same 48 warmup and 456 timed
intervals. Direct lighting, shadow cache and scene edits are unchanged
in the reference. All GI updates and patch durations were zero.
The timing player did no readback or capture encoding in measured frames.
See [build and control instructions](../../../tools/scgi-quality/BASELINE.md).
All comparisons use the original game archive. Isolated source overlays
change the requested diagnostic only. Diagnostic images with omitted
work are not benchmark results. FPS is completed-frame throughput, not
a measure of display refresh.

Each run was matched by pose, input, lighting, resolution and scene edits against the uninstrumented M6l GI-off route.
Every nonempty arm recorded the same candidate, hidden and submitted
input counts before the diagnostic draw changes, and the same number
of image loads and source texels at each index. No indirect or alternate
opaque draws were counted. GPU scopes can overlap. In particular, the
separate visibility submission completes before the main submission.
Frame percentiles are inclusive. Pass times below are arithmetic means
to allow comparison over the full route.

| Control | FPS | Frame median / p95 (ms) | Mean frame (ms) | Opaque (ms) | Main GPU (ms) | Late at 30 Hz |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Reference 1 | 6.53 | 126.11 / 297.78 | 153.10 | 100.94 | 126.63 | 456 |
| Warm reference 2 | 6.53 | 125.34 / 293.44 | 153.12 | 101.01 | 126.55 | 456 |
| Shader-suite reference 3 | 6.47 | 125.82 / 303.40 | 154.52 | 101.06 | 126.65 | 456 |
| Thin after visibility | 12.04 | 63.66 / 211.52 | 83.08 | 31.63 | 57.18 | 456 |
| One-pixel scissor | 18.10 | 36.53 / 187.41 | 55.25 | 1.71 | 29.79 | 254 |
| Quarter-area scissor | 13.21 | 56.48 / 196.39 | 75.72 | 25.90 | 51.06 | 456 |
| Omit opaque draws | 18.77 | 34.50 / 198.56 | 53.29 | 0.92 | 27.44 | 239 |
| Constant solid shader | 17.48 | 41.62 / 171.94 | 57.20 | 7.78 | 33.29 | 282 |
| Constant solid and masked | 18.83 | 37.19 / 170.88 | 53.12 | 2.39 | 28.94 | 258 |
| Reverse outer batches | 6.41 | 128.19 / 295.95 | 155.95 | 103.25 | 128.98 | 456 |
| Omit shadow draws | 6.86 | 120.05 / 277.26 | 145.72 | 99.84 | 117.67 | 456 |
| Omit combine draw | 7.35 | 109.07 / 276.84 | 136.04 | 101.04 | 109.70 | 456 |
| Empty scene lists | 165.58 | 6.01 / 6.99 | 6.04 | 0.94 | 5.83 | 0 |
| No receiver 1 | 7.16 | 114.21 / 275.33 | 139.64 | 87.82 | 113.53 | 456 |
| No receiver 2 | 7.11 | 114.27 / 283.75 | 140.71 | 87.77 | 113.41 | 456 |
| Full light visibility | 9.26 | 85.96 / 231.45 | 108.03 | 56.66 | 82.12 | 456 |
| Full visibility, no receiver | 10.52 | 73.61 / 220.79 | 95.07 | 42.86 | 68.35 | 456 |
| Skip light accumulation | 13.92 | 54.63 / 193.62 | 71.86 | 21.85 | 47.29 | 456 |
| Skip lights and receiver | 15.70 | 46.61 / 189.88 | 63.69 | 12.69 | 38.38 | 405 |

## Why the renderer matters

- **Geometry and visibility.** The two-pass occlusion query examines
  298,444 candidate triangles per phase on average. It hides 113,444.
  The resulting opaque stream, including cutouts, averages 191,414
  triangles across 81.8 calls. Visibility takes 3.00 ms GPU time.
  A 111.47 ms CPU interval around that work includes waiting for
  earlier submissions. It falls to 17.61 ms when opaque calls are
  suppressed without changing candidate work. Adding this interval to
  main GPU time double counts a substantial wait.
- **Coverage.** Retaining 66,975 triangles on average reduced opaque
  time to 31.63 ms. The omitted meshes also remove covered pixels.
  Keeping all candidates and drawing just the central quarter gave
  25.90 ms. The one-pixel control measured 1.71 ms versus 0.92 ms
  with no opaque calls. A tight scissor can also reduce binning work.
  None of those differences is a pure vertex-processing estimate.
- **Material cost at full geometry.** Keeping all draws, vertices and
  cutouts but shading the solid meshes with a constant reduced opaque
  time by 93.16 ms on average. This includes changes in texture reads,
  register pressure, branches, output compressibility and lighting.
  Replacing the masked shader too drops discard and changes coverage.
  Reversing the outer batch order helped 316 poses but made the mean
  2.31 ms worse. This tests sensitivity to ordering, without directly
  measuring fragment overdraw.
- **Lighting.** Keeping all shadow draws and forcing light visibility
  to one reduced the opaque mean to 56.66 ms. Skipping shadow-map
  draws with the normal fragment program left 99.84 ms. The first
  experiment also changes early exits, lighting values and shader
  compilation. Its difference is not an isolated texture fetch cost.
  Removing light accumulation includes the visibility work. These
  savings cannot be added. The production GI-off shader still includes
  a runtime receiver branch even though the game submits no GI work.
- **Streaming.** Base 1 loaded 166 images, 174,063,616 base-level texels
  across 51 frames. These averaged 320.9 ms wall time including
  160.2 ms of image work, 146.9 ms reading and decoding and 13.3 ms
  setting up textures. All 40 frames of 250 ms or more loaded images.
  The remaining 405 frames averaged 132.0 ms, so eliminating those
  spikes would leave a substantial sustained problem. Correlation with
  changing views precludes assigning the entire difference to decode.
- **Composition.** Omitting the combine draw saves about 17 ms on the
  original route. With empty scene draws the combine pass itself drops
  to 4.55 ms. The empty control also avoids visibility and texture
  work, and retains the game updates. It cannot represent a populated
  Bistro camera.

## Evidence

The 19 runs contain 8,664 timed frames. All three reference routes
missed the 30 FPS and 60 FPS budgets on every interval. The second
shader suite's 101.06 ms opaque mean fell to 87.82 and 87.77 ms without
the GI receiver. All 456 raw camera readbacks in a separate no-receiver
replay matched the original GI-off control exactly. This verifies the
tested route only. No change was made to production shader selection
or switching. Removing the receiver saved only 9.16 ms without light
accumulation, evidence that the costs interact.

Reproduction and independent checks are under the local
`.cache/scgi` directory. Run the scripts from the repository root.

| Input | SHA-256 |
| --- | --- |
| Unchanged game.dat | `e361e81b1531d56388a574ff32efb08353d4c4c9dfb9b85072a5cc17bee10685` |
| First diagnostic APK | `6970117ec18a6a23f4faab99a781b185e2e5f082a23a1b99f4cad34f93aa4d51` |
| Second diagnostic APK | `49a7936c79c2ff7e02aaf7e003aece50b7ea6d087e066aec38bb6a409a4dbc81` |

- `duo-low6l/off-red-measure-low6l` and `off-red-capture-low6l` are the
  unchanged timing and motion references. The controller logs,
  guarded scripts, signed APKs, JSON reports and per-frame cost tables
  are in `duo-offp1` and `duo-offp2`. Temporary overlays are in
  `duop1-src` and `duop2-src`. `off-emit` has the original shader check.
- [Table reproduction](../../../tools/scgi-quality/BASELINE.md#reproducing-the-investigation-table)
  checks all 19 controls and generates the table from the measured runs.
  `independent-off/verify.py` and `independent-off/second.py` independently
  verify timings, controls and workload. See `independent-off/audit.md`
  and `independent-off/second.md`. The second review excludes pixels.
  The separate readback checks are in `duo-offp2` beside
  `off-red-capture-nosurface1`. `off-evidence.sha256` pins the files.
- `off-preflight.json` and `off-postflight.json` check the unchanged saved
  project. The earlier editor, Studio and Play evidence is in
  `ReviewQuality/status.md`. This investigation did not edit content.
- The RAM guard recorded 154 readings with a minimum of 962,372 kB.
  The research package was restored to its exact prior APK with
  interactive configuration. No reboot, security changes or unlocking.
  See `duo-offp2/restored.log`.
