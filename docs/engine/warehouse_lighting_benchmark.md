# Warehouse lighting benchmark

Use this test to measure the cost of overlapping point and spot lights. The
warehouse is a deterministic renderer test, with moving lights, carts and
flickering lamps. It runs without a directional light. The default camera
keeps all 512 fixtures in view for the whole route.

See [measured results and limits](warehouse_lighting_results.md) for the
development hardware, control runs and reference hardware still needed.

## Build and check the workload

Build from the checkout root. Keep this raw-source executable beside the
matching `src` directory so it loads the correct shader pack.

```powershell
Push-Location src
go test -tags="debug,editor,filedrop,rawsrc" -count=1 -run '^TestWarehouse' ./integration_testing
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaijuengine.com.exe ./
Pop-Location
```

The fixture places a lamp above each point of a 32 × 16 grid at two-metre
intervals. The tests project the lights and their floor patches into every
camera pose. They also count the lights reaching 192 interior floor patches
every 25 frames using the sphere and cone equations before occlusion. Edge
patches naturally have fewer neighbours. These counts measure light reach.
The number of lights a shader tests in a cluster can be higher.

| KAIJU_WAREHOUSE_MODE | Lights reaching each interior patch | Moving point lights | Moving spots | Stationary lights casting shadows |
| --- | ---: | ---: | ---: | ---: |
| facility | 4–8 | 2 | 2 | 16 |
| busy (default) | 8–16 | 8 | 8 | 16 |
| stress | 32–64 | 32 | 32 | 16 |

## Verify the images first

Run these checks on Windows for each native backend. Vulkan validation
belongs in the correctness pass. Leave ray tracing disabled to exercise the
raster shadow path.

```powershell
$env:KAIJU_VULKAN_VALIDATION = "1"
$env:KAIJU_RAY_TRACING = "0"
foreach ($api in "vulkan", "d3d12") {
    $env:KAIJU_RENDERER = $api
    foreach ($test in "clustered-lights", "local-shadow-door", "warehouse-lights") {
        .\kaijuengine.com.exe "-integrationtest=$test"
        if ($LASTEXITCODE -ne 0) { throw "$test failed on $api" }
    }
}
```

`clustered-lights` checks that a fifth light affects a sphere automatically
and that reducing its range removes the contribution. `warehouse-lights`
freezes the scene, captures a reference, then dims 16 groups in turn. Lamps
in the same group are far enough apart that each floor probe sees only its
own lamp change. All 512 must produce a measurable change. The test repeats
with 32 shadow casters, checking that all 112 depth maps settle in the cache.
It checks both modes at route frames 0, 317 and 877.
This check uses readbacks and does not count toward the timed results.

`local-shadow-door` compares a moving door against a forced redraw with
point and spot lights. It tests an offscreen blocker, a cube seam, a
material that opts out of shadows and a delayed refresh when 129 spots
compete for the budget. With ray queries available, run `ray-local` and
`ray-local-fallback` with `KAIJU_RAY_TRACING=medium` to check both sides
of the ray distance cutoff.

## Build a timing executable without debug instrumentation

Use the editor-only `rendererbench` build tag to include the renderer
benchmarks without enabling debug instrumentation. Keep this executable
beside the same `src` as the correctness build.

```powershell
Push-Location src
go build -tags="rendererbench,editor,filedrop,rawsrc" -o ../kaiju-timing.exe ./
Pop-Location
```

## Measure frame time

Run from a fresh PowerShell session with the application in the foreground
and no concurrent GPU work. Capture five runs per backend in alternating
order. Timing runs leave timestamp queries and screenshot readback off.

```powershell
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_RAY_TRACING = "0"
$env:KAIJU_BENCH_RESOLUTION = "1920x1080"
$env:KAIJU_BENCH_GPU = "0"
$env:KAIJU_WAREHOUSE_MODE = "busy"
$env:KAIJU_WAREHOUSE_LIGHTS = "512"
$env:KAIJU_WAREHOUSE_SHADOWS = "1"
$apis = "vulkan", "d3d12"
foreach ($round in 1..5) {
    foreach ($api in $apis) {
        $env:KAIJU_RENDERER = $api
        .\kaiju-timing.exe -integrationtest=bench-warehouse
        if ($LASTEXITCODE -ne 0) { throw "warehouse failed on $api" }
    }
    [array]::Reverse($apis)
}
```

The test requests uncapped presentation and checks that the scene raster
matches the swapchain. Record the actual presentation policy, CPU, GPU,
driver, revision and build flags. A display cap can limit throughput.
Each launch runs 120 warmup frames and measures 1,200 frames with a final
GPU drain. FPS reflects submitted frame throughput. The p50, p95 and p99
values measure intervals between host updates. The warmup peak is separate.
Allocation and collection counts cover the timed batch.

The shadow line reports the last plan's atlas size, tile size, face budget
and total eligible lights and faces. Average draws, cache hits, deferred
faces and the longest observed wait sample the most recently published plan
each host interval. Threaded submission can repeat or skip a sample.

The target is sustained 120 FPS at native 1080p on a Ryzen 5 5600 and
GeForce RTX 3060 12 GB, with a goal of p95 at or below 8.33 ms. Check both
native backends. Report faster development hardware separately. Include
the shadow counts and image test outcome so missing work is visible.

## Isolate costs

- Set `KAIJU_WAREHOUSE_LIGHTS` to 0, 1, 4, 5 or 20 for small-scene
  comparisons. The control keeps the camera and carts moving.
- Set `KAIJU_WAREHOUSE_SHADOWS=0` to measure direct lighting with the same
  lamp motion and shading. Restore it to 1 to include cached local shadows.
- Set `KAIJU_BENCH_GPU=1` in a separate run for GPU timestamps. The measured
  passes exclude presentation and some uploads. Use whole-frame results
  for acceptance.
- Set `KAIJU_BENCH_CAPTURE` to a unique output path without an extension
  to capture a PNG after the measured interval.
- Repeat with `facility` and `stress` to observe how the renderer handles
  lighter and heavier overlap. Keep the busy fixture unchanged for the
  primary comparison.
