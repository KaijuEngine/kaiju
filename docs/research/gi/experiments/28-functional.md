# 28 — Functional GI inside Kaiju

The working baseline uses world-space light transfer and Vulkan reconstruction. Compare direct, one bounce and three bounces with the same point light trajectory and exposure. Compare raw and guarded filtering against independent three-bounce walks at visible hits. Select filtering only if it improves the primary and cut views. Verify a hidden donor, camera return, finite energy and repeatability. Measure complete frame intervals separately from solve, upload and UI presentation, with 32 warm and 120 measured frames per block. These are development measurements.

## Decision

Keep the working hybrid as the baseline for 29. The first version combined a CPU world-space graph and standalone Vulkan rasterization. The desktop opaque path binds the same signal directly to engine meshes. A cheaper one-order implementation, unfiltered three orders and the selected guarded reconstruction were measured on the same room. This consumed one architectural slot. There is no prerequisite investigation left. See [architecture](../ARCHITECTURE.md), [run instructions](../IMPLEMENTATION_STATUS.md) and [limitations](../ENGINEERING_DEBT.md).

| Direct | Indirect | Combined |
|---|---|---|
| ![Direct](28/direct.png) | ![Indirect](28/indirect.png) | ![Combined](28/combined.png) |

Look at the lower half of the suspended solid and the side of the tall plinth. Neither receives the same direct light as its front. The red and cyan walls supply illumination even when they disappear from the camera.

## Evidence

Development runs on Windows, Ryzen 9 5950X and RTX 4070, and a physical Samsung SM-F936U1 (Android 16, ARM64), Go 1.27.5 with GOMAXPROCS=4. Base 47f0ade10 plus this change. Timing runs use the source in this report and the embedded shaders. The room has 64 triangles, 16 intervals per edge, 9,792 sites and 96 links per site. A moving update evaluates 48 directions per site per order. The second unchanged update finishes the second independent batch and reuses both estimates thereafter. Step the lamp by 0.04 radians per frame, starting from zero in each moving block. The three trials each have 32 warm and 120 timed frames per block. Tables give medians across runs, including medians of within-run nearest-rank p95s. Control order is fixed. Readback and file writes are outside timing.

### Native desktop graphics

1280×720 Vulkan, debug editor build, validation enabled and frame limiter disabled during measurement. Engine intervals include pacing, work on the calling thread, presentation backpressure and the final queue drain. Upload measures the render-thread call. It excludes subsequent GPU execution, which overlaps the frame. Each changed upload is 39,936 bytes. All times are ms.

| Block | Frame | p95 | p99 | Solve and filter | Pack | Upload |
|---|---:|---:|---:|---:|---:|---:|
| Moving three | 3.017 | 3.288 | 3.489 | 2.781 | .110 | .047 |
| Direct only | 1.426 | 1.614 | 1.725 | 1.251 | .070 | .042 |
| Moving one | 2.270 | 2.527 | 2.704 | 2.042 | .112 | .043 |
| Moving three repeat | 3.034 | 3.332 | 3.494 | 2.809 | .110 | .047 |
| Static three | .507 | .635 | .850 | 0 | 0 | 0 |
| Moving three raw | 2.611 | 2.876 | 3.107 | 2.378 | .113 | .043 |

The two moving three-order means add 1.591 and 1.608 ms over direct. The production objective is 1 ms incremental. The static path skips solver work and upload while drawing the resident result. Cold construction took 104–106 ms including room creation, with surface setup complete by 113 ms. The interactive desktop application caps its rate at 60 fps.

### Android interactive application

The foreground Activity and its Go child rendered 640×400 through Kaiju standalone Vulkan compute. An Android bitmap presents the readback. Request measures from the Java request through bitmap update. Paced measures intervals between those updates. Neither measures scanout. Vulkan includes bin and buffer preparation, synchronized compute and readback. Pipe is the child's pixel write. No dedicated Android swapchain integration, gameplay load or sustained thermal claim.

| Block | Request | p95 | Paced | Paced p95 | Solve | Vulkan | Pipe |
|---|---:|---:|---:|---:|---:|---:|---:|
| Moving three | 16.693 | 25.017 | 21.242 | 33.212 | 8.296 | 5.052 | 1.666 |
| Direct only | 18.736 | 22.660 | 23.868 | 30.248 | 9.008 | 6.602 | 1.632 |
| Moving one | 20.443 | 25.312 | 26.080 | 33.536 | 11.076 | 6.454 | 1.582 |
| Moving three repeat | 22.775 | 26.848 | 28.638 | 35.743 | 13.099 | 6.648 | 1.592 |
| Static three | 12.611 | 20.581 | 18.024 | 19.826 | .004 | 7.826 | 2.263 |

The same moving configuration went from about 47 to 35 bitmap updates/s. The first three-order block can even appear cheaper than direct. Order and changing device speed prevent a clean incremental estimate. The stable conclusion is that full-frame readback and the repeated solve are both too expensive. Thermal status remained 0, battery temperature 31.5–31.9 °C while USB connected. No cause of the drift was isolated. Initial landscape rotation restarted the child. Only the final complete 760-frame sequence in each launch was used. Its cold solver build took 288–293 ms, with a first child response in 337–351 ms excluding Java and prior rotation.

