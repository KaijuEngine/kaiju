# Surface Duo 2 renderer checks

Milestone 6 on 2026-12-26 UTC. See the [baseline controls](DUO_BASELINE.md)
and [handoff](CURRENT.md). Local evidence paths below are relative to
`.cache/scgi`. All acceptance runs use the original Shared Bistro Stage,
red tour, moving door and light changes, 702-model selection, native
1920×1080 raster and output, unchanged textures, shadows and materials.
Each process warms up for 48 frames and records 456 intervals. Compare
captures separately from timing runs. Low uses the M6mc tinybvh GPU path
when enabled. The off arm has no GI updates.

## Sharing identical graphics pipelines

Mobile intervention 3 retained the full receiver and added an Android
fragment variant for a four-word dummy surface descriptor. The range is
known at descriptor update, so the variant can fold the storage array
length and eliminate unreachable receiver work. This preserved the first
30 off readbacks but hit the guard at 501,096 and 492,792 kB available
in `renderer1`. That build has no complete timing or motion result.

Intervention 4, first after owner approval at 06:26 UTC, shares the
full and short Vulkan pipelines on Android. The key checks the exact
two stage hashes, pass identity and handle, descriptor layout, vertex
input and compiled pipeline state excluding its label. The cache is
device-local. Each shader still owns its own descriptor sets, instance
parameters and drawing state. Retain the shared pipeline layout through
the last release. Preserve the full pipeline for other ranges and as
fallback. No change to the game archive or desktop selection policy.

The instrumented `renderer2` player logged two pair creations and 137
cache hits per launch. These match 126 opaque and 13 masked instances.
The transparent material is separate. Its 456 GI-off raw camera hashes
match M6m. It sustained 7.347 and 7.367 FPS, with 1,983,916 kB minimum
sampled available RAM across three runs. An independent review found a
potential early layout destruction if the first owner retired. Use
`renderer2b` with the corrected layout lifetime and no pipeline logging.
Do not ship the instrumented build. The test measures system-wide
available RAM at intervals, so the change cannot be assigned precisely
to Vulkan allocations and the true peak can fall between samples.

Both revisions passed a 144-frame off/on/off desktop switch check on the
RTX 4080 SUPER using a forced test path. This tests variant selection and
pixel agreement. It does not measure Android throughput or device hot
reload. See `independent-renderer2/audit.md`.

### GI disabled

| Run | FPS | Frame mean ms | Median / p95 ms | Mean opaque GPU ms | Mean main GPU ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| M6mc | 6.536 | 153.000 | 125.464 / 293.289 | 101.023 | 126.598 |
| M6mc warm | 6.521 | 153.360 | 125.480 / 295.944 | 101.395 | 127.002 |
| renderer2b | 7.271 | 137.527 | 112.575 / 269.958 | 86.418 | 112.000 |
| renderer2b warm | 7.242 | 138.075 | 112.773 / 274.069 | 86.655 | 112.276 |

Mean interval fell 10.1% and 10.0%, with improvements at 451 and 446
matched poses. Opaque shading accounts for 14.6–14.7 ms of the gain.
The measurement compares both changes together against M6mc. Runs
were sequential. Neither the isolated contribution from sharing nor
the difference between instrumented and corrected timings is established.
All 912 timed frames missed 30 Hz. The mean combine pass was 17.04 ms,
shadow draws 7.80–7.84 ms and transparent pass 0.52 ms. Prior controls
point to the light loop and shadow visibility as the next opaque costs.
Synchronous streaming still merits investigation for the long tail.

The corrected capture matched all 456 indexed raw RGBA hashes against
decoded M6m frames, including 452 changes between adjacent frames.
The first and warm reports match M6mc route, shadow work and pass order.
The 23 corrected GI-off RAM samples bottomed at 1,854,824 kB. The same
guard polls every twelve controller iterations and stops the package
on a missing reading or two consecutive samples below 800,000 kB.
Independent checks are in `independent-renderer2/{pixels,timing}.txt`.

### Low regression

The active Low readbacks matched M6m byte for byte at all 456 poses.
The timing pairs show no consistent change in completed-frame throughput.
The p95 increased by 10.9 and 11.1 ms. Independent checks confirmed
7 rebuilds, 14 refits, 4 shifts and matching M6mc workloads. M6m
capture metadata predates the corrected patch site group counter.
There were no dropped samples. Every interval missed both targets.

| Run | FPS | Median / p95 ms | Mean main GPU ms |
| --- | ---: | ---: | ---: |
| M6mc | 0.88971 | 1061.813 / 1682.212 | 1059.744 |
| M6mc warm | 0.88712 | 1062.582 / 1694.543 | 1060.569 |
| renderer2b | 0.88849 | 1055.474 / 1693.079 | 1055.733 |
| renderer2b warm | 0.89232 | 1054.740 / 1705.684 | 1054.930 |

Minimum sampled available RAM was 1,611,496 kB across 136 active
readings. Both batches restored the interactive config and left the
keyguard showing. Retain renderer2b as the runnable control. Disk
validation passed before and after on QualityShared with 1,174 entities,
24 components and 140/140 editable materials. No authored asset,
component or Stage changed. Prior independent Studio, inspector,
live validation and Play evidence is in `ReviewQuality/status.md`.

### Reproduction

Use the original M6mc mobile build overlay `duo6mc-src/memory.json`
and the [Android build procedure](../../../tools/scgi-bistro/AUTHORING.md)
with the original unmodified archive. Source snapshot `renderer2b/source.zip`
SHA-256 `b75c1ea1e066a57d2cc039b0c7d08fe7803c403842ef16eba06b29b98ae369df`.
The corrected `renderer2b/original-tour.apk` SHA-256 is
`e2b99ff21985d61eff0c52835ff8ee7b41b9eaa51ac6873a27773a09fded0e4f`.
Use local `renderer2b/off.ps1` and `on.ps1` with fresh output names,
verified installed research package identity and the same guard. Each
requires a matching indexed capture before timings. Restore interactive
configuration after each batch. Preserve the controls and approved build.

From the repository root, check each local report with
`python -B .cache/scgi/renderer-verify.py renderer2b` and compare the
capture directories using `tools/scgi-quality/mobile_reuse.py recover`
and `tools/scgi-quality/regression.py` against the corresponding
`duo-low6m` mode. Identical local PNGs are hardlinks after digest
verification. From `src`, `go test -count=1 ./rendering ./rendering/spirv`
passed for the corrected source.

## Retaining recent streamed images

Mobile intervention 5, second after the 06:26 consultation. Test whether
immediate release of hidden textures causes repeated synchronous reads,
decodes and Vulkan uploads. The control is renderer2b. In the Android
test overlay add `--reserve` to `budget.py --share --settle --residency`
after the two positional arguments. No project edit. The game enables
a 256 MiB reserve of hidden streamed images. The engine default is zero.
At the visibility fence, keep visible and pinned images unconditionally.
Use the Vulkan allocation requirement for each hidden image, retain
recently visible images within the byte limit, and release the rest.
No change to mip levels, texture filtering or material content. Device
teardown releases all images. This budget excludes visible images,
staging, other driver overhead and GI memory.

### Desktop diagnostic

On the original 1920×1080 Shared route with mobile streaming enabled,
the trace in `raster-census` recorded 166 uploads during the measured
456 intervals. Only four were first uses. The reserved replay in
`raster-check` recorded 20 uploads including the four first uses. Frames
with uploads fell from 51 to eight. Peak additional hidden storage was
262,923,264 bytes (47 images), peak total live images rose from 135
to 157. All images were released at teardown. See `generate.py` and
`trace.txt` in each folder, `raster-check/check.py`, and independent
`independent-renderer3/trace.txt`. These traces are instrumented and run
on the RTX 4080 SUPER. They do not establish a phone speedup.

The renderer3 APK SHA-256 is
`00af9cfef601f9d0f31dce43f6d7c5cea1537f8b661a65d05eb6dd39c5434ca0`.
Only its native library and signatures differ from renderer2b.
The build snapshot `renderer3/source.zip` digest is
`ca40d5ad10f0e28f23a06daa6c8c3065b892cf9269fbea926b214ed89e298a24`.
An additional CLI check rejects incomplete reserve flags. The valid
configuration regenerates identical overlay code. Both rendering
and SPIR-V test packages passed before the phone trial.

### Duo 2 GI disabled

| Run | FPS | Frame mean ms | Median / p95 ms | Mean opaque GPU ms | Mean main GPU ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| renderer3 | 8.204 | 121.890 | 111.577 / 187.921 | 86.128 | 111.563 |
| renderer3 warm | 8.213 | 121.762 | 111.091 / 188.549 | 86.230 | 111.685 |

The reserve reduced mean frame time by 11.37% and 11.82% against
renderer2b, with a 30.39% and 31.20% reduction at p95. Compared with
the original M6mc, mean frame time fell by 20.33% and 20.60%.
The camera shading and combine times barely moved. All 912 intervals
missed 30 Hz. All 456 motion hashes matched both M6m and renderer2b.
Minimum available memory across 23 guard samples was 1,807,904 kB.

Independent checks in `independent-renderer3/audit.md` found that all
48 matching frames where uploads fell in the desktop trace were faster
on the Duo 2 in both repeats. They accounted for 97.93% and 98.75% of
total interval savings. The desktop and phone runs match in poses, frame
IDs and pass sequence. The phone has no direct per-frame upload
counters. The alignment supports the streaming explanation without
proving the same number of evictions on both drivers. The reserve does
not handle allocation failures under unusually high memory pressure.
Keep it opt-in and monitor physical memory on each target.

### Duo 2 Low enabled

| Run | FPS | Frame mean ms | Median / p95 ms | Mean main GPU ms |
| --- | ---: | ---: | ---: | ---: |
| renderer3 | 0.90597 | 1103.787 | 1053.672 / 1695.385 | 1054.292 |
| renderer3 warm | 0.90527 | 1104.639 | 1054.458 / 1696.558 | 1054.784 |

All 456 active camera frames matched M6m. The mean interval fell
21.724 and 16.035 ms against renderer2b. The p95 changed by +2.306
and −9.126 ms, with no consistent tail improvement. Median patch GPU
time alone remained about 844.5 ms. The guard recorded 134 active
samples with minimum 1,582,084 kB. The research app returned to its
interactive configuration with keyguard intact. Validation passed
before and after at 140/140 editable graphs. No content changes.
Keep this APK as the verified renderer control for the next trial.
Independent review confirmed all 912 active and inactive images, no
drops, skips or fallbacks, and different on/off results at every pose.
The changes to the renderer and the optional test reserve do not
establish either mobile frame-rate goal.

## First directional light experiment

Mobile intervention 6, third since the 06:26 consultation. Aim to
reduce the 86 ms mean opaque GPU cost. Give the compiler a constant
light index and type for an active directional light at slot zero.
Accumulate that bit first and iterate remaining bits in their original
order. Preserve all shadow sampling, BRDF, masking and GI code. An
isolated overlay avoids changing authored assets or other targets.
The test is separate from the production renderer.

Reproduce Studio bytecode using [the baseline emitter](../../../tools/scgi-quality/BASELINE.md)
and a fresh renderer3 mobile overlay with the same capture instrumentation.
Run `python -B tools/scgi-quality/directional.py $overlay $emit`
instead of installing the diagnostic controls. Package as before.
The overlay substitutes the compiled module only for an exact known
original fragment digest on a three-attachment Studio program.
Independent preflight verified the unmodified archive, 126 opaque and
13 masked source matches, original keys and compiled variants inside
the app, and four Vulkan 1.0 SPIR-V validations. The variants grew
from 95,188 to 110,172 and 84,188 to 99,284 bytes. Compiler rounding
and higher register pressure remain risks. See
`independent-renderer4/audit.md` and `renderer4/modules.log`.
The test APK digest is
`5e100e74aa10b3b8e58bfc91072f6c356f3a0829750ff5572987f9b8137eaf80`.
Run `renderer4/off.ps1` against the installed renderer3 APK. Require
all 456 hashes before the timing pair and restore renderer3 by digest.

### Trial outcome and mandatory consultation at 08:02 UTC

| Run | FPS | Frame mean ms | Median / p95 ms | Mean opaque GPU ms | Mean main GPU ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| renderer4 | 8.807 | 113.552 | 104.819 / 168.918 | 78.470 | 103.945 |
| renderer4 warm | 8.809 | 113.518 | 104.672 / 168.840 | 78.477 | 103.989 |

All 456 GI-off poses and decoded camera frames matched, with 126
opaque and 13 masked substitutions in each process. The independent
capture review agreed. The paired controller comparison recorded
453 and 451 faster intervals than renderer3. This timing comparison
has not had a separate independent review. Minimum sampled available
RAM was 1,748,880 kB over 21 samples. The controller verified the
renderer3 APK and interactive configuration after reinstall, with
the keyguard showing. See `renderer4/off.log`, `verify.log`,
`off-capture.txt` and `independent-renderer4/audit.md`.

**Stop here.** All 912 intervals still exceeded 33.33 ms. Three
interventions since approval, six mobile overall. No renderer4 GI-on
or other preset verification, production integration or additional
trials. Mean opaque alone is over twice the 30 Hz budget. Combine
still costs 17.0 ms and shadow draws about 7.75 ms. Recommend owner
approval to verify the directional path under Low and investigate
equivalent cascade visibility work before GI tuning. An alternative
is to isolate full-resolution composition bandwidth first. Neither
alone can close the gap. Preserve the original scene and targets.

## Resumed verification after owner approval at 14:34 UTC

Independent analysis confirmed the renderer4 GI-off measurements
in `independent-renderer4/audit.md`. Both runs improved across all
19 phases. Minimum opaque time was still about 59.3 ms. Seven
intervals in each run exceeded 200 ms. Their indices were among
the eight remaining desktop image upload frames.

The optional `PrimaryDirectional` setting in `materialbuild.Options`
and `materials.RendererGLSL` emits the tested path for nonblended PBR
fragments. The default, blended and coverage variants do not opt in.
Re-run the baseline emitter and `directional.py` on a fresh reserve
overlay. The four SPIR-V modules and the test substitution code
matched the original experiment byte for byte. See
`renderer4/integration.log`. No graph or editor setting was changed.

The materials, rendering and SPIR-V packages passed. The materialbuild
suite exposed a pre-existing `TestUniformMapCook` failure, reproduced
using the original material compiler and shader at `30448d2fd`.
The SPIR-V position-output proof rejects opcode 179 on the stock
opaque surface and 252 on the masked surface. It therefore cannot
prove the draw list needs no editor selection outlines. See
`renderer4/preexisting.log`, `renderer4/stock-proof.log` and
`renderer4-src/proof`. Check the cost separately from cascade work.

### Renderer4 Low on the Duo 2

All 456 active raw camera readbacks and decoded RGBA frames matched
M6m. Both runs used all 126 opaque and 13 masked variants. No change
to the game archive. Project validation passed before and after with
140/140 editable materials. All 130 active guard readings were above
the threshold, with a minimum of 1,566,744 kB. The controller checked
the renderer3 rollback and interactive configuration by digest.

| Run | FPS | Frame mean ms | Median / p95 ms | Median patches ms | Main GPU mean ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| renderer4 | 0.90910 | 1099.995 | 1055.357 / 1601.030 | 849.830 | 1054.518 |
| renderer4 warm | 0.91042 | 1098.389 | 1054.223 / 1599.842 | 849.214 | 1053.859 |

Mean intervals fell by less than 0.6% vs renderer3, within the range
of run variation. Although p95 fell by about 95 ms, the median and
main GPU time barely changed. No claim of a sustained Low speedup.
See `renderer4/on.ps1`, `on.log`, `on-capture.txt` and `verify-on.log`.

## Reusing cascade sampling sites

Mobile intervention 7, first after 14:34 approval. Pass `--cascades`
to `directional.py` with a fresh overlay and the same integration
settings as renderer4. The test replaces only directShadowCalculation
in the compiled shader source. Carry the prior result and weight into
the next split for blending. Each projection keeps its own constant
sampler index and original depth filter. The number of static gather
instructions fell from ten to six in each binary. This does not reduce
the required number of filtered samples for any given input.

