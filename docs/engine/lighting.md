# Lighting and directional shadows

Open **Lighting** in the editor with a stage loaded. The workspace shares the stage camera. Use a PBR surface and a directional light with **Casts Shadows** enabled. The first eligible light owns the maps. Changing the sun angles requires **Override stage sun**. It changes the light direction for the view without rewriting the stage entity.

Choose the game default, one platform, the current saved stage, or a stage on one platform. The viewport previews that scope immediately. **Save** writes `database/lighting.json`. **Undo** and **Redo** step through the current workspace session. Save again to persist an undo. **Reset** removes the selected override or restores the Balanced game default. **Reload** discards previews and reads the file. Switching back to Stage shows the effective profile for the current machine.

| Preset | Near coverage | Total range | Active D16 depth | Contact reach | Shadow detail | Far cutoff |
|---|---:|---:|---:|---:|---:|---:|
| Fast (`performance`) | 32 m | 128 m | 64 MiB | 0 | 0.50 | 10 texels |
| Balanced (`balanced`, default) | 44 m | 320 m | 64 MiB | 0 | 0.65 | 18 texels |
| Ultra (`ultra`) | 128 m | 1,024 m | 96 MiB | 0.35 m | 1.00 | 0 |
| Disabled (`off` or clear Enabled) | — | — | 0 | — | — | — |

Presets replace the complete selected profile, including debug mode and the sun override. Each override is a snapshot. Precedence runs from stage and platform together, to stage, to platform, to game default. Keys use `stageID@platform`, `stageID@` and `@platform`. Supported platforms are `windows`, `linux`, `darwin` and `android`. The debug build and release archive both package the resolved configuration as the asset `lighting.json`. The last stage loaded on the host determines default-view lighting.

## Tuning

- **Depth budget** selects one, two or three 4,096 × 4,096 D16 maps at 32 MiB each. A game reserves the largest set reachable on its platform at startup. The editor keeps all three available for previews. The footer shows the configured game reservation, excluding other renderer resources, and GPU frame time across the editor. The physical maps are dense. Caching pages saves work within these allocations.
- **Near range** sets the end of high-detail coverage. Two maps use a single near split. Three split the near interval again at one third. One uses the full range. The camera far plane clips total range. Shorten near range for sharper close shadows. **Transition** blends the last fraction of each interval into the next and fades the last into unshadowed lighting. Zero disables blending.
- **Cache static depth** enables page-aligned movement, ring reuse and receiver culling where supported. Each map contains 32 × 32 pages of 128 × 128 texels. Movement and bounded caster changes repair affected regions. Cuts, major changes and uncertain damage can force a full redraw. After in-place texture or procedural geometry changes that preserve the resource identity, call `view.InvalidateStaticShadows()`.
- **Stable far map** anchors the distant map around the camera on a fixed light-space grid. This helps turns in place and can cost more on long translations. It requires caching, perspective projection and at least two maps. **Pages per frame** is a soft credit rate for optional mesh residency refinements on that map. A full refresh costs 1,024 credits. Zero disables throttling. Camera cuts, missing data, changed casters and light movement take priority. Individual frames can exceed this rate.
- **Shadow detail** scales virtual geometry selection independently of the camera. Games streaming paged instance bands can use `p.DetailScale()` to select and register the same shadow tiers with `StaticInstances.SetShadowDetailScale`. Stage enough off-camera casters for the sun angle. `p.CasterDistance()` provides a starting radius of 1.5 times the range. **Far cutoff** skips a paged affine instance field on the last of multiple maps when even its largest radius is below the threshold. Zero keeps tiny casters.
- **Contact reach** enables an eight-step screen-space trace for opaque PBR surfaces. Zero skips the trace. Only visible geometry can occlude it. This is an approximate darkening of the composed lighting and can also darken secondary illumination.
- **Show** selects shaded output (`off`), cascade coverage (`cascades`, green/blue/orange with red beyond the last map), or contact visibility (`contact`, dark where occluded). Set a positive reach for contact inspection. Return to Shaded before saving for a game. Diagnostic modes are part of a profile.

## Automation and runtime

Use [Kaiju automation](automation.md) with a saved project or attach to the editor. Inspect `session`, check for `lighting`, then search `help` for `render`. Read `render.settings` for the full config, effective profile, stage, platform and game depth reservation. A headless draft lives in the current session. Attached scripts read the editor's unsaved settings. Save is explicit and requires save permission. Run lighting edits separately from other writes.

```lua
kaiju.render.configure{preset="balanced"}
kaiju.render.configure{platform="android", preset="performance"}
kaiju.render.configure{stage=true, shadows={
    near=44, distance=320, memoryMiB=64, enabled=true, cache=true,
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

```go
view, _ := host.RenderViews.Default()
p := view.Lighting()
p.Contact = 0.2
if err := view.SetLighting(p); err != nil {
    return err
}
```

Runtime overrides last until another profile is applied. A packaged game rejects a request above its startup reservation. For a custom host without a packaged profile, start from `lighting.Default().Default` in `kaijuengine.com/rendering/lighting`. A view without a configured profile uses the camera's own cascade settings.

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

The aerial and canopy regain large-scale shadows. Near the steps, the two-map split softens fine detail. Balanced A's return to the opening had RGB error below 0.04. Choose three maps for close-up scenes that warrant the extra cost.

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
.\kaijuengine.com.exe -integrationtest=lighting-motion
.\kaijuengine.com.exe -integrationtest=lighting-workspace
```
