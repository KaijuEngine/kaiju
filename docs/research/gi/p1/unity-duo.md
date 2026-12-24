# Unity 6.7 on Surface Duo 2 · U4

**URP Surface Cache GI produced a visible response on this phone.** The camera still showed a brightly lit room at both sampled blackout ticks. After the partition closed again, the GI contribution grew between ticks 81 and 120. The 90 Hz target leaves substantial headroom in the off measurement, so the small change in host cadence understates the difference in reported GPU durations. This short diagnostic cannot establish a performance ranking or sustained mobile qualification.

## Replay and identity

Extract the [evidence archive](unity-duo.zip) and run `python -B tools/gi-production/verify/comparison/unity/android.py replay <extracted>` from the repository root. All 134 unique entries passed CRC and matched the local collection byte for byte. I ran the replay and independently decoded the files, including the host records. The archive contains the captures, CSVs, Gallery input and session metadata. The APK and Unity project were checked locally.

| Artifact | SHA-256 |
|---|---|
| unity-duo.zip | `54b4adc9ce992a30e68926c1d48aa955c505e2825b5d723df853603cb3a2af42` |
| Android/Afterlight.apk | `ea16e2da1a6c46c0d572eccb17cb19e7cbc1be4d24325dd1daf88e7158c67ea1` |
| Gallery.json | `566c9a5c0d0f8bde8f68a92c5b75d08f75460aa24a18d625b6eb599f227e345d` |
| Stone.png | `78f5b61552c78ec8cbfa8d4135de26280e9ca816592e294168dade6fb9ff52d6` |

The APK passed CRC, contains the exact Gallery JSON and ARM64 IL2CPP libraries, and identifies `org.kaiju.afterlight.urp`. Its boot configuration gives build `4e64d4def53a4b80990315a912c06f8b`, matching all 30 runs. Each has a distinct token and PID. Every planned intent, frame-10 PID checkpoint in `started.txt`, host event pair, frame count and completion file agreed. The [collector](../../../../tools/gi-production/verify/comparison/unity/phone.py) checks the installed digest before and after collection, requires foreground focus and a matching Unity-tagged completion from the same PID. It can fill the start event from the checkpoint. The saved host records omit raw focus polls and logcat headers, limiting independent verification of those live conditions.

All runs report Unity 6000.7.1f1, Microsoft Surface Duo 2, Adreno 660, Vulkan 1.1.0 driver 512.530.0, compute backend, PC_RPAsset, Medium, multiple bounces and bounce patches. The player checked linear color space, a 60° vertical camera, 0.05–40 clip range, render scale 1, HDR support and single sampling. It rendered a 1280 × 720 sRGB texture and blitted it into a 1892 × 1344 window. The readbacks cover that camera texture before display scaling. Presentation counts record end-of-frame callbacks, with no scanout evidence.

## Scene and controls

I checked all five C# files against the Android project and compared the two saved Unity projects. Android and [desktop U4](unity-replay.md) used identical JSON and Stone inputs. In both scenes all 23 object transforms, mesh references and finish assignments agreed with the source. Decoding the serialized buffers confirmed 552 vertices and 828 indices, Z reflection for position and normal, reversed winding and V mapped to 1−V. The four URP Lit base colors decoded to within 0.000001 of the source linear tints. Metallic and 1−smoothness agreed within the same tolerance. Only Limestone used Stone.

For the six observed launches, all 1,244 rows had consecutive frame, tick and graph numbers, increasing host clocks and the expected active flag. I reconstructed the tour at pose `(tick−1) mod 360`, reflecting Z and applying pitch before yaw, and checked the fixed door and idle views separately. The largest absolute error among camera position, forward vector, lamp position, power and partition height was below 0.00000028. The partition rose 10 m at ticks 41 and 121 and returned at 81. The light was off for tour ticks 325–360.

