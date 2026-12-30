# Bake diffuse lighting with GI probes

A probe stores the brightness and color of light arriving from different
directions at one point in the world. During play a PBR surface blends nearby
probes using its position and normal. A character walking from a sunlit
courtyard into a room picks up the room's color without tracing rays. Moving
a wall or turning off a fixed lamp cannot change the stored light.

## Bake a room

1. Open the Stage. Give a wall and floor PBR materials. On the light
   component, set **Bake Mode** to **Mixed** for the main light. Set fixed
   decorative lamps to **Baked**. Save the Stage and any changed materials.
2. Open **Lighting → Bake** or follow **Baked GI probes** from **GI**.
   Choose the Stage and target platform. Baking creates an override for this
   Stage. For a phone build, choose Android explicitly.
3. Choose **Review → Inspect layout**. Review probe count, memory and spacing. Use
   **Previous** and **Next** to check how each mesh participates and why.
   Fix any moving object listed as static before starting production.
4. Select **Preview**. Keep editing while the job runs or choose **Cancel**.
   For repeated edits, enable **Auto preview** on the Bake tab. A preview uses
   at most 16 samples per probe and one bounce. It never replaces the saved
   production field.
5. Check **Show**. The `coverage` view shows green where probes contribute
   fully and red where they contribute nothing. The `gi` view isolates
   incoming baked diffuse light before the receiver's color. Check both sides
   of thin walls and the thresholds between rooms. Restore `off` for normal
   shading before saving.
6. Choose **Bake production**. Check the device, warnings and result size.
   Save the Lighting profile. Reopen the Stage and use **Review → Check bake** to
   verify the saved result. Run Play with the matching platform profile.