Independent scalar checks matched the sample sequence and output in
687,456 cases including exact split points and adjacent float depths.
See `independent-renderer5/audit.md`. Test APK SHA-256
`900f0fff2cea6d6e8bd4128796a29f62c5189243d619ac0b1d0920984fcec16b`.
Snapshot `renderer5/source.zip` SHA-256
`79feac03d6a9a75a56a66b29d00c05c4cfa347fb469513adb337caeb3e73d945`.
Use renderer5/off.ps1 and on.ps1 with the original memory guard
and verified renderer3 rollback. Compare to renderer4 at each pose.

Independent analysis of renderer4 Low in `independent-renderer4/on-timing.txt`
attributes most of its p95 difference to CPU preparation on 25 changed
poses. The first and warm mean savings on those poses were 89.6 and
93.7 ms, of which preparation fell by 82.5 and 90.1 ms. The 431 other
poses changed by +1.2 and −1.2 ms. Runs were sequential at different
temperatures. Keep the GI-off claim separate from active Low.

### Renderer5 GI disabled

| Run | FPS | Frame mean ms | Median / p95 ms | Opaque mean ms |
| --- | ---: | ---: | ---: | ---: |
| renderer5 | 8.355 | 119.689 | 109.530 / 179.983 | 83.698 |
| renderer5 warm | 8.365 | 119.543 | 109.840 / 180.033 | 83.733 |

Reject the smaller program. It matched all 456 images but increased
opaque cost by 5.228 and 5.256 ms on average. Only 1 and 0 matched
opaque times improved. All phase means were worse. No sustained
guard pressure, 21 readings with a minimum of 1,806,272 kB.
Independent review confirmed the image and timing results. Keep
renderer4 cascade logic for the next comparison.

### Renderer5 Low enabled

| Run | FPS | Frame mean ms | Median / p95 ms | Median patches ms |
| --- | ---: | ---: | ---: | ---: |
| renderer5 | 0.90827 | 1100.990 | 1051.759 / 1683.985 | 848.309 |
| renderer5 warm | 0.90762 | 1101.786 | 1052.371 / 1676.962 | 849.847 |

All 456 active poses and raw frames matched. Minimum sampled available
memory was 1,615,168 kB over 130 active readings. No clear active
throughput benefit. The controller restored renderer3 and interactive
settings by hash. Keep the experiment separate from production.

## Skipping outline work for proven unselected surfaces

Mobile intervention 8, second after 14:34 approval. The compose
pass already omits the editor selection neighborhood reads when
position flags prove that the whole pass is unselected. The shader
proof did not recognize signed less-than-or-equal comparisons. It
also required every invocation to write a value, even on the
alpha-cutout discard path. Retain the strict API and use a separate
surviving-fragment proof for color flags. A kill cannot replace the
required store and normal return. Unknown outputs, writes via aliases,
multiple writes and selected flag bits cannot qualify as unselected.

Use the original cascades with `directional.py --log-selection` and
the renderer4 setup. The log records construction of a selection-free
composite cache entry. It is not a per-frame count. Use
`renderer6-src/trace/memory.json`. Both fragment modules equal
renderer4 byte for byte. The substitution precedes flag analysis.
Independent control-flow checks found one literal unselected flag
on every normal exit for both modules. See
`independent-renderer6/audit.md`. The previously failing
`TestUniformMapCook` and all four test packages now pass. Results
are in `renderer6/integration-tests.log`. Test APK SHA-256
`1648d1734900a0ba41d0af2af248d2266f25eae3385d6e22733a1688357f619f`.
Snapshot `renderer6/source.zip` SHA-256
`9a0e2d0773e3c203ac457bb5847fc4efa36374397e38cad45fcb6d515337974e`.

### Desktop shared-code regression

The 16 red replays at 2560×1440 on the RTX 4080 SUPER kept both
full M6m archives. The new occupancy proof is shared. The directional
cook option stays off for the desktop archive. All 152 indexed preset
endpoints matched M6m and all 1,824 decoded Ultra and GI-off motion
frames matched M6k. The desktop player used hardware queries when
enabled. The timing runs did no image readback.

| Scene | Mode | FPS | Median / p95 ms | Intervals over 8.33 ms |
| --- | --- | ---: | ---: | ---: |
| Interior | off | 240.01 | 3.657 / 7.436 | 6 |
| Interior | Ultra | 190.07 | 4.030 / 11.419 | 43 |
| Exterior | off | 265.24 | 3.409 / 6.167 | 0 |
| Exterior | Ultra | 127.95 | 5.833 / 15.433 | 66 |

Single regression runs meet average Ultra throughput but leave the
pacing problem open. They are not a repeatable desktop speed claim.
See `renderer6/desktop/{generate.py,run.ps1,check.py}`, the indexed
digest lists and each `checked.txt`. Matching PNGs are hardlinks
to verified references. The two `Quality*/build/renderer6.exe`
players use separate report overlays. Validation passed before
and after, 72/72 Interior and 134/134 Exterior materials editable.

Independent verification found that all four whole-frame p95 values
increased vs M6k even though GPU means decreased. Interior off fell
from 262.53 to 240.01 FPS. The live shader ID adds 16 accounted
CPU bytes on Medium through Ultra. See `independent-renderer6`.
To separate run variation and renderer effects, use the A/B/B/A
controller and report checker in `renderer6/desktop/paired.ps1` and
`paired.py`. A uses the existing renderer with the original SPIR-V
proof and selection call. B uses the revised checker. Both use the
same game archives and report overlay.

| Scene | Mode | A FPS | B FPS | A mean combine ms | B mean combine ms |
| --- | --- | ---: | ---: | ---: | ---: |
| Interior | off | 274.32 / 277.32 | 282.51 / 260.85 | 0.268 / 0.251 | 0.121 / 0.127 |
| Interior | Ultra | 192.84 / 195.12 | 184.54 / 192.79 | 0.239 / 0.239 | 0.120 / 0.120 |
| Exterior | off | 279.59 / 256.29 | 284.81 / 242.98 | 0.241 / 0.240 | 0.127 / 0.127 |
| Exterior | Ultra | 124.20 / 125.97 | 125.99 / 128.71 | 0.249 / 0.245 | 0.128 / 0.130 |

The isolated GPU scope improved on every repeat. Whole-frame results
vary and do not establish a repeatable desktop frame-time improvement.
The exterior Ultra candidate missed 120 Hz on 61 and 64 frames, with
p95 of 16.127 and 14.691 ms. The interior missed 47 and 45, with
p95 of 11.261 and 11.032 ms.

Paired full lower-preset motion also matched. All 2,736 frame digests
(456 × three presets × both scenes) were equal at identical indices,
with 456 distinct frames per replay. See `paired-results.txt` for 28
reports. Disk postflight passed both projects and M6m archive hashes.

### Renderer6 GI disabled on the Duo 2

| Run | FPS | Mean ms | Median / p95 ms | GPU ms | Combine ms | Opaque ms | Shadows ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| renderer6 | 9.819 | 101.848 | 93.231 / 155.905 | 91.559 | 4.585 | 78.424 | 7.813 |
| renderer6w | 9.833 | 101.697 | 92.395 / 156.454 | 91.771 | 4.610 | 78.554 | 7.858 |

The two matched renderer4 means were 113.552 and 113.518 ms,
including 16.999 and 17.013 ms for composition. GPU time improved on
every index in both runs and frame intervals on 454 and 456 of 456.
Every frame still missed 30 Hz. Independent review reproduced the
timings and confirmed all 456 native decoded frames matched renderer4
and M6m. Each process logged 126 opaque and 13 masked substitutions
plus creation of one no-outline combine variant. These are cache
construction events, not branch counts per frame. The guard sampled
at least 1,841,368 kB available across 20 polls. Controller restored
renderer3 and the interactive configuration with keyguard intact.
See `renderer6/off.ps1`, `renderer6/off-red-*` and
`independent-renderer6/audit.md` under the ignored research directory.
Active Low regression pending USB charge recovery.

### Mobile intervention 9 stopped at desktop preflight

2026-12-26 16:01–16:05:47 UTC. Third intervention since approval,
ninth mobile overall. The hypothesis was that the ordinary route
often lights graph materials only from slot zero. Specializing the
16-byte dummy pipeline for this case could eliminate the residual
light loop, without adding a pipeline per key. The isolated overlay
in `tools/scgi-quality/directional.py --log-selection --single`
requires a nonspatial mask of 1 and a directional slot zero. All
other cases retain the full dynamic-length pipeline. No project,
game archive or authored lighting edits. This experiment failed
coverage and must not be enabled.

Preflight on Windows exercised Android pipeline selection with
static splitting disabled. See `renderer7/gen.py`, the A and B
overlays, `desktop/off-{A,B}` and `desktop/off-B.{log,err}`.
The two 456-frame ledgers matched (SHA-256
`847d0f9d21d1e7c78045b2d89d787e837fa1ff8db39bdfc34c1193e16774ddd8`).
The only short-eligible draw marker was **full**. No single-light
draw was executed. Therefore parity cannot qualify the specialization.
The in-flight diagnostic finished at 16:05:47. Its log
`renderer7/desktop/off-diag.log` reveals multiple luminous lights,
including masks 15 and 29. The startup zero mask is not representative.
The lamp's intensity returning to zero still leaves the sun, Dining
light, Pavement light and Threshold spotlight. Slot order can vary.
The independent reviewer verified fallback-only coverage and the
Stage lights separately after the static review in
`independent-renderer7/audit.md`. No phone speed claim or trial.
The unused candidate APK SHA-256 is
`14623d2108a101446f6308c9c9e167abbd28e4cec30883b0d48b42d03961ecf5`.
Do not treat that APK as a control.

**Stop and consult.** Keep renderer6 for the GI-off improvement,
renderer4 as the verified paired reference and renderer3 installed
with interactive restored. Renderer6 Low motion, timing and repeat on
Duo are pending. The last two Low batches consumed five battery points
each. USB power was present but the counter stayed around 1,440,000
at 35% through 16:05 UTC despite cooling to 28 C with keyguard showing.
The unchanged floor is 35% before each launch. See
`renderer6/usb-charge.log`. No charging or security settings changed.
Shared disk postflight `renderer6-after.json` passed 140/140 editable,
1,174 entities and 24 components. No authoring changes.

If approved, first verify charge recovery and finish renderer6 Low
under guard, then evaluate a bounded four-light implementation driven
by actual active types and slots, preserving effective mask, order,
samples and fallback. Check branch coverage before a phone trial.
An alternative is to profile early depth rejection and overdraw before
changing opaque submission. No work until owner direction.

## Resumed 16:14 UTC with desktop checks while the Duo stays connected

Nine mobile and eleven desktop interventions carried forward. Power
history showed a transition from charging to discharging about twelve
hours before the check. At 16:14 the screen was off, battery 27 C,
USB powered at a reported 900 mA maximum, charge counter 1,436,000
and battery 35%. The installed renderer3 digest and keyguard matched.
The owner directed desktop checks while leaving the Duo connected.
No reboot, USB reset, simulated battery values or changes to the guard.
No new device trial. Shared validation `renderer6-low-preflight.json`
passed 140/140. Evidence below is relative to `.cache/scgi`.

### Renderer6 Shared Low regression on RTX 4080 SUPER

Use `renderer6/low-shared/{run.ps1,check.py,result.txt}` with fresh
output paths. The previous proof and revised proof were tested with
the mobile graphics path enabled. Player `mobile7A.exe` is renderer6,
the A control from the earlier single-light test. The unchanged Shared
project ran the red route at 1920×1080 with 48 warmup and 456 measured
poses. All 456 readback hashes matched, with 316 distinct. All 456
differed from GI-off. Independent review in `independent-renderer6`
matched every pose, settings and lighting against the Duo renderer4
capture. Desktop and phone pixels differ. Both recorded 20,750,116
sites, 7 rebuilds and 14 refits, software BVH and no hardware queries.
The stock desktop path recorded 163,589,052 uploaded bytes and rigid
reuse on 25 samples. The phone recorded 3,202,652,420 bytes with no
rigid reuse and 648,712 paired workgroups. Device qualification is open.

### Four-light specialization, intervention 10

First after approval, 16:18 UTC. Hypothesis: safely remove the general
directional shadow code from the remaining local light loop. The
earlier desktop uniform log contains 517 nonempty masks. 27 occurred
327 times, 23 occurred 105 times, 29 occurred 61 times and 15 occurred
24 times. All had a directional light at slot zero. During the lamp
episode five slots are luminous. The existing material mask selects
only the first four. All five authored lights can cast shadows.

Generate a fresh mobile overlay as for renderer6, with
`tools/scgi-quality/directional.py OUT EMITTED --log-selection --four`.
Only the two digest-matched dummy GI pipelines change. Require a
legacy mask with bit zero directional and three point or spot lights.
Use the original sun call then the remaining set bits in increasing
order. Preserve shadow code, stage lights and game archive. Use the
full shader on all other paths. This includes live GI. No extra
graphics pipeline per key. No deployment or production default change.

Set `TEST_SHADER_DIR` to absolute OUT and run from `src`
`go test -overlay=OUT/four-test.json -count=1 -v -run '^TestLightVariant' ./rendering`.
All 1,048,576 masks tested plus invalid slot types, cluster modes and
malformed masks. Full and four-light modules prove W=2. An initial test
misread the proof result as an integer and tried to apply the source
proof after length specialization. The proof returns raw float bits
and intentionally rejects OpCopyObject and OpNop. Checked each changed
word separately instead. Only one OpArrayLength per shader becomes
a copy of a uint literal 4 and a no-op. Both final modules pass Vulkan
1.0 validation. Clean regeneration matched all shader and Go output.
See `renderer8/replica.log` and `independent-renderer8/audit.md`.

Desktop preflight scripts in `renderer8` include `gen.py`, `desktop.ps1`,
`timing.ps1`, `check.py` and `active.ps1`. Both new and fallback binds
observed. Exactly 517 eligible updates and one empty, with those mask
counts. Logging does not count draws. All 456 GI-off digests match
renderer6 on the Shared route (216 distinct) and all 456 Low digests
match both earlier builds. The candidate had no four-light marker in
the active replay. Separate non-readback A/B/B/A timings follow.

| Build | FPS | Median / p95 ms | GPU mean ms | Opaque mean ms |
| --- | ---: | ---: | ---: | ---: |
| renderer6 A1 | 298.33 | 2.636 / 4.258 | 0.661 | 0.3055 |
| renderer8 B1 | 312.97 | 2.445 / 3.971 | 0.664 | 0.3099 |
| renderer8 B2 | 314.96 | 2.408 / 3.908 | 0.659 | 0.3068 |
| renderer6 A2 | 279.40 | 2.664 / 6.113 | 0.712 | 0.3325 |

The first GPU comparison lost and the second won. Independent review
attributed 0.274 ms of 0.280 ms pooled interval difference to CPU
recording and between-frame time. No reliable GPU speedup shown.
These are Shared desktop checks only. Never substitute this workload
for full 1440p Bistro or infer Duo 2 performance from these numbers.

### Bounded Low regression and retention

The active mobile storage branch also ran on the RTX in a separate
desktop overlay. In `renderer8/bounded.py`, enable the existing
`boundedPatchStorage` constant for all three builds. Keep the game
settings, camera, profile, archive and the surface code identical.
The renderer4-equivalent control uses the earlier output proof. A
uses renderer6 and B uses the four-light test. See `bounded.ps1`,
`check_bounded.py`, `bounded-results.txt` and `bounded/on-*` for the
three Low captures. All three matched the stock desktop kernel on
all 456 samples. These players used the paired compute dispatch with
no hardware tracing. They agreed with the phone on all group counts
(648,712 total), sites (20,750,116), history copies (149,899),
rebuilds (7), refits (14) and absence of rigid reuse. The Duo report
has 288 more BVH bytes at each sample and 288 more uploaded bytes at
25 samples. That explains the difference between 3,202,645,220 and
3,202,652,420 overall. Cross-device hashes differ on all samples.
The independent review confirmed these counts and the three ledgers.

The local renderer8 APK SHA-256 is
`1b4304e80eda100ec49aa40472d56b61fb8d2ad0e0c18da948c4c0940931db0a`.
Its game.dat is still
`e361e81b1531d56388a574ff32efb08353d4c4c9dfb9b85072a5cc17bee10685`.
Only the native library changed outside META-INF. See the ignored
`renderer8/source.zip` (SHA-256
`28f16182c4435d2584ce93bd2e347c047ebd2583492f1a3314619b1f2ff0fa9b`)
and `renderer8/go-tests.log` for the four passing package suites.
The new APK was never installed. Disk validation before this replay
at `renderer6-low-preflight.json` passed 140/140 editable.


