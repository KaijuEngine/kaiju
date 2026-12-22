# Acceptance and measurement contract

These are research targets. Record pass, miss or unmeasured for each. Use one configuration across simultaneous gates. A component win or compile check cannot qualify a complete system.

## Experiment 27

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

## Production targets

| Metric | 2020 mobile | Modern desktop |
|---|---:|---:|
| Mean incremental frame cost | ≤3 ms | ≤1 ms |
| p95 | ≤5 ms | ≤1.5 ms |
| Stationary | ≤0.3 ms | ≤0.1 ms |
| GI working set | ≤32 MB | ≤128 MB |
| Initial response | 1 frame | 1 frame |
| Major convergence | ≤4 frames | ≤2 frames |
| Bounces | 3–5 | ≥5 |
| Sustained trial | 30 minutes | 30 minutes |

Include discovery, visibility, propagation, packing, uploads, reconstruction, shading and waits. Report p99, peak, warm-up, frame pacing, allocations (goal zero steady-state), bandwidth, power, thermal state and content build cost. Track static and dynamic layers, instances and CPU/GPU residency. Test at least one actual 2020 device. Compare feature-matched Unity URP Surface Cache GI, baked APV where applicable, Unreal Lumen software and hardware on supported devices, and mobile alternatives. Label unsupported cases. Match materials, resolution, trajectories and exposure. Run quality-at-time and time-at-quality comparisons with indirect-only, final images and offline references. See [method](BENCHMARKS.md).
