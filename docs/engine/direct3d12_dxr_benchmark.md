# DXR and Vulkan ray tracing on Windows

## 1080p lighting tests

NVIDIA GeForce RTX 4080 SUPER, driver 621.47, Windows x64, Go 1.27.0.
The same uncapped debug editor binary ran both renderers. This series
preceded the large-scene placement and shadow cache optimizations. Each row uses
three fresh processes per backend, alternating launch order, with 120
warmup frames and 300 measured frames per launch. Validation, WARP and
GPU timing were off for wall measurements. The mean includes the final
queue drain. The table shows the median of three means and the median
of three p95 frame intervals, all in milliseconds. Change is D3D12
relative to Vulkan. GPU medians come from a separate timestamp run.
Each backend brackets its own commands, so use wall times for throughput.

| Mode | Vulkan mean | D3D12 mean | Change | Vulkan p95 | D3D12 p95 | Vulkan GPU | D3D12 GPU | RGB MAE |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Medium | 2.533 | 1.774 | -29.9% | 3.752 | 3.012 | 2.134 | 1.409 | 0.14 |
| Advanced | 3.482 | 2.532 | -27.3% | 4.652 | 3.578 | 3.045 | 1.891 | 0.57 |
| Advanced inline | 3.433 | 2.486 | -27.6% | 4.607 | 3.689 | 3.015 | 1.954 | 0.57 |
| Advanced static | 3.468 | 2.493 | -28.1% | 4.816 | 3.578 | 3.034 | 1.975 | 0.56 |
| High | 2.775 | 1.997 | -28.0% | 4.030 | 3.197 | 2.352 | 1.571 | 0.14 |
| Reflections | 2.175 | 1.475 | -32.2% | 3.471 | 2.762 | 1.856 | 1.145 | 0.64 |
| GI | 2.551 | 1.740 | -31.8% | 3.778 | 3.005 | 2.163 | 1.413 | 0.96 |
| Contact | 1.909 | 1.233 | -35.4% | 3.186 | 2.480 | 1.631 | 0.932 | 0.64 |
| AO | 2.121 | 1.418 | -33.2% | 3.573 | 2.677 | 1.796 | 1.091 | 0.67 |
| Raster control | 1.440 | 1.083 | -24.8% | 2.714 | 2.334 | 1.218 | 0.793 | 0.64 |

The lighting scene traces 97 instances. The static variant uses the same
count and three material records. Profiles with indirect lighting use the
dedicated pipeline except in the forced inline run. The benchmark checks
the effective backend and reports actual scene counts. The raster row
includes the same animation with ray tracing disabled. RGB MAE is the
mean absolute channel difference on a 0–255 scale between the two final
captures of the first timed run. It measures the whole frame, including
raster and post-processing differences.

A single follow-up run on the final build measured 3.614 ms Vulkan
and 2.370 ms D3D12 for Advanced, 3.385 and 2.216 ms for inline Advanced,
3.278 and 2.943 ms for static Advanced, and 2.552 and 1.812 ms for Medium.
The three-launch table above is the more stable estimate for small scenes.

## Jungle Ruins

The [Jungle Ruins traversal](jungle_ruins_gpu_profile.md) stages 5,873,035
placements along the same 144-pose path at 1920 × 1080. The runs used
24 Go workers, the stock lighting configuration with the indicated ray
override, the same cached source assets, default streaming budgets and
GPU timestamps. Each renderer ran separately. All five settled
checkpoints matched the expected visible counts on both backends. Each
backend's return image was checked against its own opening frame.

Advanced dispatched on the same 104 poses, with up to 86,360 ray
instances. The two reports agreed pose by pose on dispatch, instance,
masked-instance and material counts, trace dimensions, denoising,
reflections, GI and dedicated pipeline use. Neither raster control
dispatched rays. Ray rows below include only active poses. The other
rows include all poses. CPU recording, shadow and opaque rows use
Advanced. Pass timings overlap CPU work and are measured within each
backend's command stream. They cannot be added to wall time.

