# Surface Duo 2 · calibrated U5 pair

**The two phone captures pass the direct matte check.** The largest normalized difference was 1.551% against a 5% limit. Against the [independent walks](unity-walks.md) at 16 orders, Kaiju met both per-view limits in 20 of 20 positive-reference samples and Unity in 0 of 20. Kaiju still missed most of the light on part of the floor. Unity retained substantial light through blackout and resealing. These results apply to this scene, calibration, model and sparse sample. They do not qualify either engine for performance or general image quality.

## Reproduction

I ran all three commands from the repository root with Python, NumPy and Pillow. The individual replays passed and the joint JSON matched the saved collection result. I also decoded the raw files and recomputed the masks, direct gaps, reference filtering and scores independently.

```powershell
$scripts = 'tools/gi-production/verify/comparison/unity'
$p1 = 'docs/research/gi/p1'
python -B "$scripts/kaiju_phone.py" replay "$p1/kaiju-duo-linear.zip"
python -B "$scripts/duo_linear.py" "$p1/unity-duo-linear.zip"
python -B "$scripts/duo_pair.py" "$p1/kaiju-duo-linear.zip" --unity "$p1/unity-duo-linear.zip"
```

| Evidence | SHA-256 |
|---|---|
| [Kaiju phone](kaiju-duo-linear.zip) | `9634278a8fd364a9670edcea49c9ec7d1d895c11f4b25ba7454fb61b86ea1838` |
| [Unity phone](unity-duo-linear.zip) | `c4f8d136902cfda4fb77b24e8c25b42ba0547d704f5578756587915237ba00bf` |
| [Reference walks](unity-walks.npz) | `0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216` |
| Kaiju diagnostic APK | `5a7a31ccd9dde629b1d68ae858bee4f966a18fdba90930469ac7b74091b93c4f` |
| Unity APK | `ea16e2da1a6c46c0d572eccb17cb19e7cbc1be4d24325dd1daf88e7158c67ea1` |

Both archives passed CRC with 58 and 72 unique entries. All three Gallery inputs, including [desktop U5](unity-linear.md), were byte-identical. Each phone archive holds 56 top-down RGBA16F grids. Each grid retains 160 × 90 pixel centers at (4 + 8x, 4 + 8y) from a 1280 × 720 render. The tour has 17 sampled ticks and the door 11, each in both modes. I checked the APKs and original local recordings separately.

* **Kaiju.** The APK's embedded game.dat matches desktop U5 at `b1c99cf6633852e79bf42db6f453be834dadf626688a7d5d5eafc97186cd6d6d`. The saved Stage, Stone texture, triangle lattice, opaque reader and all 3,893 SDK files match the desktop diagnostic project. The game source differences are confined to the Android session, sampler selection and pixel reader. The launch records identify `session-temporal16-a8bab27f16054d56a8ac560d4f7f4c09`. All four process and token checks, frame-line digests and grid hashes passed. Enabled frames used six subdivisions, 168 directions, 16 orders and opening guidance. The tour enabled temporal propagation. The door used the independent solve. No recorded skips or fallback appeared. Full images remain represented by hashes and peak checks, so the retained grids alone cannot reconstruct all pixels.
* **Unity.** The APK and build `4e64d4def53a4b80990315a912c06f8b` match the [U4 phone player](unity-duo.md). I checked the four linear launches, including start checkpoints and completions. All 1,064 rows were consecutive with matching RenderGraph state and increasing clocks. Camera, light, power and partition values matched the reflected Gallery poses to within 0.000001. The player reported the Medium Surface Cache setup, multiple bounces, bounce patches, PC_RPAsset, Vulkan and the compute backend. Every archived grid matched the corresponding full half-float file after reversing rows and sampling. The plan also lists ordinary captures and timing jobs. The linear archive contains the four linear sessions and metadata for the six earlier ordinary captures. It contains no timing result.

## Direct input

The calibrated Kaiju light uses attenuation coefficients (0, 0, 1) and power 12. Unity uses 12/π and range 100. The [original Unity player](unity-duo.md) used 12 and range 40 for ordinary captures. Kaiju's calibrated archive also differs from its [ordinary triangle build](triangle-duo.md). Comparing the half-float results with ordinary display RGB as if they shared a scale would be invalid.

I intersected rays with the front-facing rectangles defined by each indexed triangle pair and kept the nearest Plaster or Vermilion hit. The door camera stays fixed and the partition lifts 10 m for ticks 41–80 and 121–160. The tour uses pose (tick−1) modulo 360. The denominator is summed unshadowed Lambertian direct Y using 0.96 × linear tint. The numerator sums the absolute difference in GI-off Y over all retained pixels, including dark pixels in lit views.

| Route | Powered samples | Integrated gap | Worst gap |
|---|---:|---:|---:|
| Tour | 14 | 1.2461% | 1.5506% at 160 |
| Door | 11 | 0.7454% | 0.9219% at 10, also repeated sealed views |
| Combined | 25 | 1.1686% | 1.5506% |

