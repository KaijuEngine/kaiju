# Afterlight recovery trial

**P1 remains open.** The area sampler passes the isolated emitter test and fails two brightness checks in the actual Gallery. The display probe preserves desktop coverage but appears to shift cost into the disabled shader. Keep both as diagnostics. The fixed atlas and live area samples were separate experiments. Neither is a production default.

Run from the repository root at fadc0d798 plus the trial changes. Compare the retained cosine control and area samples with independent finite emitter integration. Keep lamp visibility and material evaluation separate. Replay the floor, EastPier, hidden reflector and partition checks without changing the scene. For display, move invariant decisions to vertices and reuse the existing PBR response to avoid repeated per-pixel work. Test the static lower bound before paying for updates.

Use the [desktop](../../../../tools/gi-production/PLAY.md) and [Android](../../../../tools/gi-production/android/README.md) runners for off, remap, lookup and updates. Use matched 720p idle and tour blocks with one timing job per machine, retaining the original game, frozen texture and adaptive controls. Reject unstable comparisons as evidence of a win. Rerun validation and check the [acceptance contract](../ACCEPTANCE.md) before advancing.

From src run `go test -count=1 -v ./rendering/gi/incident -run TestIndependentFiniteDonor -args -incident.rays=168` for the original cosine control.

## Area sample comparison

Round one passed the finite donor at 168 rays, with 0.733% worst channel error. In the [Gallery](area-first.txt) all three floor poses were too bright by 5.74–8.28% with exact lamp shading and bilinear filtering. The retained field alone occupied 29,446,460 bytes. The short sets of area samples repeated an asymmetric pattern. For three samples the second coordinate averaged 0.4167 on a uniform patch. Round two stratified both axes for every count with the same directions budget, scenes, visibility and error screens. The predeclared rule rejected a miss in either check. Both rounds are closed.

The [sampler](../../../../src/rendering/gi/incident/area.go) allocates samples by estimated projected area. A pair of triangles sharing a rectangular diagonal can use one rectangular sampling domain. The first actual intersection determines the material and lighting. An intervening surface blocks the area sample. Cosine samples retain angular support for large nearby surfaces and crowded sets. Combine both densities at the hit. The resulting weights are for the first term only. They have no demonstrated gain bound for recursive transport.

The [finite test](area-tests.txt) passed eight lit configurations with worst RGB error 0.9468%. Both sealed configurations stayed black. The [independent Gallery comparison](area-final.txt) matched all 276 triangles, all material factors and all 138 sampled quad diagonals for the new arms. The reference is integrated separately and never enters gameplay.

| Incident luminance bias | Old cosine exact | Area exact | Area shared |
|---|---:|---:|---:|
| Floor 1 | −14.47% | +6.30% | +5.04% |
| Floor 46 | −2.27% | +3.63% | +2.69% |
| Floor 101 | −13.49% | +6.10% | +5.09% |
| Plinth | +0.95% | −0.96% | −2.35% |
| Reopened partition | −5.96% | +1.58% | +2.28% |

These are bilinear point diagnostics. Both sealed Gallery probes were black. At EastPier the reference change was +0.00012181 and the area changes were +0.00013671 exact and +0.00009537 shared. Two floor poses still missed the 95–105% engineering screen. These checks cannot establish whole-image equivalence. The actual adaptive game uses triangular interpolation. Its shared floor biases were +5.16%, +2.81% and +5.21%.

## Dynamic game on RTX 4070

[Side-by-side motion](area-motion.mp4) shows GI off on the left and shared area on the right. Both use frames 10–372 of the same deterministic simulation at 1280 × 720 each, encoded at 30 updates per second. Capture and timing ran separately. The moving lamp and camera use the saved project components. The reference mesh subdivision remains a coverage control.

Independent verification found a warmer plinth and floor, weak contact shading and visible jagged edges. Every lit frame had at least 825,590 pixels change by more than one code. During blackout 35 of 36 frames still differed at one or more pixels. The [frame counts](area-frames.txt) show 151 differences above one code with a maximum of 112. Columns are frame, changed pixels, pixels above one code, maximum channel difference and summed signed RGB differences. Both runs repeated frames 10–12 exactly at 370–372.

