# Production risks and ownership

## Active production gaps

- **Renderer and materials.** Keep stock GI opt-in. The mobile cook verifies a small set of exactly uniform texture inputs. Resolve variation in the underlying sampling path and independently validate general material, shadow, AA, idle and no-GI baselines. Track point shadows and the debug inspector's Vulkan shutdown messages separately. [Evidence](p1/qualification.md)
- **Transport.** Current lights come from a bounded view list. Build world-level source selection and material evaluation with alpha, animation and deforming geometry. Measure source edits, including emissive map changes that currently rebuild the entire field. Check small support changes within one face against the [feedback audit](p1/temporal-verification.md).
- **Runtime.** The [first opening](p1/door-verification.md) stalls even after parallel construction. Bound repair and total temporary memory for unseen edits. A CPU-only, declared-isolated region cache does not supply connected-world lighting. Audit actual host allocations, GPU staging and retirement before tier selection.
- **Evaluation.** Retain separate [glossy](p1/glossy.md) work and resolve the moving reflector misses before proposing an owner gate. Obtain matched external builds and actual trajectories before [competitive scoring](../../../tools/gi-production/verify/comparison/README.md). All unsupported verdicts remain open.

## Earlier controls

The [live image comparison](p1/published.md) passes desktop blackout and point checks, with a lost small change after quantization. Mobile opaque cost alone is too high. Verify renderer repeatability before disabled parity, remap and shadow checks. Include per-slot staging capacity and transient slabs even when absent from the GI statistics.

Codex is testing [compact visibility and separate shader selection](p1/compact.md). Include texture upload staging rings, retained texture data, separate shader payloads and build and retirement overlap. Verify same-frame publication, original triangle coverage and Android baseline instability. Guarded display padding must remain outside recursive transport. Exact source shadows at material and visibility discontinuities remain open.

Codex owns [P1 recovery](p1/recovery.md). The adaptive area field fixes the finite emitter test. It still overlights two floor poses and exceeds the working set with sharing before build scratch. The vertex flag and fused response require comparison to the original disabled shader. Charge any cost moved into the disabled game. The fixed texture still occupies a diagnostic shadow slot and cannot respond to edits.

