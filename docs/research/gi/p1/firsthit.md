# P1 · Bounded GPU first hits

**Retire fresh dense cosine sampling as the live update.** On the RTX 4080 SUPER the 128-ray arithmetic passed the three sampled game views but missed both small-emitter controls. Even without rasterization or game presentation, it used about nine times the entire desktop mean budget. Keep the [compute shader](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit.comp) as a bounded accuracy control.

## Reproduce

From 97ec07f8d with these workspace changes and the [public exports](visible.md#reproduce), use the installed Vulkan SDK. The replay compiles the shader directly. Use the physical game for production timings.

```powershell
$env:GOCACHE='R:\Temp\gocache'
$env:KAIJU_GI_CHART_INPUT="$PWD\.cache\gi-chartcheck"
$env:KAIJU_GI_VISIBLE_REF='1'
$env:KAIJU_TEST_VULKAN='1'
Set-Location src
go test -count=1 -v ./rendering/gi/firsthit
go test -count=1 -v ./rendering/gi/charts -run '^Test(First|ActiveFirst)'
```

The [batch](../../../../src/rendering/gi/firsthit/batch.go) supplies original world triangles, a threaded binary tree, opaque diffuse and emissive inputs, and points on original triangles. One group per point evaluates two-sided first hits, front-side contributions and independent light visibility. Limit each ray to 8,192 nodes and each submission to 4,194,304 possible primary and shadow rays. Overflow is invalid. No stored link graph. The [tests](../../../../src/rendering/gi/charts/firsthit_test.go) read back incident diffuse irradiance divided by π and node counts. They change a point light using a 2,112-byte header, check full upload equivalence, enforce blackout, force invalid traversals and reproduce the initial result on restoration.

## Quality

Each cell gives normalized absolute luminance error / relative brightness in percent. The emitter uses 120 points per state at five divider positions against 65,536 independent rays. Each saved game uses tick 12 and one occupied pixel per 160 × 120 stratum against 16,384 independent rays at the identical point. Covered area weights each stratum. Both paths apply the receiver diffuse response once. The saved controls have geometric normals, original vertex paint, level-zero diffuse and metallic factors. No later bounce, post, receiver interpolation or visual verdict.

| Rays | Sealed | Open | Gallery | Textured | Nocturne |
|---:|---:|---:|---:|---:|---:|
| 8 | 108.56 / 63.94 | 107.26 / 46.05 | 21.37 / 90.76 | 21.08 / 93.19 | 71.90 / 109.99 |
| 32 | 40.34 / 79.93 | 44.01 / 81.40 | 7.72 / 102.07 | 10.28 / 103.22 | 39.06 / 113.82 |
| 64 | 21.51 / 113.23 | 25.58 / 112.65 | 4.18 / 99.18 | 4.72 / 99.44 | 19.43 / 107.95 |
| 128 | 17.20 / 90.59 | 19.48 / 86.95 | 2.31 / 100.91 | 2.67 / 101.19 | 14.02 / 100.95 |
| 4,096 | 1.43 / 101.12 | 1.41 / 101.07 | 0.127 / 100.032 | 0.149 / 100.024 | 1.981 / 99.429 |

Every sealed dark point stayed zero. Eight rays lost 48/60 sealed positives and 106/120 open positives. At 32 rays losses were 18 and 43. Higher counts retained all positives. Weighted reference standard errors were 0.097%, 0.119%, 1.044% on 48, 48 and 40 points. One fixed shader sequence per count cannot bound directional bias or temporal variance.

## Explicit emitter and GPU receiver follow-up

`TestFirstArea` uses eight cosine directions plus eight explicit draws from the emissive area distribution. It keeps direct emission separate from the reflected-light estimator. Across the divider phases, 60/120 sealed and 120/120 open probes gained light, with no leakage. The respective error and brightness pairs were 3.326% and 96.674%, then 3.282% and 96.719%. This removes the missing-source failure for that control. It does not repair variance under arbitrary point lights.

`TestSiteGPU` used the public tick 12 and the earlier peak demand view of each saved scene. With CPU-generated ownership, all six GPU address replays passed the coverage and obstruction checks within 31,087 sites. The [actual in-game receiver](visible-game.md) now uses original raster ownership. Keep CPU and GPU counts separate. The shipped game does not read the image back during ordinary play.

## Cost and limits

[Active-set replay](../../../../src/rendering/gi/charts/firsthit_active_test.go) used the 30,860 actual ramp sites from Nocturne tick 12. Each arm includes synchronous submit, queue wait and result transfer. Alternate empty and working commands with the same upload, output and group count. Discard one warmup pair. The ordinary clock returned zeros for empty arms. Repeating with Kaiju's high resolution timer gave the following medians of nine pairs per batch.

| Rays per site | Batches | Node visits | Work ms | Empty ms | Difference ms |
|---:|---:|---:|---:|---:|---:|
| 1 | 1 | 3,660,863 | 1.1907 | 0.1269 | 1.0638 |
| 128 | 2 | 487,421,267 | 9.0058 | 0.2142 | 8.7916 |

The single-ray shader uses only one lane for traversal per 64-lane group. This limits the conclusion to this implementation. The two-batch total sums medians. It repeats the resident geometry setup outside the timed intervals. Empty subtraction is diagnostic and includes synchronization noise. Measure any replacement inside the game. No mobile extrapolation.

Packed geometry costs 112 bytes per triangle less 32 bytes per batch. Nocturne uses 4,066,464 bytes plus 2,323,756 material bytes with a shared one-pixel white tile in this test. The original 64² white map adds 16,380 bytes. Count query and result storage, construction scratch, overlapping allocations, GPU upload and CPU retention separately. No budget pass from payloads alone.

Across 16,384 CPU ray pairs, the packed geometry matched TinyBVH visibility. At seven coplanar contacts the winning triangle differed by 1–3 float units in the final distance. Unculled traversal confirmed the packed winner. Opposite normals and different materials can change radiance. Keep these cases open. Only the saved-input test has exercised this shader on the GPU. Production snapshot integration, device precision, saturation, motion stability and full-frame quality remain open.
