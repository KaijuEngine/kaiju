# Measuring 2D performance

Use `TestScene2D` to create the projects, then `TestProfile2D` to measure
the same saved content. The second test reads each Stage in a fresh Vulkan
process and writes JSON and PNG reports under a separate
`.cache/profile2d-*` directory. An existing completed evidence directory
can be reused.

## Reproduce on a Vulkan desktop

From the repository root in PowerShell, build the debug editor and
generate the eight projects. The generator runs editor and Play checks
and prints an **Evidence** path.

```powershell
Set-Location src
$tags = "debug,editor,filedrop,rawsrc"
go build -tags=$tags -o ../kaiju-profile2d.exe ./
$env:KAIJU_SCENE2D_EDITOR = (Resolve-Path ../kaiju-profile2d.exe).Path
$scenes = '^TestScene2D$/^(Story|Pixel|Mixed|Pan|Artwork|Puppet|Isometric|Platformer)$'
go test -tags=$tags -run $scenes -count=1 -timeout=25m -v ./integration_testing
```

Use the printed absolute path for `KAIJU_SCENE2D_BASE`. Run from the same
`src` directory. Leave the windows visible and avoid concurrent builds
or screen recorders while measuring.

```powershell
$env:KAIJU_SCENE2D_BASE = 'C:\path\to\kaijuoss\.cache\scene2d-123456'
go test -tags=$tags -run '^TestProfile2D$' -count=1 -timeout=10m -v ./integration_testing
& $env:KAIJU_SCENE2D_EDITOR -integrationtest=mixed-2d-profile
```

To run only one scene, use `-run '^TestProfile2D$/^Puppet$'`. The test
requires Vulkan timestamp support. It checks validation messages,
compares each first settled capture with its Play reference (RMS at most
0.025), checks expected visibility, streaming, contacts and reload behavior,
and logs the **Reports** directory. Exit status and JSON should both be
retained for regression tracking.

## Windows reference and budgets

The measured target is Windows amd64, GeForce RTX 4080 SUPER, Go 1.27.0,
debug editor with Vulkan validation, one 640 × 360 world view. Set the
budget only on that configuration. The test rejects an unknown budget or
a mismatched platform or GPU.

```powershell
$env:KAIJU_SCENE2D_BUDGET = "windows-rtx4080-super"
go test -tags=$tags -run '^Test(Profile2D|Scene2DBudget)$' -count=1 -timeout=10m -v ./integration_testing
Remove-Item Env:KAIJU_SCENE2D_BUDGET
```

| Metric | Regression limit |
| --- | --- |
| GPU duration p95 per pass | 0.5 ms |
| CPU command recording p95 per pass | 3 ms |
| Explicit Vulkan buffer and image allocations, process peak | 384 MiB |
| Isometric resident chunks and mesh data | 4 chunks and 64 KiB |
| Puppet deformation and Platformer contact step p95 | 0.25 ms and 0.1 ms respectively |
| New Vulkan allocations during each pan, wave or contact pass | 0 |
| New Vulkan allocations per Artwork variation switch | 8 |
| New Vulkan allocations per Mixed quality change | 6 |
| Live buffer and image bytes after the second retirement | No growth over the first retirement |

These limits allow headroom over the measured small scenes. They are
regression checks for this workload. In one run with concurrent builds,
Pan reached 8.33 ms for CPU recording p95 while GPU p95 remained below
0.1 ms. Repeat a failure under controlled load and retain both reports.

## Linux software Vulkan

The Ubuntu 24.04 WSL profile is for the Mesa CPU renderer on this test host.
Run the same desktop tests from the checkout in Linux. Enable the Khronos
validation layer before launching. Confirm the reported device string is
`llvmpipe (LLVM 20.1.2, 256 bits)`. The optional budget selects only this
device and Linux amd64.

```sh
KAIJU_SCENE2D_BUDGET=wsl-llvmpipe-20 go test -tags=debug,editor,filedrop,rawsrc -run '^Test(Profile2D|Scene2DBudget)$' -count=1 -timeout=10m -v ./integration_testing
```

