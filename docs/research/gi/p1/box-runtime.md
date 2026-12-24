# Gallery point shadows and GI on Windows

**The experimental player reproduces R8's indirect light with moving hard shadows.** It passes the short desktop diffuse cost checks. In a [separate calibrated run](box-linear.md) the shadowed direct pass met the diagnostic U3 comparison in all 25 powered poses. Native U3 still misses both openings. The Surface Duo 2 has yet to run this build.

[Watch the moving tour and partition](box-runtime.mp4) at a fixed 30 fps. Left is GI off with shadows, center adds diffuse GI, right isolates the bounce. The sharp floor and bench shadows respond to the point source. Blocky contact, visible angular shading and the R8 seam along the threshold remain. This is a hard point emitter with no penumbra. Judge cadence from intervals, never from the clip.

## Cost

Windows Vulkan on RTX 4080 SUPER, 1280 × 720 at both stages. Five arms, each mirrored within three blocks per route, reversing order in block two. Each launch measured 120 intervals, ticks 34–153, GPU sequences 33–152. Host mean and nearest-rank P95 use 720 differences paired by route, block, occurrence and tick. All times below are milliseconds. The first line gives absolute cost. Plain loads the new shader without a table. Off uses the same shader with shadows. Lookup freezes lighting. Shared updates lighting.

| Pair | Idle host mean / P95 | Moving host mean / P95 | Idle / moving GPU mean |
|---|---:|---:|---:|
| R8 off | 0.2604 / 0.4419 | 0.2691 / 0.4363 | 0.2080 / 0.2153 |
| Plain minus R8 off | +0.0011 / +0.2016 | +0.0008 / +0.2075 | +0.0026 / +0.0024 |
| Shadowed off minus R8 off | +0.0317 / +0.3120 | +0.0314 / +0.2339 | +0.0261 / +0.0299 |
| Shadowed off minus plain | +0.0306 / +0.2663 | +0.0307 / +0.2354 | +0.0235 / +0.0275 |
| Lookup minus shadowed off | +0.0111 / +0.2337 | +0.0091 / +0.1942 | +0.0133 / +0.0144 |
| Shared minus shadowed off | −0.0020 / +0.1232 | +0.7693 / +1.0877 | +0.0132 / +0.0143 |

Shared moving host means by block increased by 0.7217, 0.7535 and 0.8326. Absolute mean with shadows and GI was 1.0698 moving and 0.2901 idle. The small negative idle difference lies within noise. The 7,200 intervals retained full selection eligibility. All 5,760 instrumented samples recorded the expected shadow update number, zero without a table, one while stationary and the GPU sequence on the tour. The original executable has no such counter. A queued update cannot independently prove shader visibility. Image tests and HDR sampling provide separate checks. These windows omit cold construction, the partition change and blackout.

An independent decode checked all 1,542 panels in sequence at 640 × 360 each. No other arm was closer. The 107 dark states legitimately tie the two composite panels. The largest frame mean absolute difference from downsampled raw was 1.749 display codes. The loop matched at all nine repeat frames. The raw samples gained red at all 2,108,571 tested matte positions.

## Correctness and limits

* All 1,542 PNGs from the timed executable in capture mode matched the uninstrumented shadow trial byte for byte. All 514 isolated images matched original R8. All 514 plain off images matched R8 off. The 71 sealed and 36 blackout samples were black in isolation and unchanged from off in the composite. All 80 open and 327 lit samples responded. Across the two routes 140,066 sampled metal pixels stayed unchanged.
* Both earlier attempts inferred frame ownership from host diagnostics. One saw 10/60 updates and a second saw 9/60. The final reader matches each counter to its own timestamp slot. The [archive](box-runtime.zip) preserves the two rejected launch pairs and the final collection. The inner ZIP restores 24 original sampler declarations from the raw logs. All 60 logs and CSVs matched the raw files on replay. Independent pairing reproduced every result.
* The [trial](../../../../tools/gi-production/box_point.py) supports one view and lamp, with 23 axis-aligned opaque boxes certified from 276 triangles. Six faces of 16 × 16 angular cells hold conservative candidate bitsets for at most 32 boxes. A cross-multiplied interval test fixes a reciprocal rounding miss at a tangent. The CPU test of 403,158 camera hits found 119,941 blocked, 2.683 candidates on average and at most seven. The [HDR comparison](box-linear.md) covers 28 views. Those poses alone do not distinguish the tangent fix.
* The first shader failed selection eligibility on 120/120 intervals. The SPIR-V output analysis now recognizes the six-operand ImageFetch with an explicit, defined level and mask 2. Keep other unsupported masks and malformed forms conservative. No global bypass.
* On the tour the table used 6,912 RGBA8 bytes and three 8 KiB staging slots. Idle allocated one slot. The cache reports 20,256 CPU bytes. Add at least 6,912 bytes for the cloned pending payload during upload. These counts exclude host scene ownership, scratch, driver granularity and other renderer allocations. The private cook can abort on unsupported configurations. No general mesh, lifetime, peak memory, sustained or release verdict follows.

## Reproduce

Extract `.cache/Afterlight-Point-Windows.zip` into a fresh directory. Launch `tour-shared.cmd` or `door-shared.cmd`. Matching off and isolated launchers are included. Extract [the evidence](box-runtime.zip) for offline timing replay. The SHA-256 of the evidence ZIP is `5c50d0517834b4d57571a6fa0bbbfdc53c81f03ede5a4123622ad4f8679244cf`. See `ids.json` for executable, data, APK and movie digests, `parity.json` for concatenated PNG hash digests and `gi-proven-proof-replay.json` for the decoded image checks.

```powershell
$d = "tools/gi-production"
$out = Join-Path $env:TEMP ('point-' + [guid]::NewGuid().ToString('N'))
Expand-Archive docs/research/gi/p1/box-runtime.zip $out
python -B "$d/verify/comparison/box_timing.py" "$out/blocks.zip"
python -B "$d/verify/comparison/test_box_timing.py"
python -B "$d/verify/comparison/unreal/box_score.py" docs/research/gi/p1/box-linear.zip
```

For a fresh private cook use a new output directory. The recorded build applied the counter and slot edits by Go overlay to the corrected SDK. The generator now applies them in the new SDK. Reauthoring creates new IDs. Use the original unshadowed R8 player as the first executable.

```powershell
python -B tools/gi-production/box_point.py .cache/gi-point-repeat
Push-Location .cache/gi-point-repeat/gallery/src
go build -tags=surfacegi,uniformmaps -o ../build/game.exe ./
Pop-Location
python -B tools/gi-production/verify/comparison/box_timing.py .cache/gi-point-cost-repeat --collect .cache/gi-bary8/gallery/build/game.exe .cache/gi-point-repeat/gallery/build/game.exe
```

Use [Gallery capture](../../../../tools/gi-production/PLAY.md) with receiver adaptive, sampler temporal16 for tour and orders16 for door. Set AFTERLIGHT_BOX_SHADOW to on, then repeat off mode with the variable set to off. Run gallery_replay.py on the shadowed pair, compare original PNGs separately and encode the six streams with footage.py. The calibrated Studio copy, images, playback and timing are distinct runs.
