# Contact lighting on constrained charts

The [local geometry](localmesh.md) allows two separate sides of a blocker to carry different values. All tests here use the 23 Gallery boxes and the [calibrated matte inputs](unity-walks.md). This is an offline screen. The CPU solver uses the same production guided transport, first-hit material inputs and sixteen orders with a private receiver layout. Rendering, motion and supported runtime construction require separate tests.

## What changed at the two contacts

The previous uniform grid could give a single buried vertex responsibility for opposite sides of a solid. A cut mesh preserves the exposed boundary. A site shifted slightly toward its largest incident triangle can still be hidden from a neighboring triangle. Five probes failed that test in the first trial. The corrected origin must have a clear path to every point in every incident cell. The geometry check sweeps the three edges of each triangle to that origin. The SDK version repeats the test on representable FP32 values.

Several narrow strips also had no samples between their boundaries. A medial row uses the existing longitudinal spacing halfway across each qualifying strip. It adds 34 sites in the two Gallery states. [Geometry and costs](localmesh.md) include strips too short to receive a new site.

## Representation test

Each shifted site touched on a changed matte face receives an independent estimate from two runs of 2,048 paths using seeds 20261223061 and 20261223062. Estimate order 16 and reapply the Kaiju view-dependent diffuse scale. Preserve the original field on other faces. These trials use authored coordinates, FP32 lookup records, black exterior, an unshadowed primary direct control and shadowed secondary transport. The regular U5 sample and mask remain fixed. Use percentages of the separate reference energy.

| Offline field | Lit tour error | Open error | West brightness | Floor brightness |
|---|---:|---:|---:|---:|
| Original CPU interpolation | 3.62% | 5.97% | 71.65% | 39.72% |
| Largest cell offset, rejected | 2.41% | 3.01% | 93.12% | 101.39% |
| Shared exterior origin | 2.39% | 3.05% | 95.12% | 102.96% |
| Shared exterior with medial row | 2.35% | 3.05% | 99.14% | 102.96% |

The two West estimates without the extra row were 95.26% and 94.98%. With the row they were 99.00% and 99.28%. Use the same seeds within a trial for repeatability. Site numbering changes between geometries. These are development samples selected after inspection of the control.

## Real guided CPU transport

[The overlay](../../../../tools/gi-production/verify/comparison/unity/localfield.py) keeps the 6,228 physical slots, repurposing inactive slots in cut quads. Only 6,130 and 6,134 are active with medial rows, or 1,029,840 and 1,030,512 direction slots respectively. Compact donors use the same 0.35 cell and 168 directions. The original triangle normals and textures stay in use. For remapped faces both first-hit placement and feedback interpolation change. Uncut receiver rows retain the original algorithm, with their indirect inputs affected by the changed world. The old per-face padding and seam averaging cannot write into reassigned slots.

* The first run had duplicated sample rotations on the second triangle of each changed pair. All 316 missing cell queries were inside a solid. The initial triangle intersection test also rejected 267 interpolation segments, including 266 starting exactly on foreign surfaces. The [independent segment audit](../../../../tools/gi-production/verify/comparison/unity/localfield_audit.py) found no positive interior crossings. The initial arrays and instrumented repeat agree exactly. Keep the first result rejected.
* Restore the original rotation per physical slot and classify open segments against solid interiors. Disallow feedback at strictly buried lifted hits. Do not infer a missing primary direct sample from that feedback rule. Recover only convex, valid face hits when FP32 reconstruction escapes a face. This left 17 sealed and seven open first hits rejected before interning.
* For those 24 rays, the strict variant compares the nearest box slab to all 276 triangles in double precision. Both readers agreed on distance and owner for every ray. Six triangle IDs changed. Material sampling, orientation and proposal acceptance still use the actual hit. This costs an additional 552 box and 6,624 triangle tests per pair of builds. A second build per state verifies convergence.

| Corrected medial result | Sealed | Open |
|---|---:|---:|
| Packed chart table | 50,916 B | 37,192 B |
| Field bytes reported by Go | 7,814,050 | 8,267,914 |
| Donors | 9,284 | 9,832 |
| Local donor lookups | 5,080 | 4,137 |
| Strictly buried | 197 | 128 |
| Candidate triangles visited | 23,192 | 19,407 |
| Exposed misses, blocked legs or empty stencils | 0 | 0 |
| Desktop construction, single observation | 95.04 ms | 95.56 ms |

The field counts exclude temporary overlay arrays, chart data, ray tracing scratch, executable and renderer allocations. The production ray cap concerns primary visibility slots. Charge the classifier, secondary segment tests and fallback work separately. Do not infer device memory or cost compliance. Both operators passed their contraction checks. Mean per-tick relative absolute RGB deviation from recomputing all orders over the complete stored field was 0.214% over 372 tour ticks, worst 0.466%. Zero-energy ticks required exact equality. The open state compares one fresh solve. The archived initial sealed and three blackout poses remain dark.

| Strict CPU result | Samples | Normalized absolute error | Brightness |
|---|---:|---:|---:|
| Lit tour | 11,404 | 2.30% | 99.79% |
| Open door | 6,498 | 2.99% | 100.44% |
| West at 221 | 56 | 2.50% | 99.45% |
| Floor at 41 | 34 | 4.07% | 103.15% |

## Reproduce

[Fields and logs](resume-local.zip) have SHA-256 `ef9abc99a8825a1deaa2d11f765ac3ef835d1bd942405d55591c3eefae8d4f45`. Extract into a fresh directory. The initial instrumented diagnostic uses `gi-localdiag`. Other saved variants are `gi-localfix`, `gi-localmid` and `gi-localstrict`. The timing lines vary on rebuild. The controlled mobile comparisons use separate archives.

```powershell
$u = 'tools/gi-production/verify/comparison/unity'
python -B "$u/localmesh_score.py" --all --initial
python -B "$u/localmesh_score.py" --all
python -B "$u/localmesh_score.py" --all --medial
python -B "$u/localfield_audit.py" EXTRACTED_DIRECTORY
python -B "$u/localfield.py" --medial --strict --replay EXTRACTED_DIRECTORY/gi-localstrict.jsonl
python -B "$u/localfield.py" --medial --strict NEW_OUTPUT.jsonl
```

Use `--initial` for the original field, no flags for the correction and `--medial` for the extra row without the strict retry. Fresh poses and walks use the [original dependencies](unity-walks.md). No cached image or lighting sample is an input to the guided transport. The offline reference is exclusively for scoring.