The [observer](../../../../tools/gi-production/verify/comparison/unity/GalleryProbe.cs) checks for both world update and screen lookup when enabled, a valid nonblack irradiance binding, and the explicit black binding when disabled. It also checks the active volume and raster descriptor. This establishes graph recording and, together with the pixel controls, a visible response. It cannot count individual GPU dispatches. The 24 measurement launches disabled observation and readback.

## Pixel checks

I reversed raw row order to compare the 40 opaque RGBA8 planes with the corresponding desktop PNGs. Both sets matched their recorded digests. The phone RGB hashes cover top-down float32 code values, while desktop hashes cover RGB bytes. On lit poses, off mean absolute RGB error against desktop was at most 0.334 code, versus at least 10.877 with the wrong vertical orientation. Individual off channels differed by up to 160 codes. The largest on mean absolute error was 5.028 codes at tour tick 10. The views agree closely in framing, with visible differences in wall shading and corner patches.

The table gives full-frame mean RGB codes on the phone, averaged across channels in display space. Added means on minus off.

| Route and ticks | Off | On | Added |
|---|---:|---:|---:|
| Tour repeat, 10 / 370 | 107.239 / 107.239 | 148.210 / 169.823 | 40.971 / 62.584 |
| Blackout, 325 / 360 | 0 / 0 | 146.235 / 137.803 | 146.235 / 137.803 |
| Relit, 361 | 114.179 | 175.555 | 61.376 |
| Initially sealed, 10 / 40 | 42.083 / 42.083 | 42.083 / 42.083 | 0 / 0 |
| Open, 41 / 80 | 65.304 / 65.304 | 72.371 / 85.402 | 7.067 / 20.098 |
| Resealed, 81 / 120 | 42.083 / 42.083 | 57.858 / 64.928 | 15.775 / 22.844 |
| Reopened, 121 / 160 | 65.304 / 65.304 | 91.174 / 97.057 | 25.870 / 31.753 |
| Idle, 10 / 90 | 114.179 / 114.179 | 153.473 / 176.120 | 39.294 / 61.940 |

The repeated off tour pose was byte-identical. Both initially sealed pairs matched exactly. The two sampled blackout off images were entirely black. Visual inspection confirmed a pink room and dark metal object at tick 360 with GI enabled. The samples cannot distinguish history from ongoing light transfer or establish behavior at unsampled ticks.

U4 uses an unshadowed white point light with power 12 and range 40. At tour tick 221 at least one channel reached 255 on 49.56% of off pixels and 94.53% of on pixels. Clipping, different material responses and donor treatment limit comparison with Kaiju. These codes cannot replace the [U5 linear calibration](unity-linear.md).

## Short timing check

Each route used three mirrored four-launch blocks, off/on/on/off, then on/off/off/on, then off/on/on/off. All launches recorded 169 end-of-frame callbacks. I paired the first off with the first on and the second off with the second on within each block at equal ticks 34–153. The 10 MHz clock yielded 720 positive host intervals per arm and route. The paired differences retain every interval. P95 is nearest rank.

| Route | Off mean ms | On mean ms | Added mean ms | Added p95 ms | Worst added ms | Block means ms |
|---|---:|---:|---:|---:|---:|---|
| Tour | 11.109 | 12.008 | 0.899 | 2.255 | 14.300 | 0.910 / 0.868 / 0.919 |
| Idle | 11.112 | 11.634 | 0.522 | 1.645 | 11.937 | 0.494 / 0.553 / 0.520 |

The target rate was 90 Hz. Of 720 off intervals, 492 tour and 517 idle fell within 0.2 ms of 11.111 ms. Latest GPU medians moved from 4.414 to 11.973 ms on tour and from 4.420 to 11.590 ms at idle. All polled start timestamps were positive and strictly increasing within launch. Seven tour-on and six idle-on GPU durations were zero, with none off. The medians include these rows. The polled samples lack a guaranteed frame association and pass breakdown. Treat them as supporting evidence only.

Before and after polls showed battery temperature 37–38 °C, charge 22% and thermal status zero. These short windows omit the blackout and door transitions. They cannot resolve thermal endurance, GI memory peaks or how much of the additional GPU work fits inside the off path's frame budget.
