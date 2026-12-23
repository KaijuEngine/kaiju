# Kaiju GI roadmap

These five milestones are the complete remaining program. Only the user may add, split, reorder or materially change milestones. No standalone feasibility work between them. Measure hardware and preserve runnable desktop and Android paths throughout. Follow the [protocol](RESEARCH_PROTOCOL.md) and [acceptance contract](ACCEPTANCE.md).

| Milestone | Deliverable and exit evidence |
|---|---|
| 28 — Functional GI inside Kaiju | Interactive opt-in Vulkan GI on desktop and Android. Arbitrary triangle input, actual indirect light, color bleed, off-screen support, moving lamp, camera cuts, spatial and temporal reconstruction, diagnostic modes, reproducible measured demo. |
| 29 — Dynamic lighting and geometry | Runnable moving, inserted and removed objects that receive, occlude and reflect. Multiple lights, dynamic shadows, emission, sun, sky and material edits. Measure motion, disocclusion, stops, independent changes and broad repair. Include rigid and deforming cases. |
| 30 — Quality and scalability | Representative imported game environments, indoor/outdoor transitions, connected city traversal, streaming and eviction. Measure detail, thin-wall leakage, convergence, stability, memory and cost with local changes, hundreds of buildings, thousands of rooms, 32 movers and 32 lights among thousands of candidates. |
| 31 — Hardware optimization | Sustained end-to-end runs on target hardware. Compare GPU residency, Vulkan compute, CPU/GPU division, SIMD/NEON, transfers, power and thermal behavior. Publish paired quality and cost curves. |
| 32 — Competitive qualification | Production integration, tooling, authoring, quality tiers and matched comparison to Unity and Unreal. Evaluate glossy transport separately. Publish supported configurations, production pass/miss matrix and an evidence-based verdict even if the competitive goal fails. |

[28](experiments/28-functional.md), [29](experiments/29-dynamic.md) and [30](experiments/30-scale.md) delivered their opt-in demos. [31](experiments/31-hardware.md) delivered Full and Fast with sustained desktop and physical Android tests. Continue with **32 — Competitive qualification**. Carry the measured mobile cost, quality and target-device gaps into the production verdict. See [implementation status](IMPLEMENTATION_STATUS.md) for commands.

## Historical evidence

Use these records as controls. Their proposed follow-ups and holds have been superseded.

- [1–20 analytical reference](experiments/01-20-generation-one.md) and [21–26 mesh studies](experiments/21-26-mesh-transport.md)
- [27 operators](experiments/27-transport-architecture.md), [fixed layer](experiments/fixed-layer.md), [split display](experiments/split.md) and [bounded response](experiments/response.md)
- [Path reuse](experiments/reuse.md), [area integration](experiments/area.md), [shared visibility](experiments/shared.md) and [regional response](experiments/regional.md)

[28 results](experiments/28-functional.md) include renderer feasibility. Follow [implementation status](IMPLEMENTATION_STATUS.md) for the working baseline.