### Timed bounded Low desktop controls

Use `renderer8/bounded-timing.ps1` and `check-bounded-timing.py`.
See `timing-bounded-results.txt` and `large-uploads.py`. Six timed
passes with no readback used the same poses, update counts, per-frame
shadow work and paired kernel workload. Match shadow counters across
timing reports. Capture reports omit the timer-dependent shadow counts.

| Desktop build | FPS pair | Median ms pair | p95 ms pair |
| --- | ---: | ---: | ---: |
| control | 16.76 / 17.02 | 11.22 / 10.90 | 827.47 / 823.14 |
| renderer6 | 17.03 / 16.68 | 10.97 / 12.05 | 824.90 / 830.67 |
| renderer8 | 16.84 / 16.68 | 11.00 / 11.91 | 832.08 / 824.97 |

These are 1080p Low storage diagnostics on the RTX. The 25 frames
reporting uploads over 100 million bytes account for 76.5–77.8% of
elapsed time. Their mean preparation costs 816–828 ms. In both saved
renderer4 Duo runs these same indices account for 8.3%. The other
431 mobile frames averaged 1,067.5 and 1,066.2 ms, including GPU patch
means of 841.5 and 840.8 ms. These numbers describe overlap, not
additive costs. No change to GI or mobile tuning based on this trial.

### Integrated GPU check

At the owner's suggestion, also verify the same desktop test players
on AMD Radeon(TM) Graphics. Vulkan reported integrated GPU vendor 1002
and API 1.3.302. Filter only the temporary player builds and reject
fallback to the discrete adapter. Keep native 1920×1080, red Shared,
archive, mask, lighting, shadows, paired dispatch and storage path.
No OS graphics or phone setting changes. Same intervention 10.

Cross-platform images from the RTX experiment are in
`renderer8/cross/{on,off}` with `pixels.csv`. Separate diagnostic
readback players retained frames 0, 12 and 23 of every phase and
verified all 456 hashes in each mode against the earlier desktop
runs. For each of 57 poses per mode, `cross-check.py` checked the
PNG against its digest before comparison to the corresponding saved
M6m phone image. Average absolute RGB channel differences on a 0–255
scale were 0.302 off and 0.308 Low. On average 0.43% of pixels in each
case had at least one channel differing by more than eight. The mean
absolute difference of the signed on-minus-off changes was 0.152.
This gives context for the distinct hashes, not new phone evidence.

The battery-only monitor finished. The last reading at 16:38:12 UTC
was USB, 35%, status 3, 25 C, counter 1,429,000 vs 1,440,000 at
15:54. Leave connected. No evidence of charge recovery.

At 16:38:22 UTC the first integrated replay A stopped advancing after
428 frames. Windows reported a live process with increasing CPU usage
and no GPU utilization in one poll, no matching Windows graphics
error. The interactive debugger rejected its stack arguments. The
test process exited during that check without a final report. Retain
`renderer8/radeon/off-capture-A` as incomplete. The subsequent player
build pointed a test watchdog at an unused overlay directory. Binary
inspection confirmed no watchdog, so treat that run as an ordinary
repeat. Separate corrected overlay in `radeon/watch.py` checks the
project path and the build checks both binaries before use.

Two completed Radeon A runs matched all indices. The partial control
matched 427 of those 428, differing at 293. The original and first
retry executables were byte-identical. The further control used
`watch-build.ps1` which verified the watchdog in both binaries.
Initial A and B ledgers disagreed at 450/456 indices. In the 57 PNG
pairs, 217 pixels across 118,195,200 differed, with one code in one
channel each. The independent reviewer verified the saved PNGs and
reported 110 red, 53 green and 54 blue changes. Retain the candidate
as an isolated experiment.

Integrated GI-off diagnostic timings at native 1080p, with no
readback. Both arms use the same adapter filter and the same
`game.dat`. The attached display is on the NVIDIA adapter. Windows
presentation and possible cross-adapter copies are part of frame time.

| Arm | FPS | Median / p95 ms | GPU mean ms | Opaque mean ms |
| --- | ---: | ---: | ---: | ---: |
| A1 | 16.794 | 66.095 / 94.092 | 50.686 | 27.305 |
| B1 | 18.770 | 60.447 / 84.539 | 44.456 | 21.058 |
| B2 | 18.806 | 60.393 / 84.126 | 44.386 | 21.019 |
| A2 | 16.827 | 66.257 / 92.727 | 50.645 | 27.329 |

The new shader saved 6.247 and 6.310 ms of opaque GPU work. It won
on every matched index across both measurements, unlike on the RTX.
The first measurement overlapped a brief CPU comparison of previously
saved images. The second pair reproduced the effect. See
`renderer8/radeon/off-diagnostic.txt`, the original reports and
`independent-renderer8/audit.md`. This has no bearing on acceptance
until tested on the target phone and qualified for image quality.

### Extended Radeon motion and repeatability

The image store for this check is local and outside Git at
`D:/KaijuSCGI-Scratch-261226-1615/RadeonImages`. Keep the PNGs by
raw digest together with the per-index ledgers. Use the local
`renderer8/radeon/{full.py,full-build.ps1,full-run.ps1,all-pixels.py,repeats.py,edge.py}`
with fresh output paths. The full capture build keeps one PNG per
distinct hash, with a checked launch watchdog. It does not change
the route. Match every decoded digest before comparing indices.

The original completed A/B pairing had 1,669 changed pixels over
456 frames, maximum nine in a frame, maximum absolute channel change
one. This includes the first candidate's frame 104, which repeats
the same pair of hashes as frame 100. The extended repeat of A
matched all 456 indices. The extended repeat of B matched its first
capture at 455/456 indices. Only index 104 changed. The B-to-B
difference there is 450 pixels, maximum 86, in a narrow region
x 1379–1479 and y 0–296 at the doorway edge. The changed region
has at most four affected pixels per row across 165 rows. Camera
position, lamp state and door yaw agree. It is not established why
this happened. The full repeat A/B differs on 2,119 pixels total,
with 447 pixels above one code value, all at 104. Alpha matched.
Do not drop this observation, attribute it to the shader alone, or
report exact equivalence. See `off-all-pixels.csv`, `repeats.txt`
and `off-all-results.txt`. Retain renderer6.

### Material visibility stall in the integrated Low check

At 17:01 UTC B stopped after 294 readbacks. They all matched A.
The watchdog exited at 75 seconds without progress. The recorded
stack in `RadeonImages/on-capture-B.err` puts the render goroutine at
`material_visibility_vulkan.go:203` inside vkGetQueryPoolResults.
The call requests 84 occlusion counts with WAIT, stride 4 and 336
bytes, after the single-use submission's fence wait and reset. The
snapshot corresponds to render frame 344, sample 294, restoreInsert
step 6. A snapshot cannot prove how long that particular call ran,
identify the underlying driver fault or attribute the first control
stall to the same cause.

At 17:02 UTC begin intervention 11, second after resumption, first
renderer change aimed at this wait. Desktop-only overlay in
`tools/scgi-quality/visibility_readback.py` after `endSingleTimeCommands`.
Keep the fence, drop the second blocking wait and read count plus
availability at stride 8. Compact in place only after the Vulkan
call has returned. Draw groups with unavailable results even if the
count word looks like zero. Keep their textures resident. This can
increase draw cost and memory if a query is unavailable. No guard
or device changes. The standard renderer suite with the extra test
overlay passed, including the 84-slot case. Reproduce with
`python -B tools/scgi-quality/visibility_readback.py INPUT.json OUT/overlay.json`
on a fresh overlay and from src use
`go test -overlay=OUT/overlay.test.json -count=1 ./rendering`
with an absolute OUT. Standard engine builds do not include the change.
See `renderer8/radeon/available/check/tests.log` and the independent
trace review.

### Integrated comparison with availability readback

Radeon images in `RadeonImages/Availability`, control A and four-light
B. Isolated players and reproducible controllers in `renderer8/radeon`:
`available-build.ps1`, `available-run.ps1`, `timed-build.ps1`,
`timed-run.ps1` and `sequence.ps1`. The capture watchdog checks
digest count. The timing watchdog instead checks a per-frame atomic
counter and performs no image readbacks. Both stop after 75 seconds
without progress. Check ledgers with `renderer8/amd-available.py`
and pixels with `renderer8/radeon/pix-available.py`.

All four 456-frame captures completed. No unavailable results logged.
Low A matched the prior Low A on all indices. B differed from A at
65 only, four pixels by one code. This index was identical in the
previous partial B. Both runs have 648,712 paired groups, 3,202,645,220
uploaded bytes, peak 39,241,644 BVH bytes and peak reported GPU
allocation 128,123,072 bytes for the GI path. These are not whole
process totals. No hardware queries. GI-off registered zero BVH, GI
GPU bytes, uploads and groups. GI-off A matched its prior control.
B still differed from A on 450 frames. Compared with the first B,
the new B had an edge change at 294 instead of 104, 485 changed pixels
with a peak of 85 in x 1376–1476 and y 0–297. The frame 104 exception
was absent. See `edge-more.txt` and `available-*-pixels.txt`. A change
of frame without a logged query miss is inconclusive. Keep both
experimental mechanisms isolated.

| GI-off | FPS | Median / p95 ms | GPU mean ms | Opaque mean ms |
| --- | ---: | ---: | ---: | ---: |
| A1 | 16.818 | 66.136 / 91.775 | 50.595 | 27.285 |
| B1 | 18.833 | 60.327 / 83.596 | 44.354 | 21.010 |
| B2 | 18.857 | 60.205 / 83.390 | 44.327 | 21.027 |
| A2 | 16.842 | 65.987 / 92.748 | 50.627 | 27.294 |

The four-light difference persisted in both directions, an opaque
saving of 6.274 / 6.267 ms, 911/912 intervals in that GPU scope
faster. Zero query misses logged. This is not evidence of a speed
gain from changing the query flags. The GI-off timing comparison is
diagnostic only due to the pixel differences.

### Integrated Radeon Low review, 17:38 UTC

| Active Low | FPS | Mean / p95 ms | GPU mean ms | Opaque mean ms | Nested patches ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| A1 | 2.1366 | 468.045 / 854.465 | 432.572 | 408.738 | 363.016 |
| B1 | 2.1346 | 468.462 / 858.640 | 432.707 | 408.906 | 363.142 |
| B2 | 2.1321 | 469.024 / 857.881 | 433.568 | 409.742 | 363.922 |
| A2 | 2.1366 | 468.042 / 858.852 | 432.575 | 408.813 | 363.121 |

Independent review in `.cache/scgi/independent-renderer8/audit.md`
checked the 1,824 indexed images and eight timing runs. No Low
speedup. Patches took 83.9% of GPU time. In all four Low runs the
25 uploads exceeding 100 MB matched the 25 longest intervals exactly,
893–900 ms mean vs 443–444 elsewhere, preparation 872–880 ms for
these uploads. These scopes overlap. This does not isolate copy time.
A/B matched work within modes. Do not subtract across modes.
The query fallback was never observed on the live route. Keep both
experiments isolated pending physical and visual checks. No change
to production, assets or mobile qualification. See also
`.cache/scgi/renderer8/radeon/timed-on-check.txt`.

### Saved Radeon doorway checks, 17:59 UTC

At 104 the repeat B anomaly occurred once among 28 matched B
observations. At 294 it occurred once among 16. Each of the two A
replays was consistent at all 14 and 8 matching poses respectively.
Match camera position, yaw, light state and all four object edit flags
using `renderer8/radeon/edge-pose.py` on the retained RadeonImages
root. See `edge-pose.txt`. Of the 447 pixels changing by more than
one at 104, 426 coincide with the affected set at 294 after translating
by (-4, +2) pixels. Mean RGB on affected pixels darkened from about
(28, 30, 32) to (15, 16, 16) at both poses. This localizes a repeatable
location, not a repeatable trigger. It rules out a simple deterministic
color difference at a fixed pose. No missing query was logged and
the evidence cannot distinguish visibility, ordering, texture or
shading causes. Keep renderer6 as the phone GI-off reference and B
isolated. Instrument per-group visibility and material identity at
these poses before accepting any renderer change.

[Low patch profiling](PATCH_ACCOUNTING.md) is separate. At 17:51 the
Duo still showed USB power, status 3 at 35%, 24 C and counter 1,424,000.
No launch or change to phone state. Keep the safety guard and restore
charge margin before further physical work.

### GI-off query observations, integrated Radeon, 18:08 UTC

The first logger incorrectly expected one query batch even during
startup. It stopped before frame 0. Keep its trace in scratch
`accounting/visibility/B1.err`. The corrected observer retains a list
of batches and associates them with the capture index at presentation.
The result words are recorded before compaction, with mesh, material,
textures, instance count and index count. Test zero vs nonzero since
precise sample counts were not requested. No changes to draw decisions,
shaders, query flags, scene or route. Diagnostic timings are excluded.

Reproduce using the local `renderer8/radeon/available/{A,B}/overlay.json`
and the same archived Shared game. From the root use
`python -B tools/scgi-quality/visibility_observe.py INPUT.json FRESH`
and build the player from Shared/src with the absolute
`-overlay=FRESH/observe.json`. Reuse the availability run controller
with separate output paths and these player names. SCGI_MODE is off,
SCGI_ACTION capture, SCGI_VARIANT red, SCGI_FULL_SHADOWS and
KAIJU_STATIC_SPLIT both zero. Leave the capture watchdog enabled.
Check two directories with
`python -B tools/scgi-quality/visibility_compare.py FIRST SECOND`.
Retained in `D:/KaijuSCGI-Scratch-261226-1615/accounting/visibility2`,
players in `accounting/build/multilog{A,B}.exe`, reports and scripts in
`.cache/scgi/renderer8/radeon/{compareAB.txt,compareBB.txt,vdelta.py,vdelta.txt}`.

First three 456-frame runs B1, A1, B2 all returned 71,376 queries,
exactly one batch per measured frame and zero missing. Both B passes
matched the original B reference on all indices. A1 matched the
previous A. A1 vs B1 differed at 1,669 pixels across 450 indices by
one code maximum. Identical group sets went into visibility. At 376
A1 included one extra painted-wood group, asset
`B024_MASTER_Wood_Painted3.glb`, p0041, 216 indices. Query slot 19
returned nonzero in A1 at 376 and zero at 380 with identical A1 image
digests for those two steps. B1 and B2 returned zero at both. This
difference did not reproduce the prior doorway outliers. No cause has
been established for them. Extra instrumentation may change scheduling.

B3 and B4 additionally reproduced B1's 456 image digests, input
groups and every keep decision. See compareB1B3.txt, compareB1B4.txt
and `.cache/scgi/independent-renderer8/visibility-audit.md`.
Five runs returned 356,880 ready records. There are no query logs
from the earlier exceptional frames. The extra captures cannot
establish causality, rule out a race or qualify either experiment.
Final disk check `.cache/scgi/visibility-observe-after.json` passed
140 of 140 editable materials, one Stage, 1,174 entities, 24
components and no issues. No asset, component or scene edit.
Independent authoring and Play records remain in
`.cache/scgi/ReviewQuality/status.md`.

### Attribution of the two GI-off outliers, 18:17 UTC

Owner's mobile renderer priority, diagnostic only. Last read-only phone
check at 18:10:41 UTC showed USB present, status 3, 35%, counter
1,428,000 and 23 C. Keep the existing charge and access precautions.

The different pixels sit along the open door. Compare each affected
integrated Radeon B image with the same regular B image, not A.
Use the saved Stage, GLBs and the recorded RTX view/projection matrices
from the matching 104 and 294 camera poses for geometry attribution.
This reads the authored positions, parent translations, door pivot and
wall lift at both poses. The Stage supplied 1,054,827 triangles, of
which 38,340 transparent glass faces account exactly for the difference
from the 1,016,487 GI triangles. The logged rigid mesh index counts
agree with the GLBs. No changes to the game or any material.

