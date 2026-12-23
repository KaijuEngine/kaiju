# Production acceptance contract

[Milestone exits](ROADMAP.md) establish specific working capabilities. Qualification means the same configuration passes correctness, sustained gameplay, visual review and the relevant performance targets. Report pass, miss, unsupported or unmeasured per scene, feature, device and tier. Unknown never counts as pass.

## Owner targets for diffuse GI

| Increment over matched production GI off | Surface Duo 2 | Modern desktop |
|---|---:|---:|
| Mean | ≤3 ms | ≤1 ms |
| P95 | ≤5 ms | ≤1.5 ms |
| Stationary incremental cost | ≤0.3 ms | ≤0.1 ms |
| Working memory | about 32 MB or less | about 128 MB or less |
| Initial response | first changed frame | first changed frame |
| Major convergence | within 4 frames | within 2 frames |
| Multi-bounce appearance and energy | independent reference equivalent | independent reference equivalent |
| Sustained qualification on real hardware | ≥30 min per trial | ≥30 min per trial |

Mobile must sustain representative gameplay at a minimum initial objective of 30 FPS, preferably 60 or higher where practical. Assess final output at least 1280×720. Report actual internal and displayed resolution. Lower internal GI is allowed only with convincing reconstructed output. Exercise modern desktop resolutions and scalable tiers. Use the physical Microsoft Surface Duo 2 for the mobile verdict. Earlier Fold 4 results remain historical controls. A short run on the target does not establish sustained qualification. No hardware tracing dependency.

Charge diffuse for all shared requirements. Measure glossy increment over diffuse and combined increment over off, with independent glossy appearance and cost gates set from evidence. Do not move required diffuse costs into another feature. Explicit bounce counts remain reference diagnostics. Match actual transport, including later-order color and energy, regardless of the solver's iteration count.

## Required correctness at every handoff

- Finite nonnegative radiance, bounded gain and storage, valid lifetimes, safe failure and disable, regression parity. Test black reflectors, positive illumination, disconnected rooms, removal, reinsertion and blackout. Test invalid inputs, saturation, resource failure and teardown. No stale identity reuse or unbounded queues.
- For supported cases, a sealed partition must block exchange through transport **and** reconstruction. Test the same receiver lit with the blocker removed. Declare a black-level tolerance from numerical precision and independent reference uncertainty before measuring. Never hide missing positive light by zeroing output.
- Keep the ordinary renderer and editable assets intact. Validate any created or changed game content per [AGENTS.md](../../../AGENTS.md), including disk and live checks, graph and inspector round trips, Play and captures. Report untested features explicitly.

## Judging quality

Review indirect-only, direct-only and combined moving footage at speed and frame by frame against synchronized references. Inspect color bleeding, contact light, surface continuity, fine geometry, leaks, interior and exterior levels, distance transitions, noise, crawling, patches, bands, ghosting, disocclusion and visible resolution. Judge material response, shadow softness and penumbrae, exposure, AA and overall artistic credibility. Assign surrounding defects separately and fix those that spoil the final image. A numerical pass alone cannot qualify a visibly poor game.

Use [the benchmark definitions](BENCHMARKS.md). Initial engineering screens for non-dark reference regions are ≤15% normalized absolute indirect luminance error and 95–105% brightness per view, with no persistent holes or visible instability. These are proposed diagnostic tripwires inherited from E27, **not a definition of perceptual equivalence**. Calibrate tighter per-content tolerances, reference noise, allowed temporal residuals and visual review criteria on development material before revealing held-out cases. Report misses and worst regions separately. No target change without explicit owner approval.

At every gate show the [cost ledger](BUDGET.md), unresolved errors, credible route to remaining targets and what would falsify it. If a goal appears infeasible, present controlled evidence and tradeoffs to the owner. Preserve the original target and failure record.


## Historical Experiment 27 controls

Retain these diagnostics and thresholds for comparisons. They no longer gate entry to 28.

Four Go workers on each desktop and connected Android CPU. Use Nocturne with the E26 standard configuration and the same camera/light trajectories. Separate cold first display, 32 warm updates, steady state and motion. Every contender has to provide arbitrary hit lookup. Record lookup cost separately for cache-only timings. Include all maintenance and report precomputation separately with amortization. Report any speed obtained by moving work into startup or shading.

| Gate | Proposed threshold |
|---|---|
| Stationary Android solve | ≤0.2 ms mean |
| Moving point light Android solve | ≤1.5 ms mean |
| Fresh hemisphere traces | ≥80% fewer per moving update vs E26, with cold cost and break-even disclosed |
| Settled spatial error | ≤15% normalized absolute indirect luminance error in each tested view |
| Brightness | 95–105% of reference per tested view |
| Response and convergence | First changed frame, within four updates for major changes. Compare to independent references, report lag separately from absolute error. |
| Retained lighting storage | ≤16,000,000 bytes including indices and reconstruction scratch. Report geometry, temporary build cost and GPU copies separately. |
| Energy | Nonnegative finite radiance, zero sealed-room leakage with positive control, no amplification above the diffuse bound within recorded numeric tolerance. Test blackout, RGB linearity and disconnected regions. |

Predeclare any extra guard before evaluating. Report all trials including failed candidates. Compare settled, moving, stop and returning cameras. Use held-out views, hidden geometry and point-source relocation. Preserve the E26 paired motion suite for the later dynamic layer. Frozen v1 is analytical only. Do not pretend it can load a GLB. Compare ray budgets where meaningful and compare equal time or error when the representation changes the work unit.
