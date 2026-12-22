# Experiments 21 and 22 Vulkan fixture

Run from the root of a Kaiju checkout on Windows with Go, Vulkan and
`glslc` on PATH. The launcher builds the native debug integration test.
It reads Nocturne.glb directly and constructs an in-memory test scene.
It does not load or save an editor project.

```powershell
.\tools\gi-mesh.cmd
.\tools\gi-mesh.cmd -persistent
.\tools\gi-mesh.cmd "$env:TEMP\kaiju-gi-21\captures"
.\tools\gi-mesh.cmd -persistent "$env:TEMP\kaiju-gi-22\captures"
```

The default uses Experiment 21. Pass `-persistent` first to run Experiment 22.
Both use the same shader and fine grid. Experiment 22 also uploads the
coarse fallback layer at its own spacing in the same texture. The shader
falls back only if the fine lookup has zero weight, so a covered dark
surface stays dark.
The `persistent` CSV column records the selected solver.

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
- `direct.png`, `combined.png` and `indirect.png` use identical framing,
  exposure and frozen samples after a separate 32-frame settle period.
  The run compares indirect readback with CPU lookup at pixel centers
  eight pixels apart, skipping rays that miss the scene. This checks
  transfer and interpolation. The log reports the number of CPU lookups
  with coverage and compares pixels lit above 8 in any 8-bit channel.
  A covered sample can be dark. Both paths share a solver, so agreement
  cannot establish physical accuracy.
- The fragment shader queries four neighboring cells, using instance,
  oriented normal axis, normal agreement and plane distance to reject
  unrelated surfaces. Each entry uses four linear RGBA8 texels. At 768
  pages, the complete upload is 512 KiB per updated frame. The table uses
  signed 16-bit cell coordinates and 32 probes. Experiment 21 supports
  up to 8,192 instances. Experiment 22 reserves one bit of the instance
  and side tag for layer identity and supports up to 4,096 instances.
  Out-of-range keys and failed insertions count as drops. Indirect channels
  above 4 are clamped before square-root encoding and counted separately.

The fixture batches one fixed gallery into a static draw. It tests camera
motion, CPU transport, upload and per-fragment shading. It does not measure
GPU scene streaming, dynamic shadow updates or the cost of a game frame.