| 720p tour, 720 matched frames per arm | Mean host delta | Paired P95 | CPU recording delta |
|---|---:|---:|---:|
| Frozen area | +0.025 ms | +1.435 ms | +0.006 ms |
| 35 cm sharing | +0.570 ms | +1.702 ms | +1.218 ms |
| Exact lamp segment per hit | +21.033 ms | +22.810 ms | +21.524 ms |

[Summary](area-desktop.json) and [raw blocks](area-desktop.zip) cover three mirrored trials per route with 32 warm and 120 timed ticks per block. Off averaged 1.086 ms during motion. Shared moving trial deltas were +0.477, +1.041 and +0.192 ms. The shared idle delta was +0.036 ms with trial means from −0.261 to +0.246 ms. That spread makes the idle verdict uncertain. CPU, GPU and presentation overlap. The host figures measure submissions.

The shared game reported 31,930,868 CPU and 993,936 GPU bytes. Together they exceed 32 million bytes before including temporary storage, the full engine footprint and retirement. At tick 60 it had 6,228 sites, 10,027 shared donors and a 74,736 byte upload. The exact game reported 29,537,640 CPU bytes. Both processed all 276 faces. No new sustained run was justified by these results.

## Display isolation

The [fused builder](../../../../tools/gi-production/filtered.py) uses the committed SDK source in a disposable folder. It reads the GI mode at vertices, interpolates a constant enable value across each triangle and shares the environment diffuse response with the atlas lookup. The earlier probe evaluated a second Fresnel approximation when reflections were enabled. Multiplication by the current material response remains separate from ambient occlusion and sky scaling. Like the [older diagnostic](filtered.md), this version borrows the last shadow sampler and makes no dynamic texture uploads.

The first build rejected all 23 draws because the eligibility check expected a fragment storage binding. Discard those results. The corrected build checks the vertex binding at capture, descriptor selection and draw time. The five cooked materials use vertex binding 12 and a fragment texture read at binding 2 index 19. Both zero controls matched the original game byte for byte in the idle view and all 363 moving frames. The filled atlas changed 895,657 idle pixels and preserved all 20,425 masked metal pixels. Compared with the prior filled atlas, 370,859 of 334,540,800 moving pixels changed by more than one code, with a maximum difference of three. The frozen field stays lit through blackout by design.

The [desktop result](fused-desktop.json) and [blocks](fused-desktop.zip) show mean lookup minus off of −0.024 ms idle and −0.169 ms moving. Median differences were +0.0025 and −0.0393 ms. The negative means are within trial noise. Treat the off shader as a changed control.

## Surface Duo 2

The [phone trials](fused-duo.json) used Android 12, the Adreno 660 and a centered 1280 × 720 output and raster. All 48 accepted blocks used the same APK. The [raw archive](fused-duo.zip) retains four rejected incomplete log blocks. Each replacement passed token, resolution, site count, revision, tick and pass total checks. [Pass totals](fused-passes.json) and [half trials](fused-checks.txt) separate opaque from combine.

| Route | Fused off | Fused lookup | Paired mean | Paired P95 | Opaque increment |
|---|---:|---:|---:|---:|---:|
| Idle | 27.585 ms | 27.643 ms | +0.059 ms | +0.801 ms | +0.039 ms |
| Tour | 28.903 ms | 29.025 ms | +0.122 ms | +0.998 ms | +0.096 ms |

The idle ratio of opaque to combine was 0.948–0.955 in both modes, compared with 0.80–0.82 for the [earlier disabled shader](filtered-checks.txt). A small within-build increment can hide a higher baseline. The trial gives no sustained, dynamic publication or physical 2020 verdict.

