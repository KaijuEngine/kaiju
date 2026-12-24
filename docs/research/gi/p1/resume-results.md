# Afterlight on the RTX 4080 SUPER and Surface Duo 2

**The pre-GI and disabled Windows renders match. Mobile idle and moving P95 still miss.** Starting point dd381ee5d, working tree on 2026-12-23. Codex coordinated the [comparison declarations](resume-trials.md) and separate verification. The owner selected the Duo 2 as the minimum target. No new acceptance threshold or authoring exception applies.

## Play and repeat

The local R4 package `.cache/Afterlight-Gallery-Windows.zip` has SHA-256 `0925c2ae567684c9a9f83854b7a38d30d109d5f8ac8f9d331f3280bab91fc94c`. Extract it and run `tour-shared.cmd` or `door-shared.cmd`. Space switches manual control, W/S walk, A/D turn, V changes rooms and L switches the tour lamp. The floor opening in this control is intentional for comparison. The [joined scene](threshold.md) is a separate experiment. The [video](resume-r3.mp4) uses R3's identical frames at a fixed playback rate and obscures the first-open stall.

Use the [Windows cook and replay](../../../../tools/gi-production/PLAY.md#reproduce-the-resumed-gallery) and [side-by-side phone procedure](../../../../tools/gi-production/android/README.md#surface-duo-2-research-package). Fresh projects receive different IDs. Keep the executable and archive from a build together. The [raw measurements](resume-r4.zip) include R3 and R4 mobile controls, R4 and R5 desktop intervals and replay reports. Text logs retain benchmark markers only. The [independent R4 report](resume-r4-verification.md) identifies the binaries and the actual device, validates the samples and explains the sensitivity to trial order.

## What changed

* [R1 and R2](resume-verification.md) reproduced a nonzero diagnostic at blackout. Successful indirect-only publication now suppresses atmospheric contributions for that view. The off and combined images did not change. [Indexed visibility](visibility-resume.md) reduced build time without changing the hit sequence.
* The ordinary Android material failed the repeated idle comparison. Explicit gradients failed too. [The uniform cook](uniform-verification.md) restored stability on the tested inputs. Only the opt-in Studio variant supplies constants for verified constant RGBA8 maps. It retains the original sampler slots, editable graphs and spatial fallback. Inspect [texture lifetime](texture-lifetime.md) for the invalidation tests. The underlying cause on arbitrary maps remains open.
* [R3](resume-r3.md) and R4 reduced [donor storage](packed.md). R3 still paid for the selection search on every fragment. A Vulkan single-sample count decoded with the swapchain sentinel set. The R4 fix enabled a conservative proof that all writes are unselected. All 36 mobile blocks reported 120 eligible scenes for 120 submitted frames. This cut the average shared combine pass by 7.298 ms versus R3. The off pass also saved 7.979 ms. These are ordinary rendering savings in both arms.
* R5 passes lattice and isolated flags in bits 4 and 5 of the same 20-byte fragment constants. A missing lattice leaves both bits zero and reads the descriptor as before. No added GPU allocation. Windows game.exe SHA-256 `02fda5feaf3ee9cf80fc5658d36c107965856b3a72b9e62566b520bead91b338`, game.dat `90508a78903634a0725bcd64d55d8686d05b66889793c26a7ec0131e4a57436e`. Windows added opaque time changed from 0.027918 to 0.028132 ms on the tour. These numbers establish no saving.

## Matched results

Milliseconds over the same executable's off mode. Short blocks use 720 pairs per route except the door with 360. P95 is ranked after pairing.

| Device and scope | Mean | P95 | Idle mean | Observation |
|---|---:|---:|---:|---|
| 4080 SUPER R4 tour | 0.719 | 0.957 | 0.028 | Short pass |
| 4080 SUPER R5 tour | 0.710 | 0.951 | 0.028 | One 14.795 ms excursion |
| 4080 SUPER R4 door | 1.163 | 0.441 | — | First lift averaged 134.367 ms |
| 4080 SUPER R5 door | 1.174 | 0.458 | — | Worst 139.121 ms |
| Duo 2 R3 tour | 1.347 | 14.606 | 0.933 | Slow off and on |
| Duo 2 R4 tour | 2.905 | 9.429 | 1.528 | 34.64 live updates/s, 113 of 720 over 33⅓ ms |

All 514 original desktop images matched R4 off. All 1,542 R5 images matched R4, including sealed and blackout pairs and the lit controls. See the [scaling checks](desktop-scaling.md). Short blocks miss the later relight event. The [two earlier 30-minute pairs](resume-endurance.md) show its cost. A host interval measures update throughput and cannot establish scanout or eliminate the need for moving visual review. A single Gallery, location and lighting population cannot establish a general production tier.

## Authoring evidence

The generated Gallery has 23 individually selectable imported meshes, a camera and a point light. The attached project components include camera, lamp and partition controls. The imported basic material was inspected and replaced through Studio. Windows CLI validation before imports and after save passed with all five project materials editable, 25 entities, five components and no issues at final save. The five graphs include the converted imported default. The generated projects live in `.cache/gi-r4`, `.cache/gi-r5` and separate threshold copies.

I opened Gallery in the interactive editor on `.cache/gi-floor-edit`. The Partition inspector exposed the Plaster material, mesh, lift and switch interval. I changed lift from 10 to 3 in the inspector and saved the live Stage through Kaiju. Live `project.validate` and disk validation passed. At Play ticks 10, 30, 50, 90 and 130 the heights were 2, 2, 5, 2, 5. Restoring 10, saving and reopening yielded 2, 2, 12, 2, 12. The production preview and Play both showed the floor, plinth, metal, bench, entry and red panel. The moving camera changes framing and highlights.

The separate `.cache/gi-lap-edit` copy repeated the saved Studio and Stage checks through [roundtrip.lua](../../../../tools/gi-production/roundtrip.lua). Plaster roughness 0.38 returned to 0.86, Stone filtering Nearest to Inherit, manual M to Space, Plinth x −1.3 to −0.95 and lamp stroke 0.35 to 1.25. After 45 steps lamp z changed from 2.44915 to 3.34696. Partition lift and interval 2.5/20 produced heights 2, 4.5, 2, 2, 2. Restoring 10/40 gave the original sequence. These are automation checks on copies. The manual inspector check used the earlier extended slab. No new model or texture source replaced the imported shapes.

## Rejected coverage change

The isolated diagnostic must render unlit meshes black. Reusing the combined path's original corner indices for those faces changed no pixels in the 1 mm copy. It left (206,671) black. In the timing Gallery it exposed three background pixels in all 71 sealed frames, at (418,503), (441,479) and (464,455). They read (206,202,196) instead of zero. The change was removed. The rejected replay remains in `.cache/gi-restart-replay.json`. Do not treat the continuous-floor copy as a replacement for disabled parity or a general solution to geometric coverage.

I replaced final Studio RGB with encoded world normals in a separate diagnostic via `triangles.py .cache/gi-face --normal --joined`. The 1 mm floor at (206,671) reads (206,232,206) in off, consistent with +Y, and (232,206,206) with and without direct light in the GI arms, consistent with +X. Both adjacent pixels remained +Y. The rasterizer drew a side face where the original triangles showed the floor. Only the recapture from the verified normal executable with SHA-256 `8d8b5e9eedc7e52a43a1ee78482256af37e0c353d2d4f3464f66652002de98c9` in `.cache/gi-normals-images` counts. The first launch still pointed at the ordinary game.

## R6 restart after blackout

An immutable propagation field can keep one prior full solution at activation. When one analytic light returns after the last one went out, recompute direct lighting and donor visibility, then require both the complete normalized source and the actual first-order RGB at every site to agree. A match restores the unpadded total and history, then resolves seams normally. An edit, a different source, a changed first order or a cold miss must take the full path. A stationary exact update remains independent. The 6,228-site field adds 149,592 bytes including metadata, 299,184 for both door poses. This is a tradeoff for repeated identical activations. The first switch to an unseen state still requires a cold solution.

The corrected solver-only game.exe SHA-256 is `53c0db5150970c2ca80c8674b11d1d743f13399608137e4c1e10d6aa6f89e71c`. It used the same R5 archive as the `scale.exe` control. All 1,542 PNGs matched the control on both the isolated solver and a fresh R6 export. [Independent comparison](desktop-scaling.md).

For the short relight trial, use the release tour, adaptive, temporal16, `AFTERLIGHT_DURATION=15s` and a fresh binary path in `AFTERLIGHT_SUSTAIN` each time. Run off, control shared, restart shared, restart shared, control shared, off. Each process warms up for a full tour. Pair both shared arms against their nearest off block by lap and tick, discarding unmatched trailing off laps. The fixture is unchanged. Host frame 363 + 360k starts the relight interval, as in [the sustained reference](resume-endurance.md#recurring-relight-penalty). The short archive records 98 matched laps, 35,280 intervals per comparison.

| Shared minus off in ms | All mean | All P95 | Worst | Relight mean | Relight P95 | Worst relight |
|---|---:|---:|---:|---:|---:|---:|
| Control | 0.627 | 0.811 | 5.152 | 3.900 | 4.206 | 5.152 |
| Restart | 0.636 | 0.835 | 18.185 | 0.765 | 0.946 | 0.988 |

The recurring spike fell by 3.135 ms. The overall mean did not improve. The 18.185 ms excursion at a different phase remains in the reported maximum. Neither short comparison qualifies sustained performance. See [allocation diagnostic](peak.md) for the separate memory check.

## R7 and the original triangles

The [runtime evidence](resume-runtime.zip) includes desktop baseline parity, resolution timing, the relight binary traces, the first and revised peak logs, the failed native high-resolution check, the two timing runs below and replay reports. SHA-256 `9c59553199ec78680addf859448eb7ca5159ca4cbabe34f030d4b894da83db9a`. Driver, allocator and untracked costs remain outside the [pressure estimate](peak.md).

R7 reuses the existing lattice allocation across compatible poses. The challenger preserves original triangles by emitting three exact corners per input triangle with a flat address and smooth barycentric coordinates. Both ran the existing solver. At the open 1 mm joint its earlier isolated test returned (82,52,37) at (206,671), with combined (107,86,76) and off (44,48,50). The nominal timing scene still has the original threshold. The [coverage audit](coverage-replay.md) found large differences where the old subdivided geometry and the original mesh rendered different surfaces.

| Windows 720p shared minus off, ms | Tour mean | Tour P95 | Idle mean | Extra idle opaque GPU | Cold open mean | First return mean |
|---|---:|---:|---:|---:|---:|---:|
| R7 | 0.978 | 1.734 | −0.269 | 0.028 | 216.120 | 0.954 |
| Triangle, first sky correction | 0.805 | 1.161 | 0.026 | 0.011 | 198.564 | 0.487 |

R7 exceeded moving P95. Its slowest shared host frame lasted 73.564 ms, including 0.238 ms GPU for the paired record. The corresponding host difference was 73.055 ms. The 0.547 ms off idle mean included a 12.814 ms spike. Keep the negative difference in the record without inferring a speedup. The triangle lookup-only idle increment was 0.154 ms with a 25.176 ms peak. Its live result alone does not establish a stationary pass. Short trials include 720 aligned intervals per tour or idle arm and 360 per door arm. The 120 measured ticks per block omit the blackout on the tour. These timings precede the final isolated-view fix.

## Reporting and lifecycle recheck

The [independent audit](replay-r8.md) flagged an asymmetric tick-61 spike. The Gallery now copies the stats at the requested ticks and formats them only after both clocks stop. The following [second measurement](resume-reporting.zip) used Go overlays for gameplay/bench.go and gameplay/surface.go over both R8 projects, with unchanged archives and controls. There are no excluded intervals. On the triangle build, median off times for ticks 60–62 changed from 0.240/0.431/0.086 ms to 0.240/0.251/0.237 ms. The standard build changed from 0.226/0.393/0.100 to 0.249/0.236/0.235. The spike and shortened next tick disappeared in these trials.

| Corrected reporting | Live mean increment | Live P95 increment | Idle mean increment |
|---|---:|---:|---:|
| R8 | 0.7333 ms | 0.9619 ms | 0.0160 ms |
| Triangle R8 | 0.7038 ms | 0.9298 ms | 0.0119 ms |

R9 is a separate export of the R8 standard path with raw texture invalidation, reload compatibility checks and typed and raw upload bounds. All 1,542 PNGs matched R8 byte for byte. It preceded deferred reporting. Executable SHA-256 `50f393611ba8b1c546ab13c2abed7bf2f5868e4d1ecc219349acd0cb36f73ca3`, archive `cd0d0018ae2ca4a4093210f68cf2ef58211e3789eef9da892ecb76019da90214`. The tagged and ordinary lifetime tests, independent reference, focused rendering and incident race runs, ten Vulkan-enabled package tests, six targeted editor packages and the full authoring package passed. The initial targeted expression matched no authoring tests. The unfiltered run covered that omission.

### Device endurance

The [Duo 2 R4 traces](resume-r4-long.zip) and [independent replay](duo-r4-endurance.md) show 40.51 off and 35.74 shared host updates/s over at least 1,800 s each. Paired cost was +3.328 ms mean and +12.175 ms P95. Both miss. The 44–45 °C battery readings and thermal status zero do not measure junction temperature or watts. Excluding activation leaves both misses. The original selection fix improves the absolute game rate, while the added opaque rendering cost still matters. No claim of display cadence.

## R8 occupancy check

The [R8 raw archive](resume-r8.zip) contains the native resolution replay, ordinary short trials, both four-arm timing ZIPs and reports. SHA-256 `4381f9732c85ff84ef6a1624d0bec3b325362426b30f569f2f162f201f55aff5`. The [independent review](replay-r8.md) checks images, sources and archive provenance. All 514 positions matched original versus off at each of 2560 × 1440 and 3840 × 2160. Both resolutions passed sealed, open, blackout, relight and repeated-pose screens. Readback never ran in timing.

### Matched original and active costs

Run `python -B tools/gi-production/verify/comparison/gallery.py --replay PATH/blocks.zip` for each nested ZIP. To collect, supply `--original` and `--current` executable paths, `--original-images` and `--current-images` capture directories and a fresh `--output`. Each comparison starts with all 514 original/off PNGs byte equal and checks build hashes before and after measurement. Both versions used the same original game. The challenger ran from a fresh extraction of the Windows package. Shared, lookup and off are modes of the same game. The executable is identical across these three arms within a trial.

| Windows at 720p, ms | Off − original mean | Lookup − off mean | Live − off mean | Live − off P95 | Live − original mean | Live − off trial bootstrap mean interval |
|---|---:|---:|---:|---:|---:|---:|
| R8, tour | −0.02494 | 0.02692 | 0.76062 | 1.0032 | 0.73567 | 0.74005–0.77847 |
| R8, idle | −0.02663 | 0.03209 | 0.03007 | 0.1962 | 0.00344 | 0.02857–0.03156 |
| Triangle, tour | 0.00009 | −0.01117 | 0.70504 | 0.9289 | 0.70513 | 0.66133–0.73009 |
| Triangle, idle | −0.02539 | 0.00914 | 0.01098 | 0.1897 | −0.01441 | 0.00834–0.01525 |

These are host intervals. Three mirrored trials per route and configuration give 720 paired observations per arm. The 95% bootstrap interval enumerates resampled whole trials and is weak with just three trials. The negative touring lookup increment on the triangle build had an interval spanning zero. Keep the full distribution. In the separate three-arm run R8 added 0.730/0.974 ms moving mean/P95 and 0.028 ms idle. The triangle build added 0.715/0.945 ms moving and −0.013 ms idle. First opening averaged an additional 134.05 and 131.06 ms respectively. Returning to the original closed pose averaged 0.34 and 0.39 ms. Short stationary and moving results cannot excuse the first visit or establish 30-minute qualification.

Clearing the entire sky changed 12 covered tour samples in R7 and four in the triangle build. Reject that fix. Ordinary screen-space bounce gain is clamped to a nonnegative value. A negative value now identifies only a successfully published isolated pass. The camera resolve checks occupancy before adding a backdrop, preserving any resolved translucent contribution. All other pixels retain their original sky inputs. Recompiled and validated four combine fragment variants and camera.comp for Vulkan. Other backends remain unverified.

The new [coverage check](../../../../tools/gi-production/verify/coverage.py) requires byte-identical off and combined captures. It identifies the fixed Gallery camera's sky by the two expected RGB triples in the original combined and isolated views. This is a regression control specific to these images. The original geometry holes are still visible in ordinary views.

| 720p sequence | Off and combined identical to own control | Isolated sky samples cleared | Other changes | Metal differences in tour / door |
|---|---:|---:|---:|---:|
| R6 to R8 | 1,028 | 24,400 | 0 | 30 / 160 |
| Triangle to corrected triangle | 1,028 | 25,493 | 0 | 0 / 0 |

All 71 sealed and 36 blackout frames passed, as did 80 open frames and 327 lit tour frames per build. The metal counts compare combined to off within 51,746 tour and 88,320 door samples. All R8 metal differences were one code with zero isolated light. The original 4K trial had an isolated RGB sum of 7,248 per sealed image while combined matched off and original. On R8 all 71 sums were zero with the same parity. The 1440p checks passed all 514 frames.

Use the [fixed 30 fps triangle comparison](resume-triangles.mp4) for the sequence only. Its 514 frames show off, combined and isolated at 640 × 360 per panel. The dark lower join, broad contact shading and remaining sky gap can be seen during opening. No cadence or linear radiance inference from the encoded video.

| Build | game.exe SHA-256 | game.dat SHA-256 |
|---|---|---|
| R8 | `2436083beeb99be50ee3f46a86f8ca91f35ea0449b54eca9e2eb0a0536587bed` | `6174240943a082c1ab58ebd68784188a13e5f936e0ccb8482bc4fab7f6351e5d` |
| Triangle R8 | `f1fdec111790945e42068635b2aa3cc00072fea4a7ac028c1cbe0cb942b3c107` | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |

Reproduce in a new directory with `python -B tools/gi-production/triangles.py OUT`. Use `OUT/gallery/build/game.exe` with the same route, sampler and capture settings as R4. Run `verify/gallery_replay.py --door IMAGES/door --tour IMAGES/tour`, `verify/coverage.py OLD_IMAGES IMAGES` and `verify/footage.py IMAGES NEW.mp4` under tools/gi-production. Compare only matching geometry. The Windows challenger archive `.cache/Afterlight-Triangles-Windows.zip` has SHA-256 `f46fd15045f03f87d66313cb6cf7561de8f86d0e518c8b68511e0716e1bff5f9`. The packaging script verifies each archived file. Keep the shader and private atlas together. Old Studio and native shaders do not understand the address table. Test mixed shader generations and performance before any general rollout. The later raw-write safeguards and bounds checks have separate host tests.


## Recheck of the incident field

The [three CPU replays](resume-field.zip) have archive SHA-256 `871b1bc295a5ff3b414dd26b6ec81c88298e4f749fc419916ef32ce8ef479455`. From `tools/gi-production/verify/multibounce` run `python -B run.py --guided`, `python -B run.py --guided --probes holdout.json` and `python -B motion.py`. Inputs and solver hashes are in the logs. These are published probes reused for regression.

At depth 16 the open aperture, cavity and open hidden path had +1.02%, −2.84% and +1.72% luminance bias against the long reference. Both sealed fixtures and the Gallery sealed control stayed black. The four Gallery probes ranged from −2.80% to −0.40%, the four prior holdouts from −4.19% to +0.36%. The worst holdout, Beyond, rose from 0.037854 at one order to 0.147316 at sixteen. This is a sparse independent comparison.

The moving check instead compares the rolling solver with a fresh depth-16 solution on the same field. Across 363 ticks, 6,228 sites and 10,048 donors the worst normalized absolute Y error was 0.340669%, the brightness ratio ranged from 0.998512 to 1.00285 and the peak absolute linear RGB channel difference was 0.0136365. Blackout was exact, relight matched at tick 360 and the first stationary advance settled exactly. This measures temporal error within that representation. Both runs share visibility and material assumptions. An independent dense moving image reference remains open.


## Triangle shader comparisons on the Duo 2

The [independent R8 replay](triangle-duo.md) retained 1,452 moving samples, 36 measured blocks and a separate peak ledger. Its negative host increments coincide with a large shift in common GPU work. The first challenger removed the unreachable spatial fallback in the private mask shader. Reproduce with `triangles.py OUT --face-only` and the [side-by-side procedure](../../../../tools/gi-production/android/README.md#surface-duo-2-research-package) against `OUT/gallery`. Keep the matching SDK from that project. The [113-entry archive](resume-faceonly.zip) has SHA-256 `b802351acf94fe306811e6716639641fa961229fbb1255c74d648acfef2b0877`. All 1,542 Windows PNGs and the four 363-sample mobile tours matched the triangle control, including the active image hashes, positions and light states. Stationary renderer and displayed hashes matched on all four launches.

| Build | Plaster fragment bytes | Load instructions | Conditional branches | Windows exe, game.dat, phone APK SHA-256 |
|---|---:|---:|---:|---|
| R8 triangle | 67,832 | 189 | 95 | [Windows](#r8-occupancy-check), [phone](triangle-duo.md) |
| Face only | 67,384 | 187 | 92 | `0d934f63bacce4dd10e4246adaf006a695951e767b08c5ea63d3e2168bf924e1`, `735564c11f3e7dc10350a3bd5e94455611adf193b2844baa43b707789cc8b61a`, `945c0e049013783c683065a5d357731248c8ea15d2d021c31bef69d904365f33` |
| Select taps | 67,792 | 186 | 97 | `ea93624fa4d3589cc8a01df558e7fe4a472fcc22497da75f79de9e2276d8307f`, `fdff7dbf112034212adfe9622a17b3048a93bce9a9ea4b14e96cdb511b10ffee` |

| Face only, 720 matched intervals per route and arm | Host mean increment | Paired P95 | GPU mean increment | Opaque mean increment |
|---|---:|---:|---:|---:|
| Tour, live | 1.848 | 4.446 | 1.840 | 1.842 |
| Tour, frozen | 2.478 | 8.204 | 2.480 | 2.283 |
| Idle, live | 1.827 | 11.483 | 1.808 | 1.905 |
| Idle, frozen | 2.973 | 9.256 | 2.969 | 2.693 |

All timings are milliseconds over the corresponding off arm. **Reject removal of the spatial fallback as a performance solution.** Live motion passed the short numerical screen but opaque time did not show a consistent reduction and idle missed by 1.527 ms. The variation of the common pass can obscure the added cost. For a diagnostic, divide each block's total opaque time by its combine time. Subtract mirrored off ratios and multiply by mean off combine ms/frame. All six comparisons per route showed a positive extra opaque cost for both builds. R8 averaged 1.901 ms moving and 1.782 ms idle, versus 1.844 and 2.099 for face only. These scaled estimates assume the two passes vary proportionally and cannot replace raw host measurements.

The separate `--select-taps` build chooses a third address and weights before loading. It retains the spatial fallback and FP32 data layout. The first shader compile failed due to the declaration order of giVector. After a forward declaration it passed the same 1,542 Windows images. The compiler emitted three fewer loads but two more conditional branches. The static counts do not measure per-lane GPU savings.

The [three-tap mobile archive](resume-taps2.zip) has SHA-256 `233e048c3c24970daf6ab169ab641153cd5cf70b8840064ee22d1a59805a4e71`. APK `7ad4f4a8fe04d14a8aa8914e3a358974d488187f58ea6b568e0654e272bf762f` used the matching Windows archive above. ADB stopped answering during the first motion collection. Retain the invalid partial and use the full `motion2` repeat. All 1,452 pose, lamp, GI and RGB samples plus stationary renderer and display samples matched the triangle control. The short run completed all 36 blocks. Live moving mean/P95 was −2.255/+2.213 ms, idle +3.276/+10.855 ms. Frozen moving mean/P95 was +2.121/+9.841, idle +0.650/+7.275. Opaque over combine on the live tour increased from 1.8680 to 2.0551, and at idle from 1.6934 to 1.8750. Scaled costs were +1.950/+1.823 ms moving/idle, each positive in all six blocks. **Reject the change** for lack of consistent opaque savings.

The first attempt at a sustained triangle comparison lost its ADB stream after 28,080 rows on the off arm. The last telemetry was 728.183 s, 45 °C battery and thermal status zero. The phone still had the same process and foreground app when the ADB server restarted. Preserve `.cache/gi-bary8-id-long` as an interrupted observation, excluded from scoring.

## Matched lighting and the contact regression

[Unity 6.7 on Windows](unity-replay.md) follows the Gallery motion. Inspect the [synchronized 514-frame movie](unity-replay.mp4) separately from timings. [U5](unity-linear.md) brings the worst tested lit matte direct control within 1.41%. The [independent walks](unity-walks.md) measure only the stated scattering and visibility assumptions. At 16 orders the reliable Kaiju tour and open-door luminance errors are 3.62% and 5.98%. Integrated brightness ratios of 98.67% and 96.77% hide the VaultFloor contact at 39.72%. Kaiju went black on the sampled dark frames. Unity showed retained light.

The [first mask audit](contact-audit.md) and [35-entry archive](resume-contacts.zip), SHA-256 `aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62`, show why numerical improvement is insufficient. Compare [R8 door 41](contact-control.png) with the [rejected mask](contact-failed.png). Adjacent floor pixels gained a 76-code red jump. Reject this build even though it scored better on the sampled walks. The [continuous follow-up](continuous.md) checks both chart origins at shared edges.

## Work and storage in the original-triangle game

* [Grouped donor audit](group-audit.md) and [CPU field identities, two source versions and three Windows block sets](resume-grouped.zip), SHA-256 `ab0c7920e1cf92e286335b8878e376f81135acc8bf07b7a5a01d1e616611bb82`. Run `python -B tools/gi-production/group_rows.py OUT` for the corrected overlay test, then use a separate empty OUT with `--game R8/gallery` to build. The archive includes the complete donor and field source for the first 16-bit slot version. It exceeded the declared temporary limit by 16 bytes. The corrected byte table uses 65,552 bytes with metadata. The guided-only path preserves original samples while grouping identical donor IDs. It changes the order of floating-point additions. No scales are assumed bit exact.
* The corrected clean single-device timing is `group4-clean/blocks.zip`. Replay each nested archive separately via `tools/gi-production/verify/comparison/gallery.py --replay PATH`. Keep the first corrected Windows run, where brief file verification overlapped timing. The clean moving mean/P95 was +0.627575/+0.7876 ms. Idle mean was +0.007937 ms. Construction still costs about 100 ms and grouping does not eliminate the receiver's GPU work.
* [Exact opaque reuse](retention-audit.md) and [evidence](resume-retention.zip), SHA-256 `02b74915a1505121fdd44be96e7b4cc7f8e9231bd4ab7c450024313239ec6159`. The private path reused all 2,160 measured idle scenes and none on the tour. The original and retained renders agreed across 1,542 frames. Require a safe fallback for late invalidation before general use.
* Replay the common-pass shader trial with `python -B tools/gi-production/horizon.py docs/research/gi/p1/resume-horizon.zip --summary`. The [archive](resume-horizon.zip) has SHA-256 `552f529c254d4442afb4773d90c796b95af6cb41065bb80b183b9f563e14f267`. The first attempt missed a shader include and the next lacked reflected metadata. The corrected specialized shader added 15,748 SPIR-V bytes and matched all 1,542 Windows outputs. Average combine time fell by 0.000662, 0.000439 and 0.000758 ms idle and 0.000478, 0.000188 and 0.000462 ms moving in off, lookup and shared. Only 33 of 36 comparisons favored it. These are common costs. No useful GI-specific savings established.

## Continuous receiver and sustained phone results

The [continuous display audit](star-audit.md) reproduced the U5 controls and improved local energy from 39.72% to 70.46%. Rejection stands. [The block casts a new wedge](contact-star.png), and the moving pier has a new 45-code jump. The [whole-site borrowing proof](borrow.md) explains why one replacement value cannot serve both sides of the solid.

The [30-minute mobile pair](triangle-endurance.md) used the R8 control, without grouping, contact changes or opaque reuse. [The archive](resume-triangle-long.zip) has SHA-256 `7eb1e00a358ca316609afe0f1b5e23cf2852ee8ceb804b20045b7a8389f97822`. Extract and run `python -B tools/gi-production/analyze_sustained.py PATH/complete` and `python -B tools/gi-production/cadence.py PATH/complete`. The other folders preserve invalid attempts only. R4 and R8 missed both moving targets. The R8 all-lap mean increment of 3.397 ms was close to its 3.396 ms increase in average completed GPU duration. A five-lap circular bootstrap gives a 2.895–3.957 ms range for the all-lap mean increment within this pair. It cannot account for changes between sessions. Adjacent same-mode lap differences had P95 values of 6.20 and 7.15 ms. No adjustment to the scored result.

## Unity on the physical target

The [Unity 6.7 Android audit](unity-duo.md) includes 30 native processes, 40 camera samples and 1,440 paired intervals. The 90 Hz request affects the host clock. Do not rank by comparing paced short increments with Kaiju's sustained increments. The first two APK versions completed cameras without trustworthy launch messages. Both were excluded. The verified build records an exclusive camera checkpoint at frame 10 before timing and a separate completion event. The Unity package is `org.kaiju.afterlight.urp`. The [player evidence](unity-duo.zip) replays with the adjacent Android scripts. Neither Unity app replaces Kaiju.

Replay [the subsequent linear samples](unity-duo-linear.zip), SHA-256 `c4f8d136902cfda4fb77b24e8c25b42ba0547d704f5578756587915237ba00bf`, by running `python -B tools/gi-production/verify/comparison/unity/duo_linear.py docs/research/gi/p1/unity-duo-linear.zip`. This repeats the six camera controls, then adds four calibrated capture processes, independently of timing. The archive retains full-camera hashes and the 28 linear off/on grids. The maximum normalized direct gap on 25 lit matte views versus desktop Kaiju U5 was 1.551%. Unity Android versus Unity Windows off differed by at most 0.154%. Mean added Y on phone at blackout ticks 325, 328 and 360 was 0.115881, 0.115813 and 0.102054. The corresponding Windows values were 0.114558, 0.114490 and 0.101315. The initially sealed room was dark. After resealing, added phone Y at 81 and 120 was 0.005740 and 0.008339. These are camera linear measurements of sampled matte receivers. The original U4 setup, saturated final highlights and ordinary mobile presentation remain separate issues.

## Matched mobile samples and vector loads

The [Kaiju mobile archive](kaiju-duo-linear.zip), SHA-256 `9634278a8fd364a9670edcea49c9ec7d1d895c11f4b25ba7454fb61b86ea1838`, completes the off and live arms of the phone [matte comparison](duo-pair.md). It uses a separate untimed inverse-square calibration. All 56 grids replay. Maximum direct discrepancy is 1.551%. The open-door group recovered 96.77% of reference energy overall, yet cell 12 on VaultFloor recovered just 39.71%. See the [local support failure](borrow.md), [rectangular cuts](cuts.md) and [axis remapping](knots.md) for the limits of the current charts.

The [vector load audit](vector-audit.md) and [raw archive](resume-vector.zip) cover a private `triangles.py OUT --vector` build. The aligned table made all 1,542 Windows frames and 1,452 mobile samples agree with the original receiver. At a common combine duration it showed no advantage. Extra padding per table was 24,912 bytes. Five current slots fit within 128 KiB, but the measured R8 overlap would put even six slots over budget. Reject this layout.

## Mobile reuse, grouped donors and local transport

[The corrected stationary trial](reuse-duo.md) separated actual skipped GPU work from ordinary frequency changes. All four stationary image launches and all 1,452 motion samples matched R8. After two startup failures, the short comparison showed 2,160 confirmed idle hits and 2,160 moving redraws. Live idle mean −0.312 ms conceals a +0.832 ms trial. Frozen idle mean was +0.461 ms. Moving mean/P95 was +1.969/+6.657 ms. The [late submission test](late-reuse.md) keeps the full draw until queue selection. All 1,542 Windows control pictures match, with +0.7755/+1.0287 ms moving and +0.00543 ms idle. This separate trial's original door capture used temporal16. Repeating all 453 door captures under orders16 passed the sampler check. Record actual device failures separately from synthetic lifecycle tests.

The corrected group4 [Duo 2 evidence](resume-group-duo.zip), SHA-256 `b6426b1b8b90f360c40c185033e4d2d7e4169fdf36592e76f27a35c13641d01c`, includes the motion and 36 timing processes for APK `d35968c7f3e1472c76a81949e61dccc508d1c3ebf6d82776e4269454fe38d430`. Four attempts without an identity record were discarded. All poses, lamp states and projections agreed with R8. All off samples and 36 dark ticks matched. Each of the two shared arms changed 297 RGB hashes. Original minus grouped total RGB ranged from −5 to +6 codes per image. An image sum cannot certify a per-pixel bound on the phone. The [one-code result](group-audit.md) applies to Windows. Replay extracted `gi-group4-motion.json` with `python -B tools/gi-production/android/tour_pixels.py --replay FILE`.

The average shared minus frozen CPU recording interval on the phone tour was 7.304 ms versus 8.601 ms on R8, in different sessions. Grouped moving host mean/P95 missed at +3.357/+7.665 ms, idle +3.823/+11.233 ms. Keep donor compression as an optimization for CPU work. It has not solved the mobile cost.

[Local triangulation](localmesh.md) and [bounded guided transport](localfield.md) use the original production rays on reassigned sites. The strict offline solver reaches 103.15% floor brightness and 99.45% on West. The derived two-layout box assets are suitable for a private coverage test only.

## Late submission on the phone

The [Duo 2 late submission evidence](resume-late-duo.zip) has SHA-256 `dd839d93b64c368b73b4eb678cb9638e3cd40b257aac8c76404ff287ec7ba039`. The APK digest was `003582524f4cbaa212e239fc2f3347cffe6874633c0a3815b3448b656882ee22`. Run `late_retention.py OUT --android-present`, use the Android temporal16 uniform-map side-by-side build with pixel verification and reuse its game archive. Run the [reuse reader](../../../../tools/gi-production/retention_phone.py) and the ordinary paired stationary image runner in separate launches. This build records the session header on frame eight. All 36 timing launches succeeded on the first attempt. An independent call to `late_retention.py --check LOG --csv FILE --route ROUTE --mode MODE` for each file validated all 4,320 records against their GPU query positions and CPU timestamps. All 1,452 moving records and the four stationary launch mode objects match R8 on the image, camera and lamp fields.

The short moving host increment was +1.208 ms mean and +9.293 ms paired P95. Stationary shared added 0.608 ms and lookup 0.416 ms. Again the 2,160 moving frames all redrew and 2,160 stationary frames reused inputs. At idle combine averaged 11.723, 12.187 and 12.378 ms off, frozen and shared. Corresponding average CPU submit times were 0.198, 0.289 and 0.328 ms. A common pass still consumes a large and variable share of the frame. These data leave both idle and moving acceptance open. Keep the original early omission and deferred decision builds separate. Do not credit the latter with the former's faster idle result.

## Three local Gallery builds on Windows

The [image digests, 18 launch logs, binary identities and timing evidence](resume-local-game.zip) have SHA-256 `9418458323d71637e5ae74e2614041117ca79d5cf113e33bc24cfb2742a34722`. See [geometry](localmesh.md), [linear game results](local-linear.md) and [independent moving-image audit](local-edges.md). Each cook generated the original 25-entity Gallery with 5 components and 5/5 editable materials in a separate SDK. No changes to the artist project or ordinary material layout. The [snap](resume-snap.zip) and [flip](resume-flip.zip) CPU controls have SHA-256 `7c87e33d4bb7a88f9970210fd5224a3bc25c5b5ad7c234a7c27c6e0cef1f4504` and `d333264235a085441bf37e256a5db3d88758f9413eb636781f315056a6400548`.

Each Windows build passed the original replay of 1,542 images. All three missed wider review. The first produced 399 newly black indirect samples in 160 moving frames. The second reduced that to three at existing seams but retained a 17-code combined step near FootLeft. The third improved that pair to two. Tour 69 fell to three, and a 20-code isolated seam remains across the plaster above the door. FP64 walks found a true negative gradient at FootLeft and no significant step at the plaster joint. The third game's sparse calibrated indirect error was 2.314% on tour and 2.988% through the open door. West and floor reached 99.43% and 103.14% of reference. Neither sparse agreement nor same-object checks can rule out cross-object seams.

The third build used 6,130/6,134 active sites within 6,228 allocated, 168 directions and 16 orders. The two geometry and origin tables plus keys occupy 109,604 bytes in total. Closed live reports 8,002,796 CPU and 473,172 GPU bytes with 74,736 uploaded on a light update. These counters omit the total cold, transient and driver peak. The two layout checks restrict this diagnostic to the saved boxes. Light is evaluated at runtime.

The selection-free collector rejected the first off launch with 0/120 qualifying frames. The full-path rerun retained the actual full combine cost. All 514 original and off PNGs matched. At 1280 × 720 on the RTX 4080 SUPER, three mirrored blocks gave 720 pairs per route. Moving original/off/lookup/shared host means were 0.31526/0.30964/0.38215/0.93620 ms. Shared minus off was +0.62656 mean and +0.9206 paired P95, GPU mean +0.05992 ms. Idle host means were 0.29983/0.30151/0.37009/0.37614 ms, shared increment +0.07463 ms and GPU +0.05925 ms. This short desktop result has no corresponding phone or sustained verdict. Preserve the rejected selection proof and the original R8 control.

Rebuild with fresh paths from the repository root. Omit both final flags for the first cook and only `--flip` for the second. Use the [Gallery replay](../../../../tools/gi-production/PLAY.md) with adaptive receiver, orders16 for door and temporal16 for tour, 1280×720 and off/shared/shared-indirect. The U5 copies use the corresponding editor, compiler overlay and `kaiju.py --local`. Replay the timing archive after extraction.

```powershell
python -B tools/gi-production/triangles.py .cache/gi-flip --local --snap --flip
python -B tools/gi-production/verify/gallery_replay.py --door .cache/gi-flip-proof/door --tour .cache/gi-flip-proof/tour
python -B tools/gi-production/verify/comparison/gallery.py --replay EXTRACTED/blocks.zip
```

## Finite blocker edges

The fourth private build uses the distance to finite edges to place each ray, keeping the previous triangles and 168 directions. It moves 21 origins in each layout. [The audit](local-edges.md) confirms the original 20-code seam fell to one isolated and zero combined. Two other cross-object pairs still reached three isolated levels on smooth reference inputs. All 514 off images were identical to the original, and all 1,542 image controls passed. The [28-pose check](local-linear.md) passed all direct hashes and eight dark controls. [The video](resume-finite.mp4) has 514 decoded frames in tour then door order. Read left to right as off, combined and indirect. Review the full-size captures for single-pixel issues.

[The game archive](resume-finite-game.zip) contains hashes, logs, replay digests, the 48 launch block archive and its summary. SHA-256 `a7b6066da2038ec2d8f4dd4b6b1a6f10bf877769efda1e25aeac1f3eb4fbe55f`. The Android package contains the very same game.dat. This identity check cannot verify its phone rendering. Use the preceding commands with the additional `--finite` after `--flip` for triangles.py and localfield.py. The latter also needs `--strict --medial`. Verify the [CPU field](resume-finite.zip) with the same localfield flags and `--replay`. Use localgame_score.py with `--finite --replay` and [the calibrated game](local-finite-linear.zip).

The actual shaders use LogicalAnd, UGreaterThan and ULessThan. Allowing these pure four-operand instructions with the same ID checks in the SPIR-V analysis recovered the proof for eight previously rejected modules. All eight R8 modules remained eligible. Malformed, undefined and redefined cases remain rejected. In the complete 48-launch replay, 36 instrumented launches reported all 120 frames taking the proven selection-free path. The original executable was the fourth arm. All measured modes used native 1280 × 720. The installer was active concurrently, so treat this as development timing.

| Route | Original | Off | Lookup | Shared | Shared minus off | Paired P95 | GPU mean delta |
|---|---:|---:|---:|---:|---:|---:|---:|
| Idle | 0.28435 | 0.25881 | 0.31986 | 0.31924 | +0.06042 | +0.2927 | +0.05788 |
| Tour | 0.29344 | 0.26480 | 0.33240 | 1.01400 | +0.74920 | +1.0038 | +0.05966 |

Units are ms. Host trial means were +0.05671 to +0.06484 idle and +0.72225 to +0.79364 moving. All three short desktop timing screens passed. Motion cost went up relative to the previous private test despite lower absolute GPU time. These runs cannot isolate the change in CPU time. At door 150 the field reported 16,301,290 CPU bytes with both states and 431,736 GPU bytes. The total peak is still unproven.

## Display-only joint repair

[Windows movie](resume-display.mp4) · [Game evidence](resume-display-game.zip) · [Field reconstruction](local-joint.md) · [Independent pixel checks](local-joint-check.md) · [Duo 2](display-duo.md)

Use `.cache/Afterlight-Display-Windows.zip` (SHA-256 `8fb611c7db8a254ea5d29ce24762c49ea54cd78be4798a7a9040dadaaa30f8e1`). Extract and start tour-shared.cmd or door-shared.cmd. The six launchers use 1280 × 720, temporal16 on tour and orders16 for the door. The display build is the visual diagnostic. Keep R8 as the mobile control. The 514-frame movie shows off, combined and isolated in that order at 30 fps. It omits real frame pacing and hides the cold opening stall.

Joining the transport mesh changed thousands of unrelated values. The [display split](resume-display.zip) leaves the finite field intact and writes 389 formerly dormant triples across 19 tested states. The last two three-code seams fell to zero in isolation. Four blocked Vault joints remain on the finite fallback. Outside modified triangles 314 samples differed by one code. All off PNGs matched the original. The [calibration](local-linear.md) passed the 28 direct controls, eight dark checks and sampled floor and West brightness tests. This uses two prepared geometry layouts with runtime lighting. It does not qualify arbitrary geometry or resolve the ordinary point-shadow mismatch.

| 720p host ms | Original | Off | Lookup | Shared | Shared minus off | Paired P95 | GPU mean delta |
|---|---:|---:|---:|---:|---:|---:|---:|
| 4080 SUPER idle | 0.28494 | 0.25564 | 0.32899 | 0.32160 | +0.06595 | +0.2453 | +0.06365 |
| 4080 SUPER tour | 0.28887 | 0.26188 | 0.33225 | 0.89089 | +0.62902 | +0.7770 | +0.06579 |
| Duo 2 idle | — | 21.5366 | 37.1303 | 37.1398 | +15.6033 | +16.4136 | +15.6056 |
| Duo 2 tour | — | 22.948 | 38.898 | 38.886 | +15.938 | +16.964 | +15.933 |

The 48 desktop launches included 4,320 eligible selection-free frames for the three instrumented arms. Trial means for shared minus off were +0.06525 to +0.06664 ms idle and +0.62114 to +0.64176 moving. At door 150 the field reported 16,307,666 CPU and 450,768 GPU bytes. This excludes the full transient peak. The [Windows archive](resume-display-game.zip) SHA-256 is `786d30c54b1546ae37d0d06abb9d709eec2bef7ba1830d85328ca42e8a471dd0`. The archive manifest covers the executable, shared Windows/Android game.dat, APK and movie. All 36 timed phone launches were accepted. Separate paired image launches without identities were rejected and repeated. Lookup alone reproduced the slowdown, including +15.955 ms of opaque work for the live moving case. With every lookup and shared interval over 33⅓ ms, reject this implementation for the Duo 2. Restored R8 to the research package. The original and Unity packages kept their hashes.

```powershell
python -B tools/gi-production/triangles.py .cache/gi-display --local --snap --flip --finite --display-joint
python -B tools/gi-production/verify/gallery_replay.py --door .cache/gi-display-proof/door --tour .cache/gi-display-proof/tour
python -B tools/gi-production/verify/comparison/gallery.py --replay EXTRACTED/blocks.zip
python -B tools/gi-production/verify/comparison/unity/localgame_score.py --display-joint --replay docs/research/gi/p1/local-display-linear.zip
```

Use a fresh working directory for each build and capture. Follow [the game instructions](../../../../tools/gi-production/PLAY.md) for launches. The [three-engine movie](unreal-replay.mp4) separately uses the preceding finite cook. Its [Unreal timing](unreal-replay.md) and [HDR comparison](unreal-linear.md) show why matching geometry and positive probe activity alone cannot establish equivalent lighting.

## Predicting local triangles before the full loop

The [private reader](../../../../tools/gi-production/predict_cook.py) stores one 32-bit word per bin. At atlas construction it selects a potential containing triangle on either side of one diagonal using four barycentric probes. The fragment tests strict interior membership first. On failure the original ordered loop reuses those determinants at that triangle, leaving the nearest-edge correction, count bound and original ties intact. This still incurs variable searches. A possible interior error under arbitrary ill-conditioned geometry cannot be excluded from the fixture tests.

Both the original attempt and safety correction matched all six display-only stream hashes, 1,542 frames each. The first could misread a non-predictive table. The correction uses a distinct 0x50524544 marker at both ends, rejects reversed or degenerate triangles, and starts from an actual row member. Use the correction. [Evidence](resume-hints.zip) SHA-256 `0c9805c325833a744a690c8c150cbdb618d280c2d6cbcbba482c299f4fed7553` contains predict and hints respectively. The display video applies to both.

| Windows 1280 × 720 | Moving host mean / P95 ms | Idle host mean ms | Moving / idle GPU mean ms |
|---|---:|---:|---:|
| Display | +0.62902 / +0.7770 | +0.06595 | +0.06579 / +0.06365 |
| Predict | +0.70383 / +0.9288 | +0.04419 | +0.04384 / +0.04101 |
| Hints | +0.65393 / +0.8845 | +0.04148 | +0.04338 / +0.03977 |

Each row uses its own paired off controls in 48 launches. Hints shared host means were 0.912424 ms moving and 0.293713 ms idle. Trial increments ranged from +0.60761 to +0.71062 ms moving and +0.04110 to +0.04211 ms idle. The GPU increment dropped about one third, with no demonstrated total moving host improvement. The 36 instrumented launches each passed 120/120 selection eligibility. All 12 geometry inputs remained byte-identical. Hints add 5,496/4,272 bytes per sealed/open copy for 61,276/47,760 bytes of GPU directory and 137,132/123,616 bytes per full atlas. At door 150 the game reported 16,311,938 CPU and 463,584 GPU bytes. Startup probe construction is charged to the rebuild. It is outside the steady windows.

```powershell
python -B tools/gi-production/triangles.py .cache/gi-hints --local --snap --flip --finite --display-joint --predict
python -B tools/gi-production/verify/test_predict_cook.py
Copy-Item tools/gi-production/testdata/predict_test.go.txt .cache/gi-hints/gallery/kaiju/rendering/predict_test.go
Push-Location .cache/gi-hints/gallery/kaiju
go test -count=1 -run '^TestPredict' ./rendering
Pop-Location
python -B tools/gi-production/verify/comparison/gallery.py --replay EXTRACTED/hints/blocks.zip
```

The three Python and three Go test groups covered the marker, fallback, malformed geometry, large indices and all 21 charts in each layout. The paired APK contains the same game.dat as Windows. Device performance requires a separate trial.