All entries are open. Each milestone lead owns its closure and records actual measurements, independent verification and remaining exposure. A critical dependency without a working remedy triggers immediate [reassessment and another attempt](RESEARCH_PROTOCOL.md#recover-from-a-failed-check). Keep it open until verified.

**P1 blockers owned by Codex.** [Matched trials](p1/adaptive.md) failed mobile idle at 720p and motion on the full panel. Original triangles restored desktop coverage in the [static probe](p1/filtered.md). [Independent integration](p1/truth.md) shows that more accurate taps could recover floor brightness. Simply increasing global direction count to [168](p1/directions-168.txt) still missed the finite-donor threshold. Preserve both exact and shared runs and all failed cases. Require a receiver within budget and a verified estimator before expanding transport. Verify presentation response, direct point shadows, cold build and retirement peaks, device loss, recovery, mobile image parity and sustained performance on a viable configuration. Qualify on the Surface Duo 2.

| Risk | Owner | Evidence needed to retire or pivot |
|---|---|---|
| Critical · ordinary game cost, vertex layout and stationary atlas lookup | P1 | Measure original, disabled, lookup and live at 720p on textured scenes. Include overdraw, AA, additional bytes and native presentation. Revisit representation if even ideal charts fail. |
| Critical · missing hidden lights or double counting | P1–P2 | Compare source registry with the 20-light view list, shadow coverage and duplicate probe fill. Check metal, hidden lamp and true blackout. |
| Critical · sparse links, normals and missing energy | P2 | Bound chart, sampling, donor and tail errors separately. Check tiny openings, changing direct visibility and high gain. Measure refresh cost. |
| Critical · repair and temporal lag | P3 | Verify swept occluders, opacity, skinning, deletion, disocclusion and two/four-frame residuals against fresh truth. Measure broad repair, dark fallback and trails. |
| Critical · real-device and streaming budget | P1 starts, P4 owns | Obtain physical Surface Duo 2 traces, peak memory including CPU and retired bytes, sustainable thermals and meaningful power evidence where available. Stress large active scenes and IO. |
| High · material fidelity, editor and glossy | P1 starts, P5 owns | Show editable graphs, instance and Play response, authoring parity, fallback and independently budgeted directional response. |
| High · unmatched competition or weak references | P1 starts, P6 owns | Independent held-out evidence, matched competitor runs and explicit unsupported configurations. No unearned claims. |

## Historical debt ledger through E31

The assignments to 32 below have been superseded by the table above. Historical closures are limited to their original workloads.

Severity reflects risk to a production game. The owning milestone must address the item and record a closure test or a measured residual. Preserve prior measurements. An open production target does not create another milestone. See [28 evidence](experiments/28-functional.md).

| Open problem | Severity and measured impact or gap | Owner and closure test |
|---|---|---|
| End-to-end frame cost | Critical. [31](experiments/31-hardware.md) averaged 2.691 ms desktop and 67.693 ms paced Android for 30 minutes of 320x200 travel. Android direct diagnostic alone took 47.978 ms in the short run. A complete 256 kB readback and new presentation upload remain. | 32. Measure rasterized primary visibility with native display integration and incremental GI on/off costs on real content. Keep compute and direct controls. |
| Moving detail and convergence | High. Fast motion error 7.958 vs Full 4.063 on the first update. Repeated edits can starve isolated thin faces. Hard edges still alias. Mobile Full costs 163.653 ms in travel. | 32. Qualify tiers against actual time, shadow edges, rapid edits, settling and reference images. Preserve Full and report remaining quality failures. |
| Memory and sustained qualification | High. 25.78 MB trace buffers at 320x200 before scene and display costs. Android Activity PSS grew 7,432 KiB across the bins despite stable child RSS. Desktop process allocated 26.21 times per update. Only a recent phone was available and USB current could not establish power. | 32. Inspect process and driver retention, lifecycle interruptions and allocation sources. Test on an actual 2020 device in a sustained game, with power instrumentation. Report unsupported or unmet targets. |
| Finite residency and pop-in | High. 8 of 1,024 buildings resident, 32 active pairs from 16,384. Distant surfaces and their shading vanish. The procedural route index grows by two bytes per room. No measured file streaming or textures. | 32. Exercise representative game content, transitions, distant lighting, material detail, object lifetime and independent visibility on a larger scene set. |
| Production integration and competitive proof | High. No matched engines or real game workload. No general Stage GI workflow, authoring controls, production tiers or glossy comparison. | 32. Integrate into representative projects and tooling. Compare supported Unity and Unreal features on matched hardware with quality-at-time and time-at-quality curves. |

## 29 closures

The [28 room](experiments/28-functional.md) required a roughly 105 ms static rebuild for geometry changes and 568 ms including gallery import for the larger case. E26 retained 99.19% of links yet took 17.88 ms on the phone. In the new room, moving, removed, reinserted and deforming faces now receive, shadow and reflect with zero measured deviation from exhaustive repair across 156 replay updates per platform. Albedo edits reuse visibility. The single-source restriction is removed. Two points, emission, sky and sun passed interactive and isolated tests. This closes the functional requirements. Scale, real indoor/outdoor traversal and broader material support remain assigned to 30 and 32.

## 30 evidence and residuals

The following 30 assignments were evaluated in the [report](experiments/30-scale.md). The new renderer bypasses the face lattice. A 558-view rendered traversal and cold return test exercises eviction, the direct edge test covers motion and a camera cut, and the thin partition has a positive control. The old gallery and room remain available. Costs and visual risks are carried forward in the open table.

| Prior problem | Impact entering 30 | Original measurement assignment |
|---|---|---|
| Dynamic residency and work per change | Critical. In [29](experiments/29-dynamic.md) even 78 faces need 3.19 MB at reduced density. Mixed motion retraces 54,225 of 112,320 links but still scans the graph. Repair falls back to full refresh above 2,097,152 links. Fixed slots, a global dirty box and global shadow updates limit scale. | 30. Stream a bounded active set with stable identities. Measure light and geometry discovery, repair, eviction, return, full fallbacks and memory with distant simultaneous edits and 32 moving participants and lights. |
| Dynamic image detail | High. E29 camera cut measured 94.56% indirect brightness, 10.17% indirect error and 8.97% direct error. Motion gets half the directions. Triangular shading and soft shadows are visible. Emission-only native versus compute discrepancy exceeds three codes in 48,339 channels. | 30. Compare visibility edges, moving shadows, detail, temporal variation and convergence at actual hits in imported indoor and outdoor scenes. |
| Detail, dark sites and leaks between sites | High. Gallery floor goes nearly black in places. Room direct error 2.14–3.50%. The site divider passed but interpolation has no per-pixel partition test. Prior Curve16 passed 7/17. | 30. Test actual hits, connected materials, thin partitions, high-frequency geometry, cuts and held-out scenes. Measure against independent references. |
| Visibility storage and streaming | High. 64 faces need 5.02 MB with room settings. Even at one interval and 24 directions the 36,308-face gallery uses 28.32 MB before display. Hard limits of 262,144 sites and 16,777,216 links. Regional refill missed 95.79% at frame four. | 30. Bound resident and transient data on streaming city traversal and revisit local allocation. Include import, eviction and cold misses. |

## 31 measurements and carryover

See [hardware evidence](experiments/31-hardware.md) for the measured residuals above. These were the entering assignments. GPU residency, kernel placement, interleaved controls, sparse paths, CPU refit, ARM64 and desktop comparisons and sustained tests were measured. Display still uses readback. Phone pause caused a restart, followed by a complete uninterrupted session. No general production or 2020 hardware claim.

| Prior problem | Impact entering 31 | Original assignment |
|---|---|---|
| Compute cost and resolution | Critical. [30](experiments/30-scale.md) took 151.511 ms for Android travel draw and 168.326 ms paced at only 320×200. Desktop 640×400 mixed frame took 35.069 ms. Even one animated pair rebuilds the hierarchy and restarts all pixels. | 31. Preserve per-hit direct shadows. Measure acceleration structure updates, traversal, sparse diffuse paths, history, bandwidth, device-local memory, presentation and sustained frame tails. |
| Motion noise and recovery | High. Motion pose indirect error rose from 4.384 codes in 29 to 7.736 on the first update in 30. Reached 2.640 only at sample 32. Sharp hard shadows still have stair steps. | 31. Match equal-time and equal-quality moving views. Require held stability, blackout, thin-wall checks and camera return with any reuse. |
| Geometry update and display cost | Critical. E29 mixed solve takes 10.062 ms desktop and 30.181 ms phone. Phone direct mode still takes 46.083 ms paced. Bitmap presentation, synchronous desktop mesh changes and per-update worker allocations remain. | 31. Separate incremental cost from the graph-maintaining diagnostic. Include all waits, transfers, allocations, resident and transient bytes, tails and sustained contention on target hardware. |
| Frame cost and motion drift | High. Room adds 1.59–1.61 ms on desktop. Gallery uses 21.606 ms direct alone. Android three-order solve moves from 8.30 to 13.10 ms across blocks. | 31. Profile direct visibility, transfer, filtering and contention. Interleave direct controls, measure SIMD and GPU alternatives, then verify sustained frame tails. |
| Android presentation and lifecycle | High. Standalone compute and readback cost 5.05–7.83 ms per block, plus 1.02 MB per frame to the Activity. Initial rotation can restart the child, repeating a roughly 290 ms build. | 31. Use a resident Android renderer path, validate surface recreation, background/foreground, responsiveness, power and sustained physical 2020-class costs. Preserve the current app as a control. |
