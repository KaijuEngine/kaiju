# Decisions

## Production integration on Surface Duo 2

The owner changed the qualification phone to the physical Microsoft Surface Duo 2 on 2026-12-23. Keep elapsed time, thermal, quality, incremental cost and memory requirements unchanged. Revisit the device only on another owner decision.

Use [guided sampling and bounded feedback](p1/transport.md) for the opt-in desktop profile. It retains the original first-hit visibility checks. Force a fresh solve on stop, switch, large light changes or lost face support. Revoke feedback if an independent motion check finds stale contribution. Keep a [second exact scene](p1/door-verification.md) only under the cache ceiling and matching material identities. Publish new GPU storage on return. Withhold a dynamic tier until first visits and continuous changes pass.

Keep the [experimental phone cook](p1/qualification.md) separate from normal materials. Reconsider general deployment only after device-level parity and normal content timing. The [glossy trial](p1/glossy.md) and [external scorer](../../../tools/gi-production/verify/comparison/README.md) establish evaluation controls only.

## Production review after E31

Retain the compact field and guarded display padding as opt-in fixed-geometry controls. [Independent checks](p1/padded-verification.md) found no blackout differences, but low-amplitude changes can vanish after quantization. Reject the [first live shader](p1/published.md) as the production basis. Reopen when matched mobile opaque and full-frame costs fit the idle allowance, hidden and visible lighting survive reference checks, and disabled Android replay is stable.

The [P1 recovery](p1/recovery.md) keeps mixed area sampling as a diagnostic, with all previous cosine constructors unchanged. It restores the finite donor but misses the Gallery floor and allocates almost the entire mobile budget to the first term. Reconsider it for production only with a different storage and visibility strategy that passes the same tests, including moving light, blackout and peak memory.

