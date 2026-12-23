# Disabled Afterlight instability on the Surface Duo 2

**Extra Vulkan pass barriers failed to stabilize the image.** One disabled 1280 × 720 idle replay produced the following results. Each block used eight RGB samples from the renderer's composite before display composition. Deltas compare each sample with the first in its own block.

| Block | Distinct images | Most changed pixels | Largest channel delta out of 255 |
|---|---:|---:|---:|
| Ordinary | 8 | 305 | 230 |
| Depth dependency | 7 | 162 | 125 |
| Full pass dependencies | 8 | 273 | 230 |
| Ordinary restored | 6 | 207 | 125 |

The [session log](parity.log) starts at the launch marker. The [summary](parity.json) includes all four first hashes and the standard off checks at ticks 60, 90 and 120. The additional probes start at tick 33, step by 13 and repeat the schedule every 130 ticks. The launcher verified APK SHA-256 `18d0d4f1a37a519bf1dc00300825deb56da8c1ba4f53253181f3abc536d5bdab`. The archive SHA-256 was `4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa`, the same [dedicated material cook](dedicated-authoring.json) with the original disabled shaders.

## What the comparison rules out

The [opaque pass](../../../../src/editor/editor_embedded_content/editor_content/renderer/passes/opaque.renderpass) uses a shared depth attachment with a clear and a store. Its three self-dependencies cover fragment shaders. [Image transitions](../../../../src/rendering/gpu_device_image_vulkan.go) skip unchanged layouts. This suggested a hazard between depth writes across consecutive frames. The [test](../../../../tools/gi-production/verify/parity/parity.go.txt) inserted one read/write dependency across early and late fragment tests before each opaque pass. The next block inserted all-command memory dependencies before and after every render pass recorded through the same path. At tick 319 the log confirms 232 barriers for 58 opaque passes.

At that tick all 56 pixels at X 848–855 and Y 449–455 changed from the block baseline. The largest change went from RGB `ececec` to `060607`. Full pass dependencies alone cannot repair this. The result leaves open hazards inside a draw, shader behavior, attachment contents and device-specific behavior. Readbacks perturb scheduling. These samples provide no performance result.

The [center-ray check](../../../../tools/gi-production/verify/parity/bench_rays.py) uses the authored camera and all 23 [mesh boxes](../../../../tools/gi-production/gallery.py). In that rectangle all 56 rays encounter the bench front first, then the floor at least 1.562 m farther along the camera depth axis. Row 456 immediately below at X 848 sees the floor. Overdraw is possible here. Ordinary coplanar depth fighting is unlikely. This calculation predicts geometry only.

The disabled Plaster fragment module had SHA-256 `a6fc2dfc2bb50224afeb025d57b69a207891c3232bfef0e9feef5850e626b1ee`. Its four material samples precede the first conditional branch. The normal variance branch checks a uniform reflection setting, and the tangent frame derivatives execute after reconvergence. The two undefined vector lanes are discarded by shuffles. There are no subgroup operations. Point-light shadow samples are skipped because the [light record](../../../../src/rendering/light.go) starts with shadow index −1 and [only the directional caster](../../../../src/rendering/global_shader_data.go) gets a raster index. The 8-pixel alignment alone does not establish a derivative or subgroup fault. Current-depth instance culling requires [at least 1,024 placements](../../../../src/rendering/static_instances_vulkan.go), which the Gallery does not have.

## Replay

Use the [compact build procedure](compact.md) to produce the dedicated cook and a matching published project. The recorded source was `.cache/gi-published-game2`. For another cook, verify its ordinary shader bytes first with [dedicated.py](../../../../tools/gi-production/verify/dedicated.py). Supply the matching `--source DIR` and `--archive SHA256` to preparation and the expected archive hash to capture. The runner checks the installed package, device, foreground, viewport, launch token and build marker. Use fresh scratch directories and one authorized matching device. Avoid concurrent timing jobs.

```powershell
$d = 'tools/gi-production/verify/parity'
python -B "$d/check.py" --read --log docs/research/gi/p1/parity.log
python -B "$d/test_parity.py"
python -B "$d/prepare.py" prepare
python -B "$d/prepare.py" apk
# Set $apk to the exact printed path for this diagnostic.
python -B tools/gi-production/android/session.py install --serial $serial --model "Surface Duo 2" --apk $apk
python -B "$d/check.py" --serial $serial --apk $apk --log .cache/gi-barrier-replay/run.log
```

