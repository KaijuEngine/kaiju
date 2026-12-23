# Afterlight · First bounce in the Kaiju renderer

**P1 remains open.** Afterlight demonstrates dynamic bounce from a hidden reflector on desktop and the Surface Duo 2. The [current ledger](qualification.md) includes the Surface Duo 2 sustained run and [sixteen-order prototype](transport.md). Watch the [moving partition](door-final.mp4) and inspect the [independent checks](door-verification.md). The first-bounce trials below remain controls. GI remains opt-in.

[Watch the desktop comparison](adaptive.mp4) · [Build and play](../../../../tools/gi-production/PLAY.md) · [Android runner](../../../../tools/gi-production/android/README.md) · [Current handoff](../CURRENT.md)

## Latest results

The [adaptive trials](adaptive.md) measured the same game with GI disabled and updating. Times are mean host intervals in milliseconds. Each measured arm and route has 720 valid updates. The short motion segment precedes the full turn.

| Device and raster | Moving off | Moving on | Moving increment | Idle increment |
|---|---:|---:|---:|---:|
| RTX 4070 at 1280 × 720 | 0.426 | 0.761 | +0.335 | +0.082 |
| Duo 2 at 1280 × 720 | 26.401 | 28.241 | +1.841 | +1.869 |
| Duo 2 at 1892 × 1344 | 72.684 | 76.592 | +3.908 | Unmeasured |

- **Display cost.** The Duo 2 cleared 30 updates per second in the short 720p test. Idle exceeded the 0.3 ms allowance. At full panel size, compositing alone cost 38.896 ms with GI off. [Pass timings](duo-native-passes.json)
- **Coverage.** [Independent review](adaptive-checks.md) found the earlier EastPier jump absent on this replay, with residual edge changes during blackout. A [frozen texture on the original triangles](filtered.md) restored exact zero-light coverage on desktop. Its 720p phone idle increment averaged 0.571 ms with substantial timing drift, before any dynamic updates.
- **Accuracy.** At floor frame 101, [independent integration](truth.md) found a 1.90% deficit with ideal bilinear taps and 15.58% with sampled shared illumination. Raising the global direction count to the ray cap [still missed the finite-donor tolerance](directions-168.txt). These are separate diagnostics.
- **Qualification.** The owner selected the Surface Duo 2 for development and qualification. Sustained mobile performance, complete memory peaks, ordinary point shadows, presentation latency and mobile image parity remain open. See [remaining work](../ENGINEERING_DEBT.md).

## Initial spatial and uniform controls

The rest of this report preserves the earlier builds, timings and failure cases. Their controls and captures are separate from the adaptive and filtered trials.

[Build, play and reproduce](../../../../tools/gi-production/PLAY.md) · [Android](../../../../tools/gi-production/android/README.md) · [Motion comparison](motion.mp4) · [Short results](desktop.json) · [Raw trials](timings.zip) · [Build and input hashes](builds.json) · [Lighting audit](donor-audit.csv)

## Scope and controls

Codex working tree based on `c5c04c9b6f7a8e74a7b0d1eb0271c6fa90dd6488`. The control used an exported copy of that engine. Windows 10.0.26100, Ryzen 9 5950X, RTX 4070, driver 610.88, Go 1.27.5 windows/amd64. Release Vulkan, 1280 × 720 game and scene raster, uncapped. The editor uses `debug,editor,filedrop,rawsrc`. The game uses `surfacegi` except in the unmodified engine. Asset IDs differ between authoring runs. Preserve each game.dat with its own executable. The hashes distinguish the short trial executable, the later playable release with wall-clock pacing and the mobile package.

The Stage imports a generated grouped OBJ and textured floor. A single white shadow-casting point light traverses a red reflector behind the starting camera. The Visitor travels, turns 155°, returns and observes a blackout. The tour repeats every 360 simulation updates in diagnostic mode. The [movie](motion.mp4) shows GI disabled on the left and shared on the right, ticks 010–372 at 30 updates per second. Both sides use the ordinary opaque pass, post path and swapchain. Playback rate is normalized. Only diagnostic captures read images back.

