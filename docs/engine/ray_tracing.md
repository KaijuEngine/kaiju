# Optional hardware ray queries

Kaiju can trace contact shadows toward the first shadow-casting directional light and ambient occlusion around visible surfaces. Games opt in at startup. Leave these settings unset for the existing raster renderer.

## Enable in a game

Call `rendering.SetRayTracingDefaults` before the engine creates a window. A game package initializer works. By the time `Launch` runs the Vulkan device already exists.

```go
import "kaijuengine.com/rendering"

func init() {
    s := rendering.DefaultRayTracingSettings()
    s.ContactShadows = true
    s.ContactDistance = 0.35
    s.AmbientOcclusion = true
    s.AORadius = 1
    s.AOStrength = 0.75
    s.MaxDistance = 32
    rendering.SetRayTracingDefaults(s)
}
```

The example shows the defaults returned by the helper. Set either boolean to false to omit that effect. Both false disables the feature. Radii and the receiver cutoff use world units. Strength is in (0, 1]. Nonpositive or nonfinite values, radii below 0.01 and strengths above 1 use the corresponding defaults. Changes apply on the next device creation.

For a launch override set `KAIJU_RAY_TRACING` before starting the game.

| Value | Result |
| --- | --- |
| Unset or empty | Use the game's settings, off unless requested |
| `0` or `off` | Force raster lighting |
| `1` or `auto` | Request both effects with the default distances and strength |
| `contact` or `ao` | Request just that effect with defaults |

Other nonempty values disable ray tracing. This is a game startup option. The Lighting workspace still controls raster lighting.

## Check the result

```go
device := host.Window.GpuInstance.PrimaryDevice()
enabled := device.LogicalDevice.RayQueriesEnabled()
stats := device.RayTracingStats()
```

`enabled` reports successful device negotiation. Read `stats` after rendering. It reports the latest recorded scene's instance count, unique bottom-level acceleration structures (BLAS), new BLAS builds, top-level builds or refits, allocated acceleration buffer bytes across all slots, output bytes and which effects were dispatched. These counters exclude driver-private allocations. Use `SetGPUTimingEnabled(true)` and `GPUTiming()` to inspect the completed `ray_build` and `ray_effects` pass intervals. The build interval includes synchronization and can be near zero on a cache hit.

An opt-in launch negotiates Vulkan 1.2 on a compatible 64-bit system with buffer device addresses, KHR acceleration structures, deferred host operations and ray queries. Unsupported adapters retain raster lighting. A failed optional device creation retries with the normal extensions. Incompatible G-buffer layouts, shader failures and allocation errors leave raster lighting in place and log a warning. The renderer retries after swapchain recreation. A launch with the feature off keeps Vulkan 1.1, skips ray-query procedure lookup, uses the original mesh buffer flags and allocates no ray scene, acceleration buffers, output buffer, descriptor pool or compute pipeline.

## Scope and tradeoffs

- The primary swapchain view traces one short sun ray and four cosine-weighted AO rays per eligible pixel when both effects apply. It resolves into the opaque HDR buffer before temporal AA and post-processing. With TAA enabled the AO sample directions rotate. There is no dedicated denoiser.
- Effects fade over the last 10% of the receiver range. The corresponding screen-space terms are disabled for a dispatch to avoid applying them twice, including beyond that range. The existing directional cascades remain active. AO uses the packed PBR ambient share when available and estimates half the radiance otherwise. This is an approximation on composed lighting.
- Solid stock PBR meshes, rigid transforms and static placement fields contribute. The scene includes nearby off-camera geometry and uses the same radial detail bands as the camera. Spatial sections use the whole mesh once. Virtual meshes use the pinned root geometry, so fine streamed details can differ. Skinned, dynamic, masked, transparent and custom displaced geometry does not contribute as ray casters. Ordinary PBR triangles are treated as solid. `SkipShadows` controls the raster cascades.
- A unique mesh shares a BLAS across placements. A transform change can refit the current frame slot's top-level structure. Unchanged placements reuse the built structures. Scene capture reads the immutable spatial index independently of the current raster page selection. Larger cutoffs increase CPU work, memory and rebuild cost. Camera cuts can briefly cost substantially more than steady motion.
- If no nearby geometry qualifies, no ray pass runs and the existing lighting applies. Offscreen render targets and isolated UI views retain their original rendering.

## Test and benchmark

From `src` in PowerShell, run the driver checks on a Vulkan machine and the CPU benchmarks separately.