## Attachment comparison

Append `--attachments` to both preparation steps and the capture command, use the resulting APK and save to `.cache/gi-attachment-replay/run.log`. Use `check.py --attachments --read --log PATH` to analyze the saved markers. Both diagnostics accept only published idle play with GI disabled. Their readbacks are excluded from timing.

The [attachment probe](../../../../tools/gi-production/verify/parity/planes_parity.go.txt) samples 12 frames from tick 41 to 228. A single render-thread callback reads the composite, opaque HDR color, world position, normal and the same composite again. Both composite reads and the opaque pass counter must agree within each callback. The [comparison](../../../../tools/gi-production/verify/parity/planes_trial.go.txt) counts changes relative to tick 41 and their overlap with visible RGB differences. It separates XYZ from flags, normal from material response and HDR RGB from alpha. The log includes full-plane hashes and the pair of raw texels at each largest display change. Stable geometry with changing color suggests shading. Changes to position and normal at the same pixels implicate coverage or attachment writes. A varying composite with stable inputs calls for examining later passes.

### Opaque pass result

The [attachment log](parity-attachments.log) and [decoded pairs](parity-attachments.json) came from APK `54217c9bd87cacab6107cf68de23ccf6e33b44721f4dd038d118ffe7f5df3084` with the same archive. Among 12 samples there were 11 distinct composites, 11 HDR color images, 11 normal and response images and **one position image**. Position and flags matched across the full frame on every sample. The following counts include repeated observations at the same coordinates, each compared with tick 41.

| Output | Changed pixel observations | Also changed composite RGB |
|---|---:|---:|
| Composite RGB | 2,332 | 2,332 |
| Opaque HDR RGB | 2,465 | 2,323 |
| Opaque alpha | 0 | 0 |
| World XYZ and flags | 0 | 0 |
| Normal XYZ | 1,927 | 1,785 |
| Material response | 2,297 | 2,297 |

At tick 58 the normal at (1096, 441) changed from (−0.600, −0.600, 0.528) to (0.004, 0.004, 1.000) at the same position. At tick 211 all 56 changes in the bench rectangle had stable normal XYZ. HDR color at (851, 449) dropped from (1.193, 1.198, 1.193) to (0.194, 0.199, 0.194), consistent with a unit emission difference. Tick 41 is a comparison frame and can itself contain errors.

The [compiled material path](../../../../src/materials/renderer_lighting.go) writes the normal before [accumulating lights](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_shade.glsl). Its final response channel also depends on the shaded color. A light mask or shadow change could affect that channel but cannot by itself change the normal. The [cluster grid](../../../../src/rendering/clustered_lights.go), when active, has 16 × 8 screen cells spanning 80 × 90 pixels each at this resolution. A post-process alone also cannot account for the opaque pass differences.

All five ordinary modules declare four material samplers at binding 1. Disabled Plaster samples indices 0, 1, 3 and 2 at the same UV before branching. The [descriptor writes](../../../../src/rendering/gpu_device_drawing_vulkan.go) track each sampler and view in the cache signature. The archive contains the original 64 × 64 square, blank square and default normal PNGs. Every texel in each source is respectively opaque white, transparent black or (128, 128, 255, 255). The [tangent frame](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_tangent_frame.glsl) cannot produce a 0.6 tilt from the neutral sample and a valid flat front-facing basis. The [upload](../../../../src/rendering/gpu_device_texture_vulkan.go) copies level zero and blits each subsequent level over its full extent. The [linear sampler](../../../../src/rendering/gpu_device_image_vulkan.go) enables anisotropy and linear mip filtering. These source checks do not verify the values actually returned on the GPU.

### Constant input samplers

The [constant input log](parity-constant.log) and [summary](parity-constant.json) reject a sampler-only fix. APK `a5b9971616c3c17dfdcb74e5c591fa6e09d5966a52d83a0cd8471ca717bfb654` kept the same archive, shaders, image views and material bindings. For the three uniform default images, it disabled anisotropy, clamped LOD to zero and switched U and V from repeat to clamp-to-edge. Linear filtering remained enabled. The nonuniform Limestone base was untouched.

