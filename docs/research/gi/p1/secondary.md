# Sharing a second receiver near contact edges

[Gallery in motion](secondary.mp4) places disabled on the left and live first bounce on the right. Both views use 1280×720. The 363 consecutive captured frames play at 30 fps. Capture and video encoding are separate from performance runs. [Raw measurements and failing comparisons](secondary.zip) include identities, paired timings and replay inputs.

## Decision

Keep this as a regression player. It reduces active work on the desktop while preserving the measured door and motion behavior. It misses the Nocturne moving target, all measured idle targets and hidden-color accuracy. Gallery on the physical Surface Duo 2 spends more than seventeen times the moving budget even with tracing disabled. This rules out keeping these per-pixel contact and filtering passes in production. Mobile lookup alone has a different cost and cannot be inferred from this test.

## Test and implementation

Codex, local changes over `97ec07f8d`. Use [the same fixtures](general.md#saved-fixtures) and [request runbook](requests.md#reproduction) with `second1`, suffix A, `KAIJU_GI_REQUESTS=2`, `KAIJU_GI_VISIBLE=1` and 32 directions. The Windows captures use original material images. Android uses the same game.dat per scene with `--visible --visible-requests 2 --visible-rays 32 --point-shadows --material-texels --reuse-archive` on the side-by-side session build. Both Android arms include the 2 MiB constant material texel mirror. Keep original graphics, hidden triangles, point shadows, game motion and final presentation. Run commands under [tools/gi-production](../../../../tools/gi-production/PLAY.md). Replay from the repository root with the extracted records, for example

```powershell
$check = 'tools/gi-production/android'
python -B "$check/visible_pixels.py" --replay gi-second1-gallery-tourA.json
python -B "$check/visible_pixels.py" --replay gi-second1-gallery-r32-door.json
python -B tools/gi-production/desktop_visible_cost.py --replay gi-second1-nocturne-costA
python -B "$check/visible_cost.py" --replay gi-second1-gallery-r32-zero-cost
```

[Assignment](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_assign.comp) keeps the fixed interior sample where valid. Pixels that cannot safely reach it may request one other covered position in the same world bin. [The second dispatch](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_secondary.comp) repeats the guard for every proposed link. Unresolved or excess pixels keep private samples. The request list borrows the second incident plane until [publication](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/firsthit_filter.comp). No new buffer. At 173,300 Nocturne bins and a 32,768-entry list it needs 824,276 bytes.

[Independent coverage replay](../../../../src/rendering/gi/charts/firsthit_secondary_test.go) matched the GPU for both public Nocturne views. Tick 12 fell from 27,898 to 17,336 sites, including 454 secondary and 4,929 private. Tick 61 fell from 28,839 to 17,238, including 438 secondary and 5,752 private. Run `TestSecondaryAssignmentGPU` and `TestFirstHitFilterGPU` with [Vulkan and chartcheck enabled](firsthit.md). Retain overflow, invalid guard, visibility and missing-tap checks.

## Integrated evidence

One short balanced four-launch block per moving or idle comparison, 32 warm frames then 120 samples per launch. Each row shows incremental whole-frame milliseconds over its own matched disabled runs. Zero includes the current coverage, assignment, publication and material work with immutable zero results. P95 is paired. These results have no sustained or thermal qualification.

| Device and scene | Live moving mean | Live P95 | Live idle mean | Zero moving mean | Zero idle mean |
|---|---:|---:|---:|---:|---:|
| RTX 4080 SUPER Gallery | 0.541 | 0.668 | 0.558 | 0.358 | 0.347 |
| RTX 4080 SUPER textured | 0.758 | 1.120 | 0.820 | 0.408 | 0.446 |
| RTX 4080 SUPER Nocturne | 2.558 | 3.804 | 2.710 | 0.435 | 0.414 |
| Surface Duo 2 Gallery | 66.560 | 70.397 | 70.164 | 51.323 | 53.303 |

The desktop Nocturne moving control added 3.394 ms. Sharing saved 0.836 ms, leaving a 1.558 ms miss. The mobile Gallery moving GPU increment was 66.477 ms live and 51.266 ms at zero. The difference between the full-frame increments was 15.237 ms across separate blocks. This does not isolate the transport shader. Gallery reported 12,715,952 GPU bytes on Android before the 3,194,880-byte cube, mirror, host data, retirement, driver and build peaks.

Windows off matched earlier request players at all 1,089 samples. The three matched-zero tours were identical to off. All three live tours recorded 327 gains and 36 exact blackouts each. The physical Duo 2 repeated these checks on Gallery and the textured pair. The first textured zero capture lost its ADB connection after the off arm. Keep that incomplete record and use zeroB for the completed pair. The package checksum stayed unchanged. Both devices passed all 71 sealed and 80 open Gallery door checks including switches at 41, 81 and 121. The door still rebuilds the world. Cumulative open gains were 36,955,266 and 36,878,880 RGB codes on Windows and Android. Retired sites changed from 892 to 1,262. Feedback lags the actual image.

Windows Gallery retained P95 one code at the diagonal and bin boundaries, with peak temporal deviations of 0.19 and 0.25 at the earlier floor and bench witnesses. Against the black reflector the powered hidden patch gained an average 1.95 red codes. Color is present but weak.

### State at the pivot

On the physical Duo 2, Nocturne at mapped zero matched off in all 363 frames with 27–22,446 retired sites and 25,505,968 reported GPU bytes. The timing capture was interrupted during idle for the owner pause and is excluded. The archive retains its partial records. No 32-direction live Nocturne run on this phone for this build. The earlier device loss remains unresolved.

The opt-in `--opaque-depth` visible harness now verifies advancing counters on matched pixel and timing submissions. The new Nocturne Android build `8d38cbe4…` reused the matching archive. The older general editor did not recognize the sampler at binding 13. Revalidation with the matching second1 editor passed before and after installing the updated harness in a copy. No depth-first run of this build took place.

### Independent hidden donor check

[The linear reference](../../../../src/rendering/gi/charts/visible_reflector_test.go) checks the primary and shadow paths for all 37,373 powered pixels and stratifies 256 points per tick over eight poses. Compare the first-bounce difference against an otherwise identical black reflector with 4,096 reference rays per point. Run `go test -count=1 -v ./rendering/gi/charts -run '^TestVisibleReflector$'` from src with the saved chart input. The 32-direction CPU packet replay **missed 1,630 of 2,048 positives** and recovered 55.55% of red energy. Receiver luminance error for this contribution was 106.06%. The old face-dependent sequence using export order instead overshot at 361.40% red energy. Runtime face order may differ. These are estimates at receiver points before display reconstruction. Do not compare the linear ratios directly with the displayed code gain.

### Authoring and unresolved checks

Separate Windows project copies passed disk validation before and after. Gallery retained 25 entities, five components and 5/5 editable materials. The textured pair retained 27, five and 6/6. Nocturne retained 16, four and 2/2. Geometry, materials and component settings were unchanged in the measured games. The black control is an isolated diagnostic. [Previous authoring checks](general.md) remain separate. Live editing, inspector response, final native captures, AA, lifetime, absolute peaks and held-out and sustained trials are open. No P1 exit.

## Adaptive patches

[The CPU challenger](../../../../src/rendering/gi/charts/visible_patches_test.go) certifies the convex hull of an 8×8 uniform-owner patch and each contributing world point against actual contact segments, ambiguous prisms and the 25 cm radius. Subdivide on mixed depth owners or failed support, down to 2×2. Count the unresolved pixels with explicit assignment. Audit every accepted contribution independently. Repeat with `KAIJU_GI_PATCH_FULL=1` and `go test -count=1 -v ./rendering/gi/charts -run '^TestVisiblePatches$'` using the same chartcheck inputs.

Across 28 public poses per game, 157,671,830 tested links had zero blocked, unsafe or distant contributions. No coverage or return failure. The first run used a binary MiB threshold in the test. Re-evaluating the logged byte counts against the required 32,000,000 bytes rejects 21 Nocturne poses. Keep both records. Reported maxima are independent.

| Scene | Peak sites | Peak fallback pixels | Highest fallback share | Peak modeled GPU bytes |
|---|---:|---:|---:|---:|
| Gallery | 1,846 | 28,584 | 3.102% | 17,670,784 |
| Textured | 2,152 | 39,840 | 4.323% | 18,284,960 |
| Nocturne | 17,893 | 209,874 | 27.802% | 32,457,280 |

Reject this layout. It already exceeds the allocation before host, driver, alignment, overlapping frames or additional construction scratch. A different storage layout could reuse a working plane, but would retain the substantial per-pixel exception workload on detailed geometry. This test measures coverage and counts alone. No claim about patch speed or reconstructed quality.