The first validated eight-scene run measured a maximum pass p95 of 20.068 ms
for Vulkan execution and 1.436 ms for CPU command recording. Peak tracked
allocations were 293.08 MiB. The provisional Vulkan execution limit is
25 ms. The structural and allocation checks are the same as on Windows.
Software rendering shares CPU time with the game. Keep these observations
separate from native Linux hardware results.

## Adding a platform baseline

| Platform | Coverage |
| --- | --- |
| Windows amd64, RTX 4080 SUPER | Measured with the debug configuration above |
| Linux amd64 | Measured under WSL with Mesa llvmpipe. Native hardware remains unverified. |
| macOS ARM64 | No Apple Silicon host available for a measurement |
| Android ARM64 | No physical Android target available for a measurement |

1. Start with the budget unset. On desktop run the same generator and
   profile on the target. On Android, package the scenes in a debug
   player with the same camera path, pose seeks, physics steps and
   counters. The desktop test launches editor processes and needs a
   device-specific runner for Android.
2. Record OS, CPU, GPU, driver, build flags, resolution, quality preset,
   power mode and any pacing limit. Verify timestamp support and compare
   screenshots and visible counts with Play before accepting timings.
3. Repeat at least three times under steady load. Include a thermally
   settled run on mobile. Compare the spread of per-pass p95 values,
   allocation peaks and post-retirement bytes. Record target limits with
   enough margin for the observed variation and check them on a fresh run.
4. Add a named budget to `sceneBudgets`, matching the
   platform and hardware. Keep reports and the tested revision with the
   baseline. Treat a new render resolution, graphics device, virtualization
   layer or release build as a separate profile.

## Reference run

All eight initial captures matched Play at RMS 0.00000. The following
measurements use milliseconds. Counts in the middle columns are visible
world groups at the end of the pass. Live memory includes the renderer's
base allocation.

| Scene and pass | Batches | Instances | Bindings | GPU p50 / p95 | Record p50 / p95 | Live MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Story still | 2 | 17 | 1 | 0.068 / 0.072 | 0.263 / 0.442 | 227.2 |
| Story pan | 2 | 17 | 1 | 0.060 / 0.101 | 0.241 / 0.417 | 227.2 |
| Pixel still | 1 | 68 | 1 | 0.059 / 0.064 | 0.223 / 0.362 | 227.1 |
| Pixel pan | 1 | 68 | 1 | 0.056 / 0.093 | 0.255 / 0.497 | 227.1 |
| Mixed still | 3 | 7 | 2 | 0.067 / 0.073 | 0.698 / 2.747 | 227.4 |
| Mixed pan | 3 | 7 | 2 | 0.060 / 0.100 | 0.374 / 0.585 | 227.4 |
| Mixed performance | 3 | 7 | 2 | 0.063 / 0.068 | 0.377 / 0.519 | 226.0 |
| Mixed balanced | 3 | 7 | 2 | 0.064 / 0.069 | 0.370 / 0.652 | 227.4 |
| Pan moving | 4 | 4 | 3 | 0.067 / 0.102 | 0.333 / 0.637 | 227.2 |
| Artwork plain | 2 | 2 | 2 | 0.060 / 0.063 | 0.207 / 0.304 | 227.1 |
| Artwork dressed | 3 | 3 | 3 | 0.058 / 0.063 | 0.215 / 0.271 | 227.1 |
| Puppet wave | 3 | 3 | 2 | 0.068 / 0.074 | 0.276 / 0.425 | 243.4 |
| Isometric still | 37 | 37 | 1 | 0.059 / 0.069 | 1.004 / 1.896 | 227.2 |
| Isometric distant | 2 | 2 | 1 | 0.053 / 0.064 | 0.267 / 0.402 | 227.1 |
| Isometric return | 37 | 37 | 1 | 0.056 / 0.062 | 0.668 / 1.138 | 227.2 |
| Platformer contact | 4 | 4 | 3 | 0.060 / 0.068 | 0.260 / 0.473 | 227.2 |