The criterion was one digest per plane across all twelve samples. Position stayed constant. HDR, normal plus response and composite each yielded eleven distinct images. Of 3,747 changed composite observations, 3,715 also changed HDR and 1,779 also changed normal XYZ. These single runs with different baseline frames do not establish a change in the frequency of the defect. They show that the instability survives removal of anisotropy and higher mip selection on the constant images.

Repeat preparation and packaging with `--attachments --constant`, use the resulting APK and run `check.py --attachments` as before. Save the log under `.cache/gi-constant-replay`.

### In-frame material inputs

The [sample probe](../../../../tools/gi-production/verify/parity/gather.py) extracts the original fragment from the unchanged archive and requires five occurrences of its exact digest. It uses the Vulkan SDK tools `spirv-dis`, `spirv-as` and `spirv-val` with the Vulkan 1.0 target. All instruction bytes before the original return must match. Extra stores immediately before return expose values from the four original samples. The [scratch Vulkan loader](../../../../tools/gi-production/verify/parity/gather.go.txt) substitutes the probe only at shader module creation for that digest after the normal layout and payload checks. This trial restores the ordinary samplers.

| Attachment | RGB | Alpha |
|---|---|---|
| Opaque color | Ordinary lit HDR | Ordinary alpha |
| Opaque position | Normal map sample before remapping | Smallest base RGB component |
| Opaque normal | Emission map sample | Smallest ORM component |

For the white defaults, a minimum of one means all three normalized channels were white. The minimum cannot expose every change to a nonuniform texture. A separate marker confirms shader activation, counts neutral normal samples, and intersects *any* input change with HDR changes. Read HDR and the auxiliary images together. The altered auxiliary channels can affect subsequent passes. A stable diagnostic cannot prove the unmodified shader stable because the driver can generate different code.

Use fresh scratch directories. Append `--attachments --gather` to both preparation and packaging. Run `check.py --attachments` on the installed diagnostic APK and save to `.cache/gi-gather-replay/run.log`. Require the `gather` record in the summary.

```powershell
python -B "$d/check.py" --attachments --read --log docs/research/gi/p1/parity-attachments.log
python -B "$d/check.py" --attachments --read --log docs/research/gi/p1/parity-constant.log
python -B "$d/check.py" --attachments --read --log docs/research/gi/p1/parity-gather.log
python -B "$d/test_parity.py"
```

### Material input result

**All 2,729 changed HDR observations coincided with a changed material sample.** The [gather log](parity-gather.log) and [decoded sample pairs](parity-gather.json) came from APK `4f41948675ace5a4422d43f49371e5d4ef977f4cf7ceaf93b410c7041df2827d`. The loader substituted four shader modules with digest `b266868e3188a4cec79a0bbbce1c4b3194698efc63c37162dbfb0a61965de25b`. The run used the original archive. Each read found at least 921,388 neutral normal map samples among 921,600 pixels.

| Material input | Changed observations | Also changed composite RGB |
|---|---:|---:|
| Normal map RGB | 2,365 | 2,303 |
| Emission RGB | 364 | 364 |
| Base RGB minimum | 0 | 0 |
| ORM RGB minimum | 0 | 0 |

The two varying inputs differed at disjoint observations and their union matched the HDR changes exactly. The samples themselves can be wrong before normal reconstruction and direct lighting. For example the emission sample at (851, 449) went from black to white at tick 160. At (336, 432) the neutral normal sample went to black at tick 75. At (778, 452) the normal sample changed to (0.955, 0.955, 1) at tick 126. At (1126, 441) it was already (0.32745, 0.32745, 0.65196) in the initial frame and returned to neutral at tick 58.

These observations are consistent with contamination by values from neighboring material texture slots. The probe does not distinguish incorrect fetches from shader execution faults or identify the component responsible. A whole-draw descriptor replacement alone would be hard to reconcile with a few tile-sized changes on a much larger face. The altered diagnostic outputs preclude using these frames for presentation quality or performance claims.

### Inline default inputs

The [inline test](../../../../tools/gi-production/verify/parity/inline.py) removes just the emission, normal and ORM fetches from the same ordinary fragment shader. It checks the pinned archive, its directory and checksums, the three PNG payload hashes and the slot order, filter and texture keys across all five Gallery materials. The Vulkan loader checks the original module after normal asset validation. Only the matching module receives the [diagnostic override](../../../../tools/gi-production/verify/parity/inline.go.txt).