| Choice and authority | Evidence and reason | Reconsider when |
|---|---|---|
| Owner selected Microsoft Surface Duo 2 for mobile qualification during P1 on 2026-12-23. | This replaces the original 2020 midrange device requirement. The Duo 2 is the available test phone. The [performance and quality targets](ACCEPTANCE.md) and sustained trial lengths remain unchanged. | Obtain owner approval to change the target again. |
| Owner selected diffuse first, with provision for separate glossy transport. | Diffuse lighting does not encode reflection direction. Charge shared costs to diffuse and report combined cost. | Set incremental glossy targets from measurements with the owner. |
| Owner selected reference-equivalent multi-bounce quality. | Explicit iteration counts cannot prove energy or response. [Acceptance](ACCEPTANCE.md) retains independent depth controls. | Owner approval required to change the quality contract. |
| Owner authorized [P1 through P6](ROADMAP.md) with automatic continuation. | The first game establishes native integration and the cost of the receiver before additional bounces. | Continue after verified exits. Material changes to milestones or targets still require approval. |
| Owner requires [automatic recovery after failure](RESEARCH_PROTOCOL.md#recover-from-a-failed-check) through P6. | The [P1 trials](p1/recovery.md) exhausted individual comparisons while the required outcome remained open. Recalculate, change the mechanism and retest until it passes. | Apply time limits to each approach. Preserve the acceptance criteria and independent verification. |
| Retain exact first-hit lighting as a diagnostic control. Keep spatial reuse experimental. | [Afterlight](p1/README.md) shows a large timing benefit with 35 cm cells and a measurable temporal discontinuity. | Require independent accuracy, local stability and native costs before adopting a default. |
| Preserve Fold 4 evidence as historical controls. | The owner returned to the Duo 2 for development and then designated it the qualification target. | Compare another device only with separately identified builds and measurements. |
| Reject both uniform layouts as production defaults. | [Receiver evidence](p1/README.md) shows poor floor detail at six subdivisions and excessive desktop work at thirteen. | Require matched quality, stable coverage and measured native costs with selective allocation before reconsidering. |
| Retain adaptive resolution as a diagnostic. Reject tessellating the visible mesh for default lighting. | [Mobile and desktop results](p1/adaptive.md) show idle overruns and 151 blackout pixels changing by more than one code. The original triangles preserve coverage in a separate [probe](p1/filtered.md). | Require accurate taps, unchanged coverage, full update cost and working memory within budget. |
| Reject raising the uniform ray count to the present cap as a sufficient fix. | Even 168 directions miss all eight lit [finite-donor cases](p1/directions-168.txt). The [floor ceiling](p1/truth.md) separates interpolation error from incident light error. | Require independent tests of a materially different sampling method, with unchanged caps and sealed, open and hidden-source controls. |
| Recommend persistent surface lighting in ordinary raster shading. | [Continuous replay](REPLAY.md) showed 120/120 resets per profile. [Source audit](RENDERER_AUDIT.md) found a common material hook and native presentation. | Change course if lookup cost, coverage, hidden visibility or chart resolution fails the P1 controls. |
| Test bounded links separately from the choice of receiver. | [Earlier evidence](HISTORICAL_AUDIT.md) favors reusing stable visibility but exposes expensive scans and biased transfer. No measured advantage yet for this layout. | Compare exact hits, fresh active rays and sparse directional support. Retain only a measured advantage under motion. |

## Historical decisions through E31

All sequencing, experiment holds and slot counts below are superseded. Retain the evidence and conditions for retest.

| Decision | Evidence and consequence |
|---|---|
| E20 freeze | Visibility balanced motion error and stopping. Keep its analytical fixtures and avoid changing v1. |
| E21–23 real meshes | Persistent donors and correct energy conventions helped. Preserve independent walks, discovery pressure and wall isolation. |
| E24–26 | Keep signed correction and indexed local changes available. Their graph cannot eliminate the recurring fine solve. E26 remains opt-in. |
| E27 charter | Freeze E26 at b415a8cc8. Compare primary operators, charge preprocessing and distinguish stationary reuse from useful moving-light work. No promotion before the gates pass. |
| E27 hold | [E27 report](experiments/27-transport-architecture.md). All five designs miss spatial and brightness targets. C fine reduces mean sweep error to 17.93% but takes 8.21 ms on Android. A high-sample check isolates direct light at the first hit as a major error source. Redesign its representation before funding the dynamic layer. |
| Fixed layer hold | [Full comparison](experiments/fixed-layer.md). Surface cuts reverse misses from 159 to 43. Even after replacing the first term at visible hits, later bounces deliver 57–76% of target on Android. Retain the Vulkan residency path and the controls. Replace the shared donor and receiver grid before E28. Reopen if a bounded implementation resolves both terms and meets cost together. |
| Split hold | [Split report](experiments/split.md). Facet orientation and cooperative GPU gathers materially improve distinct failures. All live paths miss quality. A 4,096-direction visible intervention passes total error while later terms alone still fail. Retain the controls and split audits. Test whether multi-bounce response can be compressed within budget before adding moving objects. |
| Bounded response stop | [Matched evidence](experiments/response.md). Three small CPU designs reach the moving solve budget in the primary trial. All exceed 57% motion error. Rank isolation, the finite source table and explicit GPU control expose independent failures. Retire the fixed receiver operators and hold E28. Preserve the measured local continuity of source responses for tests using actual surface hits. |
| Verified path reuse stop | [Paired measurements](experiments/reuse.md). Knot relights in .460 ms on Android but costs 5.77 ms on orbit and has 116% sweep error. Even 4,096 paths at sparse sites leave 48/61% error where exact hits reach 2.5/3.3%. Coverage and variance fail independently. Preserve the checked connections, lamp interpolation, matched display and cut controls. Reopen if a different estimator closes both gaps at measured cost. E28 stays blocked. |
| Integrated area stop | [Area experiments](experiments/area.md). Tight guarded pooling meets the first-term accuracy and divider checks. Phone GPU 9.23–12.34 ms at 474 fixed receivers and 471 ms CPU compilation in the first Vulkan run. Even replaying pre-recorded lamp visibility on the smaller Guard layout costs 2.00–2.18 ms. Retain the controls. Test shared world-space visibility before E28. Reopen direct integration if fresh queries and light changes fit together. |
| Shared visibility stop | [Study](experiments/shared.md). Safe64 qualifies on the measured first-term accuracy tests without camera rows. Only the finite connections cost 5.99–14.15 ms on the phone GPU. Hybrid1024 falls back on 99.95% of rays. Keep Safe64 and the unit-response intervention as controls. Measure compact resident response and actual refill before E28. |
| Regional response stop | [Study](experiments/regional.md). Two codecs and a hybrid miss the first-order gates even before real display. Splitting known partitions helps. Staged Vulkan display reduces moving phone cost from 11.07 to 6.05 ms. Empty refill misses 95.79% of energy at frame four. Keep GPU and divider controls, hold E28 and require a renderer-first feasibility decision. |

Append decisions with evidence, uncertainty, rejected alternatives and what would change the decision. Keep prior failures accessible.

## Engineering transition

The user approved five delivery milestones. Eight investigations from E27 through regional improved understanding but left no usable system. Supersede all E28 holds. Incorporate renderer feasibility into the interactive implementation. Keep controls, archive rejected approaches and measure any proposed replacement against a functioning path. Production misses have named owners in [debt](ENGINEERING_DEBT.md).

## 28 selection

Ship the opt-in [working demo](experiments/28-functional.md) as the reference for 29. The first build proved live arbitrary triangles, Vulkan compute presentation and color transfer. A native opaque material then supplied the desktop draw. Use three indirect orders and visibility-aware smoothing by default. Three orders reduced primary indirect L1 from 40.10% at one raw order to 7.79% raw. Smoothing lowered that to 5.75% and helped the two other views. Preserve the cheaper and raw controls. Renderer integration, credible response and debuggability justify this choice for 28. Do not infer that E27 gallery, 2020-class performance or shipping goals passed. Reconsider the representation using real moving participants in 29 and quality scaling in 30.

## 29 selection

Keep selective visibility repair B for the [dynamic room](experiments/29-dynamic.md). Its output matched exhaustive A on 156 replay steps per device. The extra 2.25 MB reduced simultaneous-motion frame intervals from 16.877 to 10.301 ms on desktop and 51.624 to 45.981 ms on Android. Keep A for parity and as the automatic large-graph fallback. Slots C and synthesis unused. Scanning the entire graph for every motion event and allocating lighting by triangle count are poor fits for large worlds. Revisit residency and spatial detail together in 30. Compare replacement behavior on these moving objects before changing defaults.

## 30 selection

Keep [30](experiments/30-scale.md) as the reference for visible detail, geometric shadow edges and bounded streaming. A single portable compute architecture was enough for this milestone. The failed same-face-only filter was corrected in place. B, C and synthesis unused. The result restores gallery detail and prevents the measured thin-wall leak. It scales with the active window, but spends most of the mobile frame tracing it. Retain 29 for motion and cost comparisons. For 31 preserve per-hit direct visibility and test whether indirect work can be distributed more cheaply while maintaining detail and stability. A faster presentation bridge alone cannot close a 151.511 ms phone travel draw.

## 31 selection

Keep [31 Full and Fast](experiments/31-hardware.md). Select C with resident storage for the demo, preserving A, mapped fallback and 30. Use Full for motion quality and time to settled quality. Use Fast to reduce complex city travel time, the default benchmark. Sparse updates save little in the phone room and miss isolated thin surfaces. This is not a universal quality win. Keep B for SIMD and device-placement diagnostics. No synthesis used. For 32 measure a real integrated direct-only frame before choosing a shipping tier. Avoid charging an entire standalone primary and display renderer to GI. Preserve the cost of all genuinely incremental visibility and presentation work.
