# Unreal 5.9 U3 linear-light check

**Native direct lighting missed the 5% limit on all 25 powered views.**
The maximum discrepancy was 102.337% in the closed vault. Unreal's
shadowed point light leaves the direct image black there. The
[Kaiju calibration](local-linear.md#finite-blocker-edges) lets direct
light through the partition. Disabling both Unreal point shadows and
occlusion queries brought the worst direct gap to 4.589%. This
diagnostic also changed the indirect signal. Retain native lighting as
the primary result and withhold any quality or cost ranking.

## Capture and controls

The [display replay](unreal-replay.md) used U2. The U3 measurements
use the separate Windows Development player in
`.cache/gi-ue59/Linear2/Windows`, Unreal 5.9.0, D3D12 SM6, RTX 4080
SUPER. Its inner Afterlight.exe SHA-256 starts `fe93d2b3b773`.
The game UCAS matches U2 at `25e126f3a5b3`. These readbacks are
untimed. They do not measure the overhead of the U2 player.

Reject the first `Linear` build. All 12 logs repeated the last selected
tick after the completion marker, 372 on tour and 160 at the door.
Checking the last filename alone would miss the overwrite. In U3 the
[view extension](../../../../tools/gi-production/verify/comparison/unreal/Source/Gallery/GalleryLinear.h)
clears its request as soon as it takes the render tick. A final view
on exit cannot reuse that request.

The game camera callback reads scene color before depth of field and
tone mapping. It requires a 1280 × 720 PF_FloatRGBA view. Every saved
event reports unit pre-exposure, final GI method 0 or 1 as requested,
and the expected view location within 0.001 cm. The ordered probes
are tour ticks 10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221,
325, 328, 360, 361 and 372, with the first 11 of these also sampled
on the door route. Tour pose index is (tick − 1) modulo 360. The
door camera is fixed. The markers establish camera settings and eye
position. They cannot prove individual GPU pass execution.

The [archive](unreal-linear.zip) contains 168 grids, 12 filtered logs,
the exported scene and a manifest. Its SHA-256 is
`4614817e5415be6d73782b881cadd0ba6942390414b0586fd64b9abbed39377c`.
I re-read all 1,238,630,400 raw bytes in `.cache/gi-ue-cal2`. Each
little-endian RGBA16F plane has 921,600 pixels. The collector checks
finite nonnegative RGB, hashes the full plane, records the RGB peak,
and retains RGB at x = 4 + 8i and y = 4 + 8j on a 160 × 90 grid.
The source verification reproduced every member byte for byte.
Only the original planes can independently confirm the full hashes
and peaks. The compact archive retains the grids alone for color.

## Direct comparison

Both engines use the common [matte probe selection](../../../../tools/gi-production/verify/comparison/unity/linear.py)
and [finite Kaiju grids](local-finite-linear.zip). The geometric
reference retains Plaster and Vermilion, 315,166 of 403,200 grid
locations across 28 poses per arm. Convert RGB to Rec. 709 luminance
with weights 0.2126, 0.7152 and 0.0722. For each powered view sum
absolute differences between the two GI-off luminances. Divide by
the summed unshadowed inverse-square diffuse reference at that view.
The reference includes a 0.96 diffuse factor. It excludes native
specular response. With this denominator the gap can exceed 100%.
The three blackout views have no positive denominator and are tested
separately.

| Powered views | Native `light` | `noshadow` | `noquery` |
|---|---:|---:|---:|
| Tour, 14 | 5.082–15.417% | 4.040–4.394% | 4.040–4.394% |
| Closed, 10/40/81/84/120 | 102.337% | 4.485% | 4.485% |
| First open, 41/121 | 50.120–50.210% | 40.446–40.602% | 4.5885% |
| Other open, 44/60/80/160 | 20.211–20.226% | 4.588% | 4.588% |
| Views at or below 5% | 0/25 | 23/25 | 25/25 |

The second arm disables casting shadows on the point light. The third
also sets `r.AllowOcclusionQueries 0`. Only door 41 and 121 have
different full GI-off hashes between these two diagnostic arms. On
41 the off RGB peak rises from 0.028107 to 0.064270. The first-frame
miss is sensitive to queries. This test does not identify a specific
occluded draw or establish how much of the shadowed error is due to
queries. No shadowed query-disabled control was taken.

## Response and residuals

The table shows signed mean added luminance on the matte samples,
computed as shared minus off. No clipping, fitted exposure, masking of
negative values or frame shifts are applied.

| Route and tick | Kaiju finite | Native | No shadows | No shadows or queries |
|---|---:|---:|---:|---:|
| Tour 10 | 0.129912 | 0.009575 | 0.009834 | 0.009834 |
| Tour 221 | 0.216418 | 0.033466 | 0.035403 | 0.035379 |
| Blackout 325 | 0 | 0.023853 | 0.024440 | 0.024436 |
| Blackout 328 | 0 | 0.018923 | 0.019372 | 0.019367 |
| Blackout 360 | 0 | 0.001707 | 0.001745 | 0.001745 |
| Relit 361 | 0.137011 | 0.001584 | 0.001619 | 0.001619 |
| Closed 10 | 0 | 0.000171 | 0.002794 | 0.003084 |
| Open 41 | 0.069436 | 0.000016 | 0.002203 | 0.002366 |
| Open 80 | 0.069436 | 0.001733 | 0.002328 | 0.002331 |
| Resealed 81 | 0 | 0.002625 | 0.003197 | 0.003198 |
| Reopened 121 | 0.069436 | 0.000107 | 0.002255 | 0.002385 |
| Open 160 | 0.069436 | 0.001739 | 0.002331 | 0.002331 |

All three Unreal modes have zero full-plane off RGB peaks at blackout
325, 328 and 360. Native shared peaks at those ticks are 0.117920,
0.093506 and 0.010918. Its resealed shared peak at 81 is 0.009308.
This confirms a residual before tone mapping. The first open response
is positive but smaller than the initial sealed level. Dynamic state,
lighting response and visibility can all affect that result. The
measurement cannot distinguish temporal history from a geometric leak
or isolate pure diffuse GI. Disabling shadows changes indirect light
even in the closed chamber. The diagnostic direct pass cannot clear
the native miss or these dark controls.

## Repeat the checks

From the checkout, replay the archive and run the offline negative tests.
The [tests](../../../../tools/gi-production/verify/comparison/unreal/test_calibrate.py)
exercise the duplicate exit, missing and reordered events, conflicting
settings, incorrect exposure or eye, extra files, altered scene, manifest
and sample bytes. The [collector](../../../../tools/gi-production/verify/comparison/unreal/calibrate.py)
prints one JSON report per arm. Its `passes` flag concerns only the
powered direct gap. A valid diagnostic can exit successfully with
`passes=false`.

```powershell
$d = "tools/gi-production/verify/comparison/unreal"
$archive = "docs/research/gi/p1/unreal-linear.zip"
$source = ".cache/gi-ue59/Content/Inputs/Gallery.txt"
python -B "$d/test_calibrate.py" -v
python -B "$d/calibrate.py" $archive
python -B "$d/calibrate.py" $archive --cache .cache/gi-ue-cal2 --verify-source $source
```

Only the last check needs the original U3 disk planes and logs. The
original capture used `--cache .cache/gi-ue-cal2`. For a new run with
the same player choose fresh destinations to preserve the recorded set.

```powershell
python -B "$d/calibrate.py" .cache/gi-ue-repeat.zip --launch .cache/gi-ue59/Linear2/Windows/Afterlight.exe --cache .cache/gi-ue-cal2-repeat --collect .cache/gi-ue59/Content/Inputs/Gallery.txt
```

The host, GPU, sustained mobile and authoring requirements remain
separate from this Windows photometry check.

## Checking the missing receiver shadow

The [visibility diagnostic](../../../../tools/gi-production/verify/comparison/unreal/shadow_ceiling.py) multiplies the measured Kaiju off samples by hard visibility to the lamp. This is an offline bound. It does not change the game, apply shadows to indirect light or qualify the runtime. Use all 23 authored boxes in the current door pose. Each segment starts at the lamp and ends 0.1 µm before the matte camera hit. Repeating with 0.1 mm gave zero classification changes. Retain the original diffuse denominator and report the remaining visible diffuse sum separately.

With this mask, native U3 met the original 5% threshold on 23 of 25 powered views. Door 41 and 121 still differed by 33.818% and 33.909%, or 40.273% and 40.381% normalized to the illuminated region. This excludes missing Kaiju receiver shadows as the sole explanation. The first opening had mean matte Y 0.017663 after masking, 0.011751 in Unreal, back to 0.018472 at tick 44.

The [fourth arm](unreal-shadow.zip) retains point shadows and sets only r.AllowOcclusionQueries to zero in U3. It met 25/25 with the offline Kaiju mask, worst 4.1292% at tour 84. The alternative denominator gives 20/20 with visible direct energy and a 4.7461% maximum at door 160. The other eight views were dark on both sides including five sealed views. None of these comparisons corrects the native timing or proves that all hardware visibility paths behave this way. SHA-256 `5389c4af3ed067c2d82cc97f5efa47e04509085712e9c955e6a13d430de53015`.

```powershell
$d = "tools/gi-production/verify/comparison/unreal"
python -B "$d/shadow_ceiling.py"
python -B "$d/shadow_ceiling.py" --shadow-noquery docs/research/gi/p1/unreal-shadow.zip
python -B "$d/calibrate.py" NEW.zip --shadow-noquery --launch .cache/gi-ue59/Linear2/Windows/Afterlight.exe --cache FRESH --collect .cache/gi-ue59/Content/Inputs/Gallery.txt
```

The second command first reports raw unmasked calibration against Kaiju, followed by all 28 masked rows.