- **Original** uses the prior engine and no GI hooks. **Off** uses the modified engine with no opt-in, zero sites and zero uploads. **Lookup** freezes the initial result to price the receiver. It still pays startup.
- **Live** uses 32 cosine directions per site and exact point-light visibility at each accepted first hit. Exact here describes the shading location. It does not establish sampling accuracy.
- **Shared** reuses shading within 35 cm world cells on one donor face, with a connection check and separate per-hit reflectance. Reuse does not guarantee common lamp visibility. **Audit** compares both on the same stored rays, outside timing runs. Indirect modes isolate the reflected diffuse contribution.
- The map has six subdivisions per triangle, 276 triangles, 7,728 receiver sites and 247,296 directions. The CPU builds visibility and a spatial directory once, reconciles shared edges, relights the donors and publishes incident RGB to a per-frame Vulkan storage buffer. The shared opaque PBR shader resolves the triangle from position and normal. The game has no light bake. Sky and ordinary specular remain separate.
- This test covers fixed, unskinned opaque instances and one view-selected point light. The donor approximation uses base and ORM samples, instance tint, metallic and a Lambertian diffuse factor. It does not evaluate arbitrary off-screen graphs, deformation, other light types, translucent occlusion, hidden sources omitted by the camera light list or a general streaming world. Each view owns its own state. The geometry builder rejects unsupported placements and oversized workloads. Inspect skipped counts and fallback reasons. The gallery reported zero skips and no fallback.

## Paired short desktop timings

Each route used three independent trials. Each trial launched five modes and their reverse, reversing the initial order on the middle trial. Fresh processes, 32 warm updates and 120 measured intervals each. 60 blocks, 7,200 measured intervals, 720 per mode and route. Host ticks 34–153 and ordered GPU sequences 33–152, 1 ns timestamp period, 64 valid bits, no dropped timed passes. Paired differences use the same tick and corresponding off block. The comparison covers the initial moving segment before the large turn. The full loop appears in the captures and sustained workload.

| Mode | Moving mean ms | Mean over off | P95 paired delta | Idle mean ms | Idle over off |
|---|---:|---:|---:|---:|---:|
| Original | 0.452632 | +0.002434 | 0.1933 | 0.426637 | +0.009357 |
| Off | 0.450199 | 0 | 0 | 0.417280 | 0 |
| Lookup | 0.513053 | +0.062854 | 0.2481 | 0.478733 | +0.061453 |
| Live | 8.669468 | +8.219270 | 8.6896 | 0.474482 | +0.057202 |
| Shared | 0.859651 | +0.409452 | 0.5948 | 0.490159 | +0.072878 |

Shared minus off trial means were 0.424, 0.413 and 0.391 ms moving, 0.074, 0.070 and 0.074 ms idle. The moving shared cost over the original was 0.407 ms. Host intervals measure throughput. They exclude startup and cannot establish scanout latency. GPU and CPU recording overlap. Per-arm distributions, deltas, record, present, pacing and opaque pass data are in [desktop.json](desktop.json). Do not add overlapping times or infer equal quality from speed.

The exact field and CPU atlas report 7,342,944 bytes. Shared reports 8,079,136 bytes with 8,522 donor entries. Both allocated 743,244 bytes for three in-flight GPU buffers. A moving update copied 92,736 logical bytes after first publication. The stationary shared field updated once and copied zero bytes at tick 60. The CPU count excludes later light storage, captured instances, UV and texture mirrors, transient builder memory, workers, allocator overhead and retired resources. These are partial counts, not peak memory or traffic.

## Sustained desktop trial

[Two uninterrupted runs](sustained.json) used the spatial lookup, six subdivisions and one full warm loop each. Each measured interval runs from one camera update to the next. Both arms finish at a full loop boundary. They replay identical simulation poses at different wall-clock rates. The archive hashes in the JSON identify the ordered binary records under `.cache/gi-sustained01`. The [runbook](../../../../tools/gi-production/PLAY.md) includes replay and analysis commands.

