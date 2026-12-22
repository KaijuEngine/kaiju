# Experiments 21–26

| Source | Outcome |
|---|---|
| [E21](../../../engine/gi_mesh_experiment.md) | Mesh instances, bounded pages, camera discovery, streaming, Vulkan fixture and independent five-bounce reference. |
| [E22](../../../engine/gi_persistent_experiment.md) | Preserve donor lighting across camera changes. Static primary gallery brightness 57.82%. |
| [E23](../../../engine/gi_energy_experiment.md) | Separate incident energy and receiver reflectance, reaching 94.06%. |
| [E24](../../../engine/gi_differential_experiment.md) | Signed regional changes. Gallery relight MAE .003307. |
| [E25](../../../engine/gi_selective_experiment.md) | Selective link repair and sparse propagation. Relight MAE .003366. |
| [E26](../../../engine/gi_indexed_experiment.md) | Direction masks and incremental visibility. Same measured output as E25. Small panel saved 53–61% on Android, broad reflector cost 22–26% more. |

E26 phone CPU on Samsung SM-F936U1 averaged 2.060 / 3.879 / 6.417 ms for settled view, orbit and lamp. Repeated Sentry cost 17.880 ms including 10.711 ms tracing and transport, 3.581 ms preparation and 3.567 ms propagation. Full gallery lighting used 14,032,680 bytes. Reduced phone profile ran orbit and lamp under 3 ms but reached only 89.42% primary brightness. Desktop Vulkan fixed lamp cost 1.625 ms above direct. Android rendering unmeasured.

Recomputed normalized absolute luminance errors from energy.csv using [the benchmark protocol](../BENCHMARKS.md). E21–26 settled gallery errors were 52.6, 51.2, 30.6, 30.6, 30.6, 30.6 percent on desktop. Errors at rigid frame 255 were 58.0, 67.5, 67.8, 67.8, 66.9, 66.9 percent. E26 measured only three passing stops of eight on the analytical bridge. Preserve the distinction between energy, spatial accuracy and temporal response.