| Time in ms | Vulkan mean | Vulkan p50 | Vulkan p95 | D3D12 mean | D3D12 p50 | D3D12 p95 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Raster wall | 17.63 | 16.83 | 29.46 | 26.68 | 24.38 | 48.54 |
| Advanced wall | 28.34 | 30.22 | 44.11 | 34.25 | 32.77 | 62.57 |
| Raster GPU | 11.25 | 10.87 | 20.51 | 14.48 | 12.42 | 28.13 |
| Advanced GPU | 16.46 | 16.51 | 29.71 | 18.92 | 16.74 | 36.12 |
| CPU recording | 5.83 | 6.07 | 11.31 | 25.31 | 23.53 | 46.65 |
| Raster shadows | 3.35 | 2.18 | 10.23 | 6.82 | 3.99 | 20.75 |
| Opaque | 7.49 | 7.70 | 11.76 | 7.48 | 7.66 | 10.60 |
| Active ray passes with builds | 6.48 | 5.25 | 12.71 | 5.77 | 4.72 | 14.55 |
| Active ray lighting | 6.02 | 4.44 | 12.71 | 5.11 | 3.70 | 12.67 |

DXR's active ray passes took 11% less GPU time on average, including
builds. Their p95 was 14% higher. D3D12's median GPU frame was within
1.4% of Vulkan, with higher mean and p95 frame costs. CPU recording and
raster shadow maps remain substantial differences on this large scene.
The reported peak acceleration storage was 285 MiB on D3D12 and 354 MiB
on Vulkan. Those counters exclude other resources such as hit materials,
temporal history and static visibility buffers.

These are single traversals per configuration. Wall times varied between
processes. A separate Advanced Vulkan run measured 16.71 ms median wall
time and 16.65 ms median GPU time. Use the GPU intervals for the narrower
ray tracing comparison. A single GPU and driver cannot establish parity
across hardware.

At the five checkpoints, the mean absolute RGB difference between APIs
ranged from 1.31 to 4.54 levels with Advanced and from 0.50 to 4.37
with rays off. The difference at pose 143 was the largest in both modes.
The return-to-opening RGB RMSE was 0.091 on D3D12 and 0.049 on Vulkan.
The full-frame images are close but differ, including in the raster controls.

For the traversal, set `KAIJU_JUNGLE` to the local Jungle Ruins asset
directory. Use a fresh PowerShell session with validation off and a
separate output directory for each run. Allow the texture cache to
populate before comparing steady-state performance.

```powershell
$env:GOMAXPROCS = "24"
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_D3D12_WARP = "0"
$env:KAIJU_JUNGLE_RESOLUTION = "1920x1080"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_RAY_PIPELINE = "1"
foreach ($mode in "0","advanced") {
    $env:KAIJU_RAY_TRACING = $mode
    foreach ($api in "vulkan","d3d12") {
        $env:KAIJU_RENDERER = $api
        $env:KAIJU_JUNGLE_OUTPUT = "$env:TEMP/jungle-$api-$mode"
        .\kaijuengine.com.exe -integrationtest=jungle-traversal
        if ($LASTEXITCODE) { throw "Traversal failed for $api $mode" }
    }
}
```

## Reproduce the lighting tests

Use the [editor build](direct3d12.md#build-and-run-a-game) from the
repository root. Run in a fresh PowerShell session. Set `KAIJU_BENCH_GPU`
to `1` and repeat one round for timestamps.

```powershell
$env:KAIJU_D3D12_WARP = "0"
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_BENCH_GPU = "0"
$env:KAIJU_BENCH_RESOLUTION = "1920x1080"
$tests = "lighting:medium","lighting:advanced","lighting:advanced:0","static:advanced",
    "lighting:high","lighting:reflections","lighting:gi","lighting:contact","lighting:ao","lighting:0"
foreach ($round in 1..3) {
    $apis = "vulkan","d3d12"
    if ($round % 2 -eq 0) { [array]::Reverse($apis) }
    foreach ($test in $tests) {
        $scene,$mode,$pipeline = $test.Split(":")
        $env:KAIJU_RAY_TRACING = $mode
        $env:KAIJU_RAY_PIPELINE = $pipeline
        foreach ($api in $apis) {
            $env:KAIJU_RENDERER = $api
            $env:KAIJU_BENCH_CAPTURE = "$env:TEMP/bench-$api-$scene-$mode-$pipeline-$round"
            .\kaijuengine.com.exe "-integrationtest=bench-$scene"
            if ($LASTEXITCODE) { throw "Benchmark failed for $api $test" }
        }
    }
}
```
