# Sharp point shadows against Unreal U3

**The corrected Kaiju player passed the declared direct-light comparison against the shadowed U3 diagnostic in all 25 powered views. Native U3 passed 23.** Both native misses occurred on the first open frame. The measured Kaiju shadow agrees exactly with the [independent visibility estimate](unreal-linear.md#checking-the-missing-receiver-shadow) on this grid. The result is limited to one calibrated Windows scene with a single point light and 23 certified opaque boxes.

## Replay

The [compact archive](box-linear.zip) is 2,353,618 bytes, SHA-256 `5652955325910aeaf934a2069c04bd3c552dcf3da2529511b10a353fb7e720cc`. Run the [reader](../../../../tools/gi-production/verify/comparison/unreal/box_score.py) from the repository root with NumPy and OpenCV installed. It verifies the pinned [U5 control](unity-linear.md), [U3 native](unreal-linear.md) and [U3 diagnostic](unreal-shadow.zip) archives, including matching scene digests. The first two commands need no local captures.

```powershell
$d = "tools/gi-production/verify/comparison/unreal"
$p = "docs/research/gi/p1"
python -B "$d/box_score.py" "$p/box-linear.zip"
python -B "$d/test_box_score.py"
python -B "$d/box_score.py" "$p/box-linear.zip" --verify-source .cache/gi-slab-linear --build .cache/gi-slabcal/build
python -B "$d/box_score.py" .cache/gi-slab-linear --build .cache/gi-slabcal/build --archive NEW.zip
python -B "$d/calibrate.py" "$p/unreal-linear.zip" --cache .cache/gi-ue-cal2 --verify-source .cache/gi-ue59/Content/Inputs/Gallery.txt
python -B "$d/calibrate.py" "$p/unreal-shadow.zip" --shadow-noquery --cache .cache/gi-ue-shadows --verify-source .cache/gi-ue59/Content/Inputs/Gallery.txt
```

The last two commands also print the older comparison with **unshadowed** Kaiju. Use `box_score.py` for the sharp shadow result. Its `noquery` column reads the U3 **shadow_noquery** capture, which disables only hardware occlusion queries. U3's separate `noquery` capture disables shadows too and is excluded here.

## What was checked

* The corrected `.cache/gi-slabcal/build` executable hashes to `7f08e2f49c447555c6450ac0b15e6775222732adcf2d71b9b3a07233ba5c4789`. The data file hashes to `d8fe22f7bbc315375c248ad29d17c34ae5c79aaeabac392c73ead0bb35f39d5b`. The older `.cache/gi-box-linear` has identical bytes at all 56 selected planes. These camera samples alone cannot distinguish the corrected tangent test. Keep the synthetic and motion checks separate.
* The archive holds 56 RGB grids, four allowlisted logs, full-plane and grid hashes, RGB peaks and the two build hashes. All 62 members passed CRC and inventory checks. Re-reading 412,876,800 bytes from `.cache/gi-slab-linear` reproduced all grids, peaks and full hashes. The two door states each produced one full HDR image per mode on repeated visits. The archive cannot prove the omitted pixels or link the process to its executable independently.
* The Kaiju off and shared runs each cover tour 10–372 and door 10–160. All 1,028 display digests and channel sums had the expected dark and powered sequence. Both shared runs used 168 directions, temporal16 on tour and orders16 at the door. Shared diagnostics reported 276 faces and 6,228 sites. In this HDR build the later diffuse statistics reset the point counters in most shared records. Off recorded active 6,912-byte tables. A separate Windows `gi-direct` overlay preserves the point counters. The missing shared statistics prevent a full upload audit here. The HDR comparison reads the attachments directly and makes no inference from those counters.
* U3 used its [ordered readbacks](unreal-linear.md#capture-and-controls), 17 tour and 11 door ticks in each mode. Rechecked all 112 raw planes for `light` and `shadow_noquery` against the two archives, including logs, scene, grids, hashes and peaks. Both report unit pre-exposure, the expected eye and method 0 for off or 1 for shared. Kaiju uses the U5 inverse-square point calibration and reads opaque color before the display transform. No exposure fit, image registration or tick shift was applied.
* Each engine wrote top-down 1280 × 720 RGBA16F. Full RGB was finite and nonnegative. Maximum channel values were 24.171875 in Kaiju and 25.46875 in U3. Read RGB at (4 + 8i, 4 + 8j), one pixel in 64. Ignore alpha. The 28 poses contribute 403,200 pixels including 315,166 on Plaster or Vermilion for the direct metric.

## Visibility and direct light

Independently intersect camera rays with exported world bounds and test lamp-to-hit visibility against every solid in the current door pose. This uses float64 slab intersections and no GPU tile masks. Of 403,158 hits, 119,941 were blocked. The 42 misses were black in direct RGB. Shortening the lamp segment by 0.1 µm or 0.1 mm changed zero classifications. At every sample, the corrected direct RGB equalled U5 Kaiju off RGB times visibility, including metal and other finishes outside the direct metric. Black and unlit samples cannot distinguish a visibility bit on their own.

Sum absolute differences in matte GI-off luminance and divide by the original summed unshadowed diffuse reference. Keep the 5% limit **per powered pose**, including the five sealed views. Exclude the three tour blackouts, whose direct images were black. Also divide by the visible reference for the 20 poses with positive exposed energy.

| U3 point shadows | Powered passes | Worst | Pooled | Visible passes | Worst visible |
|---|---:|---:|---:|---:|---:|
| Native | 23/25 | 33.9089% at door 121 | 4.8565% | 18/20 | 40.3808% |
| Queries disabled | 25/25 | 4.1292% at tour 84 | 3.8336% | 20/20 | 4.7460% at door 160 |

Native door 41 missed by 33.8180%. At ticks 41 and 121 Kaiju mean direct Y was 0.017663, native U3 was 0.011751 and 0.011776, and U3 without queries was 0.018472 and 0.018469. Only these two views changed mean direct Y between U3 arms. Pooled error hides both misses. This isolates a sensitivity to query settings in this replay without establishing a universal cause.

## Isolated changes

Compare each shared channel to its own off channel and repeat with the original U5 Kaiju pair. Direct changed on 251,709 of 1,209,600 grid channels. Every unchanged direct channel also preserved the shared value exactly. On the masked channels the two subtractions differed 75,506 times. The largest absolute difference was 0.0013427734375 at tour 160. The largest change in per-pose mean matte added Y was 0.000000415.

For each masked channel the new direct value is zero. If positive half-floats store values rounded toward zero, each stored value x represents the interval from x inclusive to its successor exclusive. The old shared interval intersects the sum of the old direct and new shared intervals in every case. A stricter half-step bound for nearest rounding would miss 97 channels. This is a consistency check only. The HDR subtraction cannot establish bitwise identity of the underlying GI. Separate isolated images must test that.

| Mean matte shared minus off Y | Kaiju | U3 native | U3 queries disabled |
|---|---:|---:|---:|
| Tour 84 | 0.122193 | 0.006048 | 0.006050 |
| Tour 325, first blackout | 0 | 0.023853 | 0.023859 |
| Tour 360 | 0 | 0.001707 | 0.001708 |
| Door 41, first opening | 0.066978 | 0.000016 | 0.000050 |
| Door 81, reseal | 0 | 0.002625 | 0.002628 |
| Door 160 | 0.066978 | 0.001739 | 0.001739 |

All eight sampled Kaiju dark poses were exactly black across both full RGB planes. Native and diagnostic U3 retained indirect light after blackout and resealing. The direct check establishes neither indirect equivalence nor a quality ranking. This untimed Windows evidence does not cover the Duo 2, arbitrary meshes or the ordinary cost of shadows.