Local scripts under `.cache/scgi/renderer8/radeon` include
`edge-project.go` (Kaiju matrix transforms), `edge-analyze.py` and
`edge-snap.py` (pixel centre and depth analysis). From src use
`go run PATH/edge-project.go SHARED/Content SCRATCH/accounting/route02 PATH`
with absolute paths, then run
`python -B PATH/edge-snap.py PATH SCRATCH SHARED`.
SCRATCH is `D:/KaijuSCGI-Scratch-261226-1615`, SHARED is
`.cache/scgi/QualityShared`. Retain the projected triangles, raw masks
and reports under PATH. The analysis window covers x 1312–1535 and
y 0–331 and contains all differences. The unrounded projection missed
one pixel at (1426,156) in 294. Both desktop Vulkan devices report
eight bits of subpixel precision through vulkaninfo. Rounding to this
grid yields exact agreement. Glass was also checked along affected rays.

| Group | Visibility slot | Frame 104 | Frame 294 |
| --- | ---: | ---: | ---: |
| B073 Paris StreetPivot p0000 | 45 | 426 | 463 |
| B082 Pavement Cobblestone Small p0001 | 53 | 24 | 22 |
| Combined silhouette and observed differences | | 450 | 485 |

These are measured image pixel counts. The projected regions together
match the entire affected pixel mask at each index. The B024 painted
wood p0041 at 376 has no intersection with these changed samples.
The two implicated groups were kept at both indices in all five logged
normal replays. The earlier anomalous images did not record queries.

#### Controlled reproduction, 18:18 UTC

Withholding the street post and pavement together at the two indices
reproduced both previous anomalies byte for byte across the entire
1920×1080 frame. The other 454 images matched normal B. This is a
fault injection, never a quality variant or speed test. Project, Stage,
archive, lighting, pose sequence, shaders and original builds unchanged.
The observation log is taken before the forced decisions.

Use `python -B tools/scgi-quality/visibility_reproduce.py B/observe.json FRESH B1 --index 104 --index 294 --slot 45 --slot 53`
with B and B1 from the previous query observations, and build with
the fresh diagnostic.json overlay. This reads mesh keys from the saved
queries. The game replay alone supplies when and which draws to suppress.
It fails on missing or already hidden targets. The observation logs
at both affected indices matched B1 exactly. One other nonzero vs zero
decision at 95 changed no pixels. Independent review checked 218
unique PNGs, 456 indices and all 71,376 ordered query records.
See scratch `accounting/visibility2/{edge,missing-pair}`,
`accounting/build/diagnostic-only.exe`, local
`renderer8/radeon/missing-compare.txt` and
`independent-renderer8/edge-attribution.md`. Keep this player out of
all normal benchmark runs. These observations establish sufficiency
of two missing draws. They do not establish how the original omissions
arose. No change to the installed build or qualification.


For automatic verification from the root, let V be the scratch
`accounting/visibility2` directory and R the scratch `RadeonImages`
directory. Use
`python -B tools/scgi-quality/visibility_compare.py V/B1 V/missing-pair --expect 104 R/off-capture-B --expect 294 R/Availability/off-capture-B`.
The verifier enforces the exact set of differing indices and checks
matching reports apart from the output path, raw hashes and decoded
pixels at both. Negative controls rejected omission of 294 and a
regular reference substituted for the affected image. Results in
`renderer8/radeon/verify-pair.txt`.


### Spontaneous false negative on Radeon at 18:23 UTC

An observer in scratch `accounting/visibility2/deferred` stores mesh,
material and the two returned words before compaction and writes only
after the last captured frame. It contains no suppression. Reproduce
with local `renderer8/radeon/observe-deferred.py` on the original
available/B overlay. `buffered1` and `buffered2` matched B1 exactly.
The third replay differed at one of 456 images and one of 71,376
keep decisions. All results were marked available. At index 17 only,
slot 223 for B018 Trolley Wood Painted p0000 returned zero instead
of nonzero. The renderer discarded it. The previous index and
following index were positive. The 12 changed pixels (peak 14)
matched the entire visible part of that mesh. Projection from the
stored GLBs identified B022 behind every one. Two-sided and unsnapped
checks agree. See `renderer8/radeon/{buffered-check.txt,cart-project.go,cart-analyze.py,cart-attribution.txt}`,
`independent-renderer8/deferred-audit.md` and the three original
replays. This is direct evidence of a harmful zero despite the
availability flag. It does not say why the zero occurred or prove
the earlier two anomalies have the same cause.

### Intervention 12, third since approval, 18:26 UTC

**Question.** Can keeping a recently visible current group through
one isolated zero prevent the known holes without introducing new
ones? No draw of a missing entity, no change to light selection,
resolution or shadows. Keep raw queries every frame. A second
zero hides the group. First-ever zeros still hide, which avoids
making all materials resident during load but cannot protect a
cold reveal. Long occlusions, false zeros before any positive,
memory pressure and extra work during motion all remain risks.

In normal B1, the eligible positive-to-zero transitions include 948
group-frames across 113 indices, up to 35 in one frame. These include
up to 89,297 additional submitted triangles or 11 distinct texture
keys outside that frame's visible set. These maxima occur at
different indices. Counts do not establish actual resident memory.
The hold may overdraw hidden surfaces. No change deployed.

Use `tools/scgi-quality/visibility_hold.py` and
`visibility_hold_test.go.txt` on the previously logged availability
**A** renderer variant (ordinary light loop). The F overlay uses
`visibility_reproduce.py --target 17 223 --target 104 45 --target 104 53 --target 294 45 --target 294 53`
on logged A, using A1 as reference, then applies the same hold.
Only F injects zeros. Scope the previous positive to the draw's own
view state and the preceding opaque visibility query epoch. Never
carry a forced keep into another hold. No production switch or change
to the project. The first overlay generator matched two conditionals
in diagnostic code. It now matches only the hidden-map write.
The initial build command also needed PowerShell quoting around
the overlay argument. Neither setup error ran an experiment.

The renderer suite with hold tests passed. See scratch
`accounting/hold12/tests.log`, local `renderer8/radeon/hold12-{build,run}.ps1`
and `hold12-review.py`. Use fresh paths. Scratch players in
`accounting/build/hold{A,C,F}.exe` run over the same game.dat.
A is the existing availability control. C changes only the hold.
Compare C and F images with the saved Radeon availability A motion
reference. Check normal C Low separately. Collect uninstrumented
A1 C1 C2 A2 timings per mode, 48 warmup and 456 samples. Counter
and forced-zero diagnostics are excluded from timings. Prior nine
mobile interventions, two more since approval and eleven desktop
interventions remain on record. The unresolved performance target
requires owner consultation after this verification.


**GI-off verification at 18:31 UTC.** F and C each match availability
A at all 456 image hashes. Independent review decoded 216 unique
images per run and confirmed identical reports apart from output.
All five injected results followed positives. Unforced index 120 in
F also returned available zeros for B058 p0000, B073 p0000 and B082
p0001 (slots 37,44,52), with the same meshes positive at 119 and
121. Their slots changed, so matching by group instead of query
index matters. The held image still matched A exactly. This provides
evidence on the Radeon for the same two thin groups that were
missing earlier, without identifying the cause of those original
events. The tested generator used a Windows code page on one UTF-8
comment. A corrected regeneration in hold12/utf8 differs only at
that comment in draw_instance.go. No rerun or program change.
See `.cache/scgi/independent-renderer8/hold12.md`.


| Integrated GI off | FPS | Mean / median / p95 ms | GPU mean ms | Opaque ms | Shadow sum ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| A1 | 16.774 | 59.615 / 66.265 / 92.509 | 50.668 | 27.307 | 17.626 |
| C1 | 16.866 | 59.292 / 66.166 / 92.320 | 50.642 | 27.314 | 17.589 |
| C2 | 16.373 | 61.077 / 68.656 / 95.922 | 52.045 | 27.494 | 18.800 |
| A2 | 16.779 | 59.598 / 66.024 / 93.693 | 50.741 | 27.360 | 17.631 |

A to C pooled 16.777 to 16.616 FPS. C1 saved 0.324 ms per interval,
C2 cost 1.480 ms. On C2, matched shadow passes were slower on
272 of 273 shadow frames and accounted for a 1.169 ms increase
averaged over the route. All four arms report identical indexed
shadow page, full cascade and dispatch counts. No isolated cause
or performance win. Independent review in hold12.md. See also
`renderer8/radeon/hold12-{results,scopes}.txt`.

At 18:39 UTC C with active Low also matched all 456 reference digests.
Peak GI allocation 128,123,072 bytes, 3,202,645,220 GI upload bytes
and 648,712 paired groups. These figures exclude material residency.


**Measurement harness correction.** The first uncaptured Low control
used capture_watch.go, which polls actual.sha256. No digest is written
in timing mode. Exit 73 at 75 seconds was a false timeout, with a
cascade build in the stack. Preserve hold12/on-measure-A1.err as
invalid. GI-off timing runs completed before that timeout. Reproduce
captures and off timings with hold12-run.ps1, then active Low timings
with hold12-timed.ps1. The latter uses the existing timed_watch.go
progress counter at the same timeout on both arms, with generated
source checks for the counter, watchdog and the single comment.
Results in hold12/timed. No shader, guard or scene change.


### Owner direction for integrated Radeon, 18:53 UTC

New immediate objective is 60 FPS GI off within the existing one-hour
window requested at about 18:46 UTC. Keep Shared red at native 1080p
with all current motion, light and geometry changes, textures and
shadows. No replacement of the Duo or RTX roadmap targets. This
direction arrived during the third intervention's final timing pair.

Rechecked the original Radeon availability ABBA breakdown. None of
912 measured B intervals or GPU durations met 16.67 ms. Faster B2
averaged 53.031 ms total, GPU 44.327 ms, opaque alone 21.027 ms,
summed shadow passes 17.578 ms, combine 4.655 ms and blit 0.818 ms.
In the first 96 steps B2 averaged 79.667 ms whole game, with
27.947 ms opaque and 28.041 ms shadows. During the 360 edit steps
it averaged 45.928 ms, 19.181 ms opaque and 14.788 ms shadows.
The four-light shader is still experimental. These are the original
GI-off results, not the hold experiment or a qualified improvement.
The gap requires work in multiple passes. Preserve the image and
shading contract and do not infer speedups by summing nested scopes.

### Mandatory stop, 18:59 UTC

Final valid Low ABBA on the integrated Radeon. Independent review
in `.cache/scgi/independent-renderer8/hold12.md` verified all 456
uncaptured samples per arm, matching sequence, work and pass order.
The timed results exclude the invalid capture-watchdog A1.

| Low | FPS | Mean / median / p95 ms | GPU ms | Nested patches ms |
| --- | ---: | ---: | ---: | ---: |
| A1 | 2.1382 | 467.690 / 447.160 / 855.939 | 432.033 | 362.544 |
| C1 | 2.1375 | 467.839 / 447.962 / 856.978 | 432.537 | 363.043 |
| C2 | 2.1380 | 467.725 / 446.493 / 857.053 | 432.385 | 362.819 |
| A2 | 2.1389 | 467.539 / 447.288 / 855.789 | 432.163 | 362.754 |

No speed gain. Pooled C cost 0.167 ms more. All 25 uploads above
100 MB per run corresponded to the 25 longest intervals. The
hold protected the observed faults but cannot guarantee cold or
consecutive false-zero safety or mobile memory. No promotion.
Shared before/after saved validation passed 140/140 materials,
1,174 entities, 24 components and zero issues. See
`.cache/scgi/renderer12-{before,after}.json`. No authored changes.

Three interventions since owner approval, twelve total mobile.
Four-light specialization improved only the Radeon GI-off result
and failed exact parity. Nonblocking readback did not cover available
false zeros or prove the stall cured. One-query hold protects the
observed holes without achieving the required speed. All GI and
renderer work stopped. Preserve all builds. Recommend an approved
Radeon-only next step measuring redundant shadow draws and reusing
unchanged shadow data with exact invalidation. Alternative first
target opaque overdraw with depth testing. Both costs need attention.
Await explicit direction before any further work.

### Radeon native GI-off 60 FPS, owner resumed 19:27 UTC

The new 45-minute window ends 20:12 UTC. Keep all 19 phases, 48 warmup,
456 samples, no quality or resolution changes. Project disk validation
passed 140/140, 1174 entities and 24 components. No device runs.
Scratch D:\KaijuSCGI-Scratch-261226-1615\rad13 and accounting\build.
Reference timed hold C plus report-only per-cascade counters (Trace).
Expected image change for both tests is zero.

13, 19:30–19:34 UTC. Of 609 full draws, 427 showed only Cold.
Try retaining equal-key complete selector cuts on direct meshes with
no geometry feedback. Trace vs Reuse off 16.819 vs 20.537 FPS, shadow
17.575 vs 6.850 ms, 182 full. Rejected. Frames 17/18/19 differ by
12/12/9 pixels, peak 10. The middle cascade scrolled at 16 then
retained its partial raster. Full selector coverage alone is insufficient.

14, 19:35 UTC. Test full depth writer provenance instead. Keep the
slot progression and ordinary handling of any partial update. Require
a retainable ring, main Vulkan view, no dynamic, virtual, sprite or
static streams. Compare every image and matched timings to C and Trace.
Two interventions since resumption, thirteen previously tested including
the just rejected Reuse, eleven separate earlier desktop interventions.


#### Full writer test and independent GI-off review, 19:38 UTC

The verified source now in src/rendering/static_shadow_cache.go equals
rad13/Full/static_shadow_cache.go byte for byte. Vulkan direct meshes,
validated ring attachments and unchanged input keys only. Run
`go test -count=1 -run 'Shadow|Cascade|MaterialVisibility|OpaqueDepth' ./rendering`
from src. Passed including new TestDirectShadowRequiresFreshRaster.
Trace retains the original source and binary. Reuse is rejected.

| Run | FPS | mean ms | GPU ms | shadow ms | opaque ms | full cascades |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Trace1 | 16.819 | 59.456 | 50.696 | 17.575 | 27.347 | 609 |
| Full1 | 19.984 | 50.039 | 41.193 | 8.083 | 27.397 | 228 |
| Full2 | 20.038 | 49.905 | 41.164 | 8.096 | 27.318 | 228 |
| Trace2 | 16.858 | 59.318 | 50.685 | 17.598 | 27.322 | 609 |

Pooled 16.839 to 20.011 FPS. Independent checks under
.cache/scgi/independent-renderer8/shadow{13,14}.md. Full saved
9.415 ms/frame, 381 cold full draws and two additional repairs. All
456 frames exact against hold C, 216 unique RGBA images, ledger
8729415833D91F4E3EB56B89328EB034986C1AEC1C686929191A1D4E87D12B3B.
No interval met 16.67 ms. Low verification started 19:39 UTC.

Separate hardware statistics on Full, off-measure-Counts1, 456 precise
samples, no dropped queries, max 19 ranges. Classify the two known
Studio module pairs by cull mode (126 back, 13 none). Mean single-
sample foreground fragments passing 3,123,382 solid and 106,601
cutout, above 2,073,600 available pixels. At least 1.156 million
passed samples later overwritten per frame. 239,414 cutout fragment
invocations including discarded work. Exclude statistics from timings.


### Intervention 15 plan, 19:40 UTC

Third since approval. Test depth-first rendering on top of Full only.
Build a separate game overlay, preserving the actual Studio vertices,
cutout threshold, mip derivatives, shader uniforms, order and full
resolution. The first pass records strict LESS winners including cutouts,
the material pass consumes the first EQUAL hit via stencil. No change
to the GI solver. Require 456 depth frames per run, identical indexed
images, paired timing and independent verification. Stop after this
comparison regardless of the result if 60 remains open.


#### Reproduction and Low capture, 19:45 UTC

Low Full matched all 456 indexed images and all tracked workload
fields against hold12/on-capture-C, 316 distinct frames. SHA-256 of
actual.sha256 is 33df927f1e0a291530d1b1c86dc0b6743ebaefae6e19c33c4c128e645e84dcb6.
Software BVH, bounded storage and same 1080p red route. Capture time
excluded from the measurements.