```powershell
$env:CGO_ENABLED = "0"
$env:KAIJU_TEST_VULKAN = "1"
go test ./rendering ./rendering/vulkan ./rendering/scene_visibility -run 'Ray|Driver|Nearby' -count=1
go test ./rendering -run '^$' -bench '^BenchmarkRay' -benchmem
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing ./editor/project -run 'Ray|Jungle'
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VULKAN_VALIDATION = "1"
$env:KAIJU_RAY_TRACING = "contact"
.\kaijuengine.com.exe -integrationtest=ray-motion
$env:KAIJU_RAY_TRACING = "ao"
.\kaijuengine.com.exe -integrationtest=ray-motion
```

The motion test disables raster shadow casting on both objects, measures the stationary wall before and after rigid motion, removes the sphere and checks the settled scene. It requires a supported adapter.

For [Jungle Ruins](jungle_ruins_gpu_profile.md), run the same executable with each mode and a distinct output directory. Compare disabled launches against a pre-change executable with `junglecheck`. Keep validation and image capture separate from timing runs.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:GOMAXPROCS = "24"
$env:KAIJU_JUNGLE_RESOLUTION = "1920x1080"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_VULKAN_VALIDATION = "0"
foreach ($mode in "0", "1") {
    $env:KAIJU_RAY_TRACING = $mode
    $env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\jungle-rays\$mode"
    .\kaijuengine.com.exe -integrationtest=jungle-traversal
    if ($LASTEXITCODE) { throw "Traversal failed" }
    $report = Get-Content -Raw "$env:KAIJU_JUNGLE_OUTPUT\traversal-report.json" | ConvertFrom-Json
    $active = @($report.Frames | Where-Object { $_.RayTracing.Dispatched })
    if (!$report.Complete -or ($mode -eq "1") -ne ($active.Count -gt 0)) { throw "Unexpected ray coverage" }
    if ($active.Count) { $active.GPU | Measure-Object RayEffectsMS, RayBuildMS -Average -Maximum }
}
```

## Jungle Ruins results

The Windows test machine used a Ryzen 9 7900X, 24 logical processors, an RTX 4080 SUPER and Go 1.27.0. The baseline was built from `a7c45ce5f` before the renderer edits. Both timing builds used the same debug/editor/filedrop/rawsrc tags and shell defaults. The shell allowed CGO but the dependency graph contained no CGO source files. A separate build and test pass explicitly set `CGO_ENABLED=0`.

Each row gives the median of three unpaced 1920 × 1080 launches with temporal AA, adaptive Hi-Z, cached textures and validation off. Each launch warmed for 180 frames, measured 360 idle frames and traversed all 144 poses. FPS is traversal throughput. CPU and GPU times overlap.

| Mode | GPU p50 ms | GPU p95 ms | Wall p50 ms | Wall p95 ms | FPS | Idle p50 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Before changes | 8.593 | 16.95 | 8.66 | 17.76 | 104.7 | 7.34 |
| Disabled | 8.565 | 17.04 | 8.55 | 17.70 | 106.5 | 7.32 |
| Both effects | 10.214 | 18.53 | 11.10 | 20.63 | 90.5 | 8.30 |

All nine idle intervals reported zero Go allocations, allocated bytes and garbage collections. Disabled GPU medians ranged from 8.49 to 8.75 ms and the originals from 8.59 to 8.76 ms. The small differences in both directions are within observed variation. The disabled renderer passed all 18 paired checkpoint comparisons with maximum RGB RMSE 0.262 on the 0–255 scale.

With both effects enabled, the opening pose used 92 BLAS for 35,214 instances. The aerial leg at poses 96–135 had no nearby casters and kept raster lighting. Both effects dispatched on all other 104 poses in each run. Among active poses, the median of the three mean effect times was 1.44 ms. The corresponding acceleration build interval averaged 0.64 ms. Returning from the aerial view required rebuilding the nearby scene at pose 136, with a peak build interval of 17.68 ms. Peak sampled acceleration storage was 173.4 MiB plus 15.8 MiB for the HDR resolve buffer. These figures exclude startup and driver-private memory.

The separate 1080p validation traversal completed without Vulkan warnings or errors. At 1280 × 720 with validation and `KAIJU_TRAVERSAL_CAPTURE=all`, the disabled build passed all 144 moving and six still image comparisons against the baseline. The maximum RGB RMSE was 0.35 and at most 44 of 921,600 pixels per image differed by more than eight levels in any channel. The driver tests built and refitted structures on the RTX 4080 SUPER and AMD Radeon Graphics. The motion test changed 78 receiver pixels in each direction with only contact shadows and 90 in each direction with only AO.