The maximum same-engine phone versus desktop off gap was 0.000143% in Kaiju and 0.1533% in Unity. All three blackout off grids were exactly black. The controls retain native specular responses. Removing the material mask at tour 60 gave a 36.08% absolute gap divided by total Kaiju off Y. The Gunmetal Monolith accounted for 98.29% of the difference. Direct agreement on the selected materials cannot establish agreement across the entire image.

## Added light against the walks

I reproduced the 1,200 stratified sample positions per view, verified powered matte IDs against the reference and checked both independent seed means against the archived RGB and 32 regional batch means. I used the frozen precision rules for cell size, noise, seed agreement and depth drift. All excluded lit cells had fewer than eight points. The tour retained 179/210 cells and 11,404/11,465 points. The open door retained 84/90 cells and 6,498/6,528 points. The six open samples share one geometric reference and different capture histories.

Added light is signed on minus off in linear RGB. Error is summed absolute Rec. 709 Y difference divided by reference Y sum. Energy is the ratio of the two sums. The per-view limits are error ≤15% and energy 95–105%. P95 below is absolute Y error. RGB MAE averages absolute errors over all three channels.

| Order 16, reliable points | Error | Energy | Deficit | Excess | RGB MAE | P95 | Peak Y error |
|---|---:|---:|---:|---:|---:|---:|---:|
| Kaiju tour | 3.62% | 98.67% | 2.47% | 1.15% | 0.00584 | 0.01417 | 0.26546 |
| Unity tour | 33.34% | 66.74% | 33.30% | 0.04% | 0.04979 | 0.10456 | 0.26230 |
| Kaiju open | 5.98% | 96.77% | 4.60% | 1.38% | 0.00525 | 0.01981 | 0.05942 |
| Unity open | 80.50% | 19.50% | 80.50% | <0.01% | 0.05901 | 0.07632 | 0.09132 |

Including every sampled matte hit preserved all pass counts. The full-set error/energy pairs were 3.62%/98.66% and 33.33%/66.74% on tour, 5.97%/96.79% and 80.45%/19.56% when open, in Kaiju and Unity respectively. The order-24 comparison yielded the same pass counts. Both engines missed all positive views against the shallower order-1 and order-4 references. Changing reference depth leaves the rendered captures unchanged. The walks model ideal diffuse transport with opaque visibility, no history, no GGX and no native donor or filtering model. They cannot measure every aspect of either renderer.

### Contrary evidence

* **Floor.** All six Kaiju open samples reproduce the desktop loss in cell 12. The 46 Control points recover 100.48% of reference energy and the 34 VaultFloor points recover 39.71%. At (540, 644), Kaiju adds 0.01176 against 0.07118. The cell's 27.43% Y error exceeds the whole-view limit. Unity adds zero at that point at 41 and reaches 0.02115 at 160.
* **West.** At tour 221, (940, 92) has reference 0.42768, Kaiju 0.16222 and Unity 0.22111. This is Kaiju's largest tour residual. Unity's largest occurs at (860, 52) on the same view, with 0.15940 against 0.42170. Kaiju's worst tour view averages only 4.27% error despite that local loss.
* **Opening.** Unity has 879 exact zero added RGB samples among 6,498 reliable open points. Of 1,083 points per view, 813 were unchanged at 41 and 66 at 44. Desktop had 114 and zero. None remained at 60 on the phone. Neither renderer produced negative added Y on reliable lit samples.

## Event response

Here each mean uses all stratified matte hits, including sparse cells. Each door percentage is the signed change from the sample preceding that transition divided by the corresponding change in reference mean. Reference Y was 0.06920 when open and zero when sealed.

| Event and ticks | Kaiju added Y | Unity added Y | Kaiju step | Unity step |
|---|---|---|---|---|
| Open 41 / 44 / 80 | 0.06698 each | 0.00710 / 0.00699 / 0.01462 | 96.79% each | 10.25% / 10.11% / 21.13% |
| Reseal 81 / 84 / 120 | 0 each | 0.00575 / 0.00625 / 0.00835 | 96.79% each | 12.83% / 12.10% / 9.07% |
| Reopen 121 / 160 | 0.06698 each | 0.01932 / 0.02388 | 96.79% each | 15.86% / 22.45% |

Both renderers had zero added light at 10 and 40 on the sealed door. Kaiju's eight zero-reference grids matched off exactly. Unity exceeded the 10⁻⁷ per-channel tolerance on all 14,400 grid pixels at each resealed sample. At tour ticks 325, 328 and 360 it exceeded tolerance on 13,991, 13,973 and 13,988 pixels. Unity mean added Y was 0.11601, 0.11611 and 0.10216. At 361 the reference was 0.13553, Kaiju 0.13629 and Unity 0.10138. The samples cannot separate accumulated history from new transfer or prove behavior between captures.

The local Unity collection repeated the ordinary U4 controls before U5. All 20 off files repeated byte for byte, but only the two initially sealed on files repeated exactly. The largest on mean absolute RGB difference was 4.23 display codes at tour 10. This is a repeatability warning for the ordinary controls. There is only one calibrated phone pair here. Readback and transfer costs invalidate timing comparisons.