| Desktop Vulkan | Disabled | Shared |
|---|---:|---:|
| Seconds | 1800.016 | 1800.286 |
| Intervals | 4,187,520 | 2,252,880 |
| Mean ms | 0.42985 | 0.79910 |
| P95 ms | 0.5922 | 0.9432 |
| Worst ms | 70.573 | 8.128 |
| First five minutes ms | 0.42547 | 0.79910 |
| Last five minutes ms | 0.42846 | 0.79790 |
| Process peak working set MB | 184.77 | 166.34 |
| Mean board power W | 195.4 | 154.5 |
| Peak GPU temperature °C | 71 | 67 |

The difference of means was **0.36925 ms**. Pairing by tick for the common number of whole laps gave +0.36870 ms mean, +0.54470 ms P95 and +0.67090 ms P99. The CPU sampled the latest completed GPU timestamp, repeating and skipping 14,821 sequences off and 65,509 on. No timed pass overflow. Use ordered GPU timings from the short runs. These are one pair on a shared development workstation. Android packaging, development and telemetry occurred during part of the off arm. The two long disabled intervals over 33.33 ms remain included. Neither sample measures whole-system power, display latency or isolated GI memory. Lower board power at lower throughput does not establish an energy saving.

## Physical Android comparison

After unlocking, the Fold 4 ran the native shared game and showed the gallery on its 2316 × 904 display. The owner reclaimed it before timing. Afterlight was stopped. The owner supplied a Surface Duo 2 as the replacement development device. It runs Android 12 on an Adreno 660. The game and internal raster were both 1892 × 1344. GPU timestamps used 48 valid bits and a 52.083332 ns period.

One complete mirrored moving trial yielded 240 intervals per arm with host ticks 34–153, GPU sequences 33–152, and no missing timed passes. [Results](duo.json) · [Raw records, package hashes and rejected startup logs](duo.zip) · [Recompute](../../../../tools/gi-production/android/partial.py)

| Mode | Host ms | Mean over off | P95 paired delta | GPU ms | Opaque ms | CPU record ms |
|---|---:|---:|---:|---:|---:|---:|
| Original | 72.788 | +0.475 | 1.707 | 72.784 | 33.345 | 1.182 |
| Off | 72.313 | 0 | 0 | 72.303 | 33.115 | 1.159 |
| Lookup | 92.884 | +20.571 | 22.567 | 92.875 | 53.659 | 1.248 |
| Shared | 92.823 | +20.510 | 22.472 | 92.818 | 53.677 | 8.625 |
| Live | 96.326 | +24.013 | 34.414 | 96.341 | 55.841 | 33.079 |

The original game managed about 13.7 updates/s. Opaque rendering alone took about 33 ms. The remaining GPU work took about 39 ms. Price the underlying renderer separately. The shared path reduced CPU record time, while the opaque lookup still added about 20.5 ms. Five in-flight buffers reported 1,238,740 GPU bytes. These are moving scenes with the lookup arm frozen after its initial update. This series has no stationary camera arm. The [adaptive trials](adaptive.md) include one.

The second trial initially recorded four valid blocks before an Android installation timeout and a Google Play Protect dialog. After owner review, the [resumed controls](duo-resumed.zip) completed the second trial with an interruption. Several cold launches had a portrait raster or stopped presenting during a focus change. The invalid intervals had zero GPU sequences and were rejected. Early retries predated preservation of rejected files. The new [single-install results](adaptive.md) remain separate.

## Independent checks and failures