The room solver retains 5,015,300 bytes including its BVH and scratch. Desktop adds a 39,936-byte atlas plus its host copy. Android adds 2,303,696 bytes of host and mapped storage and 3,072,000 bytes of Java presentation buffers. These account for 10,390,996 bytes on Android before runtime, geometry inputs, allocator overhead, drivers, process transport and compositing. Activity PSS ranged from 65,342 to 68,594 KiB, excluding the renderer child. Neither number qualifies incremental production memory. The small solver allocation test measured zero allocations over repeated moving and settling updates.

### Quality

Each visible pixel probe gets two independent streams of 2,048 three-order cosine walks with fresh actual-hit shadow tests. The offline estimator uses a binary BVH and independent sampling. Compare before display encoding at offset pixel centers in a 32×20 grid. Report sum of absolute luminance differences divided by total reference luminance. Brightness is the estimated/reference luminance ratio. RGB MAE is in linear radiance units. The reference is for this fixture and three orders, with no guarantee for longer paths or other content.

| View | Hits | One raw | One filtered | Three raw | Three filtered first / settled | Settled brightness | RGB MAE | Combined error | Half vs half |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Front | 539 | 40.10% | 40.47% | 7.79% | 6.60 / 5.75% | 97.80% | .00787 | 3.64% | 6.83% |
| Cut 34° | 463 | 41.83% | 41.84% | 6.92% | 5.33 / 5.33% | 98.15% | .00710 | 4.15% | 6.17% |
| Moved 2.2 rad | 539 | 47.62% | 47.66% | 7.94% | 6.85 / 6.20% | 99.18% | .01063 | 4.19% | 6.80% |

Raw and filtered columns measure indirect light. Direct error alone was 2.55 / 3.50 / 2.14%. The reference halves differ appreciably, so small differences should be treated cautiously. Filtering helped at three orders, with a roughly .4 ms desktop cost. It could not recover the missing energy of one order. The earlier gallery controls and their failures remain valid.

### Geometry stress

![Imported gallery in the desktop renderer](28/gallery.png)

An additional desktop run used all 36,308 nondegenerate Nocturne triangles at the E26 placements, averaging vertex albedo per face. To stay bounded, the stress control uses one interval per edge, 24 directions and a separate gallery camera and lamp path. Import and construction took 568 ms. Solver storage was 28,318,092 bytes, the atlas 436,224 bytes. Native frame means were 28.592 ms moving (p95 30.359), 21.606 direct, 25.287 one, 28.398 repeat, 1.400 static and 26.670 raw. The direct path dominates cost. Inspect the dark floor, missing detail and abrupt triangular shading. This single stress run establishes arbitrary mesh operation. It cannot establish scalability, mobile gallery performance or quality parity.

### Verification and limits

- Changing an invisible red wall to black left the direct image bit-identical. Red spill fell by at least five codes and by more than the blue change plus two at 250,250 of 256,000 pixels. A side camera exposed 185,234 changed direct pixels. Returning reproduced the original combined frame. Disconnected divider tests apply at sites, with no guarantee for arbitrary interpolated hits across an unsplit wall.
- Desktop PNG return after mode, lamp and camera changes was byte-identical for both scenes. Native graphics and standalone Vulkan replay at matched size differed by .1181–.1517 mean 8-bit codes across six images on nonblack compute pixels. This checks display consistency on Windows. Real phone captures verified mode buttons, drag, play, bounce change and reset.
- Blackout, invalid input, allocation caps, finite energy, RGB transfer, divider, spatial exchange, invalid callback lifetime, shader binding, keyboard state, native renderer and previous laboratory tests ran. Standard materials and the engine's default draw path are unchanged. No game project or persistent content was edited.
- Existing TinyBVH acceleration is reused. No new handwritten SIMD kernels were added. Geometry and material changes need a rebuild and this fixture supports one point lamp. See [debt](../ENGINEERING_DEBT.md).

## Reproduction

From the repository root in PowerShell with Go, a Vulkan driver and Kaiju desktop build prerequisites. The signed local debug APK build uses a JDK, Android SDK platform android-37.0 and build-tools 36.0.0. Override paths using the script parameters. The phone must support ARM64 and Vulkan 1.1. The benchmark may wake the display and show its own Activity while locked. It does not unlock the device. The interactive app runs normally from the launcher.

```powershell
$env:GOMAXPROCS='4'
$out="$env:TEMP/kaiju-gi28"
./tools/gi28-desktop.ps1 -Measure
./tools/gi28-desktop.ps1 -Measure -Gallery
./tools/gi28-android.ps1 -Install
$adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
& $adb shell am start -S -W -n org.kaiju.gi28/.Demo --ez benchmark true
# Wait for "benchmark complete" in the KaijuGI log before collecting.
& $adb logcat -d -s KaijuGI:I > "$out/phone.log"
Push-Location src
$env:KAIJU_GI28_REFERENCE='1'
$env:KAIJU_TEST_VULKAN='1'
$env:KAIJU_GI28_READBACK="$out/desktop"
go test -v -count=1 ./rendering/gi/... ./integration_testing/gi28/...
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run 'TestGI28|GI.*Mesh'
go run ./integration_testing/gi28/cmd -capture "$out/compute"
Pop-Location
```

Desktop measurement writes frames.csv and PNGs in desktop or gallery. Repeat with different Output directories for three trials. On Android use the final complete sequence per launch, frame 0 through 759, discard frames 0–31 within each block of 152. Per-process logcat filtering avoids older launches. See [benchmark practice](../BENCHMARKS.md). Rebuild embedded shader binaries after source changes with `go generate ./rendering/gi/raster ./rendering/gi/surface` from src with glslc installed.
