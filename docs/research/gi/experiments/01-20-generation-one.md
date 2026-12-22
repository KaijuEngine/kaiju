# Experiments 1–20

See [detailed measurements and commands](../../../engine/gi_laboratory.md).

- E1 fixed paths isolated diffuse transport. E2 persistent samples and E2.5 matched stresses established the analytical lab.
- E3 adaptive history survived. E4 guiding was retired. E5 spatial refinement and staggered refresh, E6 prediction, E7 selective prediction and E8 direct sampling separated workload from quality.
- E9 restructured the pipeline. E10 incremental Delta was retired. E11–12 tested event response, holds and ranked schedules.
- E13 temporal, E14 confidence, E15 localized and E16 guided improved reconstruction but left visibility ambiguity. E17 paired visibility measured blocked paths. E18 correction favored stability, E19 recovery targeted stops and E20 simplification established the freeze.

Commit d06825776 selects E17 Visibility as v1. It handled all eight E26 analytical stops and averaged .003577 moving MAE. Keep this reference distinct from real triangle-mesh comparisons.
