# GI handoff · Architecture review after Experiment 31

**Decision requested from the owner:** review the [surface lighting proposal](ARCHITECTURE.md), [preliminary budget](BUDGET.md) and [six proposed outcomes](ROADMAP.md). The reassessment was approved. Replacement implementation has **not** been approved or started. Stop here until the owner authorizes P1. The former Experiment 32 is superseded.

## What to trust

- E31 is already committed as `db5510ed2`. Keep Full, Fast, Direct, CPU/SIMD and the earlier controls. [Historical audit](HISTORICAL_AUDIT.md) covers E1–31 and the intervening studies. The separate dirty `tools/content_tools` submodule is unrelated.
- [Independent verification and reproduction](REPLAY.md) include fresh desktop and Fold 4 checks, all 163 original summary lines regenerated and a [continuous desktop replay](31-motion.mp4). Both profiles matched forced resets on all 120 moving frames. The Fold 4's 65.328 ms short and 67.693 ms sustained intervals are measured demo costs, not production GI deltas.
- [Renderer audit](RENDERER_AUDIT.md) identifies the ordinary Android surface, common PBR hook, shadow dependencies, incomplete light list and history constraints. [External research](PRIOR_ART.md) distinguishes shipped systems, experiments and applicable comparisons. No support listing qualifies an actual target phone.
- [Owner choices](MISSION.md) preserve the 2020 midrange objectives, reference-equivalent multi-bounce quality and separate glossy increment after diffuse. [Acceptance](ACCEPTANCE.md) and [measurements](BENCHMARKS.md) define evidence. [Implementation status](IMPLEMENTATION_STATUS.md) separates existing controls from proposals. Track [risks](ENGINEERING_DEBT.md), [decisions](DECISIONS.md) and [rejections](REJECTED.md).

## What happens after approval

The P1 lead should validate the saved game, measure unmodified and GI-disabled native frames on desktop and Fold 4 and record receiver lookup cost before expanding transport. Demonstrate actual off-screen bounce with a moving lamp in the same playable scene. Check every [P1 exit](ROADMAP.md) before handoff. No timing job remains active from this review. Follow [protocol](RESEARCH_PROTOCOL.md) and [continuation](CONTINUATION.md).

## Review answers

1. **Closer to the mission?** Yes in diagnosis, reproducibility and the proposed tests. No measured production improvement.
2. **Better game today?** No. The renderer and projects are unchanged.
3. **Better at equal quality or cost?** Unproven. Full reached the tested held-pose error earlier than Fast. Fast shortened city intervals while losing moving detail.
4. **Right bottleneck?** Duplicate rendering and destroyed history are demonstrated. Native receiver cost, hidden source coverage and repair throughput are the next unknowns.
5. **Clean-sheet choice?** Yes to production raster reuse and persistent world lighting. Exact chart layout, link density and refresh policy remain hypotheses.
6. **Why retain the old implementation?** Reproducible failure cases, independent references and verified controls. It has no preferred status for production.
7. **Further pivot?** The evidence warrants moving away from E31 now. Reject charts if the ideal lookup fails fidelity or cost. Reject retained links if fresh samples win after maintenance. Do not lower the mission to preserve either choice.
