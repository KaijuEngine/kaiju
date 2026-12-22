# E27 complete — change the first bounce

Read [mission](MISSION.md), [roadmap](ROADMAP.md), [protocol](RESEARCH_PROTOCOL.md) and [E27 results and commands](experiments/27-transport-architecture.md) before starting. E26 is committed at b415a8cc8. The permanent research program began at f9d604a44. The E27 handoff is a working-tree change. Review git status and preserve unrelated tools/content_tools changes.

**Hold all five designs.** All fail spatial error and brightness. The fine operator improves mean moving-light error from 46.14% to 17.93%, but takes 8.21 ms on Android and fails the reverse view. A faster cascade falls to 35.24% sweep error with a median 33 ms stop. An independent 8,192-walk check shows direct lighting at the actual ray hit cuts side error from 20.30% to 10.69% with the same later bounces. Its naive cost is prohibitive. Correcting 64 individual paths per update failed.

All investigators are finished. Candidate code and analyzers are in src/integration_testing/gilab/meshgi, launcher in tools/gi-operators.ps1. Headless desktop and phone suites, repeats, sensitivity and regression checks finished. Raw evidence at %TEMP%/kaiju-gi-27/experiment-27.zip is disposable. Use the report and adjacent CSVs if missing.

**Next assignment** is the fixed-layer redesign in the roadmap before E28. Compare geometry-aligned first-hit integration with light-driven reflected flux. Retain a common cheap later-bounce operator, E26 and C fine controls. Require all E27 gates simultaneously, held-out geometry and actual rendered cost. No additional tuning of the existing predictors. No selection for runtime yet.