- Original and off matched all 921,600 pixels at the initial held pose. Lookup and live matched at that pose. A separate verifier projected the authored box extents into the camera and excluded five pixels at silhouette edges. With the hidden panel black versus red, the shared indirect Plinth mean difference was +21.74/+1.89/+0.69 display codes across 28,530 pixels. Exact was +21.38/+1.86/+0.67. Both changed 93.91% by more than one code. All 20,425 masked metal pixels were unchanged.
- The sealed control interior was exactly black. Lifting the partition lit 52,770/52,770 tested pixels above one code, mean shared +43.31/+33.79/+29.23. Three sky-colored edge pixels also occur with GI off. Count those separately as a baseline wall/floor defect. Earlier diagnostic launches with the wrong adjacent archive are discarded. The corrected controls use identical executables beside each changed archive.
- Shared and off matched during all 36 blackout frames 325–360. Light returned on frame 361. Frames 370–372 repeated 010–012 exactly. After the turn at 310 the matte Plinth gained +31.66/+25.13/+22.63 with 23,483 unchanged metal pixels. This establishes repeatability on the route. A synchronized display-latency test remains open.
- Welding eligible coplanar boundary sites reduced EastPier diagonal discontinuity from P95 9 combined and 28 indirect codes to at most one code across 676 rows. Broad bands and blotches remain. At frames 101→102, the shared 3 × 3 patch near (2.5, 2.7, −2.325) jumped from (82, 66, 58) to (92, 76.56, 68) indirect. The repaired exact replay moved by less than one code there. Across 42,000 upper pier samples, P95 indirect step was 8 shared and 1 exact. Combined was 3 and 1. This is a local temporal failure.
- The original audit read asynchronous counters and skipped update IDs. The synchronized [rerun](donor-audit.csv) covers all ticks 3–372, including the unchanged blackout. All 363 captured audit frames matched shared byte for byte. Across 334 lit records the mean relative sum of absolute incident RGB differences was 8.961%, maximum 9.482%. The 15% aggregate test and speed check pass. They missed the local defect. This bounded challenger is closed and remains experimental.
- [Independent area quadrature](../../../../src/rendering/gi/incident/independent_test.go) tests a rotated finite donor and both shadow segments. At 4,096 rays the worst measured channel error was about 1.19%. At the runtime 32 rays, a partially occluded case missed the 5% diagnostic by a large margin, reaching **45.84%** error. Sealed values were zero. [Ideal site values](../../../../src/rendering/gi/incident/chart_test.go) isolate interpolation on that triangle. At 703 interior points the full and clipped donor showed normalized errors 1.749% and 1.771%, brightness 98.42% and 98.45%. Changing quadrature resolution moved the references by at most 0.0021%. Sealed interpolation was zero. This test covers a smooth synthetic receiver. It does not bound chart error on the whole gallery or across a shadow cutting one receiver.

## Receiver decision

The [independent verifier](../../../../tools/gi-production/verify/README.md) reproduced the [tour checks](verify.txt). Its [ideal chart test](../../../../tools/gi-production/verify/ideal/README.md) isolates only the light lost when the hidden panel turns black. It integrates over the panel with independent visibility on both segments, then interpolates accurate chart samples at the same stratified receiver positions. Full-area error, worst patches, two resolution checks and an independent quadrature rule are in the logs. This diagnostic omits other donors, runtime ray error, final shading and later bounces.

| Ideal panel transfer | Six subdivisions | Thirteen subdivisions |
|---|---:|---:|
| Passing region/pose cases | [12/15](ideal.txt) | [15/15](ideal-13.txt) |
| Exposed floor normalized error | 20.46–25.72% | 5.26–6.54% |
| Exposed floor brightness | 84.42–85.89% | 97.34–97.66% |

The six-subdivision floor missed even with accurate values at all sites. Thirteen is the largest uniform count on 276 faces at 32 directions within the 1,048,576 direction limit. This was a single resolution check after the failure, on exposed development poses. The extra samples are costly.

For the second receiver the renderer expands each flat opaque triangle into its own sampling lattice. Each new vertex fetches one incident value. Rasterization interpolates the incident term. The alternative keeps the normal material shading, initial geometry for shadow rendering and the spatial method as a control. The current test accepts ordinary single placements of fixed flat meshes without a depth prepass or custom vertex effects. It falls back on unsupported placement input. Use the [desktop recipe](../../../../tools/gi-production/PLAY.md) for reproduction.

