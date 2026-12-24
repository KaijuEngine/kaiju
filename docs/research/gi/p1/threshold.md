# Gallery threshold replay

**The 1 mm overlap removed the sky line and restored light to the entire 533-pixel dark patch. One isolated pixel remains black at the atrium join in the open view.** Sealed and positive-light checks pass. Keep the original R4 Gallery as the timing and image control. This is an independent review of the saved desktop evidence. No new builds, device trials or inspector checks were performed.

## What changed

I compared `.cache/gi-floor` (100 mm) and `.cache/gi-lap` (1 mm) against `.cache/gi-r4`. The [authoring option](../../../../tools/gi-production/author.py) requires `--door --joined`. The [Stage script](../../../../tools/gi-production/stage.lua) now uses 1 mm. After resolving mesh and material indexes and ignoring fresh IDs, only four positions and scales differed among the 25 entities. Between the two extended copies only VaultFloor and VaultCeiling changed. The partition retains its 10 m lift and 40-tick switch. The OBJ and stone texture are identical. Both fragment variants matched for each of five materials. The author logs report five editable materials of five, five components and no validation issues.

I transformed the imported OBJ vertices by the saved Stage transforms. Bounds below are in metres.

| Part | R4 | 100 mm | 1 mm |
| --- | --- | --- | --- |
| Vault floor and ceiling | x 4.2–7.2, z ±3 | x 4–7.3, z ±3.1 | x 4–7.201, z ±3.001 |
| Vault north and south walls | x 4.2–7.2 | x 4–7.2 | x 4–7.2 |
| Atrium floor and ceiling | x −4–4, z ±5 | unchanged | unchanged |

Both extensions span the 20 cm partition footprint and reach under the three perimeter walls. Floor and ceiling surfaces remain at y 0 and 4. The two floors meet edge to edge at x 4. Sampled open donor counts were 10,616, 11,603 and 10,873 respectively at the same 6,228 sites. The [boundary sample rule](../../../../src/rendering/gi/incident/field.go) gives each triangle vertex at least 0.01 / (n + 0.03) weight on an edge. Even at the [highest adaptive level](../../../../src/rendering/gi/incident/adaptive.go) of 13, this places a top-face sample at least 2.45 mm inside the short dimension of the new slab. The 1 mm overlap keeps these samples inside the room.

## 100 mm replay and visual check

I checked all 453 PNGs per project at 1280 × 720, frames 010–160. For each mode and pose every PNG had the same digest within its own project. I inspected both poses and checked both [previously exposed seams](resume-r3.md#separate-threshold-copies). R4 had 305 background pixels per open indirect frame. Both extended copies had zero matches for background RGB (206,202,196) in indirect and (170,196,215) in off or combined, including the four far-wall failures. No sky line was visible.

* **Sealed.** All 71 combined frames matched their own off frames. Every isolated channel was zero.
* **Open.** All 80 frames had 909,910 positive indirect pixels. Red increased by 63–68 codes on all 25,200 matte samples. Every metal-mask sample was black in indirect. Of 88,320 metal samples, 160 changed by one code in combined. The returned poses matched exactly.
* **Color.** Against R4 at 041, 135,385 off, 309,915 combined and 701,056 isolated pixels differed by more than one RGB code. The warmed control box remains visible. A dark wedge follows the right wall.

Of 535 formerly lit pixels now black in indirect, 533 lie within x 761–825 and y 442–466. Pixel-center rays from the door camera at (5.7, 1.55, 2.6), pitch −8°, vertical field 60°, first intersect the extended floor there. At (800,443), off remains (113,126,137) while indirect falls from (122,85,67) to black. Combined matches off at 530 of the 533 pixels and differs by one code at three. The other two black pixels at (433,462) and (206,671) project within 0.03 mm of the atrium join. Their combined colors differ from off by up to 23 and 32 codes respectively. Check receiver support near walls and material coverage at touching edges before claiming visual parity. A single view cannot establish correct illumination or watertight coverage in general.

## 1 mm replay

Every sealed pair matched off with completely black isolated output. Each of 80 open frames had 910,444 positive isolated pixels and 910,445 combined pixels changing by more than one code. Red increased by 64–68 codes throughout the matte mask. Metal and return checks matched the 100 mm results.

The dark wedge disappeared. All 533 pixels had indirect RGB in the range (126–127,88–89,69) and gained 55–64 red codes over off. At (800,443) indirect recovered to (126,88,69). The other former dark spot at (433,462) recovered to (119,84,66). At **(206,671)** the discrepancy persists throughout the open pose. Off was (44,48,50), combined was (76,79,75) and isolated was black. The camera ray meets the atrium floor about 0.008 mm from the join. The three color samples cannot distinguish which surface won rasterization. The edge remains a material and coverage check for the renderer.

| Open 041 vs 1 mm, pixels differing by more than one RGB code | Off | Combined | Indirect |
| --- | ---: | ---: | ---: |
| R4 | 135,385 | 216,045 | 622,668 |
| 100 mm | 0 | 85,486 | 253,733 |

The two extensions' off frames differed by at most one code at 29 open and 30 sealed pixels. The change in the illuminated floor is consequently much larger than the observed off differences. This passes the specified seam and wedge checks at the door camera. Accurate shading at arbitrary contacts remains unverified.

## Reproduce

| Copy | Executable SHA-256 | game.dat SHA-256 |
| --- | --- | --- |
| 100 mm | `93bc8f5e4032f226ee7fc11ade41516a0518714cca198d10da2e80ad544f534f` | `7eaae321f441c6ccbe83f78219227568356af9e3026d2b96e3042463ba90783c` |
| 1 mm | `176125b37e9073fef65f4cdf4f49bd1f90ccf3f0a23de3d17ae35e1fd7c27515` | `4f8de6bad4a6b0b50612ca6bb1c5f717ce2a36c3f21716ba1264f82dfaa4aaf3` |

All projects used `surfacegi,uniformmaps` with adaptive orders16. Use the [door capture procedure](door-verification.md#repeat-the-final-checks) for each project. From the repository root, replay the saved PNGs and logs with Pillow installed.

```powershell
$v = 'tools/gi-production/verify/gallery_replay.py'
python -B $v --door .cache/gi-r4-images/door
python -B $v --door .cache/gi-floor-images/door > .cache/gi-floor-replay.json
python -B $v --door .cache/gi-lap-images/door > .cache/gi-lap-replay.json
```