The **Use baked GI** switch controls sampling. A production bake enables it.
**Clear bake** removes the selected override's product and disables sampling
there after Save. The [sky visibility bake](lighting.md#bake-a-fixed-area)
in **Sky & AO** controls how much sky reaches a point. It remains separate
from diffuse GI probes.

## Choose quality and review placement

Open **Lighting → Bake**. The **Bake** section shows runtime settings and
the last result. **Quality** contains the device, spacing, memory and tracing
controls. **Review** shows the layout, warnings and mesh contributions.

| Quality preset | Samples per probe | Bounces |
| --- | ---: | ---: |
| Draft | 16 | 1 |
| Medium | 64 | 2 |
| High | 128 | 3 |
| Production | 256 | 4 |

A preset changes only samples and bounces. Device, spacing, seed and platform
memory limits stay as configured. Editing the counts selects the matching
preset or displays **Custom**. The Production preset sets tracing effort.
**Bake production** runs a savable bake using the current settings, including
custom values. **Preview** still uses the faster preview limits.

In **Review**, turn on **Show probes**. In Stage, use **Viewport Display →
Markers → GI probe layout**. Keep Helpers enabled. Each cross marks a planned
probe, with cyan for base spacing, gold for finer spacing and violet for
coarser spacing. Large layouts show a representative subset of at most
8,192 markers. The readout gives the displayed and planned counts.
After a Stage edit, inspect again to refresh the layout. These editor
helpers have no effect on the baked data or the game.

Use **Locate** to frame a coverage warning and draw its bounds in red.
With multiple warnings, browse them with **Previous warning** and **Next
warning**, then choose **Locate**. A local light warning shows the line
from the light to the first uncovered axis endpoint of its range, with
padding for visibility. This is a placement hint. Check the baked
**coverage** view to see the actual contribution on surfaces.

## Choose where to sample the field

In **Lighting → Bake**, change **Sampling** to compare both paths on the
same bake. The setting is also available as `bakedGI.sampling` in render
configuration. Save Lighting to keep the selection.

| Setting | Behavior |
| --- | --- |
| Automatic (`auto`) | Use vertex sampling on WebGPU, Android and most integrated GPUs. Use pixel sampling on other GPUs and on Intel Iris Xe (`8086:46aa`) with Vulkan on Windows. |
| Per vertex (`vertex`) | Blend up to eight neighbors per region at mesh vertices, then interpolate diffuse lighting and coverage across each triangle. |
| Per pixel (`pixel`) | Blend at the shaded point with the final material normal, including normal maps. |

Both modes use the same occlusion tests, fade, brightness and light list.
Vertex sampling works well for large on-screen objects. It can soften
transitions at corners or miss small bright regions. Check the **gi** and
**coverage** views around doors and thin partitions. Use pixel sampling
for detail on coarse geometry or when highly tessellated meshes make vertex
sampling more expensive.

On the tested Iris Xe, a dense scene in Faster Stage preview ran about eight
opaque vertex shader invocations per fragment shader invocation. Reducing
render resolution saves pixel work while leaving most vertex work in place.
For a scene with large, simple meshes, compare **Per vertex** with **Per
pixel** on the same camera path. Both settings override Automatic without
changing the bake.

For coarse rigid Stage meshes, the engine caches more finely divided draw
geometry to sample between distant corners. Source geometry, picking and
collision stay unchanged. The cache accepts meshes with up to 256 triangles
and limits refinement to five levels, 8,192 triangles per mesh and 65,536
triangles total. This extra geometry uses memory outside the field budget.
Dynamic vertex buffers, virtualized geometry, skinning, morph targets and
custom draws use their own vertices. Check performance with the intended
camera distance and [Android render scale](game_display.md#android-render-scale).

## Decide which lights to bake

| Light mode | Stored in probes | Computed live with a valid bake | Example |
| --- | --- | --- | --- |
| Real-time (`realtime`) | Nothing from this light | Direct lighting, highlights and enabled shadows | A flashlight |
| Mixed (`mixed`) | Indirect bounce | Direct lighting, highlights and enabled shadows | A fixed sun casting character shadows |
| Baked (`baked`) | Direct diffuse and indirect bounce | No per-light work | A row of lamps along a corridor |

Existing lights default to Real-time. With a valid bake, a Baked lamp has
no moving shadow or view-dependent highlight. Its diffuse contribution stays
fixed even if the entity moves or turns off. Switching off a Mixed lamp leaves
its baked glow. Use Real-time when the glow must disappear too.

The atmosphere clock contributes its authored start hour. Use a live light
when the sun moves. Existing environment reflections and sky lighting can
still contribute. Baked GI replaces traced diffuse GI and the screen bounce
term for that view. Other ray effects have their own settings.

## Control geometry and coverage in Stage

Add **GI Contribution** to a mesh to override its default. Automatic detects
dynamic or kinematic physics bodies, transform animations, animated meshes
and moving parents. Set a door moved by custom Go code to Dynamic if it is
otherwise classified as static.

| `giContribution` mode | Blocks and bounces light at bake time | Receives probes during play |
| --- | --- | --- |
| `automatic` | When classified as static | Yes |
| `static` | Yes, using its authored geometry | Yes |
| `dynamic` | No | Yes |
| `disabled` | No | No |

The layout uses the bounds of static geometry and contributing local lights.
It adds detail around groups of objects, emissive surfaces and local lights.
An object outside the current camera view can still cast a shadow or bounce
light. To adjust placement, add **GI Probe Volume** to a named Stage entity. Set
**Size** in local units. Its world bounds enclose the transformed box.
Switch **Enabled** off to ignore the volume.

- **Include** extends coverage to open areas such as an entrance path.
- **Density** adds a region with its own spacing. Try 0.5 m near a doorway
  when the base spacing is 1 m. The finer region takes priority in overlaps.
- **Exclude** omits probe centers in the box, even inside Include and Density
  volumes. Excluded slots remain reserved in each grid. An Exclude box smaller
  than the spacing can fall between probe centers.

The layout fits the memory budget by increasing spacing or skipping optional
detail. Check the reported spacing after changing bounds. In a fixed volume,
halving spacing can require eight times as many probes. Increase samples to
reduce noise. Reduce spacing to capture a narrower transition. These controls
address different problems.

Outside the last region, baked lighting fades away and the existing sky and
ambient response remain. A local gap never turns Baked lights back on.
Placement warnings are hints. Walk the route a player will use, including
stairs, low ceilings and the outside of entrances.

## Bake complex Material Studio graphs

The baker follows the inputs of each contributing surface, including instance
values. To supply a stable alternative, use **Nodes → Connect Bake Output**
on a Surface or Unlit mesh graph. This connects empty bake pins to existing
surface wires.
Replace only the channels that need a different value. A disconnected bake
pin follows the corresponding surface output.

| Bake pin | Value |
| --- | --- |
| `bake_albedo` | Linear diffuse color |
| `bake_emission` | Linear HDR color, including values above 1 |
| `bake_metallic` | Metalness |
| `bake_opacity` | Opacity for cutout coverage |
| `bake_normal` | World-space normal |
| `bake_position` | Vertex position in object space |
| `bake_time` | Explicit constant time in seconds from 0 through 86400 |

For pulsing lava, connect a constant to `bake_time` or feed a fixed glow
into `bake_emission`. The surface can still pulse in Play. Camera reads,
screen effects, live response values and unsupported graph operations need
stable overrides if a contributing channel depends on them. Check the
indicated node and save the material before rebaking. Preview can substitute
an approximate material with a warning. Production requires resolution.
The baker applies the position output to a private copy of the mesh at
bake time. Later animation leaves this pose fixed. Tangent normal maps
are skipped. Connect `bake_normal` for an explicit world-space normal.

## Choose a device and budget

The baking device runs on the development machine. A game can load the
same field regardless of which backend produced it. Keep the seed, samples
and bounces fixed when comparing backends.

| Device | How it works |
| --- | --- |
| `auto` | Tries hardware ray queries, GPU compute, then CPU. Check the selected adapter and fallback reason. |
| `cpu` | Traces on CPU workers with Kaiju's triangle hierarchy. |
| `compute` | Uses Vulkan compute traversal on a compatible GPU without requiring dedicated ray hardware. |
| `hardware` | Uses Vulkan ray queries or, on Windows amd64 with D3D12 selected, inline DXR. |

Compute requires Vulkan 1.1. Hardware mode needs Vulkan 1.2 with ray
queries and acceleration structures, or DXR 1.1 with Shader Model 6.5 on
Windows amd64 with `KAIJU_RENDERER=d3d12`. Set `KAIJU_GPU_ID` to the
hexadecimal vendor and device IDs, for example `10de:2702`, before launch
to select an adapter.

An explicit backend reports an error if it cannot run. GPU baking accelerates
triangle intersections. Material evaluation, cutout handling and accumulation
also use the CPU. GPU geometry storage expands instances into world triangles.
If a large Stage cannot fit, choose CPU or Automatic. The game does not need
these tracing features to sample the result.

| Setting in `bakedGI` | Default | Effect |
| --- | --- | --- |
| `memoryMiB` | 8 for Android, 32 otherwise | 1–512 MiB for both the CPU field and GPU buffer together. A Stage-wide bake uses its own budget. |
| `spacing` | 1 m | 0.01–1024 m between base grid points |
| `samples` | 64 | 1–65536 directional samples per probe |
| `bounces` | 2 | 1–16 diffuse bounces |
| `workers` | Automatic | Upper limit of 1–1024 CPU workers |
| `seed` | 0 | Repeatable unsigned 32-bit sample seed |
| `strength` | 1 | Runtime gain up to 16, with no rebake |
| `autoPreview` | false | Enable background previews after edits |
| `debug` | `off` | `off`, `coverage` or `gi` |

Zero selects the default for spacing, memory, samples, bounces, workers and
strength. Use the enable switch to turn sampling off. Profiling a different
platform in the editor still measures the editor's hardware.

For a game that targets both integrated and discrete GPUs, start with the
32 MiB desktop budget. For a discrete-only target, try 64 MiB and measure
the difference. A desktop bake keeps its chosen budget regardless of the
GPU that built it. Create an Android override to use the mobile budget.

## Automate a bake from Lua or MCP

In [MCP](automation_mcp.md), call `inspect` with `{"query":"session"}` and
check the permissions. Search `help` for `stage.create.giVolume` and
`render.gi`. Pass each Lua script to `execute`. Use `capture` on the Lighting
viewport to check the selected debug view. A headless session starts from
the saved project. Use a running editor session to include unsaved edits.

For a test in a **blank** project, create a floor, a fixture, a region and a
moving receiver. Save this Stage before running a bake.

```lua
local s = kaiju.stage.current()
s:create("cube", {name="Floor", scale=vec3(4,0.25,4)})
s:create("light", {name="Lamp", position=vec3(0,2,0),
    fields={Type=1, BakeMode="baked", Range=4}})
s:create("giVolume", {name="Entrance", position=vec3(0,1,0),
    fields={Mode="density", Size=vec3(2,2,2), Spacing=0.5, Enabled=true}})
s:create("cube", {name="Door", position=vec3(0,1,1),
    components={giContribution={Mode="dynamic"}}})
s:save("ProbeRoom")
```

Run [baked_gi.lua](../examples/automation/baked_gi.lua) with save permission
to configure, inspect, bake, check and publish the Android result. From a
Windows source checkout with the editor built, substitute your project path.

```powershell
.\kaijuengine.com.exe run docs\examples\automation\baked_gi.lua --project C:\Games\Demo --stage ProbeRoom --allow-save
```

For a temporary preview, run these steps in one session. A one-shot
headless command can capture `production` with `--out preview.png` before
the session ends. Select the local platform for a host preview.

```lua
local r = kaiju.render
r.configure{stage=true, platform="", bakedGI={enabled=true, backend="cpu", debug="coverage"}}
local info = r.gi_inspect{platform="", layout=true, offset=0, limit=50}
assert(info.layout.probes > 0)
return r.gi_bake{platform="", preview=true}
```

Use the same `platform` for all operations. An empty string means the
Stage-wide scope. Omitting it from `gi_bake` targets the whole Stage, while
`gi_inspect` defaults to the host platform. A Stage and platform override
wins over the Stage-wide profile.

### Control quality, markers and warning navigation over MCP

Use `execute` with this Lua to set a preset and inspect placement. Explicit
`samples` or `bounces` in the same patch override the preset. Inspect
`quality` for the resolved name and `qualities` for the available presets.

```lua
kaiju.render.configure{stage=true, platform="android", bakedGI={quality="high"}}
return kaiju.render.gi_inspect{platform="android", layout=true, limit=50}
```

`layout.grids` provides each grid's origin, dimensions, spacing, zero-based
offset and count in the complete list of non-excluded positions. Read
`layout.issues` for warning IDs, messages, optional entity IDs, centers
and half-extents. Positions and issues use the same pagination as mesh
classifications. The marker limit does not affect these results.

For visual navigation attach to Stage or Lighting and use separate
`execute` calls. In Stage omit `section`. In Lighting choose `main`,
`quality` or `review`. For example, show the Android layout in Lighting
with `kaiju.viewport.gi_probes{platform="android",section="review",enabled=true}`.
To frame a warning, pass its returned ID as `focus` in a new call, such as
`kaiju.viewport.gi_probes{platform="android",focus="range/<light-id>"}`.
Replace the example ID with one from the current layout. Unknown IDs fail.
Read `kaiju.viewport.gi_status()` for the section, platform, visibility,
focus ID and shown/total counts. Capture the viewport and hide the markers
with `kaiju.viewport.gi_probes{enabled=false}`. These commands affect only
the editor view.

### Inspect, bake and save

- **Inspect layout and Check bake** use `render.gi_inspect`. Read
  `classifications` for the reason behind each contribution and
  `layout.positions` for probe centers. Pass `nextOffset` as `offset` until
  it disappears. The page size is 1–200. Check `layout.bytes` for CPU and
  GPU memory together and `layout.archiveBytes` for disk space. Inspect
  `layout.warnings` and `layout.spacing` before tracing. When a bake is
  available, check `current` and any `reason`. The top-level `bytes` value
  gives the size of that bake on disk.
- **Check contribution** in the Stage inspector and hover over the result
  for a static mesh. The tooltip samples its first triangle at the center.
  In MCP, pass the mesh entity ID to `render.gi_inspect{entity=id}` and
  read `instance`. Both show albedo, emission, normal, metallic, opacity
  and cutoff after applying the instance overrides. Texture and vertex
  inputs can vary over the rest of the mesh.
- **Bake production** uses `render.gi_bake{platform="android"}`. This waits
  for the result and applies it to the draft. Review `backend`, `adapter`,
  `fallback` and `warnings`. Publish with `kaiju.render.save{}` in the same
  session. A preview cannot be saved.
- For a background job in a persistent session, start with
  `return kaiju.render.gi_bake{platform="android", async=true}`. Keep the
  returned job ID. In later calls use
  `kaiju.render.gi_status{jobId=id}` for `state`, `done` and `total`, or
  `kaiju.render.gi_cancel{jobId=id}` to cancel. When the state is
  `"complete"`, `kaiju.render.gi_apply{jobId=id}` rechecks the inputs
  and applies the draft. Save separately for production.
- **Clear bake** uses `kaiju.render.gi_bake{platform="android", remove=true}`.
  Check the draft and call `kaiju.render.save{}` to persist the removal.

To try **Connect Bake Output** in a new Material Studio draft, create a
constant emitter. Inspect `bakeOutput.diagnostic` for an unresolved graph.
Save and assign the material separately before baking the Stage.

```lua
local m = kaiju.material
m.create{preset="metal"}
m.patch{edits={
    {op="bake.output"},
    {op="node.add", node={id="fixtureGlow", op="const", type="color", value={3,0.5,1}}},
    {op="connect", target="@output", pin="bake_emission", source="fixtureGlow"}
}}
return m.inspect().bakeOutput
```

## Keep a production bake current

Save the Stage, contributing materials and Lighting. Keep
`database/lighting.json` and the referenced `database/gi/<digest>.kgi`
files together in version control. Run **Check bake** for each target
platform, especially when a Stage-wide bake uses a default memory budget
that differs from the platform budget.

Rebake when static geometry, transforms, participating lights, sky inputs,
material graphs, textures, instance values, volumes or bake settings such
as quality, seed, spacing and memory change. Moving the camera, changing
strength, switching debug views or selecting a different device or worker
count leaves the stored lighting valid.

Development builds warn and use live lights when a required field is
missing or invalid. Release packaging checks the saved Stage inputs and
the actual probe file for each enabled target. A missing, stale, damaged
or preview bake blocks packaging. Fix the reported cause, run production
again and save Lighting.

## Measure the cost and check limitations

Vulkan, Windows amd64 D3D12 and WebGPU sample the same packed probe field.
Rebuild older generated Material Studio shaders and re-export Web builds
to link the new WGSL. Unlit surfaces and custom shaders that implement their
own lighting do not automatically receive probes. A lightmap UV set is unnecessary.

Choose **WebGPU** in the Lighting platform menu or use `platform="js"`
in MCP. Web builds inherit the Stage-wide field unless a WebGPU bake is saved.
The desktop editor performs all tracing. Web players upload the field once
and share it across views. The browser needs a storage binding large enough
for the GPU copy. If the adapter cannot hold it, the player logs the required
and available sizes and uses live lighting. Reduce the WebGPU memory budget
and rebake for that device. See [Web export](webgpu.md#baked-diffuse-lighting).

At runtime the entire field is resident. Each of up to 128 regions has a
separate directory entry and checksum for independent reads. The game
currently loads them together. Each grid point occupies 32 bytes, including
excluded slots. For a field with `R` regions and `N` grid points, use the
following estimates.

| Resource | Bytes |
| --- | --- |
| CPU field | `16 + 32 × R + 32 × N` |
| GPU buffer shared by all views of this field | `16 + 32 × R + 32 × N` |
| Total charged to the placement budget | `32 + 64 × R + 64 × N` |
| Separate on-disk archive | `16 + 40 × R + 32 × N` |

For example, one region with 100,000 grid points needs about 6.10 MiB
resident and 3.05 MiB on disk. Allow headroom for driver alignment,
temporary loading buffers, in-flight frames during a Stage change, and
other resources. The development machine also needs the baking workspace.

Each probe stores first-order RGB spherical harmonics and blocker distances
in six axial directions. This preserves broad directional light. Thin walls
at oblique angles, narrow gaps and sharp contact shadows can exceed the
available detail. Add a Density volume, inspect both sides, or use a Mixed
light for a sharp moving shadow.

Compare the same camera, resolution, exposure and scene on each target
device after uploads settle. `RenderView.ProbeStats()` reports region
count, field bytes, uploaded bytes, the `VertexSampling` flag and live
and baked light counts. In a
diagnostic build, repeat with `SetProbeSamplingDisabled(true)` to isolate
sampling cost while keeping the light selection fixed. Restore it to
`false` afterward. Measure the full live-light alternative separately.
A bake saves the most runtime work when it replaces expensive lights and
shadows. Mixed lights retain their live cost.

See the [device benchmark and results](../examples/automation/gi_benchmark/README.md#desktop-verification-with-automatic-sampling)
for the outdoor route, the one-lamp and 100-lamp halls, and the sealed-room
check. In the measured halls, replacing 100 live lamps reduced frame time
on all three GPUs. With a single lamp, the benefit depends on the GPU and
the sampling mode.
