# Afterlight adaptive receiver and Duo 2 trials

**Reject the subdivided receiver for production.** Its short desktop costs are credible and its 720p moving phone result clears 30 host updates per second. It misses the stationary objective on the Duo 2 by a factor of 6.2, shifts edge coverage and undersamples the indirect field. Full-panel performance fails even with GI off. Production GI stays opt-in.

The [synchronized desktop movie](adaptive.mp4) shows GI off and adaptive shared above, with isolated exact-hit and shared shading below. It contains 363 consecutive updates from tick 10 to 372 at 30 updates per second, including the turn, blackout and return. The captures were 1280 × 720, scaled to 960 × 540 per view for playback. Read the [independent checks](adaptive-checks.md) and [high-sample reference](truth.md) before interpreting the images. The exact-hit display still uses 32 directions.

## Matched incremental cost

Host intervals in ms. Read each row against its own matching off arm. P95 is the nearest-rank percentile of paired differences. The desktop and 720p rows include three mirrored trials each of motion and idle. The native panel rows cover motion only. Each route has 720 valid measured updates per arm. Continuous motion covers ticks 34–153 before the full turn. The deterministic short trials measure throughput and exclude startup.

| Device and raster | Arm | Moving | Moving delta | Delta P95 | Idle | Idle delta |
|---|---|---:|---:|---:|---:|---:|
| RTX 4070 1280 × 720 | [Off](desktop-adaptive.json) | 0.426 | 0 | 0 | 0.416 | 0 |
| RTX 4070 1280 × 720 | Frozen | 0.506 | 0.080 | 0.330 | 0.498 | 0.082 |
| RTX 4070 1280 × 720 | Shared | 0.761 | 0.335 | 0.496 | 0.498 | 0.082 |
| Duo 2 1280 × 720 | Off | 26.401 | 0 | 0 | 25.348 | 0 |
| Duo 2 1280 × 720 | Frozen | 28.238 | 1.838 | 2.550 | 27.225 | 1.878 |
| Duo 2 1280 × 720 | Shared | 28.241 | 1.841 | 2.553 | 27.216 | 1.869 |
| Duo 2 1280 × 720 | Exact hit | 28.288 | 1.887 | 2.635 | 27.195 | 1.847 |
| Duo 2 1892 × 1344 | Off | 72.684 | 0 | 0 | — | — |
| Duo 2 1892 × 1344 | Shared | 76.592 | 3.908 | 4.660 | — | — |

- [Desktop raw](adaptive.zip) includes the audit log and the runtime geometry and material snapshots. The adaptive levels are 2/4/6/13 with 6,228 sites, 199,296 cosine directions, 7,512 shared lighting points and 8,088 triangles. The shared partial ledger counts 6,449,488 CPU bytes, 769,680 geometry bytes and three 74,752-byte slots on desktop. The phone logged 1,143,440 GPU bytes including geometry and five slots. A changed frame uploads 74,736 bytes after initialization. Allocation overhead, build scratch, retained inputs and retirement peaks remain unmeasured.
- [Duo 720p data](duo720.json), [passes](duo720-passes.json) and [raw](duo720.zip). The 720p profile requests a centered application window on the Android device. Both window and raster were 1280 × 720. This changes aspect and visible content compared with the full panel. Android settings were unchanged. Moving shared trial increments were 1.815, 1.869 and 1.839 ms. Idle increments were 1.925, 1.832 and 1.849 ms.
- [Native panel data](duo-native.json), [passes](duo-native-passes.json) and [raw](duo-native.zip). Two failed starts are retained under rejected. These reported inconsistent extents. The checker also rejects lighting update counts incompatible with motion. All accepted session blocks have matched extent, site count, renderer and launch marker, ordered GPU submissions, positive times and no dropped passes. The runner checks activity focus periodically. Short interruptions can escape detection.
- [Earlier spatial phone runs](duo-resumed.zip) include two mirrored tours, an unpaired original block and failed startups. The second tour spans an overnight interruption. [Separate analysis](adaptive-checks.txt) uses only the two mirrored tours. There is no matched unmodified 720p phone arm. The current phone baseline is the new renderer with GI disabled.

At 720p the disabled motion GPU averaged 14.163 ms in combine and 12.156 ms in opaque. Sharing added 1.844 ms in opaque. At full size the disabled combine and opaque intervals were 38.896 and 33.593 ms. Combine alone exceeds a 30 FPS frame. The unconditionally evaluated selection outline in combine warrants a separate comparison. These attribution intervals may overlap. Changing composition cannot be credited as reducing the incremental cost of GI.

The mobile host deltas hide CPU work. At 720p the CPU recording increment moving was 5.177 ms shared and 16.634 ms exact. Shared visibility is still expensive. No shadow dispatches or shadow page updates were counted. The game sets the point lamp's shadow control, but ordinary direct point shadows have not been demonstrated. The independent donor-to-lamp occlusion queries are active. Weak contact shading remains visible.

## Verification and reproduction

The [Gallery project](../../../../tools/gi-production/PLAY.md) retained its five editable materials, four components, 25 entities and saved Stage. Disk validation passed before and after. The original authoring and live inspector checks are recorded [here](README.md#authoring-and-verification). No new artist controls or settings were approved. Launch the saved game with the matching SDK, and follow the [single APK instructions](../../../../tools/gi-production/android/README.md). Use a fresh output folder for each measurement. The following commands assume the project and the session APK already exist.

```powershell
python -B tools/gi-production/receivers.py .cache/gi-adaptive/build/measure.exe .cache/gi-adaptive-trial --adaptive
python -B tools/gi-production/verify/verify.py --ideal --adaptive
python -B tools/gi-production/verify/verify.py --ideal --adaptive --bilinear
python -B tools/gi-production/verify/dump.py .cache/gi-adaptive .cache/gi-runtime
python -B tools/gi-production/verify/truth/truth.py
python -B tools/gi-production/verify/adaptive.py
python -B tools/gi-production/android/session.py short --serial $serial --model $model --apk $apk --receiver adaptive --modes off lookup shared live --routes tour idle --size 720p --output .cache/gi-duo720
python -B tools/gi-production/android/session.py short --serial $serial --model $model --apk $apk --receiver adaptive --modes off shared --routes tour --size native --output .cache/gi-duo-native
python -B tools/gi-production/android/passes.py .cache/gi-duo720
python -B tools/gi-production/android/passes.py .cache/gi-duo-native
```

The Windows test executable SHA-256 is `4aeac1d3e603013d7eae44f11e9c735d8a10a3d55126b673776def592c6fdc94`. Android session APK SHA-256 is `5a8a213cd5b93f8f9c520b12c710e2dedbbac1c0c93afb8dd2ff224b229a4c8f`. Both used archive `e39c54093586516f7499af472897356a10be18ffe6dc3dce1f5db8b8769a8b61`. Raw phone logs include only Afterlight records.

The later checkout adds a regression test for failure of geometry and per-frame allocation, recovery, unchanged updates, blackout and reinsertion with separate frame slots, UI isolation, disable and deferred retirement. It uses injected mapped blocks. It does not inject a live Vulkan out-of-memory fault. Switching to UI isolation now releases stale GI state. The current opt-in driver tests, renderer, incident, material, shader, editor preview and selected F64 checks passed.

These are development measurements on the Duo 2. They establish neither sustained mobile performance nor qualification on a physical 2020 midrange phone. Scanout latency, peak memory, moving occluders, later bounces and competitive comparisons remain open.
