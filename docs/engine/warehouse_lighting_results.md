# Warehouse lighting results

The [warehouse test](warehouse_lighting_benchmark.md) verified that all 512
lights changed their assigned floor patches on Vulkan and Direct3D 12. With
local shadows enabled, all ten busy runs refreshed every requested face on
time. **The 120 FPS target on a Ryzen 5 5600 and RTX 3060 12 GB remains
unverified.** These measurements use different hardware.

## What changed in the image

Both images show the same final camera pose on Vulkan, with 512 lamps and
local shadows disabled. The old default selects four lamps near the camera.
Most of the floor receives only ambient light.

![Old default with a small pool of direct light near the camera](../img/lighting-warehouse-before.png)

The automatic per-view lists keep distant lamps on the floor. Overlap
depends on their range and cone. In this fixture 11–15 lights reach an
interior probe before occlusion.

![Automatic lighting covering the warehouse from wall to wall](../img/lighting-warehouse-after.png)

## Busy route at native 1920 × 1080

Windows, Ryzen 9 7900X, RTX 4080 SUPER, driver 621.47, engine changes on
top of `87039467a`. An active clock sample read 2700 MHz GPU and 11501 MHz
memory. Clocks were unlocked. The ten timing runs used the editor content harness with
`rendererbench,editor,filedrop,rawsrc` and debug instrumentation disabled.
Benchmarks ran in hidden windows with Vulkan Immediate or DXGI
tearing, no ray tracing, no validation and no GPU timestamps. Both the
scene and swapchain were 1920 × 1080. Presentation on a visible display
can change throughput.

Each launch warmed up for 120 frames and timed 1,200 frames. Mean time
and throughput include the final GPU drain. Percentiles and maximum are
host update intervals. All times are milliseconds. Allocation counts and
bytes cover the entire timed batch. There were no Go collections.

| Run | FPS | Mean | p50 | p95 | p99 | Max | Warmup peak | Allocations | Bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| D3D12 1 | 857.9 | 1.166 | 1.085 | 1.600 | 1.860 | 2.043 | 29.737 | 23 | 2664 |
| D3D12 2 | 876.7 | 1.141 | 1.077 | 1.568 | 1.648 | 2.263 | 29.430 | 27 | 3352 |
| D3D12 3 | 878.9 | 1.138 | 1.076 | 1.573 | 1.727 | 2.199 | 29.372 | 26 | 3240 |
| D3D12 4 | 873.8 | 1.144 | 1.080 | 1.571 | 1.668 | 2.105 | 27.779 | 28 | 3832 |
| D3D12 5 | 871.9 | 1.147 | 1.077 | 1.574 | 1.687 | 1.995 | 29.589 | 24 | 3208 |
| Vulkan 1 | 556.2 | 1.798 | 1.757 | 2.081 | 2.323 | 3.619 | 21.220 | 18 | 3424 |
| Vulkan 2 | 563.0 | 1.776 | 1.733 | 2.047 | 2.211 | 2.478 | 29.522 | 17 | 2944 |
| Vulkan 3 | 561.7 | 1.780 | 1.741 | 2.052 | 2.250 | 2.500 | 22.076 | 21 | 4368 |
| Vulkan 4 | 564.3 | 1.772 | 1.732 | 2.026 | 2.189 | 4.246 | 23.258 | 17 | 2880 |
| Vulkan 5 | 563.5 | 1.775 | 1.739 | 2.065 | 2.293 | 2.492 | 22.144 | 20 | 4320 |

The busy route had eight moving points, eight moving spots and 16 static
shadow casters. All 112 faces fit in a 4096² atlas with 256² tiles. Vulkan
used 32 MiB and D3D12 used 64 MiB. Each frame averaged 58.58 redraws and
53.42 cache hits. No evictions or deferrals occurred. Median throughput
was 563.1 FPS Vulkan and 873.8 FPS D3D12. Median p95 intervals were
2.052 and 1.573 ms. An earlier cold launch after shader regeneration saw
warmup spikes of 366 ms on Vulkan and 180 ms on D3D12. The table shows
subsequent launches.

In separate timestamp runs, median measured GPU time was 0.777 ms Vulkan
and 0.951 ms D3D12. The opaque pass averaged 0.558 and 0.584 ms. Local
shadow passes averaged 0.038 and 0.165 ms respectively. Timestamp coverage
excludes presentation and some work outside passes.

## Review comparison

On the same RTX 4080 SUPER and Ryzen 9 7900X, six pairs of launches per
backend compared the initial lighting commit (`1f922666e`) with the review
fixes on top of `402f34921`. Each pair reversed the previous launch order.
The busy route, build tags, frame counts and 1080p settings matched the
test above. The table gives medians across launches. GPU times come from
one additional timestamp run per build and backend.

| Backend | Build | FPS | Host p95 ms | Host p99 ms | GPU p50 ms |
| --- | --- | ---: | ---: | ---: | ---: |
| Vulkan | Initial | 970.8 | 2.293 | 3.338 | 0.782 |
| Vulkan | Reviewed | 1026.7 | 2.151 | 2.995 | 0.787 |
| D3D12 | Initial | 818.3 | 2.135 | 3.419 | 0.944 |
| D3D12 | Reviewed | 859.9 | 2.560 | 2.774 | 0.901 |