The three replacements are transparent black, (128/255, 128/255, 1, 1) and opaque white. The base texture operation remains in place, including the nonuniform Limestone input. Both shadow sample instructions and all three output stores retain their original bytes. The patched SPIR-V digest is `2d9a29e61cbc4a88825186064b03bfda0c61d14056d39e811af6eec63677e896`. This test restores all ordinary output channels.

Run both preparation and packaging with `--inline --attachments`. Capture with `check.py --attachments` under `.cache/gi-inline-replay`. Require twelve matching inline markers with a positive, unchanging module count and the exact source and probe digests. The `inline.stable` check requires one image for each attachment and one shared RGB digest across all twelve replay frames and the three ordinary captures. A pass demonstrates repeatability for this camera, material set and device. It cannot establish the cause of the original failures or justify overriding textures in arbitrary projects.

**Passed this replay.** The [inline log](parity-inline.log) and [decoded result](parity-inline.json) show zero changed pixels in twelve 720p captures, including all opaque channels. All fifteen composite hashes were `2089838d3bc735add77d81922adce8310c18e7fcac53df22de98b55718e509e4`. All four images matched the original replay at tick 126 byte for byte. APK `261ce533031aedba8725492753759b4c942e9e80525a276c4dad7352899b0683` kept the original archive and substituted four shader modules. Replay the saved evidence with `python -B tools/gi-production/verify/parity/check.py --attachments --read --log docs/research/gi/p1/parity-inline.log`.

### Matched deployment for the relaxed shader comparison

Use [publish.py](../../../../tools/gi-production/publish.py) with `--relaxed --inline` in a new copy. The [paired override](../../../../tools/gi-production/verify/parity/specialize.py) applies the same three constants to the ordinary and lookup variants. Its default relaxed archive digest is `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa`. For a new cook with regenerated IDs, pass its independently checked archive SHA-256 after `--inline`. Both original fragment and vertex payloads, declared layout digests, material slots, descriptor bindings and three PNG hashes must still match across five graphs. The archive and gameplay remain unchanged.

The ordinary fragment maps to the tested inline digest above. The lookup fragment changes from `b470f108eef78be29d87504ca3e5c816a330474d750c94374950d9795d35b47c` to `1d037dd2a0a42294e67289b359d274705b3b802667de2a6f6087fe10c252001a`. The [host check](../../../../tools/gi-production/verify/parity/verify_pair.py) validated both shaders, compared their disassembly and rejected substitutions in each of the three input slots and both fragment payloads. The original base, shadow and explicit GI sampling instructions remain unchanged. A desktop build with the paired overlay passed. Run the check from the repository root.

```powershell
python -B tools/gi-production/verify/parity/verify_pair.py .cache/gi-pub-relaxed/build/game.dat
```

Treat this as a controlled comparison between matching specialized shaders. It assumes fixed Gallery bindings throughout the session. It cannot support a game that changes these three textures at runtime. Keep the ordinary control and report any cost or quality difference separately.

### Active sampler replay

The [active probe](../../../../tools/gi-production/verify/parity/active.py) runs on a copy of the specialized relaxed game at `.cache/gi-stable`. It retains every original calculation of the specialized lookup shader and the original lit HDR output. Extra stores before return expose the float32 UV used for the atlas sample in position XY. Position ZW stores base R and G, and normal W stores base B. Normal RGB stores the sampled atlas RGB. The normal attachment has binary16 components, so this cannot exclude smaller changes. Base texture UVs are outside this probe.

The [runtime](../../../../tools/gi-production/verify/parity/active.go.txt) hashes the resident level-zero white, floor and illumination images in the same render callback. The [comparison](../../../../tools/gi-production/verify/parity/active_trial.go.txt) counts HDR differences by simultaneous changes to atlas UV, base RGB and atlas RGB relative to tick 41. The `neither` bin counts HDR changes without any observed input change. At one pixel per frame the log records both sets of fetches and their four resident atlas texels. The host recomputes bilinear RGB with clamp-to-edge at those coordinates. Expect small differences from hardware filtering and rounding. An invariant resident image and UV with varying fetched RGB implicates sampling or shader execution. Consistent inputs and varying HDR suggest later arithmetic or other unobserved inputs. The diagnostic itself can change scheduling and compilation.

