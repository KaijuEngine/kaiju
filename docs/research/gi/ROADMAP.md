# Research roadmap

One assignment covers a complete architectural question. Letters and variants are internal trials. Change sequence only with a documented dependency or decision. Failed gates stay open until measured again or explicitly superseded.

| Milestone | Decision and scope | Exit evidence |
|---|---|---|
| 1–20 | Establish diffuse GI and freeze the analytical reference | [Generation one](experiments/01-20-generation-one.md) |
| 21–26 | Establish mesh transport, hierarchical cache and sparse corrections | [Mesh results](experiments/21-26-mesh-transport.md) |
| 27 | Can persistent transport replace the recurring fine Monte Carlo solve? Compare sparse radiosity, compressed local operators and a hybrid with measured residuals. Test hierarchical storage, conservation, incremental input and multiple bounces. | [Core gates](ACCEPTANCE.md) or a documented architectural failure with next discriminating test |
| Fixed layer redesign | [E27 report](experiments/27-transport-architecture.md) rejected all five E27 designs. Before E28, compare geometry-aligned first-hit integration and light-driven flux distribution with the same cheap later bounces. Include hidden surfaces and actual image reconstruction. | All E27 gates together, an additional unseen scene, measured rendered overhead and no recurring high-sample gather. Reconsider the entire fixed representation if both fail. |
| Split transport and display | [Fixed layer evidence](experiments/fixed-layer.md) rejects both first-hit designs on the shared grid. Compare mesh-connected conservative energy transfer with a separate visible receiver solve against a persistent world-space control. Decide whether the two representations together can meet the fixed gates before extending motion. | All fixed gates in one configuration. Isolate later bounces, require off-screen support, camera disocclusion and independent complex geometry. Charge construction, residency, rendering and phone costs. |
| 28 | Make moving geometry cheap and reversible. Keep the fixed layer, overlay finite-path occlusion, insertion, removal, rigid and deforming participants, dynamic emission, multi-edits and broad repair. | Small edit ≤1.5 ms, Sentry ≤2 ms, broad mean ≤3 ms on Android, 32 movers, motion error ≤25%, recovery ≤4 frames and zero sealed leaks |
| 29 | Complete lighting and materials. Share transport across local lights, sun, sky, textured emission, albedo edits, area lights, alpha-tested foliage, directionality and indoor/outdoor transitions. | 32 active lights among thousands of candidates, continuous day/night, energy, thin-wall and edit tests |
| 30 | Select hardware execution. Measure CPU, hybrid and GPU paths with resident storage, dirty uploads, SIMD block kernels, frame pacing and contention. | End-to-end hardware gates on physical target devices |
| 31 | Integrate into real projects. Streaming, serialization, background construction, eviction, quality tiers, diagnostics and editable authoring. | Connected city, hundreds of buildings, thousands of rooms, rapid traversal, moving occupants, local events, bounded memory |
| 32 | Competitive qualification. Begin collecting common fixtures at 27, add glossy transport as a separate cooperating track before broad comparisons. | Matched image quality and matched time curves, blind comparisons and sustained hardware results |

Start phone measurements and feasibility checks for rendering early. Do not wait for 30 to discover a bandwidth or integration problem. Never silently promote a failed candidate.