From repository root use the local scripts in
`.cache/scgi/renderer8/radeon` (new destination per repetition).
The input archive in `D:\KaijuSCGI-Scratch-261226-1615\accounting\build`
has SHA-256 e361e81b1531d56388a574ff32efb08353d4c4c9dfb9b85072a5cc17bee10685.
The retained shader overlays and builds have no dependencies on the
phone. Use Go from the saved Shared project's src folder with CGO
disabled, overlay `rad13/Full/overlay.json` or `rad13/Depth/overlay.json`,
working directory accounting/build. For Trace only, use its overlay
with the old renderer source saved in rad13/Trace/static_shadow_cache.go
mapped back to src/rendering/static_shadow_cache.go. This last step
matters since the repository now includes Full.

`verify15-build.ps1` runs tools/scgi-quality/radeon_depth.py with
accounting/hold12/timed/C/hold.json and .cache/scgi/renderer6-src/emit.
The depth overlay uses Full from the repository. Two audited Studio
program pairs only. glslc and spirv-val checked both original modules
and the cutout coverage module. Its disassembly retains the implicit
LOD alpha sample, two multiplies and the original less-than discard.
DepthCounts classifies prepass and shade separately, for counters
only. The two overlay test suites passed including pipeline sharing,
shadow, cascade and opaque depth checks. Use `verify15-off.ps1`,
`verify15-on.ps1` and `verify15.py CONTROL CANDIDATE`. GPU statistics
are disabled for ordinary timings. Do not run two players together.

| Artifact | SHA-256 |
| --- | --- |
| Full source | b970b833ddd2b2d5d6073034239c1fd1095f094bdbe3775b8a81c0bc2d18ba0b |
| Full.exe | b8607474e16c9ec1d5215058ea02d9efd708cda66faaee38573be611ff3391d9 |
| Depth.exe | 87a8c620d823c2c646cd19761979a68838e9199897b3fa64222fc5b588469776 |
| DepthCounts.exe | 805e6c1f3fc260cf166bc43b773c9b5f735d650b50495a32fbfbf013b9c9e373 |


Low Full1 timing completed 19:48 UTC. 2.1828 FPS, 458.137 ms
mean, 424.045 median, 859.933 p95, GPU 422.960, shadows 8.838,
opaque 408.401 including 362.351 ms patches. Prior timed hold C1
2.1375 FPS, 467.839 ms mean and 18.010 ms shadows. The shared
workload audit passed. This Low comparison is a single pair with
a historical control. No claim of a Low tail improvement.


#### Depth test draw census, 19:50 UTC

All 456 timed submissions executed a depth pass (cumulative 50–505).
The stats-only run maps the two Late fields to the added depth
work. No drops, 35 ranges maximum, precise occlusion. Same submitted
input and vertex counts in each original and each new phase,
193,982 input triangles and 173,294 vertex invocations on average
in the additional pass. Average expensive material invocations
fell from 3,362,796 to 2,134,379. The mask-only shader adds
238,203 invocations. Successful shaded samples averaged 2,070,620,
never above native area. Masked prepass sample counts match every
original masked sample count. Solid prepass counts differ on 55
frames by -1 to +17 (original minus prepass, 73 absolute total).
No assumption that intermediate coverage or final pixels are
identical. Check raw images separately. See verify15-counts.py.


#### Mandatory consultation, 19:53 UTC

The third Radeon intervention since approval has failed the GI-off
target and exact image test. All work stopped ahead of the 20:12
deadline. No further GPU runs, optimizations, or independent work.

| Native GI-off | FPS | mean ms | p95 ms | GPU ms | opaque ms | shadows ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Full3 | 19.644 | 50.906 | 91.969 | 41.874 | 27.463 | 8.672 |
| Depth1 | 22.838 | 43.786 | 79.697 | 34.717 | 20.270 | 8.734 |
| Depth2 | 23.548 | 42.467 | 75.987 | 33.815 | 19.978 | 8.106 |
| Full4 | 20.033 | 49.918 | 87.093 | 41.217 | 27.392 | 8.082 |

Full3/4 to Depth1/2 pooled 19.836 to 23.188 FPS. Same inputs,
shadow work and ordered pass names, depth counters 50–505, no dropped
timestamps, zero of 912 experimental intervals within 16.67 ms.
Capture matched 441/456. 91 different pixels across 15 moving
frames, peak channel change 93 at step index 94, largest region
65 pixels at index 56 (x666–673 y505–513). Index 21 had 13 pixels.
Other mismatches one pixel each. See verify15-delta.py with
rad13/off-capture-Full and rad13/off-capture-Depth.
Depth is an isolated rejected trial. No claim of exact parity.
The mandatory stop preempted the planned Depth Low comparison,
post-validation rerun and optional video export. No authored project
changes. Original motion PNG sequences and ledgers for Full are retained
in rad13/off-capture-Full and rad13/on-capture-Full. Use these together
with Full.exe. See independent-renderer8/shadow14.md and depth15.md.

The working fix remains Full. No changes to Android, the Duo guard,
lighting, project content or targets. Recommend owner approval for a
focused test of depth precision and equal-depth winners at the changed
pixels, keeping masked coverage and shader specialization identical.
An alternative is profiling the remaining opaque lighting cost on
Full without the depth prepass. Both require owner direction.


### 19:55 UTC renewed approval, native Radeon GI-off

Owner approved the depth investigation and a new 45-minute window
ending about 20:41 UTC. Keep the previous 15 attempts and eleven
earlier desktop interventions. Duo use permitted down to about 10%.
35% USB present, discharging at 24 C. Saved validation passed 140/140.

Diagnostic Format retained the stencil-compatible depth attachment and
disabled the prepass submission only. All 456 images exact. The format
alone does not explain #15. Intervention 16 tests a conservative depth
bound. Bias the preliminary depth farther away, keep original strict
LESS and depth writes for all material draws in original order. Require
exact replay vs Full. No benchmark, light, GI or material edits.


#### DepthBound results in progress

All 456 GI-off images exact, including all 15 changed frames.
The accepted Radeon prepass has a positive bias (constant 16, slope
0.03125) only on the preliminary draw. The original material pass
retains strict LESS and writes full precision final depth. This
avoids using prepass equality to decide the final surface. It does
not prove all rasterizers or input programs produce identical coverage.
See .cache/scgi/independent-renderer8/depth16.md.

Full5/6 vs DepthBound2/3, uncaptured with 48 warmup and 456 frames
each. Paired 19.7885 to 23.6416 FPS, 50.534 to 42.298 ms mean.
GPU opaque 27.478 to 19.611, whole-frame p95 89.386 to 75.863,
p99 121.529 to 123.258 ms. Shadow scope varied too. First exploratory
run 23.667 FPS. No 60 FPS result. All timings show 228 full cascades.
Runnable accounting/build/DepthBound.exe, rad13/DepthBound/overlay.json.
Use environment KAIJU_OPAQUE_DEPTH=1 for the experimental players.
tools/scgi-quality/radeon_depth.py --bound also rejects mixing programs
outside the two verified pairs in the same pass. --android enables
the experiment in a private phone build. This is an overlay only.

Mobile verification of #14. Built the identical renderer6 Android overlay
with the Full source now in the repo. Only the native library and APK
signing changed. Guarded renderer14/off.ps1 produced 456 exact GI-off
frames, and reports 10.118 / 10.127 FPS vs renderer6 9.819 / 9.833.
Shadows 7.813 / 7.858 to 3.695 / 3.754 ms. Opaque 78.376 / 78.534.
Guard observed >=2,173,832 kB available, battery 35 to 34%, temperature
24 to 31 C, keyguard intact and original renderer3 restored. Owner
authorized about 10% battery floor. Keep USB, check >=18% to start,
stop at <=12% or above 43 C in addition to existing guards.


Physical Duo depth result, 20:08 UTC. The private APK built from
renderer6-src/trace/memory.json with --bound --android, #14 in working
tree and unchanged archive ran all 456 frames, counter 50 to 505. The
capture guard rejected one changed frame, index 9. 13 RGB pixels in
x1072–1087, y571–573 changed by up to 193 codes. Full and candidate
readbacks matched their respective hashes. Do not qualify on this device.
No timing or Low run after mismatch. The controller restored renderer3
and interactive config. Independent adb readback confirmed the APK digest,
keyguard, no player process, 34% and 32 C. Minimum observed MemAvailable
2,263,692 kB. Evidence under .cache/scgi/renderer16. Duo left idle.

### Intervention 17, 20:08 UTC

Second since approval. Radeon only. Test using the existing shared
immutable texture cache with all images resident in place of the
mobile streaming query and its synchronous graphics fence. No changes
to image contents, mipmaps, sampling, ordering, route or camera. Do
not deploy the extra memory footprint on the Duo. Compare DepthGuard
with DepthResident (game Prepare only) using matched images and times,
including frame pace, drops and identical work. About 22 GB host
memory free before testing. GPU #16 Low verification runs first.


DepthBound Radeon Low matched Full across 456 readbacks and phase
metadata, 316 unique images. These are raw ledgers before any review
encoding. Capture ended 20:08:45 UTC. The two Android modules
were restricted using --bound --android. Desktop DepthGuard rebuilt
from the same generator without Android, using timed hold C. Compared
to the initial DepthBound overlay its only change is the explicit
unsupported-shader rejection before building depth pipelines. Other
mapped inputs byte identical. Renderer subset tests passed on the
guarded overlay. Build and timing controllers retained under
.cache/scgi/renderer8/radeon/verify16-{initial,repeat,build}.ps1.


One Low pair Full1 vs DepthBound1 was 458.137→442.025 ms,
2.183→2.262 FPS, GPU 422.960→407.019 ms. The patches inside
opaque cost 362.351→362.961 ms. Same workload counters and
ordered shadow events. Independent reviewer checked Radeon and
Duo results in depth16.md. Duo renderer14 off mean improved,
but pooled p95 rose from 156.334 to 160.061 ms.

Review video at rad13/Shared-DepthBound-off-left-Low-right-456.mp4,
3840x1080 side by side, 25 FPS playback, 18.24 seconds. ffprobe
decoded 456 frames. The first concat export without explicit PNG
durations only had three frames and is invalid. Use only the -456.mp4
file. Raw PNGs and ledger in off-capture-DepthBound and on-capture-
DepthBound are authoritative. Desktop restricted DepthGuard also
matched all GI-off hashes and motion fields of Full.


### Renderer 17, desktop Shared texture residency, 20:22 UTC

The second intervention after approval compared guarded DepthGuard with
DepthResident on the unchanged archive and route. Only the game project's
texture stream and reserve policy changed. Retained scripts in
.cache/scgi/renderer8/radeon, recipe radeon_depth.py --bound --resident.
Two GI-off measurements per arm (Guard, Resident, Resident, Guard)
gave mean intervals 42.646 to 37.502 ms, about 23.45 to 26.67 FPS.
GPU time rose 33.791 to 37.001 ms, including opaque 19.66 to 22.34 ms.
This suggests less host waiting but does not identify a specific wait.
Peak OS working sets in MiB were 1898/1959 vs 2176/2187, private bytes
2217/2255 vs 2320/2325. The phone remains on the original streaming policy.

Reject this candidate. GI-off 442/456 exact. 4,731 pixels changed,
4,726 by more than one code, max 233. Largest count 2,095 at index 422.
No alpha differences. All motion, shadow and workload records agree.
See .cache/scgi/independent-renderer8/resident17.md. No claim about
the cause of these differences. DepthGuard remains the control.


### Renderer 18, rigid shadow bounds, prepared 20:22 UTC

Third intervention since approval. Test whether submitting whole rigid
meshes outside the light's updated rectangle is driving the 8 ms mean
GI-off shadow pass. DepthGuard is the control. Use its original texture
policy and biased depth pass. Require no pixel changes. Preserve all
lights, cascade fits, page updates, alpha tests, descriptor state,
native red Shared route and fixed scene edits. Keep stock behavior
outside the isolated overlay.

Shadow projection uses a conservative world AABB per packed model, XY
only, plus guard texels for edges. Retain a draw if any instance might
touch either dirty strip. Copy the clip into each recording job. Only
direct ring cache paths with receiver culling and known rigid vertex
programs qualify. The saved Studio programs have two shadow vertex
modules (126 and 13 materials), one material without a module. The two
SPIR-V modules transform position with model then light. Other custom
programs fall back. The verified archive is unchanged. This tests this
scene and driver only, without general guarantees for large transforms
or other views. Direct Shadow, Cascade, OpaqueDepth and pipeline tests
passed with the new overlay. Reproduction from repository root with
the same paths as verify16-build.ps1, substituting the two local roots
for $w and $a:

    python -B tools/scgi-quality/direct_casters.py "$w/DepthGuard/overlay.json" "$w/DepthClip"
    Push-Location .cache/scgi/QualityShared/src
    go build "-overlay=$w/DepthClip/overlay.json" -o "$a/build/DepthClip.exe" .
    Pop-Location
    Push-Location src
    go test "-overlay=$w/DepthClip/overlay.json" -count=1 -run 'Shadow|Cascade|OpaqueDepth|SurfacePipelineSharing' ./rendering
    Pop-Location

The recipe regenerated all mapped source text identically to the trial.
Saved run controller .cache/scgi/renderer8/radeon/clip18-run.ps1.
Run separate hardware query profiles (suffix 9) and compare using
tools/scgi-quality/direct_caster_counts.py with the two report.json
paths, Guard first. Exclude query and capture runs from FPS.


#17 follow-up at 20:26 UTC. Low exact 456/456. DepthBound1 to
DepthResident1 mean 442.025 to 436.244 ms, GPU 407.019 to 410.832,
p95 844.342 to 876.412 and p99 882.635 to 1669.440. Fifteen resident
intervals over one second. Single Low pair also adds the DepthGuard
eligibility restriction, unlike the GI-off comparison. See resident17.md.
GI-off Guard vs Resident CPU record 41.338 to 1.379 ms, fence 0.003
to 30.003 and acquire 0.044 to 5.043. Most of the record-time delta
shifted into different waits. Do not credit it all as a speedup.

#18 preflight. Auditor independently tied shadow vertex digests to
139 materials, matching both model and light transforms. Built-in
fallback qualification depends on stock layout and shader semantics.
See .cache/scgi/independent-renderer8/clip18.md. Disk validation
before and after the renderer changes returned identical JSON, valid
1174 entities, 24 components, 140/140 editable, zero issues. Files
.cache/scgi/radeon16-before.json and radeon16-after.json. No edits
to authored assets, no new Studio or Play round-trip in this run.
Earlier artist checks in .cache/scgi/ReviewQuality/status.md.


#### DepthClip GI-off measurements, 20:30 UTC

1920x1080 AMD Radeon(TM) Graphics, driver 8388939. GI fully off,
unchanged Shared red route with warmup 48 and 456 indexed poses.
No timing queries for invocation statistics except in separate runs
with suffix 9. Two uncaptured timings per arm. No dropped samples,
identical motion, pass order, cache decisions, 228 full cascades
and 236,499 updated pages each. Raw capture matches DepthGuard,
DepthBound and Full at all 456 indices (216 unique images). Ledger
SHA-256 8729415833d91f4e3eb56b89328eb034986c1aec1c686929191a1d4e87d12b3b.

| Measurement | DepthGuard 1 / 2 | DepthClip 1 / 2 |
| --- | --- | --- |
| FPS | 23.764 / 23.142 | 25.467 / 24.822 |
| Frame ms | 42.080 / 43.212 | 39.266 / 40.287 |
| GPU ms | 33.391 / 34.191 | 30.615 / 31.215 |
| Directional shadows ms | 8.129 / 8.699 | 5.323 / 5.611 |
| Opaque ms | 19.556 / 19.763 | 19.571 / 19.837 |
| First 96 poses, frame ms | 69.134 / 71.853 | 60.724 / 63.341 |

Pooled mean interval 42.646 to 39.777 ms, 23.449 to 25.140 FPS
(+7.2%), p95 77.561 to 68.134, p99 121.838 to 107.161. Zero of
912 candidate intervals reached 16.667 ms. Most of the gain is in
the opening camera travel. Mean GPU fell 33.791 to 30.915 ms,
shadow 8.414 to 5.467, opaque 19.660 to 19.704, combine 4.646 to
4.646, blit 0.819 to 0.817. Even a free shadow pass would leave
the GPU above budget. Runs are sequential, non-interleaved with
the earlier controls. Do not interpret the last decimal as precision.

