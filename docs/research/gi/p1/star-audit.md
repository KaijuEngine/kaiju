# Independent audit of continuous contact weights

**Reject for visible regression.** The three previously identified edges now pass at the measured coordinates. A darker diagonal wedge appears below and to the right of Control in the [regular door capture](contact-star.png). A steep gradient also moves across a narrow pier in the tour. The CPU prediction and actual calibrated output closely agree. The remaining problem is the distribution of light on the surfaces.

## Images

I checked all 1,542 PNGs in `gi-star2-proof` against triangle R8 and inspected the [earlier failed mask](contact-audit.md) at the disputed locations. Every off file matched byte for byte. The 71 sealed frames and 36 blackout frames had black isolated RGB and shared equaled off. All 80 open and 327 lit moving frames changed in both active arms. Metal and matte control regions passed. Door states repeated exactly and all three loop-wrap frames matched their first-lap counterparts.

| Regular game, neighboring pixels | Original max RGB gap | Failed cell mask | Continuous |
|---|---:|---:|---:|
| Door 41 (523, 621) → (523, 622) | 1 | 76 | 2 |
| Door 41 (523, 635) → (524, 635) | 1 | 71 | 1 |
| Tour 160 (1030, 495) → (1031, 495) | 0 | 19 | 0 |

I also searched horizontal and vertical neighbors where the original combined image differed by at most two codes. The largest new gap was five codes on the open-door floor and 45 in motion. On tour frame 324, (558, 136) and (559, 136) both had off RGB (101, 107, 108). Combined red went from 127 and 126 to 127 and 172. Ray intersections put both on the coplanar WestPier faces 75 and 74, about 73 mm apart. The first has no eligible tap. On the second, site 2928 gains weight from 0.249 to 0.997. At frame 149 the same face pair at (743, 112) and (744, 112) showed a 44-code red gap. The largest new isolated gap on previously smooth isolated pixels was 83 at this pair. These steep slopes persist from the failed mask even when the mathematical interpolation is continuous.

The floor regression covers many pixels. On door frame 41 at y = 675, the combined red channel shows the new wedge.

| x | 565 | 620 | 660 | 725 | 780 | 830 |
|---|---:|---:|---:|---:|---:|---:|
| Original | 124 | 123 | 123 | 122 | 121 | 130 |
| Failed mask | 166 | 165 | 165 | 165 | 164 | 164 |
| Continuous | 166 | 165 | 161 | 122 | 140 | 163 |

At x = 565 and 620 the new weights give all support to site 4458. At x = 725, sites 4494, 4498 and 4495 cannot gain weight, leaving the original dark value between two bright regions. A pointwise edge test misses this wider pattern.

## Numerical replay

I reconstructed the FP32 site origins, both diagonal copies and six box half-space comparisons from the U5 triangles. The counts matched [the CPU study](continuous.md) in both states. Sealed had 666 buried and 5,266 eligible sites. Open had 576 and 5,458. Both two-bit CPU digests and the raw state digests logged by the game matched. The implementation retains 123 sealed and 131 open changed cells on 13 faces in each case. Its extra address and cell words cost 2,132 bytes per atlas. The capture logs show the same CPU increment for one state and 6,396 additional GPU bytes.

The first `gi-star-proof` run was invalid. The box check expected six planes, but the zero-tolerance convex test retains the two triangle planes per side because its merge condition is strictly below epsilon. That left twelve entries. The first logs showed `Fallback:non-box contact` and zero sites. The corrected check requires twelve, verifies the six axis supports and rejects slanted geometry. The accepted capture logs show 6,228 sites. This proof applies to the ordered rectangular Gallery inputs.

I independently evaluated the display weights and the saved order-16 reference using the same reliable cells. Each pair below is absolute added-Y error divided by reference sum, then the summed brightness ratio.

| Set | Predicted error / energy | Measured error / energy |
|---|---:|---:|
| Tour, 11,404 | 3.228% / 99.304% | 3.226% / 99.269% |
| Open door, 6,498 | 4.514% / 98.308% | 4.516% / 98.271% |
| VaultFloor, 34 | 30.348% / 70.492% | 30.366% / 70.458% |
| West, 56 | 9.251% / 102.866% | 9.226% / 102.828% |

The floor still misses both local screens. All 28 full-resolution U5 off planes matched their original controls. All eight dark shared planes matched off. Of 26,243 sample records, 712 changed weights. Comparing measured outputs to the earlier measured U5 captures, 143 reliable tour points improved and 18 worsened. The repeated open views contributed 294 improvements and no regressions. At tour 160 West (412, 532), added Y rose from 0.12551 to 0.14767 against 0.12347 reference.

The [archive](resume-star.zip) SHA-256 is `c622b4f5861da5c25cd2cefeff45a81ccb54b99960fd433156320a22528f1133`. All 68 entries passed CRC. I verified the 56 full-plane hashes, archived samples at every eighth pixel starting at (4, 4), and all ten filtered logs. The project replay also passed with the command below. The sparse samples cannot verify the one-pixel edges. The visual failure ended this comparison before timing or mobile qualification.

```powershell
python -B tools/gi-production/verify/comparison/unity/continuous.py --captured docs/research/gi/p1/resume-star.zip
```
