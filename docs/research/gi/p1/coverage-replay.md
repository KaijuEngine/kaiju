# Desktop coverage replay

**Reject the R7 sky reset under the declared exact test.** Both receivers preserved every off and combined frame across the reset. The door changes in isolation were confined to existing sky gaps. On the moving tour the same reset changed 12 covered samples on R7 and four on the original-triangle challenger. Each changed by one code in one channel. The [next comparison](../CURRENT.md) targets only unoccupied pixels during camera resolve.

I reviewed R7 independently of its implementation. I wrote the [diagnostic triangle buffer and face table](../../../../tools/gi-production/testdata/triangle_lattice.go.txt) used by the challenger. Others produced its shaders, cooked games and captures. The challenger comparison below is a replay by a contributor.

## Paired checks

I read the 6,168 opaque 1280 × 720 PNGs and 24 logs in `.cache/gi-{r6,r7,bary,baryfix}-images` with Python, Pillow and NumPy. Each arm contained off, shared and shared-indirect at door ticks 010–160 and tour ticks 010–372. I checked the file sets and [log rules and sample masks](../../../../tools/gi-production/verify/gallery_replay.py), compared decoded pixels at equal ticks and checked identical PNG bytes for repeats of each door pose. All tour frames 370–372 matched 010–012. Adjacent frames changed except for isolated blackout. Sampled logs reported no fallback or skips, with 276 faces, 6,228 sites and 16 orders when active.

| Before and after reset | Off and combined matches | Sealed isolated changes per frame | Open isolated changes per frame | Lit tour isolated changes in total |
| --- | ---: | ---: | ---: | ---: |
| R6 to R7 | 1,028 / 1,028 | 0 | 305 | 12 |
| bary to baryfix | 1,028 / 1,028 | 3 | 316 | 4 |

Each changed door pixel went from isolated RGB (206,202,196) to black. At those coordinates off and combined were both sky RGB (170,196,215) before and after. All 71 sealed and 36 blackout frames on both corrected arms matched off in combined and were black in isolation. All 80 open and 327 lit frames retained a response. Every matte sample gained red and had positive isolated light.

On tour, off and combined had no matches for the door sky color. Each exception below is one lit pixel. For example, at tick 012, (1057,14) changed from (168,125,102) to (168,125,103) on R7. At 196, (655,95) changed from (218,184,167) to (219,184,167) on baryfix. Both pairs changed (1092,9) from (115,73,56) to (115,73,57) at 365. The occupied path in [sceneRadiance](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/camera_scene.glsl) also uses sky in its blend. A rounding effect is plausible. PNGs alone cannot identify the operation responsible.

* R7 exceptions occurred at 012, 179, 184, 185, 197, 220, 221, 222, 230, 365, 368 and 372.
* baryfix exceptions occurred at 196, 206, 208 and 365.

## Original triangles compared with R7

All 514 off frames matched. The table counts pixels by largest absolute RGB channel change. The open pose repeated byte for byte 80 times.

| Output | Any change | Above 1 | Above 8 | Peak |
| --- | ---: | ---: | ---: | ---: |
| Open combined per frame | 2,911 | 26 | 24 | 77 |
| Open isolated per frame | 2,455 | 25 | 13 | 152 |
| Lit tour combined total | 1,486,199 | 1,779 | 1,363 | 176 |
| Lit tour isolated total | 1,610,747 | 1,802 | 1,426 | 213 |

**Metal and black samples.** Across 88,320 open and 51,746 lit tour metal-mask samples, both corrected receivers gave black isolation. Combined differed from off by one code at 160 open and 30 tour samples on R7, zero on baryfix. I also tested every black isolated sample on lit tour frames, including silhouettes outside the masks. All 9,133,320 on baryfix matched off in combined. Of R7's 9,133,323, 6,964 differed by one code and 135 by more. The maximum was 126 at tick 062, (365,252), where one side of a reflective corner replaced the other.

**Visual review.** I inspected enlarged combined, isolated and amplified difference crops. At 1,390 of the 1,514 tour locations changing by over eight codes in either view, at least one of the eight neighboring off samples differed from the center by over eight codes.

* At 164, (545,475) on a red panel edge changed from red (236,90,46) to pale (231,226,222) against off (208,207,205). At 124, a 36-pixel row along the panel top changed at x 616–651, y 153.
* At 137, (287,175) at the metal silhouette changed from isolated (213,197,182) to black. Combined returned to off (200,208,216). At 115, (366,13) a dark pinhole in a light surface disappeared. The nearby dark pixel at (368,48) was already present in off and remained.
* At door 041 the diagonal sky line remained visible in combined. Original triangles matched all 316 off sky samples. R7 covered 11 of those with lit surfaces, including (303,623) with isolated (152,111,91). The other two isolated differences above eight codes were at (429,103) and (472,303) on narrow edges.

This is the original Gallery. The [extended floor tests](threshold.md) use different geometry. Removing sky from isolation does not repair visible gaps. These captures cannot establish surface identity at every pixel, exact solver equality, failure-path behavior, performance or phone qualification.
