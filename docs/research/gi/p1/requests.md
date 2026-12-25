# First live triangle requests

Windows, RTX 4080 SUPER, 1280×720. Local changes on `97ec07f8d`. The question was whether original triangles could replace the [full-resolution face ID and tile grouping](visible-game.md) while retaining the same rigid coverage, hidden donors, light response and display binding. Keep the original executable and archive per scene as a control.

## What the game does

The [GPU request pass](../../../../src/rendering/surface_requests_vulkan.go) uses the original positions, transform sequence and draw order. Draw depth first with LESS, marking winners in stencil. A second draw uses early depth EQUAL and clears the stencil bit on the first passing fragment. Its [fragment shader](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_request.frag) computes a direct address from the original triangle and its world coordinates, then requests the covered point closest to the center with an atomic minimum. Ties use pixel order. No face image, transfer from a color attachment or workgroup tile search.

The [address layout](../../../../src/rendering/gi/firsthit/requests.go) has one range per placement-expanded face. Each bin owns a score, query index and inverse face index. It costs 409,200 / 449,904 / 3,822,384 extra bytes before padding in Gallery, textured and Nocturne. The 12-bit distance score and 20-bit pixel index limit this trial to 1,048,576 pixels. Reject unavailable fragment stores, incompatible depth/stencil, overflow, malformed support or invalid shader interfaces. A supported frame starts with all bins empty.

[Assignment](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_assign.comp) tests the finite contacts and ambiguous triangle prisms on each proposed connection. A failed connection requires a private query. This compute step still runs per pixel, and the [publication step](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_publish.comp) still fills both full-size incident planes. Charge them in full. The transport control still uses 32 world directions and original hidden geometry. One value per group is a discontinuous approximation. Check it in motion.

## Integrated Windows results

All three scenes passed disk validation before and after installing the renderer in separate test copies. Gallery has 25 entities, five components and 5/5 editable project materials. Textured has 27, five and 6/6. Nocturne has 16, four and 2/2. No edits to the base Stage content or artist settings. Recheck live authoring with the selected renderer before claiming an exit.

| Scene | Retired sites | Reported GPU bytes | Powered gains | Exact blackout |
|---|---:|---:|---:|---:|
| Gallery | 493–3,056 | 12,937,104 | 327/327 | 36/36 |
| Textured | 493–3,823 | 13,248,832 | 327/327 | 36/36 |
| Nocturne | 27–30,891 | 25,727,040 | 327/327 | 36/36 |

All 1,089 disabled RGB digests matched the preceding vis1 control. Each mapped-zero tour used the same player and archive as its live tour. All 1,089 zero frames matched disabled. The 151-pose partition check gave 71 identical sealed frames and 80 positive open frames with a gain of 37,186,538 summed RGB codes. Correct switches at 41, 81 and 121. Retired counts lagged by three ticks, 1,437 closed and 2,226 open. Switch uploads 321,120 and 319,760 bytes. Ordinary warm updates uploaded 2,208 bytes. GPU figures exclude the 3,145,728-byte shadow cube, base resources, host support, in-flight retirement, transient peaks and driver overhead. No sustained or qualification verdict.

The first Nocturne invocation began on the older executable while the game archive was locked. The textured launch was attempted before its player was ready. Exclude both A attempts. Rebuild Nocturne after the lock clears and verify each B capture against the final game and archive digests. Only Gallery uses the A live digest record. No phone run of this renderer pending owner Play Protect review.

## Response and motion

