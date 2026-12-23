# GI handoff · Production implementation

**Owner authorization.** Brent approved the complete [P1–P6 roadmap](ROADMAP.md) with automatic continuation between independently verified, runnable outcomes. Work through them in order. On failure, immediately run the [recovery loop](RESEARCH_PROTOCOL.md#recover-from-a-failed-check) until the dependency passes. Keep the [architecture](ARCHITECTURE.md), [budget](BUDGET.md) and [acceptance contract](ACCEPTANCE.md) in view. Changes to scope or targets, glossy target review and authoring exceptions remain owner decisions. Experiment 32 remains superseded.

## Active work after a847b9dea

Resume P1 from the [recovery evidence](p1/recovery.md). The comparison limits below closed the tested designs. Continue with a new approach without waiting for another approval. Recalculate storage and shadow costs from the 32.925 MB shared result. Test compact storage for visible paths and refine sampling where bright sources are missed. Isolate the cost of a separately selected GI shader against the ordinary disabled pipeline. Resolve repeatability of the Android off image before judging parity. Keep the original triangles, replay the two failed floor poses and blackout, and measure the integrated game in motion and at idle. Apply the recovery loop again to any remaining miss.

## Prior comparison from fadc0d798

Brent reconfirmed execution through P6. Codex owns P1 recovery on the RTX 4070 and authorized Surface Duo 2. Keep Afterlight and the earlier APK as controls. Before changing the solver, retest the independent donor with area sampling of facing surfaces under the existing ray cap. Test an original-triangle receiver that moves mode and address decisions out of fragment shading and shares material evaluation. Reject a quality ceiling failure or a display lower bound without headroom. Each comparison gets at most two matched rounds or one engineering day, whichever comes first. Preserve the 5% donor limit, sealed and reopened controls, idle and motion targets, coverage, peak memory and authoring requirements. See [recovery trial](p1/recovery.md) for commands and evidence.

Both area comparisons are closed. The [final result](p1/recovery.md) passes the finite donor but misses two floor poses, memory and desktop moving P95 with sharing. The live [motion replay](p1/area-motion.mp4) pairs off on the left with area sharing on the right. It uses the prior adaptive mesh for diagnosis only.

The local `.cache/Afterlight-Area-Windows.zip` contains the measured binary and archive. Extract and run `shared.cmd` or `off.cmd`. The [separate shader test](p1/recovery.md#surface-duo-2) averaged 27.643 ms idle versus 27.585 ms with the new shader disabled and 25.830 ms with the ordinary session disabled. The last comparison spans APKs. A repeated off image differed by 160 pixels on Android. Keep both new paths diagnostic. The [review](p1/recovery.md#review) explains what evidence would reopen the design.

## P1 verdict

**P1 remains open.** [Afterlight](../../../tools/gi-production/PLAY.md) demonstrates runtime first-bounce lighting through the ordinary renderer on desktop and Android. The [P1 report](p1/README.md) records two blockers for P2. Displaying the light exceeds the mobile idle allowance, and the sampled field misses important lighting paths. Keep GI disabled by default. All comparisons below are closed.

Codex coordinated this work from `c5c04c9b6`. All timing jobs have ended. After owner review of the Android prompt, the new runner used one verified APK per build family. The Duo 2 was restored to the ordinary session APK `5a8a213c…` and Afterlight was stopped. No phone settings were changed. The local `.cache/Afterlight-Adaptive-Windows.zip` contains the measured executable and game.dat. Rebuild the SDK to include the later UI isolation fix.

## Results that govern the next decision

| Comparison | Evidence and decision |
|---|---|
| Original and spatial | The [first 1892 × 1344 trial](p1/README.md#physical-android-comparison) measured 72.31 ms disabled and 92.88 ms with frozen spatial lookup. The fragment directory walk alone exceeded the budget. Retain the spatial path and exact-hit shading as controls. |
| Uniform subdivisions | [Six intervals](p1/ideal.txt) lost 14–16% of ideal floor brightness. [Thirteen](p1/ideal-13.txt) passed 15/15 cases but required [33.79 MB of partial storage and 1.218 ms extra moving on desktop](p1/receiver-13.json). Reject both uniform layouts as defaults. |
| Adaptive subdivisions | [Matched runs](p1/adaptive.md) added 0.335 ms moving and 0.082 ms idle on desktop. At 720p the Duo 2 took 28.241 ms moving, +1.841 ms over off. Idle added 1.869 ms against 0.3 ms. At full panel size the disabled game alone took 72.684 ms. [Independent checks](p1/adaptive-checks.md) found 151 blackout pixels changing by more than one code. The earlier EastPier jump disappeared in this [replay](p1/adaptive.mp4). Reject subdividing the visible mesh. |
| Original triangles and a frozen texture | [Filtered lookup](p1/filtered.md) preserved zero-light desktop coverage for 363/363 moving frames. Idle on the Duo 2 averaged +0.571 ms over off with substantial trial drift. The opaque GPU interval rose 1.402 ms over remapping alone. Dynamic texture updates were excluded. No viable idle budget was demonstrated. |
| Sampling | The [independent reference](p1/truth.md) matched all 276 triangles and material factors. At floor frame 101, bilinear interpolation lost 1.90% of brightness with accurate lighting, 13.49% with sampled exact-hit shading and 15.58% with sharing. [168 directions per site](p1/directions-168.txt) still failed all eight lit finite-donor cases. Both sealed cases passed. |

## Comparison limits and surviving controls

The receiver comparisons were limited to two paired rounds or one engineering day each. Adaptive density used 2, 4, 6 and 13 intervals with breakpoints at 0.25, 2 and 12 m² per triangle. Coplanar neighbors shared the highest level. The [ideal panel](p1/ideal-adaptive.txt) and [bilinear panel](p1/ideal-bilinear.txt) both passed all 15 cases at the original 15% error and 95–105% brightness screens. These tests isolate a single donor. They do not qualify the full scene. The 1,048,576-ray cap permits 168 directions at 6,228 sites. The one-off capacity test kept the 5% channel tolerance at n=4 and n=6.

The first spatial desktop comparison measured +8.219 ms moving for exact first-hit shading and +0.409 ms for sharing in 35 cm cells. [Sharing](p1/donor-audit.csv) met the 15% aggregate error screen but produced a visible step at EastPier frames 101–102. Keep both paths for diagnosis. The [sustained desktop pair](p1/sustained.json) measured a 0.369 ms difference of means for n=6 spatial sharing. That pair does not qualify the newer layouts. [Live authoring validation](p1/README.md#authoring-and-verification) passed with five editable materials out of five. Manual GUI tuning remains unverified.

## What to trust

- E31 is already committed as `db5510ed2`. Keep Full, Fast, Direct, CPU/SIMD and the earlier controls. [Historical audit](HISTORICAL_AUDIT.md) covers E1–31 and the intervening studies. The separate dirty `tools/content_tools` submodule is unrelated.
- [Independent verification and reproduction](REPLAY.md) include fresh desktop and Fold 4 checks, all 163 original summary lines regenerated and a [continuous desktop replay](31-motion.mp4). Both profiles matched forced resets on all 120 moving frames. The Fold 4's 65.328 ms short and 67.693 ms sustained intervals are measured demo costs, not production GI deltas.
- [Renderer audit](RENDERER_AUDIT.md) identifies the ordinary Android surface, common PBR hook, shadow dependencies, incomplete light list and history constraints. [External research](PRIOR_ART.md) distinguishes shipped systems, experiments and applicable comparisons. No support listing qualifies an actual target phone.
- [Owner choices](MISSION.md) preserve the 2020 midrange objectives, reference-equivalent multi-bounce quality and separate glossy increment after diffuse. [Acceptance](ACCEPTANCE.md) and [measurements](BENCHMARKS.md) define evidence. [Implementation status](IMPLEMENTATION_STATUS.md) separates existing controls from proposals. Track [risks](ENGINEERING_DEBT.md), [decisions](DECISIONS.md) and [rejections](REJECTED.md).

## Resume P1

Keep the original [14 mobile blocks](p1/duo.zip), [resumed spatial controls](p1/duo-resumed.zip), [adaptive results](p1/adaptive.md) and [filtered experiment](p1/filtered.md) separate. Use the [Android runbook](../../../tools/gi-production/android/README.md) with an explicit serial and model. Use only the authorized Duo 2, never the reclaimed Fold 4. No device settings change is needed.

Do not reopen uniform refinement or the tested display layouts by tuning the fixture. A new proposal must explain how to avoid paying most of the per-fragment work and how to capture illumination from small bright regions. Separate material evaluation cost from source visibility. The static runs show timing drift, so check common-pass stability before claiming a gain. Require a credible new bound under [protocol](RESEARCH_PROTOCOL.md). The remaining [debt](ENGINEERING_DEBT.md) includes ordinary direct point shadows, presentation and memory peaks. Continue through P2–P6 only after verified exits under [continuation](CONTINUATION.md).

## Review answers

1. **Closer to the mission?** Yes. The ordinary game runs with dynamic bounce on both platforms and clears 30 host updates/sec in a short Duo 2 test at 720p.
2. **Better game today?** The adaptive replay avoids the earlier EastPier discontinuity. Coverage and floor brightness remain incorrect.
3. **Better at equal quality or cost?** Unproven. Adaptive improves desktop speed over both uniform controls. Their images differ.
4. **Right bottleneck?** Mobile display cost alone exceeds idle. CPU recording adds 5.18 ms shared and 16.63 ms exact while moving at 720p. Native combine alone exceeds a 30 FPS interval.
5. **Clean-sheet choice?** Keep the original triangles, persistent world data and ordinary material response. Revisit where lighting work is paid.
6. **What survives?** The adaptive game, exact hits, independent integrals, session APK and earlier reference controls. The frozen texture only tests coverage and price.
7. **Further pivot?** Yes. Require a materially different approach with evidence that it can meet stationary cost, avoid sampling gaps and preserve coverage on actual target hardware.