Guard9 vs Clip9, all 456 poses with supported precise counters and
no dropped queries. Mean shadow input primitives 815,859 to 399,991
(-50.97%), vertex invocations 773,917 to 379,948 (-50.91%).
Both decreased on all 167 shadow updates, never increased. Mean
fragment invocations 561,175 to 561,157, a negligible change.
Shadow samples passing identical for every index. Camera input
primitive counts equal. Suffix 9 excluded from the timing summary.

Executable under D:\KaijuSCGI-Scratch-261226-1615\accounting\build
next to the original game.dat. DepthClip.exe SHA-256
31e48e6a28bc1812746acff8fb88ef53f65596f919e73480c1f150fdc53fbf5c.
Use the saved controller's environment with a fresh output directory,
SCGI_VARIANT=red, SCGI_FULL_SHADOWS=0, KAIJU_STATIC_SPLIT=0,
KAIJU_OPAQUE_DEPTH=1, KAIJU_GPU_STATS=0, SCGI_MODE=off or on,
SCGI_ACTION=capture or measure, SCGI_OUTPUT=absolute fresh path.
Retain D:\KaijuSCGI-Scratch-261226-1615\rad13\{off,on}-{capture,measure}-DepthClip*
and the original control reports there. No deployment to Android.


Independent GI-off review in .cache/scgi/independent-renderer8/clip18.md.
Decoded 648 PNGs across Full, Guard and Clip. Every digest matched.
GPU time decreased in 333 of 334 shadow-active timed intervals across
the two pairs. Per-cascade samples passing identical. Counter caveat
at threshold index 24 in the separate diagnostic. Camera samples
6,780,070 vs 6,780,233 (+163) with equal camera inputs and vertices,
zero cascade or page updates. There is no simultaneous image from
the diagnostic and no established cause. The query classifier groups
the shadow workload under solid, so it cannot quantify the masked
subset. No evidence here certifies all possible motions or drivers.

DepthClip Low capture completed at 20:34:54 UTC. Exact 456/456
against both DepthBound and Full, 316 unique, pose and workload
verified. Ledger SHA-256
33df927f1e0a291530d1b1c86dc0b6743ebaefae6e19c33c4c128e645e84dcb6.
The earlier side-by-side Shared-DepthBound-off-left-Low-right-456.mp4
uses the same pair of raw frame sequences. It is a review encode
at 25 FPS, unrelated to actual rendering throughput. This Low contrast
against DepthBound also includes the Guard restriction. No Low
DepthGuard timing without clipping was collected.


#### Mandatory stop at 20:39 UTC, 2026-12-26

Final Low check finished 20:38:50 UTC. Independently verified by
audit_share in clip18.md. One uncaptured 456-pose run per player.
Integrated Radeon, native 1920x1080, red Shared Low, software BVH.
No dropped samples, equal workload and pose fields.

| Build | Mean ms | FPS | GPU ms | Shadow ms | Nested patch ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Full1 | 458.137 | 2.183 | 422.960 | 8.838 | 362.351 |
| DepthBound1 | 442.025 | 2.262 | 407.019 | 8.345 | 362.961 |
| DepthClip1 | 439.917 | 2.273 | 404.104 | 5.525 | 362.912 |

All 166 Low shadow-active frames had lower shadow time. Low p95 rose
844.342 to 845.726 ms and p99 rose 882.635 to 925.323 vs Bound.
One pair cannot establish repeatability or improved tail latency.

All GI and renderer experiments stopped. No running benchmark jobs.
Owner decision required after #16, #17 and #18. The Radeon prepass
discrepancies were resolved on the tested route, but the phone depth
path failed, the residency shortcut lost image parity and even the
verified reduction in submitted shadows left a 23.11 ms frame-time
gap to 60 FPS. The retained desktop overlays are experiments. Keep
these separate from the default engine and from the Duo build.

Recommended next investigation after approval is to split the 19.70 ms
opaque cost into preliminary depth, masked coverage and final shading
using pass timestamps and the existing program guards. Test equivalent
reductions against DepthClip. Another option is to investigate visibility
synchronization and the 14 residency discrepancies with per-draw identity
and coverage traces. That alone cannot remove a 30.915 ms GPU cost.
A phone-specific depth precision and coverage investigation would be
needed before using the preliminary pass there. Keep GI tuning, patch
reduction work and M7 paused pending direction. No targets changed.


### Opaque profiling, approved 22:09 UTC

Start from verified DepthClip (18 prior renderer interventions and 11
earlier desktop interventions). Native 1920x1080 red Shared route.
Keep image, assets, motion and edits unchanged, compare raw hashes and
uncaptured timings against DepthClip. No phone work. First measure where
the existing two-phase pipeline spends GPU time with nested timestamps
and separate invocation counts, prior to any rendering change.


22:11 UTC. DepthProbe1, bottom timestamp before opaque render pass
and after depth draws. 2.747 ms average vs 19.563 ms opaque total.
The remaining 16.815 ms includes actual shading and pass exit. Opening
96 poses measured 4.265 and 21.613 ms respectively. Separate DepthProbe9
statistics, mean 2,043,676 solid fragment invocations, 93,799 masked
in shade, 238,970 masked in depth. No query drops. Saved probe19.ps1
in .cache/scgi/renderer8/radeon. Baseline instrumentation only.

### Renderer 19, 22:12 UTC

Hypothesis. Even with no shadow map bound to any contributing local
light, the compiled fragment includes another cascade tree plus point
and spot shadows. Prove those branches dead per view at actual draw
time. Only specialize the two matching short-GI programs. Keep legacy
mask iteration, local lights, primary shadow evaluation and materials
unchanged. Fall back on any local shadow, unknown shape or live GI.
Test against DepthClip with exact raw motion comparisons and paired
timings. First intervention since owner approval.


GI-off results 22:16 UTC. Fresh control Clip3 25.233 FPS vs Sun1
26.115, Sun2 26.191 FPS. Mean interval pooled 39.631 to 38.237,
p95 67.576 to 65.824, GPU 30.629 to 29.358, opaque 19.582 to
18.324 ms. 0/912 met 16.667 ms. All 456 image hashes equal, verified
independently by decoding all 432 PNGs across the two captures.
Shader selection counter rose between every observation. Two additional
selections in capture vs timing at 321 and 322, no corresponding image
readback during timings. Digest and settings checks in
.cache/scgi/independent-renderer8/sun19.md. Use sun19.ps1 and
sun19-low.ps1 under .cache/scgi/renderer8/radeon. Reproduce with
tools/scgi-quality/radeon_opaque.py BASE/overlay.json EMIT OUT,
where BASE is DepthClip and EMIT is .cache/scgi/renderer6-src/emit.
Use the same build and run settings as DepthClip. The shader and
guard tests are isolated in the overlay, not deployed to the phone.

### Renderer 20 plan, 22:17 UTC

Second intervention since approval. The GPU and wall-time gap is
still ~8.9 ms. The existing stationary scene shortcut explicitly
rejects this scene's shadows and transparency. Do not cache color
or reuse a game frame. Instead reuse only rigid material visibility
query answers when the exact inputs repeat. This should avoid two
geometry passes and a blocking graphics submission while lighting
and other scene edits continue to be rendered. Demand two matching
independent observations and invalidate on camera, mesh, membership,
model or depth changes. Repeat GPU queries on change. Without their
fence, never evict resident raster images. Include separate camera
travel results and guard against treating still-view savings as
moving FPS. Compare against DepthSun off and Low before retaining.


Before the first #20 GPU run the independent source audit found that
MeshCache.UpdateMeshVertices can replace a buffer's contents without
changing its handle. DepthHistory was a compile-only draft. Added
geometryRevision and topologyRevision before the actual trial and
unit-tested both invalidation cases. Eligibility also checks the
depth key, format, ordered mesh and view state identities, buffer
handles, index and instance counts, stride and exact 64 model bytes
per instance. No shader, light, frame or texture output is cached.
Repeated queries must be available and agree on the binary answers.
Two consecutive false zeros remain a risk. Eviction is skipped on a
hit, with fresh queries on a change of resident count or reserve.
Standalone geometry/visibility and renderer tests passed. Use
tools/scgi-quality/visibility_history.py "$w/DepthSun/overlay.json"
"$w/DepthStable" before the normal build. history20-build.ps1 and
stable20.ps1 saved under .cache/scgi/renderer8/radeon. See
.cache/scgi/independent-renderer8/history20.md.

#19 Low motion. 456/456 images and workload agree relative to DepthClip.
Zero specialized shader selections throughout capture. No independent
performance claim for Low based on a GI-off shader.


#19 Low comparison complete at 22:25 UTC. Clip1 to Sun1 439.917
to 439.569 ms, 2.273 to 2.275 FPS, GPU 404.104 to 404.005 ms.
Opaque 392.858 to 392.762 ms, nested patch 362.912 to 362.904 ms.
p95 845.726 to 850.643 ms. Single runs, no claim of Low improvement.
PrimaryDraws zero during both capture and timing. Sun remains the
latest full quality GI-off reference for the second intervention.


**#20 GI-off verification 22:28 UTC, negative result.** Corrections
to the planning assumption. Camera motion continues during all
360 edit samples, with 13 distinct positions in that section and
105 overall. No three consecutive poses have the same position.
The cache counter remained 46 from index 0 through index 455 in
capture and both measured runs. No steady-state hit. DepthStable
matched all 456 DepthSun hashes. Timed means Stable1 / Sun3 / Stable2
38.267 / 38.240 / 39.346 ms. Pooled Stable 25.769 FPS vs Sun2/3
26.171. No basis to attribute the slower second run entirely to the
check. No reuse benefit. Never use this overlay as the next baseline.
Tools/scgi-quality/radeon_intervals.py accepts paired timing directories.


### Renderer 21 plan, 22:29 UTC

Third intervention after approval. Start from the verified DepthSun
logic, exclude DepthStable. Generate from the unchanged DepthClip
base with radeon_opaque.py --analytic. Hypothesis. The generic PBR
shader still contains optional environment reflection, sky probe,
screen-space response, alternate texel and GI paths even though
this view uses the analytic sky and ordinary image sampling. Compile
the inactive branches out behind runtime checks on the actual UBO,
legacy mask and short descriptor. Preserve original energy, shader
input formats, texture filtering, sun cascades, local light ordering,
material multipliers and color/depth outputs. Test every pose against
DepthSun, check actual variant activation, compare uncaptured timings,
verify that Low takes the full path. Overlay only.


22:30 UTC. Verified --analytic branch against the retained source
digests. Offline glslc -O and spirv-val Vulkan 1.0 passed. DepthSun
two primary-only programs 92,756 / 81,900 bytes, DepthSky 28,136 /
28,720 bytes. DepthSky disassembly shows four material texture sample
instructions and five static shadow gather sites for each, with a kill
only in the masked program. These are instruction sites, not dynamic
operation counts. The original vertex modules, fixed binding layouts and
preliminary pass are unchanged. Existing generator without --analytic
reproduced all DepthSun mapped sources identically. Eligibility tests
passed. Use sky21-build.ps1, sky21.ps1 and the unchanged game.dat.
Hashes under the same accounting/build directory:

- DepthSun.exe 4519d638f3a056b5171ed68454cd5ddca16474267305182c548bd5931409b83b
- DepthStable.exe 37f6365952935504ecf18b2f51b2a4a49f528db38ca349d70f5f1acc3aeeb480
- DepthSky.exe a2a6ae4fd7d25f627460e218a8c71a4595f4d1c059bb56313f1ad319bbbbfadf


#20 Low complete 22:37 UTC. Exact 456 matches vs DepthSun, no reuse
increments in measured frames. Sun to Stable 439.569 to 450.714 ms
(2.275 to 2.219 FPS), GPU 404.005 to 410.493 ms, nested patch
362.904 to 368.901 ms, p95 850.643 to 872.014 ms. One pair, no
attribution of timing fluctuations to the unchanged query count.
Reject Stable for this route. No change to production code.


#21 GI-off timing, 22:41 UTC. Bracketed order Sun4, Sky1, Sky2, Sun5,
two uncaptured runs each. PrimaryDraws observers identical in all
timings, 17,829 to 55,729 selections from index 0 to 455. Every opaque
GPU interval improved in both pairings. Warmup 48, timestamps complete,
456 samples each. Shadow update counts, presentation sizes, lighting,
camera and edits identical, no GI sites. Use radeon_intervals.py on
the four folders in comparison pairs Sun4 Sky1 Sun5 Sky2.

| Pooled 912 per arm | DepthSun | DepthSky |
| --- | ---: | ---: |
| Whole route FPS | 25.678 | 28.489 |
| Frame mean / median ms | 38.945 / 31.304 | 35.102 / 27.533 |
| p95 / p99 ms | 66.822 / 107.011 | 62.330 / 105.998 |
| GPU mean ms | 29.614 | 26.067 |
| Opaque ms | 18.484 | 15.009 |
| Directional shadow ms | 5.375 | 5.337 |
| Combine / blit ms | 4.673 / 0.841 | 4.653 / 0.826 |
| First 96, FPS | 16.381 | 17.789 |
| Last 360, FPS | 30.257 | 33.930 |
| Within 16.667 ms | 0 | 0 |

Treat the speedup as experimental pending image equivalence. GPU
alone still exceeds 16.667 ms by 9.40 ms, with a further ~9.04 ms
difference between measured GPU and total intervals. The latter
includes separate visibility submissions, waits and host work.
Do not assume it all has one cause. The #19 control drifted down
from its earlier 26.153 FPS, so use the contemporaneous pairing.


#### DepthSky rejection on Radeon, 22:43 UTC

Independent review under .cache/scgi/independent-renderer8/sky21.md.
Full raw decode across 648 distinct files in DepthSun, DepthSky and
DepthSky2. The first Sky capture differs at approach indices 0 and 12
by one and two pixels. The second Sky capture differs at 25, 73 and
224. Every changed pixel is black with alpha 255. At each affected
index the other Sky capture matches the control. The same programs
were active in both runs. Shader selection increments at these
indices do not explain the discrepancy. This is intermittent, and
the evidence cannot distinguish a shader change from an existing
timing or resource-lifetime problem. Reject for visual quality.

| Index | Phase | Count | Max channel difference | Pixel bounds (x, y) |
| --- | --- | ---: | ---: | --- |
| 0 | approach | 1 | 29 | 405, 118 |
| 12 | approach | 2 | 169 | 888–889, 536–540 |
| 25 | threshold | 10,971 | 164 | 696–1227, 913–951 |
| 73 | turn | 1 | 5 | 717, 462 |
| 224 | door | 29,934 | 191 | 1489–1919, 339–507 |

Relative to rad13, retain both on-disk examples for pose 224:

- off-capture-DepthSun/576573a00c9745daa7646780e7a14f1d0f4fa28967e47fa68cddd3698b27c381.png
- off-capture-DepthSky2/d042ccdda153f6f46de84f1640293aa29768945e15d95c232a3ebd9db2f126a3.png

DepthSun is the last verified candidate, not a production release.
The single DepthSun capture against DepthClip does not prove immunity
to intermittent failures. Unchanged project validation before and
after all source changes in .cache/scgi/radeon19-{before,after}.json,
byte-identical, 1174 entities, 24 components, 140/140 editable, no
issues. No changed content, artist round trips or new exceptions.
Prior Studio, Stage and Play evidence in ReviewQuality/status.md.
No new Android, RTX or higher-preset checks in this Radeon-only trial.


#### Mandatory stop, 2026-12-26 22:52 UTC

Final #21 Low run exited at 22:51:29 UTC. Independent verification
in sky21.md. All 456 indexed captures matched both DepthSun and
DepthClip, with identical measured workload. Zero specialized draws
in Low. Sun1 to Sky1 439.569 to 443.970 ms per frame (2.275 to
2.252 FPS), GPU 404.006 to 407.776 ms, p95 850.643 to 862.569 ms.
Nested patches 362.904 to 366.529 ms. Single comparison of fallback
paths, no evidence of a Low speedup. The matching Low images do not
exercise the faulty GI-off variant.

Stop ALL work until owner direction. Three interventions since the
22:09 UTC approval, renderer 19 through 21 plus all previous attempts.
Preserve DepthSun, its unchanged game.dat and rad13 captures. No
active player sessions. Milestone 6 remains open, 7 has not begun.
Verified exact route pair at 26.153 FPS off in the initial timed
comparison, 25.678 in the final controls. Even the rejected candidate
does not reach 60 FPS. Do not count shader speed in isolation as a
whole-game result. No changes to targets, device policy or assets.

