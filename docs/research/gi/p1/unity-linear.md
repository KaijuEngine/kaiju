# U5 · Gallery linear lighting check

**Pass for the calibrated direct matte comparison.** The largest per-pose inter-engine gap was **1.4081%** against a 5% limit. Across 25 lit poses the integrated gap was **1.0314%**. All three sampled blackout poses had exactly black GI-off RGB in both engines. The result covers one controlled lighting input. The metal response, indirect light history, quality and cost remain separate questions.

The [archive](unity-linear.zip) holds the scene inputs, player identities, checks from reopening the Stage, launch markers, CSV and 112 aligned sample planes. Its SHA-256 is `355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160`. From the repository root, run the [replay](../../../../tools/gi-production/verify/comparison/unity/linear.py) with NumPy installed.

```powershell
python -B tools/gi-production/verify/comparison/unity/linear.py --replay docs/research/gi/p1/unity-linear.zip
```

The command reproduced 28 poses, 25 lit and a maximum of 0.0140808630. The independent checks below also used the full local 1280 × 720 frames. The archive keeps one pixel in 64 and full-frame digests. Replaying it alone cannot independently verify unsampled pixels, peaks or the original raw file digests.

## Input and capture checks

* The isolated Kaiju Stage matched the original triangle Gallery after resolving reordered mesh indices and accounting for the three edited falloff coefficients. All 25 entities retained their transforms and bindings. Other Content files matched byte for byte. The original and restored light records match exactly. The two calibrated records also match exactly. The saved point light has intensity 12, constant and linear coefficients zero and quadratic coefficient one. The Stage lighting override matches its Stage ID in the source and debug copies. Air, haze, sky strength, fog density, shafts, contact and screen skylight strength are zero. Skylight and environment reflections are off.
* The Kaiju SDK copy adds the readback helper. The game source change is confined to the capture callback. It reads the 720p RGBA16F opaque color attachment before the ACES display pass and checks the composite bytes immediately before and after the readback. Launch logs distinguish disabled GI from 276 active faces and 6,228 sites. The tour used temporal16 and the door used orders16.
* Unity 6000.7.1f1 verified 23 saved meshes, four finishes and 360 tour inputs during its incremental Windows build. I checked the separate Linear player, all 152 manifest hashes, the three C# files and the four completed Vulkan launch logs. The calibration switch sets range 100 m and intensity to the current lamp power divided by π. The camera writes an explicitly linear RGBA16F render texture, read through a linear RGBAHalf texture at end of frame. The window blit is separate. The logs report `R16G16B16A16_SFloat`, scale 0.318309873, RTX 4080 SUPER and the expected GI state. The camera target format does not guarantee equal precision in intermediate shaders.
* All 131 ZIP entries passed CRC checks. The Kaiju executable and data hashes matched. All 112 raw files matched the CSV hashes. Every RGB value was finite and nonnegative. Peak off channel values reached 24.171875 in Kaiju and 44.65625 in Unity. Values above one and zero-light checks support the readback path. Both controls retain their native specular terms.

## Independent direct check

I decoded little-endian half floats, ignored alpha and reversed Unity's row order to use the upper-left origin. Every archived RGBA plane matched the raw slice at rows and columns 4, 12, 20 and so on. Each pose contributes 14,400 pixel centers. I reconstructed the camera basis and intersected front-facing rectangles from each indexed triangle pair, checking normals and edge vectors. This independently reproduces the scorer's nearest-box counts. The partition rises by 10 m at ticks 41 and 121 and returns at 81. Pose 221 on the tour includes the reverse view.

The mask retains visible Plaster and Vermilion. It excludes textured Limestone and Gunmetal. Y uses linear RGB weights 0.2126, 0.7152 and 0.0722. The reference is unshadowed diffuse `0.96 × Y(tint) × power × max(N·L,0) / (π d²)`. Sum absolute differences between the two off images over the mask, then divide by summed reference. Zero-reference poses are checked separately. Individual dark pixels on otherwise lit poses stay in the numerator.

| Lit subset | Poses | Matte samples | Nonzero reference | Integrated gap | Worst pose |
|---|---:|---:|---:|---:|---:|
| Tour | 14 | 137,463 | 134,616 | 1.0980% | 1.4081% |
| Door | 11 | 150,534 | 125,715 | 0.6673% | 0.7993% |
| Combined | 25 | 287,997 | 260,331 | 1.0314% | 1.4081% |

I reproduced the CSV means, ratios, added Y and peaks. A second grid beginning at pixel (1, 1) gave a worst gap of 1.4097%. Reversing either aligned image vertically gave at least 33.56% on every lit row. Dense checks of every pixel at tour ticks 60, 160 and 221 gave matte gaps of 0.8094%, 1.4089% and 1.2624%. The maximum sampled matte light distance was 11.61 m or less, bounding Unity's finite-range attenuation correction below 0.037%.

**Limits.** At tick 160, Kaiju and Unity separately differed from the pure diffuse reference by 5.93% and 4.52%. The 5% check concerns the difference between the two off images. Across the entire frame at tick 60, the absolute gap normalized by summed Kaiju off Y was 39.87%. The Gunmetal Monolith accounted for 98.58% of that difference. The [U4 material caveats](unity-replay.md) still apply. A claim of matched whole-frame lighting would be misleading.

## Indirect response

Mean added linear Y is combined minus off on the same matte pixels. These are sampled observations during continuous motion.

| Route and ticks | Kaiju | Unity |
|---|---:|---:|
| Tour blackout 325, 328, 360 | 0, 0, 0 | 0.11456, 0.11449, 0.10132 |
| Tour relit 361 | 0.13585 | 0.10059 |
| Initially sealed 10, 40 | 0, 0 | 0, 0 |
| Open 41, 80 | 0.06698, 0.06698 | 0.00619, 0.01412 |
| Resealed 81, 84, 120 | 0, 0, 0 | 0.00541, 0.00591, 0.00800 |
| Reopened 121, 160 | 0.06698, 0.06698 | 0.01849, 0.02306 |

The complete Kaiju display sequence also showed black throughout ticks 325–360 and identical off and combined pixels throughout both sealed intervals. Unity retains a measurable contribution after blackout and resealing. The samples cannot separate retained history from new transfer. The integrated reference measures direct input only. There is no ground truth here for ranking indirect brightness, performance or mobile behavior.
