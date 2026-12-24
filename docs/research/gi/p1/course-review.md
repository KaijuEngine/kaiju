# Afterlight course review · 23 December 2026

Brent requested a checkpoint before redirecting the work based on `dd381ee5d`. No trials are running. See [qualification](qualification.md) for P1–P6. Performance, general geometry, artist workflow and visual acceptance have yet to pass together.

## Last native measurements

* The [Windows pair](stored.md#windows-endurance-with-disjoint-output-checks) passed the mean and P95 screens. Seven adjacent stalls remain unexplained.
* [Disjoint on the Duo 2](stored.md#surface-duo-2-stationary-and-moving-checks) passed the short screens. Across the off and shared tour launches, opaque work averaged 14.397 / 15.952 ms, combine 8.030 / 8.028 and blit 0.075 / 0.076 ms. [Unity](unity-duo.md) reported 11.109 / 12.008 ms for its paced host intervals. Timing boundaries and rendering differ. No Kaiju speed advantage is established.
* In the [interrupted phone pair](resume-disjoint-interrupted.zip), off completed 68,400 host intervals in 1,801.543 s, about 37.97 updates/s. Android reported a pause after 21,600 shared rows. The archive retains the invalid marker, incomplete buffer and logs. Exclude the pair. [R8](triangle-endurance.md) missed the sustained mobile cost targets.
* The installed research APK remained Disjoint, SHA-256 `ae6387e352a47731344a7b692a72151cd5a7a3ca71f1194dc940b3b90ffb1bde`. Play Protect required review before the R8 restore. No override was made. Hashes of the original and Unity apps were unchanged.
* The point-shadow phone diagnostic passed 1,452 motion samples. Six stationary starts lacked verified session identity. The replacement APK with a delayed identity marker passed signing and embedded data checks only. No stationary or timing verdict follows. The [Windows comparison](box-runtime.md) is independent.

## Where the red light lands

The [color check](../../../../tools/gi-production/verify/comparison/unity/red_transfer.py) repeats both seeded U5 walk streams, then substitutes a gray of equal Rec. 709 luminance for each red panel separately and together. Geometry, path counts, source, masks and sample coordinates stay fixed. Original walks at 1, 4, 16 and 24 orders passed the archive comparison. Both runs gave identical results for all common fields. The [table](red-transfer.json) adds the separate display repair. No game materials were altered.

These are mean linear red minus green values in the indirect contribution. The final two columns show the change caused by neutralizing both panels in the reference.

| Tour region | Samples | Kaiju | Repair | Walk at 16 | Panel effect at 1 | Panel effect at 16 |
|---|---:|---:|---:|---:|---:|---:|
| 60 EastPier | 177 | 0.1065 | 0.1067 | 0.1072 | 0.0154 | 0.0878 |
| 60 North | 58 | 0.0309 | 0.0306 | 0.0307 | 0.0035 | 0.0257 |
| 221 South | 814 | 0.2465 | 0.2479 | 0.2481 | 0.0825 | 0.2185 |
| 221 West | 56 | 0.1250 | 0.2318 | 0.2189 | 0.00004 | 0.1689 |
| 221 West (940,92) | 1 | 0.0662 | 0.3035 | 0.2804 | 0 | 0.2277 |

The West signal reached about 57% of reference, the repair about 106%. At that wall the large Vermilion panel alone accounts for a red-minus-green shift of 0.1684 at 16 orders and zero at first order. The white lamp also contributes direct light. The [repair](display-duo.md) still costs too much on the phone. These selected points do not establish overall color accuracy.

## Experiments at the pause

The UV-bin proposal matched all 1,542 Hints PNGs byte for byte on Windows. Timing and phone verification remain outstanding. The [first rectangle screen](rectangle-screen.json) changed FP32 weights on 118 thin-wall samples. The [corrected CPU screen](rectangle-repair.json) falls back to the original ordered list within a 0.1 mm boundary strip. It matched 290,478 sealed, 231,615 open and 3,528 divider probes. Estimated totals including the common header are 65,180 and 51,608 bytes. Only the fallback table was encoded and decoded. The fixed record sizes are estimates. No GPU implementation or speed result. The separate single-point Studio alternate is unbuilt and unverified. None of these trials changes production defaults.

Use fresh outputs and generated Windows capture folders. The uncorrected geometry screen intentionally returns nonzero.

```powershell
python -B tools/gi-production/verify/comparison/unity/red_transfer.py .cache/repeat-colors.json
python -B tools/gi-production/verify/comparison/walls.py .cache/gi-disjoint-proof .cache/gi-display-proof .cache/repeat-walls.html
python -B tools/gi-production/verify/rectangle_screen.py --assets .cache/gi-hints/assets
python -B tools/gi-production/verify/rectangle_screen.py --assets .cache/gi-hints/assets --repair
```
