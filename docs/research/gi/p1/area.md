# P1 · Fixed world-area donors

**Reject this pool for the live point-light response.** At public tick 12 in Nocturne, even 4,096 donors with exact visibility gave 50.13% normalized absolute error and 81.48% brightness. Six denser repeats all exceeded 46% error. One repeat missed a positive point and another produced a geometric weight sum of 484.69. Stop before clustering or GPU implementation. Keep the [first-hit path](firsthit.md) for integration.

## Comparison

The [CPU test](../../../../src/rendering/gi/charts/visible_area_test.go) on the 97ec07f8d workspace uses all original world triangles, irrespective of camera visibility. A randomized Hammersley sequence selects one point in each equal stratum of cumulative triangle area. The within-triangle area coordinate and a scrambled radical inverse give uniform barycentric samples. The same points, paint and texture coordinates survive lamp changes. Re-evaluate authored diffuse response, point attenuation, geometric incidence and exact lamp visibility on each update.

At each lifted receiver, require both facing cosines to be positive and the closest two-sided hit to be the actual donor triangle. Multiply its outgoing RGB by the sample's area times both cosines divided by π times squared distance. Blocked samples retain zero weight. No clamping of the geometric term, redistribution of missing energy, history, cluster approximation or spatial reconstruction. Evaluate the receiver BRDF once at the original pixel. This checks the point-light term only. The explicit emitter has a [separate control](firsthit.md).

### Original public queries

Use the same tick 12 positions and foreground counts as the saved [GPU control](firsthit.md#quality), with 16,384 independent cosine rays per point. Gallery and textured use 48 queries each. Nocturne uses 40. Error and brightness are weighted linear indirect luminance percentages. Reference standard errors were 0.097%, 0.119% and 1.044%. No sparse positive was lost.

| Scene | Samples | Error | Brightness | Lamp rays / lit points | Receiver tests / accepted | Peak lit weight |
|---|---:|---:|---:|---:|---:|---:|
| Gallery | 2,048 | 2.59% | 99.51% | 961 / 503 | 18,986 / 16,569 | 1.067 |
| Gallery | 4,096 | 1.90% | 99.66% | 1,925 / 1,003 | 37,919 / 33,120 | 1.089 |
| Textured | 2,048 | 3.05% | 99.69% | 962 / 498 | 18,542 / 15,215 | 1.083 |
| Textured | 4,096 | 2.14% | 98.95% | 1,924 / 978 | 36,491 / 30,049 | 1.486 |
| Nocturne | 2,048 | 69.98% | 71.16% | 978 / 168 | 3,130 / 1,196 | 5.553 |
| Nocturne | 4,096 | 50.13% | 81.48% | 1,991 / 352 | 6,694 / 2,477 | 1.628 |

Peak lit weight sums the projected weights of accepted lit samples at one receiver. These already exceed the entire unit cosine hemisphere in each case. The fixed-area point approximation gives an arbitrarily large weight to a sufficiently close sample. Accurate segment visibility alone cannot repair this. In Nocturne only about 8% of samples receive positive reflected radiance. Seeing a dark patch or a single near sample can dominate a local estimate.

### Dense Nocturne repeats

Each independent seed changes the world samples, reference rays and 300 foreground pixel strata representatives. Each set covers 741,804 pixels. Use 8,192 independent cosine rays per query. The mean weighted reference standard error was 1.36%. Each cell below gives error / brightness in percent.

| Samples | Seed 0 | Seed 1 | Seed 2 | Seed 3 | Seed 4 | Seed 5 |
|---|---:|---:|---:|---:|---:|---:|
| 2,048 | 96.30 / 102.52 | 198.52 / 232.76 | 82.11 / 118.74 | 62.48 / 70.62 | 71.71 / 92.90 | 66.63 / 47.50 |
| 4,096 | 50.08 / 62.88 | 351.36 / 360.12 | 78.13 / 108.58 | 46.08 / 80.49 | 49.96 / 68.19 | 78.75 / 91.07 |

The 2,048-point mean error was 96.29 ± 54.09% and brightness 110.84 ± 67.94%. The 4,096-point mean error was 109.06 ± 125.54% and brightness 128.55 ± 120.31%. These approximate 95% Student t intervals are particularly unreliable under the large outlier in seed 1. The second interval alone cannot confirm rejection. The worst lit weight reached 21.22 and 484.69 respectively. The estimates lost 2 and 1 positive incident samples of 1,800. The gain defect, repeated per-view errors and lost positives independently preclude promotion.

### Divider and updates

Keep all five divider phases and 240 original queries. Replace the emitter with a white diffuse panel and illuminate it from (−0.625, 0.375, 0). Other surfaces absorb. Compare incident light against 16,384 cosine rays per point. Both pools retained 60/120 positives sealed and 120/120 open, with exact zero behind the divider. At 2,048 points sealed and open gave 1.33 / 101.32% and 0.58 / 100.13%. At 4,096 points they gave 0.67 / 100.57% and 0.57 / 100.16%. The lamp moved by 0.125 m, the relit samples changed, and returning reproduced the originals. Blackout and black reflectors gave zero.

## Reproduce

Use the [public fixtures](visible.md#reproduce) from the repository root. These CPU tests check the implementation and report the estimator's failure. They make no hardware, memory qualification, performance or full-frame claim.

```powershell
$env:GOCACHE='R:\Temp\gocache'
$env:KAIJU_GI_CHART_INPUT="$PWD\.cache\gi-chartcheck"
$env:KAIJU_GI_VISIBLE_REF='1'
$env:GOMAXPROCS='2'
Set-Location src
go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleArea(Divider)?$'
$env:KAIJU_GI_AREA_DENSE='1'
go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleAreaDense$/^nocturne$'
```
