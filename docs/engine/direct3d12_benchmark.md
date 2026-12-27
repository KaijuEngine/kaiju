# Direct3D 12 and Vulkan frame times on Windows

D3D12 had lower mean frame time in seven of nine workloads on a GeForce
RTX 4080 SUPER. Mesh and texture updates took 3.0% longer and particles took
2.6% longer. The main remaining difference was frame pacing with shadows
and temporal AA. In both lighting tests, D3D12 had a lower mean but its
95th percentile host interval was about half a millisecond longer.

For the separate 512-light workload, see the
[warehouse lighting benchmark](warehouse_lighting_benchmark.md).

## Frame times in milliseconds

Lower is better. The change column compares the new D3D12 mean with Vulkan.
Each value for the current build is the median of three runs. The previous
D3D12 column is a single run per scene using the same benchmark harness
against `4ac84a3f0`. That version waited for the display refresh and read
back every frame, so its times include those waits. The difference from
that baseline is not a measure of GPU shader speedup.

| Scene | Previous D3D12 | Vulkan mean | D3D12 mean | Change | Vulkan p95 | D3D12 p95 |
|---|---:|---:|---:|---:|---:|---:|
| 1,024 cubes, one texture | 16.67 | 0.292 | 0.256 | -12.2% | 0.437 | 0.315 |
| 1,024 cubes, 256 textures | 16.68 | 0.407 | 0.376 | -7.6% | 0.594 | 0.491 |
| 1,000 scrolling UI rows | 16.68 | 0.281 | 0.266 | -5.4% | 0.429 | 0.359 |
| 96 PBR spheres, shadows and TAA | 16.68 | 0.712 | 0.617 | -13.4% | 1.057 | 1.584 |
| 95 static placements and one moving caster | 16.67 | 0.737 | 0.597 | -18.9% | 1.055 | 1.512 |
| 32 mesh updates and a texture patch | 33.75 | 0.310 | 0.320 | +3.0% | 0.429 | 0.435 |
| Virtual geometry, fixed view | 16.74 | 0.332 | 0.237 | -28.7% | 0.594 | 0.334 |
| Virtual geometry, moving view | 16.68 | 0.335 | 0.278 | -17.1% | 0.644 | 0.368 |
| 1.02 million particles | 16.68 | 1.151 | 1.181 | +2.6% | 2.394 | 2.409 |

## Test conditions

[Run the comparison](direct3d12.md#compare-frame-times) from the checkout root.

- Windows x64, NVIDIA driver 621.47, Go 1.27.0, build tags
  `debug,editor,filedrop,rawsrc`, 1280 × 720 window, hardware rendering.
- Each process ran 120 warmup frames and 300 measured frames with
  frame-indexed inputs. The two APIs ran serially in alternating order
  across rounds. Validation and timing queries were off for wall times.
- The mean covers the measured batch including the final queue drain.
  The p95 describes intervals between host updates. These are uncapped
  rendering measurements. The display can present fewer distinct frames.
  D3D12 allows tearing on supported windowed swap chains by default.
- The small differences in uploads and particles should be interpreted
  within run-to-run variation. Other adapters, resolutions, game scenes
  and release builds can produce different results.

## GPU timing and image comparison

The first two columns after the scene show median GPU milliseconds from a
separate run of 300 consecutive timestamp samples per API. These spans
exclude presentation and pre-frame uploads. The backends time different
sets of passes, especially for unlit scenes. Use the wall times above for
end-to-end comparisons.

The last four columns compare the first wall run's final RGB capture for
each scene. Each pair gives mean absolute channel error and the largest
single-channel error, in levels out of 255. The first pair compares
Vulkan with D3D12. The second compares previous and current D3D12.

| Scene | Vulkan GPU | D3D12 GPU | API mean error | API peak | D3D12 mean error | D3D12 peak |
|---|---:|---:|---:|---:|---:|---:|
| 1,024 cubes, one texture | 0.151 | 0.013 | 0.1785 | 35 | 0.0000 | 0 |
| 1,024 cubes, 256 textures | 0.145 | 0.015 | 0.1785 | 35 | 0.0000 | 0 |
| 1,000 scrolling UI rows | 0.168 | 0.062 | 0.0000 | 0 | 0.0000 | 0 |
| 96 PBR spheres, shadows and TAA | 0.613 | 0.389 | 0.6368 | 54 | 0.0000 | 0 |
| 95 static placements and one moving caster | 0.610 | 0.392 | 0.6333 | 54 | 0.0000 | 0 |
| 32 mesh updates and a texture patch | 0.140 | 0.003 | 0.0118 | 1 | 0.0000 | 0 |
| Virtual geometry, fixed view | 0.254 | 0.019 | 0.0050 | 1 | 0.0000 | 0 |
| Virtual geometry, moving view | 0.262 | 0.019 | 0.0049 | 1 | 0.0000 | 0 |
| 1.02 million particles | 0.965 | 0.902 | 0.0034 | 3 | 0.0009 | 2 |

Eight D3D12 captures were unchanged. Only the particle image changed, by at
most two channel levels. The larger local differences between APIs in the
lighting tests were already present before this work. A final-frame check
does not cover every frame of the sequence.