| Additional desktop host time over off | Spatial 6 | Vertex 6 | Spatial 13 | Vertex 13 |
|---|---:|---:|---:|---:|
| Frozen lookup idle ms | 0.059 | 0.090 | 0.055 | 0.264 |
| Updating shared idle ms | 0.039 | 0.077 | 0.052 | 0.268 |
| Updating shared moving ms | 0.434 | 0.434 | 1.168 | 1.218 |
| Updating shared paired P95 moving ms | 0.600 | 0.582 | 1.480 | 1.609 |

Each column uses three mirrored trials within one release per resolution. [Six results](receiver-6.json) · [Six raw](receiver-6.zip) · [Thirteen results](receiver-13.json) · [Thirteen raw](receiver-13.zip). These are separate trials from the original integrated comparison. At six the vertex path has 7,728 vertices, 9,936 triangles, 953,856 geometry bytes and three 92,752-byte slots. At thirteen it has 28,980 sites, 13,705 shared donors and reports 29,055,304 CPU and 4,732,896 GPU bytes. The partial total already exceeds 32 MB.

[Image checks at six](lattice.txt) found identical disabled output, black sealed interiors and the same EastPier jump. Of 334,540,800 combined pixel comparisons, 29,668 differed by more than one code, with a maximum of 173. Differences remain in the blackout where no incident light should be visible. The vertex alternative is not pixel-equivalent to the original geometry. Neither uniform configuration establishes a viable default. Keep the two for diagnosis. The uniform mobile vertex build was signed but has no measurements. Do not extrapolate desktop cost to mobile.

## Authoring and verification

The original, integrated and receiver-test projects passed disk validation. Each has 25 entities, four components and five editable materials out of five. The 23 imported parts remain individual Stage entities. Visitor and Track lamp have their own project components. The native OBJ fallback was inspected and converted to an editable Studio graph. The [authoring runbook](../../../../tools/gi-production/PLAY.md) records the isolated material, texture, Stage, input and component round trips, the changed lamp position in Play and the preview comparison. The Stage preview needed a fix for loading converted meshes. The editor regression test covers it.

The normal Windows automation process failed to start. A disposable Go build overlay opened the authored Gallery through the editor, called its normal Validate Authoring action and selected Track lamp. The live check reported zero issues, four components and five of five editable materials. The [inspector capture](inspector.png) shows the lamp stroke 1.25, period 360, intensity 12 and shadow control. The [production preview](preview.png) and [game](game.png) contain the same visible scenery. The editor does not opt into this project’s runtime GI. The component edit and Play comparison used editor automation. A manual GUI field edit was not verified. No authoring exception was approved.

From `src`, with a current SPIRV-Cross on PATH for DXIL checks, run the following. The last command deliberately reproduces the low-sample failure.

```powershell
go test -count=1 ./rendering/gi/... ./rendering ./rendering/dxil ./materials ./generators/spirv ./rendering/materialbuild
go test -count=1 -tags="editor,debug,filedrop,rawsrc" ./editor/automation -run TestProductionPreviewReadsConvertedMesh
go test -count=1 -v ./rendering/gi/incident -run 'TestIdealFiniteDonorChart|TestIndependentFiniteDonor'
go test -count=1 -v ./rendering/gi/incident -run '^TestIndependentFiniteDonor$/n6' -args '-incident.rays=32'
```

The regular suites passed. The older SDK SPIRV-Cross failed baseline translation. The rerun used the local newer Khronos build. Only the affected stock shader products and reflected layouts belong to this change. No E1–31 sources or unrelated submodule changes are included.

## Exit decision

Retain the integrated renderer, exact first-hit control and replays. Codex owns the [open dependencies](../ENGINEERING_DEBT.md). Device review enabled new [matched trials](adaptive.md). Use the [latest results](relaxed.md) to revise the receiver and sampling methods and retest both. Sustained Duo 2 qualification and competitive evaluations remain open.