After the image tests the runner restored the ordinary P1 APK `5a8a213c…` and repeated `short --receiver adaptive --size 720p --modes off --routes idle tour`. The [twelve off blocks](ordinary-off.zip) averaged 25.830 ms idle. The frozen lookup was 1.813 ms higher across builds. The [ordinary opaque pass](ordinary-off.json) averaged 11.368 ms idle versus 13.400 ms with the new shader disabled and 13.439 ms with lookup. Idle combine averaged 14.370, 14.090 and 14.112 ms respectively. Even the disabled diagnostic incurred a larger opaque interval. The ordinary build includes the P1 integration. No fresh pre-P1 build was measured.

The ordinary tour averaged 34.001 ms with combine at 18.216 ms, versus 14.096 ms for combine in the frozen tour. These sequential builds had different timing conditions. No precise cross-build increment or speedup follows. Neither this test nor the earlier runs establish a 0.3 ms idle path. After the last run Afterlight was stopped and the installed APK hash verified. No device settings changed.

After timing, the [first pixel comparison](fused-pixels.json) found 157 black-texture pixels differing by more than one code and 892,650 such pixels with the filled map. The [repeat](fused-repeat.json) showed a 160-pixel difference even between two GI-off launches, localized to a 16 × 10 rectangle. One black-texture capture had the identical hash as the first off capture. The full atlas is visibly active. Exact mobile coverage remains unresolved. Use [receiver_pixels.py](../../../../tools/gi-production/android/receiver_pixels.py) with the explicit serial and diagnostic APK. It reads the actual Afterlight frame bounds on the dual-panel display and rejects unstable off comparisons.

## Authoring and verification

