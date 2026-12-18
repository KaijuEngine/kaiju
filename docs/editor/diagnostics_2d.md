# Inspect a 2D Stage

Switch a Stage pane to **2D**, then open **Shaded → 2D diagnostics**. Pick a view and move the pointer over the scene. The overlay stays in that pane. Choose **Off** in the same submenu, choose **Shaded**, or switch back to 3D to clear it. A diagnostic leaves the saved scene, camera preview and Play output alone.

**Shift+V** opens the view menu. Use the arrow keys to move between rows and submenus, **Enter** to choose a view and **Escape** to go back.

| View | What to look for |
| --- | --- |
| Draw order | Numbered groups follow the renderer's pass and submission order. Hover to see up to four overlapping groups, then the last group's entity, sorting layer and order. Ordered alpha can blend into the opaque pass. |
| Overdraw | Blue samples have one triangle covering them, gold has two and red has three or more. Compare peak overlap and the average over covered samples before and after trimming a sprite or reducing transparent panels. |
| Batches | A color identifies a material and its texture bindings. Compare adjacent groups that alternate between bindings. Ordered artwork can require its own group even when it shares a binding with its neighbor. |
| Atlas usage | Inspect the primary texture page, dimensions and number of groups using the page. A change of page counts even if the material graph stays the same. These are visible bindings, so a packed sheet can have unused capacity. |
| Geometry | See the projected triangle edges and total submitted mesh vertex and triangle counts across instances. Use the existing virtualized geometry menu for per-cluster streaming and detail selection. |
| Collision | Blue outlines show authored 2D shapes, including trigger regions. Green outlines show merged tile boundaries and holes, including invisible collision layers. |
| Lights | Move over a sorting layer to see contributions to a flat XY surface. The strongest contributing light shows its resulting RGB and shadow amount. Filtering, distance, cones, polygons and occluders affect the result. A normal map can change the final shaded pixel. |

## Interpreting the measurements

The renderer supplies the most recently captured world instance groups for the pane, including sprites, tile chunks, ordinary meshes and effects. The count excludes editor UI and shadow passes. One group may involve multiple GPU commands. The overlay samples at intervals of about 80 ms while active.

Coverage uses a 48 × 27 grid of projected triangle samples before depth tests and fragment discard. This estimate includes transparent texels. Shader deformation, alpha clipping and exact per-pixel GPU invocations can differ. Virtual geometry uses its resident visibility mesh. CPU particle coverage uses the billboard envelope. GPU-generated particles report candidate counts. The overlay marks partial samples when geometry is unavailable or the inspection budget is reached. Colors repeat after six groups or bindings. Hover for identifiers.

The light view takes 20 × 12 samples on the hovered sorting layer, falling back to layer zero. The cursor report probes that XY position at Z zero with a normal pointing along positive Z. When the pointer leaves the pane the probe moves to its center.

## Automate inspection

In an attached editor session with the Stage pane already in 2D, run the view change in its own script.

```lua
return kaiju.viewport.diagnostics{mode="overdraw"}
```

Use `order`, `overdraw`, `batches`, `atlas`, `geometry`, `collision`, `lights` or `off`. Capture the **editor** target to include overlays. Read the report in a separate call.

```lua
local r = kaiju.viewport.diagnostics_status()
return {
    groups = r.batches, switches = r.bindingChanges, pages = r.textures,
    peak = r.peakCoverage, mean = r.meanCoverage, partial = r.incomplete,
    edges = r.edges, lights = r.lights, draws = r.rows
}
```

Each row identifies the material, primary texture, binding number, mesh, pass and instance count. Rows with a sorting key include `order`. The one-based indices in `cursorBatches` identify every group covering the hovered sample, in draw order. The `gpuCandidates` flag identifies GPU particle groups. Use `stage.lighting2d` for an explicit point, sorting layer and normal independent of the cursor.

## Reproduce a mixed scene profile

Build a debug editor with the integration test tags and run `kaijuengine.com.exe -integrationtest=mixed-2d-profile`. This disposable fixture renders two neighboring chunks, 98 ordered sprites, an ordered sprite-region effect and an opaque mesh. It checks the overlap pixel after reversing two sprites, reads the entire horizontal tile strip for cracks and atlas bleed, alternates material bindings on the same sheet and verifies that restoring the initial settings reproduces the original pixels.

The test warms up each case before collecting 32 completed Vulkan timestamp samples. It reports the median and 95th percentile across the timed passes. Captures and material compilation occur outside the sample windows. Timings vary with device, driver, display size and background load.

### Example measurements

This Windows debug run used an NVIDIA GeForce RTX 4080 SUPER at 1280 × 720. Each case drew 102 visible instance groups.

| Case | Material binding changes | GPU median | GPU 95th percentile |
| --- | ---: | ---: | ---: |
| Shared material | 2 | 98.8 µs | 99.7 µs |
| Reverse two overlapping sprites | 2 | 95.9 µs | 100.4 µs |
| Alternate the default sprite material and Sprite Unlit on 96 sprites | 98 | 95.4 µs | 96.6 µs |
| Restore the initial scene | 2 | 95.4 µs | 96.2 µs |

The material switches increased substantially while the timings stayed close in this run. This small scene does not establish a per-switch GPU cost. Profile the actual content and retain the order required for correct blending. The two sprites changed the dominant color at the overlap as expected, all 1,280 samples across the strip passed the seam check, and the restored frame matched the first capture byte for byte.
