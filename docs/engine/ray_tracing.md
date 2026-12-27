# Ray tracing and surface global illumination

Kaiju uses Vulkan ray queries or Direct3D 12 inline ray queries (DXR 1.1) for soft directional, point and spot shadows, contact shadows and ambient occlusion (AO). Reflections and diffuse global illumination (GI) can use either hardware ray pipelines or inline queries. Vulkan also supports diffuse GI through compute traversal. Games use raster lighting by default.

## Enable in a game

For diffuse bounce, open [Lighting → GI](lighting.md#global-illumination), select the game, platform or stage profile, enable GI and choose a quality. Starting from a fresh profile enables GI alone. Use [Lighting → Rays](lighting.md#rays) for shadows, AO and reflections. **Rays → Enabled** is the master switch for all these effects. Save and relaunch the game.

The editor requests device support at startup so the main stage pane can preview changes live. A game requests support when a reachable profile on its platform needs it or when its startup settings request it. Profiles for other platforms do not cause a device upgrade. Leave `KAIJU_RAY_TRACING` unset for normal profile selection.

For a code-only game, start with a preset and customize it before device creation.

```go
import (
    "kaijuengine.com/rendering"
    "kaijuengine.com/rendering/lighting"
)

func init() {
    profile, err := lighting.RayTracingPreset("advanced")
    if err != nil {
        panic(err)
    }
    settings := rendering.RayTracingProfile(profile)
    settings.IndirectSamples = 1
    settings.GIDistance = 6
    settings.MaxLights = 2
    settings.SunRadius = 0.005
    rendering.SetRayTracingDefaults(settings)
}
```

An explicit view profile, including a disabled one, overrides game defaults. A legacy profile leaves defaults intact. An environment override takes precedence over both. Changing stages or enabling a different profile in a running game requires that the device was created with ray support. Switching to raster lighting releases the ray buffers and cached structures once the in-flight frames finish.

### Short-range effects only

Call `rendering.SetRayTracingDefaults` before the engine creates a window. A game package initializer works. By the time `Launch` runs the graphics device already exists.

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

The example shows the defaults returned by the helper. Set either boolean to false to omit that effect. With this helper, clearing both booleans disables the feature. Radii and the receiver cutoff use world units. Strength is in (0, 1]. Nonpositive or nonfinite values, radii below 0.01 and strengths above 1 use the corresponding defaults. Changes apply on the next device creation.

For a launch override set `KAIJU_RAY_TRACING` before starting the game.

| Value | Result |
| --- | --- |
| Unset or empty | Use the applicable profile or game defaults |
| `0` or `off` | Force raster lighting |
| `1` or `auto` | Request contact shadows and AO at the short-range defaults |
| `contact` or `ao` | Request just that effect with defaults |
| `low`, `medium`, `high`, `advanced` | Request a production preset from the [quality table](lighting.md#rays) |
| `reflections` or `gi` | Enable just the named effect with denoising, animated geometry and foliage |

Other nonempty values disable ray tracing. On hardware with ray queries, set `KAIJU_RAY_PIPELINE=0` to force inline queries for comparison. By default a game that requests reflections or GI tries `VK_KHR_ray_tracing_pipeline` or DXR `DispatchRays` if supported. If device negotiation, shader setup or the dispatch limits rule it out, the same effects run with queries. The pipeline setting alone never enables ray tracing.

## Check the result

```go
device := host.Window.GpuInstance.PrimaryDevice()
enabled := device.LogicalDevice.RayQueriesEnabled()
stats := device.RayTracingStats()
```

`enabled` reports successful device negotiation. Read `stats` after rendering. It reports the latest recorded scene's instance count, unique bottom-level acceleration structures (BLAS), new BLAS builds, top-level builds or refits, allocated acceleration buffer bytes across all slots, output bytes and which effects were dispatched. `AnimatedInstances` and `BLASRefits` track deformation. `MaskedInstances` counts foliage placements. `MaskBytes` is the packed mask payload for one slot. `HistoryBytes` includes the raw visibility signal and both history buffers. These counters exclude driver-private allocations. Use `SetGPUTimingEnabled(true)` and `GPUTiming()` to inspect the completed `ray_build`, `ray_effects` and `ray_indirect` pass intervals. The indirect interval covers both secondary effects and their filter. `stats.DedicatedPipeline` reports actual use for this frame. `device.LogicalDevice.RayPipelineEnabled()` reports device capability after negotiation. `Materials` counts packed records, which can be shared across consecutive identical placements. `MaterialBytes` counts a slot's index table, records, joint palettes and texture atlas. `IndirectHistoryBytes` and `IndirectOutputBytes` track the separate HDR filter. The build interval includes synchronization and can be near zero on a cache hit.

On [Direct3D 12](direct3d12.md#hardware-ray-tracing), the adapter must support DXR Tier 1.1 and Shader Model 6.5. WARP and unsupported adapters retain raster lighting. Check the startup log for `Enabled DXR 1.1` and inspect the active frame statistics to confirm dispatch.

On Vulkan, an opt-in launch negotiates Vulkan 1.2 on a compatible 64-bit system with buffer device addresses, KHR acceleration structures, deferred host operations and ray queries. If hardware queries are unavailable, a GI request can use a Vulkan 1.1 compute shader and a scene hierarchy built by Kaiju. This needs a compute-capable graphics queue, at least eight storage buffers per stage and set, and sufficient storage range for the geometry and view. Other effects retain their raster paths. Set `KAIJU_GI_SOFTWARE=1` to test compute traversal on a capable Vulkan device. This override applies only to Vulkan.

Incompatible G-buffer layouts, shader failures and allocation errors can leave raster lighting in place. Check the startup log and frame statistics. With the feature off, the game avoids ray scene allocation and pipeline creation. Use `KAIJU_GPU_ID=vvvv:dddd` with the hexadecimal vendor and device IDs to select a specific desktop adapter. Confirm the selected device before comparing backend results.

### Diagnostic views

Choose **Lighting → GI → Show advanced settings** or use `render.configure` with `rayTracing.backend`. **Auto** (`auto`) prefers a dedicated pipeline. **Ray queries** (`query`) selects inline queries on capable hardware. **Ray pipeline** (`pipeline`) requests a dedicated pipeline. GI and reflections share this choice. Traced shadows and AO always use queries. A saved pipeline preference falls back to queries when necessary. A running game rejects an explicit pipeline request if the device lacks that reservation. Check `activeBackend`, `softwareGI`, `dispatched` and `fallbackReason` after rendering. Use `render.capabilities{probe=true}` headlessly to test feature negotiation without loading the stage.

For a quick comparison in the editor, use **Show** on the GI tab. These [temporary previews](lighting.md#global-illumination) reset when you change scope or leave the tab. In [automation](lighting.md#lighting-diagnostics), `rayTracing.debug` is a profile field. Restore its original value before saving.

In a headless MCP session on a saved stage, check for the `lighting` capability and use `execute` to preview a ray tracing profile. Leave `KAIJU_RAY_TRACING` unset so the profile controls the preview.

```lua
kaiju.render.configure{stage=true, rayTracing={
    enabled=true, globalIllumination=true, giQuality="medium", debug="gi"
}}
return kaiju.render.settings().effective.rayTracing
```

Use MCP `capture` with `{"target":"production","frames":8}` for the rendered image. Check `rayTracing.dispatched` and the requested effect in the capture result. If the device or scene cannot run the pass, the view can still show raster lighting. A plain `lighting` capture uses a simplified preview.

| `rayTracing.debug` | Output before camera post-processing |
| --- | --- |
| `off` | Normal composition and the profile's denoise setting |
| `shadows` | Grayscale visibility from the strongest directional, local or contact shadow at each receiver. White is unobstructed. |
| `ao` | Grayscale ambient visibility after AO strength. White is unoccluded. |
| `reflections` | Reflected light alone against black |
| `gi` | Diffuse bounce alone against black |
| `coverage` | Cyan for sampled centers, blue for reconstructed receivers, orange for receivers without spatial support and black for excluded pixels |
| `raw` | Lit scene with the ray denoisers bypassed |
| `filtered` | Lit scene with the ray denoisers enabled |

Coverage shows where the current grid can supply a diffuse estimate. A cyan center can still receive no light. Missing opaque surface data, invalid normals, fully metallic surfaces and receivers beyond the view range appear black. If a narrow surface appears orange, try a finer grid. Traced reflections or unfiltered GI use a center at every eligible raster pixel.

For another view, patch only `debug` at the same scope. Use `kaiju.render.configure{stage=true, rayTracing={debug="off"}}` to return to normal composition. Isolated views require the corresponding effect and respect `denoise`. Changing views resets ray history. Use matching camera positions and settling frames for comparisons. Camera grading and temporal AA can still affect the displayed pixels.

## Scope and tradeoffs

### Lighting

The primary game view or main editor stage pane resolves into opaque HDR color before temporal AA and post-processing. Other offscreen views and isolated UI keep raster lighting. Without nearby casters the pass is skipped. Effects fade over the last 10% of the receiver range. Dispatch replaces the corresponding screen-space contact, AO and diffuse bounce terms to avoid applying them twice.

- Set **Casts Shadows** on the lights. The first eligible directional light uses disk samples out to **Shadow reach**, then blends back to cascaded shadows near the receiver cutoff. A full directional shadow takes priority over a contact ray for the same sun. A caster beyond the ray reach may be absent from the near-field result.
- Point and spot lights trace toward their source, with softness controlled by **Light radius**. The first eligible shadow-casting lights without a raster shadow map participate, up to **Max lights**. Other lights keep their existing lighting. A zero radius needs only one ray.
- Stock PBR variants store six-bit shares of directional and local luminance in the existing G-buffer. Overlapping local lights share a visibility term weighted by their incident diffuse contribution. Colored or glossy lights can therefore lose tint accuracy. AO uses four hemisphere rays and the packed ambient share when available, otherwise an estimate of half the radiance.
- **Denoise** filters nearby samples on compatible surfaces, then reuses the previous signal. With temporal AA enabled, the visibility and indirect filters share its motion vectors and previous depth for moving opaque and masked receivers. They compensate for camera jitter, reject new placements and test each history tap for depth, normal and newly uncovered background before blending. The result stays within the range of the current neighborhood. Without temporal AA the filters use camera reprojection. Motion describes the visible receiver, so a moving shadow caster or reflected object can still change the signal independently.

Ray history advances on submission. Camera resets, view or scale changes, profile changes and skipped frames invalidate it. Call `view.ResetTemporalHistory()` on a cut. Each filter uses 20 bytes per pixel plus the 8-byte HDR resolve. With temporal upscaling, tracing and denoising run at the active raster size before reconstruction. The buffers retain full capacity across scale changes. In `RayTracingStats`, `TraceWidth` and `TraceHeight` report the active extent. `MotionReprojection` means valid history and receiver motion were available to a filter. Individual pixels can still reject history.

### Reflections and global illumination

The standalone `RayTracingPreset("advanced")` adds reflections and surface GI to Medium. A base quality change on a configured profile uses `WithBaseQuality` to preserve existing GI settings. Choose `rayTracing.giQuality` independently of `rayTracing.quality`. The default reflection reach is 12 m, with roughness up to 0.65. GI traces up to 6 m per segment. The two strengths default to 1. Control these with `ReflectionDistance`, `ReflectionStrength`, `MaxRoughness`, `GIDistance` and `GIStrength`.

The surface cache has two parts. Persistent texture-space records describe how a surface responds to light, including when it is outside the view. A visible grid holds the current frame's diffuse path estimates. New paths intersect actual scene geometry, so a light or blocker outside the image can still affect the result. Only the display filter reads previous image colors. A camera cut or a new profile discards incompatible history. No lighting bake is required.

| GI quality | Raster footprint | Fresh paths per footprint | Maximum diffuse segments |
| --- | --- | --- | --- |
| Low | 20 × 20 | 1 | 1 |
| Medium | 16 × 16 | 1 | 2 |
| High | 4 × 4 | 2, falling to 1 beyond 70% of view range | 2 |
| Ultra | 1 × 1 | 4 | 2 |
| Custom | 2 × 2 | `IndirectSamples` from 1 to 4 | 2 |

Unfiltered captures and shared reflection passes use a 1 × 1 footprint. `IndirectSamples` also controls reflections. The filter rejects cross-plane and normal discontinuities. Narrow features can miss a footprint center, and small bright sources may flicker. `SurfaceWidth` and `SurfaceHeight` report actual GI grid dimensions. `TraceWidth` and `TraceHeight` report the active raster. `SoftwareGI` identifies compute traversal.

For each diffuse segment, the solver samples disk area and azimuth separately and projects the disk onto the hemisphere. With a fixed path count, each coordinate covers evenly spaced intervals over eight frames. Filtered GI shifts the pattern for 1,024 such cycles before repeating. This changes the directions tested over time without increasing the per-frame path count. The display filter keeps a short, weighted history of colors. It does not accumulate all 8,192 frames.

For matched captures, start both runs from the same history reset and count submitted frames. Matching only the eight-frame camera jitter can leave the GI phases different. Unfiltered GI without temporal AA keeps a fixed pattern. Reflections retain their eight-phase sequence.

Diffuse-only hits use interpolated vertex normals and a repeating UV0 response tile capped at 128 texels per axis. One 32-bit word holds square-root RGB, occlusion and metallic response. Material and vertex factors remain live. Emission is evaluated separately. Shared reflections use the full bilinear material tiles and reconstructed tangent frame. Direct illumination and emission are evaluated at the hit, with visibility limited by shadow reach. Reflections retain the GGX lobe. A primary miss leaves the raster environment in place. Receiver tint uses packed reflectance when available, otherwise an estimate from HDR color.

At intermediate diffuse hits the solver limits the sum of direct light and emission before tracing the next segment. Only a final hit or a continuation that misses adds ambient light. The renderer rounds the positive half-float channels to the nearest packed HDR values with ties to even, avoiding repeated downward rounding in the history buffer.

In diffuse-only filtered views, the display filter works on a neutral matte image. It applies the primary material's color and metallic response at each final pixel, preserving fine details such as painted stripes. Medium runs spatial and temporal filtering on the visible grid before expanding it with four depth- and normal-aware taps. Other coarse presets filter a larger stencil in the display pass. History can briefly trail an abrupt lighting change. Opaque lighting resolves before transparent layers blend. Transparent geometry does not participate in secondary transport.

The [Lighting profile](lighting.md#global-illumination) stores `maxAnisotropy` and `giTargetFPS` at the top level alongside `rayTracing`. In Go these are `lighting.Profile.MaxAnisotropy` and `lighting.Profile.GITargetFPS`. A zero value selects the default for either field. On Vulkan and D3D12 the filtering limit affects mipmapped linear scene textures independently of GI quality. Desktop launches can also cap filtering with `KAIJU_MAX_ANISOTROPY` set to `1` (trilinear), `2`, `4`, `8` or `16`. The strictest device, process and profile limit applies. The FPS target only sets the reference budget in the editor.

Use the engine upgrade workflow to refresh stock shaders before rebuilding an older project. Rebuild or resave existing Material Studio graphs to generate hit metadata.

### Geometry

- Solid stock Basic and PBR meshes, rigid transforms and static placements contribute, including nearby off-camera geometry. Static fields use the camera's radial detail bands. Virtual meshes use the pinned root geometry, so finer streamed details can differ. `SkipShadows` controls the raster cascades.
- New Stage primitives use opaque PBR. To check shadows, place a cube on a plane near the camera and add a directional light with **Casts Shadows** enabled. Existing primitives with Basic still follow the traced sun within range and use their usual fill elsewhere. Reflections and GI treat Basic as nonmetallic with roughness 0.5. Use PBR for direct point and spot lighting or adjustable surface factors.
- Placements share a bottom-level structure per immutable mesh and opacity class. Rigid motion updates the top-level structure. **Animated meshes** also enables dynamic vertex buffers and skinned PBR casters. GPU skinning uses the captured world-space joint palette. Each in-flight slot can refit its own deformed geometry without modifying a previous pose.
- **Foliage** includes rigid and static `pbr_masked` triangles within a camera-centered box of up to 12 m per axis in each direction. The shader interpolates UV0 at the candidate hit and tests the nearest repeating base-level RGBA8 alpha bit at 0.5. This assumes white vertex and material alpha. Mip filtering, compressed alpha, skinned cutouts, transparency and custom shader displacement are outside this approximation. Only nearby mesh and texture combinations enter the mask buffer.
- Larger view and shadow distances increase capture, memory and build costs. Camera cuts and new geometry can take considerably longer than a settled frame.

### Camera cuts

After a mesh leaves the view, its bottom-level acceleration structure (BLAS) stays active until the last frame that references it passes its fence. Kaiju then caches immutable structures for up to 300 ray scene updates. Returning to a location can reuse its BLAS immediately. The renderer still updates the top-level instance structure for the current view. A camera cut should reset temporal history as usual.

The idle cache keeps weak references to meshes and checks mesh identity, buffer handles, geometry revision and opacity class. A change of position or material tint can reuse a BLAS. Vertex edits, mesh replacement and changes between opaque and masked geometry require a matching structure. Animated and mutable meshes continue to use per-slot refits.

Idle storage is capped at the smaller of 256 MiB and 1/48 of the largest device-local heap. The entry count is capped at 512 or one eighth of the device allocation limit, whichever is smaller. The oldest retired entries leave first. If a required ray buffer allocation runs out of memory, the renderer releases idle structures and retries.

On supported devices the renderer queries compact sizes for up to 512 static BLAS per submission. It reads the results after the existing frame fence without an additional wait. Once the last active reference retires, a frame with no BLAS builds or refits can attempt up to 12 compact copies with at most 8 MiB of destination storage. Missing commands, unavailable results, oversized copies and allocation failures leave the original geometry usable. A returning camera can use the compact address on the next submission. The old allocation remains alive until the copy fence passes.

After two consecutive visits with no ray instances, a frame slot releases its top-level structure. For a TLAS of at least 8 MiB the slot releases its instance and scratch buffers on the first empty visit. Smaller slots release all three allocations together on the second visit. A quick return between visits to a large slot reuses the TLAS storage and reacquires the build buffers. An empty visit clears the previous instance list, so this return always builds a fresh TLAS from the cached mesh addresses. The CPU keeps capacity for repacking.

Once the owning GPU fence passes, the render thread can hand those allocations, completed copy sources and any remaining mesh upload and scratch buffers from an empty slot to a background worker for destruction. Only the render thread changes scene ownership, records copies and publishes new addresses. A camera return never needs to wait for the worker to prepare geometry.

The worker starts on the first eligible release. It accepts up to 32 queued allocations with a 64 MiB limit across queued and in-progress frees. Larger releases and overflow run synchronously. The render thread signals the batch after the presentation call returns. Starting frees earlier can stall recording or presentation on the driver. If the previous batch is still busy when recording starts, the renderer defers optional compaction. It skips a large batch on the first empty visit to a slot. When the slot's top-level structure alone occupies at least the 8 MiB copy budget, the renderer defers copies on both the grace visit and the release visit. The original mesh structures stay available for immediate reuse. Under allocation pressure, required allocations can drain pending frees and retry before evicting reusable geometry. Device teardown joins the worker before releasing the Vulkan device. Raster-only launches skip the compaction entry points, queries, worker and maintenance.

`RayTracingStats.WarmHits` counts restored structures and `BLASCompactions` counts copies recorded this frame. `AccelerationBytes` includes the idle cache (`WarmBytes`), temporary storage awaiting copy fences (`CompactionBytes`) and detached storage awaiting driver release (`RetirementBytes`). Lua exposes these counters as `rayTracing.warmHits`, `blasCompactions`, `accelerationBytes`, `warmBytes`, `compactionBytes` and `retirementBytes` in the render profile.

For newly visible geometry, the renderer builds up to 32 independent static BLAS per Vulkan call. Each batch uses separate aligned regions of shared input and scratch buffers, with up to 8 MiB per buffer or the largest single mesh's requirement. The renderer can fall back to smaller groups if the preferred allocations fail. A new area with many distinct meshes can still take longer than a return to a cached view. Raster-only launches never create the cache or the batch buffers.

## First motion and streaming diagnostics

The first Vulkan top-level build also performs one in-place update with the same inputs. Some drivers spend substantial CPU time recording the first update. Paying this once during scene initialization avoids introducing that cost on the first rigid motion. It can increase first-frame latency. The two operations share the scratch allocation behind a build-to-build barrier. Expect two TLAS operations on this first frame, zero on unchanged frames with a valid slot and one on a normal refit. The profiled CPU field `TLASRecord` is included in `Record`. Use the separate GPU build timestamp to check execution cost.

On Direct3D 12, use `Fence` and `Present` to distinguish waiting from CPU setup and submission work. The device owns one auto-reset event. A slot waiting for a submission registers the event once and checks the completed serial after each wake or 16 ms timeout. A stale wake or elapsed interval alone cannot authorize buffer reuse. Completion can still take longer if the GPU or driver has outstanding work.

The virtual geometry streamer can reject an archived page whose decoded payload would exceed the remaining frame or residency budget before fetching it. It still considers smaller pages and validates the decoded size. The renderer reuses its own CPU decode storage after each synchronous upload. Neither the residency limit nor the copy budget changes.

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
$env:KAIJU_RAY_TRACING = ""
.\kaijuengine.com.exe -integrationtest=lighting-workspace
.\kaijuengine.com.exe -integrationtest=ray-basic
.\kaijuengine.com.exe -integrationtest=ray-profile
.\kaijuengine.com.exe -integrationtest=ray-bounce
$env:KAIJU_GI_SOFTWARE = "1"
.\kaijuengine.com.exe -integrationtest=ray-bounce
Remove-Item Env:KAIJU_GI_SOFTWARE
$env:KAIJU_RAY_TRACING = "0"
.\kaijuengine.com.exe -integrationtest=ray-profile
$env:KAIJU_RAY_TRACING = "medium"
.\kaijuengine.com.exe -integrationtest=ray-local
.\kaijuengine.com.exe -integrationtest=ray-foliage
.\kaijuengine.com.exe -integrationtest=ray-motion
.\kaijuengine.com.exe -integrationtest=ray-motion-animated
foreach ($pipeline in "0", "1") {
    $env:KAIJU_RAY_PIPELINE = $pipeline
    $env:KAIJU_RAY_TRACING = "advanced"
    .\kaijuengine.com.exe -integrationtest=ray-denoise-motion
    if ($LASTEXITCODE) { throw "Ray denoising motion check failed" }
    foreach ($effect in "reflections", "gi") {
        $env:KAIJU_RAY_TRACING = $effect
        .\kaijuengine.com.exe -integrationtest=ray-indirect
        if ($LASTEXITCODE) { throw "Indirect lighting check failed" }
    }
}
$env:KAIJU_RAY_TRACING = "contact"
.\kaijuengine.com.exe -integrationtest=ray-motion
$env:KAIJU_RAY_TRACING = "ao"
.\kaijuengine.com.exe -integrationtest=ray-motion
```

The profile test switches between raster, Advanced and Medium stages with platform-specific overrides. The indirect test moves red and green emissive cards behind the camera and checks the receiver before, during and after each hit. The workspace test exercises the saved profile in the editor pane. The motion tests disable raster shadow casting, measure the stationary wall before and after rigid motion and check that a cutout lets light through. The animated test also checks the receiver after deforming a skinned caster. The enabled tests require a supported adapter.

Run the forced software check on Vulkan. The bounce test uses an off-camera light, receiver stripe, moving shutter, painted wall and transparent pane to check color, response time and coverage. Hardware paths also test reflections in the same view.

For [Jungle Ruins](jungle_ruins_gpu_profile.md), run the same executable with each mode and a distinct output directory. Compare disabled launches against a pre-change executable with `junglecheck`. Keep validation and image capture separate from timing runs.

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:GOMAXPROCS = "24"
$env:KAIJU_JUNGLE_RESOLUTION = "1920x1080"
$env:KAIJU_HIZ_CURRENT = "adaptive"
$env:KAIJU_GPU_STATS = "0"
$env:KAIJU_JUNGLE_REQUIRE_ZERO = "1"
$env:KAIJU_VULKAN_VALIDATION = "0"
foreach ($mode in "0", "medium", "queries", "pipeline") {
    $env:KAIJU_RAY_PIPELINE = if ($mode -eq "queries") {"0"} else {"1"}
    $env:KAIJU_RAY_TRACING = if ($mode -in "queries", "pipeline") {"advanced"} else {$mode}
    $env:KAIJU_JUNGLE_OUTPUT = "$PWD\.cache\jungle-rays\$mode"
    .\kaijuengine.com.exe -integrationtest=jungle-traversal
    if ($LASTEXITCODE) { throw "Traversal failed" }
    $report = Get-Content -Raw "$env:KAIJU_JUNGLE_OUTPUT\traversal-report.json" | ConvertFrom-Json
    $active = @($report.Frames | Where-Object { $_.RayTracing.Dispatched })
    if (!$report.Complete -or ($mode -ne "0") -ne ($active.Count -gt 0)) { throw "Unexpected ray coverage" }
    if ($active.Count) { $active.GPU | Measure-Object RayEffectsMS, RayBuildMS, RayIndirectMS -Average -Maximum }
}
```

Check the four completed reports from the repository root. The Advanced report test requires actual dedicated pipeline support. Omit both Advanced report variables on a query-only device. It checks the disabled path, ray coverage, history and output sizes, foliage, aerial fallback, camera return and idle allocations.

```powershell
$env:KAIJU_JUNGLE_RASTER_RUN = "$PWD\.cache\jungle-rays\0"
$env:KAIJU_JUNGLE_MEDIUM_RUN = "$PWD\.cache\jungle-rays\medium"
$env:KAIJU_JUNGLE_QUERY_RUN = "$PWD\.cache\jungle-rays\queries"
$env:KAIJU_JUNGLE_PIPELINE_RUN = "$PWD\.cache\jungle-rays\pipeline"
Set-Location src
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run "TestJungle(Ray|Advanced)Reports" -count=1 -v
```

To check cuts, save two unpaced Advanced traversals using the same GPU and backend. Use the previous build without caching for the baseline. From `src`, point `KAIJU_JUNGLE_CUT_BASELINE` and `KAIJU_JUNGLE_CUT_RUN` at their respective report directories and run the following commands.

```powershell
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run '^TestJungleRayCutReports$' -count=1 -v
go run ./tools/jungle/cmd/junglecheck -baseline $env:KAIJU_JUNGLE_CUT_BASELINE -candidate $env:KAIJU_JUNGLE_CUT_RUN -require-zero
```

The replay test checks scene coverage, lighting, build counts, idle allocations and reuse on return. It expects enough cache capacity to retain at least half the opening structures. It reports build and frame intervals separately because GPU timestamps include synchronization and wall time also depends on CPU load.

To test idle memory, compare two runs with caching enabled, using the same Medium or Advanced profile on a device with useful compaction and enough cache capacity for the full return. Use commit `767ccad21` as the baseline. Set the two variables below to directories containing traversal reports. Run from `src`.

```powershell
$env:KAIJU_JUNGLE_MEMORY_BASELINE = "$PWD\..\.cache\jungle-rays\before"
$env:KAIJU_JUNGLE_MEMORY_RUN = "$PWD\..\.cache\jungle-rays\after"
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run '^TestJungleRayMemoryReports$' -count=1 -v
go run ./tools/jungle/cmd/junglecheck -baseline $env:KAIJU_JUNGLE_MEMORY_BASELINE -candidate $env:KAIJU_JUNGLE_MEMORY_RUN -require-zero
```

For CPU recording comparisons, use `76976b2a1` as the control for peak recording time or `f882841be` for the original synchronous cleanup. Compare matched pairs with the same backend and preset. The replay checks that compaction still finishes, the settled footprint stays within the control, camera cuts keep their cache hits and no pose adds a mesh build or refit. It also accepts two disabled runs and checks for unexpected ray work. Compare timing distributions across multiple launches.

Set `KAIJU_JUNGLE_RECORD_TARGET_MS=6` to require every candidate aerial pose (96–135) to record in strictly less than 6 ms. The check includes the initial cut and compares unrounded CPU recording times. The log also identifies the slowest frame during or immediately after compaction or retirement and lists fence, submission, presentation and wall times. Leave the variable unset for diagnostic runs.

```powershell
$env:KAIJU_JUNGLE_RECORD_BASELINE = "$PWD\..\.cache\jungle-rays\before"
$env:KAIJU_JUNGLE_RECORD_RUN = "$PWD\..\.cache\jungle-rays\after"
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run '^TestJungleRayRecordingReports$' -count=1 -v
go run ./tools/jungle/cmd/junglecheck -baseline $env:KAIJU_JUNGLE_RECORD_BASELINE -candidate $env:KAIJU_JUNGLE_RECORD_RUN -require-zero
```

For a repeated 6 ms check, use `c2623b5e9` as the control and supply two or more independent candidate launches. The series fails on any aerial frame at or above 6 ms. It also checks memory and reuse on every launch and rejects repeated copies of a timing log.

```powershell
$runs = "$PWD\..\.cache\jungle-rays"
$env:KAIJU_JUNGLE_RECORD_SERIES = @("$runs\before", "$runs\after1", "$runs\after2", "$runs\after3") -join [IO.Path]::PathSeparator
go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run '^TestJungleRayRecordingSeries$' -count=1 -v
```

## Splitting large TLAS releases

During the Jungle Ruins aerial cut, the control handed the driver about 27.11 MiB per slot at once. Instrumented runs showed individual memory frees lasting over 9 ms and overlapping command recording on the next frame. The split release hands off about 11.72 MiB of build buffers on the first empty visit and 15.39 MiB of TLAS storage on the second. Both batches use the existing worker after presentation. This adds no new waits, timing boundaries or work to the raster path.

The control was `c2623b5e9`. The 1920 × 1080 tests used an RTX 4080 SUPER, 24 Go workers, adaptive Hi-Z, temporal AA, 180 warmup frames, 360 idle frames and 144 moving poses. Validation, pacing and extra moving captures were off. The CPU recording target covers poses 96–135, including the initial cut. Other legs include active geometry builds and can exceed 6 ms.

| Advanced with dedicated pipeline | Control | Split release |
|---|---:|---:|
| Launches | 3 | 5 |
| Aerial frames at or above 6 ms | 2 of 120 | 0 of 200 |
| Worst recording across all aerial frames | 7.294 ms | 5.174 ms |
| Median per-run recording peak | 6.521 ms | 4.881 ms |
| Median recording at pose 100 | 6.521 ms | 1.647 ms |
| Median aerial wall time p95 | 8.692 ms | 8.282 ms |
| Median per-run aerial wall peak | 10.534 ms | 10.568 ms |
| Median GPU acceleration time on return | 0.656 ms | 0.657 ms |
| Settled acceleration storage at poses 116–135 | 89.667 MiB | 89.667 MiB |

The five recording peaks were 5.1483, 4.8809, 4.5101, 4.7357 and 5.1737 ms. A Medium pair went from 6.0122 to 4.6549 ms and an Advanced compute-query run peaked at 5.2998 ms. Each traced run built 59 BLAS, compacted 217 and reused all 158 meshes on return at pose 136 with no rebuilds. Transient storage varies with driver completion. The median Advanced peak was 350.07 MiB on the control and 351.60 MiB with the split. Settled storage counts queued frees and excludes driver-private memory.

All 13 timed launches recorded zero idle Go allocations and collections. The disabled pair reported no ray scene or ray GPU work. The compiled frame capture, compositing and presentation functions matched after normalizing relocation addresses.

All 42 paired 1080p checkpoints and all 150 moving and still comparisons with Vulkan validation at 1280 × 720 passed. Maximum RGB RMSE was 0.327 on the 0–255 scale. The Vulkan tests on NVIDIA and AMD also checked a return between releases, including reuse of the original TLAS storage and recreation of both build buffers.

## Lighting diagnostics benchmark

Set `KAIJU_JUNGLE_DIAGNOSTICS=1` before the traversal to export `render-diagnostics.json` using the same per-frame report as MCP. The traversal reuses its existing captures and computes the report after the measured window. From `src`, set `KAIJU_JUNGLE_DIAGNOSTICS_RUN` to the completed run directory and run `go test -tags="debug,editor,filedrop,rawsrc" ./integration_testing -run '^TestJungleRenderDiagnostics$' -count=1` to compare each sample and the summaries with the traversal log.

These are medians across three launches per build and mode against commit `046f28dd0`. Each 1920 × 1080 run on an RTX 4080 SUPER used 24 Go workers, adaptive Hi-Z, temporal AA, 180 warmup frames, 360 idle frames and 144 timed poses. Validation and additional moving readbacks were off during timing.

| Mode | Build | CPU recording p50, ms | GPU p50, ms | GPU p95, ms | FPS |
|---|---|---:|---:|---:|---:|
| Disabled | Control | 3.108 | 8.394 | 16.885 | 106.47 |
| Disabled | Diagnostics | 3.045 | 8.343 | 16.886 | 108.27 |
| Advanced | Control | 6.185 | 13.080 | 24.233 | 70.55 |
| Advanced | Diagnostics | 6.284 | 13.004 | 24.046 | 70.70 |

Disabled runs reported zero ray passes, acceleration bytes and idle allocations. Advanced restored 158 cached structures at the return cut in every run. Mean acceleration storage at poses 116–135 stayed at 89.667 MiB. Aerial recording peaks varied from 4.91 to 6.68 ms with diagnostics and 6.00 to 7.18 ms on the control. A separate 1280 × 720 Advanced query run with validation passed all 144 moving and six still comparisons with maximum RGB RMSE 0.311 on the 0–255 scale.

## Recording peaks during idle compaction

The control for this comparison is `76976b2a1`, which already freed acceleration storage after presentation. The test used Jungle Ruins at 1920 × 1080 on the Ryzen 9 7900X and RTX 4080 SUPER with adaptive Hi-Z, temporal AA, 180 warmup frames and 360 idle frames. Timing runs used cached textures and disabled validation. Advanced used the dedicated ray pipeline. The figures below are medians of three launches per build. Each launch measures all 40 aerial poses, including the cut at pose 96.

| Advanced metric | Control | Deferred compaction |
| --- | ---: | ---: |
| Peak CPU recording | 8.87 ms | 5.29 ms |
| CPU recording p95 | 5.76 ms | 4.25 ms |
| Mean CPU recording | 2.49 ms | 2.38 ms |
| Worst aerial wall time | 10.36 ms | 10.41 ms |
| Aerial wall time p95 | 9.54 ms | 8.60 ms |
| GPU acceleration on return | 0.655 ms | 0.652 ms |
| Peak acceleration storage | 351.85 MiB | 351.72 MiB |
| Mean acceleration storage at poses 116–135 | 89.67 MiB | 89.67 MiB |

The optimized recording peaks were 5.1634, 6.1584 and 5.2904 ms. The strict 6 ms check failed at pose 100 in the second run. Across the three launches, frames at or above 6 ms fell from six to one out of 120. The peak at pose 100 came with no copies recorded and 33.56 MiB still awaiting release. Starting large releases before the usual grace period ended or waiting for compaction to finish produced higher peaks in exploratory runs. Deferring compaction alone, with the final upload buffers still released inline, peaked at 5.33, 5.92 and 9.55 ms.

Every Advanced run recorded 217 copies and built 59 mesh structures. Settled storage includes outstanding frees and excludes driver-private memory. The optimized runs reached 94,022,144 bytes by poses 113–114, compared with 109–112 in the controls. At pose 136, all 158 meshes returned without a rebuild. One optimized return took 30.01 ms wall time, including 19.03 ms of CPU recording and 0.652 ms of GPU acceleration work. The median return wall time rose from 20.63 to 22.30 ms. Across all poses the worst wall time moved from 44.39 to 44.09 ms. The 6 ms target applies only to the aerial leg.

One Medium pair reduced the recording peak from 6.85 to 4.92 ms, with peak aerial wall time rising from 9.55 to 11.20 ms. One Advanced run using compute ray queries peaked at 5.46 ms. Both retained the same settled geometry and all 158 warm hits.

The three raster-only launches per build had no ray scene or ray GPU intervals. Median GPU time moved from 8.58 to 8.71 ms, median wall time from 8.50 to 8.36 ms and throughput from 105.88 to 104.66 FPS. The compiled frame capture, compositing and presentation functions matched after normalizing relocation addresses. The changes run only inside the ray acceleration builder. All 15 timed launches recorded zero Go heap allocations and collections during the idle sample.

All 42 paired 1080p checkpoints and 150 moving and still comparisons at 720p passed. The largest RGB RMSE was 0.285 on the 0–255 scale. The 720p captures used Vulkan validation. Synchronization validation on NVIDIA and AMD and the Go race tests passed.

## CPU recording results

These Jungle Ruins runs compare against `f882841be`, which already compacted idle geometry. The system used a Ryzen 9 7900X, RTX 4080 SUPER, 24 logical processors and Go 1.27.0. Each unpaced launch at 1920 × 1080 used cached textures, adaptive Hi-Z, temporal AA, 180 warmup frames, a 360-frame idle sample and 144 camera poses. Validation was off during timing. The table shows the median of three launch results per build for Advanced using the dedicated ray pipeline. The aerial view spans poses 96–135.

| Advanced metric | Before | After |
| --- | ---: | ---: |
| Peak aerial CPU recording | 12.68 ms | 7.43 ms |
| Aerial CPU recording p95 | 6.23 ms | 5.27 ms |
| Mean aerial CPU recording | 2.93 ms | 2.46 ms |
| Worst aerial frame wall time | 14.86 ms | 10.17 ms |
| Aerial frame wall time p95 | 9.34 ms | 9.72 ms |
| Mean aerial frame wall time | 6.28 ms | 6.31 ms |
| GPU acceleration on return, pose 136 | 0.656 ms | 0.656 ms |
| Worst GPU acceleration interval | 8.72 ms | 8.50 ms |
| Peak acceleration storage | 351.91 MiB | 351.90 MiB |
| Mean acceleration storage at poses 116–135 | 89.67 MiB | 89.67 MiB |
| Traversal FPS | 69.11 | 69.10 |

The largest CPU recording interval fell 41.4% and the worst aerial wall interval fell 31.5%. The mean wall interval and throughput changed little. Every Advanced run built 59 mesh structures, recorded 217 compact copies and restored all 158 meshes on return with no rebuilds. The optimized runs settled by poses 111–113, compared with 108–109 in the control. A single Medium pair reduced peak aerial recording from 12.62 to 8.41 ms and worst aerial wall time from 15.07 to 10.57 ms, with the same 89.67 MiB settled footprint. Memory figures include queued frees and exclude driver-private allocations, CPU bookkeeping and lighting buffers.

An instrumented control measured 9.09 ms releasing a slot's top-level structure and buffers on the slowest cleanup frame, versus 1.02 ms preparing and recording copies. Starting the worker immediately still stalled recording. Starting it between queue submission and presentation moved the delay into presentation, which peaked at 11.06 ms across three Advanced launches. Starting it after presentation kept the median of those peaks at 0.21 ms. Some exploratory launches overlapped compilation. Treat the measurements as specific to this driver and workload.

With tracing disabled the existing ray-renderer check moved past presentation. The raster path performs no extra check and never creates the worker. Over three launches per build, median GPU time moved from 8.67 to 8.63 ms, GPU p95 from 17.03 to 17.14 ms and median wall time from 8.51 to 8.52 ms. The 432 optimized poses reported no ray scene or ray intervals. All 14 paired timing reports recorded zero idle Go allocations and collections. An additional 1080p Advanced run with compute ray queries restored 158 meshes with a 0.656 ms return interval and settled at 89.67 MiB.

All 42 paired 1080p checkpoints and 150 moving and still comparisons at 720p passed. The largest RGB RMSE was 0.316 on the 0–255 scale. The 720p runs used Vulkan validation. NVIDIA and AMD driver tests covered teardown with pending retirements. The targeted Go race tests passed. Two CPU benchmark runs measured 0.94–0.95 µs for queuing and draining a synthetic 12-item batch with zero Go allocations per operation. This microbenchmark excludes native destruction time.

## Idle memory results

The control was the camera-cut cache at `767ccad21`. Both builds ran the same Jungle Ruins traversal on a Ryzen 9 7900X and RTX 4080 SUPER with Go 1.27.0, 24 logical processors, cached textures, adaptive Hi-Z, temporal AA and validation off. Each 1920 × 1080 launch had 180 warmup frames, 360 idle frames and 144 unpaced poses. The table shows medians of three launches per build for Advanced with the dedicated pipeline. Memory covers measured acceleration allocations, including pending releases. It excludes lighting buffers and driver-private storage.

| Advanced metric | Before | After |
| --- | ---: | ---: |
| Idle mesh structures at pose 135 | 223.61 MiB | 89.67 MiB |
| Mean acceleration storage at poses 116–135 | 304.95 MiB | 89.67 MiB |
| Peak acceleration storage over the route | 348.35 MiB | 350.12 MiB |
| Mesh builds over the route | 59 | 59 |
| Mesh structures restored at pose 136 | 158 of 158 | 158 of 158 |
| GPU acceleration interval at pose 136 | 0.653 ms | 0.648 ms |
| Full GPU frame at pose 136 | 21.01 ms | 21.60 ms |
| Worst GPU acceleration interval, pose 32 | 8.26 ms | 8.86 ms |
| Total GPU acceleration time | 45.74 ms | 45.64 ms |
| Median GPU frame | 13.32 ms | 13.06 ms |
| Traversal FPS | 70.09 | 69.90 |

Settled acceleration storage fell by 215.28 MiB (70.6%). Each optimized run recorded 217 compact copies over the route. All copies retired by pose 116 and no mesh needed rebuilding on return. Both allocations briefly coexist during each copy. The median of the largest CPU recording times during the aerial leg rose from 5.31 to 11.21 ms, and the largest aerial wall interval rose from 9.00 to 13.37 ms. The median GPU acceleration peak during this leg was 0.036 ms. A single Medium pair dropped from 301.03 to 89.67 MiB with all 158 meshes restored and a return acceleration interval of 0.62 versus 0.61 ms.

With tracing disabled, three launches per build had median GPU frame times of 8.52 and 8.45 ms, GPU p95 of 17.01 and 17.10 ms and throughput of 105.58 and 107.58 FPS. All 432 optimized poses had no ray scene and zero ray intervals. The three compiled frame functions gating ray work matched apart from relocated addresses. Small timing changes vary with system load. Some launches overlapped compilation or testing during setup. Two optimized repetitions and the Medium run preceded a reporting correction for allocation-pressure eviction.

All 14 timed reports passed the zero-allocation check with zero collections. One earlier Advanced attempt stopped before traversal when the process allocated 16 bytes during the idle sample. The cause was not isolated. Repetitions passed with the same strict check.

All 42 paired 1080p checkpoints passed. A separate 1080p Advanced run using compute ray queries also settled at 89.67 MiB and restored all 158 meshes. With validation enabled, 144 moving and six still 720p comparisons passed on that backend. The largest RGB RMSE across both resolutions was 0.258 on the 0–255 scale. Vulkan driver tests on the RTX 4080 SUPER and AMD Radeon Graphics covered compaction, returns before the copy slot was reclaimed, interrupted batches and teardown. Cache capacity still limits reuse on smaller devices.

## Camera cut results

The control was Phase 4 commit `04abd981a`. Each build traversed the same Jungle Ruins route at 1920 × 1080 on a Ryzen 9 7900X and RTX 4080 SUPER, with 24 logical processors, adaptive Hi-Z, temporal AA and validation off. Each launch recorded 360 idle frames after 180 warmup frames and visited all 144 camera poses. Advanced used the dedicated pipeline. The first two optimized Advanced launches and the Medium launch used an earlier 320 MiB ceiling. The final ceiling is 256 MiB. Idle storage peaked at 223.61 MiB, below both ceilings, and the final Advanced run reproduced the same build counts.

The table shows median GPU build intervals across three Advanced launches per build. All three pairs produced the same counts. The opening view was already resident at the start of timing.

| Camera cut | Original builds | Optimized builds | Restored | Original ms | Optimized ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Canopy, pose 32 | 46 | 46 | 0 | 12.79 | 8.46 |
| Foliage, pose 72 | 68 | 6 | 62 | 13.59 | 1.97 |
| Return, pose 136 | 158 | 0 | 158 | 34.26 | 0.74 |

Across the route, mesh builds fell from 319 to 59 and total GPU build time fell from 107.58 to 46.72 ms. The median of each run's worst build fell 75.3%, from 34.26 to 8.46 ms. Peak total GPU frame time fell from 55.34 to 28.37 ms. On the return frame GPU time fell from 55.34 to 21.28 ms, including tracing and raster work. Typical GPU frame times stayed close at 13.53 and 13.54 ms. GPU p95 rose from 25.37 to 26.13 ms. One additional Medium pair reduced return builds from 158 to zero and the return interval from 34.84 to 0.65 ms.

The main tradeoff is idle memory. By pose 135 the renderer held 223.61 MiB of reusable geometry in addition to the other acceleration allocations. Over the full Advanced route, peak measured acceleration storage went from 346.32 to 348.35 MiB. The cache shares structures with the active scene as they move in and out of use. The figures exclude driver-private memory.

Over five launches per build with tracing disabled, median GPU frame time changed from 8.60 to 8.56 ms, GPU p95 from 17.23 to 17.60 ms and throughput from 104.04 to 105.04 FPS. CPU load varied widely. Some early launches overlapped compilation or tests. The final two disabled pairs ran in opposite orders without other builds or tests. Treat the small differences in medians as run variation. The three compiled frame functions that gate ray work had the same instruction sequences apart from relocated addresses. No optimized disabled pose reported a ray scene or any ray intervals. All 18 timing runs recorded zero idle Go allocations and collections.

All 54 paired 1080p checkpoint comparisons passed against Phase 4 across Advanced, Medium and disabled launches. A separate validation run using compute ray queries at 1280 × 720 passed all 144 moving and six still comparisons. The maximum RGB RMSE was 0.325 or less on the 0–255 scale. Vulkan driver tests on the RTX 4080 SUPER and AMD Radeon Graphics exercised a full batch with a partial tail, both opacity classes, reuse after all slots retired, vertex edits and teardown.

## Advanced rendering results

The Windows benchmarks used a Ryzen 9 7900X, RTX 4080 SUPER, 24 logical processors, Go 1.27.0 and the same build tags as the production lighting measurements. Each 1920 × 1080 launch used cached textures, adaptive Hi-Z, temporal AA, 180 warmup frames, 360 idle frames and 144 unpaced camera poses. Validation was off during timing. Results show the median of the per-launch metrics. FPS includes the cuts. The last column averages the indirect interval over the 104 poses with nearby geometry before taking the median across launches.

| Build and setting | Runs | GPU p50 ms | GPU p95 ms | FPS | Idle p50 ms | Indirect ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original engine `a7c45ce5f` | 5 | 8.535 | 17.772 | 104.68 | 7.744 | 0 |
| Phase 3 `60a75263e`, disabled | 3 | 8.663 | 17.034 | 101.50 | 7.759 | 0 |
| Phase 4, disabled | 5 | 8.564 | 17.334 | 103.18 | 7.742 | 0 |
| Medium | 1 | 11.910 | 20.544 | 72.13 | 9.018 | 0 |
| Reflections only, queries | 1 | 10.467 | 18.872 | 79.76 | 8.402 | 1.015 |
| GI only, queries | 1 | 11.352 | 20.769 | 72.72 | 9.301 | 2.479 |
| Advanced, queries | 3 | 13.386 | 27.273 | 64.61 | 9.902 | 2.896 |
| Advanced, dedicated pipeline | 3 | 13.516 | 24.730 | 65.60 | 10.027 | 2.543 |

All 22 timed launches recorded zero Go heap allocations, bytes allocated and collections during idle. With ray tracing disabled, all 720 poses across five launches had no ray scene or ray GPU intervals. The disabled median GPU time was within 0.03 ms of the original engine. Median throughput was 1.4% lower than the original and 1.7% higher than Phase 3. Disabled throughput ranged from 80.86 to 107.06 FPS, compared with 102.14 to 105.03 FPS on the original engine. The slowest disabled launch averaged 7.50 ms of CPU recording and 9.37 ms on the GPU. That outlier is included. These measurements show no consistent GPU penalty. They cannot rule out a small CPU cost. All 48 paired 1080p checkpoint comparisons with the original engine and Phase 3 passed, with maximum RGB RMSE 0.281 or less.

The dedicated pipeline reduced the mean indirect interval by 12.2% on this adapter and lowered the GPU p95. The whole-frame GPU median was slightly higher. Choose the backend using measurements on the target hardware. Both paths traced 104 poses and skipped all 40 aerial poses. All 18 paired checkpoint comparisons between backends passed with maximum RGB RMSE 0.247 or less.

Advanced reached 86,360 instances including 44,864 masked placements. The opening pose needed 158 packed material records. Peak material data was 3.91 MiB per slot, in addition to the existing mask payload. Peak sampled acceleration storage was 346.3 MiB. The indirect pass added 39.6 MiB of filter storage and 15.8 MiB of output. These values exclude driver-private memory. The most expensive build interval was 33.93 ms when the camera returned from the aerial view at pose 136.

A separate 1080p validation traversal selected the dedicated pipeline automatically and recovered the opening image with RGB RMSE 0.038 on the 0–255 scale. The disabled 720p validation run passed all 144 moving and six still comparisons against the original renderer. Maximum RGB RMSE was 0.354, with at most 47 of 921,600 pixels per frame differing by more than eight levels in any channel.

## Production lighting results

The 1920 × 1080 Jungle Ruins traversal used the same Ryzen 9 7900X, RTX 4080 SUPER and Go 1.27.0 as the earlier measurements below. All builds used debug, editor, filedrop and rawsrc tags. Phase 3 and the previous commit were built with CGO disabled. Each launch used the same cooked textures, 24 logical processors, adaptive Hi-Z, temporal AA and no pacing or validation. Each warmed up for 180 frames, recorded 360 idle frames and visited 144 poses. GPU and wall times overlap.

The first four rows show the median of three launches for each metric. Low and High are single runs. FPS is 144 divided by traversal time in seconds, including camera cuts.

| Build and setting | GPU p50 ms | GPU p95 ms | Wall p50 ms | Wall p95 ms | FPS | Idle p50 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original engine `a7c45ce5f` | 8.803 | 17.370 | 8.598 | 18.266 | 102.75 | 7.741 |
| Phases 1–2 `34a9d2979`, disabled | 8.679 | 17.248 | 8.554 | 17.776 | 103.91 | 7.749 |
| Phase 3, disabled | 8.508 | 17.269 | 8.552 | 17.361 | 103.32 | 7.373 |
| Phase 3, Medium | 11.832 | 20.481 | 13.383 | 24.773 | 72.45 | 8.914 |
| Phase 3, Low | 10.147 | 18.461 | 10.388 | 20.397 | 91.62 | 8.270 |
| Phase 3, High | 13.170 | 22.994 | 20.821 | 31.947 | 51.71 | 11.959 |

All 14 idle windows recorded zero Go heap allocations, bytes allocated and garbage collections. The disabled build ran at 103.09–108.09 FPS across launches, compared with 100.94–106.08 FPS on the prior commit. There was no measurable slowdown in this test. Background work, including editor tests during one prior-commit launch, can affect individual timings. All disabled poses had zero ray build and effect time. All 36 paired still-image comparisons against the two controls passed, with a maximum RGB RMSE of 0.259 or less on the 0–255 scale. With validation enabled at 1280 × 720, all 144 moving poses and six still images passed against the original engine. The maximum RGB RMSE was 0.3471, with at most 63 of 921,600 pixels differing by more than eight levels in any channel.

On Medium, the opening view contained 82,204 instances including 44,864 masked casters. The renderer dispatched directional shadows, AO and denoising on 104 poses, including all 104 with foliage. The 40 aerial poses had no nearby casters. Across active poses the median launch averaged 1.01 ms for building and synchronization and 3.13 ms for lighting. **Medium peaked at 35.47 ms** in the build interval on return from the aerial leg at pose 136. Peak sampled acceleration storage was 342.4 MiB, with a mask payload of up to 42.1 MiB per slot, 39.6 MiB for filtering and 15.8 MiB for HDR output. These figures exclude driver-private allocations.

High kept tracing through the aerial leg and reached 185,442 instances. Its largest build interval was 44.41 ms. Low skipped foliage and animation and peaked at 17,286 instances.

A separate Medium run with validation enabled passed the opening-image recovery test at 0.056 RGB RMSE. Both untimed opening and return captures accumulate 32 frames when the denoiser is active so the disk sampling phase matches. The usual RMSE and large-error limits still apply.

Jungle Ruins exercised static foliage and directional light. Separate tests moved point and spot shadows over a fixed wall, verified a clear gap between two shadow bands, checked per-platform stage changes and confirmed the live editor preview. The Vulkan driver test checked skinned vertex positions by GPU readback and refitted animated structures on the RTX 4080 SUPER and AMD Radeon Graphics.

## Earlier contact and AO results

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
