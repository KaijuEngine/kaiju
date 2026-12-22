# Rejected or deferred approaches

| Approach | Evidence | Revisit if |
|---|---|---|
| E4 per-patch directional guiding | [Research note](../../engine/gi_experiment_4.md). More light hits did not justify maintenance at four rays. | Shared or amortized guides cut cost at equal spatial error. |
| E10 incremental fine-path Delta | [Retired in the lab](../../engine/gi_laboratory.md#experiment-10--incremental-energy-propagation-retired). Bookkeeping consumed replay savings. | Sparse execution eliminates whole batches of work. |
| Further temporal weight tuning | E16–20 showed tradeoffs. E17 is the frozen compromise. | A new measurement identifies a missing physical signal. |
| E21 camera-only transport | Moving the camera displaced light donors. | Camera observations are decoupled from long-lived sources. |
| E24 reset on every rigid edit | Loses reusable paths. E25 preserves most in local motion. | Large changes make incremental repair slower. |
| E26 indexing as universal speed solution | 99.19% link retention still cost 17.88 ms on the phone. Wide edit regressed in both orders. | Broad repair and skipping entire unchanged regions are measured. |
| Brightness as sufficient quality | E26 frame 255 recovered 92.97% while normalized absolute error was 66.9%. | Never use alone. Retain spatial and temporal probes. |

Failures are scoped to the implementation, workloads and budgets tested. Record a revival hypothesis before repeating a discarded experiment.
