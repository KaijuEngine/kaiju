# Which parts of a lit patch can be shared?

**Reject one shadow decision per patch.** A lamp can cast a narrow shadow on a single triangle, and a representative point can miss the light reaching most of it. In Nocturne replacing just the shadow decision changed the energy by over 21%. Evaluate lamp visibility at the real donor hit or split the visible area conservatively.

## Matched controls

The [CPU comparison](../../../../src/rendering/gi/charts/visible_polygon_test.go) starts with placement-local connected faces with compatible material and nearly coincident normals. Retain clipped fragments of every original triangle. Split the largest area along its longest extent up to 32,768 leaves. Relight an interior point with current textured diffuse response and an exact segment to the lamp. For a receiver, integrate the projected solid angle of each front-facing fragment clipped to its horizon, with visibility to that fragment's center. This replaces the singular area divided by distance squared in the [fixed-area trial](area.md). Separately trace cosine directions to nearest hits and fetch the same leaf values. Keep all zero contributions.

Public tick 12, 48, 48 and 40 weighted queries in the three scenes. Nocturne includes all 36,308 faces and 16,386 initial clusters. The table reports normalized absolute luminance error and total brightness as percentages against independent nearest-hit lighting.

| 32,768 leaves | Gallery | Textured | Nocturne |
|---|---:|---:|---:|
| Largest area first, 65,536 reference draws | 0.687 / 100.461 | 0.588 / 100.588 | 23.334 / 78.643 |
| Largest solid angle at lamp first, 16,384 draws | 0.389 / 99.756 | 0.314 / 99.850 | 18.084 / 83.254 |

For the first row Nocturne reference standard error was 0.435%. The separate angular integration gave 22.204% error and 77.851% energy. Sharing only lamp visibility gave 21.519% and 78.506%. Sharing other attributes with exact per-hit lamp visibility gave 1.070% and 99.514%. The source-directed split still missed with a 1.044% reference standard error. Its angular integration gave 18.737% and 81.263%. Both allocations preserved the 60/120 sealed and 120/120 open positives in the divider tests, all required darkness, lamp changes, return and black response.

A 512² D16 simulated cube sampled at the actual donor reduced Nocturne error to 1.002% and energy to 100.954%. Nevertheless it admitted blocked paths amounting to 1.074% of reference energy. Projecting to the local receiver plane with the same bias admitted 1.097%. Both passed the simple divider and opposite-side lamp. A small aggregate error can conceal invalid transport.

Nocturne's first trial required 15,680 lamp tests and 172,343 unshared fragment visibility segments for just 40 receivers. The light-directed trial required 24,166 and 215,426 plus repartitioning for source motion. These are optimistic quality diagnostics with no budget pass. A future shared index must preserve both segment tests. Reject truncation, missing geometry, darkened positives or fallback that treats unknown as clear.

## Grouping both endpoints

The [hierarchy test](../../../../src/rendering/gi/charts/visible_hierarchy_test.go) uses the actual ramp endpoints and the 32,768 fixed donor pieces at public tick 12. Build separate spatial median trees. Grant free facing rejection and perfect transfer between two subtrees whenever all relevant samples see each other. Charge nothing for wholly blocked pairs. For mixed visibility, choose the cheaper split of either tree recursively. The relaxed count also permits individual exceptions anywhere, including removing a blocked pair from an otherwise visible group. Subtract 2,048 from that relaxed count for the permitted residuals.

| Scene | Receiver × lit donor counts | Clear | Blocked | Exact groups | Relaxed minimum after residuals |
|---|---:|---:|---:|---:|---:|
| Gallery | 8,688 × 7,776 | 39,774,140 | 11,271,385 | 504,937 | 433,270 |
| Textured | 9,424 × 7,649 | 38,159,086 | 12,440,358 | 642,660 | 542,173 |
| Nocturne | 30,860 × 4,216 | 20,948,258 | 40,831,371 | 1,721,739 | 1,434,107 |

Even the relaxed counts exceed 131,072 interactions. At 16 bytes each the Nocturne estimate alone is 22,945,712 bytes. This rejects the fixed trees and disjoint recursive partition for the sampled binary visibility matrix. It cannot bound a different basis, a different donor distribution, masked partial coverage or bounded approximation. The earlier lamp error remains. Repeat with `KAIJU_GI_VISIBLE_REF=1`, the saved inputs below, `KAIJU_GI_POLYGON_LIGHT` unset and `go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleHierarchy'`.

## Shared visibility from the current lamp

The [angular index](../../../../src/rendering/gi/charts/visible_shadow_bins_test.go) stores conservative triangle lists on eight cube levels with 128² finest cells per face. It evaluates the actual lamp segment against the original triangles. It agreed with TinyBVH on all 393,216 saved segments including 48,146 blocked cases, and on 5,120 divider checks with the lamp on either side. Each lamp change requires a rebuild.

| Scene | Logical bytes | Triangle tests mean / P95 / max | Build ms | Queries ms | TinyBVH any-hit ms |
|---|---:|---:|---:|---:|---:|
| Gallery | 526,876 | 22.55 / 43 / 64 | 0.532 | 116.374 | 13.180 |
| Textured | 531,606 | 22.84 / 43 / 86 | 1.036 | 120.255 | 19.628 |
| Nocturne | 739,936 | 111.43 / 289 / 516 | 35.220 | 576.796 | 38.950 |

The first CPU measurement rejects CPU relighting with this structure. Each row prices 131,072 actual lamp segments. The index also verifies nearest distance, so this comparison does not isolate any-hit speed. Neither the memory figure nor precision establishes a GPU performance result. Run `go test -count=1 -v -run '^TestVisibleShadowBins' ./rendering/gi/charts` with the inputs below and two workers.

## Reproduce

Use the public inputs in [visible demand](visible.md). From the repository root with the configured Go cache run the following in PowerShell.

```powershell
$env:KAIJU_GI_CHART_INPUT="$PWD\.cache\gi-chartcheck"
$env:KAIJU_GI_VISIBLE_REF="1"
$env:GOMAXPROCS="4"
Set-Location src
go test -count=1 -v ./rendering/gi/charts -run '^TestVisiblePolygon'
$env:KAIJU_GI_POLYGON_DENSE="1"
go test -count=1 -v ./rendering/gi/charts -run '^TestVisiblePolygon$'
Remove-Item Env:KAIJU_GI_POLYGON_DENSE
$env:KAIJU_GI_POLYGON_LIGHT="1"
go test -count=1 -v ./rendering/gi/charts -run '^TestVisiblePolygon'
```
