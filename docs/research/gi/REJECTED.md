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
| E27 fixed donor as the sole first-hit sample | [E27 report](experiments/27-transport-architecture.md). Even 12,288 sites and 384 directions miss the side and reverse views. | Visibility is integrated over lit geometry and unseen surfaces have coverage. |
| E27 stationary anchor plus sparse changes | 64.79% worst motion error and 33.1 ms median Android stop. | A new representation transports moving shadow boundaries and avoids full refresh. |
| E27 isolated high-flux repair | 64 fresh paths per update leave side error at 47.33%. | Changes are shared across receivers, with independent energy controls. |
| More first-hit samples on the same grid | [Fixed layer](experiments/fixed-layer.md). Even 768 fresh directions at every site leave 50% reverse error. | A new receiver representation handles curved surfaces and disocclusion. |
| Triangle flux with visibility between representatives | Dense scatter recovers only 12.6% primary brightness. Lifting both endpoints recovers 25.3% and costs 23.59 ms per lamp update on the phone. | Connectivity and finite-area visibility conserve the deposited power across small triangles without leaks. |
| Surface coverage as proof of accurate transfer | [Split report](experiments/split.md). Dense connected transport covered 447/452 reverse samples and predicted 230% brightness. | Preserve orientation and verify the integrated response across inaccessible regions independently. |
| Rebuilding complete screen visibility rows on camera change | 460,800 directions cost 332 ms for the Android Strata primary shot. A view-independent lattice removes these rays but fails image quality. | A stable receiver basis handles new views without a full trace. Charge invalidation and display. |
| Long per-receiver loops as the mobile execution model | [Split profiles](experiments/split.md). Replaying high-density graphs exceeds budget even with resident data. | Compare compressed multi-order response against a cooperative GPU control with real foreground contention. |
| More rank on the same fine partition | [Rank audit](experiments/response.md). Even the uncompressed low gallery result has over 81% error. Rank 384 still damages the pleated partition. | The underlying fine transfer and compression pass independent energy and spatial tests. |
| Six positive lobes at sparse free-space sites as the full solution | 57.73% phone sweep error despite 1.13 ms cache time. The shading query still costs 9.43 microseconds. | Angular detail and visibility survive near surfaces within the total raster cost. |
| A full regular source table over fixed receiver rows | [Finite test](experiments/response.md). The .5 grid works at actual hits. At 12,288 stored rows, 2,048 paths per row still miss both gallery views. A cell straddling a wall leaks without masking. | Localized storage fits the moving working set, conserves energy at boundaries and resolves actual receivers with affordable refill. |

Failures are scoped to the implementation, workloads and budgets tested. Record a revival hypothesis before repeating a discarded experiment.