Neither build deferred a shadow update or evicted a tile. Host timing
varied considerably between launches. The reviewed D3D12 p95 increased
even as its median throughput improved. The longest timed intervals in
the reviewed runs reached 21.1 ms on Vulkan and 11.4 ms on D3D12.
These results do not establish a speedup or a sustained 8.33 ms frame
budget on the reference hardware.

## Scaling

One run per additional workload, with the same 512 lamps at 1080p.
The scaling and GPU timestamp builds used the same release renderer.
A temporary Go overlay enabled benchmark dispatch before the equivalent
`rendererbench` tag was added.
Facility uses four moving casters. Stress uses 64. The latter deliberately
exceeds the shadow budget. The busiest run used 128² tiles, deferred
about 103 of 280 faces per frame on the RTX and waited up to nine frames.
Invalid regions lose the affected direct light until refreshed.

| GPU | Renderer | Route | FPS | Mean ms | p95 ms |
| --- | --- | --- | ---: | ---: | ---: |
| RTX 4080 SUPER | Vulkan | Facility | 692.9 | 1.443 | 1.538 |
| RTX 4080 SUPER | D3D12 | Facility | 1344.2 | 0.744 | 0.940 |
| RTX 4080 SUPER | Vulkan | Busy, shadows off | 661.4 | 1.512 | 1.740 |
| RTX 4080 SUPER | D3D12 | Busy, shadows off | 1110.6 | 0.900 | 1.057 |
| RTX 4080 SUPER | Vulkan | Stress | 390.0 | 2.564 | 2.899 |
| RTX 4080 SUPER | D3D12 | Stress | 532.9 | 1.877 | 2.319 |
| Radeon Graphics | Vulkan | Facility | 22.0 | 45.466 | 48.593 |
| Radeon Graphics | D3D12 | Facility | 28.3 | 35.392 | 37.637 |
| Radeon Graphics | Vulkan | Stress | 8.4 | 118.800 | 122.600 |
| Radeon Graphics | D3D12 | Stress | 11.3 | 88.541 | 99.508 |

The integrated GPU is the Ryzen 9 7900X's Radeon Graphics (1002:164e).
Background compilation and validation overlapped parts of those runs.
Treat them as scaling checks. They also show why overlap, screen coverage
and the number of moving casters matter alongside the count of emitters.

## Small-scene controls

These comparison builds used `debug,editor,filedrop,rawsrc` on both sides,
with validation and profiling disabled. The control was built from an
archive of `87039467a`. Each benchmark ran in alternating order with a
matching source tree. Values are mean frame milliseconds. The first
three rows show medians of five runs of 300 frames each. The remaining
rows are single runs of 1,200 frames each. The warehouse control adds the
same fixture to the old build, enables its clustered setting for equivalent
range behavior and disables shadows on both sides.

| Scene | Vulkan before | Vulkan after | D3D12 before | D3D12 after |
| --- | ---: | ---: | ---: | ---: |
| Sun, 1080p | 1.992 | 1.990 | 0.924 | 0.930 |
| Unlit instances, 720p | 0.569 | 0.544 | 0.250 | 0.245 |
| Unlit materials, 720p | 0.665 | 0.670 | 0.411 | 0.337 |
| Warehouse 0 | 1.550 | 1.158 | 0.445 | 0.414 |
| Warehouse 1 | 1.039 | 1.022 | 0.417 | 0.412 |
| Warehouse 4 | 1.001 | 1.064 | 0.427 | 0.468 |
| Warehouse 5 | 1.097 | 1.101 | 0.425 | 0.439 |
| Warehouse 20 | 1.018 | 1.031 | 0.423 | 0.435 |

Repeated controls changed by less than 1% or improved. Some individual
warehouse runs took longer, particularly at four lights. These measurements
do not establish zero overhead across all scenes. The comparisons preceded
the final material shadow opt-out fix. None of those controls requested
local shadows.

The separate CPU grid microbenchmark measured 0.56 µs at four lamps and
1.41 µs at five, including the compatibility uniform selection. At 512
lights it measured 66.5 µs for an 82,368-byte upload, with a peak of 96
lights in a cell. At 4,096 it measured 485 µs for 543,744 bytes. All
reported zero allocations after warmup. That synthetic layout differs
from the warehouse. Reproduce it from `src` with
`go test -run '^$' -bench '^BenchmarkLocalLightGrid$' -benchtime=300ms ./rendering`.

## Correctness and limits

- All 512 lamps passed with shadows on and off at each of three camera
  poses on both native backends. Both passed the fifth-light range test and the moving
  point and spot checks with rays enabled. Native and generated PBR
  comparison images had zero RGBA8 RMS error. Vulkan validation was
  enabled for correctness checks.
- With no sun, a door blocked a lit wall whether visible or off camera.
  The red channel went from 228 to 38, matched a forced redraw at 38 and
  returned to 228 on reopening. With one of 129 spot faces deferred,
  the blocked patch fell from 219 to 38 and an adjacent lit patch stayed lit.
- Edge WebGPU verified the 512th lamp, an isolated second view, flicker,
  cube seams and restoration after deferred updates. The receiver changed
  from 188 to 38 when occluded. Disabling material shadow reception restored
  188. An exported project rendered after resize. Tint checked stock
  shaders and six Velvet materials. Browser frame rate on the full
  warehouse was not measured.
- These are controlled renderer fixtures. A game with more overlapping
  lights, skinned casters, large ranges or heavy effects can cost more.
  The reference PC still needs both native runs before claiming 120 FPS.
