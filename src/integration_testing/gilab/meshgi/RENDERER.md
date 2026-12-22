# Experiments 21–26 Vulkan fixture

Run from the root of a Kaiju checkout on Windows with Go, Vulkan and
`glslc` on PATH. The launcher builds the native debug integration test.
It reads Nocturne.glb directly and constructs an in-memory test scene.
It does not load or save an editor project.

```powershell
.\tools\gi-mesh.cmd
.\tools\gi-mesh.cmd -persistent
.\tools\gi-mesh.cmd -energy
.\tools\gi-mesh.cmd -differential
.\tools\gi-mesh.cmd -selective
.\tools\gi-mesh.cmd -indexed
.\tools\gi-mesh.cmd "$env:TEMP\kaiju-gi-21\captures"
.\tools\gi-mesh.cmd -persistent "$env:TEMP\kaiju-gi-22\captures"
.\tools\gi-mesh.cmd -energy "$env:TEMP\kaiju-gi-23\captures"
.\tools\gi-mesh.cmd -differential "$env:TEMP\kaiju-gi-24\captures"
.\tools\gi-mesh.cmd -selective "$env:TEMP\kaiju-gi-25\captures"
.\tools\gi-mesh.cmd -indexed "$env:TEMP\kaiju-gi-26\captures"
```

The default uses Experiment 21. Pass `-persistent` first for Experiment 22,
`-energy` for Experiment 23, `-differential` for Experiment 24,
`-selective` for Experiment 25 or `-indexed` for Experiment 26.
All six use the same fine grid. Experiments
22–26 also upload a persistent layer at its own spacing in the same
texture. Experiment 22 checks camera
detail first. Experiments 23–26 check the finer grid first, preferring
camera detail on a tie.
The shader falls back only if the first lookup has zero weight, so a
covered dark surface stays dark. The `persistent`, `energy`, `differential`,
`selective` and `indexed` CSV columns record the selected solver.
`light_discovery` counts extra light-origin probes.

Without an output directory, the camera sweeps through the gallery.
Use **1** for direct only, **2** for combined lighting, **3** for indirect
only and **Space** to pause the camera. Indirect lighting continues to
converge in the two GI modes.

With an output directory, the fixture runs four 96-frame blocks in
direct, combined, combined, direct order. Each block follows the same
moving camera path after 32 warm-up frames. The solver stays allocated
and can reuse previous samples. Direct mode skips the solver, packing,
upload and fragment lookup. The static gallery and the point light's six
384 × 384 shadow faces are shared by both paths. Import, BVH construction,
CPU shadow tracing and shader compilation occur before measurement.
Moving a light or object would require updating the shadow map.

- `frames.csv` contains the raw intervals, GPU timestamps, CPU solver time,
  sample packing time, render-thread upload submission time, counts and
  clipping diagnostics. Frame time includes presentation and a queue
  drain at the end of each block. GPU timestamps cover renderer work.
  CPU submission includes waiting for the render thread and copying the
  table. CPU and GPU durations can overlap.
- For E24–26, `transfer_regions` records populated regions each frame.
  `changed_sources` counts source regions with a direct lighting change.
  `transfer_edges` counts propagation visits across all bounces,
  `corrected` counts receivers processed for correction and `rebuilt`
  counts graph rebuilds. The headless `gimeshbench` driver reports
  mean regions and totals for the other four counters per timed phase.
  Stationary lighting can retain regions without triggering propagation.
- E25 and E26 record `retained_links` and `invalidated_links` during geometry
  repair. Both are zero in this fixed scene. During propagation,
  `pruned` counts skipped source lists, `scanned_links` counts links
  visited and `affected_jobs` counts corrected samples. The headless
  driver sums each counter over the timed phase. Use its moving light
  phase for propagation and the rigid motion tests for invalidation.
- E26 adds a spatial dependency index. The `index_bytes` column measures
  the storage already included in the headless lighting byte count.
  During a single geometry refit, `ray_slots` counts live fine rays on
  surviving samples and `ray_checks` counts those individually tested.
  `camera_checks` records camera rays traced and `index_fallbacks` counts
  fallback events. The headless driver reports peak index bytes and sums
  the other counters. The Vulkan orbit has fixed geometry. Use the
  moving-instance tests to measure fine-ray rejection.
- `direct.png`, `combined.png` and `indirect.png` use identical framing,
  exposure and frozen samples after a separate 32-frame settle period.
  The run compares indirect readback with CPU lookup at pixel centers
  eight pixels apart, skipping rays that miss the scene. This checks
  transfer and interpolation. The log reports the number of CPU lookups
  with coverage and compares pixels lit above 8 in any 8-bit channel.
  A covered sample can be dark. `cpu_tone_luma` and `gpu_tone_luma` are
  mean Rec. 709 luminances after the fixed exposure and tone curve,
  before gamma encoding. GPU values come from undoing gamma on the
  8-bit readback. Both paths share a solver, so agreement cannot
  establish physical accuracy or energy conservation.
- The fragment shader queries four neighboring cells, using instance,
  oriented normal axis, normal agreement and plane distance to reject
  unrelated surfaces. Each entry uses four linear RGBA8 texels. At 768
  pages, the complete upload is 512 KiB per updated frame. The table uses
  signed 16-bit cell coordinates and 32 probes. Experiment 21 supports
  up to 8,192 instances. Experiments 22–26 reserve one bit of the
  instance and side tag for layer identity and support up to 4,096
  instances. Out-of-range keys and failed insertions count as drops.
- Experiments 21 and 22 use the original square-root encoding for
  reflected indirect light, clamped at 4. Experiments 23–26 upload
  incident irradiance divided by π and apply the fragment's diffuse albedo
  after interpolation. Signed changes stay internal to the E24–26 solvers.
  A shared four-bit exponent scales three eight-bit
  RGB channels by 2⁻¹⁰ through 2⁵, clamping at 32. Clipped channels are
  counted separately. The exponent shares two bytes with two six-bit
  normal slopes. The cell key already identifies the dominant axis and
  sign. The CPU and shader fold the upper 16 hash bits into the lower
  half before reducing the result to the table size. This keeps the
  layer tag in the starting slot calculation even on small tables.
  Several patches may share a key. The shader takes the first
  compatible patch in upload order. Quantization and differences in
  traversal order when several patches qualify can affect readback.

The fixture batches one fixed gallery into a static draw. It tests camera
motion, CPU transport, upload and per-fragment shading. It does not measure
GPU scene streaming, dynamic shadow updates or the cost of a game frame.
