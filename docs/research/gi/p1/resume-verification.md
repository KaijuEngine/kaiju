# Independent Gallery replay from dd381ee5d

**Both short RTX 4080 SUPER tours and idle trials pass their host timing screens. A first door opening still stalls.** The [R2 diagnostic](#r2-diagnostic-and-desktop-replay) removes the one-code blackout residual and preserves all 1,028 off and combined images. Both [Duo 2 idle tests](#surface-duo-2-idle-replay) failed before timing.

I verified the coordinator's saved game outputs independently of the renderer changes. The [desktop archive](resume-desktop.zip) includes the manifest, 42 timing CSVs and logs, capture logs, 1,542 PNG digests, image counts and both timing summaries. All 97 entries matched their source bytes. SHA-256 of the archive is `c0eef9f4509578bd07edaa0caf244339fefbb34e7abd5aef62f7c68f2da9aa7b`.

## R1 build and controls

Afterlight R1 used Go 1.27.0 on Windows amd64, the embedded SDK and surfacegi release tag. The desktop GPU reported 64 valid timestamp bits and a 1 ns period. Driver 621.47. Window and raster were both 1280 × 720. The new [editable Gallery](../../../../tools/gi-production/PLAY.md#optional-moving-partition) reported 25 entities, five components, five editable materials of five and no disk validation issues. The manifest records their IDs and file digests. This review did not exercise the inspector.

| Artifact | SHA-256 |
| --- | --- |
| game.exe | `84a863e023bbec3e2f5211a00cda1aafe60aa6b62a5dba5972c19f190c116ced` |
| game.dat | `0013e33a897ade24649c28a8efac58b017796020921788108b88cc4c546f476f` |
| Embedded SDK tree | `d174a485b457d2cd6192a1a8a2deb937bd031bd2d987aec07cc582338e4ca0d4` |

These hashes identify local files supplied with the launch record. Individual CSVs do not contain binary identities. The SDK's opening scan and game surface configuration match the dd381ee5d blobs. This release predates the [indexed opening scan](visibility-resume.md). I separately verified that report's candidate executable and Gallery input digests and reran TestGalleryColdConstruction. The serial and four-processor results matched, including 10,048 sealed and 10,616 open donors and 199,296 RGB vectors. That test does not time a game frame.

## Pictures

I decoded the untimed opaque PNGs in order. The [checker](../../../../tools/gi-production/verify/gallery_replay.py) compares the largest absolute RGB difference per pixel. Its exact-black screen fails even a single nonzero channel. The [previous door digests](door-final-digests.txt) establish byte identity only for matching files. The earlier executable and full PNGs were unavailable locally.

* Door 010–160, orders16. Each of 71 sealed pairs matched pixel for pixel. All 65,433,600 sealed indirect samples were black. Each of 80 open frames had 910,445 positive indirect pixels and 910,142 changed composite pixels, 910,140 above one code. Red increased at all 25,200 matte control pixels. The metal foot stayed black in indirect-only. Every pose was stable in all three streams, including the returns at 081 and 121. Every indirect PNG matched its previous digest. No off or shared PNG did. The identical aggregate response counts cannot establish historical composite pixel parity.
* Tour 010–372, temporal16. Every one of 327 lit frames changed at least 826,057 composite pixels by more than one code. At frames 027, 110, 148 and 310 all 92,571 plinth samples responded. Of 51,746 metal samples, 30 changed by one code and all were black in indirect-only. Frames 370–372 matched 010–012 exactly in each stream. The [previous review](current16-verification.md) used the same masks.
* Blackout 325–360. All 33,177,600 composite pixels matched off, including the red panel silhouette. The indirect-only arm had 8,367,935 nonblack pixels, every one at most one code. This exactly repeats the earlier count. The ordinary [camera shader](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/camera_scene.glsl) adds scattering after the isolated diffuse term. The residual requires an isolation check before attributing it to transport.

In sampled transition frames the box and walls change from gray to warm on 041. A thin seam appears beside the raised partition. At 148 the warm floor and plinth surround a blue monolith with a bright highlight. The recess and the bench foot remain distinguishable in the isolated view. Camera rotation exposes a large orange wall by 214. Warmth disappears by 325 and returns at 361. Stair-stepping along the plinth and panel silhouettes and weak contact shading remain visible. Frame-by-frame controls and sampled visual review cannot establish equivalence to a full linear reference or real-time playback quality.

## Interval checks

Each [measurement](../../../../tools/gi-production/gameplay/bench.go) includes 32 warmup updates and 120 host intervals. The 5,040 records had ticks 34–153, GPU sequences 33–152, matching elapsed sums, valid GPU and opaque intervals, zero drops and zero pacing. Sampled receiver logs showed the expected mode, sampler and updates with no skips or fallback. I paired by trial, arm occurrence and tick, subtracting before computing nearest-rank percentiles. All 450 statistics matched the runner summary. The same checker reproduced the [previous timing archive](door-verification.md#final-timing), including the 203.425533 ms mean first-lift penalty on the other PC.

| Paired host increments in ms | Pairs | Mean | Median | P95 | P99 | Max | Trial means |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Idle frozen | 720 | 0.0246 | 0.0282 | 0.1266 | 0.3160 | 0.4121 | 0.0208, 0.0225, 0.0304 |
| Idle shared | 720 | 0.0264 | 0.0278 | 0.1485 | 0.3629 | 2.2897 | 0.0206, 0.0331, 0.0256 |
| Tour frozen | 720 | 0.1343 | 0.0292 | 0.1410 | 0.3742 | 77.8772 | 0.0313, 0.0183, 0.3534 |
| Tour shared | 720 | 0.6797 | 0.6621 | 0.8973 | 1.1567 | 1.4186 | 0.6623, 0.7009, 0.6761 |
| Door shared | 360 | 1.2424 | 0.0115 | 0.3762 | 1.4789 | 148.3469 | 1.2253, 1.2372, 1.2648 |

Tour off and shared averaged 0.280557 and 0.960295 ms. The frozen trial 2 slot 4 at tick 61 took 78.3343 ms with a 0.265888 ms GPU sample. Attribution is unknown and the interval remains included. The short tour ends before blackout and the full turn. This is a throughput screen, with no sustained, scanout or mobile verdict.

Door opening at host interval 43 added 145.627633 ms on average. Recording at 42 cost 143.3804–148.3172 ms in the three shared runs. GPU samples at interval 43 were below 0.30 ms. The capture transition at 041, recording and host timings have different offsets. Closing at 83 and reopening at 123 added 1.084133 and 0.848733 ms. P99 hides every first opening. The returned pose reported 17,605,748 CPU and 997,248 GPU bytes. Scratch and retirement peaks remain unmeasured. The [acceptance](../ACCEPTANCE.md) mean still fails. Replacing the whole solver for a new pose remains the main obstacle here.

## R2 diagnostic and desktop replay

The [R2 archive](resume-diagnostics.zip) contains the second set of desktop timing records, image evidence, manifest and the two separate mobile pixel trials below. All 101 entries matched the supplied evidence. SHA-256 is `32295e16d2d755fe9d35c9d8e03c1ceaf2eec45adf7520e0f1f9af1c9cd6e3ef`.

| Artifact | SHA-256 |
| --- | --- |
| game.exe | `ba85ac92212eb90a52c133bb2212f4be9f414091e676dac625f5a8c7c51e21b3` |
| game.dat | `c690be50cdb1d031ed3fb11ce3e6927b3cf179b0bf10433b49794b9af39d7418` |
| Embedded SDK tree | `9451d44b05bb952bac998fde89f87bc51fa9617b66ea668399df041764f12d49` |

The [isolated view](../../../../src/rendering/surface_gi_vulkan.go) suppresses aerial extinction, fog and shafts on successful diagnostic publication. The release also incorporates the opening index and [texture lifetime work](texture-lifetime.md). All 1,028 off and shared RGBA frames matched R1 across both routes. The 36 blackout and 71 sealed isolated frames are now exact black. The lit counts and masks above still pass, with 910,445 positive pixels in every open door frame. Both builds report five editable materials of five.

In the open isolated view, the existing floor seam still displays background. On 041 the 305 pixels with R1–R2 differences above four codes lie inside x=210–477 and y=441–719. At (464,455) the RGB changed from (170,196,215) to (206,202,196). The diagnostic remains a displayed composite with a visible background. It cannot replace a linear irradiance check.

The second 5,040 intervals passed the same validity checks and all 450 short-run summary statistics matched. These are absolute host means and paired increments over off in ms.

| Route | Off | Shared | Mean Δ | P95 Δ | P99 Δ | Worst Δ | Three trial means Δ |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Idle | 0.2733 | 0.3011 | 0.0279 | 0.1291 | 0.3591 | 0.4699 | 0.0299, 0.0275, 0.0262 |
| Tour | 0.3024 | 0.9483 | 0.6458 | 0.8542 | 1.0072 | 1.2412 | 0.6619, 0.6005, 0.6752 |
| Door | 0.2796 | 1.4389 | 1.1593 | 0.4157 | 0.9881 | 137.3374 | 1.1760, 1.1353, 1.1666 |

The first opening penalty decreased by 10.4787 ms to 135.148933 ms. Close and reopen penalties were 0.928967 and 0.752500 ms. R2 changed several mechanisms together. The isolated CPU result supports a construction speedup but cannot attribute the entire game change. Even the fastest new opening is far beyond budget.

The disabled tour had a 16.4812 ms interval at tick 61 in trial 1 slot 3 with a 0.23968 ms GPU sample. This and the R1 frozen outlier both follow the [tick 60 diagnostic](../../../../tools/gi-production/gameplay/surface.go). Attribution requires a separate check. The outlier makes both R2 moving deltas smaller and the frozen trial 1 mean negative. The recorded values include it.

## Surface Duo 2 idle replay

The [diagnostics archive](resume-diagnostics.zip) retains the original JSON and delta logs under `mobile/`. I checked local APK and embedded game.dat hashes against both records, and compared project files. R1 and the explicit-gradient test used identical SDK and game source trees, Stage, OBJ, Stone texture and all five Studio graphs. The only changed top-level material field was Program. The gradient overlay emitted textureGrad with dFdx and dFdy for fragment samples. Both phone variants used the R1 SDK. The R2 desktop checks above cannot establish their correctness.

| Phone test | APK SHA-256 | Embedded game.dat SHA-256 |
| --- | --- | --- |
| R1 ordinary | `164eb0e3cd53ef670084bdc6e2a3cb6aa67e0b520b30e9c112cd3e2d936cd6dd` | `0013e33a897ade24649c28a8efac58b017796020921788108b88cc4c546f476f` |
| Explicit gradients | `6bd0a80bf35b6e0d24fd920182cf1956ce315052bc79a8446c40c551d6ede409` | `f8723721a2c4cf53dfb504d34806a88fb5def3e50098738a7fce01818a46a708` |

The [pixel hook](../../../../tools/gi-production/gameplay/pixels_android.go) records pre-present RGB at ticks 60–69, 90 and 120. The [runner](../../../../tools/gi-production/android/receiver_pixels.py) takes three later 720p app-window crops per arm. Each test had four distinct launch IDs. All 88 delta records agreed with the corresponding digest equality or inequality against tick 60. Changed counts include any channel difference. The saved reports contain hashes and bounds. They cannot reproduce raw RGB values or prove the device state independently of the launch checks.

| Test | Arm | Unique renderer / 12 | Unique display / 3 | Ticks different from 60 / 11 | Most changed pixels | Peak code difference |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| R1 | Off | 11 | 3 | 11 | 282 | 182 |
| R1 | Shared | 9 | 3 | 9 | 93 | 195 |
| R1 | Frozen | 2 | 3 | 1 | 60 | 195 |
| R1 | Repeat off | 12 | 3 | 11 | 393 | 168 |
| Gradients | Off | 11 | 3 | 11 | 383 | 168 |
| Gradients | Shared | 3 | 1 | 2 | 38 | 169 |
| Gradients | Frozen | 3 | 2 | 11 | 66 | 52 |
| Gradients | Repeat off | 8 | 3 | 8 | 104 | 168 |

R1 frozen changed only at tick 64. Gradient shared changed twice despite identical renderer hashes at 60, 90 and 120 and matching display samples within that arm. The sparse schedule would miss both. R1 off and repeat-off never matched at the same tick. Shared matched frozen only at 60, 69 and 120. With gradients these numbers were one and eight of twelve. Variation exists with GI disabled and upstream of display composition. Changing gradient selection did not resolve it. Neither test can support a performance claim.

The original R1 runner rejected unstable arms but compared only their first hashes across modes. The revised checker reports the nine divergent shared-versus-frozen ticks as a failed renderer comparison too. It checks the outer transport order independently of the nested artist profile and rejects ambiguous or inconsistent temporal manifests. These changes affect evidence validation only.

## Repeat

Run the following from the checkout root. Timing replay uses only Python 3.11+ and the archive. Image checks require Pillow and the original PNGs. Save each capture log beside its mode directory, for example `door/shared.log` and `door/shared/041.png`. Use the [capture instructions](door-verification.md#repeat-the-final-checks) and substitute tour with temporal16 for the second route. Run offline checks apart from timing. The original R1 image replay exits 1 because of the one-code residual. The timing checker reports performance independently of its input validation exit code.

```powershell
$v = 'tools/gi-production/verify/gallery_replay.py'
$z = 'docs/research/gi/p1/resume-desktop.zip'
python -B tools/gi-production/verify/test_gallery_replay.py
python -B $v --door-timing $z --tour-timing $z
python -B $v --door .cache/gi-r1-images/door --tour .cache/gi-r1-images/tour --check-composite $z
$r2 = 'docs/research/gi/p1/resume-diagnostics.zip'
python -B $v --door-timing $r2 --tour-timing $r2
python -B $v --door .cache/gi-r2-images/door --tour .cache/gi-r2-images/tour --check-composite $z
python -B tools/gi-production/android/test_session.py
```

For new timing directories use `--door-timing .cache/gi-r1-time/door --tour-timing .cache/gi-r1-time/tour`. Use `--check-composite` when testing a diagnostic-only change. It requires equality of the off and shared streams with the archived decoded RGBA digests.