Recommend matched repeat captures of DepthSun and DepthSky with
per-draw resource identity, visibility and framebuffer/readback
checks at the failing poses. First distinguish missing lighting or
texture data from black output appearing after shading. Keep the
gain only if motion repeats cleanly with the cause addressed.
Alternative after approval is to keep DepthSun and profile the
synchronous visibility submission during moving views for overlap
without relying on stationary inputs. An overlap gain alone would
still leave the measured GPU time above 16.67 ms. Do not run either
investigation until owner direction.


### Intermittent black regions, approved 22:53 UTC

DepthSun and DepthSky hashes confirmed. Native Shared red route unchanged.
Repeat both GI-off baselines. Check whether opaque depth coverage leaves a
surface unshaded, or output is lost later. Preserve the prior control.


### Renderer 22, solid early fragment tests, 22:57 UTC

DepthSun6 matched DepthSun 456/456. DepthSky6 disagreed at 24 alone.
Three black and eight darker pixels, max 20 at x1071–1074 y556–602.
The two large regions in Sky2 have straight edges and span neighboring
surfaces. The new frame 24 mismatch is at the same pose as correct
frame 23. The same selection counts do not prove individual draw IDs.
Both previously verified Sun runs are intact.

DepthEarly is an isolated replay of DepthSky with explicit early
fragment tests on its solid specialized program only. Does the GPU
change in depth and color ordering eliminate the sporadic failures?
The original fixed-function strict LESS, depth writes, biased first
pass, masked discard and all texture and vertex operations are intact.
No shader-side depth output, sample mask or discard in the specialized
solid module. Independent SPIR-V inspection found only the new
execution mode. Test two full passes before measuring. Source, build
and player controller in .cache/scgi/renderer8/radeon/early22.ps1.
Focused tests passed and first capture matches 456/456.


DepthEarly2 failed at index 48, four changed pixels, max 6 at
x1748–1750 y380–381. Identical pose 47 matched. Reject for parity,
even if the error is small. No Low qualification of the rejected build.

### Renderer 23, preserve original GI interface, 22:59 UTC

DepthLink starts from #21 directly. Keep the full shader input interface
and the short descriptor length rewrite used by #19. Retain #21
simplifications for inactive sky, mirror and reflection branches.
Test whether eliminating GI at shader generation is necessary to
reproduce the problem. No depth or vertex code changes. Pre-length
modules 58,432 and 50,236 bytes, one array length per shader. Both
passed Vulkan 1.0 validation and the renderer test filter passed.
Reproduce with link23-build.ps1 and link23.ps1 in the same directory.


DepthEarly1 35.068 ms whole frame, 28.516 FPS, 26.064 GPU and
15.017 ms opaque. 0/456 frames within 16.667 ms. See independent
early22.md. DepthLink failed at 12, 15 black pixels, maximum 4,
different locations than Sky at the same index. Second pass failed
at 41 and 388, 16 and 1 pixels respectively. No Low qualification.

### Renderer 24, keep texture dispatch, prepared 23:02 UTC

Last intervention this approval. DepthSample keeps DepthLink's
lighting and descriptor code while restoring the original material
texel selector instead of hardwiring the ordinary sampler. That
selector reads a draw-uniform buffer before selecting the image.
With the material mirror disabled by the existing view guard this
should produce the same four samples. The masked shader already
sampled images directly and its SPIR-V is identical to DepthLink.
No vertex, depth, per-view, game or content changes.

Run the #21 generator with --analytic --retain gi for DepthLink or
--analytic --retain gi-and-textures for DepthSample. Controller
sample24-build.ps1 recreated every mapped #23 source byte for byte
and checked both shader binaries, isolated the one changed macro,
validated Vulkan 1.0 modules and passed the focused renderer and
SPIR-V tests. Opaque 61,092 bytes and masked 50,236 before the
length rewrite. Repeat GI-off, verify independently. Preserve #19.


DepthLink1 uncaptured 35.560 ms (28.121 FPS), GPU 26.198 ms,
opaque 15.063 ms, p95 65.418, 0/456 in budget. The separate #24
build finished close to the start of the timing player. Do not
overinterpret one run.
No change in the independent pre/post saved project validation
(radeon22-before.json and radeon22-after.json). Both 1,174 entities,
24 components, 140/140 editable materials, zero issues. No authored
asset or component change. Existing Studio, Stage and Play evidence
in ReviewQuality/status.md. No new exceptions or artist round trips.

Saved executables in the same scratch accounting/build folder

- DepthEarly.exe eb4c74f44af4120944b096ddf632a179655961c4820163210087a484e6ba1163
- DepthLink.exe 72ad5751418187062269ab2748beb0e64ca14ee1edf113ee2c839c4d68adfc47
- DepthSample.exe 4167502fbf18a359218dfc34eef69adf980531a229f8e400b328fea5676dedd6

Use sample24.ps1 for the fresh paired time, two motion passes and
Low fallback checks only on full GI-off parity. The UTC guards are
specific to this approval. Do not launch another intervention.


DepthLink3 disagreed at 12 only. One changed pixel at (1131,578),
RGB (44,36,29) to black, outside the changed region in the first
replay at the same camera. All three runs failed, with the same
non-time fields as Sun6 including cumulative program selections.
Separate review in link23.md. No evidence for an isolated
vertex-to-fragment interface failure.

Final #24 verification began at 23:04:36 UTC. Paired timings
DepthSun7 vs DepthSample1 with no image readback. Two complete
GI-off captures, Low contingent on both matching. Local logs in
rad13. Original archive SHA-256 rechecked before launch.


#### Final timing and failed parity gate

One uncaptured pair on AMD Radeon(TM) Graphics driver 8388939,
1920×1080 native Shared red GI off, 48 warmup and 456 timed samples,
no drops. Controllers verified identical route, active settings,
light and scene changes, pass order, shadow work and zero GI sites.
The shader group counter matched at every index (17,829 to 55,729).
All 456 opaque intervals improved, 444 GPU intervals and 393 total
frame intervals improved. No interval met 16.667 ms on either run.
Shadow sum includes all three light_offscreen passes. Time outside
GPU timestamps is a residual, not attributed to a single wait.

| Measure | Sun7 control | Sample1 rejected |
| --- | ---: | ---: |
| FPS | 25.133 | 26.901 |
| Frame mean ms | 39.788 | 37.173 |
| Median ms | 32.720 | 28.769 |
| p95 ms | 66.267 | 66.020 |
| GPU mean ms | 30.065 | 27.405 |
| GPU minimum ms | 20.712 | 17.829 |
| Opaque ms | 18.778 | 15.592 |
| Shadow ms | 5.388 | 5.664 |
| Combine ms | 4.755 | 4.950 |
| Blit ms | 0.875 | 0.940 |
| Outside GPU timestamps ms | 9.723 | 9.768 |
| Opening 96 FPS | 16.658 | 16.489 |
| Last 360 FPS | 29.079 | 32.348 |

First pass already failed at index 25, 328 pixels, peak channel
change 27, x866–950 y402–528. Earlier Sky2 at 25 changed 10,971
pixels at y913–951, completely disjoint. No new interventions.
The issued verification batch skips Low if either replay fails.


### Mandatory stop at 23:08 UTC on 2026-12-26

Independent verification in .cache/scgi/independent-renderer8/sample24.md.
The first full replay had 527 changed pixels, all opaque black, at
25 (328), 99 (30) and 112 (169), max channel error 231. The repeat
had 41 black pixels at 5 and 24. No common failing index. Identical
draw counts do not prove the same geometry or descriptor contents.
The apparent 6.57% reduction in total frame time is disqualified.
Both comparisons completed. Controller exited, skipped Low, all
players and independent review stopped. No new checks on Duo or RTX.

Owner approval at 22:53 UTC covered attempts 22–24. All three failed
the same intermittent black output problem. Stop all GI and renderer
work and await owner direction. Retain 24 renderer attempts plus
11 prior desktop attempts. M6 open, M7 not started. No changes to
milestones, targets, device safeguards, scene or visual requirements.
Latest evidence at 23:08 UTC. Preserve the working DepthSun.exe and
adjacent unchanged game.dat, rad13/off-capture-DepthSun, Sun6 repeat,
and rad13/on-capture-DepthSun. Two successful off sequences do not
guarantee immunity to an intermittent defect.

Recommendation after approval is to capture synchronized opaque
HDR color/alpha, depth and position flags before composition with
per-draw mesh, instance and descriptor generations for affected poses.
Distinguish unshaded depth, occupied black output and loss during
composition before another optimization. Alternative is to keep #19
and profile the synchronous visibility path separately. Its potential
savings alone cannot meet 16.667 ms given the measured GPU duration.
No actions on either alternative until owner direction.


### Owner redirect 2026-12-26 23:33 UTC, M6 renderer architecture

Park shader and black-region work. No new shader tests. Preserve DepthSun
and the unchanged archive, SHA-256 rechecked. Off/Low ledgers remain
87294158… and 33df927f…. Target remains 60 FPS native Shared red,
GI disabled on integrated Radeon with full motion, edits, lighting and
quality. No new phone use. Project validation radeon25-before.json
passed. 24 renderer and 11 prior desktop attempts retained. Parallel
independent pass, mobile and synchronization reviews. No concurrent
hardware runs. Prior 9.72 ms residual had no assigned cause.

DepthTiming compared to depth baseline Sun8. Diagnostic only, no
intended rendering change. CPU timestamps split record time including
visibility submission, fence, result read, raster image setup and
descriptors. Use bottom-of-pipe graphics timestamps before query reset
and after query rasterization on the auxiliary submission. Keep main
timestamps and their original duration separate. Compare adjacent
submissions in the same queue clock, including overlap. Timings in
rad13/off-measure-DepthTiming1,2. Script timeline25.ps1 under
.cache/scgi/renderer8/radeon. The first script preparation stopped on
a duplicate source marker before building and was corrected.

### Renderer 25, positive visibility retention

Hypothesis at 23:37 UTC. Reduce the duplicate visibility draw stream.
Continue filling current-view depth with all eligible groups and query
all groups that could be excluded. Accept fresh positives conservatively
for up to three more view epochs. Retest positives every fourth epoch,
with the existing single-zero grace before exclusion. Never reuse a
negative result or skip the query fence. No modification to shader,
depth, motion or scene. Check work counts, current-query timing,
matched GI-off images and uninstrumented intervals before Low.


#### Critical path trace, 23:37 UTC

Measured across 455 adjacent pairs per run (exclude 0 for the prior
GPU retire point). DepthTiming1 and DepthTiming2 both recorded 18
texture setups in seven samples, indices 37,79,81,82,84,89,91.
The previous RTX-based prediction included index 86 as well.
The actual Radeon trace supersedes that prediction. The first
and second timing runs differed substantially in host load and GPU
speed. DepthSun8 between them had a 41.011 ms mean. Do not ascribe
a speedup to instrumentation. A bottom timestamp before the visibility
pass can itself influence scheduling.

| Mean ms | Timing1 | Timing2 |
| --- | ---: | ---: |
| Adjacent game intervals | 43.801 | 36.533 |
| Prior main GPU span | 31.418 | 28.431 |
| Prior main end to visibility begin, queue | 0.375 | 0.123 |
| Auxiliary visibility GPU span | 7.222 | 6.210 |
| Visibility end to main begin, queue | 4.784 | 1.768 |
| CPU Record including waits | 37.178 | 34.632 |
| Visibility fence through command recycle | 29.673 | 31.438 |
| CPU visibility command recording | 0.374 | 0.209 |
| CPU visibility submission incl command end | 0.045 | 0.015 |
| Query results and compaction | 0.020 | 0.008 |
| Raster setup including sync upload, all | 1.675 | 1.026 |
| Raster setup, seven affected frames | 108.891 | 66.679 |
| Main submission | 0.079 | 0.029 |
| Present | 0.395 | 0.153 |

Three queue intervals plus prior GPU span account for the average
frame interval to within 0.01 ms. CPU rows overlap the GPU and are
not additive. The visibility queue is already occupied until near
the prior main end. Simply recording the query earlier cannot remove
the GPU's actual work. No guarantee a shorter host wait improves FPS.
In the final 360 samples of Timing2, 24.979 ms prior GPU, 0.113 ms
to visibility start, 5.102 ms visibility, 0.601 ms to main start.
There are zero texture setups in this section. See independent
[pass review](RADEON_PASS_REVIEW.md) and [mobile review](MOBILE_STALL_REVIEW.md).


DepthKeep first pass exact (456/456), second mismatched from index
0. Reject the candidate and leave the shader investigation parked.
Identical #19 shader binaries do not ensure consistent images when
draw selection or execution changes. Pooled Sun9 / Sun10 vs Keep1 /
Keep2 means 41.861 to 39.331 ms (23.889 to 25.425 FPS), p95 69.710
to 68.497, GPU 30.893 to 31.057, opaque 19.299 to 19.335. Both
timing pairs improved but the differences were 0.369 and 4.691 ms.
0/912 within budget. Different host load, more groups drawn, no
claim of a shippable improvement. No Low qualification. Reproduction
in keep25.ps1 and tools/scgi-quality/radeon_visibility.py --keep,
with a byte-for-byte match on the regenerated mapped sources.


#### #25 verification and #26 design, 23:44 UTC

DepthKeep2 differed at 0,4,23,233. 2,620 pixels including 2,592 black.
See independent-renderer8/keep25.md. Retain #19 unchanged.
Geometry counters in separate off-measure-DepthVisBase and
DepthVisKeep pairs. No concurrent GPU measurements. Same original
archive, depth program, source position arithmetic and precision.

#26 tests vertex fetch on both phases of original material visibility.
No #25 retention, no changed occluders, samples, shader or draw order.
Prepack an XYZ-only tail on immutable streamed meshes in the existing
upload, after the regular vertices and any GI suffix. Use original
indices and identical FP32 position bits. Keep the ordinary layout as
fallback for in-place updates or failed allocation. Check exact shader
binding, counters, timing, motion, Low fallback and invalidation.


The paired instrumented probes measured 71,376 queries and 272,180,986
triangles across two visibility phases for the original, vs 47,543
queries and 207,816,696 triangles for Keep. Auxiliary GPU spans
6.512/6.928 ms vs 5.024/5.412. The timing delta includes 17 instead
of 18 raster setups, with slightly fewer groups excluded. The rejected
experiment localizes about 1.5 ms to the avoided second-phase work.

The session interrupted Sun8 capture at 436/456. Exclude this partial
capture. Sun9 complete recheck vs Sun6 exact on 456/456, with two
extra group selections at 243/244 not affecting the image. The initial
profiling overlay referenced a phase index outside its loop. Fixed the
profiling variable before use. Final #26 players DepthXYZ and
DepthVisPacked. Reproduce with radeon_visibility.py --compact and
--compact --trace respectively over the same DepthSun/overlay.json.
Focused renderer tests including staging, signed coordinate handling,
neighboring GI suffix and in-place update invalidation passed.


#26 first full replay failed at 24 and 48, 89 changed pixels, despite
matching Sun6 group counts. Reject. Do not investigate shader or
black-region cause under the architecture redirect. No Low promotion.

### Renderer 27, desktop immutable raster sources

Final intervention after the 23:33 UTC direction. Return to the exact
DepthSun source. Both exploratory visibility changes are off. Target
the measured demand-time texture setup spikes with a bounded opt-in
host cache. Retain original RGBA bytes of immutable PNGs after their
first decode. Avoid reading and decoding those same images on the
render thread for first raster use and subsequent reuploads. Do not
change the 256 MiB GPU raster reserve, visibility, GPU allocations,
filter, precision or shader code. Desktop diagnostic budget 1024 MiB,
zero by default, no mobile opt-in. Report actual bytes and hits,
matched motion and uncaptured intervals separately. Require clean
repeats before Low. Do not infer any benefit on mobile.


#### Go cache instruction, 2026-12-27 00:01 UTC

Owner explicitly requires R:\Temp\gocache. Before cleaning and after,
go env GOCACHE returned R:\Temp\gocache. Ran go clean -cache
after the #27 builds ended. R: free 16,649,326,592 bytes. Keep the
configured R: build cache. When full, run go clean -cache, never move
the cache. Removed local build-cache redirects from this run's scripts
for #25–27. Older controller copies are historical records and must
not be used with their old cache overrides. The existing build products
and captures remain in the original scratch folders.