```powershell
$d = 'tools/gi-production/verify/parity'
python -B "$d/prepare.py" prepare --active
python -B "$d/prepare.py" apk --active
# Install the resulting diagnostic as above and set $apk to its path.
python -B "$d/check.py" --active lookup --serial $serial --apk $apk --log .cache/gi-active-replay/lookup.log
python -B "$d/check.py" --active shared --serial $serial --apk $apk --log .cache/gi-active-replay/shared.log
```

The diagnostic archive is the same relaxed cook. APK `72dadd78545f1dfc3688c5e438781363e5010285bc2a0c250d5bc197dea416c2` embeds active probe `e8f5d69470d4c6393c51f204b5c3ac66e27301429516329f49862e6696fc66ef`. Desktop compilation, SPIR-V validation and a package check passed. The auxiliary outputs can disturb post-processing. Treat these as attachment diagnostics only.

### Active input results

**Every one of the 516 HDR changes coincided with a base texture change.** Both active sessions used four instrumented modules. All resident image hashes agreed across both sessions. No sampled atlas RGB change or atlas UV change was detected. The table compares each sampled frame to its own session's tick 41.

| Mode | Distinct composite images | HDR changes | Base RGB changes | Atlas RGB changes | Largest display channel delta |
|---|---:|---:|---:|---:|---:|
| [Lookup log](parity-active-lookup.log) and [decoded samples](parity-active-lookup.json) | 6 | 388 | 388 | 0 | 190 |
| [Shared log](parity-active-shared.log) and [decoded samples](parity-active-shared.json) | 3 | 128 | 128 | 0 | 179 |

At (139, 288) both sessions recorded white turning to black with unchanged atlas UV (0.2114164, 0.0860599) and unchanged filtered incident RGB (0.180664, 0.172852, 0.159668). Across the eight changing frame pairs, the largest checked channel difference between the fetched atlas and independently filtered resident texels was 0.000161 or less. This check covers the reported point from each pair. The raw white image digest matched 16,384 bytes of value 255. Center rays over every changed bounding rectangle hit West or WestPier, both Plaster with a constant white base map. There is no observation here of a changed texture on the Limestone floor. Its general stability remains unproven.

This evidence directs the next test toward the remaining white base lookup. It leaves open an incorrect mip, sampling, driver or shader execution fault. The ordinary lookup captures at 60, 90 and 120 were identical even though six of the additional twelve frames differed from the baseline. Three matching diagnostic ticks alone cannot establish repeatability.

### White base comparison

The [standalone builder](../../../../tools/gi-production/verify/parity/white.py) clones the paired specialized project, selects four graphs with a verified constant white base, and retains the actual texture fetch for Limestone. All material names and slot keys are verified from the same archive. The generated loader distinguishes identical fragment modules by the material shader name. The draw path rejects unexpected texture keys. This is a fixed-input probe. Changing assets or switching instance texture keys requires another validation path.

The [host test](../../../../tools/gi-production/verify/parity/verify_white.py) exercises the generated loader for all five material names under both ordinary and lookup shaders, checks rejection of changed slots and compares SPIR-V instructions. The ordinary white shader digest is `851051c2d35b3cb83388d88f24ef1f79c2fbdb7704566732b7a2517aba36b928`, and the lookup digest is `3a78f5de536e15a559ff7df1d5f5b61ea0b4935b4d95b8e99f79cb5ab47ebb25`. Both replace one base sample with the existing white constant. All remaining calculations, including the GI fetch in lookup, are unchanged.

```powershell
python -B "$d/check.py" --active lookup --read --log docs/research/gi/p1/parity-active-lookup.log
python -B "$d/check.py" --active shared --read --log docs/research/gi/p1/parity-active-shared.log
python -B "$d/white.py" .cache/gi-stable .cache/gi-white
python -B "$d/verify_white.py" .cache/gi-white
python -B tools/gi-production/android/build.py session --published --verify-pixels --reuse-archive --project .cache/gi-white --output-dir .cache/gi-white/apks
```

The desktop executable and diagnostic APK `8fbda5c5f3ed5d08726f51b80addda45ed4b38ced79b1b5f63d5bdb880932161` both embed the tested shader pairs for white and textured materials. The APK's archive matched the desktop cook byte for byte.