Initial saved game validation timed out once. A repeat with the absolute path passed. The original game, adaptive source, freshly generated display project and restored disposable copy each validated with 25 entities, four components, five editable materials of five and zero issues. The source Gallery and artist assets were unchanged. The [headless round trip](recovery-authoring.json) used the [documented scripts](../../../../tools/gi-production/PLAY.md#authoring-evidence). Separate editor processes read back Plaster roughness 0.38 then 0.86, Plinth X −1.3 then −0.95, Stone filtering Nearest then Inherit, manual key M then Space, and lamp stroke 0.35 then 1.25. After 45 Play steps the lamp reached Z 2.4497867 then 3.3492384. Saved and headless Stage checks passed after restoration. This tests the ordinary Play build. Manual window inspector tuning remains unverified. No authoring exception was used.

Run `go test -count=1 ./rendering/gi/incident ./rendering ./materials` from src and `python -B tools/gi-production/android/test_session.py` at the root. All three packages and eleven runner tests passed with Go 1.27.5 and Python 3.11. Independent verification reproduced all 154 historical reference and control lines, all 5,760 dynamic desktop ticks and all frame counts. The Android build still warns about deprecated NDK APIs.

The 720p production preview and restored Play checkpoint both showed the entrance, tiled floor, art, plinth, metal and bench. The camera and lamp moved in Play and the metallic highlight changed. There was no missing or visibly clipped scenery at those two poses.

## Review

1. The finite source test now passes under the existing cap. The complete game remains below the quality objective.
2. The hidden reflector lights the plinth in motion. The area sampler brings the frame 101 floor closer to the reference but changes its error from too dark to too bright.
3. Quality at equal cost remains unproven. The new field takes up to 168 directions per site versus the previous 32. The fused shader also changes material response.
4. Dense first-hit storage, lamp visibility and absolute opaque cost still prevent qualification. The regular game needs better contact shading and verified point shadows.
5. Preserve ordinary rasterization and world-space illumination. A clean design should avoid charging every pixel for an inactive branch or reserving storage for every missed ray.
6. Keep the original and disabled builds, area and cosine controls, independent integrals and the original-triangle coverage check. Keep GI disabled by default.
7. A further change of mechanism is justified. Codex owns the open dependency. Establish a new bound for compact visible paths with source-aware refinement and a separately selected material pipeline. Include construction peaks, exact shadows at discontinuities and the actual disabled cost. [Implement and retest alternatives](../RESEARCH_PROTOCOL.md#recover-from-a-failed-check) until an integrated path passes the P1 checks, then continue automatically to P2.

## Reproduction

Use fresh directories. To replay the measured dynamic game with the same archive, start with the validated adaptive project from [P1](adaptive.md). The saved Stage and all materials stay unchanged. For a fresh export use the [standard workflow](../../../../tools/gi-production/PLAY.md) instead. Runtime controls remain in Afterlight.

```powershell
python -B tools/gi-production/verify/truth/truth.py --area
.\kaiju-gi-live.exe validate --project "$PWD/.cache/gi-adaptive"
New-Item -ItemType Directory .cache/gi-area-game
Copy-Item -LiteralPath .cache/gi-adaptive/src -Destination .cache/gi-area-game/src -Recurse
Copy-Item tools/gi-production/gameplay/*.go .cache/gi-area-game/src/gameplay/
New-Item -ItemType Directory .cache/gi-area-game/build
Copy-Item .cache/gi-adaptive/build/game.dat .cache/gi-area-game/build/game.dat
Push-Location .cache/gi-area-game
go work init ./src ../../src
Set-Location src
go build -tags=surfacegi -o ../build/game.exe ./
Pop-Location
python -B tools/gi-production/receivers.py .cache/gi-area-game/build/game.exe .cache/gi-area-desktop --area
```

To play the measured game from the root, set `$env:AFTERLIGHT_RECEIVER='adaptive'`, `$env:AFTERLIGHT_SAMPLER='area'`, `$env:AFTERLIGHT_ROUTE='tour'` and `$env:AFTERLIGHT_MODE='shared'`. Run `.cache/gi-area-game/build/game.exe`. For the control use `off`. Set `AFTERLIGHT_CAPTURE` to a different absolute directory per arm to save the 363 frames. Clear these settings before other runs.

For the static shader probe, use a shell without Afterlight variables. The builder archives the original SDK at fadc0d798. Verify the atlas hash against [the old experiment](truth.md).

```powershell
python -B tools/gi-production/verify/truth/truth.py --atlas .cache/gi-filtered-atlas.rgba
python -B tools/gi-production/filtered.py engine --fused
python -B tools/gi-production/author.py .cache/gi-fused-display/probe.exe .cache/gi-fused-game
python -B tools/gi-production/filtered.py gameplay --fused
.cache/gi-fused-display/probe.exe validate --project "$PWD/.cache/gi-fused-game"
python -B tools/gi-production/desktop.py live --engine .cache/gi-fused-display --project .cache/gi-fused-game --build-only
python -B tools/gi-production/receivers.py .cache/gi-fused-game/build/game.exe .cache/gi-vertex-desktop --filtered
python -B tools/gi-production/android/build.py session --filtered --project .cache/gi-fused-game --engine .cache/gi-fused-display --reuse-archive --output-dir .cache/gi-vertex-apks
```

For Android use the [session runner](../../../../tools/gi-production/android/README.md) with the explicit Duo 2 serial, model and new APK. Use `--receiver filtered --size 720p --modes off live lookup shared --routes idle tour` for short trials. Follow the [PNG replay instructions](filtered.md) with the new executable. The measured executable was rebuilt as vertex.exe after the eligibility fix using the same shader archive.

| Measured artifact | SHA-256 |
|---|---|
| Area game.exe | `c145ddd7ff1f59fc290ef627a2f1121765b54cf560bfbe65a7d19e3fd6af8ebe` |
| Area game.dat | `e39c54093586516f7499af472897356a10be18ffe6dc3dce1f5db8b8769a8b61` |
| Fused vertex.exe | `31aa8f244fea7e256a9b335038932d1f4aeb6e3849527a28a3c7964f8f0a0224` |
| Fused game.dat | `4c9e038284e2a386a7cd2ee3e66dc02db4acc4d1bafa625b96789e0966dfa453` |
| Fused session APK | `655d46e3a79f5ab71ab9d366fb00f3e7b2cb32997d51e176c64c2c3d68f82b28` |
