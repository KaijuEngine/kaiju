# Lighting, atmosphere and camera

For a walkthrough of the editor controls, start with the
[Lighting workspace](../editor/lighting/index.md). For scripting and profiling,
see [Preview and automate](#preview-and-automate) and
[Lighting diagnostics](#lighting-diagnostics).

Use [Bake](baked_gi.md) for precomputed diffuse lighting, [GI](#global-illumination)
for traced bounce and [Rays](#rays) for traced shadows, ambient occlusion and
reflections. A baked probe field can light moving objects without tracing
rays during play.

Open **Lighting** in the editor with a stage loaded. The workspace shares the stage camera. Select **Shadows** to adjust the sun. Use a PBR surface and a directional light with **Casts Shadows** enabled. The first eligible light owns the maps. Changing the sun angles requires **Override stage sun**. It changes the light direction for the view without rewriting the stage entity.

Choose the game default, one platform, the current saved stage, or a stage on one platform. The viewport previews that scope immediately. **Save** writes `database/lighting.json`. **Undo** and **Redo** step through the current workspace session. Save again to persist an undo. **Profile → Reset** removes the selected override or restores the Balanced game default. **Reload** discards previews and reads the file. Switching back to Stage shows the effective profile for the current machine.

| Preset | Near coverage | Total range | Active D16 depth | Contact reach | Shadow detail | Far cutoff |
|---|---:|---:|---:|---:|---:|---:|
| 2D (`2d`) | — | — | 0 | — | — | — |
| Fast (`performance`) | 32 m | 128 m | 64 MiB | 0 | 0.50 | 10 texels |
| Balanced (`balanced`, default) | 44 m | 320 m | 96 MiB | 0 | 0.65 | 18 texels |
| Ultra (`ultra`) | 128 m | 1,024 m | 96 MiB | 0.35 m | 1.00 | 0 |
| Disabled (`off` or clear Enabled) | — | — | 0 | — | — | — |

Balanced uses three shadow maps. In a typical perspective view the first covers roughly 10 m, the second extends to 44 m and the last reaches 320 m. On the closest map, opaque surfaces use a weighted 4 × 4 filter to smooth shadow edges. The other maps retain the cheaper 2 × 2 filter.

The third map costs an extra 32 MiB of depth memory and adds rendering work. Existing profiles saved with a 64 MiB budget keep their two maps and original split. To add close coverage to one of those profiles, choose **Shadows → Depth budget → 96 MiB**.

Presets replace the complete selected profile, including debug mode and the sun override. Each override is a snapshot. Precedence runs from stage and platform together, to stage, to platform, to game default. Keys use `stageID@platform`, `stageID@` and `@platform`. Supported platforms are `windows`, `linux`, `darwin` and `android`. The debug build and release archive both package the resolved configuration as the asset `lighting.json`. The last stage loaded on the host determines default-view lighting.

## Viewport anti-aliasing

Stage and Lighting automatically use temporal anti-aliasing (TAA) in shaded perspective HDR panes and the Stage camera preview. Keep the camera still for at least eight frames after a change to capture a full sample cycle. Orthographic panes, wireframes, geometry diagnostics and picking stay unjittered. Gizmos and markers use the original camera projection.

The stationary resolve uses another 28 bytes per output pixel for eight RGB samples and eight four-bit selection outline samples. The outline is composited after camera filters. Changing selection resets the pane history. Moving cameras, moving or deforming meshes and views without the stationary resolve use the current frame's outline.

When the camera stays still and only meshes move, native-resolution views can keep averaging unchanged pixels, including fixed parts of a skinned mesh. The camera compares each display sample with the same jitter phase eight frames earlier. Moving or changed pixels use reprojected color until the sample window is stable again. During object motion the outline storage tracks these changes, so this needs no additional history allocation.

During a Stage transform or vertex snap, the panes and camera preview temporarily use the current frame without projection jitter. This keeps the object and selection outline aligned with the gizmo. Releasing or cancelling the tool starts a fresh sample cycle. Inspector edits, alignment, undo and redo also discard the old pose.

Each eligible view keeps its own color and depth history at the shared opaque attachment resolution, before scaling to the pane. The two buffers together use 24 bytes per pixel (about 47 MiB at 1920 × 1080). In game code, opt in with `view.SetTemporalAA(true)` and call `view.ResetTemporalHistory()` on camera cuts.

With TAA enabled, opaque Basic and PBR meshes automatically track each instance's last submitted world transform. Their skinned variants track the world-space joint matrices submitted to each view. The renderer applies each vertex's joint weights to both poses, so history follows a swinging arm even when the character stands still. This works with live bones and palettes supplied through `SetSkinPalette`.

For wind-bent leaves, cloth or procedural animation, create a mesh once with `cache.DynamicMesh(key, vertices, indices)` and send updated local positions through `cache.UpdateMeshVertices(key, vertices)`. The same motion tracking works with `cache.Mesh`. Keep the vertex count, vertex order, indices, joint IDs and weights stable. Each view matches vertices to its own last submitted image, combining deformation with the instance transform or bone pose. Instances of a mesh share the deformation. Use separate meshes for independent shapes.

Newly visible instances, replacement meshes, the first tracked vertex edit and skeletons whose joint count changes start with fresh samples. The resolve rejects incompatible depths and old moving samples on newly exposed background. Call `view.ResetTemporalHistory()` for discontinuities such as teleports or a stage replacement.

For GPU displacement, Material Studio builds a motion shader for opaque and masked graphs with a vertex `position` output. Each view evaluates displacement at the current and last submitted shader times with the corresponding camera position, lights, parameter values and bone poses. Rebuild older graphs to add the shader. Handwritten shaders can supply a [motion companion](material_runtime.md#gpu-vertex-displacement).

Masked surfaces use the opaque depth buffer to exclude cutout holes. Exactly coplanar surfaces can be ambiguous. Static placement fields, virtual geometry and shaders without motion support still rely on camera reprojection. Replacing or writing a tracked texture starts fresh samples on affected instances. There is no copy of the old texels to reconstruct their movement.

Weighted transparency can mix several moving surfaces at one pixel. The HDR resolve uses the current sample where a transparent layer covers the pixel or has just left it. This prevents trails but can leave some aliasing on translucent edges. Stationary editor panes can still average display samples for unchanged Basic, PBR and unlit glass. Cinematic particles with explicit velocities keep their separate reprojection path.

Only changed or newly visible instances need a second, depth-tested draw. The shared motion image costs 8 bytes per pixel (about 16 MiB at 1920 × 1080) once allocated. Each view uploads 128 bytes per rigid motion draw instance or 80 bytes per skinned instance plus 64 bytes per joint for each supplied pose. Deformation adds 16 bytes per changed mesh vertex per view, shared across instances. An unskinned deforming draw uses two model matrices and the 80-byte header and camera data. The CPU retains local positions after a tracked mesh is edited, with two reusable pose buffers per view.

### Temporal upscaling

On a perspective HDR view with a sky, enable temporal AA and choose a per-axis raster scale. For example, a 1920 × 1080 output at 0.75 renders the scene at 1440 × 810.

```go
view.SetTemporalAA(true)
if err := view.SetTemporalScale(.75); err != nil {
    return err
}
```

`RenderViewOptions.TemporalScale` accepts 0.5 through 1. Zero uses the native default. Changing scale resets history. Pausing TAA temporarily restores native rendering. Each output pixel combines a jittered neighborhood with motion-compensated, depth-tested history. On bright opaque edges the filter limits how far light spreads as the camera moves. A light thinner than one raster pixel can still disappear between samples. The ray passes also trace and denoise at the reduced size. Camera effects, composition and UI retain the output grid.

This saves scene shading work and bypasses the full-resolution depth pyramid. Attachments and history stay at output size. Thin features and transparent edges can lose detail at low scales. Use native resolution for precision editing.

When the view settles, the camera pass averages eight reconstructed display samples before applying filters. Motion restarts the window. Pixels with identical RGB8 samples need less memory traffic, and tiles away from selections skip detailed outline checks. The pass still reserves the same sample storage as native TAA. If the camera buffers exceed the storage limit, temporal reconstruction continues without the extra averaging.

## Global illumination

1. Open **Lighting → GI** or follow **Global illumination settings** from **Rays**. When resolving a view, Kaiju checks the stage on its platform, the stage alone, the platform alone and finally the game default. Editing inherited lighting creates a full profile at the selected scope.
2. Check **Enable GI**. This turns on **Rays → Enabled**, the master switch. A fresh profile starts with diffuse bounce alone. An existing profile resumes any other selected ray effects. The editor requests device support at startup, so you can preview without launch flags.
3. Select **GI quality** or click the suggested **Use Low**, **Use Medium** or **Use High** button. The button changes only the quality. Adjust **GI reach** in metres per bounce and **GI strength** for brightness. Start with strength 1. Valid values are greater than 0 and at most 4.
4. Compare the same camera angle with **Show → GI off** and **Shaded**. **Save** writes the profiles to `database/lighting.json`. Relaunch the game to pick up saved settings and request device features. Test on the target hardware. Selecting a platform in the editor still renders on the editor's GPU.

| GI quality | Starting point | Tradeoff |
|---|---|---|
| Low | Android or software tracing | One diffuse segment and the widest spacing between samples |
| Medium | Integrated GPUs or an unknown desktop target | Up to two segments, with a coarse grid |
| High | Discrete GPUs | A finer grid and extra samples near the camera |
| Ultra | Reference images | Four paths per raster pixel, with high GPU cost |
| Custom | Manual tuning | One to four paths per 2 × 2 footprint, sharing the sample count with reflections |

**Show** changes only the viewport. **Shaded** shows the composed image. **GI only** isolates diffuse bounce. **Coverage** shows where GI is sampled or reconstructed, even on dark surfaces. **GI off** previews the result without diffuse GI. These comparisons are never saved and reset when you leave the tab or switch scope. See the [coverage colors](ray_tracing.md#diagnostic-views) to diagnose missing detail.

Return to **Shaded** to measure performance. **GI only** hides traced reflections, which can change the grid and the cost. Check the grid and GPU times while moving the camera. The indirect time includes active reflections and filtering. Compare the whole GPU frame with the displayed budget. A target of 60 FPS allows about 16.7 ms for the entire frame.

**Target FPS** (`giTargetFPS`) sets the editor's budget display only. Enter 1–1000 or use 0 for the suggested target. Android and software tracing use 30 FPS, integrated GPUs and unknown desktop targets use 60, and discrete GPUs use 120. Changing this value leaves game frame pacing and quality unchanged.

**Show advanced settings** exposes options shared with **Rays**. Under **Tracing path**, **Auto** prefers a dedicated ray pipeline when supported. Choose **Ray queries** or **Ray pipeline** to compare hardware paths for GI and reflections. A saved pipeline request can fall back to queries. On suitable Vulkan devices without hardware queries, GI can use software traversal. Unsupported D3D12 devices retain raster lighting. Check the [active backend](ray_tracing.md#check-the-result) before comparing timings.

**View range** limits the distance from the camera to receivers. With **Denoise** enabled, reduce **History** (0–0.98) to respond faster to changes in lighting. Both settings affect other ray effects too. Running **Ray reflections** alongside GI or disabling denoising makes the indirect pass run at every raster pixel. This can cost much more than GI alone, especially on Low and Medium. See [GI sampling and filtering](ray_tracing.md#reflections-and-global-illumination).

**Texture filtering** applies to mipmapped, linearly sampled scene materials across the profile, even with GI off. Choose **Device default** (0), **Trilinear** (1) or 2×, 4×, 8× or 16× anisotropic filtering. Lower limits can save GPU time but soften surfaces viewed at grazing angles. The profile's `maxAnisotropy` takes effect live on Vulkan and D3D12, subject to the device limit and the desktop `KAIJU_MAX_ANISOTROPY` ceiling. UI, overlays, shadow passes, depth and nearest sampling are unaffected.

## Rays

Choose the platform and stage first. Open **Rays**, check **Enabled**, and select **Base quality**. Clearing **Enabled** switches off all ray effects, including GI, while preserving custom values. Preview in Lighting, then save and relaunch the game to request device support.

The **Rays** footer shows the latest instance counts and local lights. When GPU timestamps are available, it also shows separate times for building geometry, direct effects and indirect lighting. The backend label identifies the indirect pass. In Lua, `kaiju.render.profile{frames=30}.rayTracing` reports whether the device enabled ray queries (`deviceEnabled`) and the latest primary view ran the effects (`dispatched`). `reflections`, `globalIllumination` and `dedicatedPipeline` show which features ran. Its counts and buffer sizes describe that recording. Use the timing report for measurements across frames.

| Base quality | Samples | View range | Shadow reach | Local lights | Animated meshes and foliage |
|---|---:|---:|---:|---|---|
| Low | 1 | 16 m | 6 m | Off | Off |
| Medium | 2 | 24 m | 10 m | Up to 4 | On |
| High | 4 | 48 m | 20 m | Up to 8 | On |
| Advanced | 2 | 24 m | 10 m | Up to 4 | On |

The table shows starting values. **Advanced** adds reflections to Medium. Changing base quality on an existing ray profile preserves its GI switch, quality, reach, strength, indirect sample count, backend, view range, denoising and history. Check **Animated meshes** and **Foliage** after a preset change since both affect the geometry rays can hit. Follow **Global illumination settings** for [GI quality and preview](#global-illumination).

Set reflection reach and strength independently of GI. Strength must be above zero and at most 4. Clear **Reflections** to disable it. **Max roughness** skips reflections on rougher surfaces.

Older ray profiles load with Medium GI quality. Their enabled state, reach and strength are preserved in the default, platform and stage scopes. Saving writes the new setting. Profiles without ray settings keep their existing behavior.

**View range** limits which surfaces receive the effects. **Shadow reach** controls directional ray length. Adjust **Sun radius** in radians and **Light radius** in metres to vary softness. Contact shadows and ambient occlusion have separate reach controls. Samples and maximum lights each accept 1 through 8. When denoising, higher **History** weights give previous frames more influence.

With temporal AA enabled, both ray denoisers follow the motion of supported opaque and masked surfaces. A moving shadow or reflection can still change on a stationary surface. Reduce **History** if changes in lighting take too long to settle. Temporal upscaling reduces the number of traced pixels before the view returns to display resolution. See [ray tracing](ray_tracing.md) for rejection rules and memory costs.

In automation, `rayTracing.quality` applies the base preset before individual fields. A first `"advanced"` preset includes both GI and reflections. On a configured profile, set `enabled` and `globalIllumination` explicitly to turn them on. Omit `quality` to patch individual controls. The following draft affects only Windows.

```lua
kaiju.render.configure{platform="windows", giTargetFPS=60, maxAnisotropy=4,
    rayTracing={quality="advanced", enabled=true, globalIllumination=true, giQuality="high", maxLights=2}}
kaiju.render.configure{platform="windows", rayTracing={historyWeight=.8, aoRadius=.75, giDistance=4, reflectionStrength=.7}}
local settings = kaiju.render.settings{platform="windows"}
assert(settings.config.overrides["@windows"].rayTracing.maxLights == 2)
-- With save permission, call kaiju.render.save{} to persist the draft.
```

## Air & fog

Start with **Profile → Balanced**, then open **Air & fog**. Increase **Aerosol haze** for a hazier sky. **Air density** and **Sky strength** control atmospheric scattering and sun brightness. Enable **Animate sun** to use the profile's noon angles from **Shadows**. Set **Day length** to zero to freeze the selected hour for repeatable shots, or enter the number of real seconds per day. An animated sun changes the direction of shadows and can increase redraws.

With atmosphere enabled, the sky determines the color and intensity of the sun. Its direction follows the first shadow-casting directional light, falling back to the first directional light, unless the clock or sun override supplies the direction. A horizontal beam gives sunset lighting. Turn on **Stage sun** (`stageSun`) to keep the light's own color and intensity while using fog and sky effects.

To make a low mist, place the fog base near ground level, start with density 0.002 per metre and falloff 0.03 per metre, then adjust the color in linear RGB. Increase falloff to thin the mist more quickly with altitude. **Start** gives a clear band in front of the camera. **Exponential squared** (`fogSquared`) squares the integrated optical depth of height fog before adding local fog. With zero falloff and start distance, transmittance is `exp(-(density * distance)^2)`. Use a shadow-casting directional light for shafts. Try strength 0.5 and eight steps. Set strength or steps to zero to skip shaft tracing. Valid nonzero step counts span 4 to 64.

Choose one of four local fog slots. **Place at camera** sets its world center and gives a new fog sphere an 8 m radius. Change its center, density and color independently. Set radius to zero to disable a slot. The same placement controls work for local reflection probes and camera grades.

## Materials

### Point and spot lights

Each camera automatically selects lights by screen region and depth. Use a lit PBR material and edit the **Light** component in Stage. No Lighting profile switch is required. The [warehouse benchmark](warehouse_lighting_benchmark.md) shows how to check 512 lights on your hardware.

- **Range** is a distance in world units. Zero selects Automatic, which uses 50 for point lights and 10 for spotlights. The edge softens over the last 10% of the range. Use the attenuation controls to change brightness inside it. In a dense room, set a shorter range for fixtures that only need to illuminate a small area.
- **Casts Shadows** lets geometry block the light. Point and spot lights can use cached depth maps even without a directional light or ray tracing.
- **Shadow priority** is zero for Automatic. Increase it for a flashlight whose shadows need frequent updates or lower it for decorative lights. This changes scheduling under load and leaves brightness alone. The renderer still manages the update budget.

For example, create a spotlight in an authoring session and restore its automatic settings with a partial edit.

```lua
local s = kaiju.stage.current()
local lamp = s:create("light", {name="Lamp", fields={
    Type=2, CastsShadows=true, Range=8, ShadowPriority=1
}})
lamp.components = {light={Range=0, ShadowPriority=0}}
```

In Go, use `Light.SetRange(0)` to select Automatic. `Range()` reads the override and `EffectiveRange()` reads the distance the renderer uses. `SetShadowPriority(0)` restores automatic scheduling. Older code using `SetClusterRange` keeps its convention that a nonpositive radius means unbounded reach.

Inspect `kaiju.render.profile{frames=30}.samples[i].localShadows` for the default view at sample `i`. A spotlight usually requests one face. Point lights and wide spotlights with an outer cone cosine of 0.001 or less request all six cubemap faces. Compare `faces`, `draws`, `cached`, `deferred` and `maxWaitFrames` to see how much work carries over. `atlasBytes`, `budget` and `evictions` describe storage and update pressure. `tileSize` is the target resolution in pixels. Cached tiles can retain their previous resolution until refreshed.

The `lights` counter covers lights requesting raster shadows. A light in `rayTracing.localLights` can also count here. Its raster map covers distant surfaces and materials that cannot use ray tracing.

### Upgrading an existing project

Older projects pick up automatic lighting on load. The old profile key `clustered`, Lua patch `shadows.clustered` and Go method `SetClusteredLighting` remain compatible. A false value no longer selects the four-light path. Existing authored light colors, intensity, attenuation and **Casts Shadows** values remain in place. Save normally to persist the updated profile.

Opening a project with a compatible runtime refreshes outdated stock lighting shaders. Kaiju preserves the [selected engine](project_engines.md) and any edits to its sources. If a managed SDK predates the new shader bindings, run `kaijuengine.com.exe -upgradeproject=DIR` before Play or export. For embedded or custom engines, update the runtime sources or switch to a compatible SDK.

The editor rebuilds older Material Studio shader programs automatically from their embedded graphs for Stage, Play and export. This requires `glslc`, just like saving a graph. The original files, source revisions and quality approvals stay intact. Rebuild custom shaders that use the old lighting headers.

Check Stage and Play from the same camera. More fixtures can illuminate each surface, while range limits and local shadows can darken other areas. Check the range of individual lights before adjusting global exposure. **Rays → Max lights** limits ray-traced local shadows only.

### Reflections

Enable reflections and start with the procedural sky. Use **Normal filter** to reduce sparkling from fine normal maps and **Leaf scattering** for foliage. Both controls range from 0 to 1. To light materials with a panorama, put a linear Radiance RGBE latitude-longitude image under the project’s `Content/` folder, enter its path such as `Content/Sky.hdr` in **World HDR** and choose **Import**. Use **Clear** to restore the sky. Adjust intensity and rotation in degrees. The panorama supplies image-based lighting. To display its filtered 16 × 16 latitude-longitude map as the backdrop, enable **Air & fog → Show World HDR** (`worldSky`). The sky follows the world intensity and rotation. This works best for soft gradients. Reimport older World HDR maps to replace the fallback reflection lobe with the dedicated backdrop. With a mapped sky, fog colors are absolute linear RGB and height fog applies to surfaces only. Local fog can still cover the backdrop. Disabling reflections or removing the map restores the procedural sky.

For an indoor area, select one of the eight local probes, place it, then import a separate panorama into **Probe HDR**. Use the radius to set the influence on shaded surfaces. The probe fades into its surroundings across the outer half of the sphere. Probe intensity is relative to the world intensity. Each view uses the two spheres closest to the camera ray, accounting for radius and distance along the ray. Keep strong overlaps to two probes to avoid visible switches as the camera moves. These probes use prefiltered imports, so rebake by reimporting a changed source image. They do not capture moving objects.

## Camera

Tune **Exposure** manually or enable **Auto exposure** and use the exposure multiplier to bias it. Available tone maps are ACES (default), Neutral, Reinhard and None. Raise **Bloom** above zero for glow and set the threshold to isolate bright areas. The threshold applies to individual HDR pixels before downsampling, so even a thin highlight can produce a glow. Use **Vignette** to darken the corners. **Tint RGB** multiplies linear light. Contrast and saturation apply after display conversion.

### Color-accurate 2D sprites

To keep the rest of a profile, use `kaiju.render.configure{post={enabled=true,toneMap="none"}}`.
None preserves linear RGB in the display range, clips values outside it and applies the usual sRGB conversion.
The setting affects the whole view. Exposure, bloom, color grading and camera passes still run as configured.

For a fresh profile, use `lighting.Preset("2d")` in Go or preview `kaiju.render.configure{preset="2d"}` in Lua.
This replaces the selected profile, including map references, volumes and passes.
It disables directional shadows, skylight, reflections, rays, atmosphere and fog.
It enables the camera with None, white tint, unit exposure, saturation and contrast, and no automatic exposure, bloom or vignette.
The game can still supply a sky and its own exposure. Use sky exposure 1 when comparing source colors.
Sample opaque interiors on a white-tinted unlit sprite to avoid filtering and alpha blending at edges.

Inspect `kaiju.render.settings().effective` and save the chosen profile with `kaiju.render.save{}` in an authoring session. Game driver changes last only for the preview.

Run `kaijuengine.com.exe -integrationtest=sprite-colors` from the checkout root with a debug editor build.
It checks the game and editor composites with and without a camera pass. Each sampled channel must match the expected 8-bit value within one level.

### Color grading

For a custom look, import a red-fastest 3D `.cube` file from `Content/`. Use **LUT strength** from 0 to 1 to mix the result. The importer resamples tables with 2 to 128 entries per axis onto a 6 × 6 × 6 display-space lattice. Use smooth grades and verify the result in the viewport. Two local camera grades blend exposure, saturation and tint as the camera enters a sphere. Overlapping grades apply in slot order.

Both HDR and LUT imports live in the preview until **Save**. The game reads the baked data directly from the lighting profile. The source files stay untouched. Applying a preset replaces the entire selected profile, including imports and local settings.

### Full-screen camera passes

Use **Lighting → Camera** to work on the finished image. Build reusable [Camera Effect graphs](../editor/material_studio.md#camera-effects) in Material Studio. Camera passes see the entire graded frame, including the sky and transparent surfaces. They leave the HUD, grid, selection outlines and editor controls outside the effect.

1. Choose the project, current stage or platform scope. Select an effect and click **Add**. Adding a pass enables camera processing.
2. Select its numbered row to edit the settings. Use **Up** and **Down** to change the order. Each pass receives the previous image. For example, grain after pixelation keeps a fine texture. Grain before pixelation produces coarse blocks.
3. Uncheck one row to bypass that pass or use **Bypass all passes** to compare while keeping exposure and grading active. **Reset** on a selected pass restores its parameter defaults. Use **Undo** and **Redo** to review edits.
4. Review GPU time in the Camera footer. **Save** writes the lighting profile. Stage skips camera passes by default to keep picking aligned. To preview the stack in Stage, choose **Viewport Display → Production** or turn on both **Camera effects** and **Camera passes** in **Environment**.

| Effect | Controls |
| --- | --- |
| `lensDistortion` | Signed `amount` bends the image. Negative bends lines outward. `zoom` crops around the center. |
| `filmGrain` | `amount`, pixel `size`, `rate` in frames per second and `seed`. Set rate to zero to freeze grain. |
| `pixelate` | Square block `size` in pixels. |
| `blur` | Sampling `radius` in pixels and blend `amount`. |
| `sharpen` | Edge enhancement `amount`. |
| `chromaticAberration` | Signed red and blue `offset` in pixels at the corners. |
| `cameraEffect` | Set `asset` to a saved Camera Effect material ID. `params.mix` blends between the incoming image (0) and the graph output (1). |

Inspect `render.camera_passes` through MCP or run `kaiju.render.camera_passes{}` in Lua for the limit, keys, ranges and defaults. Read `render.settings` first. `effective` is the current view, while `config.default` and `config.overrides` describe the saved or previewed scopes. [Try the Lua example](../examples/automation/camera_passes.lua) to append lens distortion and static grain without replacing existing passes or changing ray tracing. The example previews the project default.

```lua
local r = kaiju.render
local passes = r.settings().config.default.post.passes or {}
for _, pass in ipairs(passes) do
    if pass.id == "preview-grain" then pass.params.amount = 0.1 end
end
return r.configure{post={passes=passes}}
```

`post.passes` replaces the whole ordered list in the selected scope. Use unique string IDs. Omitted parameters take their effect defaults. Use `disabled=true` to keep a pass in place while skipping it. Omit `passes` to preserve the list or supply `passes={}` to clear it. Use `stage=true` and/or `platform` on `render.configure` for overrides. Capture `production` headlessly or `viewport` in Lighting. Check `render.profile` for `metrics.cameraPassesP95MS`, which includes the camera resolve. Persist with `render.save{}` when authorized, then reopen to verify.

The renderer runs at most eight passes per view. The input is display RGB after atmospheric scattering, bloom, exposure, tone mapping and grading. Each pass reads a complete image and writes to the alternate FP16 image. The two images cost 16 bytes per pixel together, about 32 MiB at 1080p. They are allocated only for active stacks. A view without compute support, sufficient storage buffer range or scratch memory uses the ordinary composite. An empty or bypassed stack requires no camera dispatch. A graph reading history adds a third image for 24 bytes per pixel total, about 47 MiB at 1080p. Changing the active stack resets its feedback and preserves independent shadow and temporal AA histories. Games can use `view.Lighting()`, `lighting.NewCameraPass` and `view.SetLighting(profile)` for view-specific effects.

#### Extending the camera stack

For a built-in display filter, define the effect key, controls, defaults, ranges and a new kernel number in `rendering/lighting/camera_pass.go`. Implement the corresponding branch in `camera.comp`. Use `readPixel` for integer coordinates and `sampleImage` for bilinear taps. Each pass reads only its source image. The dispatcher owns synchronization, image reuse and the final composite. Preserve existing keys in saved profiles. Regenerate the embedded shaders with `go run ./generators/spirv` from `src`. Test a stack in both orders, then bypass it and compare against the baseline.

For project effects use a Camera Effect graph. Each graph compiles to one compute dispatch. The engine validates the module, owns the input bindings and manages history separately for each view. A missing or incompatible asset is logged and passes its input through. Rebuild it by reopening and saving the source in Material Studio. The camera stack operates on graded color. Scene-linear inputs and motion reprojection are outside this graph type.

### Preview and automate

The editor, headless CLI and MCP use the same profiles. Use [the sample script](../examples/automation/environment.lua) with a saved stage and a directional light. It previews the current stage without saving. For example, in PowerShell run

```powershell
.\kaijuengine.com.exe run docs/examples/automation/environment.lua --project $project --stage Courtyard --target production --out afternoon.png
```

Use `render.settings` to inspect the effective profile. Configure just the fields you want to change. Arrays patch consecutive slots starting at one. Pass an empty table to skip a slot. Later, omitted slots retain their previous values.

```lua
kaiju.render.configure{stage=true,
    atmosphere={volumes={{}, {center={0,1,0}, radius=8, density=.03}}},
    reflections={enabled=true, probes={{center={0,1,0}, radius=6}}},
    post={enabled=true, lutStrength=.75}}
kaiju.render.environment{stage=true, path="Content/Sky.hdr"}
kaiju.render.environment{stage=true, probe=1, path="Content/Interior.hdr"}
kaiju.render.lut{stage=true, path="Content/Warm.cube"}
local p = kaiju.render.settings().effective
assert(p.reflections.map and p.reflections.probes[1].map and p.post.lut)
```

Each import accepts `remove=true` in place of `path` to clear that slot. Inspection returns presence flags in place of baked pixel data. Keep `stage` and `platform` consistent across edits. Call `kaiju.render.save{}` with save permission to persist a preview. Capture `production` headlessly or `viewport` in Lighting. Use `kaiju.render.profile{frames=60}` after the preview commits. When GPU timestamps are available, `passMeanMS` sums passes with the same name and divides by the number of sampled frames, including frames where the pass was skipped.

## Sky & AO

Choose **Lighting → Sky & AO** to preview blocked sky, independently of direct sun shadows. **Sky visibility** shows open sky in white and covered areas in black. **Bent normals** maps the direction of unblocked sky to RGB. **Occlusion** shows the stronger of material AO and directional sky occlusion in white before the screen pass. Return **Show** to **Shaded** before saving a playable profile.

| Profile | Two grids | Vertical reach | Update interval | Screen radius / strength |
|---|---:|---:|---:|---:|
| Fast | 16³ each | 16 m | 4 frames | 1.2 m / 0 |
| Balanced | 32³ each | 24 m | 1 frame | 1.2 m / 0.9 |
| Ultra | 48³ each | 32 m | 1 frame | 1.2 m / 0.9 |

Each view has two world-aligned volumes snapped in four-cell increments. Balanced covers 24 m and 96 m across, with 0.75 m and 3 m cells. The outer grid fades to open sky at its edges. The CPU records surface opacity independently of visibility in the current image. Ordinary meshes use clustered triangles, streamed geometry uses the resident root, and large static instance fields use inset placement bounds. Very small features can fall between cells. Masked and transparent PBR materials share the transmission control. A continuous region of foliage absorbs light once on entry. This approximates coverage without sampling individual leaf textures. Skinned geometry uses the undeformed mesh.

The GPU traces nine upward directions per probe. The renderer interpolates the visibility fraction and first moment, uses the direction to weight ambient light, and preserves emission and direct light. PBR takes the stronger of overlapping material and world occlusion. The screen pass adds only blocking beyond that amount. These probes describe sky access, without simulating a light bounce.

| Parameter | Values and effect |
|---|---|
| `mode` | `dynamic` tracks changes, `static` refreshes on recenter or invalidation, `baked` samples a saved field, `off` releases the field and uses the view's previous screen lighting. |
| `color`, `intensity` | Linear RGB channels from 0 to 4 and gain from 0 to 16. |
| `strength`, `transmission` | Both run from 0 to 1. Increase strength for deeper shade. Increase transmission for lighter foliage. |
| `indoor`, `outdoor` | Ambient multipliers from 0 to 2 for fully covered and open positions at full strength. |
| `resolution`, `distance` | 16 through 48 in steps of 8 and 2 through 128 metres. Doubling resolution at the same distance costs eight times as many probes. |
| `interval` | 1 through 120 frames between dynamic checks. Camera recentering takes priority. |
| `screenRadius`, `screenStrength` | 0 through 10 metres and 0 through 2. Zero radius skips the short-range pass including its optional bounce. |
| `debug` | `off`, `sky_visibility`, `bent_normals` or `occlusion`. |

The renderer caches static placement density. Moving objects restore their old and new footprints and recompute affected probes below the changes. Large recenter operations run on a single background worker. Until the result arrives, the previous field stays at the original world coordinates. A camera cut outside both grids can briefly show open sky. At runtime call `view.InvalidateSkylight()` to force a refresh of a static field. Use `view.SetLighting(profile)` and `view.SetSkyBake(bake)` to change a view. Read `view.SkylightStats()` for the last frame.

### Bake a fixed area

Save the stage first. Choose the desired platform and frame the playable area. **Bake here** traces the stage's source mesh triangles on the CPU around the camera and selects a baked override for the current stage. **Save** includes the packed probes in the game's lighting file. **Clear bake** removes that scope's data. The stage and platform pair takes precedence over a stage-wide bake.

The bake is a single fixed pair of grids. Use it for bounded rooms and small levels. Outside the outer grid, sky visibility fades to one. Moving objects do not update a bake. Rebuild after changing geometry, transmission, resolution or distance. Saving rejects missing and mismatched grids. Changes to color and intensity need no rebake. At 32³ the payload is 256 KiB before JSON encoding. Baked mode uses half the GPU buffer space and no compute dispatch.

### Headless and MCP

Use `inspect` with `query="session"` first in MCP. Use `help` with `query="render"`, then `execute` with a Lua script. Inspect another platform using `kaiju.render.settings{platform="android"}`. The following preview targets the current stage.

```lua
kaiju.render.configure{stage=true, skylight={
    mode="dynamic", resolution=32, distance=24, strength=.85,
    transmission=.72, intensity=1, color={1,1,1},
    indoor=.18, outdoor=1, interval=1, screenRadius=1.2,
    screenStrength=.9, debug="sky_visibility"
}}
return kaiju.render.settings()
```

Capture `production` headlessly or `viewport` in the editor. Profile the shaded result with `kaiju.render.profile{frames=60}`. A settled view normally has zero `skyUpdated` probes and zero `skyUploadBytes`. These totals cover the sample window. `skyBufferBytes` counts the view's allocated GPU buffers across frame slots. Headless `skyMeanMS` measures only the compute pass. PBR sampling and screen detail cost time in the opaque and combine passes.

```lua
kaiju.render.configure{stage=true, platform="android", preset="performance"}
kaiju.render.bake{platform="android", center={0,2,0}}
assert(kaiju.render.settings{platform="android"}.bake.matches)
kaiju.render.save{}
```

Use `kaiju.render.bake{platform="android", remove=true}` to clear a draft bake. Only `render.save` requires save permission. A headless production capture resolves the local platform, so use a stage-wide preview when evaluating another platform's settings on desktop.

## Shadow tuning

- **Depth budget** selects one, two or three 4,096 × 4,096 D16 maps at 32 MiB each. A game reserves the largest set reachable on its platform at startup. The editor keeps all three available for previews. The footer shows the configured game reservation, excluding other renderer resources, and GPU frame time across the editor. The physical maps are dense. Caching pages saves work within these allocations.
- **Near range** sets the end of high-detail coverage. Two maps use a single near split. With three maps, the first covers one third of the interval from the camera near plane to the near split, capped at 10 m of depth for perspective views. Orthographic views keep the full third. One map uses the full range. The camera far plane clips total range. **Transition** blends the last fraction of each interval into the next and fades the last into unshadowed lighting. Zero disables blending.
- **Cache static depth** enables page-aligned movement, ring reuse and receiver culling where supported. Each map contains 32 × 32 pages of 128 × 128 texels. Movement and bounded caster changes repair affected regions. Cuts, major changes and uncertain damage can force a full redraw. After in-place texture or procedural geometry changes that preserve the resource identity, call `view.InvalidateStaticShadows()`.
- **Stable far map** anchors the distant map around the camera on a fixed light-space grid. This helps turns in place and can cost more on long translations. It requires caching, perspective projection and at least two maps. **Pages per frame** is a soft credit rate for optional mesh residency refinements on that map. A full refresh costs 1,024 credits. Zero disables throttling. Camera cuts, missing data, changed casters and light movement take priority. Individual frames can exceed this rate.
- **Shadow detail** scales virtual geometry selection independently of the camera. Games streaming paged instance bands can use `p.DetailScale()` to select and register the same shadow tiers with `StaticInstances.SetShadowDetailScale`. Stage enough off-camera casters for the sun angle. `p.CasterDistance()` provides a starting radius of 1.5 times the range. **Far cutoff** skips a paged affine instance field on the last of multiple maps when even its largest radius is below the threshold. Zero keeps tiny casters.
- **Contact reach** enables screen-space shadows for opaque PBR surfaces. Set it to zero to skip the trace. Longer rays on screen use more samples, up to 32 intervals. Keep the reach short. Only visible geometry can occlude the light, and the trace can also darken secondary illumination.
- **Show** selects shaded output (`off`), cascade coverage (`cascades`, green/blue/orange with red beyond the last map), or contact visibility (`contact`, dark where occluded). Set a positive reach for contact inspection. Return to Shaded before saving for a game. Diagnostic modes are part of a profile.

## Automation and runtime

Use [Kaiju automation](automation.md) with a saved project or attach to the editor. Inspect `session`, check for `lighting`, then search `help` for `render`. Read `render.settings` for the full config, effective profile, stage, platform and game depth reservation. A headless draft lives in the current session. Attached scripts read the editor's unsaved settings. Save is explicit and requires save permission. Run lighting edits separately from other writes.

```lua
kaiju.render.configure{preset="balanced"}
kaiju.render.configure{platform="android", preset="performance"}
kaiju.render.configure{stage=true, shadows={
    near=44, distance=320, memoryMiB=96, enabled=true, cache=true,
    stable=false, pages=0, detail=0.65, minRadius=18, blend=0.1,
    contact=0.25, overrideSun=true, azimuth=45, elevation=40, debug="off"
}}
return kaiju.render.settings()
```

Use `kaiju.render.configure{stage=true,remove=true}` to clear the stage override. Call `kaiju.render.save{}` last to persist. A stale save fails if the file changed externally.

```powershell
$game = 'C:\Games\Demo'
.\kaijuengine.com.exe inspect render.settings --project $game
.\kaijuengine.com.exe eval 'kaiju.render.configure{preset="balanced"}' --project $game --target production --out preview.png
.\kaijuengine.com.exe eval 'return kaiju.render.profile{width=1920,height=1080,settle=24,frames=60}' --project $game
.\kaijuengine.com.exe eval 'kaiju.render.configure{platform="android",preset="performance"} kaiju.render.save{}' --project $game --allow-save
```

MCP `capture` accepts `{"target":"production","width":1280,"height":720,"frames":12}` in a headless session. A separate process uses the game's Vulkan renderer in a hidden window. This requires a working desktop Vulkan surface. It loads stage meshes, materials and built-in lights without launching game code, running game scripts or simulating physics. Supply a camera name or ID, or both `eye` and `lookAt` vectors, to skip automatic mesh framing for large stages. Supported sizes are 64–4,096 per axis. The defaults are 960 × 540, 12 settling frames plus four pipeline frames and one sample.

Headless `render.profile` measures the same worker. Mean GPU and shadow times are milliseconds. Page and cascade counts are totals. Check `timestamps` and the sample count. In the editor, commit a preview in one script, then use `render.profile{frames=30}` in a second. This reports completed editor GPU frame and pass percentiles in nanoseconds, including other visible views. Use `capture` with `target="viewport"` for the live image.

### Lighting diagnostics

Use MCP `execute` or the [Lua comparison example](../examples/automation/lighting-diagnostics.lua). Start with `kaiju.render.capabilities{}`. Inspect `deviceName`, `queryExtensions`, `pipelineExtension`, `deviceEnabled`, `pipelineEnabled`, `requestedBackend`, `activeBackend` and `fallbackReason`. An advertised extension alone cannot establish support. A headless check negotiates the draft's requested features in a hidden worker without drawing. Use `kaiju.render.capabilities{probe=true}` headlessly to try Advanced even on a raster project. Check the actual dispatch in a production capture or profile. Live capabilities describe the running device and its latest dispatch.

| Operation | Headless | Attached editor | Instrumented game |
|---|---|---|---|
| `render.configure` | Session draft | Editor preview | Immediate, temporary change to the default view |
| `render.profile` | Private production render | Live editor frames | Live frames, even while simulation is paused |
| `render.traverse`, `render.compare` | Stage snapshot | Stage snapshot with unsaved changes | Unavailable |
| `render.reset` | Unavailable | Unavailable | Restore the view from before the first live patch |

A game reserves device features, geometry capture and shadow memory at launch. Use `render.settings` to check its effective profile. A legacy view starts edits from Balanced. Apply only the fields you want to change. The game rejects unavailable requests before applying a patch. Reset skips a profile replaced by the game. Live edits never save the project. See [ray debug views](ray_tracing.md#diagnostic-views) to isolate a pass.

```lua
local r = kaiju.render.traverse{
    poses={
        {eye={4,2,6}, lookAt={0,1,0}, hold=12},
        {camera="Overview", hold=8},
        {eye={4,2,6}, lookAt={0,1,0}, hold=4}
    },
    settle=16, budgets={recordMaxMS=6, gpuP95MS=16.67}
}
return {passed=r.budgetPassed, violations=r.violations,
        peak=r.metrics.recordMaxMS, firstReturn=r.samples[21]}
```

A route warms up once and cuts directly between poses in a single renderer. Use a camera name or ID, or supply both vectors. Each pose lasts `hold` frames, defaulting to `frames` (one headlessly). Use 1–240 measured frames in total and 0–240 settling frames. A live profile accepts only `frames`, `settle` and `budgets`, defaulting to 30 samples after four settling frames.

Each entry in `samples` pairs a submission's CPU and GPU times with its `rayTracing` counters, including builds, warm hits and memory. Frames and route poses start at 1. A missing timestamp or sequence gap fails the request. Check `droppedPasses` before using pass times. The `metrics` keys also name the available inclusive upper bounds in `budgets`.

- Append `MeanMS`, `P50MS`, `P95MS`, `P99MS` or `MaxMS` to `record`, `wall`, `gpu`, `fence`, `submit`, `present`, `rayBuild`, `rayEffects` or `rayIndirect`. Percentiles use nearest rank. Wall time sums CPU phases including pacing.
- `accelerationBytes` is peak resident acceleration memory. `builds`, `refits` and `compactions` count BLAS operations. `missedDispatches` counts every frame without a ray dispatch, including disabled lighting and views with no eligible geometry.

`render.compare` accepts the same route or a single production view. The optional `before` and required `after` patches each start from the current profile, in separate workers. Neither changes the draft. The result includes both reports, metric differences in `delta` (after minus before), and the last frame's RGB `image.rmse`, `image.maxError` and `image.changedPixels`. Set `maxRMSE` in 0–255 to gate the image. Top-level `passed` checks the candidate budgets and the image threshold. Inspect `after.capabilities` or budget `missedDispatches` to catch raster fallback.

### Runtime overrides

```go
view, _ := host.RenderViews.Default()
p := view.Lighting()
p.Contact = 0.2
if err := view.SetLighting(p); err != nil {
    return err
}
```

Runtime overrides last until another profile is applied. A packaged game rejects a request above its startup reservation. For a custom host without a packaged profile, start from `lighting.Default().Default` in `kaijuengine.com/rendering/lighting`. A view without a configured profile uses the camera's own cascade settings.

## Viewport grid measurements

The editor composites the grid in the scene combine shader after camera effects and before selection outlines. Game builds use the original shader and uniform buffer size. [Viewport Display](../editor/settings.md#viewport-display) controls are independent of lighting profiles.

[World markers](world_markers.md) draw light, camera and effect icons over the graded scene. Toggle them in Viewport Display to inspect authored lighting without the icons.

These measurements compare the same 120 camera poses with the grid off and on, following 48 warmup frames per case on a Windows RTX 4080 SUPER. Each sample sums GPU time for the combine passes of all visible panes. The benchmark uses an empty stage to maximize grid coverage. Quad view renders each pane at the shared attachment resolution and scales it to half the width and height for display.

| Resolution | Panes | Median off (ms) | Median on (ms) | Added median (ms) | Added p95 (ms) |
|---|---:|---:|---:|---:|---:|
| 1920 × 1080 | 1 | 0.112 | 0.121 | 0.009 | 0.012 |
| 1920 × 1080 | 4 | 0.441 | 0.479 | 0.038 | 0.045 |
| 3840 × 2160 | 1 | 0.375 | 0.411 | 0.035 | 0.040 |
| 3840 × 2160 | 4 | 1.490 | 1.673 | 0.183 | 0.204 |

Run the editor integration executable with `-integrationtest=viewport-benchmark`, GPU timestamps available and Vulkan validation disabled. Set `KAIJU_VIEWPORT_RESOLUTION` to `1920x1080` or `3840x2160`. Use `-integrationtest=viewport-display` for image checks and `-integrationtest=viewport-display-editor` for workspace switching and controls.

## Milestone 3 measurements

The following milestone measurements used the earlier two-map Balanced preset. To reproduce its shadow budget, set `shadows={memoryMiB=64}` on Balanced.

Balanced includes atmospheric scattering, height fog, filtered sky reflections and ACES. Ultra adds volumetric shafts, automatic exposure and bloom. The atmosphere caches 32 elevation samples for each of the Rayleigh and Mie terms. Shafts and bloom run at a quarter of the width and height. Balanced skips both compute effects. The compact prefiltered reflection maps favor rough surfaces over sharp mirror detail.

The table compares a pair of 144-pose traversals on Windows with an RTX 4080 SUPER at native 1920 × 1080, 24 Go workers, adaptive Hi-Z, temporal AA, the render thread and 180 warmup frames. Both runs used the same binary, shadows and skylight. Times are milliseconds.

| Profile | Mean GPU | Median GPU | p95 GPU | Mean wall |
|---|---:|---:|---:|---:|
| Balanced with atmosphere, reflections and post disabled | 9.193 | 7.795 | 16.573 | 9.296 |
| Balanced | 9.507 | 8.179 | 17.527 | 9.602 |

The added effects cost 0.315 ms of mean GPU time (3.4%) in this pair. The 95th percentile exceeded the 16.67 ms budget for 60 fps. Both 360-frame warmed idle samples had zero Go allocations and zero garbage collections. Repeat paired runs on the target device before choosing a preset.

Use the traversal commands below with `KAIJU_LIGHTING=balanced`. For the control, use a scratch project, run `kaiju.render.configure{preset="balanced", atmosphere={enabled=false}, reflections={enabled=false}, post={enabled=false}}` and `kaiju.render.save{}` with save permission, then set `KAIJU_LIGHTING` to that project's `database/lighting.json`. Run `-integrationtest=lighting-cinematic` separately to isolate the visual changes and verify that restoring the profile restores the image.

## Milestone 2 measurements

The 1080p traversal used the same RTX 4080 SUPER, 24 Go workers, 144 poses and source, scene and camera hashes as the fresh Milestone 1 control (`3488b218c`). Times are milliseconds. CPU recording excludes background raster work. Wall time includes waits. Each row covers one run.

| Run | GPU mean / p95 / p99 | CPU recording mean / p95 / p99 | Wall mean / p95 / p99 |
|---|---|---|---|
| Milestone 1 Balanced | 8.94 / 16.31 / 19.05 | 3.08 / 5.43 / 5.78 | 9.05 / 17.22 / 19.42 |
| World sky off | 9.23 / 17.67 / 20.56 | 2.85 / 4.88 / 5.30 | 9.37 / 17.41 / 21.48 |
| Balanced | 9.03 / 16.82 / 19.12 | 2.86 / 5.25 / 5.93 | 9.12 / 16.60 / 19.76 |
| Balanced without the screen pass | 9.09 / 17.42 / 20.23 | 3.47 / 5.80 / 7.69 | 9.22 / 18.24 / 21.19 |
| Enhanced preview | 9.23 / 17.06 / 20.18 | 2.99 / 4.99 / 5.80 | 9.35 / 17.10 / 21.16 |

The Balanced solve averaged 0.013 ms including cache hits, with a 0.037 ms maximum. Opaque shading averaged 5.26 ms and combine averaged 0.38 ms. The view reserved 1.50 MiB of mapped GPU storage and uploaded 73.8 KiB per moving frame on average, about 7.9 MiB/s at the measured frame rate. These figures exclude CPU mesh proxies, physical memory residency and hardware-wide bandwidth. Idle median wall time was 7.67 ms and all 360 idle frames together allocated zero Go objects. The turn and canopy legs averaged 14.25 and 8.93 ms GPU. Repeated trials varied by more than the difference between sky off and Balanced.

At pose 016, mean displayed luma fell from 46.63 to 43.59 on a 0–255 scale. At the aerial pose it remained 71.77. Opening versus return RGB RMSE was 0.029 for Balanced. The separate `skylight-motion` test measured visibility of 255 in open sky, 0 beneath a 4 m roof and 76 beneath a 15 m roof, matching the baked centre sample. This test establishes offscreen reach beyond 10 times the 1.2 m screen radius.

A separate 1080p courtyard with a roof, columns and open foreground averaged 0.216 ms GPU with sky off and 0.389 ms with Balanced across 32 settled production frames each. At the same camera centre the live and baked visibility images matched pixel for pixel. This comparison used ordinary static meshes.

To reproduce, use the traversal commands below. For the world-off control add `KAIJU_SKYLIGHT=off`. Remove that variable for the other runs. Use a complete JSON profile with `screenRadius=0` and `screenStrength=0` for world-only lighting. The Enhanced preview uses the Balanced sun profile with the following separate sky settings.

```lua
kaiju.render.configure{preset="balanced", skylight={
    resolution=48, distance=32, intensity=1.18, color={.84,.96,1.23},
    strength=1, indoor=.10, outdoor=1.18, transmission=.52
}}
```

## Milestone 1 measurements

Windows, RTX 4080 SUPER, 1,920 × 1,080, 24 Go workers, adaptive Hi-Z, temporal AA, render thread enabled, 180 warmup frames and 144 moving poses per run. The same source, scene and camera hashes were used. GPU times exclude presentation. Each row is a single traversal. The original build was `8c7df598f`. The control uses the updated binary with no lighting profile. Performance was measured during preset tuning with the same settings as the shipped preset. Validation and additional moving readbacks were disabled for timings.

| Run | Range | Mean GPU ms | Median GPU ms | p95 GPU ms | p99 GPU ms | Mean shadow ms | Mean wall ms | Mean pages updated |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Original | 128 m | 9.627 | 8.901 | 17.627 | 20.008 | 3.382 | 9.771 | 1,086 |
| Control | 128 m | 9.502 | 8.571 | 17.760 | 20.006 | 3.294 | 9.612 | 1,086 |
| Balanced A | 320 m | 9.130 | 7.682 | 16.622 | 19.600 | 2.864 | 9.236 | 680 |
| Balanced B | 320 m | 9.065 | 7.689 | 17.264 | 20.414 | 2.869 | 9.200 | 680 |
| Fast | 128 m | 8.145 | 7.562 | 12.919 | 15.540 | 1.951 | 8.245 | 707 |

Balanced averaged 5.5% less GPU time, 15.2% less shadow time and 37.4% fewer updated pages than the original with 2.5× the range. The p99 varied across runs. Both Balanced runs reported zero allocations and collections over 360 idle frames each. A separate validation run captured 12 moving poses and the six standard stills. The `lighting-motion` test repaired 56 of 2,048 pages and matched a forced redraw byte for byte. An isolated static box and plane through stdio MCP went from 24 full redraws over 12 measured frames with caching off to zero updated pages with caching on. These localized savings do not establish a 10× frame-time improvement.

For visual comparison, use the same six settled images and a three-map reference at 320 m with near 64 m, detail 1 and no caster cutoff. The reference is one higher-detail renderer configuration. RGB root mean square error on an 8-bit scale is lower for closer images.

| Pose | Original vs reference | Balanced A vs reference |
|---|---:|---:|
| Opening | 12.78 | 14.70 |
| 016 | 0.71 | 0.86 |
| 052, canopy | 33.71 | 10.99 |
| 084 | 5.08 | 3.77 |
| 116, aerial | 56.60 | 7.61 |
| 143, return | 12.78 | 14.70 |

The aerial and canopy regain large-scale shadows. Near the steps, the two-map split softens fine detail. Balanced A's return to the opening had RGB error below 0.04.

To reproduce, follow [the GPU benchmark setup](jungle_ruins_gpu_profile.md) and use a separate output directory per run. Leave `KAIJU_LIGHTING` unset for the control. Set it to a preset or a path to a complete lighting JSON file for its default profile.

```powershell
$env:KAIJU_JUNGLE_RESOLUTION = '1920x1080'
$env:KAIJU_HIZ_CURRENT = 'adaptive'
$env:KAIJU_GPU_STATS = '0'
$env:KAIJU_VULKAN_VALIDATION = '0'
$env:GOMAXPROCS = '24'
$env:KAIJU_JUNGLE_REQUIRE_ZERO = '1'
$env:KAIJU_LIGHTING = 'balanced'
.\kaijuengine.com.exe -integrationtest=jungle-traversal
.\kaijuengine.com.exe -integrationtest=skylight-motion
.\kaijuengine.com.exe -integrationtest=lighting-motion
.\kaijuengine.com.exe -integrationtest=lighting-workspace
```