- Story's largest group contained 13 instances. Pixel shared one binding
  for 68 instances. Mixed shared a group of five and retained one
  ordered sprite. All visible groups in these three scenes used
  blend-enabled pipelines. Moving the camera to x = 60 culled all
  groups in those scenes. Pan retained two of four. Returning to x = 0
  restored the original counts. No pan incurred a new allocation.
- Each Mixed preset switch made three allocations. The Artwork refresh
  used three to remove a visible layer and five to restore it. Puppet
  pose seeking took 0.0433 ms p95, and the three-body Platformer step
  with one resting contact took 0.0043 ms p95. Neither allocated new
  Vulkan memory during the measured pass.
- The seven-chunk Isometric map went from four resident chunks to one
  and back to four. Resident mesh data fell from 50,616 to 912 bytes.
  The round trip evicted five chunks and loaded five more. A single
  binding still required 37 groups around the origin, making chunk
  order and mesh count useful places to investigate CPU recording cost.
- The peak was 306.6 MiB including startup. Live buffer and image bytes
  did not grow across consecutive retirements. Mixed still recorded
  35.19 ms wall p95 under concurrent host load, which illustrates why
  GPU and recording timings alone cannot predict delivered frame rate.

A separate editor preview run of Story, Pixel and Mixed recorded maxima
of 1.202, 1.252 and 1.980 ms and preview-to-Play RMS of 0.01159, 0.00000
and 0.01088. These editor measurements include workspace rendering.
Use the same capture path for comparisons. Mixed now includes a sprite
behind its 3D primitives, unlike the initial baseline.

The separate 1280 × 720 `mixed-2d-profile` stresses transparency. With
98 sprites, one particle batch, two terrain batches and a mesh, all four
passes submitted 102 visible groups. Sharing bindings produced two
switches. Alternating bindings produced 98. GPU p95 over 32 samples each
was 0.536 ms for common bindings, 0.349 ms for reversed order, 0.347 ms
for alternating bindings and 0.338 ms after restoration. The test checks
the overlap color, terrain seams and exact restored pixels. This short
run shows the change in state switches. More samples with a controlled
warm-up would be needed to attribute a timing difference to binding reuse.

## What the counters include

- Each pass discards 16 timestamp observations and uses the next 64
  distinct completed frames. JSON durations use milliseconds and
  nearest-rank percentiles. `GPU50` and `GPU95` use Vulkan timestamps.
  `Record50`, `Record95` and `RecordMax` cover command recording.
  `Wall95` also includes inter-frame time, waits, setup, submission,
  presentation and pacing. It is reported separately because compositor
  and host load affect it.
- `EnterMS` times a synchronous transition such as loading, changing
  settings or moving the camera. Deferred uploads and streaming may run
  during settling. `Action95` times the repeating camera sync, pose
  seek or contact step with the platform high-resolution timer. These
  measurements overlap frame time.
- `WorldBatches` snapshots the final visible world groups in each pass.
  `Largest` counts instances in the largest group. `Materials` counts
  distinct material names, `Bindings` distinct binding IDs, and
  `Changes` transitions between adjacent bindings. `Transparent` counts
  blend-enabled groups and `Ordered` the explicitly ordered subset.
  These counts exclude post-processing, UI and other Vulkan commands.
- `Device` comes from `GPULogicalDevice.Allocations()` in debug builds.
  It sums explicit Vulkan buffer and image memory requests including
  staging, host-visible buffers and render targets. Peak bytes include
  startup. Interval request and free counts include the transition and
  settling frames. Driver-owned swapchain storage, dedicated ray-tracing
  arenas and actual physical residency are outside these counters.
- The test loads runtime components from the saved Stage without running
  the editor workspace or custom game host. It omits only Platformer's
  project-specific input component in memory and steps the actual 2D
  world directly at 1/60 s during the contact pass. Each scene is
  unloaded, reloaded and unloaded again. Cached textures and renderer
  resources can remain live. Zero visible groups and stable live bytes
  check this short reload path. Longer leak and gameplay tests still
  belong in [the project playtests](../examples/2d.md).
