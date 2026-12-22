# GI laboratory

The laboratory lets you pick a surface in a 3D cutaway and see how light
reaches it. It runs inside Kaiju's debug integration runner. **1 Graph**
solves a fixed set of paths on demand. **2 Cache** traces fresh samples
every update. Both run on the CPU and use the same independent path tracer.
The analytic test fixtures have no project dependencies and use no saved
stages or material assets. Running the lab leaves game lighting unchanged.

**Generation one is frozen at 17 Visibility.** Select it in the lab
or use `gimeasure -v1`. See [Experiment 20](#experiment-20--simplified-reconstruction-and-the-generation-one-freeze)
for the comparison, regression test and reasons for choosing it.

[Experiment 21](gi_mesh_experiment.md) tests real triangle meshes, bounded
lighting storage, moving instances and a Vulkan gallery against frozen v1.
Run `tools\gi-mesh.cmd` for the separate mesh fixture.

[Experiment 22](gi_persistent_experiment.md) protects light-supplying
surfaces from camera eviction. It includes desktop and Android comparisons.
Use `tools\gi-mesh.cmd -persistent` to view the two-level cache.

[Experiment 23](gi_energy_experiment.md) tracks reflectance at each ray
hit and measures how much light survives each bounce. Run
`tools\gi-mesh.cmd -energy` for the gallery or use the
[Android benchmark](../../tools/gi-mesh-android.md) for CPU measurements.

[Experiment 24](gi_differential_experiment.md) learns which surfaces
exchange light and propagates signed changes through those links. Run
`tools\gi-mesh.cmd -differential` for the fixed-light gallery. Use the
matched motion and correction tests in the report to see the effect of
moving lights and shutters.

[Experiment 25](gi_selective_experiment.md) retains unaffected lighting
links when a mesh moves and limits propagation to significant changes.
Use `tools\gi-mesh.cmd -selective` for the gallery. The report includes
a moving reflector test and profiles of repeated geometry changes.

[Experiment 26](gi_indexed_experiment.md) groups cached rays by direction
and updates camera and shadow visibility only where a moved mesh can
affect them. Run `tools\gi-mesh.cmd -indexed` for the fixed-light gallery.
Use the motion benchmarks in the report to measure the savings.

## Launch

On Windows, double-click `tools\gi-lab.cmd` to build and launch Experiment 2.
Click **3 Adaptive** to try the new sampling and history controls.
Choose **5 Spatial** to share hidden lighting and vary the refresh rate
across each surface. It includes adaptive sampling.
Choose **6 Predictive** and **Sweep** to relight stored paths as the lamp moves.
Choose **7 Selective** to let each tile decide when to trace fresh directions.
Choose **8 Direct** to skip lamp samples that cannot supply light.
Choose **9 Pipeline** and **CPU profile** in Measure to compare time across six stages.
Choose **Hold** to test steady lighting or **11 Events → Sweep → Rate** to see notifications.
Use **12 Ranked → Sweep → Rate** and **Uniform** to compare where fresh rays go.
Choose **13 Temporal → Sweep → Rate** to see which cached paths gained or lost light.
Switch to **Speed** for the simpler motion response.
Choose **14 Confidence → Shutter → Rate** to see how much each tile
trusts its prediction while a moving screen blocks the light.
Choose **15 Localized → Flashlight → Shutter → Rate** to see which
parts of the room are predicted to brighten or darken together.
Choose **16 Guided → Flashlight → Shutter → Rate** to see where
two sets of surface samples agree on the lighting change.
Choose **17 Visibility → Flashlight → Shutter → Rate** to see
which cached paths the moving shutter blocks or reopens.
Choose **18 Correction → Flashlight → Shutter → Rate** to see which
of those paths receive local repairs for later bounces.
Choose **19 Recovery → Flashlight → Sweep**. Pause the sweep, turn
Sweep off, click Step and select Rate to see how history is refreshed.
Choose **20 Simplified → Flashlight → Shutter → Rate** to compare a
lighter reconstruction using regional direct light and paired samples.
Click **2.5 Measure** at the bottom right of the scene for the experiments
below, or **1 Graph** for the original walkthrough. The
launcher uses a separate executable so it leaves your editor build intact.
To run manually from the checkout root, build the debug executable once.
Use the last command alone to reopen the lab.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-lab.exe ./
Pop-Location
.\kaiju-gi-lab.exe -integrationtest=gi-surface
```

On Linux and macOS, omit `.exe`. Use `-integrationtest=gi-lab` to open
Experiment 1 directly.
Press **S** to save the complete 1280 × 720 lab frame to a timestamped PNG
in the working directory outside flight. **Esc** releases flight or closes
the window when the cursor is free.

## Fly around the room

Hold the right mouse button over the scene and move the mouse to look
around. While holding it, use **WASD** to fly, **Q** to descend and **E**
to climb. Hold **Shift** for speed or **Ctrl** for fine adjustments.
The wheel moves forward or back. Release the button to pick another patch.

Press **F** or click **Focus** to face the selected patch up close.
**R** or **Reset** returns to the last preset view. The camera can pass
through walls and objects, so you can also inspect the room from outside.
Use reset if you fly out of sight of the room.

During motion the lab previews the patch solution at half resolution on
each axis. It restores full resolution and per-pixel direct shadows after
you stop. The path tracer restarts for the new viewpoint when needed.
Camera changes leave the patch selection, sampled rays and lighting intact.

## Experiment 2.5 · Measurements and stress tests

From **2 Cache**, open **2.5 Measure**. The tests run in a separate copy
of the lab with fixed cameras, 20 cm patches, five diffuse bounces and
standard paint. Selecting tiles has no influence on allocation. Click
**Pause** and **Step** to inspect any batch. **Back to lab** restores
the live experiment. The plot advances by solver updates, independent of
window frame rate. Each case stops automatically.

- **Convergence** starts cold and plots the indirect RGB error for 96
  updates. Click the current scene to cycle through seven fixtures. After
  a run, click the ray count to keep its curve in blue and compare the
  next budget in green. The six budgets are 1, 2, 4, 8, 16 and 32.
- **Light switch** shows only bounced light in Two rooms. After 128
  warmup updates the lamp turns off for 320 updates and on for 320 more.
  Fixed sampling leaves history intact at the stationary filter rate.
  It tests persistence without the live Sweep shortcut. The plot shows
  mean indirect luminance. The thresholds show the first update after
  each switch reaching 50%, 90% and 99% of the change. The lit baseline
  averages the final 16 warmup updates. Off progress is one minus the
  fraction of this baseline remaining. On progress is the fraction restored.
  Noise can cause a crossing before the signal settles. A dash means
  the threshold has not been reached.
- **Replay** advances through five shots of 24 updates each. It starts
  in the right view, cuts left, moves the lamp, closes the door from
  the right view and reopens it. Camera cuts preserve lighting. Lamp
  changes preserve all history in fixed mode. Door changes rebuild
  geometry and start cold. The CSV also
  runs the original 192-ray graph at identical poses and probe positions.
- **Scaling** packs 1, 16, 64, 144 or 256 columns into the Cornell room
  for 96 updates. Click the column count to change density. Watch for
  skipped requests at the 8,192-slot limit. Geometry and occlusion change
  together, so error need not increase monotonically. This stresses
  capacity within a room. Large-world streaming is untested.

### Reading the maps

**Lighting** uses interpolated patch light, including patch shadows except
during Light switch. **Uncertainty** is the weighted standard deviation
of each tile's fresh indirect luminance. The new sample weight starts
at one and decreases to 1/32. A changing light can raise variation too.
**Ray share** shows the largest ray contribution divided by the receiving
tile's total fresh indirect luminance. Select any tile to see each ray's
fraction in the inspector. **Donors** sums contributions by the surface
each ray actually hit, including off-screen donors. This measures influence
on sampled receivers, without weighting by physical area or pixel count.
The heatmaps use a square-root display scale. Uncertainty and Donors
rescale to the current maximum shown in the legend.

### Export and compare

From `src`, run the following command for all 5,400 rows. For a smaller
run replace `all` with `convergence`, `response`, `replay` or `scaling`.
The last three use four rays per tile in the automated suite.

```powershell
go run ./integration_testing/gilab/cmd/gimeasure -suite all | Set-Content -Encoding ascii gi-study.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -adaptive | Set-Content -Encoding ascii gi-adaptive.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -spatial | Set-Content -Encoding ascii gi-spatial.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -predictive | Set-Content -Encoding ascii gi-predictive.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -selective | Set-Content -Encoding ascii gi-selective.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -direct | Set-Content -Encoding ascii gi-direct.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -pipeline | Set-Content -Encoding ascii gi-pipeline.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -hold | Set-Content -Encoding ascii gi-hold.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -events | Set-Content -Encoding ascii gi-events.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -uniform | Set-Content -Encoding ascii gi-uniform.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -ranked | Set-Content -Encoding ascii gi-ranked.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -speed | Set-Content -Encoding ascii gi-speed.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -temporal | Set-Content -Encoding ascii gi-temporal.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -confidence | Set-Content -Encoding ascii gi-confidence.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -localized | Set-Content -Encoding ascii gi-localized.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -guided | Set-Content -Encoding ascii gi-guided.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -visibility | Set-Content -Encoding ascii gi-visibility.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -correction | Set-Content -Encoding ascii gi-correction.csv
go run ./integration_testing/gilab/cmd/gimeasure -suite all -recovery | Set-Content -Encoding ascii gi-recovery.csv
```

The CSV records one row per update. Compare matching experiments, events,
column counts, budgets and update numbers. Timing varies between runs.

- Error averages absolute differences across linear RGB channels at
  visible probes on a 28 × 14 screen grid. The reference traces 256
  continuous paths per probe and excludes direct illumination. The
  lamp-off target is exactly zero. Finite reference sampling contributes
  to measured error.
- History queries count eligible hemisphere hits. A miss means the
  source tile lacked prior lighting. Skipped requests count capacity
  refusals including repeats. Resident counts include newly allocated
  tiles that start tracing on the following update.
- Ray totals exclude shadow tests. Positive rays returned some light.
  Faint positive rays supplied less than 1% of the receiving tile's
  fresh indirect luminance. Mean tile deviation covers traced tiles.
  Peak donor share divides the strongest donor's contribution by total
  sampled contributions and reports zero when no energy arrived.
- Solver bytes count backing array capacities for the patch pool,
  address tables, geometry, BVH and resolved values. Instrument bytes
  cover ray and tile diagnostics. Both exclude camera, UI, reference,
  runtime allocator overhead and GPU resources.
- Cache time includes instrumented sampling, allocation, filtering and
  history updates. Setup and camera discovery have separate columns.
  Probe tracing, diagnostic reduction, drawing and GPU upload are outside
  the cache timer. Graph build and relight times appear only when needed.
  These CPU measurements cannot predict mobile GPU cost.

## Experiment 3 · Adaptive sampling and history

1. Open **2.5 Measure** with fixed sampling. Let **Convergence** finish,
   then click **3 Adaptive**. The previous run stays blue while the
   new run draws in green. Lower error is better. Both runs use the same
   reference, cameras and seeds. A different batch size changes the ray
   directions because the sampler divides the hemisphere into equal bands.
2. Choose **Budget**. A bright tile spends more rays. Click a tile to
   inspect its actual batch. New tiles spend the full budget for eight
   updates. Stable areas cool down while noisy ones keep working.
   **Uncertainty** measures variation in fresh batches. The scheduler
   separately estimates noise from changes relative to accumulated light.
   It never sees the reference or measurement buffers.
3. In **Replay**, pause at update 48 and step once. Coral marks tiles
   where the lamp move invalidated history. The cache tests the same
   light samples at the old and new lamp positions, both at the receiver
   and at ray hits. A relative brightness change of at least 50% in any
   pair discards direct and first-bounce history locally. Later bounces
   still read older donors. During motion the cache limits old evidence
   to one to six batches and spends the full budget. The extra shadow
   tests cost CPU time and are excluded from hemisphere ray counts.
4. Compare both **Light switch** curves. This room has one lamp and no
   sky. Cutting power makes the exact answer black, so the cache clears
   every layer and stops tracing. Restoring power starts cold. This
   shortcut cannot establish response time for a room with other lights.

In adaptive mode, `rays_per_tile` is a ceiling. Every lit resident being
updated gets at least one sample. Visible patches get at least two at
budgets of four or more while young or brightly lit. History weights
use the number of rays in each batch. The CSV reports the mode in
`adaptive`, the number of patches traced in `sampled_tiles` and the
number of patches whose old estimates were discarded in
`rejected_histories`. A geometry rebuild replaces the whole cache and
does not count as individual rejections.

### Results from the first paired run

Each policy ran all 5,400 updates in the same Windows build on a Ryzen 9
5950X. All non-timing columns from the fixed baseline at `34584c901` matched
the fixed run in this build. The convergence table sums hemisphere rays
over 96 updates in each of seven rooms. Error is the mean of those seven
rooms' indirect RGB errors at update 96. Times are medians over the 672
updates per row and have coarse timer resolution.

| Ray limit | Fixed rays | Adaptive rays | Fixed error | Adaptive error | Fixed ms | Adaptive ms |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 2,587,563 | 2,587,563 | 0.005235 | 0.005045 | 1.01 | 1.00 |
| 2 | 5,232,628 | 4,189,793 | 0.004861 | 0.004766 | 1.51 | 1.00 |
| 4 | 10,515,964 | 6,228,029 | 0.004618 | 0.004684 | 2.00 | 1.01 |
| 8 | 21,060,704 | 8,215,674 | 0.004521 | 0.004656 | 3.00 | 1.04 |
| 16 | 42,136,880 | 10,932,620 | 0.004471 | 0.004626 | 4.51 | 1.50 |
| 32 | 84,279,904 | 15,419,583 | 0.004459 | 0.004627 | 8.02 | 1.51 |

At four rays, the adaptive cache traced 41% fewer rays with 1.4% higher
final error. Mean CPU time fell from 2.03 to 1.31 ms. The adaptive version
also parallelizes history updates, so time savings include both changes.
At full capacity the additional per-tile state costs 320 KiB in this build.

| Four-ray stress test | Fixed | Adaptive |
| --- | ---: | ---: |
| Lamp off, updates to 50%, 90%, 99% | 45, 140, 256 | 1, 1, 1 |
| Lamp on, updates to 50%, 90%, 99% | 44, 136, 245 | 2, 6, 46 |
| Replay mean error | 0.009581 | 0.009547 |
| First update after lamp move | 0.010296 | 0.011701 |
| Sixth update after lamp move | 0.009895 | 0.009700 |
| Scaling mean error | 0.004516 | 0.004604 |
| Scaling skipped requests | 22,598 | 8,133 |

The lamp move discarded 1,277 local histories and briefly increased noise.
Fewer rays also mean fewer requests for off-screen tiles, so the lower
skip count alone cannot demonstrate better coverage. Thin wall and Hidden
emitter both had about 5% more final error at four rays. These are useful
cases for testing the next change to sampling.

## Experiment 5 · Spatial resolution and staggered updates

The [Experiment 4 research note](gi_experiment_4.md) records why we
retired directional guiding. Experiment 5 changes where and when we
spend rays. Imagine a painted wall with sunlight leaking through a
doorway. The smooth stretch of wall can take turns refreshing while the
edge of the doorway needs frequent updates.

1. Open **2.5 Measure**, select **3 Adaptive** and wait for convergence.
   Click **5 Spatial**. The previous run stays blue. Green shows the
   new run. Click **5 Spatial** again to switch back to Experiment 3.
2. Click **Rate**. Gold updates every time, mint every second update and
   blue every fourth. A dimmer tile kept its previous result. Pause and
   step through four updates to watch the positions rotate. **Budget**
   shows how many rays each tile actually traced. **Ray share** is empty
   for a reused tile. It has no new sample.
3. Try **Scaling** with 256 columns, then compare **Replay** just after
   the cut to the left camera. Sharing hidden lighting saves space but
   newly exposed areas may need several updates to fill in.

### What changes in the solver

- During discovery, each fully hidden, uncovered group of up to 2 × 2
  patches on one face shares a donor for higher bounces. The first bounce
  still evaluates the lamp at the exact hit. A visible group uses fine
  addresses again. The finest tile remains 20 cm in the suite. The
  prototype coarsens hidden tiles and varies visible sampling density
  over time. It cannot resolve geometry finer than the original grid.
- The first eight batches run at full density. Indirect contrast,
  uncertainty and missing neighbors determine the next refresh rate.
  Each patch advances its own low-discrepancy sequence only when traced.
  Skipping a turn preserves its sample weight, age and resolved lighting.
  The live selection and raw view request full refreshes. Measurement
  selection never changes the schedule.
- As light travels through the cache, early estimates of longer paths
  are often incomplete. For the first twice as many batches as the
  bounce depth, each update halves the prior weight for depths 2–5.
  Lamp movement restores dense refreshes for five updates. A power
  change clears history. Geometry changes still rebuild the whole cache.
- Four-wide SIMD tests eliminate unlikely rectangle hits before exact
  intersection. Ordinary AMD64 float32 builds use SSE2 for Experiment 5.
  ARM64 NEON is opt-in via `-tags gilab_neon` pending hardware testing.
  Other builds, including `purego` and `F64`, retain scalar traversal.
  Pass `-traversal scalar` or `-traversal packed` to gimeasure to isolate
  this effect on any solver. An unavailable explicit packed request fails.
- The CSV adds `spatial`, `reused_tiles`, `merged_addresses` and
  `packed_traversal`. Merged addresses count potential shared addresses,
  including ones that were never requested. Sampled plus reused tiles
  exclude brand-new allocations waiting for the next update. All modes
  now size request scratch space to the chosen ray ceiling, saving 112
  bytes per slot at four rays compared with the old 32-entry array.

### Results and controls

One Windows Ryzen 9 5950X run covered 5,400 updates in each of five
configurations. All reported lighting, history and ray measurements
matched between scalar and SIMD runs of each solver. The two controls
also matched the earlier fixed and adaptive recordings except for
timing and the reduced scratch allocation. These times cover CPU cache
updates, excluding camera discovery, drawing, upload and presentation.
They do not measure a mobile renderer or compare against another engine.

| Four-ray policy | Mean convergence ms | Replay ms | Scaling ms |
| --- | ---: | ---: | ---: |
| Fixed | 1.954 | 2.248 | 5.392 |
| Adaptive scalar | 1.233 | 1.724 | 3.186 |
| Adaptive SIMD | 1.067 | 1.176 | 2.015 |
| Spatial scalar | 0.726 | 1.077 | 1.396 |
| Spatial SIMD | 0.652 | 0.853 | 0.961 |

The next table sums rays across 672 updates per row. Error is the
mean across seven scenes at update 96 on the standard 256-path probes.

| Ceiling | Adaptive rays | Spatial rays | Adaptive error | Spatial error |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 2,587,563 | 1,113,054 | 0.005045 | 0.004859 |
| 2 | 4,189,793 | 1,803,213 | 0.004766 | 0.004629 |
| 4 | 6,228,029 | 2,964,862 | 0.004684 | 0.004569 |
| 8 | 8,215,674 | 4,449,875 | 0.004656 | 0.004546 |
| 16 | 10,932,620 | 6,632,011 | 0.004626 | 0.004508 |
| 32 | 15,419,583 | 10,327,250 | 0.004627 | 0.004470 |

| Four-ray stress metric | Adaptive | Spatial SIMD |
| --- | ---: | ---: |
| Lamp off, updates to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 |
| Lamp on, updates to 50%, 90%, 99% | 2, 6, 46 | 1, 4, 7 |
| Replay mean error | 0.009547 | 0.008329 |
| First update after camera cut | 0.005175 | 0.005965 |
| Scaling mean error | 0.004604 | 0.004411 |
| Scaling peak residency | 8,192 | 6,467 |
| Scaling skipped requests | 8,133 | 0 |
| Scaling peak allocated solver bytes | 3,930,848 | 4,091,392 |

The first update after the camera cut was 15% worse despite better
average replay quality. The standard Sun shaft final error also rose
slightly. Lower residency leaves more room for requests, but the pool
is preallocated. Mapping and schedule arrays plus SIMD bounds increased
peak solver storage 4.1% over the updated adaptive control.

### Stronger reference

From `src`, run this separate quality check in PowerShell.

```powershell
$env:KAIJU_GI_HOLDOUT = '1'
try {
    go test -count=1 -v -run '^TestSpatialHoldout$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_HOLDOUT
}
```

Three jittered grids supplied 8,192 visible points across the scenes,
each with 4,096 reference paths. One grid exposed a bug where narrow
silhouettes between discovery samples had no lighting. The final test
retains that grid alongside two fresh grids. Missing fine samples now
read their group donor when available. Separate 512-path estimates at
nearby points classify the highest and lowest contrast quartiles within
each scene. Each scene contributes equally to the following averages.

| Four-ray metric | Adaptive | Spatial |
| --- | ---: | ---: |
| Mean absolute RGB error at 32 | 0.002828 | 0.002153 |
| Mean absolute RGB error at 96 | 0.002164 | 0.001778 |
| High contrast at 96 | 0.003353 | 0.002911 |
| Low contrast at 96 | 0.001252 | 0.001008 |
| Signed brightness bias at 96 | −0.000922 | −0.000269 |
| Mean absolute RGB change over final 16 transitions | 0.000181 | 0.000094 |

This last measure detects flicker under static lighting. A sparse
schedule can reduce it simply by holding old values, so read it with
the switch and replay tests. The next challenge is preserving detail
on sudden disocclusion and measuring sustained whole-frame performance
on an actual phone with matched scenes, lights and rendering budgets.

## Experiment 6 · Predictive light transport

Imagine standing in a room with a flashlight. Moving the beam changes how
bright the walls are. The same spot on the floor still sees the same walls.
Experiment 6 remembers which surfaces each patch can see and uses those
connections to predict how much new light will reach it. The prediction
uses the current lamp pose. It never reads future poses or reference images.

### See the prediction

1. In the live lab, enable **6 Predictive** and **Sweep**. Try **Flashlight**.
   Watch the fresh and cached direction counts as the lamp moves.
2. For a controlled comparison, open **2.5 Measure** and **Replay**.
   Start with **5 Spatial** active and **6 Predictive** off. Let it finish.
   Choose **Reuse** and enable **6 Predictive**. The blue curve records
   Experiment 5 and the green curve counts new hemisphere rays in Experiment 6.
3. Pause before update 49 and step through the lamp move. At four rays,
   that update traced 3,483 fresh directions and reused 10,449. Select a
   tile. The bar counts directions, while the percentage measures how much
   of this batch's indirect light arrived along cached directions. Amber
   means fresh, blue means mixed, mint means cached. Dark tiles received
   no light in this batch. Switch to **Lighting** to compare error curves.
4. Step to update 54 to see normal sampling resume. The door closes at 73.
   That geometry change discards every learned connection.

### How it works

- Under stationary lighting, the solver follows Experiment 5 and saves
  the last 32 hemisphere results per receiver. Each 16-bit entry identifies
  the original surface patch or an escape. The direction can be reconstructed
  from its sequence index. Unrepresentable addresses restart the window.
  A camera cut can change which physical slot supplies a surface. Lookups
  use the current mapping so a recycled slot cannot redirect an old ray.
- A lamp move or power restoration activates prediction for five updates,
  allowing one update per bounce. Each resident surface evaluates the
  new direct lighting once with up to four area samples. Many receivers
  can then read the same result. Missing donors fall back to evaluating
  the original patch center. Higher bounces use the previous histories.
  Zero power clears the lighting and keeps the geometry links.
- During prediction, the solver uses the full sample ceiling. A warm
  four-sample tile replays three known intersections and traces one new
  ray to an exact point. At a ceiling of one, fresh rays rotate across
  tiles. Cached directions can miss sharp lighting changes within a patch.
  Clipping bright samples to a diffuse radiance bound also introduces bias.
  This is an approximation, especially near the light and at shadow edges.
- An early version accumulated a brightness drift during sweeps. It treated
  differences between exact hits and patch centers as lamp motion. The
  revised temporal filter uses lamp displacement relative to source size
  and changes in orientation to limit how much history survives.
- The CSV adds `predictive`, `predicted_intersections`, `transport_samples`
  and `direct_evaluations`. Transport samples sum fresh hemisphere rays and
  cached intersections, including escapes. Direct evaluations count lamp
  samples, including any paired old-pose checks. A back-facing surface can
  reject a lamp sample before casting a shadow ray.

### Matched measurements

The Windows Ryzen 9 5950X run used the same executable for Spatial and
Predictive, each with SSE2 and scalar traversal. All 5,400 rows per solver
agreed between traversal modes except timing, storage and the traversal
flag. The Spatial control reproduced the prior recording. Static convergence
matched at every ceiling from 1 to 32. The independent 4,096-path holdout
also matched at update 96 with mean absolute RGB error 0.0017775 and
static flicker 0.0000936.

| Four-ray suite, SSE2 | Spatial | Predictive |
| --- | ---: | ---: |
| Convergence mean error at update 96 | 0.0045688 | 0.0045688 |
| Replay mean error | 0.0083288 | 0.0082815 |
| Lamp move, first update error | 0.0105964 | 0.0103590 |
| Lamp move, 24-update mean error | 0.0094900 | 0.0092539 |
| Lamp move, fresh hemisphere rays | 146,585 | 116,983 |
| Lamp move, direct evaluations | 287,292 | 261,428 |
| Lamp move, total transport samples | 146,585 | 169,228 |
| Lamp off, updates to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 |
| Lamp on, updates to 50%, 90%, 99% | 1, 4, 7 | 2, 5, 15 |
| Light switch mean error | 0.0030124 | 0.0029946 |
| Scaling mean error | 0.0044109 | 0.0044109 |
| Scaling peak residency / skipped requests | 6,467 / 0 | 6,467 / 0 |
| Scaling peak solver bytes | 4,091,392 | 4,812,288 |

The learned window costs 88 bytes per allocated slot on this build, or
704 KiB at capacity. Extra samples after a jump reduce the net ray savings.
The lamp takes longer to regain its original brightness after a power cycle.

| Mean CPU cache ms, four rays | Spatial SSE2 | Predictive SSE2 | Spatial scalar | Predictive scalar |
| --- | ---: | ---: | ---: | ---: |
| Convergence | 0.644 | 0.627 | 0.736 | 0.722 |
| Replay | 0.664 | 0.863 | 1.100 | 1.077 |
| Light switch | 0.284 | 0.296 | 0.380 | 0.427 |
| Scaling | 0.929 | 0.973 | 1.402 | 1.418 |

The short replay is noisy. Ten additional SSE2 pairs in alternating order
averaged 0.787 and 0.780 ms, with overlapping ranges of 0.674–0.877 and
0.607–0.873 ms. There is no convincing overall replay speedup.

### Moving light stress test

From `src`, run the following alongside the separate static holdout above.

```powershell
$env:KAIJU_GI_MOTION = '1'
try {
    go test -count=5 -v -run '^TestPredictiveMotion$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION
}
```

The reference traces 4,096 independent paths per probe at 33 lamp poses
with a fixed camera and geometry. Two rooms has 95 probes and Flashlight
has 98. Warm up for 96 updates, jump across the range, measure 16 updates,
allow another 80 to settle, sweep back over 32 updates and hold for 16.
Each row shows mean absolute indirect RGB error and mean CPU cache time
over five runs. Timing excludes reference work, display preparation and
drawing. These are desktop CPU experiments. Mobile frame times and
comparisons with other engines remain unmeasured.

| Four-ray phase | Spatial error | Predictive error | Spatial ms | Predictive ms |
| --- | ---: | ---: | ---: | ---: |
| Two rooms jump | 0.006684 | 0.006002 | 0.767 | 0.878 |
| Two rooms sweep | 0.003735 | 0.003773 | 1.393 | 1.057 |
| Two rooms stopped | 0.003543 | 0.003581 | 0.617 | 0.768 |
| Flashlight jump | 0.014844 | 0.005652 | 0.896 | 0.796 |
| Flashlight sweep | 0.007600 | 0.005833 | 1.312 | 0.982 |
| Flashlight stopped | 0.008980 | 0.004098 | 0.707 | 0.795 |

Both sweeps traced 75% fewer fresh hemisphere rays. The flashlight sweep
cut error by 23% and cache time by 25%. In Two rooms the sweep took 24%
less cache time with 1% more mean error and 19% more peak error. Keep
Experiment 5 as the control. The strongest follow-up is to test when to
enable reuse and to isolate how much of the flashlight improvement comes
from bounding bright samples versus reusing intersections.

## Experiment 7 · Selective prediction

Experiment 6 spends one fresh ray on almost every warm four-sample tile.
Experiment 7 lets a tile choose between four cached paths and four fresh
ones. A wall that has stayed evenly lit can use its stored directions.
A patch where a shadow edge just moved can spend its whole batch on
exact hits. The solver also shortens its memory as the light moves faster.

### Watch a tile make the choice

1. Choose **7 Selective** in the live lab, then **Flashlight** and
   **Sweep**. The counters show new rays, cached directions and tiles
   that chose to refresh.
2. In **2.5 Measure**, choose **Replay** and a ceiling of four. Run
   **6 Predictive** with **7 Selective** off. Let the replay finish,
   choose **Reuse**, then click **7 Selective**. The previous curve
   remains blue.
3. Pause before the lamp moves and step to update 49. Coral marks the
   533 tiles that chose fresh directions, including periodic refreshes.
   They trace 2,132 rays. The other 2,950 tiles reuse 11,800 directions.
   Select a tile to inspect its batch. **Lighting** shows the resulting
   error. **Reuse** plots fresh rays.

### How the decision works

- During a five-update relighting window, choose a whole batch before
  inspecting the light along any candidate direction. Rejecting individual
  samples because they came back bright could hide real contributions.
  A tile with too few saved directions simply traces a new batch.
- A tile with fewer than two previous updates refreshes. So does a visible
  tile whose own direct luminance changed by more than 0.004 plus half
  the brighter estimate. This is a cheap hint that a shadow or beam moved.
  It can miss a change that only affects a distant reflector.
- Stable tiles rotate through consecutive groups of directions. With
  32 stored directions and four samples per update, eight groups are
  available. The ninth phase traces new directions. Staggering by tile
  address spreads this work out. A periodic refresh also counts as a
  fallback in the inspector and CSV.
- The history weight depends on lamp displacement in units of the larger
  of the lamp extent and two patch widths, plus the change in lamp
  direction. At a shift of one quarter the solver retains at most two
  batches of history. Slower changes allow up to four for higher bounces.
  Experiment 3's history limits still apply. A power change restarts
  sampling with Experiment 5's sequence. A geometry change rebuilds
  everything. The new flag fits in the existing storage per receiver.

An earlier rule spent extra rays near visible indirect lighting edges.
It made both sweeps less accurate than Experiment 6. The final policy
combines whole-batch selection and motion-dependent history. The
comparison below measures their combined effect.

### Comparison with Experiments 5 and 6

The same Windows Ryzen 9 5950X executable ran the three default solvers
with both SSE2 and scalar traversal, plus three SSE2 bounds overrides.
Each run produced 5,400 rows, totaling 48,600. The controls reproduced the
earlier recordings. All three scalar runs agreed with their SSE2 versions
on every metric except timing, storage and the traversal flag. All static
convergence and scaling results matched across policies at every tested
budget. The 4,096-path static holdout again measured 0.0017775 mean error
at update 96 and 0.0000936 flicker.

| Four-ray metric | 5 Spatial | 6 Predictive | 7 Selective |
| --- | ---: | ---: | ---: |
| Convergence mean error at update 96 | 0.0045688 | 0.0045688 | 0.0045688 |
| Replay mean error | 0.0083288 | 0.0082815 | 0.0081416 |
| Lamp move, first update error | 0.0105964 | 0.0103590 | 0.0101195 |
| Lamp move, 24-update mean error | 0.0094900 | 0.0092539 | 0.0085540 |
| Lamp move, fresh rays | 146,585 | 116,983 | 109,922 |
| Lamp move, direct evaluations | 287,292 | 261,428 | 257,602 |
| Lamp move, total transport samples | 146,585 | 169,228 | 170,818 |
| Lamp off, updates to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 |
| Lamp on, updates to 50%, 90%, 99% | 1, 4, 7 | 2, 5, 15 | 1, 4, 7 |
| Light switch mean error | 0.0030124 | 0.0029946 | 0.0030124 |
| Scaling mean error | 0.0044109 | 0.0044109 | 0.0044109 |
| Scaling peak residency / skipped requests | 6,467 / 0 | 6,467 / 0 | 6,467 / 0 |
| Scaling peak solver bytes, SSE2 | 4,091,392 | 4,812,288 | 4,812,288 |

| Mean CPU cache ms | 5 SSE2 | 6 SSE2 | 7 SSE2 | 5 scalar | 6 scalar | 7 scalar |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence | 0.651 | 0.629 | 0.596 | 0.750 | 0.790 | 0.748 |
| Replay | 0.760 | 0.915 | 0.919 | 1.198 | 0.997 | 1.029 |
| Light switch | 0.337 | 0.335 | 0.336 | 0.387 | 0.411 | 0.412 |
| Scaling | 0.982 | 0.935 | 0.974 | 1.416 | 1.399 | 1.458 |

Ten more SSE2 replays per solver in rotating order averaged 0.816,
0.809 and 0.803 ms. The observed ranges overlap. Timing alone gives
no clear winner for the full replay. These timers cover CPU cache
updates only. Mobile hardware, full frames and comparisons with other
engines remain untested.

### Moving light results

The original 33-pose test used the same probes, seeds, four-ray ceiling
and 4,096-path reference as Experiment 6. The table shows mean absolute
indirect RGB error and mean cache time over five runs.

| Phase | 5 error | 6 error | 7 error | 5 ms | 6 ms | 7 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Two rooms jump | 0.006684 | 0.006002 | 0.005531 | 0.708 | 0.676 | 0.751 |
| Two rooms sweep | 0.003735 | 0.003773 | 0.003668 | 1.213 | 1.032 | 0.996 |
| Two rooms stopped | 0.003543 | 0.003581 | 0.003401 | 0.704 | 0.688 | 0.703 |
| Flashlight jump | 0.014844 | 0.005652 | 0.004630 | 0.696 | 0.769 | 0.846 |
| Flashlight sweep | 0.007600 | 0.005833 | 0.005221 | 1.277 | 1.025 | 0.942 |
| Flashlight stopped | 0.008980 | 0.004098 | 0.003792 | 0.741 | 0.774 | 0.805 |

Fresh rays during the two-room sweep fell from 428,032 to 107,008 to
49,800. Flashlight fell from 432,640 to 108,160 to 53,000. The shared
direct field, history reads and filtering still take time. Both jumps
cost more CPU time in Experiment 7. Their first-update errors rose
slightly from 0.008552 to 0.008618 and 0.015052 to 0.015750 relative
to Experiment 6, even though the next few updates improved.

After choosing the policy we reversed the motion, changed subpixel
positions and changed the reference path seeds. At 96 Two rooms and
98 Flashlight probes, Experiment 7 again gave the lowest mean error
of the three defaults in all six phases. Reverse sweep errors for
5 / 6 / 7 were 0.003811 / 0.004095 / 0.003686 in Two rooms and
0.006980 / 0.005667 / 0.004722 in Flashlight.

### Isolating brightness bounds

The bound caps a direct estimate at source radiance times diffuse
reflectance. It can suppress rare bright samples and introduce bias.
Run each solver both ways to isolate its effect. Spatial defaults to
off. Predictive and Selective default to on during prediction. Spatial
with bounds enabled applies them over the equivalent five updates after
motion or power restoration. The overrides leave the reference tracer,
training, sampling rules and random seeds alone. Changed lighting can
still influence later history and scheduling.

| Two rooms mean error | 5 off | 5 on | 6 off | 6 on | 7 off | 7 on |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Jump | 0.006684 | 0.006591 | 0.006071 | 0.006002 | 0.005561 | 0.005531 |
| Sweep | 0.003735 | 0.003539 | 0.003692 | 0.003773 | 0.003525 | 0.003668 |
| Stopped | 0.003543 | 0.003462 | 0.003615 | 0.003581 | 0.003476 | 0.003401 |
| Reverse sweep | 0.003811 | 0.003642 | 0.004076 | 0.004095 | 0.003849 | 0.003686 |
| Replay lamp move | 0.009490 | 0.009083 | 0.009300 | 0.009254 | 0.008596 | 0.008554 |

The flashlight errors matched with bounds on and off for every solver
and phase. A separate test applied both choices to identical direct
estimates outside the history loop. Zero of 125,504 flashlight patch
estimates and 99,552 correction hits clipped. In Two rooms, 2 of
134,144 patch estimates clipped, removing 0.050% of summed luminance.
8 of 109,343 correction hits clipped, removing 0.230%. Those percentages
measure the raw sample sets, before visibility weighting and filtering.

Keep the bound configurable. It helped the original Spatial sweep, hurt
the original Selective sweep, and helped Selective in the reverse sweep.
The flashlight gains survived entirely without it.

### Reproduce Experiment 7

From `src`, run the following plus the static holdout described above.
Add `-traversal scalar` to a default run to reproduce the scalar control.
The new CSV columns are `selective`, `fallback_tiles` and
`brightness_bounds`. The last one records whether the bound was active
on this update, regardless of whether a sample actually clipped.

```powershell
foreach ($mode in 'spatial','predictive','selective') {
    foreach ($bounds in 'off','on') {
        go run ./integration_testing/gilab/cmd/gimeasure -suite all "-$mode" -bounds $bounds |
            Set-Content -Encoding ascii "gi-$mode-$bounds.csv"
    }
}
$env:KAIJU_GI_MOTION = '1'
try {
    go test -count=5 -v -run '^TestPredictive(Motion|Clipping)$' ./integration_testing/gilab
    go test -count=1 -v -run '^TestSelectiveMotionHoldout$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION
}
```

## Experiment 8 · Selective direct-light evaluation

A flashlight points at one wall. Experiment 7 can reuse the paths that
bring bounced light to the rest of the room, but it still asks every
resident tile about the flashlight. Experiment 8 first checks where the
light could reach. It also remembers which surface last cast a shadow
on each receiver. It never assumes that the shadow stayed in place.

### Watch the lamp move

1. Open **2.5 Measure**, choose **Replay** with four samples and run
   **7 Selective** to completion. Choose **Lamp map** and enable
   **8 Direct**. The plot compares the previous total in blue with
   the new total in green.
2. Pause before update 49 and step through the lamp move. The map counts
   evaluations in the shared direct-light pass, from zero to four per
   tile. Select a tile to see its count. A zero means every sample could
   be ruled out. A nonzero count can still produce a shadow.
3. The plot also includes exact hits and corrections outside the shared
   pass. At update 49 the solver avoided 3,644 evaluations using geometry
   and 3,621 by checking known blockers. That left 8,397 of 15,662.
   After update 53 the map turns gray while the plot keeps counting.
4. Compare **Lighting** and **Reuse**. Experiment 8 should follow the
   same curves as Experiment 7. Try **8 Direct** with **Flashlight**
   and **Sweep** in the live view.

### How the solver skips work

- Check the entire area source against the receiver and emitter planes.
  For spotlights, expand the cone by the emitter radius and allow for
  its depth along the beam. A point that might see even a corner survives.
  Test individual samples against the beam before tracing shadows.
- Keep one candidate blocker per receiver. For each new lamp sample,
  intersect the current segment with that rectangle. Check its orientation,
  distance and edges. If it still blocks the light, skip the scene search.
  Otherwise the regular evaluator runs and can supply a new blocker.
  The hint follows its physical slot on eviction and is cleared on reuse.
  Geometry changes rebuild the cache.
- A skipped sample contributes zero with its original weight. Keep the
  same sample positions, sequence, denominator, brightness bounds, adaptive
  budgets and history as Experiment 7. There is no extra frame of lag.
- The CSV adds `selective_direct`, `geometry_skips` and `blocker_skips`.
  Each row's skips plus `direct_evaluations` match the original sample
  count. Evaluations count calls reaching the full lamp evaluator, which
  can still reject a back-facing sample. Skips also cost work. None of
  these counters directly measures the number of BVH traversals.
- All four policies use the same 64-slot work blocks in the measured
  cache passes to keep adjacent counters on one worker. Timings below
  use freshly rerun controls. Experiment 8 adds five bytes per allocated
  slot for a blocker index and the shared sample count, or 40 KiB at
  capacity. The per-tile work counters fit existing padding on AMD64.

### Moving light comparison

These are CPU cache updates on a Windows Ryzen 9 5950X. Five repeat
runs used the original four-ray jump, sweep and stop sequences. The
timers exclude display preparation, rendering and reference work.
The same deterministic scenes and probes repeat across runs.

| Mean absolute indirect RGB error | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Two rooms jump | 0.006684 | 0.006002 | 0.005531 | 0.005531 |
| Two rooms sweep | 0.003735 | 0.003773 | 0.003668 | 0.003668 |
| Two rooms stopped | 0.003543 | 0.003581 | 0.003401 | 0.003401 |
| Flashlight jump | 0.014844 | 0.005652 | 0.004630 | 0.004630 |
| Flashlight sweep | 0.007600 | 0.005833 | 0.005221 | 0.005221 |
| Flashlight stopped | 0.008980 | 0.004098 | 0.003792 | 0.003792 |

| Mean cache ms | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Two rooms jump | 0.769 | 0.706 | 0.868 | 0.813 |
| Two rooms sweep | 1.338 | 1.011 | 1.020 | 0.865 |
| Two rooms stopped | 0.696 | 0.741 | 0.777 | 0.733 |
| Flashlight jump | 0.775 | 0.797 | 0.868 | 0.772 |
| Flashlight sweep | 1.346 | 1.048 | 0.995 | 0.970 |
| Flashlight stopped | 0.764 | 0.842 | 0.829 | 0.758 |

| Direct evaluations over each phase | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Two rooms jump | 170,481 | 168,440 | 162,295 | 95,416 |
| Two rooms sweep | 1,534,386 | 512,789 | 467,585 | 207,103 |
| Two rooms stopped | 118,096 | 140,638 | 128,891 | 72,793 |
| Flashlight jump | 191,803 | 157,703 | 150,923 | 7,557 |
| Flashlight sweep | 1,527,962 | 515,727 | 473,438 | 14,510 |
| Flashlight stopped | 130,124 | 182,067 | 181,048 | 5,597 |

Compared with Experiment 7, the sweeps saved 55.7% and 96.9% of full
evaluations. Mean cache time fell by 15.2% and 2.6% respectively. The
smaller timing difference is sensitive to run-to-run variation. Both
solvers still traced 49,800 and 53,000 fresh hemisphere rays, read the
same histories and performed the same filtering.

The reverse sweep with new probes and path seeds produced the same errors
for Experiments 7 and 8 in all six phases. Mean sweep errors were 0.003686
and 0.004722. The unbounded variants also matched each other.

### Direct-light reference

A separate check traced 1,024 jittered area samples with brute-force
visibility at every visible patch center for each of 32 sweep positions.
It scores raw direct RGB before filtering and bouncing. Each patch has
equal weight. There were 2,606 centers in Two rooms and 2,786 in
Flashlight.

| Mean absolute direct RGB error | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Two rooms | 0.0077578 | 0.0043708 | 0.0043708 | 0.0043708 |
| Flashlight | 0.0013111 | 0.0007033 | 0.0007033 | 0.0007033 |

### Standard suite

The standard suite ran 12 configurations of 5,400 rows. Each solver
ran with scalar and SSE2 traversal, plus an SSE2 run with the opposite
brightness-bound setting. Scalar and SSE2 agreed on all non-timing
results except the traversal flag and storage. The three controls
matched their earlier default recordings. Experiments 7 and 8 matched
on every lighting and hemisphere-sampling metric, including the runs
with bounds disabled.

| Four-ray metric | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Convergence error at update 96 | 0.0045688 | 0.0045688 | 0.0045688 | 0.0045688 |
| Replay mean error | 0.0083288 | 0.0082815 | 0.0081416 | 0.0081416 |
| Lamp move first error | 0.0105964 | 0.0103590 | 0.0101195 | 0.0101195 |
| Lamp move 24-update mean error | 0.0094900 | 0.0092539 | 0.0085540 | 0.0085540 |
| Lamp off to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 |
| Lamp on to 50%, 90%, 99% | 1, 4, 7 | 2, 5, 15 | 1, 4, 7 | 1, 4, 7 |
| Light switch mean error | 0.0030124 | 0.0029946 | 0.0030124 | 0.0030124 |
| Scaling mean error | 0.0044109 | 0.0044109 | 0.0044109 | 0.0044109 |
| Scaling peak residency | 6,467 | 6,467 | 6,467 | 6,467 |
| Scaling skipped requests | 0 | 0 | 0 | 0 |
| Scaling peak solver bytes, SSE2 | 4,091,392 | 4,812,288 | 4,812,288 | 4,853,248 |

| Four-ray direct evaluations | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct |
| --- | ---: | ---: | ---: | ---: |
| Convergence | 5,216,424 | 5,216,424 | 5,216,424 | 2,918,049 |
| Replay | 1,430,385 | 1,404,521 | 1,400,695 | 947,632 |
| Lamp move within replay | 287,292 | 261,428 | 257,602 | 172,276 |
| Light switch | 2,400,150 | 2,361,122 | 2,400,150 | 1,616,243 |
| Scaling | 4,719,385 | 4,719,385 | 4,719,385 | 3,559,014 |

| Four-ray mean cache ms | 5 SSE2 | 6 SSE2 | 7 SSE2 | 8 SSE2 | 5 scalar | 6 scalar | 7 scalar | 8 scalar |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence | 0.666 | 0.653 | 0.718 | 0.645 | 0.782 | 0.807 | 0.686 | 0.724 |
| Replay | 0.815 | 0.716 | 0.909 | 0.850 | 0.994 | 0.976 | 0.998 | 0.948 |
| Light switch | 0.336 | 0.318 | 0.346 | 0.329 | 0.387 | 0.366 | 0.404 | 0.384 |
| Scaling | 0.981 | 1.005 | 0.999 | 1.007 | 1.506 | 1.470 | 1.513 | 1.425 |

The 4,096-path independent static check matched for Experiments 5–8.
Mean error at update 96 was 0.0017775 and static flicker was 0.0000936.
Ten additional SSE2 replays per solver in rotating order averaged 0.807,
0.773, 0.835 and 0.787 ms. The ranges overlapped. The full replay and
scaling runs show why sample counts alone cannot establish a speedup.

For a closer look, the isolated test freezes receiver membership after
96 warmup updates and times 12 paired sweeps, alternating order. It
clears blocker hints at the start of each Experiment 8 sweep. For 3,344
Two rooms receivers, the shared pass took 0.203 ms in Experiment 7 and
0.175 ms in Experiment 8. For 3,380 Flashlight receivers it took 0.195
and 0.085 ms. This measures the shared pass alone. The complete update
also has to gather paths, read history, allocate slots and filter the
result. These runs establish neither mobile frame times nor performance
against other engines.

### Reproduce Experiment 8

From `src`, run the following and the static holdout above. For an
uncontended timing run, run the timing test separately from other work.

```powershell
foreach ($mode in 'spatial','predictive','selective','direct') {
    foreach ($traversal in 'auto','scalar') {
        go run ./integration_testing/gilab/cmd/gimeasure -suite all "-$mode" -traversal $traversal |
            Set-Content -Encoding ascii "gi-$mode-$traversal.csv"
    }
    $bounds = if ($mode -eq 'spatial') { 'on' } else { 'off' }
    go run ./integration_testing/gilab/cmd/gimeasure -suite all "-$mode" -bounds $bounds |
        Set-Content -Encoding ascii "gi-$mode-$bounds.csv"
}
$env:KAIJU_GI_MOTION = '1'
try {
    go test -count=5 -v -run '^TestPredictive(Motion|Clipping)$' ./integration_testing/gilab
    go test -count=1 -v -run '^Test(SelectiveMotionHoldout|DirectMotionQuality)$' ./integration_testing/gilab
    go test -count=1 -v -run '^TestDirectPassTiming$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION
}
```

## Experiment 9 · Transport pipeline

Experiment 9 keeps the lighting decisions of Experiment 8. It changes
how the CPU carries them out. Imagine each tile as a page with six rows
of RGB values. We can follow a cached path once, read all the rows we
need from the same page and move on. When every tile finishes reading
last frame's light, two jobs can happen together. One writes the new
colors. The other prepares the list of tiles needed next frame.

### See where the time goes

1. Open **2.5 Measure** and **Replay** with a four-ray ceiling. Enable
   **8 Direct** and let the replay finish.
2. Click **CPU profile** in the right panel, then **9 Pipeline**.
   Green shows the new run and blue shows the control. The bottom plot
   tracks total update time. The comparison bars average the same prefix
   of both runs. Let both finish before judging the result.
3. Compare **History**, **Requests** and **Resolve**. Hover over a stage
   for its meaning. Click **CPU profile** again to inspect an individual
   tile. Try the **Scaling** study to see how the cost changes as the
   room gets more crowded.

### Profile and implementation

The initial Go CPU profile identified gathering and neighborhood
filtering as the two largest costs. A follow-up profile used the same
test executable and workload for both modes. The CPU samples attributed
to filtering, including callees, fell from 1.15 to 0.31 CPU seconds.
Gathering fell from 2.29 to 1.88 CPU seconds and now accounts for about
half of the pipeline's sampled CPU time. These are samples across
workers. The stage chart measures elapsed time on the update thread,
which includes waiting for workers.

| Stage | What the clock covers |
| --- | --- |
| Residency | Retire old slots, admit visible tiles and schedule the light change. |
| Direct light | Prepare the shared lamp field. Exact-hit corrections remain in Gather. |
| Gather | Trace or replay directions, read previous light and record which tiles ran. |
| History | Accumulate the new estimates while the request worker runs. |
| Requests | Reduce the counters and wait for any unfinished requests. |
| Resolve | Filter neighbors and publish light for display and the next update. |

Each policy uses the engine's high-resolution timer. The CSV adds
`pipeline`, `residency_ms`, `direct_ms`, `gather_ms`, `history_ms`,
`requests_ms` and `resolve_ms`. The six intervals add to `cache_ms`
before rounding. Concurrent work counts once. A small Requests value
can mean that nearly all of its work finished during History.

- A 64-bit mask records active slots in each 64-tile block. Later passes
  can skip inactive tiles. The mask and four local counters occupy 16
  bytes per block, adding 2 KiB at the 8,192-slot capacity.
- When a tile replays its entire batch, each path uses one donor lookup
  for the new direct light and the older indirect layers. Missing donors
  still use an exact lamp evaluation at the original patch center.
  Cold and mixed batches retain the existing tracing path.
- Gather finishes before any history can change. History workers then
  own disjoint ranges of the old slot prefix. One request worker updates
  retention timestamps and appends new slots in the original order. It
  cannot evict, reorder or overwrite any active history. This keeps
  capacity drops and donor identity deterministic. Both tasks finish
  before the filter reads the new histories.
- History computes luminance in place and hoists limits shared by all
  bounces. The filter clips its three rows once per receiver, shares
  weights across mature neighbors and accumulates RGB in place. Keeping
  the arithmetic order matters because rounding can affect the next
  update's ray budget. The existing SIMD traversal remains enabled
  wherever the selected control supports it.

### Paired stage measurements

On a Windows Ryzen 9 5950X, two identically warmed caches took turns
running 64 stationary updates and a 64-update out-and-back sweep. The
order alternated each round. The stationary interval includes settling
after the previous sweep. These figures average 12 rounds per scene
with no ray diagnostics or display preparation. Each row is in ms per
cache update. Experiments 8 and 9 ended every round with identical
resolved light.

| Scene and mode | Residency | Direct | Gather | History | Requests | Resolve | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Two rooms stationary 8 | .032 | .011 | .205 | .083 | .046 | .111 | .488 |
| Two rooms stationary 9 | .026 | .010 | .206 | .066 | .001 | .065 | .374 |
| Two rooms sweep 8 | .032 | .177 | .213 | .153 | .090 | .185 | .850 |
| Two rooms sweep 9 | .030 | .175 | .201 | .111 | .001 | .100 | .618 |
| Flashlight stationary 8 | .033 | .006 | .224 | .093 | .055 | .134 | .546 |
| Flashlight stationary 9 | .028 | .006 | .230 | .074 | .001 | .076 | .415 |
| Flashlight sweep 8 | .032 | .105 | .206 | .155 | .093 | .191 | .783 |
| Flashlight sweep 9 | .031 | .096 | .193 | .112 | .001 | .102 | .534 |

Experiment 9 took less time in all 48 paired intervals. Filtering and
overlapping requests with history accounted for most of the elapsed
time saved. Gathering remains the largest stage. The stationary gather
times were slightly higher in Experiment 9.

The CPU limit check ran the same 12 pairs with Go allowed one or four
simultaneous execution contexts. Each cell is mean sweep time in ms.

| Go parallelism | Two rooms 8 | Two rooms 9 | Flashlight 8 | Flashlight 9 |
| --- | ---: | ---: | ---: | ---: |
| 1 | 3.150 | 2.075 | 2.558 | 1.441 |
| 4 | 1.063 | 0.739 | 0.923 | 0.580 |
| Default, lab caps tile workers at 12 | 0.850 | 0.618 | 0.783 | 0.534 |

The one-thread result shows that cheaper history and filtering help
even without parallel overlap. These tests still use the desktop CPU
and memory system. Performance on a 2020 phone remains unmeasured.

### Matched motion tests

The original five-run test uses a 96-update warmup, a jump, a 32-update
sweep and a stop. It has a separate 4,096-path reference at 33 poses.
Each entry below is mean CPU cache time in ms. These measurements
exclude drawing and display preparation.

| Four-ray phase | 5 Spatial | 6 Predictive | 7 Selective | 8 Direct | 9 Pipeline |
| --- | ---: | ---: | ---: | ---: | ---: |
| Two rooms jump | 0.683 | 0.717 | 0.716 | 0.694 | 0.535 |
| Two rooms sweep | 1.217 | 0.923 | 0.879 | 0.843 | 0.621 |
| Two rooms stopped | 0.619 | 0.652 | 0.635 | 0.626 | 0.477 |
| Flashlight jump | 0.724 | 0.699 | 0.687 | 0.648 | 0.473 |
| Flashlight sweep | 1.188 | 0.911 | 0.891 | 0.779 | 0.555 |
| Flashlight stopped | 0.653 | 0.719 | 0.751 | 0.658 | 0.506 |

During the sweeps Experiment 9 saved 26.4% and 28.8% of the cache
time relative to Experiment 8. Including display preparation the
respective times went from 1.127 to 0.895 ms and 1.032 to 0.830 ms.
These are still partial CPU measurements. The window's view rendering,
upload and presentation costs are separate.

| Sweep metric | 5 | 6 | 7 | 8 | 9 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Two rooms indirect error | .003735 | .003773 | .003668 | .003668 | .003668 |
| Flashlight indirect error | .007600 | .005833 | .005221 | .005221 | .005221 |
| Two rooms fresh rays | 428,032 | 107,008 | 49,800 | 49,800 | 49,800 |
| Flashlight fresh rays | 432,640 | 108,160 | 53,000 | 53,000 | 53,000 |
| Two rooms direct evaluations | 1,534,386 | 512,789 | 467,585 | 207,103 | 207,103 |
| Flashlight direct evaluations | 1,527,962 | 515,727 | 473,438 | 14,510 | 14,510 |

The full motion results, including the reverse sweep with fresh probes
and the brightness-bound overrides, matched Experiment 8 on error,
sample counts and refresh decisions. The separate 1,024-sample direct
reference gave identical raw mean errors of 0.0043708 in Two rooms
and 0.0007033 in Flashlight for Experiments 8 and 9.

### Standard suites

The 15 configurations include five default SSE2 runs, their scalar
counterparts and five SSE2 runs reversing the default brightness bounds.
Each configuration covers 5,400 updates, for 81,000 rows. The four
control solvers reproduced the earlier non-timing results. The scalar
and SSE2 runs agreed on lighting and sample counts. Experiments 8 and 9
matched on all recorded fields except timing, solver storage and policy
identification. The 4,096-path static holdout again gave 0.0017775
mean absolute error at update 96 and 0.0000936 flicker for all five.

| Four-ray metric | 5 | 6 | 7 | 8 | 9 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Convergence error at 96 | .004569 | .004569 | .004569 | .004569 | .004569 |
| Replay mean error | .008329 | .008282 | .008142 | .008142 | .008142 |
| First error after lamp move | .010596 | .010359 | .010120 | .010120 | .010120 |
| Lamp move mean error | .009490 | .009254 | .008554 | .008554 | .008554 |
| Lamp off to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 |
| Lamp on to 50%, 90%, 99% | 1, 4, 7 | 2, 5, 15 | 1, 4, 7 | 1, 4, 7 | 1, 4, 7 |
| Switch mean error | .003012 | .002995 | .003012 | .003012 | .003012 |
| Scaling mean error | .004411 | .004411 | .004411 | .004411 | .004411 |
| Scaling peak residency | 6,467 | 6,467 | 6,467 | 6,467 | 6,467 |
| Scaling skipped requests | 0 | 0 | 0 | 0 | 0 |
| Scaling peak solver bytes, SSE2 | 4,091,392 | 4,812,288 | 4,812,288 | 4,853,248 | 4,855,296 |

The table below includes per-ray recording for diagnostics. Compare
rows within this run since the clock and instrumentation changed.

| Mean cache ms, four rays, SSE2 | 5 | 6 | 7 | 8 | 9 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Convergence | 0.574 | 0.585 | 0.580 | 0.572 | 0.447 |
| Replay | 0.725 | 0.733 | 0.736 | 0.722 | 0.589 |
| Light switch | 0.300 | 0.306 | 0.308 | 0.306 | 0.247 |
| Scaling | 0.953 | 0.957 | 0.964 | 0.943 | 0.815 |
| Replay, ten runs | 0.729 | 0.737 | 0.740 | 0.731 | 0.585 |
| Move lamp in those runs | 0.759 | 0.755 | 0.753 | 0.750 | 0.594 |

Rotating the order of all five modes across ten replay runs gave a
19.9% reduction from Experiment 8 to 9. The fastest and slowest run
means were 0.725–0.742 ms for Direct and 0.579–0.594 ms for Pipeline.
In the scalar suite, replay fell from 0.984 to 0.787 ms.

Keep Experiment 9 as the performance baseline. The next experiment
should separate fresh traces from cached path reads inside Gather.
During Scaling, Gather alone took 0.620 of 0.815 ms per update.
That leaves less than a quarter of the update to save elsewhere.
These tests compare Kaiju solvers only. A comparison with Unity and
Unreal still needs equivalent scenes, quality targets and device timings.

### Reproduce Experiment 9

From `src`, rerun the Experiment 8 export loop above with
`'pipeline'` added to the mode list. The pipeline uses the same
brightness defaults as Direct. The static holdout and both motion
tests now include it. To inspect only this solver and profile the
two most recent modes, run these commands separately from other
CPU-intensive work.

```powershell
go run ./integration_testing/gilab/cmd/gimeasure -suite all -pipeline |
    Set-Content -Encoding ascii gi-pipeline.csv
go test -count=1 -run '^Test(PipelineParity|PipelineResolve)$' ./integration_testing/gilab
try {
    $env:KAIJU_GI_PROFILE = 'paired'
    go test -count=1 -v -run '^TestPipelineStages$' ./integration_testing/gilab
    foreach ($mode in 'direct','pipeline') {
        $env:KAIJU_GI_PROFILE = $mode
        go test -count=1 -run '^TestTransportProfile$' -cpuprofile "$mode.pprof" ./integration_testing/gilab
        go tool pprof -top "$mode.pprof"
    }
} finally {
    Remove-Item Env:KAIJU_GI_PROFILE
}
```

The parity test exercises seven fixtures and all six ray ceilings,
including pool pressure, camera cuts, power changes, diagnostic recording,
raw mode and a pinned selection. It compares actual layers, slot order,
link windows, history weights and sample records. Use
`go test -race -count=1 -run '^TestPipeline' ./integration_testing/gilab`
to check the concurrent path.

## Experiment 10 · Incremental energy propagation (retired)

We reverted Delta after testing it against Experiment 9. It checked
the most recent batch of paths on each mature receiver. A change over
0.0005 in any RGB channel at bounces 2–5 replaced the old batch's
contribution to history. Smaller changes accumulated against the last
accepted estimate. Receivers also traced periodically to rediscover paths.
Lamp motion still ran the full Pipeline solver.

A receiver needed 24 fresh batches. Visible receivers needed first-bounce
weight of at least `max(96, 48 × previous batch size)`. A receiver normally
updated every frame could skip once. Other receivers sampled again at
their first scheduled opportunity eight or more frames after a fresh batch.

| Four-ray test on Ryzen 9 5950X | 9 Pipeline | 10 Delta |
| --- | ---: | ---: |
| Mean replay cache ms, ten runs | .593 | .595 |
| Mean scaling cache ms | .804 | .761 |
| Mean settled cache ms | .340 | .266 |
| Fresh rays per settled update | 2,214 | 907 |
| Settled mean absolute RGB error | .001574 | .001580 |
| Independent static error at 96 | .0017775 | .0017937 |
| Static flicker | .0000936 | .0000685 |
| Lamp-on updates to 99% | 7 | 10 |
| Peak solver bytes | 4,855,296 | 5,314,304 |

Across seven fixed scenes, after 256 warmup updates, Delta saved 21.9%
of CPU cache time and 59% of fresh rays over 56 paired intervals. The
moving-light results were inconsistent. The two-room forward sweep error
fell from .003668 to .003248, but the reverse sweep rose from .003686
to .003756. The forward jump's peak error rose from .008618 to .010323.

Disabling corrections while keeping the same eligibility rules produced
static error of .0017940 and flicker of .0000675. That near tie was the
reason to retire the extra 448.25 KiB of correction state. The useful
finding was that mature surfaces can safely wait between samples in many
steady scenes. The next test should isolate that saving with a lightweight
control and let changed donors notify receivers during motion.

## Experiment 11 · Event-driven light transport

Imagine a wall that gets some of its light from a table. When the table
gets brighter or darker, it asks the wall to update. Several tables can
ask the same wall to update, but that wall only does the work once.
If nothing calls, the wall still checks periodically.

### Inspect the live solver

Select **11 Events**, let the room warm up, then choose **Sweep** and
**Rate**. Green tiles received a notification or had their own direct
light change significantly. Blue tiles kept their indirect light. Amber
tiles ran a regular batch and dim tiles used the older spatial schedule.
Pause and step to follow movement. Turn Rate off to inspect the lighting.
The live counters cover the whole cache, including off-screen donors.

Use **2.5 Measure** to run **9 Pipeline**, **Hold** and **11 Events** on
the same fixture. Click **CPU profile** to see the stage costs. The
standard Replay lamp jump deliberately takes the full relighting path.
To see notifications themselves, use Sweep in the live lab.

### How the two new modes work

**Hold** keeps the maturity, confidence and refresh rules from the
Experiment 10 note. It stores a frame stamp, previous batch size and
skip flag per slot, plus a counter per 64 slots. It never reads donor
energies to decide whether to skip a scheduled batch. It also omits
Delta's per-link residency test. Missing donors can be rediscovered
on the next fresh batch. Camera discovery, a new lighting interval
and power changes invalidate the hold schedule. Pinned and raw views
still sample normally. During motion Hold runs the Pipeline solver.

**Events** uses Hold while stationary. When a lamp moves gradually,
the cache builds reverse links from each receiver's four most recent
geometry hits. Each donor now knows a sample of its dependents. The
graph uses physical slots until a camera remap or swap removal invalidates
it. It rebuilds after 32 moving updates. Newly allocated receivers keep
sampling normally until they join a graph.

1. Compute direct lighting for every resident tile as in Experiment 9.
   Compare RGB with the tile's direct history. Any channel that differs
   by more than 0.003 plus 15% of the larger value wakes the tile and
   notifies subscribers.
2. Compare the sum of outgoing indirect layers 1–4 to its last reported
   value. The threshold is 0.002 plus 18% of the larger value per channel.
   This catches both increases and decreases. The final bounce has no
   downstream consumer.
3. Each worker sets bits for its block. After the direct pass, follow
   reverse links from changed sources and combine notifications in a
   bitset. A receiver runs at most once. It evaluates its normal transport
   batch, with the same brightness bounds as Pipeline. An event carries
   a request to resample. It does not inject the donor's RGB directly.
4. Quiet receivers with at least eight prior batches may skip one
   indirect update, with alternating phases distributed across tiles.
   They still publish current direct lighting. A change in indirect
   energy can reach the next group of receivers on the following update.
   A jump over half a world unit, a light normal change over 0.25 in
   vector length, raw mode and the settling window use regular updates.

The CSV adds `hold`, `events`, `held`, `event_sources` and
`event_woken`. The policy flags are exclusive. Held tiles are included
in `reused_tiles`. Woken tiles include direct changes and subscribers,
counted once per update. Subscription building is charged to Residency,
detection and dispatch to Direct light.

At 8,192 slots, Hold adds 24,704 bytes over Pipeline. Events adds a
further 247,808 bytes for link heads, edges, three-channel baselines
and bitsets. All three modes share the same SIMD traversal.

### Matched measurements

All modes ran again on the Windows Ryzen 9 5950X. We retained the
Experiment 10 benchmark executable and CLI outside the checkout and
used them for the Delta rows. The other five modes ran from the new
build. The 18 standard exports include SSE2, scalar and SSE2 without
brightness bounds for each solver, with 5,400 updates per export.
The replay repeats rotate solver order. Timings below are mean cache
ms at a four-ray ceiling. The standard studies retain ray diagnostics.
The motion and settled tests disable them. These CPU numbers exclude
display preparation, rendering and presentation.

| Test | 7 Selective | 8 Direct | 9 Pipeline | 10 Delta | Hold | 11 Events |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence | .582 | .567 | .453 | .444 | .438 | .446 |
| Replay | .742 | .726 | .582 | .585 | .588 | .588 |
| Replay, ten runs | .741 | .732 | .598 | .598 | .596 | .594 |
| Move lamp, ten runs | .758 | .751 | .599 | .596 | .595 | .594 |
| Light switch | .308 | .308 | .245 | .219 | .212 | .213 |
| Scaling | .956 | .939 | .790 | .789 | .774 | .762 |
| Two rooms jump | .707 | .691 | .529 | .528 | .519 | .523 |
| Two rooms sweep | .877 | .852 | .630 | .633 | .627 | .558 |
| Two rooms stopped | .637 | .627 | .482 | .488 | .471 | .471 |
| Flashlight jump | .688 | .635 | .473 | .458 | .482 | .453 |
| Flashlight sweep | .888 | .785 | .551 | .557 | .546 | .533 |
| Flashlight stopped | .728 | .665 | .501 | .498 | .491 | .477 |

| Four-ray metric | 7 | 8 | 9 | 10 | Hold | 11 Events |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence error at 96 | .0045688 | .0045688 | .0045688 | .0045695 | .0045692 | .0045692 |
| Replay error | .0081416 | .0081416 | .0081416 | .0081446 | .0081440 | .0081440 |
| Switch error | .0030124 | .0030124 | .0030124 | .0029602 | .0029592 | .0029592 |
| Off to 50%, 90%, 99% | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 | 1, 1, 1 |
| On to 50%, 90%, 99% | 1, 4, 7 | 1, 4, 7 | 1, 4, 7 | 1, 5, 10 | 1, 5, 10 | 1, 5, 10 |
| Scaling error | .0044109 | .0044109 | .0044109 | .0044148 | .0044148 | .0044148 |
| Peak solver bytes | 4,812,288 | 4,853,248 | 4,855,296 | 5,314,304 | 4,880,000 | 5,127,808 |

The standard studies contain stationary light, power transitions and
one large lamp jump. They exercise no gradual-motion notifications.
Hold and Events therefore have the same lighting and sample counts
throughout those studies. Timing differences there do not demonstrate
an advantage from event dispatch. The warmup changes resident histories
and cached sampling positions. After the light returns, the two new
modes take three more updates than Pipeline to reach 99%.

### Extended stationary test

After 256 warmup updates, the seven fixtures each ran eight rotating
rounds of 64 updates. Every eighth update was compared with independent
4,096-path probes. The archived Delta executable ran its original paired
test separately. All scene geometry, cameras and lights were fixed.

| Mean per update | 7 | 8 | 9 | 10 | Hold | 11 Events |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| CPU cache ms | .455 | .451 | .347 | .273 | .249 | .251 |
| Fresh rays | 2,214 | 2,214 | 2,214 | 907 | 906 | 906 |
| Indirect RGB error | .0015742 | .0015742 | .0015742 | .0015800 | .0015821 | .0015821 |
| Separate static holdout error at 96 | .0017775 | .0017775 | .0017775 | .0017937 | .0017940 | .0017940 |
| Static high-contrast error | .0029111 | .0029111 | .0029111 | .0029325 | .0029337 | .0029337 |
| Static flicker | .0000936 | .0000936 | .0000936 | .0000685 | .0000675 | .0000675 |

Hold used 28.3% less settled cache time than Pipeline and 9.0% less
than Delta, with 0.5% more settled error than Pipeline. Hold and Events
had identical settled lighting and ray counts. The static improvement
comes from scheduling alone.

### Moving lamps

The motion test warms each pose before sweeping. It compares 33 poses
with 4,096 paths per probe. Five repetitions measure timing, while a
reverse sweep changes direction, probe positions and reference seeds.
Both directions informed the policy trials, so the reverse result is a
sensitivity check. The error columns below use mean absolute indirect RGB.

| Four-ray sweep | 7 | 8 | 9 | 10 | Hold | 11 Events |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Two rooms error | .003668 | .003668 | .003668 | .003248 | .003238 | .003512 |
| Reverse error | .003686 | .003686 | .003686 | .003756 | .003730 | .004098 |
| Fresh rays | 49,800 | 49,800 | 49,800 | 49,804 | 49,804 | 34,376 |
| Direct evaluations | 467,585 | 207,103 | 207,103 | 206,984 | 206,992 | 194,965 |
| Flashlight error | .005221 | .005221 | .005221 | .005228 | .005201 | .005574 |
| Reverse error | .004722 | .004722 | .004722 | .004799 | .004799 | .005155 |
| Fresh rays | 53,000 | 53,000 | 53,000 | 53,000 | 53,000 | 43,940 |
| Direct evaluations | 473,438 | 14,510 | 14,510 | 14,472 | 14,470 | 14,278 |

In the two-room sweep, Events recorded 12,147 source changes, 38,261
woken tiles and 34,312 holds across 32 updates. For Flashlight those
counts were 32,575, 66,706 and 20,609. The prepass still computed the
same direct field. At 1,024 reference samples per patch center, direct
error matched Pipeline at .0043708 and .0007033 respectively.

Against Hold the forward sweeps traded 8.5% and 7.2% higher indirect
error for 30.9% and 17.1% fewer fresh rays. Reverse errors were also
higher. The flashlight peak rose from .008580 to .010112. After the
lamp stopped, two-room mean error rose from .003364 to .003827 and
flashlight error rose from .003456 to .003688.

### Paired sweep cost

Twelve pairs alternated the order of Pipeline and Events on a repeated
64-update out-and-back sweep. Times below are CPU cache milliseconds.
Limiting Go parallelism still uses the same desktop memory system.

| Go parallelism | Two rooms 9 | Two rooms 11 | Flashlight 9 | Flashlight 11 |
| --- | ---: | ---: | ---: | ---: |
| 1 | 2.093 | 1.930 | 1.442 | 1.430 |
| 4 | .729 | .676 | .555 | .558 |
| Default | .616 | .571 | .530 | .525 |

With default parallelism Events won all 12 two-room sweeps and six of
the 12 flashlight sweeps. Flashlight's direct pass rose from .097 to
.133 ms, absorbing most of the savings in Gather, History and Resolve.
The same paired tests also ran with Hold in place of Events.

The first policy tried a sensitive detector that woke 90,491 flashlight
tiles across 32 updates. Paired time rose from .559 to .587 ms. A
more aggressive policy allowing two skipped updates cut that to .475 ms
against .553 ms, but forward flashlight error reached .006539. The
current policy limits consecutive skips to one during motion.

### Do notifications improve the result?

A separate diagnostic build changed only `eventLinks` from four to
zero via a temporary Go overlay. It kept direct changes, periodic checks
and the same motion inputs. Only compare accuracy and sample counts from
this extra run because it overlapped verification work.

| Indirect error | No reverse links | 11 Events | Hold |
| --- | ---: | ---: | ---: |
| Two rooms | .0035923 | .0035116 | .0032378 |
| Two rooms reverse | .0044729 | .0040979 | .0037299 |
| Flashlight | .0075983 | .0055742 | .0052008 |
| Flashlight reverse | .0065735 | .0051547 | .0047989 |

Notifications improved all four scores over checking direct changes
alone. For Flashlight they cut forward error by 26.6%, increasing fresh
rays from 29,464 to 43,940. The two modes do not have the same ray
budget, so this does not establish that these are the best receivers
to wake for the cost.

### Decision

Keep Pipeline as the reference for fast light response. Hold is the
strongest candidate for settled surfaces. It delivers the stationary
saving with 24.125 KiB of extra storage and no reverse graph. There
is still a lamp-on delay and a small static error increase. The next test
should compare notification choices against a staggered schedule at
matched fresh-ray counts, then check the error on newly sampled poses.
Events remains opt-in. Desktop CPU timings alone cannot establish mobile
performance or a lead over Unity or Unreal.

### Reproduce Experiment 11

From `src`, use the Experiment 8 export loop with modes `'selective'`,
`'direct'`, `'pipeline'`, `'hold'` and `'events'`. Run the static holdout
and both directions of the motion test as before. Delta's data is
historical and the retired mode is no longer available in this build.
Use these checks separately from other CPU-intensive jobs.

```powershell
go test -race -count=1 -run '^Test(Events|Hold)' ./integration_testing/gilab
try {
    foreach ($mode in 'paired-hold','paired-events','settled') {
        $env:KAIJU_GI_PROFILE = $mode
        go test -count=1 -v -run '^Test(PipelineStages|EventsSettled)$' ./integration_testing/gilab
    }
    foreach ($mode in 'pipeline','hold','events') {
        $env:KAIJU_GI_PROFILE = $mode
        go test -count=1 -run '^TestTransportProfile$' -cpuprofile "$mode.pprof" ./integration_testing/gilab
        go tool pprof -top "$mode.pprof"
    }
} finally {
    Remove-Item Env:KAIJU_GI_PROFILE
}
```

Repeat the two paired runs with `GOMAXPROCS` set to 1 and 4 for the CPU
limit check. The opt-in tests log per-phase event counters, per-stage
timings and settled-state error. The propagation unit test covers
duplicate subscriptions, a two-hop chain, dimming, accumulated changes
and a donor remap. The motion test checks direct lighting on held tiles,
the fallback after a jump and the refresh deadline.

## Experiment 12 · Importance-ranked event scheduling

Imagine having enough money for one new photograph of every second
wall. Hold photographs a few walls four times each. Uniform spreads
those photos around. Ranked asks which walls just got brighter or
darker, then gives their neighbors first pick. Everyone else can reuse
old directions and look up today's lighting along them.

### Try it

Choose **12 Ranked → Sweep → Rate** in the live cache. Amber means the
tile got at least one new ray. Blue means every direction came from its
cache. Dim tiles reused an earlier spatial update. Pause and step to
see how priority moves. Click **Uniform** to see the staggered pattern.
Turn off Rate to see the result. The footer counts the entire resident
pool, including hidden surfaces. The live lab recalculates demand each
frame, so use the matched test below for exact comparisons.

### What changed

- Only gradual lamp motion activates either scheduler. Both start with
  the number of four-ray batches Hold would request from the current
  cache. Keep a full fresh batch for each cold receiver. Split the
  remaining rays evenly, then distribute the remainder one ray at a
  time. Uniform rotates evenly spaced winners. Both walk each tile's
  cached directions with a separate cursor, consuming cached hits
  before writing any new ones. The ray sequence advances only on fresh
  samples. Neither policy sees the reference or the next hit.
- Ranked uses Experiment 11's reverse links. Each changed donor sends
  the largest per-channel sum of absolute direct and outgoing indirect
  changes, capped at one. A receiver adds 20% of its own signal, scales
  by diffuse reflectance and gives hidden surfaces 40% weight. For
  importance x, allocate by the integer part of `32 x / (0.03 + x)`
  plus six per missed turn. Count 256 priority buckets, find the cutoff
  and rotate ties. A bright event cannot keep winning indefinitely.
- A separate response rule shortens the history on notified tiles.
  When normalized movement reaches 0.08, double the displacement used
  by Experiment 7's history limits, capped at 0.92. A tile can respond
  to a change even when it receives no fresh ray this frame.
- The CSV adds `uniform`, `ranked`, `fresh_budget` and `schedule_ms`.
  The last two are empty while inactive. Queue time covers setup,
  dispatch and allocation inside the existing cache timer. Signal
  detection runs inside the direct prepass. At 8,192 slots Uniform
  adds 32,768 bytes over Hold. Ranked adds 411,648 including Events.
  The existing amd64 SSE2 traversal tests four candidates at once.
  The scheduler, history and final hit checks run in Go. The optional
  arm64 NEON path was not measured here.

### Equal ray comparison

Two rooms and Flashlight use four trajectories of 32 poses each.
Forward and reverse were used during exploration. Jittered moves the
interior poses by up to 40% of a step. Eased accelerates and slows
down with a cubic curve and uses independently seeded probes. We
explored 31 variations of priority, replay and history on the regular
sweeps before adding Eased. Treat these as small laboratory tests.

Start with 96 updates at each endpoint. Verify identical starting
lighting and cache state. Pin the warmed pool for the 32 measured
updates. In an early reverse sweep a single new receiver changed
subsequent budgets. This test counts requests outside the pinned
pool as drops. Normal motion tests below retain unrestricted residency.
Hold supplies only its per-frame fresh batch count to the schedulers.
Check exact fresh and replay counts, residency, repeatability and
timing sums. Direct-light evaluations vary with hit locations and are
reported separately. Equal budgets here refer to hemisphere rays.

Each of six policies runs first once in six rotated rounds. All 9,216
rows cover 256 distinct scene and pose combinations. Repeats measure
timing variation. Quality uses mean absolute indirect error at visible
probes against 4,096 paths per point per pose. Lower is better.
Times are mean CPU cache milliseconds per update on a Windows Ryzen
9 5950X, excluding display preparation, rendering and presentation.

| Policy | Two rooms MAE | Flashlight MAE | Mean MAE | Cache ms | Queue ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Hold | 0.003923 | 0.005012 | 0.004468 | 0.579 | 0 |
| Uniform staggered | 0.003954 | 0.005073 | 0.004514 | 0.614 | 0.018 |
| Ranked | 0.003940 | 0.004725 | 0.004332 | 0.702 | 0.075 |
| Ranked allocation only | 0.003940 | 0.005060 | 0.004500 | 0.698 | 0.072 |
| Uniform plus event response | 0.003954 | 0.004738 | 0.004346 | 0.648 | 0.040 |
| Hold plus speed response | 0.003923 | 0.004747 | 0.004335 | 0.576 | 0 |

The last three are controls in `TestEqualBudget`. Allocation turns
off history acceleration. Response keeps event notifications with
uniform allocation. Speed uses Hold's batches and applies the faster
history response across the whole cache for sufficiently fast gradual
motion. It needs one check per update and no subscriptions.

| Scene and path | Fresh | Replayed | Hold MAE | Uniform | Ranked | Speed |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Two rooms forward | 49,804 | 378,228 | 0.003238 | 0.003203 | 0.003249 | 0.003238 |
| Two rooms reverse | 49,792 | 378,240 | 0.003730 | 0.003835 | 0.003794 | 0.003730 |
| Two rooms jittered | 49,788 | 378,244 | 0.004406 | 0.004351 | 0.004365 | 0.004406 |
| Two rooms eased | 49,712 | 378,320 | 0.004319 | 0.004427 | 0.004351 | 0.004319 |
| Flashlight forward | 53,000 | 379,640 | 0.005201 | 0.005516 | 0.004889 | 0.004837 |
| Flashlight reverse | 52,928 | 379,584 | 0.004799 | 0.004683 | 0.004485 | 0.004562 |
| Flashlight jittered | 52,824 | 379,816 | 0.004961 | 0.005033 | 0.004812 | 0.004779 |
| Flashlight eased | 52,648 | 379,992 | 0.005088 | 0.005060 | 0.004714 | 0.004811 |

Counts are per 32-frame trajectory for every policy. The only drops
were in reverse Flashlight, with 3, 5, 7, 8, 5 and 3 per run in policy
order. Flashlight averaged 14,531 direct evaluations per trajectory for
Hold and Speed, 14,327 for Uniform and 14,806 for Ranked. Worst frames
can still regress. On the jittered flashlight path Ranked's peak error
was 0.010670 against Hold's 0.009143. On the eased path Speed peaked at
0.010872 against Hold's 0.010820.

### Decision

Keep Hold as the control. Leave Ranked opt-in. Across both scenes
Ranked reduced error by 3.0% versus Hold and 4.0% versus Uniform,
at 21.3% and 14.4% higher cache cost respectively. Ranking by itself
lost to Hold. Adjusting history on Uniform captured about 92% of the
improvement from Uniform to Ranked. Speed retained about 98% of
the improvement from Hold to Ranked at essentially unchanged cost.
The 0.003 ms timing difference from Hold is too small to call a win.

In Two rooms, normalized motion stayed below the response threshold.
In Flashlight, Ranked reduced average error by 5.7% at 25.3% more
time. Speed reduced it by 5.3%. It is the strongest candidate to take
forward. Test the effect of history length separately at each bounce,
especially with an emitter that stops, reverses abruptly or passes
behind an occluder. Measure temporal noise and worst frames alongside
mean error. Verify on a phone before committing to an architecture.

### Standard checks and unrestricted motion

The 12 exports cover Hold, Events, Uniform and Ranked in the normal
SSE2, scalar and SSE2 bounds-off configurations. We verified all
64,800 stage sums, all scalar versus SSE2 non-timing results except
storage and traversal flags, and all prior Hold and Events metrics
except timings. The standard studies never activate the new schedule.
All four policies agree on quality and sample counts in each setting.

| Four-ray study | Hold ms | Events ms | Uniform ms | Ranked ms | Ranked scalar ms | Mean error, bounds on |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence | 0.437 | 0.445 | 0.440 | 0.441 | 0.527 | 0.005186 |
| Replay | 0.583 | 0.581 | 0.596 | 0.580 | 0.789 | 0.008144 |
| Light switch | 0.215 | 0.211 | 0.219 | 0.216 | 0.259 | 0.002959 |
| Scaling | 0.756 | 0.758 | 0.769 | 0.754 | 1.187 | 0.004415 |

The standard suite includes ray diagnostics. Ten more rotated Replays
per policy averaged 0.590, 0.598, 0.592 and 0.591 ms respectively.
All first lamp errors were 0.010092. Off crossed 50/90/99% in 1/1/1
updates and on in 1/5/10. Convergence error at 96 averaged 0.004569
at four rays. No Scaling requests were dropped. Across seven static
holdouts, error at 96 was 0.001794 with 0.0000675 flicker. The settled
study averaged 0.001582 error and about 0.245 ms for each of the four
policies after 256 warmup updates. Pipeline averaged 0.340 ms and
0.001574. These last two studies and motion disable ray diagnostics.

| Unpinned forward motion | Hold | Events | Uniform | Ranked |
| --- | ---: | ---: | ---: | ---: |
| Two rooms sweep MAE | 0.003238 | 0.003512 | 0.003203 | 0.003249 |
| Two rooms after stop | 0.003364 | 0.003827 | 0.003696 | 0.003516 |
| Flashlight sweep MAE | 0.005201 | 0.005574 | 0.005516 | 0.004889 |
| Flashlight after stop | 0.003456 | 0.003688 | 0.003625 | 0.003505 |

These are five repetitions of the standard jump, sweep and stop.
The first jump agrees across policies. Without brightness bounds
Ranked sweep error was 0.003304 and 0.004889 respectively. During
the unrestricted reverse flashlight sweep Hold used 52,964 fresh
rays, Uniform 52,968 and Ranked 52,980. The matched test above
removes the divergence. Earlier solvers retained their motion errors
and work counts in both directions.

### Where time went

Across two scenes, twelve paired rounds and three worker settings
(default, one and four), Ranked lost all 72 sweep comparisons with
Hold. At default concurrency, Two rooms took 0.630 ms for Hold and
0.727 ms for Ranked. Flashlight took 0.563 and 0.695 ms. In Flashlight
the direct stage including dispatch grew from 0.107 to 0.222 ms,
while gather rose from 0.199 to 0.210 ms. Changing ray traversal alone
would miss most of the overhead. Timings are desktop cache costs.
No mobile device, Unity or Unreal was measured.

### Reproduce Experiment 12

From `src` use the Experiment 8 export loop with `'hold'`, `'events'`,
`'uniform'` and `'ranked'`. Repeat the Experiment 11 profile commands
with `'paired-uniform'`, `'paired-ranked'` and `'settled'`, and profile
`'hold'`, `'uniform'` and `'ranked'`. Run separately from other CPU jobs.

```powershell
go test -count=1 ./integration_testing/gilab/...
go test -race -count=1 -run '^Test(Ranked|Events|Hold|PipelineParity)' ./integration_testing/gilab
try {
    $env:KAIJU_GI_MOTION = '1'
    $env:KAIJU_GI_HOLDOUT = '1'
    go test -count=1 -v -run '^TestEqualBudget$' ./integration_testing/gilab | Set-Content -Encoding ascii matched.txt
    go test -count=5 -v -run '^TestPredictive(Motion|Clipping)$' ./integration_testing/gilab
    go test -count=1 -v -run '^Test(SelectiveMotionHoldout|DirectMotionQuality|DirectPassTiming|SpatialHoldout)$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION,Env:KAIJU_GI_HOLDOUT
}
```

Each `BUDGET,` record gives scene, trajectory, solver, round, step,
lamp position, fresh rays, cached paths, direct evaluations, cache
ms, queue ms, indirect error, the six stage times in order and dropped
requests. Logging and reference evaluation occur outside cache timing.

## Experiment 13 · Predictive temporal reconstruction

When the beam moves off a table, the wall beside it should lose some
of its bounced light right away. A cached direction tells us which
table patch the wall saw. We can check how much brighter or darker
that same patch has become and correct the wall's old estimate before
mixing in today's samples. We predict the **current** pose from the
previous one. We never look ahead at the scripted motion or reference.

### Try it in the lab

Choose **13 Temporal → Flashlight → Sweep**. Select a wall, isolate
the first bounce and compare it with a higher one. Click **Rate** to
see how the incoming light changed along cached directions. Green
means brighter, coral means darker and dim means little change. Amber
receivers used fresh rays and have no matched difference. The map
shows the signed input to the predictor, before damping, filtering
or the nonnegative clamp. It includes sampling noise. Turn off Rate
to see the lighting. Switch to **Speed** for Experiment 12's cheap
history control or **Hold** for the original batch policy.

### Estimator

1. Keep Hold's selection, directions and direct samples. During the
   normal fully cached gather, accumulate the difference between each
   donor's current direct light and its direct history. Multiply by
   receiver reflectance and divide by the full batch size. Missing
   donors and escapes have no slope. Fresh batches do not read stale
   corrections. The same geometric point can have different emitter
   samples between frames.
2. Use the existing motion measure, lamp displacement in source widths
   plus change in normal. For motion `s`, mix individual history toward
   the previous spatially filtered result by `min(1, 4s)`. This is the
   first experiment to feed that face-local result back into history.
   For the first bounce add the paired difference times half the mix,
   clamp the prediction to zero from below, then blend in fresh lighting.
3. The first bounce can retain up to `0.85 / max(0.01, s)` old batches,
   subject to the existing motion limit. Bounces 2–5 already read
   one-update-old donor data. Ramp their old weight from the motion
   limit to 0.35 batches between 0.05 and 0.20 movement. Apply the
   existing 3×3 face filter with 1.75 to 2 times the normal neighbor
   weights while moving. The footprint is unchanged.
4. The gather completes before any history writes. Only mature patches
   with more than five prior updates and motion below one source unit
   use the predictor. Stops, large jumps, power changes and raw mode
   use the previous update rules. The first-bounce difference buffer
   holds one RGB triple per slot, 98,304 bytes at 8,192 float32 slots.
   It is scratch, so eviction never requires moving a second history.

Coefficients came from three exploratory sweeps of 30, 42 and 42
configurations on the ordinary forward and reverse paths. The trials
varied correction strength, history length by bounce, spatial feedback,
filter weights and extrapolation after filtering. Extrapolating the
filtered output increased frame-to-frame error on the calibration runs.
The jittered, eased and reversal paths were reserved for evaluation.

### Matched results

Each measurement compares four solvers at a four-ray ceiling. After
96 warmup updates at each endpoint, pin the same receiver pool and
verify identical initial state. Every solver processes **515,300 fresh
rays and 3,787,932 cached directions** across ten 32-update sequences.
The test checks both counts and the receiver mapping on every frame.
Hold, Speed and Temporal also match direct evaluation counts, 1,108,678
each. Ranked changes where the rays land and needed 1,110,267. The
only drops were 3, 3, 7 and 3 respectively for Hold, Speed, Ranked
and Temporal in reverse Flashlight. Unrestricted motion runs follow.

Each policy ran first twice in eight rotated repetitions. The 10,240
rows cover 320 distinct scene and pose combinations. Repetition measures
time, with identical errors each round. The path tracer uses 4,096 paths
per visible probe and pose. The change metric is the RGB mean absolute
error (MAE) in the difference between adjacent frames at the same probes.
Exclude frame one of each sequence. During a pause it measures residual
movement of the estimate. During motion it also captures lag and noise.
All timing here is CPU cache time on the Windows Ryzen 9 5950X, excluding
display preparation, rendering and presentation.

| Policy | Mean MAE | Change MAE | Worst frame MAE | Mean cache ms |
| --- | ---: | ---: | ---: | ---: |
| Hold | 0.004499 | 0.002342 | 0.011861 | 0.549 |
| Speed | 0.004395 | 0.002876 | 0.012105 | 0.549 |
| Ranked | 0.004397 | 0.002759 | 0.010670 | 0.655 |
| Temporal | 0.004165 | 0.002202 | 0.012020 | 0.557 |

On the original eight sequences alone the four mean errors were
0.004468, 0.004335, 0.004332 and 0.004095. All previous per-frame
errors and counts for the three controls reproduced exactly. Adding
reversals and pauses still leaves Temporal 7.4% below Hold in average
error, 5.2% below Speed and 5.3% below Ranked. Relative to Hold, the
cost rose 1.5%. Relative to Ranked, the cost fell 14.9%.

| Mean indirect MAE | Hold | Speed | Ranked | Temporal |
| --- | ---: | ---: | ---: | ---: |
| Two rooms forward | 0.003238 | 0.003238 | 0.003249 | 0.003132 |
| Two rooms reverse | 0.003730 | 0.003730 | 0.003794 | 0.003809 |
| Two rooms jittered | 0.004406 | 0.004406 | 0.004365 | 0.004519 |
| Two rooms eased | 0.004319 | 0.004319 | 0.004351 | 0.004353 |
| Two rooms reversal | 0.003491 | 0.003491 | 0.003634 | 0.003432 |
| Flashlight forward | 0.005201 | 0.004837 | 0.004889 | 0.004358 |
| Flashlight reverse | 0.004799 | 0.004562 | 0.004484 | 0.003936 |
| Flashlight jittered | 0.004961 | 0.004779 | 0.004812 | 0.004233 |
| Flashlight eased | 0.005088 | 0.004811 | 0.004714 | 0.004423 |
| Flashlight reversal | 0.005758 | 0.005780 | 0.005679 | 0.005460 |

The reversal test moves at twice the regular speed, turns at frame 13
and holds still on 21–22 and 31–32. Temporal wins all five Flashlight
means. Its reversal peak of 0.012020 exceeds Ranked's 0.010204 and
Hold's 0.011861. Temporal peaked on frame 12, one frame before the
turn. Average error across Two rooms increased 0.32% versus
Hold, although change error fell 11.4%. On the eight pause frames across
both fixtures, change error was 0.002440 for Temporal and 0.002694 for
Hold. This small test cannot establish a general flicker guarantee.

### Where the improvement came from

A separate run disabled one component at a time with Go test overlays.
It checked fresh rays, cached directions and direct counts against the
main run on all ten sequences. The full and Hold anchors reproduced the
per-frame quality results. These rows measure quality only.

| Temporal variant | Mean MAE | Change MAE | Worst frame MAE |
| --- | ---: | ---: | ---: |
| No paired first-bounce correction | 0.004335 | 0.002098 | 0.010964 |
| No previous spatial result in the prior | 0.004315 | 0.002194 | 0.012497 |
| Original 3×3 neighbor weights | 0.004189 | 0.002272 | 0.012119 |
| Full predictor | 0.004165 | 0.002202 | 0.012020 |

The matched donor correction reduced mean error by 3.9% relative to
disabling it, while increasing change error by 4.9% and peak error
by 9.6%. Feeding back the previous spatial result helped about as much
with mean error. The stronger 3×3 filter made a smaller contribution.
These effects interact and cannot simply be added together.

### Standard studies and unrestricted motion

The four-ray results below include diagnostics. The full 12 exports
cover SSE2, scalar and SSE2 with brightness bounds disabled for all
four methods. We verified the six timing stages on 64,800 updates,
scalar versus packed non-timing parity except storage and traversal
flags, and historical control parity for Hold and Ranked. All four
methods used the same sample counts and produced the same lighting
within each configuration. These standard poses leave the predictor
inactive, so differences in their timings include ordinary run variation.

| Study | Hold ms | Speed ms | Ranked ms | Temporal ms | Temporal scalar ms | Mean MAE with bounds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Convergence | 0.450 | 0.454 | 0.434 | 0.433 | 0.529 | 0.005186 |
| Replay | 0.615 | 0.620 | 0.685 | 0.628 | 0.891 | 0.008144 |
| Light switch | 0.220 | 0.263 | 0.215 | 0.208 | 0.273 | 0.002959 |
| Scaling | 0.891 | 0.918 | 0.911 | 0.872 | 1.380 | 0.004415 |

Ten rotating Replay repeats per policy averaged 0.577, 0.576, 0.582
and 0.576 ms respectively. Lamp jump error started at 0.010092. Light
off crossed 50/90/99% in 1/1/1 updates and on in 1/5/10. The seven
static holdouts averaged 0.001794 error at update 96 and 0.0000675
flicker for all four policies. After 256 warmup updates, the stationary
stress test averaged 0.001582 error and 0.237–0.239 ms. These holdout,
settled and motion tests disable per-ray diagnostics.

| Unrestricted forward motion MAE | Hold | Speed | Ranked | Temporal |
| --- | ---: | ---: | ---: | ---: |
| Two rooms moving | 0.003238 | 0.003238 | 0.003249 | 0.003132 |
| Two rooms stopped | 0.003364 | 0.003364 | 0.003516 | 0.003377 |
| Flashlight moving | 0.005201 | 0.004837 | 0.004889 | 0.004358 |
| Flashlight stopped | 0.003456 | 0.003040 | 0.003505 | 0.003294 |

These use the original five runs with jumps, 32 moving updates and
16 settling updates. The initial jump agrees across all four methods.
Temporal sweep error with brightness bounds off reached 0.003223 and
0.004358 respectively. The original solvers retained their motion
errors and counts in both directions. Longer stops resume adaptive
sampling, so counts can diverge. For example, after Flashlight stopped,
Speed used 73,274 fresh rays and Temporal used 68,309.

### CPU cost

Twelve alternating paired sweeps per scene with default concurrency,
one and four workers gave Temporal the faster time in 10 of 72 pairs.
At default concurrency in Two rooms, Hold took 0.630 ms and Temporal
0.645 ms. In Flashlight they took 0.544 and 0.563 ms. Of the latter
difference, gather grew by about 0.006 ms, history by 0.008 ms and
resolve by 0.005 ms. On one worker Temporal took 2.453 and 2.039 ms,
compared to Hold's 2.369 and 2.011 ms. These are desktop CPU tests.
They do not establish performance on a 2020 phone or an advantage
over Unity or Unreal.

### SIMD history experiment

The main comparison uses the portable history update and existing
packed ray traversal. A separate amd64 build tag, `gilab_temporal_sse`,
enables an SSE2 blend of the last four RGB layers. Three four-float
operations cover exactly twelve channels. The first bounce retains its
own correction. Other architectures and the `purego` and `F64` builds
keep the Go implementation.

In an isolated comparison, 24 paired rounds per fixture and worker
setting checked equal slot state and output at the end of each round.
SSE2 won 105 of 144 sweep pairs. It reduced history time by 5–10%.
At default concurrency the complete update changed from 0.642 to
0.630 ms in Two rooms and 0.499 to 0.496 ms in Flashlight. At four
workers Flashlight went from 0.752 to 0.753 ms. This small and
inconsistent total saving is why the kernel remains opt-in. After
extracting the blend, we repeated all 10,240 matched rows in each
build. Every non-timing field, including direct counts, MAE and
change MAE, matched the original output at the logged precision.

From `src` compare the two builds at matched budgets with
`KAIJU_GI_MOTION` set to 1. Run the second test without the tag
to collect the portable control.

```powershell
go test -count=1 -tags gilab_temporal_sse -run '^TestTemporal' ./integration_testing/gilab
go test -count=1 -tags gilab_temporal_sse -v -run '^TestEqualBudget$' ./integration_testing/gilab
```

### Decision and reproduction

Keep Temporal available for moving lights and Hold as the lightweight
reference. The next question is how to recognize an unreliable
correction. Test reducing the gain when the same receiver's hits
disagree, especially during fast motion near beam edges. Compare with
the zero-correction control above, especially at reversals, and add
moving occluders before generalizing beyond fixed geometry.

Run the Experiment 12 commands from `src`. The matched test now logs
`hold`, `speed`, `ranked` and `temporal` and appends change MAE after
the dropped count. For standard exports use the Experiment 8 loop with
these same four names and the corresponding CLI flags. For the profile
runs use `paired-speed`, `paired-ranked`, `paired-temporal` and `settled`.
Use each of the four solver names for `TestTransportProfile`. Add
`Temporal` to the race test pattern. The standard CSV appends `speed`
and `temporal` as exclusive policy flags. Replay includes lamp jumps.
To exercise continuous prediction use the live Sweep or the motion tests.

## Experiment 14 · Confidence-weighted predictive reconstruction

**The biggest improvement came when the source was blocked.** Imagine a
lamp behind a sliding door. Four directions from one tile can miss the
door entirely. The room's other tiles may already know the lamp has
disappeared. This experiment uses both signals to predict the bounce
lighting while later bounces still reflect the previous frame.

In **14 Confidence**, choose **Flashlight → Shutter → Rate**. Shutter
starts the sweep. The blue outline marks an absorbing rectangle. You
can see the receivers behind it as it blocks light. Green means strong
agreement, blue intermediate confidence, coral weak confidence and amber
a fresh batch. Turn off Rate for the lighting. Click **14 Confidence**
again during the sweep to switch back to Temporal. Toggle Shutter off
to leave just the lamp moving.

### What changes

- Hold still chooses the rays. Keep the permanent surface behind a
  blocked path in the direction ring. For a replay that could cross
  the shutter, recover the exact ray and its distance to the backing
  face. Test the previous and current rectangles so a blocked donor
  contributes zero on the correct side of the difference. No second
  scene traversal is needed. Moving the shutter alone wakes the cache.
- Each receiver compares the old and new direct RGB of the same cached
  donors. For signed luminance differences, let S be their sum, A the
  sum of magnitudes and Q the sum of squares. Average
  `abs(S)/(A + .001)` and `min(1, S²/(2Q + .000001))` to get W.
  Opposing votes cancel. One large change has less support than two
  similar ones. Set confidence to `(.25 + .75 W) P/(P + .2 abs(Y))`
  with P the last resolved first-bounce luminance plus .002 and Y the
  luminance of the reflected RGB correction. A fresh batch gets zero.
  Multiply Temporal's half-strength correction by twice this confidence.
- Only when the shutter changes, sum the old and new direct luminance
  over resident tiles, combining 64-tile blocks in fixed order. The
  shared change D is `(new - old)/(max(new, old) + .0005 × tiles)`.
  Scale the prior for bounce one by `1 + D × (1 - confidence)`.
  Bounces two through five read older donors. Scale their resolved prior
  by `clamp(1 + 1.5 D, .05, 2)` and the blended result by `1 + .75 D`.
  The direct channel keeps Hold's values. This sum depends on which
  surfaces the cache contains. It is a heuristic for one light.

### Equal rays, including moving occluders

Two rooms uses a horizontal shade under the ceiling light. Flashlight
uses a vertical screen across the cone. Both are black on both sides.
The path tracer uses the same moving geometry and preserves the random
stream after interception. Tests compare the shutter to two ordinary
absorbing faces, retrace cached directions through ring wrap and check
that returning to a fixed-light pose reproduces its reference.

The original five lamp paths run unchanged. **Shutter** adds the blocker
to Forward with identical probe and reference seeds. **Crossing** keeps
the light fixed and reverses the blocker after frame 16. It was held
out of parameter tuning. Forward, reverse and shutter informed tuning.
Each of the 14 sequences has 32 updates and eight rotating repetitions.
Repeats measure CPU variability. They repeat the same lighting samples.

| Solver | Mean RGB MAE | Worst frame MAE | Change MAE | Mean cache ms |
|---|---:|---:|---:|---:|
| Hold | .00505886 | .01411124 | .00264300 | .59985 |
| Ranked | .00488270 | .01426567 | .00317500 | .72091 |
| Temporal | .00461180 | .01330746 | .00255098 | .62600 |
| Confidence | .00411959 | .01165552 | .00236802 | .64173 |

Change MAE measures how much the estimated RGB change misses the
reference RGB change, excluding frame one. Lower is better throughout.
All 14,336 updates passed per-frame fresh and cached count checks. One
pass per solver used 734,012 fresh rays and 5,290,564 cached directions.
Hold, Temporal and Confidence made 1,567,385 direct evaluations each.
Ranked chose different rays and needed 1,569,911. With residency frozen,
three requests went unserved for each of the first group and seven for
Ranked. None were dropped in the shutter runs.

| Motion | Hold MAE | Ranked MAE | Temporal MAE | Confidence MAE | Confidence ms |
|---|---:|---:|---:|---:|---:|
| Original five paths | .00449911 | .00439714 | .00416543 | .00404807 | .6250 |
| Lamp and shutter | .00629224 | .00568948 | .00570014 | .00403245 | .6818 |
| Fixed lamp and shutter | .00662421 | .00650374 | .00575526 | .00456431 | .6855 |

Confidence reduced mean error against Temporal in every sequence. The
gain averaged 2.8% on the original paths and 25.0% across both blocker
paths. Change error on the blocker paths fell from .00342316 to .00296069.
Hold still beat Confidence on Two rooms reverse, jittered and eased.
For Confidence, adding the shutter to Forward raised cache time from
.626 to .682 ms, including a gather increase from .231 to .280 ms.
The changed visibility also changes fresh-ray demand between paths.
Only comparisons **within** a path hold the budget fixed.

The mean hides short reversals. In the Flashlight crossing, Confidence
cut frame 13 error from Temporal's .012306 to .001057. Two frames later
it scored .007737 against Temporal's .002812. A correction that helps
while the beam is blocked can hurt as the shadow changes.

### Which part mattered?

A separate test overlay ran one deterministic pass, matching all ray,
direct and dropped counts to the corresponding controls. The constant
variants override paired confidence in both the local correction and
the first-bounce prior. They retain the shared adjustment to later
bounces. The half-gain variant only halves the local RGB correction.

| Variant | All MAE | Change MAE | Lamp and shutter MAE | Fixed lamp crossing MAE |
|---|---:|---:|---:|---:|
| Temporal | .00461180 | .00255098 | .00570014 | .00575526 |
| Local confidence alone | .00446818 | .00248183 | .00543485 | .00560202 |
| Shared change, fixed confidence .5 | .00419082 | .00241782 | .00418326 | .00432531 |
| Shared change, fixed confidence 1 | .00428815 | .00258177 | .00439597 | .00409740 |
| Both signals, half gain | .00424984 | .00233913 | .00423349 | .00476874 |
| Both signals, full confidence weighting | .00411959 | .00236802 | .00403245 | .00456431 |

The shared signal did most of the work on moving shadows. Fixed .5 was
within 1.8% of the complete predictor overall. On the held-out crossing,
fixed 1 won mean error and cut the worst frame from .011656 to .006726.
Half gain produced the smallest overall change error. The best response
depends on whether the source itself moves. This is worth testing on
new scenes before adopting a more complex estimator.

### Other measurements

We reran the four policies with packed traversal, scalar traversal and
packed traversal with brightness bounds off. The 64,800 standard updates
passed stage-sum checks and reproduced the prior controls. At a given
bounds setting, lighting and transport counts matched across policies.
The standard studies have no continuous sweeps.

| Four-ray study | Hold ms | Ranked ms | Temporal ms | Confidence ms | Confidence scalar ms | Mean MAE with bounds |
|---|---:|---:|---:|---:|---:|---:|
| Convergence | .446 | .436 | .441 | .439 | .526 | .005186 |
| Replay | .718 | .587 | .592 | .585 | .794 | .008144 |
| Light switch | .256 | .228 | .218 | .213 | .259 | .002959 |
| Scaling | .823 | .758 | .760 | .762 | 1.179 | .004415 |

- Ten rotating Replay runs gave median cache times of .595, .593,
  .592 and .593 ms for Hold, Ranked, Temporal and Confidence. The first
  lamp jump scored .010092 for all four. Prefer the repeats over the
  unusually slow single Hold export. Lamp-off t50/t90/t99 were 1/1/1
  updates and lamp-on took 1/5/10.
- Settled MAE was .001582 for all four. The independent spatial holdout
  averaged .002153. In the five forward motion runs, Confidence scored
  .003124 and .004095 on the Two rooms and Flashlight sweeps. Removing
  bounds changed these to .003211 and .004095. The separate reverse
  runs scored .003798 and .003830 with bounds. The legacy runs allow
  changes in residency and work after stopping.
- In paired sweep tests with default concurrency, Confidence took .677
  and .596 ms versus Hold's .630 and .564. At one Go processor it took
  2.352 and 1.615 ms versus 2.115 and 1.445. At four it took .819 and
  .629 versus .757 and .577. Default paired gather increased from .209
  to .237 ms in Two rooms and .203 to .224 ms in Flashlight.
- The default amd64 build uses SSE2 traversal. Confidence arithmetic
  runs in Go. Enabling the optional `gilab_temporal_sse` history blend
  reproduced every non-timing field in the matched test. That verification
  ran alongside other checks, so use it for parity only. Confidence adds
  33,792 bytes over Temporal at 8,192 float32 slots. The largest measured
  Confidence solver allocation was 5,012,096 bytes with packed traversal
  in Scaling.

These timings measure cache updates on a Windows Ryzen 9 5950X. They
exclude final reconstruction for the camera, drawing, upload and reference
tracing. The shutter only tests transport visibility. It does not receive
or reflect light, change the camera surface or test arbitrary moving
meshes. There are no mobile, Unity or Unreal measurements here.

### Reproduction and next decision

Use the Experiment 12 commands from `src` with `hold`, `ranked`,
`temporal` and `confidence` for the four exports and transport profiles.
Use `paired-ranked`, `paired-temporal`, `paired-confidence` and
`settled` for profiling. The standard CSV adds a `confidence` flag.
For continuous motion use the live lab or run the following commands.
The two shutter paths use 4,096 reference paths per probe per pose.

```powershell
$env:KAIJU_GI_MOTION = '1'
go test -count=1 -v -run '^TestEqualBudget$' ./integration_testing/gilab
go test -count=1 -v -tags gilab_temporal_sse -run '^TestEqualBudget$' ./integration_testing/gilab
Remove-Item Env:KAIJU_GI_MOTION
```

Keep Confidence as the quality option and Hold as the cost reference.
Next, test two independently lit rooms with a blocker in only one.
Measure false darkening in the untouched room. Compare the current
shared signal to a separate signal per light or connected region and
a fixed-gain control. The speed target is Temporal's cache time at the
same error and ray budget as Confidence.

## Experiment 15 · Spatially localized predictive light transport

**Which part of a scene should react to a shadow?** Imagine a flashlight
sweeping from a red wall to a white wall. The total amount of light can
stay nearly constant while one side of the room gets darker and the other
gets brighter. Experiment 14 gives the whole cache one correction when a
shutter moves. Localized predicts a separate change for each group of
surfaces, including when just the lamp moves.

In the live lab select **15 Localized → Flashlight → Shutter → Rate**.
The blue outline is the screen. Mint predicts a gain, coral a loss and
dark tiles little change. Select a patch to see the signed percentage.
Turn off Rate to view the lighting. Click Shutter again to keep just
the lamp moving. Click **15 Localized** again to return to Confidence.
The sealed-room test below is a separate automated fixture.

### The predictor

1. Partition each face into regions with a target width of two metres.
   Double the target until the scene fits 128 regions. A region never
   crosses a face boundary. If even one region per face would exceed
   the cap, keep the receiver's own confidence correction only.
2. Wait for an average of 12 stored directions per resident. On the first
   eligible update, count up to 16 of the most recent intersections per
   receiver. A hit on B from A connects donor B to receiver A. Divide by
   all sampled directions at A, including escapes and covered hits that
   contribute zero, then multiply by A's reflectance luminance. This
   builds a small matrix from the normal Hold samples. No room labels,
   extra training rays or reference lighting enter the predictor.
3. Average the previous and current direct luminance of mature samples
   within each region, excluding new tiles without history. Pass both
   fields through the same matrix twice. This estimates how a change at
   one surface affects another through an intermediate bounce. The matrix
   stores permanent geometry behind the shutter. Actual direct lighting
   and the full gather still test moving visibility every update.
4. For projected values old and new, let d be new minus old. Use
   `min(1, d / (old + .5 × max(0, d) + .00035))` as the regional change.
   The dark floor suppresses noise, and the midpoint damps brightening.
   Substitute this signal for D in Experiment 14's confidence reconstruction.
   Direct lighting, the RGB donor differences and the ray scheduler are
   unchanged. Rediscovering the view or resetting the live history
   invalidates training.

The matrix is a fixed estimate for one set of visible receivers. During
motion, temporarily blocked links can still influence the projected
ratio. The dense design caps the transfer weights at 64 KiB in float32,
plus the region map, paired fields, per-slot display values and metadata.
A highly fragmented scene can lose the regional benefit altogether.

### Equal-ray comparison

We repeated Experiment 14's 14 sequences with the same 4,096 reference
paths per probe per pose. Each sequence has 32 updates and eight rotating
runs. Forward, reverse and the moving-lamp shutter informed the choice
of propagation depth and response. Jitter, easing, reversal and the
fixed-lamp crossing were left out of tuning. Repeats reuse the same
lighting samples. Timings are for the CPU cache on a Windows Ryzen 9
5950X. They exclude view preparation, rendering and the reference tracer.

| Policy | Mean RGB MAE | Worst frame MAE | Change MAE | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Hold | .00505886 | .01411124 | .00264300 | .8782 | 1.218 |
| Temporal | .00461180 | .01330746 | .00255098 | .9029 | 1.227 |
| Confidence | .00411959 | .01165552 | .00236802 | .9249 | 1.255 |
| Localized | .00360807 | .01103102 | .00230341 | .9967 | 1.358 |

All 14,336 measured updates matched per pose for resident set, fresh
rays, cached directions, direct evaluations and dropped requests. One
pass through the 448 poses per solver used 734,012 fresh rays, 5,290,564
replays and 1,567,385 direct evaluations. Each solver dropped three
requests under frozen residency. All earlier control errors reproduced
exactly. Change MAE measures error in the frame-to-frame RGB difference
and excludes the first update of each sequence. Lower is better.

| Motion | Hold MAE | Temporal MAE | Confidence MAE | Localized MAE |
|---|---:|---:|---:|---:|
| Lamp alone, five paths | .00449911 | .00416543 | .00404807 | .00347210 |
| Moving lamp and shutter | .00629224 | .00570014 | .00403245 | .00348202 |
| Fixed lamp and crossing shutter | .00662421 | .00575526 | .00456431 | .00441399 |

Localized won 11 sequences. The largest gains were in Flashlight,
where mean error fell 22.1% against Confidence. Two rooms improved
2.9% on average, but its change error rose from .001823 to .001842.
In Two rooms, Hold won jitter and easing, and Confidence won reversal.
Localized's first update including training averaged 1.281 ms versus
.969 ms for Confidence. The remaining updates averaged .988 versus
.924 ms. The history stage including projection accounted for most of
the difference, .250 versus .178 ms across all poses. Compare timings
within this run because desktop load varies between experiments.

### Can a moving shadow affect a sealed room?

A closed wall splits one uniform ceiling emitter into two independently
visible 80 cm panels. A shade crosses only the left panel. The control
moves the same shade above the ceiling to preserve the motion signal.
The right-hand reference stays identical, and its direct field and
ray choices match the control. Spill measures the absolute difference
between the two right-room indirect estimates. Zero means the left
shutter caused no measurable change at the right probes. It does
not imply perfect lighting or zero noise.

| Policy | Left MAE | Left change MAE | Right MAE | Mean spill | Peak spill | Cache ms |
|---|---:|---:|---:|---:|---:|---:|
| Hold | .014437 | .005445 | .013516 | 0 | 0 | 1.041 |
| Temporal | .013899 | .006378 | .013322 | 0 | 0 | 1.047 |
| Confidence | .012583 | .006074 | .013665 | .002307 | .008176 | 1.107 |
| Localized | .011807 | .007683 | .013284 | 0 | 0 | 1.152 |

Across 37 left and 56 right probes, the four methods matched all
1,024 measured updates. Each 32-frame pass used 70,612 fresh rays,
393,772 replays and 269,099 direct evaluations, with zero drops.
Localized removed the false response in the sealed room and reduced
left-room mean error 6.2% versus Confidence. **Left-room change error
rose 26.5%.** A spatially correct prediction can still react too
strongly to a noisy measurement.

### Component checks

The pilot runs scanned 49 combinations of propagation depth, dark
floor, gain and confidence on six of the 14 sequences. On the other
eight sequences, mean error went from .004345 for Confidence to .003857
for Localized, an 11.2% reduction. These paths use the same two scenes.
A broader test needs genuinely different geometry and lighting.

An independent overlay kept the ray schedule and direct work fixed.
The pooled control averages regional direct observations before applying
the same response curve and supplies that value everywhere. One and
three passes change only the number of matrix applications. Fixed .5
uses constant confidence for paired corrections.

| Variant | Mean MAE | Change MAE | Lamp and shutter | Fixed lamp crossing |
|---|---:|---:|---:|---:|
| Pooled | .00446449 | .00245080 | .00409195 | .00460171 |
| One pass | .00406359 | .00268500 | .00383644 | .00460670 |
| Three passes | .00375112 | .00230609 | .00366557 | .00446407 |
| Two passes, fixed .5 | .00363856 | .00234879 | .00351039 | .00416593 |
| Two passes, Localized | .00360807 | .00230341 | .00348202 | .00441399 |

The fixed response was only 0.85% worse overall and had a smaller
worst frame (.007645 versus .011031). In the separate sealed fixture
it preserved zero spill but increased left-room change error to .008067.
One and three passes there scored .008708 and .007893. Keep fixed
confidence as a control. It cannot by itself address the shaded side's
frame-to-frame error.

### Performance and regression checks

The standard harness runs Convergence with six ceilings plus Replay,
Light switch and Scaling. We ran packed traversal, scalar traversal
and packed traversal without brightness bounds for all four solvers.
The standard scenes contain jumps and stops. Use the continuous motion
tests for the regional predictor.

| Four-ray study | Hold ms | Temporal ms | Confidence ms | Localized ms | Localized scalar traversal ms | Mean MAE with bounds |
|---|---:|---:|---:|---:|---:|---:|
| Convergence | .551 | .533 | .554 | .552 | .663 | .005186 |
| Replay | .814 | .739 | .796 | .815 | 1.098 | .008144 |
| Light switch | .284 | .273 | .282 | .279 | .351 | .002959 |
| Scaling | 1.090 | 1.052 | 1.071 | 1.097 | 1.613 | .004415 |

- All 64,800 stage sums passed. The prior controls reproduced their
  lighting and work counts. Ten rotating Replay runs per solver gave
  median cache times of .841, .845, .828 and .841 ms in table order.
  The first lamp jump scored .010092 for all four. Lamp off took
  1/1/1 updates to t50/t90/t99 and lamp on took 1/5/10.
- The seven stationary fixtures averaged .001582 settled error and
  .002153 / .001794 on the independent 32 / 96 update holdout for all
  four policies. Localized used 2,368,467 solver bytes at peak in Replay,
  65,793 more than Confidence. Scaling peaked at 5,043,840 bytes in
  Localized. The largest column grids triggered the region cap.
- The five forward motion runs with unfrozen residency scored .003118
  and .002881 on the Two rooms and Flashlight sweeps. Without brightness
  bounds these became .003189 and .002881. Separate reverse sweeps
  scored .003674 and .003022 with bounds. Existing control results
  matched Experiment 14, including work counts.
- Twelve paired sweeps per scene gave Localized .995 and .911 ms versus
  Hold's .857 and .801 at default concurrency. At one Go processor,
  Localized took 3.187 and 2.096 ms versus 2.792 and 1.766. At four,
  it took 1.161 and 1.352 versus 1.012 and 1.140. The separate CPU
  profile attributed 43% of samples to gather including its callees.
  Profile samples across workers are distinct from elapsed stage times.

### SIMD and portability

The amd64 float32 build adds SSE2 for paired propagation. It reads
contiguous receiver weights for each donor, processes old and new values
together and handles the remaining receivers individually. This keeps
the same summation order as Go. The existing packed ray traversal is
a separate kernel. The optional temporal blend remains independent.

| Regions | Go ns per pass | SSE2 ns per pass | Speedup |
|---:|---:|---:|---:|
| 32 | 766 | 228 | 3.36× |
| 64 | 3,126 | 850 | 3.68× |
| 128 | 12,004 | 3,341 | 3.59× |

Medians of three 250 ms runs, zero allocations.
The portable path is selected by `gilab_local_go`, `purego`, `F64` or
other architectures. The GI package cross-compiled for Android ARM64
with and without the existing `gilab_neon` traversal option. Regional
propagation on ARM64 uses Go. No mobile hardware was timed.

The portable transfer reproduced every non-timing field on 14,336
motion and 1,024 isolation updates. A separate overlay alternated
both implementations within the same process and checked the resolved
fields after each sweep. SSE2 won 43 of 72 pairs. Mean full cache time
went from 1.102 to 1.095 ms in Two rooms and .967 to .957 ms in
Flashlight. That is only 0.8% faster on average. Static pairs, with
the predictor inactive, also varied by several microseconds. Treat
the complete-update difference as small and noisy.

### Reproduction

Use the Experiment 12 commands from `src` with `hold`, `temporal`,
`confidence` and `localized` for the standard exports and transport
profiles. Use `paired-temporal`, `paired-confidence`, `paired-localized`
and `settled` for the stage tests. The standard CSV adds a `localized`
flag. Run timing comparisons separately from other CPU work.

```powershell
go test -count=1 ./integration_testing/gilab/...
go test -count=3 -run '^TestLocalizedTransfer$' -bench '^BenchmarkLocalizedTransfer$' -benchtime=250ms -benchmem ./integration_testing/gilab
try {
    $env:KAIJU_GI_MOTION = '1'
    go test -count=1 -v -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
    go test -count=1 -v -tags gilab_local_go -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION
}
```

### Decision

Keep Localized available for quality comparisons. Hold remains the
lower-cost baseline. In a follow-up, test whether the darkening and
brightening measured by a region persist across independent subsets of
its donors. Reduce gain when the subsets disagree. Score the affected
side of the sealed fixture first, and require the other side to remain
unchanged. Measure the cost of collecting regional totals in parallel
during gather. The present results establish neither mobile frame rate
nor an advantage over Unity or Unreal.

## Experiment 16 · Confidence-guided regional propagation

**How do we tell a moving shadow from a lucky ray?** Split the patches
on a wall into two sets. Ask each set how the wall's bounced light has
changed. If both see the same darkening, follow the shadow faster. If
only one sees it, keep more of the previous lighting. Both sets come
from the same ray budget.

In **16 Guided → Flashlight → Shutter → Rate**, mint means high trust,
blue intermediate and coral low. Dim tiles have no regional prediction
available. Select a tile to inspect the percentage. Turn off Rate to
see the lighting or click **16 Guided** again to compare with Localized.
The percentage measures agreement. Both sets can still be wrong.

### How the estimate works

1. Reuse Experiment 15's surface regions, learned transfer weights and
   two propagation passes. For each gather block, pack the previous
   and current direct luminance, region and a stable hash bit of the
   virtual patch ID. Skip tiles with no history. This costs 12 bytes
   per slot in float32. Workers write disjoint ranges. After gather,
   reduce in slot order and normalize both sets by the region's total
   sample count, so their sum gives the original regional average.
2. Transport four values together, old and new from each set. Keep
   both one-hop and two-hop results. For two-hop differences a and b,
   use signal d = a + b and disagreement e = a − b. With floor
   f = .015 × previous brightness + .00005, trust is
   `d² / (d² + 2e² + f²)`. Opposing changes or a nearly dark region
   get little trust. The sets share a visibility estimate and can agree
   on the same mistake, so the response uses half this score.
3. Compute the reconstruction weights once per region. The two-hop
   fractional change uses the Localized midpoint and a gain of .65
   plus the response, clamped after gain to [−1, 1]. The first bounce
   takes 65% of its estimate from the sharper one-hop change and 35%
   from the two-hop prediction. A paired RGB difference from replayed
   rays replaces 12–33.5% of that prediction when available. Later
   bounces use the two-hop signal with a slower history update.
   Guided skips Localized's individual confidence votes.
4. Keep the direct channel, ray choices, shutter tests and brightness
   bounds intact. The predictor uses Temporal while waiting for 12
   stored directions per resident on average or when the region cap
   would require merging faces. View rediscovery invalidates training.
   On stationary frames the shared Hold policy still applies.

### Equal-ray results

Same 4,096-path reference per probe and pose as Experiment 15. Eight
rotating runs replay the same 14 sequences of 32 updates. Every one
of the 14,336 updates matched on residency, fresh and cached rays,
direct work and drops. Each solver used 734,012 fresh rays, 5,290,564
replays and 1,567,385 direct evaluations per pass, with three dropped
requests. Earlier control errors reproduced exactly. Cache times are
from this run on a Windows Ryzen 9 5950X, excluding rendering, view
preparation and reference tracing.

| Policy | Mean RGB MAE | Worst frame MAE | Change MAE | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Temporal | .00461180 | .01330746 | .00255098 | .6979 | .996 |
| Confidence | .00411959 | .01165552 | .00236802 | .7163 | 1.019 |
| Localized | .00360807 | .01103102 | .00230341 | .7789 | 1.126 |
| Guided | .00362063 | .00861902 | .00172557 | .7362 | 1.064 |

**Guided had the lowest change error in every sequence.** This measures
how closely the frame-to-frame RGB difference follows the reference.
It penalizes missing a real change as well as inventing a false one.
The first frame of each sequence is excluded from this metric.
Compared with Localized, Guided reduced change error 25.1%, worst
frame error 21.9% and mean cache time 5.5%. Mean RGB error rose 0.35%.
History time including projection fell from .196 to .157 ms. The first
update including training averaged .966 ms for Guided, then .729 ms
on subsequent updates.

| Motion | Temporal MAE | Confidence MAE | Localized MAE | Guided MAE |
|---|---:|---:|---:|---:|
| Lamp alone, five paths | .00416543 | .00404807 | .00347210 | .00346973 |
| Lamp and shutter moving | .00570014 | .00403245 | .00348202 | .00362984 |
| Fixed lamp, crossing shutter | .00575526 | .00456431 | .00441399 | .00436594 |

Guided won six of 14 sequences on mean RGB error. In Flashlight it
won forward, reverse, jitter, shutter and crossing, losing easing and
reversal to Localized. In Two rooms it won only forward. With the
lamp and shutter moving together in Two rooms, error rose from .003784
to .004343 against Localized. Overall, Guided improved Flashlight
by 3.6% but worsened Two rooms by 3.5% against Localized.

Pilot sweeps explored 94 settings on forward, reverse, moving lamp
with shutter and the sealed fixture. The final gain is bounded for
extreme changes. Across the eight sequences excluded from tuning
(jitter, easing, reversal and fixed-lamp crossing), mean error was
.003868 for Guided versus .003857 for Localized. Change error fell
from .002536 to .001925. These are new paths in the same two scenes.

### Sealed-room stress test

The left panel is shaded. The right panel has no line of sight to the
shutter. Spill measures what changes in the right room compared with
the same motion above the ceiling. Each 32-frame pass matched at 70,612
fresh rays, 393,772 replays, 269,099 direct evaluations and zero drops.
The 1,024 measured updates again used eight runs per policy.

| Policy | Left MAE | Left change | Right MAE | Right change | Mean spill | Cache ms |
|---|---:|---:|---:|---:|---:|---:|
| Temporal | .013899 | .006378 | .013322 | .005579 | 0 | .775 |
| Confidence | .012583 | .006074 | .013665 | .005758 | .002307 | .812 |
| Localized | .011807 | .007683 | .013284 | .005682 | 0 | .871 |
| Guided | .012270 | .006415 | .012438 | .003681 | 0 | .822 |

Guided preserved zero measured spill on every frame. Left change
error improved 16.5% against Localized but remained 5.6% above
Confidence. Left mean error increased 3.9% versus Localized. The
untouched side had the lowest mean and change errors with Guided.

### What did confidence contribute?

One extra pass through the matched sequences and sealed fixture kept
the Guided reconstruction and changed only the trust input. Fixed .5
is constant everywhere. Gain only varies the two-hop gain, leaving
the history and RGB blend at .5 trust. Blend only does the converse.
Fixed 1 always uses the highest response. The four original controls
reproduced their errors. These runs measure quality only.

| Variant | Mean MAE | Change MAE | Worst frame | Left change | Right spill |
|---|---:|---:|---:|---:|---:|
| Fixed .5 | .00363625 | .00173635 | .00862680 | .006594 | 0 |
| Gain only | .00365189 | .00176067 | .00977547 | .006526 | 0 |
| Blend only | .00363784 | .00171550 | .00841321 | .006499 | 0 |
| Fixed 1 | .00360251 | .00193422 | .00855153 | .007447 | 0 |
| Guided | .00362063 | .00172557 | .00861902 | .006415 | 0 |

Most of the stability improvement survives with a constant response.
Compared with fixed .5, adaptive trust reduced mean error 0.43% and
change error 0.62%. Fixed 1 actually achieved the lowest mean error
but raised change error 12.1% versus Guided. The split vote alone
does little to explain the improvement over Experiment 15.

### Did smoothing delay the result?

For frames 4 through 29, rescore each estimate against the same probes
from three frames earlier through three frames later. All 10,192
comparisons used the original motion paths. At zero offset every error
reproduced. A positive offset below means that earlier reference
lighting matched better. This estimates a shift in the lighting
signal, which can also reflect bias or noise.

| Best reference offset in frames | Temporal | Confidence | Localized | Guided |
|---|---:|---:|---:|---:|
| All sequences | +2 | +1 | 0 | 0 |
| Moving lamp alone | +2 | +2 | 0 | 0 |
| Lamp and shutter moving | +3 | +1 | 0 | +1 |
| Fixed lamp, crossing shutter | +1 | 0 | 0 | 0 |

Guided matched the previous frame slightly better when the lamp and
shutter both moved (.003453 versus .003509). In Two rooms alone that
gap was larger (.003604 versus .004191), and Localized also matched
one frame earlier best. The combined average hides a local delay.

### Regression checks and cost

The standard studies use fixed poses and jumps. Their lighting should
remain unchanged. The continuous-motion comparisons above exercise
the predictor.

| Four-ray study | Temporal ms | Confidence ms | Localized ms | Guided ms | Guided scalar traversal ms | Bounded MAE |
|---|---:|---:|---:|---:|---:|---:|
| Convergence | .478 | .495 | .523 | .524 | .581 | .005186 |
| Replay | .619 | .716 | .630 | .754 | 1.079 | .008144 |
| Light switch | .248 | .305 | .232 | .251 | .362 | .002959 |
| Scaling | .838 | 1.109 | .857 | 1.066 | 1.435 | .004415 |

- Across 64,800 updates, stage sums passed and all previous controls
  reproduced their lighting and work metrics. Packed and scalar traversal
  agreed. Disabling brightness bounds moved Replay MAE to .008152.
  The first lamp jump scored .010092. Lamp off took 1/1/1 updates
  to t50/t90/t99 and lamp on took 1/5/10.
- Sequential timings above varied with desktop load. In ten additional
  rotating runs per policy, Replay medians in table order were .614,
  .609, .607 and .609 ms. Guided peaked at 2,393,207 solver bytes
  in Replay, 24,740 more than Localized. Scaling peaked at 4,978,304
  bytes with the region cap falling back to Temporal.

- The seven stationary fixtures averaged .001582 settled MAE and
  .002153 / .001794 on the independent 32 / 96 update holdout for
  all four policies. Settled mean cache times ranged from .2486
  to .2495 ms.
- In the legacy test with free residency, five forward runs averaged
  .003117 and .002771 MAE for Guided in Two rooms and Flashlight.
  Without brightness bounds they scored .003186 and .002771.
  Reverse sweeps scored .003801 and .002792 with bounds. After
  motion stopped, Guided scored .003695 and .003113 versus .003381
  and .002856 for Localized. Work can diverge after stopping, so
  this comparison is separate from the equal-ray study.
- In 12 paired sweeps per scene at default concurrency, Guided took
  .722 and .612 ms versus Hold's .691 and .569. At one Go processor
  it took 2.719 and 2.324 ms versus 2.618 and 2.219. At four it took
  1.026 and 1.007 ms versus .965 and .989. A separate profile attributed
  42% of CPU samples to gather including callees and 9% to Guided
  history publication. CPU samples span workers.

### SIMD and portability

The amd64 float32 build uses SSE2 for the four-value transfer in
addition to the existing packed traversal. Eight receivers stay in
registers through the donor loop. A tail handles partial blocks.
Three 250 ms microbenchmarks gave these medians for one transfer
pass with zero allocations.

| Regions | Go ns | SSE2 ns | Speedup |
|---|---:|---:|---:|
| 32 | 1,246 | 261 | 4.77× |
| 64 | 5,309 | 977 | 5.43× |
| 128 | 18,233 | 4,277 | 4.26× |

The portable Go path covers other architectures, `purego` and `F64` builds.
Use the `gilab_local_go` tag to force Go transfers while keeping the
usual ray traversal. The two builds matched every non-timing field
across 14,336 motion and 1,024 isolation updates. Standalone transfer
tests covered all sizes from 0 through 128.

In a separate alternating test, only Guided's transfer implementation
changed. Across 72 paired sweeps the full cache update averaged .829 ms
in Go and .807 ms with SSE2, a 2.6% reduction. SSE2 won 26 of 36
pairs in Two rooms and 21 of 36 in Flashlight. Every end-of-sweep
lighting comparison matched. The transfer is a small part of the update.

Lab tests, vet, focused race, `purego` and `F64` checks passed. Android
ARM64 package builds passed with default traversal and `gilab_neon`.
The latter changes ray traversal. Both use Go for Guided transfer.
The native Windows lab capture covered Guided in Replay, Two rooms
and Flashlight, including the trust overlay.

### Reproduction

Use the Experiment 12 instructions from `src` with `temporal`,
`confidence`, `localized` and `guided` for CSV exports and CPU profiles.
Use `paired-confidence`, `paired-localized` and `paired-guided` for
stage comparisons with Hold. In the matched tests Temporal supplies
the work counts. The CSV export adds a `guided` flag.

```powershell
go test -count=1 ./integration_testing/gilab/...
go test -count=3 -run '^TestGuidedTransfer$' -bench '^BenchmarkGuidedTransfer$' -benchtime=250ms -benchmem ./integration_testing/gilab
try {
    $env:KAIJU_GI_MOTION = '1'
    go test -count=1 -v -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
    go test -count=1 -v -tags gilab_local_go -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION
}
```

### Decision

Keep Guided as the stability candidate and Localized as the accuracy
control. For the next experiment, test whether knowing which cached
paths just changed visibility is more useful than asking two groups
of patches to agree. At each receiver, separate rays that became
blocked or unblocked from those whose light source simply moved.
Refresh the affected contribution quickly and preserve the rest.
Use fixed .5 and fixed 1 as cheap controls with the split vote removed.
Score simultaneous lamp and shutter motion, stopping, and spill first.

These CPU measurements do not establish frame rate or sustained power
on a 2020 phone. A claim of superiority over Unity or Unreal still
requires matched scenes, reference quality, frame times and device
measurements on all three engines.

## Experiment 17 · Visibility-aware predictive light transport

**Which paths did the shutter actually interrupt?** A lamp moving away
from a wall and a screen sliding in front of it can both make the wall
darker. If the screen also blocks a path from the wall to the floor,
there are two changes to account for. The floor receives less light
from the wall, and some directions can no longer see the wall at all.

In **17 Visibility → Flashlight → Shutter → Rate**, mint means more
replayed directions reopened than closed. Coral means more closed,
blue means zero net change and dim tiles have no paired observation.
Select a patch to inspect the signed fraction of its replay batch.
The map counts changes between the receiving patch and its donors.
It cannot show direct shadows from the lamp or distinguish equal
numbers of openings and closings. Those changes can still affect
lighting. Click **17 Visibility** again to compare with Guided.

### Estimating the lost and restored light

1. Use the same fresh samples, cached directions and direct-light
   evaluations as Guided. Reconstruct each replayed segment to the
   original hit face before mapping to the cached donor. Reuse the
   old and current shutter tests. When both rectangles lie in the same
   plane, one intersection point suffices for both. This optimization
   applies to all four policies. Differing planes retain separate tests.
2. Gather two observations per region. The first is the average old
   and new direct light. The second measures first-bounce light on
   exactly the same directions under both shutter poses. Subtract
   the paired RGB change from current light to recover the old value.
   Missing cached donors give no paired change. Only complete replay
   batches contribute to this second estimate.
3. Predict the first bounce using Experiment 15's learned links.
   Mix in the measured first bounce with a weight that grows linearly
   to 40% at 16 paired receivers. The remaining estimate covers paths
   outside the replay batch. Apply the same linear transfer once more
   to the blended pair. Blending before this pass lets both transfers
   use the existing old/new SSE2 kernel.
4. Account separately for the receiving segment at the second bounce.
   For a reopened segment add the donor's previous first bounce times
   receiver reflectance. For a newly blocked segment subtract it.
   Divide by the replay batch size and average over paired receivers.
   Covered and missing donors supply no such energy. Equal opening
   and closing counts can still move energy between bright and dark
   surfaces. Direct energy was already counted in step 2.
5. Use the signed energy correction in the second-bounce fractional
   change. Keep both fractional changes in [−1, 1]. The first bounce
   follows the first estimate at 75% and the second at 25%. Later
   bounces follow the second estimate. This reuses Guided's history
   update with fixed coefficients. It replaces the split confidence
   calculation. The direct field and ray scheduler stay unchanged.

Visibility uses 24 bytes of float32 scratch per slot. Workers own
disjoint ranges during gather. The reduction runs in slot order
after the barrier. Cold tiles and stale scratch from fresh batches
cannot contribute paired evidence. The same 128-region cap, training
threshold and Temporal fallback as Guided apply.

### Matched motion results

All 14,336 primary updates matched on residency, fresh and cached
rays, direct work and drops. One pass through 14 sequences of 32
updates per policy used 734,012 fresh rays, 5,290,564 replays and
1,567,385 direct evaluations. Three requests fell outside the warmed
pool. The three earlier controls reproduced Experiment 16's counts
and errors. Confidence provides the work baseline.

| Policy | Mean RGB MAE | Worst frame MAE | Change MAE | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Confidence | .00411959 | .01165552 | .00236802 | .6641 | .784 |
| Localized | .00360807 | .01103102 | .00230341 | .7169 | .861 |
| Guided | .00362063 | .00861902 | .00172557 | .6780 | .825 |
| Visibility | .00357667 | .00895406 | .00164548 | .6894 | .842 |

Each pose used 4,096 reference paths per probe. Change MAE measures
the error in the RGB change from the previous frame, excluding each
sequence's first update. Timings cover the CPU cache on a Windows
Ryzen 9 5950X and exclude camera preparation, rendering and tracing
the reference. Eight rotating runs reuse the same lighting samples.
Compare timings within a run.

Visibility reduced mean error 1.2% and change error 4.6% versus Guided.
It cost .0114 ms more per update (1.7%). History time including the
regional solve rose from .1512 to .1616 ms. First updates averaged
.909 ms for both. The worst frame was 3.9% worse with Visibility.
It won six sequences on mean error and eight on change error.

| Motion | Confidence MAE | Localized MAE | Guided MAE | Visibility MAE |
|---|---:|---:|---:|---:|
| Lamp alone, five paths | .00404807 | .00347210 | .00346973 | .00346317 |
| Lamp and shutter moving | .00403245 | .00348202 | .00362984 | .00333408 |
| Fixed lamp, crossing shutter | .00456431 | .00441399 | .00436594 | .00438674 |

Most of the gain comes from simultaneous motion. In Two rooms, that
case improved from .004343 to .003789 versus Guided. With only the
lamp moving, Guided had lower change error on every Two rooms path.
In Flashlight, Visibility improved change error on every path except
the fixed-lamp crossing. Its mean error also increased on the fast
reversal and crossing there.

Two pilot sweeps explored 48 combinations of weights and gains on
forward, reverse, moving lamp with shutter, and the sealed fixture.
The eight other sequences in these scenes gave .003871 mean MAE
versus Guided's .003868 and Localized's .003857. Change error fell
to .001845 from .001925 for Guided. The small mean accuracy win on
the full set did not carry over to this subset.

### Sealed-room control

All 1,024 measured updates matched. Each pass used 70,612 fresh rays,
393,772 replays, 269,099 direct evaluations and no drops. Spill is the
difference in the right room between shading the left panel and moving
the screen harmlessly above the ceiling.

| Policy | Left MAE | Left change | Right MAE | Right change | Mean spill | Cache ms |
|---|---:|---:|---:|---:|---:|---:|
| Confidence | .012583 | .006074 | .013665 | .005758 | .002307 | .857 |
| Localized | .011807 | .007683 | .013284 | .005682 | 0 | .850 |
| Guided | .012270 | .006415 | .012438 | .003681 | 0 | .835 |
| Visibility | .011184 | .006625 | .013115 | .003754 | 0 | .845 |

Visibility maintained zero measured spill and improved left mean error
8.9% versus Guided. Left change error rose 3.3% and right mean error
rose 5.4%. The unshaded room has its own sampling noise. Zero spill
only means that moving the left screen did not change the right result.

### Do the changes work in other scenes?

After fixing the solver, we repeated both shutter paths in four
additional fixtures excluded from calibration. All 8,192 updates
matched at the same work per pose. This comparison covers the
existing analytic room family. Thin wall is a variation of Two rooms.
The vertical screen slides across the front of each scene.
These runs overlapped verification work, so only quality is compared.

| Policy | Mean RGB MAE | Change MAE | Worst frame MAE |
|---|---:|---:|---:|
| Confidence | .00539548 | .00296246 | .01668645 |
| Localized | .00408919 | .00287227 | .00716953 |
| Guided | .00440778 | .00204398 | .00914056 |
| Visibility | .00420494 | .00195723 | .00847647 |

Visibility beat Guided on mean accuracy in seven of eight sequences.
The exception was the fixed-lamp Sun shaft crossing. Against Localized,
Visibility reduced change error by 31.9% but had 2.8% higher mean error.
Localized had the lowest mean error on all four simultaneous sweeps.

| Lamp and shutter moving | Localized MAE | Guided MAE | Visibility MAE |
|---|---:|---:|---:|
| Cornell box | .004769 | .006301 | .006047 |
| Hidden emitter | .004614 | .005851 | .005752 |
| Sun shaft | .002647 | .002924 | .002872 |
| Thin wall | .004268 | .004896 | .004277 |

The Cornell box and Hidden emitter results show where a smoother
prediction can still give the wrong amount of light.

### What caused the improvement?

A separate run on the original sequences and sealed room held the
filter and sampling schedule fixed. Static uses only the learned
matrix for regional predictions. Edge adds the signed second-bounce
correction alone. Paired uses only the observed first-bounce blend.
Uncapped lets replay completely replace the first-bounce estimate at
16 paired receivers. All variants keep the local RGB correction.

| Variant | Mean MAE | Change MAE | Lamp and shutter MAE | Left MAE |
|---|---:|---:|---:|---:|
| Static | .00365840 | .00164838 | .00363634 | .011997 |
| Edge | .00361492 | .00165124 | .00341159 | .011558 |
| Paired | .00361406 | .00164063 | .00354011 | .011629 |
| Uncapped | .00365769 | .00171902 | .00333791 | .011364 |
| Visibility | .00357667 | .00164548 | .00333408 | .011184 |

With the same filter, the edge correction alone cut simultaneous
motion error 6.2%. Adding both signals reduced it 8.3%. Overall
change error barely moved between Static and Visibility. Most of
the stability gain over Guided therefore comes from the filter
settings. Full replacement amplified errors elsewhere.

### Did the lighting still lag?

As in Experiment 16, score frames 4 through 29 against offsets from
three frames earlier to three frames later. All 10,192 comparisons
use stationary probes. A positive offset means the estimate better
matched earlier reference lighting. Bias and noise can also affect
this diagnostic.

| Best reference offset in frames | Confidence | Localized | Guided | Visibility |
|---|---:|---:|---:|---:|
| All sequences | +1 | 0 | 0 | 0 |
| Moving lamp alone | +2 | 0 | 0 | 0 |
| Lamp and shutter moving | +1 | 0 | +1 | 0 |
| Fixed lamp, crossing shutter | 0 | 0 | 0 | 0 |

Visibility matched the current frame best in the combined lamp and
shutter test (.003234 versus .003496 one frame earlier). In Two rooms
alone the previous frame still won narrowly (.003615 versus .003644).
Guided had a much larger gap there (.003604 versus .004191).

### Regression and performance checks

The standard suite measures convergence at six ray ceilings, Replay,
Light switch and Scaling. It contains fixed poses and jumps. Use the
motion tests above to judge continuous prediction.

| Four-ray study | Confidence ms | Localized ms | Guided ms | Visibility ms | Visibility scalar traversal ms | Bounded MAE |
|---|---:|---:|---:|---:|---:|---:|
| Convergence | .470 | .477 | .501 | .449 | .598 | .005186 |
| Replay | .744 | .634 | .657 | .648 | .938 | .008144 |
| Light switch | .245 | .219 | .235 | .218 | .296 | .002959 |
| Scaling | .951 | .981 | .943 | .972 | 1.506 | .004415 |

- All 64,800 stage sums and sample totals passed. Packed and scalar
  traversal agreed. Disabling brightness bounds moved Replay MAE
  to .008152. The first lamp jump scored .010092. The t50/t90/t99
  response took 1/1/1 updates at power loss and 1/5/10 on restoration.
- Sequential timings vary with desktop load. Median Replay times
  across ten additional rotating runs per solver were .615, .606,
  .602 and .607 ms in table order. Visibility's peak solver storage
  in Replay was 2,451,355 bytes, 58,148 more than Guided. It peaked
  at 4,978,304 in Scaling where the largest grids used the fallback.

- All four policies averaged .001582 settled MAE across the seven
  stationary fixtures, with mean times from .246 to .247 ms. Their
  independent holdout errors averaged .002153 after 32 updates and
  .001794 after 96.
- In the free-residency test, five forward sweeps gave Visibility
  .003148 and .002704 in Two rooms and Flashlight. Without brightness
  bounds these became .003223 and .002704. Reverse sweeps scored
  .003808 and .002779 with bounds. After the forward motion stopped,
  error averaged .003693 and .003240 versus Guided's .003695 and
  .003113. The stop problem remains. Work can diverge after stopping.
- Twelve paired moving-lamp sweeps per scene gave Visibility .726 and
  .628 ms versus Hold's .663 and .574 at default concurrency. At one
  Go processor Visibility took 2.340 and 1.682 ms versus 2.209 and
  1.551. At four it took .831 and .772 ms versus .797 and .740.
  The separate moving-lamp CPU profile attributed 45.5% of samples
  to gather including callees, 1.9% to packing visibility observations
  and 2.4% to regional projection.

### Intersection cost and SIMD

All modes share the new coplanar intersection test. Its speedup is
excluded from the difference between Visibility and Guided. With a
sliding shutter, one cached-segment classification fell from 40.33
to 28.63 ns in Two rooms and 58.71 to 39.57 ns in Flashlight.
The test includes paths rejected before direction reconstruction.
Separate checks cover boundary contacts, replay ring wrap, differing
axes and planes, and removal of the shutter.

The float32 amd64 build reuses SSE2 for packed traversal and both
regional passes. The shutter intersection itself is scalar. Median
times for one old/new transfer over three 250 ms runs were as follows.
Neither implementation allocated.

| Regions | Go ns | SSE2 ns | Speedup |
|---|---:|---:|---:|
| 32 | 670 | 211 | 3.17× |
| 64 | 2,939 | 791 | 3.72× |
| 128 | 10,845 | 3,062 | 3.54× |

Two alternating full-cache tests isolated the costs. Each used 72
paired sweeps with matching end-of-sweep lighting. The lamp-only
test averaged .8994 ms in Go and .8975 ms with SSE2 for regional
transfer. SSE2 won 42 pairs. The 0.2% difference is small enough
to treat the full-update cost as a tie. With the lamp and shutter
both moving, separate intersections took .9805 ms and the shared
intersection took .9482 ms, a 3.3% reduction with 54 wins. These
timings are separate from the primary benchmark.

The portable Go transfer reproduced every non-timing measurement for
all 14,336 primary updates and 1,024 sealed-room updates. Android ARM64
package builds passed with default traversal and with `gilab_neon`.
Both use Go for regional transfers.

### Reproduction

Run from `src`. The standard exports accept `-confidence`, `-localized`,
`-guided` and `-visibility` individually. Use these policy names
without the dash for transport profiles. Prefix each with `paired-`
to compare against Hold in the stage harness. Run timings separately
from other CPU work.

```powershell
go test -count=1 ./integration_testing/gilab/...
go vet ./integration_testing/gilab/...
go test -count=3 -run '^TestVisibilitySegment' -bench '^Benchmark(LocalizedTransfer|GuidedTransfer|VisibilitySegment)$' -benchtime=250ms -benchmem ./integration_testing/gilab
try {
    $env:KAIJU_GI_MOTION = '1'
    go test -count=1 -v -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
    go test -count=1 -v -tags gilab_local_go -run '^Test(EqualBudget|LocalizedIsolation)$' ./integration_testing/gilab
    $env:KAIJU_GI_VISIBILITY_HOLDOUT = '1'
    go test -count=1 -v -run '^TestVisibilitySceneHoldout$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION, Env:KAIJU_GI_VISIBILITY_HOLDOUT -ErrorAction SilentlyContinue
}
```

### Decision

Keep Visibility as the stability candidate and Localized as the
accuracy control. Test selective correction next. Update the measured
contribution of changed paths at each receiver while preserving
history on unchanged directions. Use a regional fallback where too
few paths were observed. Compare against an edge-only variant, and
require improvements in the two additional rooms with the largest
simultaneous-motion errors. Include the transition to rest.

The shutter absorbs light and stays invisible to camera probes.
Real moving meshes, multiple emitters, full frame cost on a 2020
phone and matched Unity or Unreal runs remain untested.

## Experiment 18 · Selective transport correction

**What if a red path closes just as a green path opens?** The number
of open paths stays the same. A receiver still needs to lose red light
and gain green. Visibility already lets those changes affect a whole
region. Correction also revisits the individual paths that changed and
adjusts the color of the light retained from previous updates.

In **18 Correction → Flashlight → Shutter → Rate**, mint means more
paths reopened than closed, coral means more closed, and blue means
equal counts. Dim tiles have no usable pair. Select a tile to see
the net fraction of its replay batch. The overlay counts directions,
so the red and green example above can look blue on the map even
when the resulting light changes. Toggle **18 Correction** again to
return to Visibility. In **Measure**, Restart is next to the update
counter.

### What the solver does

1. Keep the warmed receiver pool, samples, cached hits, direct-light
   work and shutter tests from Visibility. On a complete replay batch,
   record openings and closures in two 32-bit masks. A bit selects an
   index in this batch, never a persistent slot address. Omit escapes,
   missing donors, donors with no history and covered hits. This costs
   eight extra bytes per allocated receiver with a regional map.
2. Keep Visibility's regional forecast, including its 40% ceiling for
   paired observations. Use 65% of the regional signed change from
   the shutter in the later bounce forecast. Refresh first and higher
   bounces more rapidly where the corresponding predicted brightness
   changes. Quiet regions keep more history.
3. For a complete pair, mix 38% of the measured first-bounce change
   into the first prediction. Reduce its influence when its luminance
   is large relative to prior brightness. The same gain applies to
   all three channels. With no complete pair, use the regional estimate.
4. Blend bounces two through five together. Visit only the set bits
   in the two masks. Follow the original virtual hit through the
   donor map and read the previous **resolved** RGB for bounces one
   through four. Add newly visible paths, subtract newly blocked ones,
   multiply by receiver reflectance and divide by the full replay
   count. Apply a quarter of that estimate to the retained fraction,
   then clamp at zero. The fresh fraction already saw the shutter.
   Reading the previous resolve avoids a race with current publication
   and new donor requests.

The masks are scratch for one update. The solver keeps aggregate
lighting per receiver, so the repair estimates how much of that
history belongs to each affected direction. It cannot recover an
individual path's exact contribution across multiple frames.
The method still updates the shared regional prediction on unchanged
paths. Fragmented maps retain the existing fallback.

### Equal-work comparison

One pass through the fourteen 32-frame sequences cost **734,012 fresh
rays, 5,290,564 replays, 1,567,385 direct evaluations and three dropped
requests per solver**. All counts and receiver addresses matched at
every pose. Eight rotating runs yielded 14,336 measured updates. The
three older solvers reproduced their Experiment 17 errors and counts.
Timing is Windows amd64 CPU cache time. It excludes display and
reference tracing. Each accuracy score uses the independent path
reference. Change MAE compares consecutive RGB differences, excluding
each sequence's first frame. Lower is better for all columns.

| Policy | RGB MAE | Change MAE | Worst frame MAE | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Localized | .00360807 | .00230341 | .011031 | .725 | .967 |
| Guided | .00362063 | .00172557 | .008619 | .682 | .911 |
| Visibility | .00357667 | .00164548 | .008954 | .698 | .929 |
| Correction | .00363090 | .00148655 | .009303 | .702 | .947 |

Correction won change error on all 14 sequences. Compared with
Visibility, change error fell 9.7%, mean lighting error rose 1.5%,
and mean time rose .6%. The small time gap is inconclusive. Correction
won mean accuracy only on the Two rooms fixed-lamp crossing and the
Flashlight reversal. The largest increase against Visibility was the
fixed-lamp crossing in Flashlight, from .003545 to .003833.

| Motion | Localized MAE | Guided MAE | Visibility MAE | Correction MAE |
|---|---:|---:|---:|---:|
| Lamp only, five paths | .00347210 | .00346973 | .00346317 | .00349818 |
| Lamp and shutter | .00348202 | .00362984 | .00333408 | .00343666 |
| Shutter only | .00441399 | .00436594 | .00438674 | .00448874 |

Three exploratory sweeps tested 68 settings on forward, reverse,
simultaneous motion and the sealed fixture. We chose a compromise
between absolute and change error before measuring the other paths.
On the eight excluded sequences (jittered, eased, reversal and
crossing in both scenes), Correction scored .00391267 mean error
and .00167062 change error versus .00387060 and .00184477 for
Visibility. The trade-off carried over.

### Sealed rooms

All 1,024 updates matched. Each pass used 70,612 fresh rays,
393,772 replays, 269,099 direct evaluations and zero drops. As in
Experiment 17, spill compares the right room under two identical
motions, one with the shutter above the ceiling.

| Policy | Left MAE | Left change | Right MAE | Right change | Spill | Mean ms |
|---|---:|---:|---:|---:|---:|---:|
| Localized | .011807 | .007683 | .013284 | .005682 | 0 | 1.174 |
| Guided | .012270 | .006415 | .012438 | .003681 | 0 | 1.065 |
| Visibility | .011184 | .006625 | .013115 | .003754 | 0 | 1.078 |
| Correction | .010994 | .006387 | .013073 | .003364 | 0 | 1.204 |

Correction reduced left mean error 1.7% versus Visibility and had the
lowest change error in both rooms. Guided remained most accurate in
the untouched room. All four showed zero measured spill.

### Which part helped?

The diagnostic replay counted **3,234 changed paths out of 752,888**
when the lamp and shutter moved together. They reached 3,184 of
215,168 receiver updates (1.48%). Moving only the shutter changed
6,240 of 749,744 paths across 6,018 receiver updates (2.80%). On 145
affected receiver updates across both paths, the counts of opened
and closed links were equal. The lamp-only paths had no local
visibility repairs.

A separate single pass varied the components while checking the
same per-pose counts and reproducing the four original scores.
Regional uses the new region weights without local outlier damping
or later-bounce repair. Sparse adds the repair alone. Robust adds
only damping to Regional. Full applies damping and repairs the
entire retained fraction. Correction repairs a quarter.

| Variant | RGB MAE | Change MAE | Worst frame MAE | Sealed left MAE |
|---|---:|---:|---:|---:|
| Visibility | .00357667 | .00164548 | .008954 | .011184 |
| Regional | .00362825 | .00151996 | .008219 | .011316 |
| Sparse | .00362604 | .00152128 | .008212 | .011271 |
| Robust | .00363317 | .00148529 | .009309 | .011045 |
| Full | .00363109 | .00149380 | .009280 | .010903 |
| Correction | .00363090 | .00148655 | .009303 | .010994 |

The new regional weights alone explain about **79% of the change
error reduction** from Visibility to Correction. Against Robust,
the sparse repair improved mean accuracy by only 0.06% and raised
change error by 0.08%. Full repair helped the sealed room more, but
raised change error under simultaneous motion. Sparse had the
smallest worst-frame error of these variants. On the fixed-lamp
crossing, adding damping to Sparse increased mean error from
.004266 to .004489. A large brightness change can be real.

### Is the smoother lighting late?

Compare updates 4 through 29 with the same probes at offsets of
up to three steps either way. Across all paths the current reference
gave the lowest error for Visibility and Correction. Averages hide
several delays. Two rooms matched one frame earlier under simultaneous
motion for both solvers. Its eased motion went from one frame earlier
for Visibility to two for Correction. Forward motion went from two
frames earlier to three. Three is the edge of the tested range.
This diagnostic measures lighting alignment. Display latency is outside
the test.

### Four additional scenes

The two shutter paths in Cornell box, Hidden emitter, Sun shaft and
Thin wall contributed 8,192 more matched updates. These fixtures were
excluded from calibration. Timing is omitted because other verification
jobs were running. They share the laboratory's analytic geometry.

| Policy | RGB MAE | Change MAE | Worst frame MAE |
|---|---:|---:|---:|
| Localized | .00408919 | .00287227 | .007170 |
| Guided | .00440778 | .00204398 | .009141 |
| Visibility | .00420494 | .00195723 | .008476 |
| Correction | .00430480 | .00175888 | .009033 |

Correction won change error in all eight sequences. With only the
shutter moving, it improved mean accuracy over Visibility in all four
scenes and beat all controls in three. With both moving, Localized
won all four. The two largest simultaneous-motion failures from
Experiment 17 got worse. In Cornell box the error rose from .006047
to .006344 and in Hidden emitter from .005752 to .006114.

An independent edge-only test added just the sparse repair to
Visibility. Mean simultaneous-motion error in the extra scenes fell
from .004737 to .004715, but change error rose from .001398 to
.001402. On the two primary scenes, mean error moved from .003334
to .003335. Both filters reproduced their original lamp-only results
exactly when toggling the repair. This rules out the mask operation
as the cause of the stability gain on lamp-only paths.

### Stationary tests, transitions and CPU cost

- The seven stationary scenes gave all four policies .001582 settled
  MAE and mean cache times between .343 and .348 ms. The independent
  holdout scored .002153 at update 32 and .001794 at update 96.
- Five free-residency forward sweeps gave Correction .003199 MAE in
  Two rooms and .002730 in Flashlight. Disabling brightness bounds
  changed these to .003280 and .002730. Reverse sweeps scored .003906
  and .002822 with bounds. Over the 16 updates after forward motion
  stopped, Correction averaged .003889 and .003280 versus .003693
  and .003240 for Visibility. Fresh counts can diverge here, including
  40,363 versus 40,971 in Two rooms after stopping. The matched
  motion test above is the primary comparison.
- With default Go concurrency, twelve paired lamp sweeps per scene
  gave Correction .867 and .751 ms versus Hold's .773 and .714 ms.
  At one Go processor the comparison was 2.502 and 1.695 versus
  2.326 and 1.560 ms. At four it was 1.225 and 1.005 versus 1.130
  and .911 ms. In a separate lamp profile 47.5% of CPU samples
  included gather and 6.7% included Correction's publication step.
- Correction used 2,489,859 bytes of tracked solver storage in Replay,
  38,504 more than Visibility. The most fragmented scaling workload
  used the fallback. The peak across the standard suite for both
  was 4,978,304 bytes. These estimates count backing storage and
  exclude allocator overhead.

The twelve standard exports covered 64,800 updates. All stage times
summed to cache time within CSV precision. All prior controls matched.
Switching to scalar traversal preserved counts and lighting. These
tests use stationary poses or large changes where the gradual-motion
predictor is bypassed. All four scored .008144 Replay MAE, .002959
Light switch MAE and .004415 Scaling MAE. The lamp turned off in one
update and reached 50%, 90% and 99% after 1, 5 and 10 updates when
turned on. Ten rotating Replay repeats per solver gave median cache
times of .647, .646, .645 and .644 ms for Localized, Guided,
Visibility and Correction. That spread is smaller than run variation.

On the Ryzen 9 5950X, the new amd64 SSE2 path uses three packed
four-float operations per blend stage for the four RGB bounces.
Median time across three trials fell from 12.92 ns to 4.99 ns per
blend with zero allocations in both. The portable implementation
covers ARM64, double precision and the Go-only test modes.

In 72 alternating lamp sweeps the whole update went from .6560 ms
in Go to .6518 ms with SSE2, a .6% reduction with 55 wins. A second
72-pair test moved the lamp and shutter together. Sharing the
intersection point for both shutter poses took .7060 ms versus
.7155 ms for two separate tests, a 1.3% reduction with 65 wins.
Both tests checked matching lighting at the end of each sweep.

The portable transfers and blend reproduced all non-timing fields
in 14,336 motion and 1,024 isolation updates. The lab tests, vet,
focused race, pure Go and double-precision checks passed. Android
ARM64 lab package builds passed with the default traversal and with
`gilab_neon`. Both Android builds use Go for the new blend.

### Reproduction

From `src`, repeat Experiment 17's test commands. The matched tests now
compare Localized, Guided, Visibility and Correction. For full exports,
use each flag separately with `-suite all`, then repeat with
`-traversal scalar` and `-bounds off` separately. For the native
controls use the launch instructions above.

```powershell
go test -count=3 -run '^TestCorrectionBlend$' -bench '^BenchmarkCorrectionBlend$' -benchtime=250ms -benchmem ./integration_testing/gilab
try {
    $env:KAIJU_GI_PROFILE = 'paired-correction'
    go test -count=1 -v -run '^TestPipelineStages$' ./integration_testing/gilab
    $env:KAIJU_GI_PROFILE = 'correction'
    go test -count=1 -run '^TestTransportProfile$' -cpuprofile correction.pprof ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_PROFILE -ErrorAction SilentlyContinue
}
```

### Decision

Keep Visibility as the mean-accuracy baseline on the main set,
Localized for simultaneous motion in the additional rooms, and
Correction for frame-to-frame stability. The sparse adjustment has
too little effect to justify making it the default. The simpler
Regional variant deserves a comparison when worst-frame error matters.

**Experiment 19 focuses on motion-aware history recovery.** Test one
bounded change to how stale lighting is refreshed when motion stops.
Compare error over the first four stopped updates and the full 16-update
window at matched ray counts. Check brief pauses and reversals for
flicker and track peak update time. Only investigate double counting
of brightness and visibility changes if it explains a measured recovery
failure. That hypothesis does not need a separate solver iteration.

**Experiment 20 simplifies and freezes the first-generation solver.**
Remove work that cannot justify its cost in the selected configuration.
Keep the research controls for comparison. Record remaining failures
and move to arbitrary triangle meshes in Experiment 21 even if some
laboratory cases remain unsolved.

The lab still uses a single emitter and an absorbing screen. There
is no matched Unity or Unreal run, production frame measurement or
timing on a physical 2020 phone.

## Experiment 19 · Motion-aware history recovery

**What happens when the light stops?** A wall can remain too bright
because past samples saw the lamp closer to it. Clearing those samples
at once can make the wall sparkle. Recovery tests a four-update
transition from moving predictions to stationary sampling. It leaves
uninterrupted motion on Experiment 18's Correction solver.

### See the transition

Select **19 Recovery → Flashlight → Sweep**. Let the cache warm up.
Click **Pause**, turn **Sweep** off, click **Step**, then **Rate**.
The inspector reports the recovery update and the strength at the
selected surface. Blue means the last regional forecast showed little
change. Amber means the strongest reduction in history. Mint marks
the midpoint. Dim receivers lack usable regional history. Step through
updates two to four. Update five returns to the standard stationary
overlay. Clicking **19 Recovery** again returns to Correction.

The percentages measure the strength of the history adjustment. They
are not percentages of rays traced or light removed. While moving,
Rate still shows Correction's signed opening and closing counts.
Measure includes Recovery beside Correction. Pause and Step moved next
to Restart.

### One change at the transition

- Detect motion from the actual emitter and shutter poses. After a
  valid gradual-motion prediction, keep the last regional forecast for
  the four remaining relighting updates. Resuming motion interrupts
  recovery immediately. Rediscovery, a jump, a change in lamp power
  or a cold regional map cancels it.
- On the first stopped update, treat the prior first bounce as six
  batches of evidence and each later bounce as two. A later bounce
  relies on an older donor. Scale both amounts down together according
  to the absolute first-bounce forecast. The reduction grows linearly
  to 75% at a relative change of 25%. For a fast-changing region that
  leaves 1.5 and 0.5 batches, respectively. Do this once per stop.
- Each new stationary sample adds its normal weight. Skip Correction's
  repeated reduction of higher-bounce history for these receivers.
  Keep twice the ordinary neighbor weight in the existing face-local
  filter for the four updates. The original age decay still applies.
- The only new solver state is two frame counters and a pointer.
  Recovery uses the existing regions, samples and SIMD kernels.
  It changes the influence of samples already gathered. It makes no
  extra intersection queries. Normal adaptive scheduling can respond
  to the resulting lighting and weights after the window.

Two pilot passes compared batch weights, reuse of the previous resolve
and neighbor support on the first four stopped updates of forward lamp
motion and simultaneous motion. Reverse lamp motion and the fixed-lamp
crossing were excluded from tuning.

### Matched stopping test

Start with the same 32 moving updates as the original equal-budget
test. Freeze the lamp and screen at the final pose for 16 more updates,
including when the last pose still shadows a surface. Keep the final
path-traced reference and the previous signed error at each probe.
Change MAE now measures the magnitude of RGB changes after the stop,
including the transition from the last moving update. It includes both
useful correction and unwanted flicker.

Two rooms and Flashlight each run forward, reverse, moving lamp with
shutter and shutter alone. Eight rotating rounds across all four
policies produced 12,288 measured updates, including 4,096 stopped
updates. All 32 moving updates matched the original benchmark for
every solver. Recovery matched Correction exactly up to the stop.

Updates one to four use the original common relighting schedule.
After that, the adaptive budget depends on the solver's own history.
Record Localized's actual per-receiver ray counts in an untimed run.
Replay them for every policy on updates five through sixteen. Verify
identical residency, ray counts, direction counters, direct evaluations
and drops per update, and require Localized to reproduce its original
lighting. The recorded schedule exists only during the test. Timings
from update five onward exclude adaptive scheduling decisions.

One pass over the eight stops used **421,141 fresh rays, 381,656
replayed paths, 311,780 direct evaluations and four dropped requests**
per policy. Each score below averages all eight paths. Times measure
the CPU cache update on a Windows amd64 desktop.

| Policy | MAE 1–4 | Change 1–4 | MAE 1–16 | Change 1–16 | MAE at 16 |
|---|---:|---:|---:|---:|---:|
| Localized | .00370378 | .00169994 | .00319069 | .00069885 | .00285570 |
| Visibility | .00385170 | .00132673 | .00344031 | .00057056 | .00314776 |
| Correction | .00400137 | .00119918 | .00359450 | .00052171 | .00330302 |
| Recovery | .00391805 | .00117319 | .00350314 | .00054054 | .00319812 |

| Policy | Mean ms 1–4 | p95 ms 1–4 | Mean ms 1–16 | p95 ms 1–16 | Maximum ms 1–16 |
|---|---:|---:|---:|---:|---:|
| Localized | .833 | 1.067 | .624 | .942 | 1.574 |
| Visibility | .847 | 1.065 | .632 | .943 | 3.463 |
| Correction | .810 | 1.023 | .616 | .926 | 1.189 |
| Recovery | .822 | 1.033 | .614 | .924 | 1.199 |

Recovery lowered mean error versus Correction by 2.1% in the first
four stopped updates and 2.5% over sixteen. Change error fell 2.2%
over four updates but rose 3.6% over sixteen. The first stopped
change rose 11.9% and the fifth rose 27.4% as extra neighbor
support ended. The small mean timing differences are inconclusive.

Recovery improved 16-update mean accuracy in seven of eight cases
versus Correction. The exception was the Flashlight shutter-only
crossing, where error rose from .001904 to .002200. On the same path
in Two rooms, it fell from .005401 to .004869. Localized won seven
of the eight stops across all policies. On the four paths excluded
from tuning, Recovery scored .003490 mean error and .000571 change
versus Correction's .003577 and .000588.

### How long to settle?

The short test cannot answer this by itself. A separate trace holds
each final pose for **96 updates** at matched work, continuing to use
the recorded Localized schedule. The first 16 stopped scores must
reproduce the short test. Ignore timings for this concurrent
verification run.

For each scene and motion path, take mean RGB error over stopped
updates 81–96, pooled across all four policies. Allow 10% above that
common late error. Report the first of **three consecutive updates**
at or below the ceiling. Update one is the first stationary update.
This measures convergence toward a practical shared accuracy level.
It includes any error already present when motion ends. A solver
can reach a stable yet inaccurate result and still miss the target.

| Scene and motion | Localized | Visibility | Correction | Recovery |
|---|---:|---:|---:|---:|
| Two rooms, lamp forward | 34 | 50 | 66 | 58 |
| Two rooms, lamp reverse | 6 | 7 | 8 | 7 |
| Two rooms, lamp and shutter | 25 | 33 | 38 | 28 |
| Two rooms, shutter only | 5 | 48 | 78 | 47 |
| Flashlight, lamp forward | 37 | 59 | 61 | 58 |
| Flashlight, lamp reverse | 31 | 40 | 45 | 42 |
| Flashlight, lamp and shutter | 38 | 59 | 59 | 56 |
| Flashlight, shutter only | 20 | 20 | 63 | >96 |
| **Median updates** | **28** | **44** | **60** | **51.5** |

Recovery reached the target sooner than Correction in seven cases.
In the remaining Flashlight case, the ceiling was .001408. Recovery
was still at .001469 on update 96. Treat this trace as censored.
The two central observations still determine the median. No solver
met the target by update four on any of the eight paths.

The ranking survived a stricter 5% allowance (medians 31.5, 54.5,
81 and 60 in table order) and a looser 20% allowance (12.5, 28,
38 and 33). Requiring the error to stay below the 10% ceiling through
the end of the run, with at least three qualifying samples, gave
medians of 29.5, 44, 64.5 and 54. These are solver updates. Frame
rate, perceptual thresholds and display latency are outside this test.

### Where the improvement came from

One additional matched 96-update run separated the two changes and
tested a simpler fixed-weight control. Use the original four-policy
thresholds for every variant. The component run checks accuracy only.

| Variant | MAE 1–4 | MAE 1–16 | Change 1–16 | Median updates |
|---|---:|---:|---:|---:|
| Correction | .00400137 | .00359450 | .00052171 | 60 |
| Extra neighbor support only | .00398946 | .00359136 | .00051366 | 60 |
| History weights only | .00394620 | .00351054 | .00054610 | 51.5 |
| Both with fixed six/two weights | .00399212 | .00357313 | .00048536 | 53.5 |
| Recovery | .00391805 | .00350314 | .00054054 | 51.5 |

The history change alone reproduced all eight Recovery settling times.
Extra neighbor support reduced error in the first four updates, then
produced a visible change in the metric when it switched off. On update
five, mean RGB change was .000676 versus .000547 with the history
change alone. Uniform weighting produced the smallest average change
but took 88 updates on both forward and simultaneous Flashlight stops.

### Motion, pauses and stationary controls

The standard 14,336-update comparison kept 734,012 fresh rays,
5,290,564 replays, 1,567,385 direct evaluations and three dropped
requests per solver per pass. All previous controls reproduced their
per-frame scores and work counts.

| Policy | RGB MAE | Change MAE | Worst frame MAE | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Localized | .00360807 | .00230341 | .011031 | .767 | 1.058 |
| Visibility | .00357667 | .00164548 | .008954 | .740 | 1.009 |
| Correction | .00363090 | .00148655 | .009303 | .754 | 1.039 |
| Recovery | .00363236 | .00148993 | .009303 | .756 | 1.033 |

The difference from Correction comes from the reversal path, which
includes two-update pauses on steps 21–22 and 31–32. During those
pauses mean change grew from .001580 to .001759. On steps 23–24
after resuming motion, mean error rose from .002732 to .002806.
A short pause can look exactly like the beginning of a long stop.

- **Free adaptive scheduling.** Across one forward and one reverse
  lamp stop per scene, Recovery averaged .003483 versus .003542 for
  Correction. It used 213,742 fresh rays versus 208,802 and 153,403
  direct evaluations versus 148,995. It lost accuracy on the Two rooms
  reverse stop. This comparison allows different work. The fixed test
  isolates how the same set of samples is used.
- **Sealed rooms.** All 1,024 updates matched, with zero measured
  spill. Recovery and Correction had the same left and right MAE of
  .010994 and .013073. Per pass, each policy used 70,612 fresh rays,
  393,772 replays and 269,099 direct evaluations.
- **Stationary scenes.** All four scored .001582 mean error in the
  seven steady fixtures and averaged .334–.335 ms per update.
  Independent holdout MAE averaged .002153 at update 32 and .001794
  at update 96.
- **CPU profile.** Gathering accounted for 53.6% of CPU samples
  including callees. In separate paired sweeps, Two rooms and
  Flashlight averaged .826 and .790 ms for Recovery versus .767 and
  .724 for Hold. With one Go processor, Recovery took 2.577 and
  1.941 ms. With four it took 1.191 and 1.125 ms.
- **Additional motion scenes.** All 8,192 updates across Cornell box,
  Hidden emitter, Sun shaft and Thin wall matched counts. The paths
  never stop, so Recovery and Correction reproduced the same .004305
  MAE and .001759 change MAE. On the main motion paths, the lowest
  aggregate error across offsets of up to three frames occurred at
  zero for all four policies.
- **Regression suite.** All 64,800 standard updates passed timing and
  sample accounting. The three controls reproduced Experiment 18.
  Scalar traversal preserved numerical results. Ten additional Replay
  runs per solver yielded median times of .596, .593, .594 and .592 ms
  in table order. All four gave .008144 Replay MAE, .002959 switch
  MAE and .004415 scaling MAE. Recovery and Correction each used
  2,489,859 tracked bytes for Replay and peaked at 4,978,304 bytes.
  These counts cover array storage and exclude object headers.

The inherited amd64 SSE2 blend took a median 5.54 ns in isolation
versus 13.27 ns in Go. In 72 alternating lamp sweeps the complete
updates averaged .862 ms with SSE2 and .859 ms in Go. A separate
72-pair shutter test averaged .824 ms with shared intersections and
.822 ms with separate intersections. Neither comparison demonstrated
a clear total speedup in this run.

The lab tests, vet, focused race, pure Go and double-precision checks
passed. Portable regional transfers and blending reproduced every
non-timing field in the 14,336 motion, 12,288 stop and 1,024 isolation
updates. Both default and `gilab_neon` Android ARM64 package builds
passed. No physical phone was timed.

### Reproduction

From `src`, use the four flags `-localized`, `-visibility`,
`-correction` and `-recovery` individually with the standard export
command. Use profile names `recovery` and `paired-recovery` for CPU and
stage profiling respectively. Run timings without competing work.

```powershell
go test -count=1 ./integration_testing/gilab/...
go vet ./integration_testing/gilab/...
try {
    $env:KAIJU_GI_MOTION = '1'
    go test -count=1 -v -run '^Test(EqualBudget|LocalizedIsolation|RecoveryBudget)$' ./integration_testing/gilab
    go test -count=1 -v -tags gilab_local_go -run '^Test(EqualBudget|LocalizedIsolation|RecoveryBudget)$' ./integration_testing/gilab
    $env:KAIJU_GI_RECOVERY_LONG = '1'
    go test -count=1 -v -run '^TestRecoveryBudget$' ./integration_testing/gilab
    $env:KAIJU_GI_VISIBILITY_HOLDOUT = '1'
    go test -count=1 -v -run '^TestVisibilitySceneHoldout$' ./integration_testing/gilab
} finally {
    Remove-Item Env:KAIJU_GI_MOTION, Env:KAIJU_GI_RECOVERY_LONG, Env:KAIJU_GI_VISIBILITY_HOLDOUT -ErrorAction SilentlyContinue
}
```

`RECOVERY` rows use the `BUDGET` columns. Steps 1–32 are moving, 33–48
are the timed stop, and the long version continues to step 128. Each
`SETTLING` row gives scene, path, solver, shared error ceiling and the
first qualifying stopped update. Zero means no confirmed crossing.

### Decision

Keep Recovery as a research control. The weighting change improves
settling relative to Correction, yet it takes longer than both
Localized and Visibility and misses one shared target. Include the
weights-only version in Experiment 20's simplification comparison.
The four extra updates of neighbor support buy little and carry
a measurable transition cost. Keep a short-pause test alongside
the long stops when selecting the default.

Proceed to simplification and the generation-one freeze in Experiment
20. Carry residual lag and missing accuracy into the real-geometry
work in Experiment 21. This study does not establish full-frame cost,
performance on a 2020 phone or comparative results against commercial
engines.

## Experiment 20 · Simplified reconstruction and the generation-one freeze

**Freeze Visibility (Experiment 17) as solver v1.** Use **17 Visibility**
in the lab or `gimeasure -v1`. The alias selects the same algorithm and
CSV identity as `-visibility`. Keep the historical startup modes and
the other four policies available for comparisons. This decision fixes
the analytic-scene reference for the move to triangle meshes.

The reason to keep visibility is easiest to see with a moving shadow.
Two patches can receive the same direct light while a screen blocks
the indirect path between them. A regional average of direct light
alone cannot tell us which path closed. Visibility combines predicted
regional lighting with measurements from replayed paths. It had the
lowest mean motion error, settled faster than Correction and Recovery,
and preserved much of their stability. Localized settled fastest.
Correction had the smallest frame-to-frame error. The choice gives
priority to accuracy across motion and stops, with stability and cost
as secondary considerations.

### What was removed

Select **20 Simplified → Flashlight → Shutter → Rate**. Green shows
a predicted rise in first-bounce light, red a fall. Dim patches have
little or no signal. Switch off Shutter to continue with the lamp
alone. Pause, turn off Sweep, click Step and inspect the adjustment
to the stored samples. Clicking **20 Simplified** again selects Recovery.

- Reuse the learned regional transfer matrix and the two passes over
  paired old and current direct light from Localized. Derive the
  first and later bounce gains from these two passes using Correction's
  filter with no explicit contribution for changing visibility.
- Retain the paired RGB difference on the first bounce, including
  testing the moving shutter at both poses. Remove the extra visibility
  statistics, opening and closing masks, higher-bounce repairs and
  per-receiver RGB damping. Retain just one filter per region beyond
  the regional projection and two stop counters. The temporal replay
  buffer and the per-address region map are still required.
- On stopping, reuse Recovery's one-time adjustment to the weight of
  old samples. Keep the ordinary spatial filter throughout the stop.
  The four-update window, interruption rules, five bounces, 128-region
  cap and fallback to Temporal are unchanged.

### Matched motion

Two rooms and Flashlight each use seven 32-update paths. Ten rounds
rotate the order of the five policies twice. Across **22,400 updates**
the tests check identical residency, fresh rays, replays, direct
evaluations and drops. Each solver used **734,012 fresh rays, 5,290,564
replays, 1,567,385 direct evaluations and three dropped requests** in
one pass through all 14 paths. All four earlier policies reproduced
their Experiment 19 errors and work counts.

MAE is mean absolute RGB error against independent path tracing.
Change MAE measures error in the predicted frame-to-frame change,
excluding the first update of each path. Peak is the largest single
update's mean error. Lower is better. Timings cover CPU cache updates
on a Ryzen 9 5950X running Windows amd64.

| Solver | MAE | Change MAE | Peak | Mean ms | p95 ms |
|---|---:|---:|---:|---:|---:|
| Localized | .00360807 | .00230341 | .011031 | .732 | 1.000 |
| Visibility (v1) | .00357667 | .00164548 | .008954 | .703 | .965 |
| Correction | .00363090 | .00148655 | .009303 | .702 | .960 |
| Recovery | .00363236 | .00148993 | .009303 | .701 | .967 |
| Simplified | .00370391 | .00152572 | .008271 | .696 | .956 |

Simplified reduced peak error by 11.1% versus Recovery while increasing
mean error by 2.0% and change error by 2.4%. It ran faster in 87 of
140 paired trajectories, with a median saving of .0034 ms. The gain
is small relative to timing variation. On the four paths with a moving
shutter, Simplified actually averaged .721 ms versus Recovery's .716 ms.

The smaller peak hides a regression. In Flashlight with a fixed lamp and
moving screen, the peak fell from .009303 to .008271. With both lamp
and screen moving in Two rooms, mean error rose from .003874 to .004425.
On the reversal path, the brief pauses averaged .003657 error for
Simplified versus .003406 for Recovery and .003412 for Visibility.
The first two updates after the restart averaged .003000, .002806
and .002801 respectively.

### Stopping and settling

The eight Experiment 19 stops use 32 moving and 16 stationary updates
each, for **19,200 timed updates**. Moving prefixes reproduce the motion
test. During each stopped pass the solvers each used **421,141 fresh
rays, 381,656 replays, 311,780 direct evaluations and four drops**.
The first four updates retain the shared relighting schedule. From
update five onward all policies follow Localized's recorded schedule.
This excludes adaptive scheduling decisions from those timings.

| Solver | MAE 1–4 | Change 1–4 | MAE 1–16 | Change 1–16 | MAE at 16 | Mean ms 1–16 | p95 ms 1–16 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Localized | .00370378 | .00169994 | .00319069 | .00069885 | .00285570 | .468 | .675 |
| Visibility (v1) | .00385170 | .00132673 | .00344031 | .00057056 | .00314776 | .466 | .678 |
| Correction | .00400137 | .00119918 | .00359450 | .00052171 | .00330302 | .467 | .674 |
| Recovery | .00391805 | .00117319 | .00350314 | .00054054 | .00319812 | .466 | .675 |
| Simplified | .00420038 | .00124907 | .00368625 | .00055182 | .00331872 | .465 | .679 |

Simplified started the stops with more error. Removing extra support
avoided much of the fifth-update jump in change (.000555 versus
.000676 for Recovery). Its mean error over 16 stopped updates still
rose by 5.2% versus Recovery. With unrestricted adaptive sampling, four
forward and reverse stops gave .003535 for Simplified and .003483 for
Recovery, using 213,777 and 213,742 fresh rays respectively. That test
allows different ray counts and is separate from the matched results.

The long test holds the final pose for 96 updates. For each path, the
ceiling is 110% of mean error over updates 81–96 across Localized,
Visibility, Correction and Recovery. Exclude Simplified so it cannot
move the threshold. Report the first update in a run of three at or
below that ceiling. The timings of this verification pass are excluded.

| Scene | Motion | Localized | Visibility (v1) | Correction | Recovery | Simplified |
|---|---|---:|---:|---:|---:|---:|
| Two rooms | Forward | 34 | 50 | 66 | 58 | 59 |
| Two rooms | Reverse | 6 | 7 | 8 | 7 | 7 |
| Two rooms | Lamp and shutter | 25 | 33 | 38 | 28 | 71 |
| Two rooms | Shutter alone | 5 | 48 | 78 | 47 | 89 |
| Flashlight | Forward | 37 | 59 | 61 | 58 | 58 |
| Flashlight | Reverse | 31 | 40 | 45 | 42 | 43 |
| Flashlight | Lamp and shutter | 38 | 59 | 59 | 56 | 55 |
| Flashlight | Shutter alone | 20 | 20 | 63 | >96 | 71 |
| **Median** | | **28** | **44** | **60** | **51.5** | **58.5** |

All 40 settling delays were independently recomputed from the 5,120
logged updates. All four controls reproduced the earlier thresholds
and results. No policy met the four-update goal on any path. Visibility
reached the threshold on every path and stayed below for the rest of
each trace. Simplified reached it on all eight paths but crossed back
above on two, including Two rooms with simultaneous motion, where it
never established a lasting crossing by the end of the trace.

### Which simplifications mattered?

One diagnostic pass used the same eight 32-update prefixes and
96 stopped updates, with the same workloads and reference ceilings.
Each row removes one more feature from the row above it. The intermediate
variants use test overlays with unchanged allocations. Compare quality
only. The motion columns here cover eight trajectories instead of 14.

| Reconstruction | Motion MAE | Motion change | Stop MAE 1–16 | Stop change 1–16 | Median updates |
|---|---:|---:|---:|---:|---:|
| Recovery | .00356358 | .00155008 | .00350314 | .00054054 | 51.5 |
| Remove extra spatial support | .00356358 | .00155008 | .00351054 | .00054610 | 51.5 |
| Remove mask repairs | .00356757 | .00154788 | .00352751 | .00054607 | 52 |
| Remove local RGB damping | .00350912 | .00156505 | .00345658 | .00055025 | 46.5 |
| Remove visibility aggregation (Simplified) | .00360831 | .00156977 | .00368625 | .00055182 | 58.5 |
| Remove stop adjustment | .00360831 | .00156977 | .00371821 | .00052749 | 58.5 |

The biggest loss came from dropping the measured visibility signal.
That step increased 16-update error by 6.6% and added 12 updates to
median settling. The weights-only version reproduced all eight of
Recovery's settling times. Removing the final adjustment left two
paths without a confirmed crossing by 96. The intermediate variant
without local damping is interesting, but it still needs the extra
stop logic and has only the eight-path comparison. Keep it as a
diagnostic. Visibility already supplies a simpler tested reference
without masks, local damping or a special stop policy.

### Other checks

- **Isolation.** All 1,600 updates showed zero measured spill through
  the sealed wall. Each policy used 70,612 fresh rays, 393,772 replays
  and 269,099 direct evaluations per pass. Left and right MAE were
  .011184 and .013115 for Visibility, .012013 and .012780 for Simplified.
- **Stationary scenes.** All five averaged .001582 error across seven
  settled fixtures, with mean cache time between .246 and .249 ms.
  Independent static holdouts averaged .002153 MAE at update 32 and
  .001794 at 96.
- **CPU profiles.** The gather stage including its callees accounted
  for 57% of CPU samples in Simplified and 46% in Visibility. In the
  separate paired Two rooms and Flashlight sweeps, Simplified averaged
  .705 and .627 ms versus Hold's .644 and .573 ms. Visibility took
  .727 and .640 ms in its pairing. With one Go processor Simplified
  took 2.213 and 1.524 ms, with four it took .781 and .606 ms.
- **Storage.** Replay tracked 2,333,491 bytes for Simplified, 2,368,467
  for Localized, 2,451,355 for Visibility and 2,489,859 for both
  Correction and Recovery. Simplified saved 156,368 bytes (6.3%)
  relative to Recovery. Peak storage across the standard exports was
  unchanged at 4,978,304 bytes for both. Fragmented scenes bypass the
  regional prediction. Counts cover solver arrays and exclude object
  headers, measurement scratch space and the renderer.
- **Additional scenes.** Cornell box, Hidden emitter, Sun shaft and
  Thin wall supplied another 12,800 matched updates with a moving
  shutter. Localized had the lowest mean error (.004089) and highest
  change error (.002872). Visibility gave .004205 and .001957.
  Correction and Recovery both gave .004305 and .001759. Simplified
  gave .004565 and .001771, with the highest peak (.010155) in Hidden
  emitter. Its lower peak in the main test did not generalize.
- **Regression checks.** All 81,000 standard updates passed timing and
  sample accounting. Scalar traversal preserved lighting results. The
  four controls reproduced the previous experiment. Replay, switch and
  scaling MAE were .008144, .002959 and .004415 across policies.
  Ten additional Replay runs each yielded median cache times of .597,
  .595, .597, .598 and .596 ms in table order. The v1 alias reproduced
  every non-timing field of the Visibility Replay export. All five
  policies had the smallest aggregate motion error at zero offset
  among references shifted by up to three updates in either direction.

### SIMD and verification

Simplified reuses the amd64 SSE2 transfer and higher-bounce blend.
The frozen Visibility policy uses the paired regional transfer and
its original guided publication. No new assembly was added. At 128
regions the median transfer took 3.58 µs versus 11.78 µs in Go.
The isolated blend took 5.69 ns versus 14.06 ns. Across 72 paired
Simplified sweeps the complete update averaged .629 ms with the
native blend versus .635 ms in Go. In another 72 pairs with the
moving shutter, shared intersections averaged .700 ms versus .708 ms
for separate tests. These small differences varied by scene.

Lab tests, vet, focused race, pure Go and double-precision checks
passed. Portable regional kernels reproduced every non-timing field
in all 43,200 motion, stop and isolation updates. Both default and
`gilab_neon` Android ARM64 package builds passed. No phone was timed.
The native lab captures show the live controls during verification.
Use the separate timing runs for performance comparisons.

### Reproduction and handoff

From `src`, run the matched commands in Experiment 19. They now
include all five policies. The additional controls are `-simplified`
and the `simplified` and `paired-simplified` profiling names.

```powershell
go test -count=1 -run '^TestSolverV1$' ./integration_testing/gilab
go run ./integration_testing/gilab/cmd/gimeasure -v1 -suite replay
foreach ($mode in 'localized','visibility','correction','recovery','simplified') {
    go run ./integration_testing/gilab/cmd/gimeasure "-$mode" | Set-Content -Encoding ascii "$mode.csv"
}
```

`TestSolverV1` pins the amd64 float32 Two rooms shutter trajectory
at seven checkpoints through four updates after motion stops. It checks
work counts and both errors, allowing 0.0000001 absolute numerical
tolerance and making no assertions about wall time. Use the full
matched test for other motions and long recovery.

This concludes the analytic reconstruction series. Carry the frozen
v1 reference into Experiment 21, arbitrary triangle mesh transport.
Keep the existing references independent of the new geometry path.
Long settling times, moving shadows and the region limit remain open.
These are CPU laboratory results. They do not measure a complete Vulkan
frame, sustained mobile performance or relative performance against
Unity or Unreal.

## Experiment 2 · Surface cache

1. In **Two rooms**, press **Pause** and **Restart**. Watch the selected
   far wall. The first update can already see light reflected once.
   Press **Step** four times. Each update can carry the previous results
   one surface farther. A particular tile can take longer to find light.
2. Enable **Rays**. Each step traces new directions. Blue rays reach
   geometry and gold rays leave the cutaway. Change the ray count at the
   lower right of the viewport to try 1, 2, 4, 8, 16 or 32 rays per tile per update.
   This restarts history. **Restart** keeps the camera and reference.
3. **Resume** for a second, then pause. Toggle **Raw** to see just the
   current batch without temporal or neighborhood smoothing. Higher bounces
   still read the previous frame. **Patches** disables interpolation and
   replaces pixel shadows with the selected patch estimates.
4. Enable **Residency** and fly around. Mint marks tiles requested by the
   sampled view, blue marks other resident tiles, gold marks a first update
   and gray means no history. Switch it off to see lighting. While paused,
   moving to previously unseen geometry can reveal missing lighting.
5. Choose **Flashlight** and **Sweep**. Watch the beam move, then isolate
   **Bounce 1**. The lamp keeps moving while the cache uses shorter history
   and patch shadows. **Pause** freezes both. **Step** advances by 1/60 s.
   Stop the sweep to restore 32 direct samples per pixel. **Moving figure**
   uses the figure arrows instead. Geometry, paint, patch size and manual
   source changes restart the cache. Closing the door should immediately
   black out the other room, even in **Thin wall**.
6. Choose **Error**. This stops the sweep and starts the independent
   reference. Wait for 256 paths per pixel, pause, then switch between
   **1 Graph** and **2 Cache**. They share the same view, selected patch,
   light, bounce depth and reference. Each solver switch starts a new
   solution. **Stale links** is a fault injection specific to the graph.

### How the cache works

The lab uses face and grid coordinates as stable addresses. It allocates
history for sampled visible surfaces, the selection and off-screen surfaces
reached by their rays. Only the first two groups request more tiles. Without
this limit, hidden surfaces could keep one another alive forever. The pool
holds up to 8,192 tiles and retires unrequested entries after 12 updates.
The small cutaways can fit almost entirely in the pool. Geometry metadata
and the display buffer still cover the full fixture.

A software bounding volume hierarchy accelerates intersections with the
rectangles. Each tile casts fresh cosine-weighted rays. A shadow test at
each hit estimates the first bounce even when that surface has no history.
Later bounces read the preceding layer from the last update. The solver
publishes all new estimates together. Each layer starts with a running
average, then uses an exponential moving average with a minimum new sample
weight of 1/32, or 1/4 during sweeps. A face-local 3 × 3 filter smooths
indirect light. Bilinear reconstruction skips unavailable centers and
renormalizes the weights. The reference uses brute-force intersections.

The cache timer covers allocation, tracing, history and the neighborhood
filter. The ray count excludes light visibility tests. View time covers
the last full camera or shadow refresh. Neither timer includes per-pixel
reconstruction, UI drawing, reference tracing or GPU upload. This CPU
prototype uses flat diffuse faces at fixed spacing. It does not establish
mobile performance or enable GI in the game renderer.

## Experiment 1 · Fixed graph

Click **Start guide** below the scene for an 11-step walkthrough. It resets
the experiment to **Two rooms** and tracks one tile on the far wall from
direct illumination through five bounces. Use **Next** and **Back** to
compare the same tile across steps. **Exit** leaves the controls at the
current step. Picking a new tile, flying or changing the experiment also
leaves the guide.

At step 8, click **0**, **1** and **2** in **Follow one light path**.
The highlighted line shows light arriving at the white ring. The other
segments fade so you can follow one fixed route. Changing the depth with
the arrow keys can choose an entirely different route.

At steps 10 and 11, watch where the same ray ends. The red dot marks
the closed door. The red extension shows the obsolete part of the cached
ray. The corrected ray ends at the door, and the right room goes dark.

## Explore freely

Hover over a control or inspector value for a short explanation. Move away or
click to dismiss it. Saved frames taken with **S** omit the tooltip.

1. Stay in **Two rooms**. Click the far wall in the right room. The gold
   outline marks the selected patch, a small tile with one lighting estimate.
2. Click **Direct** in the inspector. Only surfaces that see the lamp
   receive light. Click **Bounce 1** and then **Bounce 5**. Compare the
   fronts of the blocks and the ceiling.
3. Choose **Isolate** and click **Bounce 2**. This shows light that
   reflected from two other surfaces before reaching the visible surface.
   Increase exposure to see fainter bounces. The numbers stay in linear light.
4. Turn on **Light path**. Start at **L** on the lamp. Point **0** receives
   direct light. Each subsequent number marks another surface receiving
   reflected light. The last number is your selection. Use the left and
   right arrow keys to change the depth. This shows one contributing route,
   chosen by following a bright sample at each step. The full calculation
   adds all sampled contributions.
5. Return to **Cumulative** and **Bounce 5**. Choose **Closed**. The right
   room should go black. Choose **Stale links** to intentionally use
   open-door visibility for the indirect calculation while keeping the
   door closed for direct shadows. The residual glow is a light leak.
6. Choose **Error** and wait for 256 paths per pixel. The independent
   path tracer sees the closed door. Bright pixels reveal disagreement.
   Select **Lighting** and **Open** to restore the starting experiment.

## Reading the controls

| Control | What to look for |
| --- | --- |
| View / Reset | Cycle through right, left and center cutaways or return from free flight to the last preset. |
| Patches | Shows the grid. In Lighting it replaces smooth reconstruction and per-pixel direct shadows with the patch values. Toggle off to compare. |
| Rays | Shows up to 48 actual hemisphere samples. Blue ends at geometry. Gold escapes the front opening. Red shows the part of a stale sample beyond its current blocker. |
| One ray | Use the arrow keys or inspector arrows to step through every sample. **Follow hit** selects the patch it landed on, including a patch hidden from the camera. |
| Connections | Up to twelve other patches that send the most light to the selection. Thickness represents their relative contribution. Click a donor in the inspector to select it. |
| Light path | **All** shows the full route. A numbered stop reveals its paint, the incoming sample and its share of the layer. At reflected stops, **Inspect this ray** jumps to that tile and replays its sample in isolation at the matching bounce depth. |
| Light per bounce | Each bar shows one bounce's outgoing luminance at the patch center. The longest bar sets the scale for this patch. Click any bar to change depth. |
| Paint and Normals | Inspect surface color without illumination or the XYZ direction of each surface mapped to RGB. |
| Path trace and Error | Compare continuous light paths with the patch estimate. Error displays absolute per-channel differences. Mean error is measured before exposure, tone mapping and overlays. |
| Paint color and light arrows | Change the left wall color or move the emitter. Existing visibility links can be reused. The figure control moves geometry and forces a rebuild. |
| Patch size and ray count | Swap between 20 and 40 cm maximum tile widths and 48 or 192 samples per patch. Compare noise, CPU time and error. |

The four path overlays are mutually exclusive. Click the active one again to
hide it. They draw through geometry so that hidden paths remain inspectable.
**HIDDEN** means another surface obscures the selected patch center from this
camera. **OFF VIEW** means the patch center is outside the picture. Press
**F** to find it again.
Connection and light path lines join patch centers. **One ray** shows the
exact intersection. The inspector and overlays always describe the patch
solver, even when viewing the reference.

### What does a sample's percentage mean?

Suppose stop 1 says that ray 30 supplies 2% of the layer. At this tile,
the solver adds light arriving from every sampled direction, multiplies by
the tile's paint color and divides by the number of rays. Ray 30 accounts
for 2% of that first bounce's brightness here. At stop 0 the samples come
from the lamp instead. Each stop has its own total. The bars above always
refer to the last patch in the route.

## Other experiments

- **Cornell box** shows color transfer from opposing walls onto neutral blocks.
- **Flashlight** moves a narrow beam. Look for bright regions missed by coarse patches.
- **Hidden emitter** lights the room from the open face outside the picture.
- **Sun shaft** uses a narrow directional lobe on a rectangular source to
  approximate light entering from the side.
- **Moving figure** moves a box mannequin in steps. Inspect changing shadows.
- **Thin wall** repeats the doorway test with a 2 cm partition.

## What the numbers mean

Each rectangular face owns a separate grid. At each patch center the solver
casts cosine-weighted rays and remembers the first patch hit or an escape.
Direct lighting averages 64 area-light samples per patch. Each bounce
averages the previous layer over the stored directions, counting misses as
black, then multiplies by the receiving patch's diffuse reflectance.
Smooth mode interpolates indirect light within each face and uses 32
direct samples per visible pixel. Shadow boundaries, hidden patch centers
and small sources are useful places to look for approximation error.

The progressive reference samples continuous positions along random paths.
It shares the geometry, area-light model and five-bounce limit but never
uses patch links. Results appear at 4, 16, 64 and 256 paths per pixel.
Finite sampling still contributes noise to the error view. Changing the scene
or camera restarts the reference. The 896 × 448 image is a cutaway with an open
front, diffuse surfaces and no sky or specular transport.

The bottom row times visibility construction, patch relighting and camera
sampling separately on the CPU. Patch slots include faces hidden by adjacent
geometry. These are experiment timings. They exclude UI drawing, GPU upload
and path tracing. For the production renderer see [hardware ray tracing](ray_tracing.md).

## Reproduce the checks

Run `go test -count=1 ./integration_testing/gilab` from `src` for deterministic
visibility, energy, reference and interaction checks. For Experiment 2 run
`go test -v -count=1 -run Surface -bench Surface ./integration_testing/gilab`.
The quality test reports mean absolute linear RGB error for indirect light
on a fixed grid of visible points against 256 paths per point. It compares
the first filtered update, the 32nd filtered update, its raw samples and
the original 192-ray graph at the same 20 cm spacing.
The frame benchmark includes the update and CPU drawing with a stationary
camera. It excludes the native window, texture transfer and presentation.
To drive the native
window through the controls and save screenshots, run this from the root
with a fresh output directory. Leave the window alone until it exits.

```powershell
$env:KAIJU_GI_LAB_CAPTURE = Join-Path $env:TEMP ("kaiju-gi-" + [guid]::NewGuid())
try {
    .\kaiju-gi-lab.exe -integrationtest=gi-surface
    Write-Output $env:KAIJU_GI_LAB_CAPTURE
} finally {
    Remove-Item Env:KAIJU_GI_LAB_CAPTURE
}
```