On a validated control copy only one of 385 entries changed, the Gallery Stage. The same executable with Vermilion black verified [the hidden donor](visible-game.md#hidden-reflector) over the same 37,373 pixels. Red increased on 37,063, with mean RGB8 attribution (+11.46, +0.90, +0.32). All 220 hidden-panel direct controls matched. Display code differences do not measure linear energy.

Independent replay checked all 726 native Gallery images. The EastPier 16-pixel grid P95 dropped from 5 to 1, but the 25 cm patches now have obvious rotated boundaries. [Projecting the actual bin edges](../../../../tools/gi-production/verify/visible_bins.py) found 14,656 crossings on EastPier. The jump at P95 was 8 display codes versus 1 across 29,312 nearby control pairs. The original triangle diagonal still jumps by 12 versus 1 nearby. At (1.86, 1.38, −2.325), ticks 117–119 held disabled red at 100 while live red changed 156 → 129 → 156. Reject this image in motion. Fixed world addresses alone cannot correct a piecewise constant signal or changing donor samples.

The [independent assignment test](../../../../src/rendering/gi/charts/firsthit_request_test.go) used CPU depth winners and packed scores, then invoked the assignment compute shader. All six public poses passed distance, original face and obstruction checks. Tick 61 Nocturne needed 11,048 occupied bins plus 17,890 private sites. The maximum position discrepancy across poses was 0.131 mm. This test also checks overflow and invalid requests. It does not prove that the fragment pass issues identical requests to the CPU raster.

## Short timing controls

Each row uses one moving and one stationary block of four 120-frame arms after 32 warm frames per launch, with no capture readback. Each compares against the disabled game from the same release binary. Units are ms per frame.

| Scene | Live mean Δ | Live paired P95 Δ | Live GPU mean Δ | Live idle Δ | Zero mean Δ | Zero idle Δ |
|---|---:|---:|---:|---:|---:|---:|
| Gallery | 0.313 | 0.387 | 0.352 | 0.324 | 0.138 | 0.133 |
| Textured | 0.407 | 0.498 | 0.453 | 0.441 | 0.130 | 0.142 |
| Nocturne | 6.118 | 7.966 | 6.084 | 6.160 | 0.239 | 0.236 |

The first two short moving screens fit. Nocturne misses by 5.118 ms mean and 6.466 ms P95. Even mapped zero misses every stationary limit. Nocturne leaves about 0.761 ms mean for the world update under these conditions. The two blocks do not isolate exact solver cost. Reject tracing 32 directions per active query for every frame.

## Guarded interpolation

**Keep the wall improvement. Reject this update as a production solution.** The Windows field1 build on the same machine and original scenes used `KAIJU_GI_REQUESTS=2`. [Packet tracing](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_packet.comp) gives eight lanes to each receiver and shares the same 32 cosine directions in each tangent frame. [Filtering](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_filter.comp) considers four neighboring bins. A tap across the common longest edge requires an exactly planar convex [pair](../../../../src/rendering/gi/charts/planar.go) in one chart on one placement and clear contact checks on both faces. A private point stays private. This build still used the nearest visible point to each bin center.

The three projects passed disk validation before and after SDK installation, with unchanged counts of editable materials and components. Across 1,089 paired poses all off digests matched the previous build, mapped zero reproduced off, all 981 powered frames brightened and all 108 blackout frames matched off. For each scene both arms used the same executable and archive. The partition gave 71 exact sealed and 80 positive open frames with all three switches correct. The door still triggers a rebuild. All 220 hidden direct controls matched. Only the Stage changed among 387 archive entries. The red contribution on EastPier dropped from 11.46 to 1.95 RGB8 codes averaged over 37,373 pixels, with 19,058 red increases. This is a warning about undersampling. It does not establish the correct linear red value.

Over the 363 paired Gallery PNGs, EastPier P95 jumps dropped from 8 to 1 at the 14,656 projected bin crossings and from 12 to 1 at the diagonal. The peak temporal change metric dropped from 27 to 3.5. Independent inspection found a new failure. The [fixed world patches](../../../../tools/gi-production/verify/visible_pulses.py) on the shaded Atrium floor and lit Bench registered peak temporal deviations of 6.66 and 5.83 codes at ticks 312 and 310. Their earlier controls gave 2.41 and 0.14. The floor's 9×9 red mean alternated between about 93 and 99 for seven frames while direct stayed within 46.20–46.31. Test both patches on every replacement.

| Scene | Live moving mean / P95 Δ ms | Live idle Δ ms | Zero moving / idle Δ ms | Saved error / brightness |
|---|---:|---:|---:|---:|
| Gallery | 0.486 / 0.564 | 0.485 | 0.298 / 0.304 | 7.11% / 101.74% |
| Textured | 0.694 / 0.789 | 0.763 | 0.325 / 0.393 | 7.02% / 100.40% |
| Nocturne | 3.016 / 4.033 | 2.787 | 0.364 / 0.331 | 30.66% / 99.41% |

Same short protocol as above. Nocturne leaves 0.636 ms moving after zero. A 3.102 ms reduction over the previous live mean still leaves a 2.016 ms miss. Every idle arm fails. The right column measures the solver at independent public tick 12 receiver points before spatial reconstruction. Nocturne reference standard error was 1.04%. A near-correct total hides large local errors. The [GPU packet tests](../../../../src/rendering/gi/charts/firsthit_test.go) check partial groups, exact recovery, movement, blackout, traversal failures and the explicit emitter. Sealed and open emitter errors were 2.93% and 3.10% with all positive and dark controls intact. A passing regression test reports, and does not waive, the Nocturne screen failure.

[Replay records](packets.zip) use the same commands as above with `field1` and arm A throughout. For PNGs replay `verify/visible_film.py .cache/gi-field1-gallery`, then `verify/visible_bins.py` and `verify/visible_pulses.py` with that path and `--comparison .cache/gi-req1-gallery`. For the Vulkan checks use the first-hit environment and `go test -count=1 -v ./rendering/gi/charts -run '^(TestFirstHitFilterGPU|TestFirstPacket)$'`. The [nine filter tests](../../../../src/rendering/gi/charts/firsthit_filter_test.go) include cuts on either side and invalid neighbors. Their source includes an additional range and reciprocity check added after the field1 player build. The packaged field1 build relied on the immutable CPU pairing. Preserve the saved player identities for that distinction. No claim of sustained performance, device parity or live editor verification.

## Fixed sample positions

[Watch Gallery with GI off on the left and live on the right](anchors.mp4). Each half is 1280×720. All 363 submitted frames play at 30 fps. This capture uses readback for inspection only. It shows the test scene and a partial first-bounce solution. The unlit openings and sharp shadows still need comparison with references.

The second motion comparison uses the same field and rays. [AnchorRequests](../../../../src/rendering/gi/firsthit/requests.go) computes an interior barycentric pair for the portion of each bin inside the original triangle. Two 8-bit weights fit above the 16-bit face ID. Keep the covered point if quantization leaves the bin or triangle, or its path to the proposed point is unsafe. Independently check every dependent pixel against the selected position. Interpolation tap weights now taper between 22 cm and 25 cm. There is no additional buffer. The combined test cannot attribute improvements to either change alone.

On Windows the anchored Gallery player used the same command as field1 on a fresh SDK. At ticks 307–313 peak fixed-world deviations dropped to **0.19 on Atrium and 0.25 on Bench**, from 6.66 and 5.83. The diagonal and bin boundary P95 remained 1. There were 327 powered gains and 36 exact blackout frames. All 71 sealed and 80 open poses passed, including the first changed frames. The same off-screen reflector test still produced only 1.95 codes of mean red on EastPier with 18,589 red increases. This fixes the two observed pulses while leaving the strength of the hidden bounce unresolved.

The Gallery short moving mean / paired P95 / idle increments were 0.523 / 0.601 / 0.561 ms. Mapped zero cost 0.332 / 0.388 / 0.341 ms. The live moving mean rose by 0.037 ms over field1 and idle still misses. Do not select the build. Preserve the stability evidence and shader controls. This second round closes this comparison. The same 363-pose off, live and mapped-zero checks also passed on Windows textured and Nocturne. All 1,089 off digests matched req1 and all zero digests matched off. The textured live moving mean / paired P95 / idle increments were 0.761 / 1.092 / 0.859 ms and Nocturne 3.394 / 4.477 / 3.262 ms. Their respective zero means in motion were 0.399 and 0.408 ms. All idle arms missed. Before promotion check both additional scenes visually in motion, mobile support, weighted support near changing contacts, total memory and linear error.

[Independent GPU assignment](../../../../src/rendering/gi/charts/firsthit_request_test.go) on six public poses compared the two versions with the same CPU depth winners. The 5,133,277 audited segments including moved winning pixels gave zero unsafe contacts and no observed blocked links. Nocturne tick 61 still required 17,791 private queries alongside 11,048 regular bins. Run `TestAnchorRequestGPU` with the same Vulkan settings. [Saved data](anchors.zip) includes the guard replay, original logs and measurements. Use `anchor1` as the prefix and `field1` as the PNG comparison.

## Lamp sampling

**Reject both 16-connection estimators.** The [controlled point-light calculation](../../../../src/rendering/gi/charts/visible_source_test.go) determines whether a lamp can locate important donors missed by 32 receiver directions. Use 4,096 stratified directions from the lamp and 16 cosine directions at each receiver. Evaluate true first hits, textured reflectance, lifted shadow tests and both proposal densities in donor area. Select 16 lamp connections proportional to their predicted contribution, correcting for selection probability. Test exact visibility to each selected endpoint. Keep all dark samples. The exhaustive control evaluates all the same lamp hits. Both calculations grant free candidate scoring and sorting. Neither measures time in play.

| Tick 12 | Gallery error / brightness | Textured | Nocturne | Lost positives |
|---|---:|---:|---:|---:|
| By luminance | 4.46 / 99.61% | 5.11 / 101.42% | 11.01 / 98.73% | 1 of 40 Nocturne |
| Eight azimuth sectors | 3.07 / 100.34% | 5.11 / 100.14% | 10.38 / 100.77% | 0 |
| Exhaustive connections | 0.66 / 100.02% | 0.66 / 99.84% | 9.02 / 98.62% | 0 |

At the lost Nocturne floor point 69 of 396 connections were visible, but every chosen connection was blocked. The second round assigned one draw per occupied azimuth sector, then allocated the remainder to the largest contribution per assigned draw. This recovered the point. Both methods passed the sealed and open divider, black reflector, blackout, movement and relight controls.

The wider check used six independent public pixel, reference and lamp sequences of 300 points per scene, 8,192 reference rays per point and fixed receiver and selection scrambles. The sector method passed all Gallery and textured repeats, with maximum error 3.98% and 5.19% respectively. In Nocturne it lost **4 of 1,800 positives**, missing repeats 0, 1 and 3. Brightness also fell to 94.86% in repeat 5. The exhaustive arm retained every positive at 7.43–9.05% error and 96.24–102.43% brightness. These views had no reference-zero samples. Use the separate partition tests for darkness. The loss arises in selecting visible connections, even with a fully evaluated proposal pool. A dense one-bit visibility table would add 16 MiB at 32,768 × 4,096 to the existing 25.7 MB GPU allocation.

Use the chartcheck inputs with `KAIJU_GI_VISIBLE_REF=1` and `go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleSource(Divider)?$'`. The first run leaves `KAIJU_GI_SOURCE_SECTORS` unset. Set it to `1` for the second. Also set `KAIJU_GI_AREA_DENSE=1` and select `^TestVisibleSourceDense$` for the repeat set. See `gi-lamp1*.log` and `gi-lamp2*.log` in [the same archive](anchors.zip). Read the rejection flags even when the tests themselves pass.

## Tree selection and extra visibility work

The [spatial light tree](../../../../src/rendering/gi/charts/visible_lighttree_test.go) groups current lit lamp hits by spatial order. It uses geometric moments to choose a branch, keeps nonzero probability for every lit donor and weights the result by the actual selection probability. Retain the 16 cosine samples. Take two independent eight-draw estimates of the lamp contribution. When the first estimate and cosine term are both zero, [compute the second term exhaustively](../../../../src/rendering/gi/charts/visible_repair_test.go) to find the missed paths. The first estimate still counts in the average.

Reject the tree. The 40 Nocturne points retained every positive but gave 19.82% error at 98.17% brightness. Gallery and textured gave 15.47% and 18.20% error. Nocturne's six larger samples missed at 26.24–37.59% error. The moved lamp case took 1,799 additional checks for two repairs in 40 points. A sealed divider phase needed 4,896 extra checks for 12 dark points out of 24. These samples rule out relying on rare, cheap exceptions. They are not full-frame time measurements. The tree alone uses up to 556,992 bytes of estimated packed storage. Replay the lamp commands above with `KAIJU_GI_SOURCE_TREE=1` and no sector setting. See `gi-tree1*.log` in the anchor archive.

## Reproduction

Extract [the records](requests.zip). Replay `android/visible_pixels.py --replay FILE` with `gi-req1-gallery-tourA.json`, `gi-req1-textured-tourB.json`, `gi-req1-nocturne-tourB.json` and each `zeroA` file. Use `desktop_visible_cost.py --replay DIR` with each `costA` and `costZeroA` directory. See [partition replay](visible-game.md#replay) and substitute `req1` for `vis1`. For the independent assignment replay use the [first-hit test environment](firsthit.md), then run `go test -count=1 -v ./rendering/gi/charts -run '^TestRequestGPU$'`.

Use [the project runbook](../../../../tools/gi-production/PLAY.md) with a freshly generated editor, SDK and the matching stock shader archive. For this comparison set `$env:KAIJU_GI_REQUESTS="1"` as well as `$env:KAIJU_GI_VISIBLE="1"` in a fresh Windows PowerShell process. Keep the same 32 rays, chart receiver, original geometry and ordinary shadows. The earlier tile control leaves the request option unset. The initial logs identify the binary and archive, with the resource and site counts as additional witnesses. They lack a separate algorithm field. Keep the build commands and environment with the evidence.