#### #26 timing evidence and #27 gate

DepthXYZ2 matched 456/456 including all poses changed in XYZ1. Reject
for the first run. Independent review in independent-renderer8/xyz26.md.
Pooled Sun11/12 and XYZ1/2 uninstrumented 39.055 to 35.728 ms, 25.605
to 27.989 FPS. Paired gains 3.160 and 3.494 ms, p95 66.814 to 62.872.
Main GPU 29.576 to 29.271, opaque 18.467 to 18.375. Zero intervals
within budget. Geometry traces VisBase3 and VisPacked1 both 71,376
queries with 136,090,493 triangles per phase. All used the XYZ tail
in Packed. Mean over 456 visibility GPU probes 6.899 to 3.991 ms,
down 42.2%. Main GPU 29.413 to 29.387 ms. This identifies vertex
fetch layout as a useful lever. No physical bandwidth counters.
Use tools/scgi-quality/radeon_queue_report.py with the two report
folders for adjacent means (455 intervals) and full geometry counts.
The one-frame sample difference accounts for small differences
from the full 456 visibility means in the independent report.

#27 source27-build.ps1 generated DepthSource over DepthSun and
DepthVisSource over DepthVisBase. tools/scgi-quality/radeon_decoded.py
adds the game opt-in and counters with the measured interval ending
before the drain. Image allocation, queries and raster filtering
unchanged. Both focused test filters passed. source27.ps1 began
00:02:59 UTC. Already mismatched at 2 and 41. No Low qualification,
no further interventions. The attempted final validation used the
remaining kaijuengine.com.exe after kaiju-scgi-quality.exe became
unavailable. It timed out before producing JSON. The pre-check passed
1,174 entities, 24 components, 140/140 editable, no issues. No saved
content changes, no new artist round trips or exceptions. Retain
prior Studio and Play evidence. The final validation remains unverified.


#### Final #27 verification and mandatory consultation, 00:10 UTC

Source vs Sun9 mismatches in 12/456 and 9/456 images, 7,431 and
20,976 pixels respectively on disjoint frames. Independent review
in .cache/scgi/independent-renderer8/decode27.md. Reject both.
Measured GPU allocations still follow the original visibility path.
748 MiB cumulative host source capacity, 18 hits, zero misses after
warmup. Sampled peak working sets 1891/1979 MiB controls and
2659/2674 MiB Source. No change to the R: Go toolchain cache.

Sun13/14 vs Source1/2, matched timings, 912 intervals per arm.
Mean 39.313 to 40.542 ms, 25.437 to 24.666 FPS, p95 67.839 to
70.942, p99 114.910 to 88.107. All 14 setup-bearing intervals
improved from a mean 128.997 to 80.940 ms. Other 898 intervals
37.915 to 39.913. Host Between rose by 1.478 ms, greater than the
1.229 ms total regression. No evidence for sustained acceleration.
Do not attribute the whole slowdown to admission. Separate queue
probe Base4 vs Source1 at the same seven setup indices, 18 setups
each, average 141.158 vs 23.586 ms CPU image setup. Base4's other
timings drifted heavily, so use the uninstrumented ABBA above for
end-to-end conclusions. No 16.667 ms successes.

Preserve D:/KaijuSCGI-Scratch-261226-1615/accounting/build/DepthSun.exe,
game.dat and rad13/off-capture-DepthSun, off-capture-DepthSun6,
off-capture-DepthSun9, on-capture-DepthSun. Unchanged build and
archive digests confirmed. DepthXYZ.exe SHA-256
f9a65dcc32eb3c5da3138e3d384ad6dcaacec818d39f7528972c3b87562c820a,
DepthSource.exe 9ae0a4fec6e7537547e1a185478813c4bb0649142d11883ba06028a653b8e734.
All players and reviews exited. Failed controls not promoted. No new
Duo, Low or RTX runs, no shader changes. M6 stays open, M7 not begun.

Stop all GI and renderer work until owner direction. Three distinct
interventions since 23:33 UTC, 27 renderer attempts plus 11 earlier
desktop. Last progress 00:10 UTC. The unmodified shader in all three
experiments means the previous shader specialization is not required
for the failure. The actual cause is unknown. Recommend approval to
trace per-draw resource generations, fences and current visibility
against stored color, depth and occupancy on #19 and #26. Recover
the measured 2.9 ms geometry gain only after repeat motion parity.
Alternative with artifact investigation parked is to retain #19
and evaluate unused attachment writes and composition on a separately
gated renderer path. Even total removal of the visibility pass would
leave roughly 29–30 ms main GPU time vs 16.67 ms. Reducing actual
opaque, shadow and composition cost is necessary. No changes to
quality, deadlines, safeguards or roadmap targets.

### Owner release after 27 and control diagnosis, 2026-12-27 UTC

00:27. Owner resumed M6, including synchronization, lifetime and visual
discrepancies. Retain all 27 renderer and 11 desktop attempts. Outgoing
thread completed 1d2433702, then 42498a923 checkpointed the planning
files with the old CURRENT verified identical to the archive. Lead owns
all launches and the combined three-attempt / one-hour stop. No phone
activity, shader tuning, game edits or changes to quality or targets.
Verified both #19 hashes and #26 per the plan. R: 14 GiB free, C: 74,
D: 102. Use R:\Temp\kaijuoss\gi-261227-0028 as scratch, one capture
at a time, allow 4 GiB for builds, working copies and captures initially.
Build validator from src with CGO_ENABLED=0 and
go build -tags=debug,editor,filedrop,rawsrc -o "$s/kaiju.exe" ./
then validate --project .cache/scgi/QualityShared from root. Passed
00:29 with 1174 entities, 24 components, 140/140 editable, zero issues.

00:29. Repeat the original #19 unchanged per RENDERER_PLAN with
SCGI_OUTPUT=$s/SunA then SunB. Expected all 456 identical to Sun9.
00:30 SunA already differs on 1/2/5, 88/4/2 pixels turned black.
This rules out the #26 geometry change as a necessary cause. Investigate
the control first. Diagnostic #28 (first hypothesis since release)
tests whether black pixels are missing opaque coverage. Expect clear
depth and missing occupancy at the changed pixels if correct. Record
color and alpha, depth, position, post-transparent color and final
pixels on the same frame with visibility and draw identities. Sensor
barriers could suppress the fault. Use separate uninstrumented replays,
no timing claims from captures. Keep #19 and all prior rejections.

#### Control and first attachment evidence

SunA and SunB completed. Independent offline verification reproduced
the raw hashes from decoded mismatches. Native Radeon driver 8388939,
48 warmup, depth counter 50–505, 456 red GI-off samples, no GI activity.
All 1,634 differences are to black, alpha unchanged. SunA 1/2/5/267/
361/436/440 lost 88/4/2/61/243/1194/8 pixels. SunB 21/72/261 lost
3/17/14. Neither set overlaps. Both draw deltas match each other,
one fewer at 243/244 than Sun9 with no visual difference there.
SunA 436 and 440 should have the same image, but errors occur on
opposite sides. The historical parity evidence remains valid for the
recorded runs only. No new clean control. Do not advance #26.

00:36–00:38. TraceA caught frames 100, 202 and 214 with all 131
changed pixels already at zero RGBA and zero position including W,
despite nonclear depth 0.9444–0.9652. In each frame these are the
only pixels with depth below 1 and no occupancy. Same zeros after
transparency. This narrows the fault to opaque coverage, with depth
written but no final material. No evidence here of a composition loss
or a shaded surface with black texture. TraceA 23/24, 47/48 and
71/72 matched in all four stored planes despite query spikes.

Separately, independent geometry and timeline reviews traced the spikes
to a shared camera/shadow visibility map in draw_instance.go. A shadow
variant using the same ShaderDataBase publishes a nil-culler result,
which a camera with unchanged frustum can reuse. Both prior traces hit
778 groups at 24, 48, 72. Preserve public nil-culler behavior in any
future fix. This is not an established cause of the image defect.
Independent pass review estimates up to 49.77 MB logical traffic per
full coverage saved by an occupancy-only path when no position or
normal consumer exists. No bandwidth measurement or new pipeline.
Mobile review of renderer14 off found even the minimum opaque interval
58.839 ms. Keep Android depth disabled and renderer3 restored.

#### #29 explicit opaque depth ordering

00:43. #28 found a distinct missing-coverage signature. At 100, 202 and
214 the failed TraceA depth is *closer* than occupied TraceB throughout,
contrary to merely leaving the positive bias on the correct surface.
TraceA has no divergent phase lists, CPU-to-mapped payload differences
or stale traced bindings. Test depth ordering on untouched #19. Insert
an early/late depth-write to early/late depth-read/write by-region barrier
and its subpass self-dependency between prepass and shading. Both draw
orders, original depth tests, all shaders, masking and scene unchanged.
This probes driver phase ordering, not a claim that ordinary ordered
depth tests require a barrier. Expect no holes if the dependency suffices.
Require two full uninstrumented captures exact against Sun9, paired
diagnostics and independent review before considering any promotion.
Second hypothesis since release. No changes to the official control.

00:45. OrderA has mismatches at 5, 185 and 298 already. Reject. The
dependency alone is insufficient. In #28 independent verification
confirmed 822/868 opaque holes in TraceA/B with 802/867 visible final
changes. Of 834 paired holes 832 had nearer depth, two equal, none
farther. TraceB 253 has a spur reaching depth 0.0753 at x1012 y531
amid adjacent depths around 0.9386. Some shapes extend toward the
screen center. A spurious primitive could explain these results.
Neither erroneous vertex data nor its source is proven.

#### #30 expanded prepass geometry

00:46. Third and final hypothesis since release. Test whether indexed
fetch or post-transform vertex reuse in the depth-only phase is necessary
for the defect. Return to #19 without #29. Expand immutable index
sequences at upload by copying complete already-packed vertex records
in original primitive order. Draw those records linearly in phase one
only. Keep indexed shading, private visibility, shadows, shaders, depth
bias, camera and content unchanged. Reject missing coverage or any
unexplained difference. Count expanded and fallback submissions and
additional bytes. This high-memory diagnostic is desktop-only. Stop on
failure, preserve evidence and await owner direction.

#### Reproduce the post-27 diagnostics

Under D:\KaijuSCGI-Evidence-261227-0028 retain pre.json, post.json,
diagnostic executables, overlay sources and maps, reports and full
indexed hashes. Matching final images are deduplicated against Sun9.
Differing PNGs, binding traces, raw planes from differing poses and
planes-audit.txt are retained. Map paths refer to volatile scratch.
Regenerate from the preserved DepthSun overlay and the checkout.
Use a new directory under KAIJU_ENGINE_CACHE for each run, keep the
configured R:\Temp\gocache, use CGO_ENABLED=0 and check free space.
The commands below are a reproduction record, not authorization.

```powershell
$d='D:\KaijuSCGI-Scratch-261226-1615'
$e='D:\KaijuSCGI-Evidence-261227-0028'
$w="$d/rad13"
$a="$d/accounting/build"
$p="$PWD/.cache/scgi/QualityShared"
$s=Join-Path $env:KAIJU_ENGINE_CACHE ("gi-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $s
$env:GOTMPDIR=$s
$env:TEMP=$s
$env:TMP=$s
$env:CGO_ENABLED='0'
$env:PYTHONPATH="$d/accounting/deps"
$env:SCGI_REFERENCE="$w/off-capture-DepthSun9"
python -B tools/scgi-quality/radeon_probe_report.py $env:SCGI_REFERENCE "$e/SunA" "$e/SunB" "$e/TraceA" "$e/TraceB"
python -B tools/scgi-quality/radeon_probe_report.py $env:SCGI_REFERENCE "$e/OrderA" "$e/OrderB"
# Choose one generator and a fresh name each time
$name='PlanesB'
python -B tools/scgi-quality/radeon_planes.py "$w/DepthSun/overlay.json" "$s/$name"
# For DepthOrder use radeon_depth_order.py, for DepthLinear use radeon_linear.py
Push-Location "$p/src"
go build "-overlay=$s/$name/overlay.json" -o "$s/$name.exe" .
Pop-Location
Push-Location src
go test "-overlay=$s/$name/overlay.json" -count=1 -run 'LinearDepth|Visibility|PrimaryShadow|ShadowDirect|OpaqueDepth|SurfacePipelineSharing|RasterImageReserve|CullingIsPerRenderView' ./rendering
Pop-Location
```

Run one player at a time with the environment, storage and hash checks
from [the plan](RENDERER_PLAN.md#reproduce-the-control). Copy verified
game.dat adjacent to scratch executables, keep working directory $a,
SCGI_ACTION=capture, SCGI_MODE=off, SCGI_OUTPUT a new absolute path.
For TraceA use PlanesA with default staging. For TraceB only set
SCGI_CACHED_READBACK=1 and SCGI_PAIRED to TraceA. The second diagnostic
uses host cached coherent staging and retains raw counterparts. This
changes host timing. It does not establish performance. The copy after
opaque restores image layouts before transparency. The synchronous
screenshot retires the copies before host access. D32 depth aspect
only, planes 0–3 are RGBA16F, position/flags RGBA32F, depth and
post-transparent RGBA16F. All 456 plane hashes are retained per run.

#28 paired audit at 00:44. TraceA 100/202/214/304/399/417 and TraceB
72/138/157/166/253/268/274/320/376/452 differ from Sun9. Those exact
16 indices differed in every plane between the traces. Per run 71,376
queries, 456 observed query completions, 76,526 depth and shading
draws, 147,902 payload checks, 38,263 sets including 37,499 reuses.
No unavailable queries, differing logical decisions, mismatched mapped
instance CRCs, phase list differences or traced stale descriptors.
Independent review confirmed the paired depth result above. These
records cannot prove GPU vertex fetch or identify a prepass primitive.
Control variation preempted further #26 tests. Keep it rejected.

#29 independent review. OrderA lost 2,977 pixels on 5/185/298,
OrderB 1,194 on 2/23/25/290/326/344/404. All became black. Native
Radeon, depth frames 50–505 and GI off verified. No timing or Low
qualification. #28–30 focused renderer tests passed with their overlays.
Both saved-project checks passed with identical counts, no authored
changes and no new Studio, inspector or Play round trips. Verified
the preserved DepthSun and game.dat hashes again before #30.

#### Mandatory consultation after 30, 2026-12-27 00:51 UTC

**Stop all GI and renderer work.** Three distinct hypotheses since the
owner released #27. Retain 30 renderer entries and 11 previous desktop
attempts. Last narrowing at 00:44 with paired attachments. All players
and reviews exited. No promotion. No new Low, Duo, RTX or timing runs.
No measured progress toward the 60 FPS target in this diagnostic series.

#30 LinearA on integrated Radeon 8388939, same native red route. Depth
counter 50–505. Linear draw counter 18,108 to 56,008, positive increments
every measured frame, no indexed fallback among ordinary direct prepass
draws. 341,767,188 bytes of expanded uploads, not live residency. LinearA
lost three pixels at 4 and one at 379, all black with unchanged alpha.
Raw ledger SHA-256 f765e92e08013a2661c1a2b7ffc5fac60dd18016677cec199cc53c0126ff8d42.
Rejected on the first full comparison. No second run or independent
post-run check after the stop. Independent review covered #30 source
before launch. The probes do not cover indirect or specialized draws.
This does not establish a smaller failure rate. The indexed prepass
alone cannot explain the observed discrepancy.

Persistent evidence above totals 2,278,847,976 bytes. See LinearA-audit.txt
and LinearA/report.json. Use radeon_probe_report.py with Sun9 and LinearA
as above. The diagnostic executables use the original game.dat. The
retained maps describe the original build paths, regenerate them before
building. The runnable #19 and its archive remain at the original paths.

**Decision for the owner.** Recommend isolating prepass output in a
separate depth store and comparing it with an independent ordinary
opaque pass on identical poses. Record the winning draw or primitive
where depth exists without a surface. This would distinguish spurious
prepass coverage from lost shading, at diagnostic bandwidth cost.
Alternatively keep #19 frozen and establish a fresh single-pass control
without prepass acceleration, accepting a slower diagnostic baseline.
No shader change, threshold relaxation or further experiment authorized
by this note. Wait for the owner.
