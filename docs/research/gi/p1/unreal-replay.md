# Unreal 5.9 Gallery display replay and short host timings

[Watch the synchronized replay](unreal-replay.mp4). The SM6 Windows
player renders the intended tour and door events. Its two camera modes
produce different images. **Blackout and reseal leave visible residuals.**
The first opening response is also weak. Keep this as development evidence
for the [declared comparison](resume-trials.md#local-receiver-comparisons-and-unreal-preparation).
No engine ranking follows from these display values.

## Inputs and player

The [port](../../../../tools/gi-production/verify/comparison/unreal/README.md)
uses the saved Gallery export shared with Unity. I checked the SHA-256 of
the staged inputs against the export manifest. The JSON renamed
`Gallery.txt` begins `566c9a5c0d0f`, and Stone begins `78f5b61552c7`.
The axes change from metres in Kaiju to centimetres in Unreal using
100 × (−z, x, y). The horizontal field of view of 91.49284° gives 60°
vertical at 16∶9. Tour tick 1 selects pose zero of 360. The door route
uses the fixed observer and lifts the partition 10 m at ticks 41 and
121, closing at 81.

The first commandlet saved 23 independent parts, four finishes, a lamp
and an observer. A fresh editor process reopened the map and verified
25 tagged actors, four finishes and 276 triangles. Both logs reported
zero errors and warnings. The [disk checks](../../../../tools/gi-production/verify/comparison/unreal/Source/GalleryTools/GalleryAuthorCommandlet.cpp)
include material defaults, assignments, transforms, mobility, source
vertex positions, normals and UVs. They do not check cooked distance
fields or rendered lighting. These checks used the editor. All display
captures used packaged Win64 Development players.

**Reject the initial SM5 smoke run.** The four launches in
`.cache/gi-ue-smoke` selected D3D12 SM5 despite the requested camera GI
mode. The first tour off image at 10 was black while the shared mean
was 43.87 codes. At 133 the mean absolute difference was 0.148. The
other seven sampled tour pairs and all five door pairs were equal.
Each launch also logged two Enhanced Input errors for null player
input. The player continued through the requested end markers. Neither
the first black image nor the requested Lumen flag establishes indirect
light. Retain this evidence separately.

**U2 used the SM6 player.** The SM6 cook completed with exit code zero,
zero errors and two warnings. The logs identify Unreal
`5.9.0-61469031+++UE5+Release-5.9`, Windows 11, GeForce RTX 4080 SUPER
and D3D12 SM6. The camera requests None or Lumen, with hardware ray
tracing disabled, fixed exposure, no AA, 100% screen percentage and
dynamic resolution disabled. The packaged player uses virtual shadow
maps and a movable inverse-square point light. The original Kaiju
control uses a different falloff. Shadows, material response and
display transforms also differ.

I recomputed the hashes for all 48 packaged files outside `Saved` in
`.cache/gi-ue59/SM6/Windows`. They match both U2 manifests. The inner
game EXE begins `8095dbc12dff` and the game UCAS begins `25e126f3a5b3`.
The bootstrap EXE alone is insufficient to identify this build.
U2 predates the optional C++ linear lighting readbacks. Its logs show
`r.PSOPrecache.ProxyCreationWhenPSOReady=0` with deprecation warnings.
Later sources use `r.PSOPrecache.ProxyCreationStrategy=0`. Keep the
original inputs with this player. The launch logs also report missed
startup PSOs and an invalid CSV profiler tool list. Neither replay
measures warmup or timing.

Both U2 modes log Lumen resources including
`Lumen.ScreenProbeGather.DiffuseIndirect` at startup. That inventory
cannot tell which passes execute on each scored frame. The camera
override, RHI, completion markers and paired output establish the
observed comparison. Per-pass execution and cost require separate
instrumentation.

## Independent replay of all three runs

I reran the [offline audit](../../../../tools/gi-production/verify/comparison/unreal/audit.py)
on the saved PNGs. Every sequence digest, count, event classification
and alarm matched all six route reports. With OpenCV limited to one
thread, the largest floating-point report difference was 5.71 × 10⁻⁹.
The original Kaiju off images are checked against the pinned
[frame manifest](resume-contacts.zip). No image is warped, rescaled
or shifted for the display differences.

U2 sparse sampled tour 10, 133, 177, 221, 324, 325, 360, 361 and 372,
and door 10, 41, 81, 121 and 160. U2 full captured every tick 10–372
and 10–160, respectively, in both arms, for 1,028 images at 1280 × 720.
At common ticks all 14 off pairs were pixel-identical between launches.
The shared runs differed by up to eight codes at tour 221 and by one
channel code at one pixel at door 160. The largest shared tour frame
mean absolute difference was 0.066 at 325. Use the full runs for
transition analysis. The U2 first tour frame means were 43.86 off
and 49.01 shared.

| U2 complete sequence | Off SHA-256 prefix | Shared SHA-256 prefix | Original Kaiju off prefix |
|---|---|---|---|
| Tour | a66362a9f571 | 43dc74689f7b | 4036f515cbde |
| Door | 0403fb411edc | 791a9e3d7c54 | 8ad7533a239b |

On the seven lit diagnostic poses, both arms favored native orientation,
projection scale 1 and zero lag over the sampled mirror, rotation, zoom
and ±1 tick alternatives. Across 327 lit frames, the off median edge
correlations at lags −1, 0, +1 were 0.555, 0.702 and 0.547. Shared
gave 0.579, 0.710 and 0.554. No off frame triggered the individual
lag alarm. Shared 212, 215 and 216 favored a neighboring reference by
at least 0.03. These are unresolved local warnings. A display edge
test cannot distinguish every lighting change from a pose change or
detect uniform scaling of the entire scene and camera.

Both arms' strongest whole-image steps occurred at 325/361 and
41/81/121. Door edge agreement is weak. Closed off images are black
and give zero correlation. Opening correlations are only 0.242 and
0.223 off, rising to about 0.359 on the next tick. The off means rise
from 8.56 to 13.85 between 41 and 42 despite fixed door geometry at
both ticks. Direct or display response contributes to this transition.
The strongest whole-image step alone cannot prove immediate GI.

## What the display shows

Differences use the absolute RGB code difference averaged over all
channels, pixels and ticks within each group. A pixel exceeds two codes
if **any** channel does. The count sums such pixels across frames.

| Shared versus off | Frames | Mean | Max | Pixel-frames over two |
|---|---:|---:|---:|---:|
| Tour lit | 327 | 5.522 | 150 | 184,551,148 |
| Tour blackout | 36 | 4.288 | 87 | 9,210,466 |
| Door open | 80 | 1.014 | 10 | 10,869,808 |
| Door closed | 71 | 0.027 | 5 | 69,593 |

* Tour off is black at 325, while shared averages 14.011 with 476,846
  pixels above two codes. The shared mean remains 0.315 at 360 with
  peak seven. The largest local shutdown step in the signed mode
  difference occurs at 326. At 361 the difference rises by 0.431,
  below the audit's advisory half-code step.
* At openings 41 and 121 the signed shared gains are 0.011 and 0.080
  codes. At 80 and 160 they reach about 1.40. At reseal 81 the off
  image matches closed tick 10 while shared averages 0.601 codes with
  37,532 pixels over two. The shared mean falls to 0.290 at 82 and
  reaches zero by 120. These are observable residuals. They do not
  identify a particular temporal filter or prove light through a wall.
* Mean absolute Kaiju original versus Unreal off differs by 84.21
  codes on tour and 119.11 at the door. Subtracting tone-mapped
  images cannot recover diffuse energy. Evaluate physical light and
  direct matching from the separate linear calibration. The 0.35
  edge, 0.03 margin, 0.5 response and two-code audit alarms are
  diagnostic and leave [acceptance](../ACCEPTANCE.md) unchanged.

## Separate host intervals on the SM6 player

The 24 fresh launches in `.cache/gi-ue-blocks` used the same package
as both SM6 display runs. All three raw build manifests have SHA-256
prefix `301dc097cc64`. Every run used D3D12 SM6, offscreen 1280 × 720,
VSync disabled and `-GalleryMeasure`. None used image capture. I checked
the route, GI camera flag, 360-pose start, completion at tick 169 and
the 120 ordered finite positive CSV intervals in each launch.

The game samples the start of its tick logic at ticks 34 through 154,
giving elapsed host intervals 34→35 through 153→154. Each route has
three blocks of four launches, off/shared/shared/off, then reversed,
then the initial order again. I reconstructed pairs by taking adjacent
launches within each block, matching tick numbers and subtracting off
from shared. This yielded 720 pairs per route. P95 is the 684th sorted
difference. The independently recomputed mean and P95 match the
collector to within 10⁻¹⁰ ms.

| Route | Off mean / P95 ms | Shared mean / P95 ms | Paired mean / P95 ms | Mean delta by block, ms |
|---|---:|---:|---:|---:|
| Idle | 2.218 / 2.471 | 2.796 / 3.341 | +0.578 / +1.461 | +0.622, +0.434, +0.678 |
| Tour | 2.142 / 2.470 | 2.837 / 3.398 | +0.695 / +1.488 | +0.657, +0.731, +0.695 |

All 12 off launches and nine of 12 shared launches contained one
interval over 8 ms each. They spanned 23.49–42.81 ms at ticks 36–67.
All remain in the table. The wide range of paired differences
(−40.206 to +34.130 ms idle, −31.515 to +34.122 ms tour) reflects
the sensitivity of this short window to stalls on different ticks.
The logs show seven PSO misses per launch at frame zero. They do not
identify the cause of later stalls. The tour window omits most of the
lap and all blackout switches. These are host intervals only. No GPU
pass cost, present time, sustained result or cross-engine advantage
can be inferred from this table.

## Offline evidence

The [compact archive](unreal-replay.zip) contains 24 original timing
CSVs, four result reports, build manifests, three per-frame SHA-256
lists, the film digest, selected log evidence and a standard-library
replay. Run it from the checkout without an Unreal installation.

```powershell
python -B docs/research/gi/p1/unreal-replay.zip
```

The replay checks member hashes, the CSV inventory and paired results,
the launch markers and build identities. It reconstructs all 18 route,
arm and original sequence hashes from the per-frame digests. The ZIP
contains neither native PNGs nor executable players. The image audit
above used the original captures. The archive SHA-256 is
`b4565f2529ef694d86782d0d217bfeba8691dc679d3291510aae22cb8c0c7cfe`.

Build manifests use unique basenames, with the bootstrap renamed
`Launcher-Afterlight.exe`. Each original manifest's digest is retained.
The 39 log extracts contain only selected release, hardware, mode,
configuration, validation and completion evidence plus diagnostic
counts. Log destinations, local paths, timestamps and personal or
machine identifiers are omitted. I reopened the archive and checked
member names and contents, fixed metadata, original CSV bytes and
manifest hashes.

For a fresh measurement, keep the original U2 build and choose a new
output directory. The [later calibration source](../../../../tools/gi-production/verify/comparison/unreal/Source/Gallery/GalleryMode.cpp)
has extra readback hooks. Repeat comparisons on matching binaries.

```powershell
python -B tools/gi-production/verify/comparison/unreal/player.py .cache/gi-ue59/SM6/Windows/Afterlight.exe .cache/gi-ue-blocks-repeat --measure
```

## Film and reproduction

The [film script](../../../../tools/gi-production/verify/comparison/unreal/film.py)
uses Kaiju's finite-edge Windows proof, Unity 6.7 U4 and the complete
Unreal SM6 run, in that column order. Top shows off and bottom shows
on. The tour occupies frames 1–363 and the door 364–514. Each source
is area-downsampled to 640 × 360. I decoded all 514 frames and checked
every panel against the same tick and arm. The worst frame mean
absolute differences were 1.529/1.784, 1.673/1.784 and 1.586/1.679
codes, below the film packaging guard of three. The silent H.264 file
is 1920 × 848 at 30 fps for 17.133 s, SHA-256 prefix `ca61dd595581`.
Playback cadence is fixed. Use native PNGs for pixel checks.

With the recorded folders present, run the following from the checkout.
The [collector](../../../../tools/gi-production/verify/comparison/unreal/player.py)
requires fresh output folders for new captures. Preserve these originals.

```powershell
$d = "tools/gi-production/verify/comparison/unreal"
python -B "$d/audit.py" .cache/gi-ue-smoke --sparse
python -B "$d/audit.py" .cache/gi-ue-sm6 --sparse
python -B "$d/audit.py" .cache/gi-ue-full --self-test
python -B "$d/film.py" docs/research/gi/p1/unreal-replay.mp4 --verify
```

The replay covers Windows display output. It leaves sustained timing,
shipping readiness, Android compatibility and the Surface Duo 2
comparison open.
