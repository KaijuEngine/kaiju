---
title: Author and preview effects | Kaiju Engine Editor
---

# Author and preview particle effects

Open **VFX** to edit a copy of the built-in campfire. Select **Smoke** in
the timeline, pause with **Space**, and scrub to three seconds. In **Over
lifetime**, choose **Opacity** and drag a key down. Click **Show original**
to compare the plume at the same tick. **Show edits** returns to your draft.
Choose **Save** to create a project asset in the current Content folder.

**Effect library** plays an editable copy of a built-in effect. **New**
starts with one sparks layer. **Open** loads an effect from the project.
You can also open a `.vfx` asset directly from Content. Switching tabs keeps
the draft in memory. Save before closing the editor or disabling the workspace.

Use [folders, recipes and stage previews](../engine/vfx_production.md) to
combine effects, move an emission volume or follow an animated joint.
Open the [gallery](../engine/vfx_gallery.md) to compare an agent's variation
with your draft. Check [motion and platform profiles](../engine/vfx_direction.md)
before publishing a lower-cost version.

## Direct an effect with an agent

Open **VFX** and ask your agent to attach to the editor, read the current
draft and compare three versions at the same moment. Try “Keep the sigil
as it is. Show me the spell in blue, gold and violet, plus a side view and
an overdraw view. Keep the same framing and leave my edits alone.”

The [visual direction guide](../engine/vfx_direction.md) includes
runnable examples for camera and parameter sweeps, measuring a layer's
cost, choosing a private variation within a frame budget and baking a PNG
flipbook. Headless sessions use an approximate CPU preview. Attach to the
editor to judge the actual materials and collect Vulkan timings.

For effects at scale, see [adaptive lighting](../engine/vfx_adaptive_lighting.md),
[GPU collision and scene depth](../engine/vfx_gpu_collision.md) and
[GPU event graphs](../engine/vfx_gpu_events.md). Each guide describes
the supported layer types and how to verify the selected path.

## Choose a starting effect

![Vulkan gallery of the built-in effects](../img/vfx-library.png)

Select a name in **Effect library** above the effect name. The original stays
available for comparison and the first **Save** creates a project asset.
If the current effect has unsaved edits, save them first or cancel the
discard prompt. The library needs no imports. Use the times below to find
a useful frame to pause and edit.

| Effect | Preset ID | Time | Try this edit |
|---|---|---:|---|
| Windblown campfire | `campfire` | 3.00 s | Reverse the wind and watch the smoke. |
| Lantern Glen | `lantern-glen` | 3.30 s | Tint **Lanterns** and solo **High glints**. |
| Silver Rain | `silver-rain` | 2.50 s | Raise the collision plane on **Silver threads**. Watch **Ripples** and **Rebound** move to the new impact points. |
| Frost Crown | `frost-crown` | 0.62 s | Raise **Heart of ice** above the surrounding crystals. |
| Magma Vent | `magma-vent` | 1.25 s | Move the **jet** marker to retime each eruption. |
| Verdant Mend | `verdant-mend` | 1.05 s | Move **restore** to delay the rising cross. |
| Relic Beacon | `relic-beacon` | 2.30 s | Replace **Relic** with a project mesh. |
| Double pulse | `double-pulse` | 0.88 s | Increase the delay on **Echo**. |
| Violet Ascension | `violet-ascension` | 1.90 s | Move **release** to change the charge time. |
| Helix Conduit | `helix-conduit` | 1.00 s | Reverse the direction of **Ion helix**. |
| Skyfall | `skyfall` | 1.04 s | Change the burst count on **Flying embers**. |
| Event Horizon | `event-horizon` | 2.20 s | Change the vortex strength of **Inner orbit**. |
| Solar Wind | `solar-wind` | 3.00 s | Solo **Polar jets** and compare the motion paths. |
| Ashen Dawn | `ashen-dawn` | 2.35 s | Change the **Valley fog** density, then adjust the pattern frequency on **Sunbeams**. |
| Arcane Charge | `arcane-charge` | 2.25 s | Drag **charge** from 0.5 to 1.5, change **tint** and fire **release**. |
| Silkwing | `silkwing` | 2.50 s | Solo **Right scales** to see the wing surface. Adjust the curl frequency on **Golden dust**. |
| Moon Jelly | `moon-jelly` | 3.40 s | Change **current** from 0 to 2 to sweep the tentacles through the water. |
| Rose Gale | `rose-gale` | 3.10 s | Reverse the wind on the falling petals. Edit the **blossom** recipe to change the canopy. |
| Iris Gate | `iris-gate` | 2.35 s | Change **spin** to turn the two gold wheels at different speeds. |
| Festival Sky | `festival-sky` | 1.63 s | Move **finale** to retime all three launches. Delay the **Glitter** bursts by raising the threshold on each event. |
| Pulse Trace | `pulse-trace` | 2.75 s | Change **health** to recolor the moving trace, glints and ground rings together. |

The gallery uses the game renderer with a separate camera for each
composition. A dark floor receives light and decals in the ground scenes.
For a similar view in the editor, use **Night**, switch off the grid and
orbit the camera. Run `-integrationtest=vfx-library` to regenerate the
gallery as `integration_test_vfx_library.png`. Set `KAIJU_VFX_LIBRARY_VIDEO`
to a fresh MP4 path to record the whole library at 30 FPS instead. Recording
requires FFmpeg.

Try [Violet Ascension](../examples/vfx/violet-ascension.vfx) for a 15-layer
spell with a bladed seal, a fractured core, branching lightning, shockwaves
and tumbling obsidian shards. The five-second loop needs no external textures. Its stone platform
and pillars belong to the integration scene.

Open [Helix Conduit](../examples/vfx/helix-conduit.vfx) to try the six
advanced renderers together. Pause at one second. Solo **Ion helix** and
change **Turns** to −4, then clear solo to see it wrap the core. Toggle
**Lens** to compare the refracted image. Choose **Floor** in the preview
environment menu to add a lit checkerboard behind the effect. The floor
stays out of the stage, effect file and undo history.

### Start with a preset in code

In Go, `vfx.Library()` lists the complete compositions. Use
`vfx.PresetSource("skyfall")` for editable JSON with markers and recipes
intact, or `vfx.CompilePreset("skyfall")` to [play it directly](#go-playback).
Use `vfx.Recipes()` for individual layers.
In Lua, [Blue caldera](../examples/automation/vfx-library.lua) shows how
to find a preset, change one layer and capture four frames without saving.

## Edit a layered effect

* Select a built-in or local recipe under **Layers** and click **Add**. Click
  a track name to inspect it. Use the arrows to reorder, **Duplicate** to make
  a variation and the trash button to remove a layer. Keep at least one layer.
* **M** mutes one layer. **S** isolates one or more layers. Mute takes
  priority. Hidden layers keep simulating so their timing stays intact.
  Live and dropped counts include hidden layers. Drops count births that
  exceeded a layer's reserved capacity since the last restart.
* Enter a value and press **Enter** or leave the field. Expand inspector
  sections to edit emission, timing, bursts, motion, textures and appearance.
  Use the arrows and **+** or **−** buttons to edit individual bursts, motions
  and curve keys. Drag interior keys horizontally to retime a gradient or
  curve. Drag vertically for size or opacity, type a value, or use the color
  swatch. **Key age** sets the exact time. Choose **To next key** to ease a
  segment, then edit **Out XY** and **In XY** for Bézier control. Each
  drag is one undo step.
* **Undo** and **Redo** use a separate 64-edit history for the open effect.
  Outside a text field, use Ctrl+Z, Ctrl+Y or Ctrl+Shift+Z and Ctrl+S to save.
  On macOS use Command in place of Ctrl. Saving preserves recipe references,
  unused definitions, explicit overrides and the schema link. Editing an
  instance changes its overrides. Edit shared recipe definitions in the source.

### Drive multiple layers with one control

Open [Arcane Charge](../examples/vfx/arcane-charge.vfx). Under **Parameters**,
choose **charge** and drag the **Preview** slider. The orb grows, the seal
brightens, more sparks rise and the ribbons turn faster. Choose **release**
under **At start** and replay to see the shockwave and burst. Adjust **tint**
and **drift** to change the palette and the acceleration of the sparks.
**Reset selected** restores the current parameter and preserves the other
preview overrides. **Reset all** clears all preview values. **Default** changes
the asset.

![Two simultaneous Arcane Charge instances. The orange instance on the right fires release.](../img/vfx-charge.png)

1. Pick **Float**, **Color** or **Vector** and click **+**. Give the
   parameter a unique name. Float controls need a range and a default.
2. Select a layer. Expand **Parameter bindings**, choose a **Property**
   and select a compatible parameter. Repeat on other properties and layers.
   Each property accepts one binding. Disconnect bindings before deleting
   a parameter. Renaming updates references within this effect.
3. Save and place the effect on the Stage. Select an instance to change
   its values in **Details**. Press Enter or leave a numeric field to commit
   the edit. Use the reset arrow to inherit that parameter's default again.
   Only overrides are stored on the entity. Renaming a parameter requires
   updating any Stage overrides and gameplay code that use the old name.

In source, declare up to 128 controls in the effect's `parameters` array.
For example, `{"name":"charge","type":"float","min":0,"max":2,"default":1}`
defines a multiplier. Put `"bindings":[{"parameter":"charge","target":"rate"}]`
on any layer with a positive base rate. Budget capacity for the maximum
rate. Both the validator and `vfxcheck` include the declared upper bound.

| Type and default field | Layer targets | Behavior |
|---|---|---|
| `float`, `default` in a nonnegative range | `rate`, `size`, `opacity`, `emission`, `speed`, `motion.0.strength` | Multiply the authored value. Rate affects continuous births. Speed scales initial velocity and spread. Motion indices start at zero. |
| `color`, `color` as linear RGBA in [0,1] | `color` | Multiply the color curve and opacity, including live particles. |
| `vector`, `vector` as XYZ | `offset`, `velocity`, `acceleration`, `target` | Replace the property. Target is relative to a beam without an aim anchor. A world-space `SetTarget` takes priority. |

Use [Lua or MCP](../engine/automation.md#drive-exposed-parameters) to inspect
bindings, try values and capture a frame. For a Stage effect, pass an object
such as `fields={Id=assetId, Parameters={charge=1.5, drift={-0.65,0,0}}}`.

### Time the layers

The timeline shows additive layers in purple and weighted layers in brown.
Bright ticks show the first 32 authored bursts of the first cycle. Click a
track to seek or drag it horizontally to change its delay. The layer keeps
its marker reference and cannot start before that marker. Expand the timeline
with the double chevron beside the speed control. Scroll to see more tracks.

Scrub to a time, type a name under **Markers** and click **Add**. Choose that
name in a layer's **Start at** or **Burst at** field. Click a marker name to
jump to it. Type a new time in seconds or press **Set** to move the marker
to the playhead. Linked layers follow it. A referenced marker cannot be
removed until its references are cleared, including references in recipes.

**Loop** switches between repeating the preview range and stopping at its
end. The range includes one cycle of looping layers, the tail of finite
layers and five seconds for continuous emission after its start. The speed
button cycles through 0.25×, 0.5×, 1× and 2×. Step buttons advance or
rewind by one 60 Hz tick. Backward seeks and committed edits replay the
seeded simulation from the start, spreading long seeks across frames.

VFX has its own camera with the same navigation controls as Stage.
Opening an effect frames it once, leaving you free to pan, orbit and zoom.
Choose **Frame** to fit the visible layers again after editing. The fit
estimates the extent of motion, so a late burst or a very large effect
may need a manual zoom adjustment.

Each time you enter VFX, the environment starts at **Empty** with the grid
off. Choose **Floor** for a lit surface, **Auto floor** to add it only for
decals, lights, distortion or depth collisions, or **Stage** to see the
current scene without editor gizmos. **Follow selection** controls where
the effect plays independently of this menu.

Click **Night** to cycle through studio and daylight backgrounds. Exposure,
grid visibility and **Reverse wind** are preview controls. To save a wind
direction, edit the three **Wind** fields. Comparison pauses the preview and
shows the original with its authored wind and all layers visible.

## Direct an AI in the live editor

Enable MCP in the editor, open the effect in VFX and have the agent inspect
`vfx.current`. The [Lua and MCP workflow](../engine/automation.md#author-effects)
edits the unsaved document by layer name. Ask for a contact sheet at specific
times, a variation to compare, or a profile of dropped particles by layer.
An in-place preview becomes one undo step. Disk writes require a separate
save grant and an explicit save. The [example](../examples/automation/vfx.lua)
creates a three-layer spell without saving it.

## Edit the source alongside the preview

Copy [campfire.vfx](../../src/vfx/campfire.vfx) into your project's
`Content` folder and open the imported effect in the Content workspace.
Keep VFX open while you or an AI edits the project copy. The preview watches
the source every 250 ms when no field or drag is active. A valid external
revision replaces a clean document and its history, preserving the preview
time and pause state. If compilation or texture binding fails, the previous
preview stays available. The status line and editor log report the error.

An asterisk marks unsaved changes. If the disk version also changes,
**Save** refuses to overwrite it. Choose **Save copy** to keep your draft
as a separate asset or **Reload file** to discard your edits. The built-in
demo has no watched source until saved. Changing the effect name leaves
the current file path and Content ID intact.

Try changing `wind` to `[-1, 0, 0]`. On the Smoke layer, add
`"appearance": {"opacity": [0, 0.12, 0.09, 0.045, 0]}` to halve the plume's
opacity. On Sparks, set `"rate": 50` and `"capacity": 136` so the
longest-lived sparks have room. Each layer has its own stream of random numbers
derived from the effect seed and layer name, so edits to smoke leave the
other layers reproducible.

Drag an effect asset onto a stage to place it. By default the emitter follows
the entity's world position. Beam and ribbon heads follow the source. Trail
samples and other particles stay in world space. Choose **Local** for layers
that should move with the entity throughout their lives. The campfire's
firelight is a glow sprite. The logs, stones and forest in the integration
scene are test geometry and are separate from the effect.

## Compose a spell

Choose [Double pulse](../examples/vfx/double-pulse.vfx) in **Effect library**.
The spiral rises first. Move the
`release` marker to shift both shockwaves together while keeping the second
ring 0.15 seconds behind the first. Use **Restart** to replay the one-shot.

```json
{
  "version": 1,
  "name": "Double pulse",
  "markers": {"release": 0.6},
  "layers": [
    {"name": "Charge", "recipe": "builtin/spiral"},
    {"name": "Front", "recipe": "builtin/shockwave", "emission": {"at": "release"}},
    {
      "name": "Echo", "recipe": "builtin/shockwave",
      "emission": {"at": "release", "delay": 0.15},
      "appearance": {"color": ["#bcffff", "#187dec"], "emission": 1.2}
    }
  ]
}
```

| Recipe | Go constructor | Playback |
|---|---|---|
| `builtin/spiral` | `vfx.Spiral(name)` | Three bursts of orbiting sparks |
| `builtin/shockwave` | `vfx.Shockwave(name)` | One expanding ring on the XZ plane |
| `builtin/smoke` | `vfx.Smoke(name)` | Continuous wind-sensitive plume |
| `builtin/sparks` | `vfx.Sparks(name)` | Falling embers with repeating bursts |
| `builtin/beam` | `vfx.Beam(name)` | A two-second beam with a movable endpoint |
| `builtin/ribbon` | `vfx.Ribbon(name)` | Orbiting trails with 24 ticks of history |
| `builtin/mesh` | `vfx.Mesh(name)` | Tumbling gems or a chosen mesh |
| `builtin/decal` | `vfx.Decal(name)` | A projected impact ring |
| `builtin/distortion` | `vfx.Distortion(name)` | Rising heat shimmer |
| `builtin/light` | `vfx.Light(name)` | A warm point light pulse |

For a custom recipe, put a complete layer without its `name` in the top-level
`recipes` object. Give each instance its own unique name. In
[Violet Ascension](../examples/vfx/violet-ascension.vfx) the `rising-core`
recipe keeps the rising light's core and halo together. Changing its
`velocity` moves both. Changing the halo's `appearance.size` affects only
the halo.

* Overrides replace individual fields, including zero and false. Within
  `appearance`, `collision` and `emission`, unspecified fields keep their recipe values.
  Arrays and flipbook layouts replace the entire old value. Use `"motion": []`
  to remove inherited motion.
* Local recipe names cannot start with `builtin/`. Recipes cannot reference
  other recipes. The compiler checks unused recipes too. Only instantiated
  layers consume playback capacity.
* `emission.at` selects a marker measured from effect start. Add `delay` to
  postpone the first cycle. In a burst, `at` uses the same marker value
  measured from **each cycle's start**. Add `time` for a later burst. Using
  the same marker in both places adds its value twice.
* Marker times and offsets are nonnegative seconds. Each sum must be at
  most 3,600 seconds and is rounded once to a 60 Hz tick. Each source can
  define 128 markers and 128 recipes. Each layer can schedule 4,096 bursts.

## Check an effect without a GPU

The [JSON Schema](../../src/vfx/effect.schema.json) provides completions
and field descriptions. This checkout associates it with `*.vfx` in VS Code.
In another project, associate `*.vfx` with JSON and point your editor at a
local copy of the schema. You can also set `"$schema"` on the effect.
Kaiju never fetches this location. Go tools can call `vfx.Schema()`.

From `src`, run the same compiler as the editor to resolve recipes, check
marker references and inspect the reserved capacity.

```powershell
$env:CGO_ENABLED = '0'
go run ./tools/vfxcheck -library
go run ./tools/vfxcheck -library -json skyfall magma-vent
go run ./tools/vfxcheck -library -expand double-pulse
go run ./tools/vfxcheck ./vfx/campfire.vfx ../docs/examples/vfx/violet-ascension.vfx
go run ./tools/vfxcheck -json ./vfx/campfire.vfx
go run ./tools/vfxcheck -expand ./vfx/campfire.vfx
```

Invalid files produce diagnostics on stderr and a nonzero exit status.
`-json` prints a report per valid input with the file, layer budgets and
texture and mesh references, logical particle capacity and expanded
`renderCapacity`. `vfx.Validate(data)` gives Go callers the same information.
Asset existence is checked when binding to a project.

The peak estimate counts continuous births and the densest overlapping
bursts, including across loop boundaries, assuming maximum lifetime. A
lower capacity produces a warning because intentionally dropping births
is allowed. Adjust the affected layer or keep that limit.

`-expand` prints a standalone source to stdout. This is useful for inspecting
inherited values or freezing built-in defaults. Keep the original if you want
to continue editing shared recipes. Expanded output preserves marker references
and drops the recipe definitions and `$schema`.

## Compose in Go

```go
// Import kaijuengine.com/vfx and kaijuengine.com/matrix.
front := vfx.Shockwave("Front")
front.Emission.At = "release"
echo := front.Clone("Echo")
echo.Emission.Delay = 0.15
echo.Appearance.Color = []string{"#bcffff", "#187dec"}
echo.Appearance.Emission = 1.2
spell := vfx.NewEffect("Double pulse", vfx.Spiral("Charge"), front, echo)
spell.Markers = map[string]matrix.Float{"release": 0.6}
plan, err := vfx.Compile(spell)
```

`vfx.Decode(data)` reads a validated source into an editable `Effect`.
`NewEffect`, `Add` and `Clone` copy the layer's curves, motion and bursts.
Use `layer, ok := spell.Layer("Echo")` to edit by exact name. Look it up
again after changing the layer list. Call `spell.Encode()` for deterministic,
validated JSON. Compile after edits to create a new plan. Existing players
keep their baked data. [Runnable Go example](../../src/vfx/author_test.go).

## Version 1

An effect is a JSON object with a name, version, optional seed and wind, and
one or more uniquely named layers. The old emitter array format and stage
binding were removed. Reauthor existing effects and replace their bindings.
Field names are case-sensitive. Duplicate keys, unknown fields, nulls and
wrong-length vectors are errors.

```json
{
  "version": 1,
  "name": "Drifting sparks",
  "seed": 715,
  "wind": [1.2, 0, 0],
  "layers": [{
    "name": "Embers",
    "capacity": 80,
    "rate": 32,
    "lifetime": [0.58, 2.4],
    "radius": 0.28,
    "velocity": [0, 2.2, 0],
    "spread": [0.75, 0.91, 0.44],
    "acceleration": [0, -1.2, 0],
    "windResponse": 0.75,
    "appearance": {
      "shape": "spark",
      "size": [0.036, 0.022, 0.004],
      "aspect": 3.2,
      "color": ["#ffda68", "#ff760b", "#ef2302"],
      "opacity": [1, 0.88, 0],
      "emission": 2.6
    }
  }]
}
```

| Field | Meaning |
|---|---|
| `capacity` | Maximum live sprites. Excess births are dropped without a backlog. |
| `rate` | Births per second. Omit or use zero for layers driven entirely by bursts, distance or events. Fractional births carry across ticks and loops. |
| `ratePerUnit` | Additional births per world unit of emitter travel. |
| `collision` | Sweep particle centers against a plane, sphere, box, scene query or the visible depth buffer. |
| `events` | Up to 16 incoming [secondary emission rules](#collisions-and-secondary-emission), plus any scheduled births. |
| `eventBudget` | Per-layer limit on secondary births per tick. Zero uses the smaller of 4,096 and capacity. |
| `space`, `attach`, `aim` | [Simulation space and attachment points](#follow-a-moving-source). |
| `inheritTransform`, `inheritVelocity` | Apply rotation and scale at birth, and add a fraction of the emitter velocity. |
| `lifetime` | Positive minimum and maximum seconds, up to 3,600. |
| `offset`, `radius` | XYZ displacement from the emitter and radius for round shapes. A box uses the radius as its half extent. Paths and meshes carry their own coordinates. |
| `emission.shape` | Uniform XZ `disk` (default), XZ `ring`, `sphere` surface, solid `ball`, `path`, `box` or triangle [surface](#emit-from-a-mesh). |
| `velocity`, `spread` | Initial XYZ units per second and independent random half-ranges. |
| `acceleration`, `windResponse` | XYZ units per second squared plus the effect wind multiplied by the layer response. |
| `appearance.shape` | `flame`, `glow`, `smoke`, `spark`, `orb`, `sigil`, `sprite`, `arc`, `shockwave`, `shard`, `beam`, `ribbon`, `mesh`, `decal`, `distortion` or `light`. Flames and sparks follow projected velocity. |
| `appearance.blend` | `weighted` (default) for smoke, fire and translucent surfaces, or `additive` for emitted light. |
| `appearance.softDistance` | Fade within this view-space distance of opaque surfaces, in world units. Zero disables fading. Positive values range from 0.0001 to 1,000. |
| `appearance.texture` | Project texture ID or [built-in mask](../engine/vfx_materials.md). Required for `sprite`. Sprites, meshes and decals use RGBA. Other procedural shapes use the red channel as a mask. Lights have no texture. |
| `appearance.flipbook` | Optional `columns` and `rows` from 1 to 32 each. Plays the texture's cells from left to right, top to bottom, once over the particle's life. |
| `appearance.size`, `aspect` | Width keys in world units and height divided by width. Default aspect is 1. |
| `appearance.color`, `opacity` | RGB hex keys and optional opacity keys from 0 to 1. Default opacity is 1. |
| `appearance.emission` | RGB multiplier. Omitted or zero uses 1. |

The compiler bakes 1–256 values per curve into 256 samples shared by CPU
and GPU playback. A plan supports up to 128 layers and 4,194,304 reserved sprites.
The simulation advances at 60 Hz and limits catch-up to 250 ms per call.

### Time a curve or gradient

Keys default to evenly spaced linear interpolation. To make sparks flare
quickly and fade slowly, try these fields inside `appearance`.

```json
{
  "size": [0, 0.18, 0.01],
  "sizeKeys": [
    {"time": 0, "ease": "bezier", "handles": [0.2, 0, 0.3, 1]},
    {"time": 0.15, "ease": "smooth"},
    {"time": 1}
  ],
  "sizeRange": [0.4, 1],
  "color": ["#ffffff", "#ff9955", "#c63106"],
  "colorKeys": [{"time": 0}, {"time": 0.25}, {"time": 0.9}]
}
```

Supply one entry per value in `sizeKeys`, `colorKeys` or `opacityKeys`.
Times strictly increase from birth (0) to death (1). End values hold
outside the keyed interval. Each key controls the segment to its right.
Choose `linear`, `step`, `smooth`, quadratic `in` or `out`, or `bezier` with
two time and blend pairs `[x1,y1,x2,y2]` in the unit square. Leave easing
off the last key. When replacing values in a recipe or Lua patch, replace
their timing too if the count changes. Use `[]` to restore even timing.

**Scale range** sets `sizeRange` or `opacityRange`. Each particle keeps a
seeded multiplier between the two ordered values in [0, 1] for its whole
life. Use [1, 1] for full strength. [0, 0] clears an inherited range.

### Emit from a mesh

Choose `surface` in the spawn selector, then **Bake project mesh**.
Inspect individual triangles with **Go to face** and edit the three
vertices. **Normal speed** adds launch velocity along the face normal.
Winding determines the direction. A negative value reverses it. For a
cube, choose `box` and set a positive layer radius.

`emission.triangles` stores consecutive triples of XYZ points relative to
the layer origin, up to 65,536 triangles. The compiler skips zero-area
faces and requires at least one usable face. Births sample by area in
constant time using a table prepared at compilation. The saved effect
contains a static snapshot. Bake again after editing the source mesh.
Go callers can assign the result of `effects.BakeSurface(host, id)` to
`Emission.Triangles` and set `Emission.Shape = "surface"`.

## Collisions and secondary emission

Open **Silver Rain** and solo **Silver threads**, **Ripples** and **Rebound**.
Pause and step forward one tick at a time. On **Silver threads**, open
**Collisions** and change **Center** Y to 1. The drops now hit an invisible
surface one unit higher. Each contact emits a ring and spray at that point.
The source keeps simulating even when you solo only the receiving layer.

To add this behavior to another effect, choose **Plane** under **Collisions**
on the falling layer. On the splash layer, open **Receive events**, click
**+**, choose **Collision** under **Emit on** and select the falling layer as
**Source**. Set **Count** to the number of particles per hit. Clear any
scheduled rate and bursts if only impacts should produce splashes.

The receiving layer owns the rules. This example listens to a layer named
`Drops` with a collider. Its offset lifts the ring slightly above the surface.

```json
{
  "name": "Rings", "capacity": 64, "lifetime": [0.4, 0.4],
  "offset": [0, 0.01, 0], "eventBudget": 16,
  "events": [{"on": "collision", "source": "Drops", "count": 1}],
  "appearance": {
    "shape": "shockwave", "blend": "additive", "color": ["#80ceff"],
    "size": [0.04, 0.5], "opacity": [1, 0]
  }
}
```

### Choose an event

| `on` | When and where the receiving layer emits |
|---|---|
| `birth` | At each new source particle's position. |
| `death` | At expiration or a killing collision. Listening for both collision and death can produce two emissions at one contact. |
| `collision` | At each swept contact. The source needs a collider. Velocity inheritance uses the incoming velocity. |
| `threshold` | Once when each source particle reaches a fraction of its lifetime. Use `"threshold": 0.5` for halfway. The fraction must be strictly between 0 and 1. |
| `distance` | Every `threshold` world units along each particle's path. A positive spacing can produce multiple interpolated points in one tick. Use `ratePerUnit` instead for travel by the emitter. |
| `trigger` | At the effect's source on the next tick after a matching `Trigger` call. Use `name` instead of `source`. |

Every rule needs a positive integer `count`. For particle events, set
`source` to the exact layer name and optionally add `inheritVelocity` from
0 to 1 to the rule. The receiver adds its own velocity, spread and spawn
offsets. A trigger has no incoming velocity. For example,
`"events":[{"on":"trigger","name":"rain","count":6}]` listens for
`fx.Trigger("rain")` on a Go playback. Select **rain** under **At start**
to fire once each time the editor replays tick zero. The selection stays
out of the saved asset. Try the [Lua example](../examples/automation/vfx-events.lua)
to preview and profile a triggered shower.

Rules fire on the same simulation tick as their source event, independently
of the receiver's rate, delay and loop. Sources can appear later in the file.
The compiler rejects cycles across events and attachments. Use world space
for sources, receivers and colliders. Beams and ribbons cannot supply
particle events or use colliders. Receivers use the source attachment,
without emitter transform inheritance, emitter velocity mix or `ratePerUnit`.

### Keep bursts within budget

CPU playback reserves a queue per receiving layer. All rules on the layer share
`eventBudget`, measured in **particles per tick**. Omit it or set it to
zero to reserve the smaller of the layer capacity and 4,096. To override it,
choose a value from 1 through the layer's capacity. For example, six hits
requesting eight droplets each need a budget of at least 48 to fit in one
tick. Reserve enough capacity to include older droplets still alive. Either
limit can drop births. Check the dropped count in the editor or `vfx.profile`.
Queued triggers reserve budget first. At spawn time scheduled births get
capacity first, followed by triggers and then events from particles. Excess
births are discarded immediately. They never spill into the next tick.
The `vfxcheck` peak estimate covers scheduled births. Event demand depends
on runtime input and the report lists the event budget separately.

`Stop` cancels queued and future event births while existing particles drain.
`Restart` clears pending triggers and re-enables emission. An idle trigger-only
effect can report `Finished()` until you fire it. Keep the lease if more
triggers will arrive.

### Choose a collision surface

Set `collision.shape` on the source. The sweep tests the particle center
from its previous to its next position, independent of sprite size. Built-in
surfaces use absolute world coordinates. An initial overlap can escape.

* `plane` passes through `center` and faces `normal`, defaulting to +Y.
  A drop crossing from the facing side generates a hit.
* `sphere` uses `center` and a positive `radius`.
* `box` uses `center` and three positive axis-aligned `halfExtents`.
* `depth` uses the active view's opaque depth buffer for GPU bounce or slide.
  Choose **Floor** or **Auto floor** to give the preview a collision surface.
  CPU playback uses the scene query. Try [Ember Rain](../examples/vfx/ember-rain.vfx).
* `scene` calls a synchronous game query. Engine playback uses active stage
  physics by default. A standalone `vfx.Player` or headless preview has no
  scene query by default. Without a query the particle passes through.

Choose `response` **kill** (default), **bounce** or **slide**. On bounce,
`restitution` is the fraction of normal speed retained. On bounce and slide,
`friction` removes a fraction of tangential speed. Both range from 0 to 1.

For terrain, bind a height grid once per lease. The samples are row-major
Y offsets from the grid origin and the two cell spacings run along +X and +Z.

```go
terrain := vfx.HeightField{
    Width: 2, Height: 2, Heights: []matrix.Float{0, 0, 0, 1},
    Origin: matrix.Vec3{-5, 0, -5}, CellSize: matrix.Vec2{10, 10},
}
fx.SetCollisionQuery(terrain.Sweep)
```

Alternatively, bind `effects.PhysicsQuery(physics, filter)` for a filtered
stage query or supply a `vfx.CollisionQuery` returning the first `vfx.Hit`
with world position, outward normal and segment fraction in [0, 1].
`vfx.DepthBuffer.Sweep` samples a CPU-readable Vulkan depth image with its
matching view-projection matrix. It performs no GPU readback. It only sees
the nearest visible surface and can bridge edges at silhouettes. Keep the
borrowed data valid during each step. Pass `nil` to disable scene collision.

For procedural surfaces, supply a true signed distance in world units,
positive outside the surface. An overestimate can skip a contact.

```go
field := vfx.SignedDistanceField{
    Distance: func(p matrix.Vec3) matrix.Float { return p.Length() - 1 },
}
fx.SetCollisionQuery(field.Sweep)
```

The sweep uses at most 64 steps and six extra samples for the normal.
`Epsilon` defaults to 0.0001 world units. Initial overlaps, invalid
samples and exhausted traces count as misses. Bind once per lease.
Scene queries execute synchronously on the simulation thread. A custom
query, nested physics shapes or physics recording can allocate.

## Advanced rendering

### Follow a moving source

Open [Comet Trail](../examples/vfx/comet-trail.vfx) and turn on **Move source**.
The star circles once every four seconds at a radius of one world unit.
Solo **Wake** and scrub the timeline to see distance emission. In **Emission**,
halve **Rate / unit** to double the spacing. In **Space and attachment**,
increase **Velocity mix** on **Stardust** to throw sparks farther along the
tangent. The movement is a preview setting. An agent can reproduce it with
`kaiju.vfx.preview{moving=true,time=1.5,playing=false}`.

Choose **Attach to** on each layer. References use exact names and can point
to later layers. Compilation rejects missing layers and dependency cycles.

| `attach` | Emitter origin before this layer's offset |
|---|---|
| `source` (default) | The entity, socket or manually stepped source. |
| `target` | The point supplied by `SetTarget`, falling back to the source. |
| `anchor:palm` | The named world pose supplied by the game, falling back to the source. |
| `layer:Star` | Star's emitter including its offset, even before Star emits. |
| `particle:Star` | Star's live particle. Star must have capacity one. While absent, dependent births are skipped. |
| `end:Conduit` | The beam's endpoint, including any override. See [Helix Conduit](../examples/vfx/helix-conduit.vfx). |

In `"space":"world"`, **Transform** (`inheritTransform`) rotates and scales
the spawn offset, spawn shape and initial velocity at birth. In
`"space":"local"`, the full transform applies throughout the particle's
life, including trail history. Motion and wind run in local coordinates.
Sprite dimensions use the lengths of the local X and Y axes. Billboards
still face the camera. Use local space for a glow that follows a beam tip
and world space for cinders left at earlier points of contact.

`inheritVelocity` adds 0 to 100 percent of the emitter's measured velocity
at birth, expressed as a number from 0 to 1. Distance emission distributes
births along successive sampled positions and keeps fractional distance
across ticks. The first tick establishes a starting point. A teleport counts
as travel. Use `Restart` for a fresh start. Budget extra slots for
`ratePerUnit × maximum speed × maximum lifetime` above the scheduled peak
reported by `vfxcheck`. Excess births are counted and dropped.

To emit along a stationary outline, choose **Path** in the spawn selector.
For example, `"emission":{"shape":"path","path":[[-1,0,0],[0,1,0],[1,0,0]]}`
distributes particles along two sides of a triangle. Repeat the first
point at the end to close it. The path accepts 2 to 128 XYZ points relative
to the layer origin and ignores the radius. Births are sampled uniformly
by segment length. Set a rate or burst for a stationary source.

For a hand effect, set the beam's **Aim anchor** to `focus` and bind the
hand and destination once after initializing the skin.

```go
if !fx.AttachBone(hero, handJointID) || !fx.BindAnchor("focus", &goal.Transform) {
    fx.Close()
    return fmt.Errorf("missing hand joint or focus anchor")
}
hero.OnDestroy.Add(fx.Close)
```

`AttachSocket(owner, transform)` accepts any socket transform. The host
samples attached poses after animation, gameplay and physics. Keep borrowed
transforms alive until detached, cleared or released. For manual playback
use `StepTransform(dt, worldMatrix)`. Use `SetAnchor(name, worldMatrix)` for
an explicit pose and `ClearAnchor(name)` to restore its fallback. Restart
keeps bindings. A new pool lease starts without them.

### Aim and animate a beam

`appearance.target` is a nonzero XYZ offset from the emitter plus the layer
offset. The source follows the emitter and can move under authored motion.
For a helix set both `coil` (radius) and `turns` (signed turns, up to 128
in either direction). Zero both to straighten the beam. Helices rotate once
per lifetime, starting at a seeded phase. Their ends taper to the beam axis.

```go
core := vfx.Beam("Core")
wrap := core.Clone("Helix")
wrap.Appearance.Coil, wrap.Appearance.Turns = .23, -3
wrap.Appearance.Size = []matrix.Float{.05}
plan, err := vfx.Compile(vfx.NewEffect("Link", core, wrap))
if err != nil { return err }
fx, err := effects.New(host, plan)
if err != nil { return err }
// In an update, with world-space endpoints.
fx.SetTarget(destination)
fx.Step(dt, source)
// Call fx.Close() on teardown.
```

`SetTarget` immediately aims every beam on this playback at the same world
point, even when paused. `Restart` keeps that override. `ClearTarget` restores
the individual aim anchors or authored offsets. New pool leases start without an override.
When using `Attach`, let the host step the effect.

### Budget trail history and geometry

`segments` accepts 1–256 or zero for automatic sizing. A straight beam
defaults to one quad. A helix defaults to 16 segments per turn rounded up,
clamped to 4–256. A coiled beam needs at least two. A ribbon records one
position per 60 Hz tick, keeping 16 by default. Its tail tapers and disappears
with its head. Give a ribbon velocity, a moving source or another motion.
The texture's V coordinate runs along the whole strip.

One moving head consumes one logical particle slot. The renderer reserves
`capacity × segments` slots for a strip and one per particle for other
layers, including light controls. The expanded total must fit 4,194,304 slots,
including all leases in an engine pool. Check `plan.RenderCapacity()` when
selecting pool sizes. `Player.Sprites` exposes the logical particles and
`Player.RenderSprites` expands strips into reserved memory on demand.

### Meshes, projection, refraction and lights

* **Mesh** uses a built-in crystal when `mesh` is empty. Choose a primitive
  or project mesh in the inspector, including a named submesh. A centered
  copy fits a unit-diameter sphere before size, aspect and spin. Mesh particles
  use static geometry, directional shading and the layer's texture and curves.
  Reimporting the same asset updates cached particle geometry.
* **Decal** projects onto opaque depth inside a vertical cylinder. Size is
  its XZ diameter and size times aspect is its vertical depth. Position the
  center near the receiving surface. Soft distance fades the vertical edge.
  An optional texture replaces the procedural scorched ring.
* **Distortion** accumulates signed offsets in a separate RG16F attachment
  (four bytes per pixel once allocated). White with emission 8 gives up to
  eight pixels of displacement per axis before opacity, masking and falloff.
  Overlapping offsets add, with a final limit of 64 pixels per axis. The
  compositor refracts the scene after temporal resolve and leaves UI alone.
  Views without visible distortion skip this pass.
* **Light** reserves one unshadowed scene point light per layer. Set capacity
  to 1. Size drives the clustered radius and falloff, emission multiplies
  color, and opacity modulates intensity. The light shares the view's local
  light budget. It contributes only while visible and active. Add a separate
  glow layer for a visible source. Changing a shape to Light in the inspector
  sets capacity to 1 and clears texture and soft depth.

## Materials and depth

Use weighted transparency for layers that obscure the world. Additive layers
draw after the weighted resolve and brighten everything behind them, including
smoke. Both modes depth-test against opaque geometry. Use a small
`softDistance` on sparks and a larger one on broad smoke plumes. Leave it
at zero for a seal that sits just above a floor. The renderer quantizes
positive distances to 20 steps per octave, within 1.8% of the authored value.

To tune the spell, start with the following shapes.

- `sigil` and `shockwave` lie on the XZ plane. The seal turns once per
  lifetime as the outer blades counter-rotate. Animate the wave's size
  from small to large for an expanding impact.
- `arc` draws a branching lightning ribbon. Its endpoints span the height
  of the sprite, centered vertically on the particle. With aspect at most
  one it travels from a random point on a ring to the center above it.
  With aspect above one it fans out from the base instead. The ring radius
  is 33% of the width. Overlap short bursts for an electrical discharge.
- `orb` draws an eclipsed core whose fissure opens near the end of its
  life. Use weighted blending to keep the center dark.
- `shard` spins a faceted 3D crystal about two axes. Increase aspect to
  elongate it and use a ring emitter with a vortex to orbit the seal.

For animated fire, choose **Turbulent flame** in the inspector's **Texture**
menu. Kaiju sets the 4×4 layout automatically. The folder button opens the
project texture picker. For custom sheets, give every cell equal dimensions
and pad the artwork inside each cell for filtering at smaller mip levels.

```json
{
  "shape": "sprite", "texture": "builtin/vfx/flame_turbulent",
  "flipbook": {"columns": 4, "rows": 4},
  "blend": "additive", "softDistance": 0.18,
  "size": [0.4, 1.75, 2.1], "color": ["#ffffff", "#ffa657"],
  "opacity": [0.8, 1, 0], "emission": 1.6
}
```

Custom render passes for the stock VFX shaders must expose `opaque.depth` as
both the read-only depth attachment and input attachment 0. Disable depth
writes. The engine's stock passes already provide these settings.

## Timing and motion

For a pulse of orbiting embers, add this layer to the `layers` array.
The first 32 embers rise from a ring and a second wave follows 0.2 seconds
later. The upward velocity carries them along the vortex axis.

```json
{
  "name": "Orbiting embers", "capacity": 48, "lifetime": [0.8, 1.45],
  "radius": 0.62, "velocity": [0, 1.1, 0], "spread": [0, 0.25, 0],
  "emission": {
    "shape": "ring", "delay": 0.15, "duration": 2, "loop": true,
    "bursts": [{"time": 0, "count": 32}, {"time": 0.2, "count": 16}]
  },
  "motion": [
    {"type": "vortex", "axis": [0, 1, 0], "strength": 3.4},
    {"type": "turbulence", "frequency": 2.8, "speed": 1.1, "strength": 0.8},
    {"type": "drag", "strength": 0.18}
  ],
  "appearance": {
    "shape": "glow", "size": [0.04, 0.12, 0.01],
    "color": ["#fff3ff", "#c566ff", "#572bfb"], "opacity": [1, 0.9, 0],
    "emission": 2.4
  }
}
```

`emission.delay` runs once. Each cycle begins at time zero and ends before
`duration`. Omit duration for continuous emission. Set a positive duration and
`loop: true` to repeat. A burst adds its count to any continuous births on
that tick. Times are seconds rounded to the nearest tick, with a minimum of
one tick for a positive duration. Bursts must precede the end of the cycle
after rounding. A layer with just bursts and no loop plays once. Already
emitted particles live out their lifetimes when the schedule ends.

Up to 16 motion operations run in order before acceleration and wind.

| Operation | Controls |
|---|---|
| `vortex` | Signed `strength` in radians per second. Sets orbital velocity around `axis` through the current emitter plus offset, preserving velocity along the axis. Use a nonzero radius or displacement. |
| `turbulence` | Smooth world-space gusts. `strength` scales acceleration, `frequency` is cells per world unit, and optional signed `speed` is drift in cells per second. An optional integer `seed` varies the field within a layer. |
| `drag` | Exponential damping per second. A `strength` of 0.693 halves free velocity each second. |
| `attract`, `repel` | Accelerate toward or away from `center`. Positive `radius` fades the force linearly to zero at the boundary. Zero gives constant strength at any distance. |
| `curl` | Swirling noise with the same frequency, drift and seed controls as turbulence. Increase frequency for smaller eddies. |
| `oscillate` | Weave along a nonzero `axis`. Strength is amplitude in world units and `frequency` is in Hz, above 0 and up to 30. Each particle has its own phase. |
| `spline` | Follow 2–128 Catmull–Rom control `points` over the lifetime. Each segment takes equal time. Start births at the first point. |
| `morph` | Guide each particle toward a stable seeded choice from 1–4,096 target `points` over its remaining life. |
| `field` | Scale a cube of acceleration vectors in `points` by strength. Set `center` and a positive `radius` for the half extent. The field interpolates between nodes and vanishes outside the box. |
| `flock` | Steer toward nearby particles, align velocities and separate at close range. Use a positive search `radius`. Each tick samples up to 32 candidates from the same layer to bound cost. |

Centers and spline or morph points are relative to the emitter plus layer
offset in simulation space. For spline and morph, strength is a velocity
blend from 0 to 1. Put the operation last at 1 for tight tracking and
keep wind and acceleration at zero. Try the [Silkwing halo script](../examples/automation/vfx-procedural.lua)
to turn drifting sparks into a ring.

A field stores 2–16 nodes per side, with X changing fastest, then Y, then
Z. **Go to node** starts at 1. Grid coordinates start at zero. Changing
the side length resamples the existing field. Go tools can use
`vfx.ResampleField(points, side)` for the same interpolation.

## Go playback

Compile once with `vfx.Parse` for JSON, `vfx.Compile` for Go definitions, or
`effects.Load(host, id)` for imported content. Reserve the number of concurrent
plays you need. The rendering pool has a total budget of 4,194,304 sprites.
Call pool and playback methods on the host thread.

```go
// Import kaijuengine.com/engine/effects, kaijuengine.com/vfx and kaijuengine.com/matrix.
plan, err := vfx.CompilePreset("campfire")
if err != nil {
    return err
}
pool, err := effects.Reserve(host, plan, 8)
if err != nil {
    return err
}
host.OnClose.Add(pool.Close)

fire, ok := pool.Acquire()
if ok {
    fire.Attach(entity)
    fire.SetWind(matrix.Vec3{1.2, 0, 0})
    entity.OnDestroy.Add(fire.Close)
}
```

A lease ends at `fire.Close()`. Stale leases cannot change a later playback.
A standalone effect can use `effects.New(host, plan)`. For manual playback,
call `Step(dt, origin)` instead of attaching an entity. For GPU-free simulations
use `plan.NewPool(count)`, acquire a player, inspect `Sprites(i)` and
`Dropped(i)`, then call `Release()`. Borrow the sprite slice only until the
next mutation. Call `Stop()` to cancel future births and continue stepping
until `Finished()` returns true. One-shots also finish naturally. Return the
lease explicitly or call `Restart()` to play it again.

Both kinds of pool offer three seed choices. `Acquire()` keeps the authored
seed for synchronized playback. `AcquireInstance()` chooses a fresh random seed
for each lease, useful for a row of campfires. Record `fire.Seed()` before
closing a lease and pass it to `AcquireSeeded(seed)` to replay that variation.
An explicit seed, including zero, works like the same seed in the source file.
Restart keeps the lease's seed. For reproducible results, use the same CPU or
GPU execution path and the same sequence of inputs.

`effects.Reserve` uses the host's worker pool. A standalone CPU pool runs
serially unless you call `pool.SetThreads(threads)` with a started
`*concurrent.Threads`. Call from outside worker jobs and finish stepping
before shutting down the workers. Pass nil to switch back to serial execution.
The fixed tiles keep random draws and compaction order independent of worker
count. Small layers stay on the calling thread. On amd64, layers without
motion operations can use SSE2 for wind, acceleration, retirement and curve
sampling. Use `go test -tags=purego ./vfx` to exercise the portable fallback.

### Control an instance from gameplay

Both `vfx.Player` and `effects.Playback` support typed controls. For a
playback named `spell` created from `vfx.CompilePreset("arcane-charge")`,
update values on the host thread before stepping. Call `Trigger` once on
release. An attached instance steps automatically.

```go
spell.SetFloat("charge", 1.5)
spell.SetColor("tint", matrix.Color{1, .25, .04, 1})
spell.SetVector("drift", matrix.Vec3{.8, 0, 0})
spell.Trigger("release")
```

Use `plan.Parameters()` during setup to discover controls. The typed
setters return false for an expired lease, unknown name, wrong type or
invalid value. Writes take effect together at the next fixed tick.
`Restart()` preserves overrides. `ResetParameters()` restores all defaults
without rewinding. Each new lease starts with defaults. For tooling,
`vfx.ParameterValues.Apply` validates and replaces a complete set of
overrides. Use the typed setters for allocation-free frame updates.

## GPU execution

Open [Solar Wind](../examples/vfx/solar-wind.vfx) and scrub to 3 seconds.
Select **Magnetic equator**, **Polar jets**, then **Photosphere**. The
status line shows the selected layer's execution path alongside the totals
for the effect. On a supported device the disk uses GPU compute, the jets
use GPU analytical motion and the small core uses CPU particles. The draft
and saved asset use the same fields on all three paths. Additive layers
need a visible background. The editor supplies a sky. In a game with no
opaque geometry, set a sky environment with positive exposure on the view
or set an opaque `RenderViewOptions.WorldBackground` when creating it.
Stage viewports use a neutral background when the scene has no sky.

`effects.New` and `effects.Reserve` select GPU execution for eligible layers
with at least 16,384 drawable slots. For ribbons this includes the
segments per head. For compatible pooled layers, the threshold applies to
the entire pool when each lease has at least 32 slots and at least one
slot per retained history tick. This keeps sparse, long-lived layers from
spending more on history uploads than on CPU sprite uploads.

World-space translation from an attachment uses the existing GPU tick
history. Local simulation, inherited rotation, scale or velocity, distance
emission, path, box and surface shapes and the single head read by a
`particle:` attachment use CPU simulation, as do non-default size or
opacity ranges. Standalone plane, sphere, box or depth bounce and slide
layers can use GPU simulation. See [GPU collisions](../engine/vfx_gpu_collision.md)
for the exact fallback conditions. [GPU event graphs](../engine/vfx_gpu_events.md)
support chains, branches and joins with fixed lifetimes. On ordinary
layers all eleven motion operations, timed curves and gradients
preserve GPU eligibility. Other eligible layers can still run on the GPU. A local layer
reserves an extra world-space sprite per slot at pool creation so the renderer
can read the transformed result without allocating or changing simulation state.

| Path | Selection | Work on each rendered view |
|---|---|---|
| Analytical | No motion operations or collisions, zero wind response, constant acceleration, lifetime up to 4,096 ticks | Recreate each birth from its serial and evaluate position and velocity at the current age. |
| Compute | Wind response, bound acceleration, motion operations or supported contacts, lifetime up to 240 ticks | Keep position and velocity on the device. Apply the motion stack in authored order, then wind, acceleration and collision response. |
| CPU | Other layers, including beams, non-ballistic ribbons, lights, distortion and decals | Run the fixed-step simulation and capture visible instances. |

Meshes and shards use the same 64-byte GPU instance format as sprites.
For fixed-lifetime ballistic ribbons with no bindings, each GPU invocation
reconstructs one segment from the recorded emitter origins. The newest
endpoint follows the source and older points stay behind. Density controls
sample whole trails. A hard cap below one trail keeps its newest segments.

Rate, offset and appearance bindings preserve GPU eligibility. A binding
to speed, velocity or a motion strength selects CPU simulation for that layer.

For manual control, use `effects.ReserveCPU(host, plan, count)` or
`effects.ReserveGPU(host, plan, count)` and acquire a playback from the pool.
The latter also considers small layers. A pool of up to 4,096 leases can
reserve up to 64 GPU groups and 262,144 total history ticks (8 MiB),
selected in layer order. The remaining layers
run on the CPU. A missing compute shader or unsupported device also selects
CPU playback. Check `playback.LayerExecution(i)` for the actual path.
The same information is available in the live editor via
`kaiju.vfx.current().execution`, keyed by layer name.

When upgrading a project, refresh the stock compute modules together.
The engine selects `vfx.comp.spv`, `vfx_advanced.comp.spv` (procedural
motion and flocking), `vfx_variable.comp.spv`, `vfx_event.comp.spv`,
`vfx_schedule.comp.spv` (event admission and indirect dispatch),
`vfx_collision.comp.spv`, `vfx_depth.comp.spv`,
`vfx_ribbon.comp.spv`, `vfx_pool.comp.spv` or `vfx_pool_variable.comp.spv`
for each group.

For many copies of an effect, reserve one pool and call `AcquireInstance`
for each independent seed. Fixed or variable lifetimes with shared style curves,
no strips, collisions or event rules, at most 1,048,576 combined slots and only
ballistic motion, wind, drag, turbulence or vortex use one group across
leases. The renderer packs a 48-byte directory entry per active lease and
draws all of them in one indirect draw per pass. Muting or recycling a lease
leaves every other lease's simulation slots in place. Other layers use
one group per lease.

Different effects share a device-wide allocator. State and indirect
output buffers up to 1 MiB occupy aligned ranges in 2 MiB blocks.
Ranges are reusable after the in-flight frame fences complete. The
allocator keeps one spare block. Larger buffers retire independently.

The CPU retains the 60 Hz birth schedule and exact live and dropped counts.
It copies the baked layer parameters and a ring of birth ticks into a
snapshot for each view. A one-second layer uploads 11,072 bytes per full
snapshot at any population. The GPU writes the visible prefix and indexed
indirect command together. Playback needs no readback. Each group uses one
device-local output shared across frame slots and cameras.
The graphics queue orders indirect and vertex reads before the next write.
The output uses 32 bytes for the command header plus 64 bytes per drawable
sprite. Each frame slot still has its own small mapped input buffer.
Stateful layers also reserve 48 bytes per logical slot for simulation.
Analytical layers use a single 48-byte placeholder. Consecutive cameras
with identical snapshots reuse the draw. Different frusta repeat visibility
compaction while reusing state advanced to the same tick.
Buffers are allocated on first use and retired
through the renderer's fence queue.

Spline controls, morph targets and field vectors use a table at the end
of a device-local input buffer shared across frame slots and cameras.
The renderer uploads the table once and updates the tick prefix. Each
point costs 16 bytes, with the table rounded up to a multiple of 32 bytes.
Flocking adds 1,536 bytes of device storage per group for up to 32 sampled
neighbors. One workgroup snapshots the sample before the update so every
workgroup reads the same positions and velocities. Sample indices rotate
in birth order on the GPU. CPU compaction can give a different ordering.

Device storage and dispatch limits apply to each selected layer. If a layer
exceeds them, the pool falls back to CPU playback. Check `LayerExecution`
before sizing a large scene. On devices with a 128 MiB storage buffer limit,
a single output for 2,097,152 sprites exceeds the limit by the 32-byte
header. Split the layer or set a smaller draw limit. A full 4,194,304-slot
stateful layer needs 192 MiB of simulation storage even with a draw limit.

Hiding a layer or skipping a view stops dispatches. Analytical layers
also skip whole leases when every live tick's spawn and motion bounds
fall outside the camera. Event receivers and ribbons retain per-instance
culling. The birth clock keeps running while offscreen. On return the stateful
path replays missing ticks for survivors using recorded emitter positions
and wind. A long gap can make the first visible frame more expensive.
Restart invalidates prior state even when the new serials match.

Flocking replays a whole population one tick at a time. Gaps within the
retained lifetime include neighbors that died during the gap. A new group
or longer gap starts from the oldest retained births. Earlier neighbors
are unavailable, so a long-hidden flock can diverge from continuous playback.

GPU randomness is repeatable from the effect seed, layer name and birth
serial. It uses a different generator from CPU playback, so individual
random positions, velocities, phases and spins can change when switching
paths. Use `plan.NewPool` for CPU-readable sprite data. At the lower level,
`plan.NewGPUPool(count, minCapacity)` exposes GPU layer snapshots through
`player.GPUStream(i)`. Those layers return nil from `Sprites` and
`RenderSprites`. Use `player.Live(i)` to count either kind.

### Variable lifetimes and secondary emitters

Use a range such as `"lifetime": [0.5, 1.5]` to stagger the end of a
burst. The GPU path divides that range into equal intervals, one for each
accepted birth on the tick. A seeded offset picks a duration inside each
interval. Even a single burst covers the range evenly. The CPU path samples
lifetimes independently, so the two paths can give different live counts
and capacity drops for the same seed.

The scheduler orders each tick's births from longest to shortest life.
It can find the survivors with a binary search per tick, keeping one
32-byte record per tick up to the maximum lifetime. The GPU maps those
survivor counts back to the original birth serials. Under heavy turnover,
an older particle may outlive its state slot. The GPU then reconstructs
its motion from birth. Leave capacity for your longest-lived particles
to reduce this extra work. Analytical and stateful layers can both use
ranges. Flocking, ribbons and GPU event graphs need a fixed lifetime.

For example, add this layer to scatter two sparks when each particle
in a fixed-lifetime layer named `Comets` expires. Set `on` to `birth` to
scatter them at launch instead.

```json
{
  "name": "Sparks", "capacity": 32768, "lifetime": [0.6, 0.6],
  "eventBudget": 8192,
  "events": [{"on": "death", "source": "Comets", "count": 2, "inheritVelocity": 0.4}],
  "spread": [2, 2, 2], "acceleration": [0, -4, 0],
  "appearance": {"shape": "glow", "color": ["#fff8ce", "#ff6820"], "size": [0.1, 0]}
}
```

Add `birth`, `threshold` or `death` rules to branch and rejoin layers.
Any layer can also emit from a rate, bursts or named triggers. Use fixed
lifetimes throughout the graph and keep sources analytical. The last
generation can use wind and any per-particle motion except flocking.

The compiler can put admission and indirect dispatch on the GPU for fixed
graphs whose maximum demand fits the layer capacities. Select a layer and
look for **GPU events** in the transport, or check
`kaiju.vfx.current().gpuScheduledLayers` in the live editor. Other supported
graphs use host counts and budgets. The GPU finds each child's parent and walks back
through earlier generations to recover position and inherited velocity.
This works even when a source is hidden or has already drained. See
[GPU event graphs](../engine/vfx_gpu_events.md) for limits and the
[Echo Crown](../examples/vfx/echo-crown.vfx) example.

### Limit GPU work and adapt to load

Use `effects.Reserve` for full density. To adjust dense GPU layers as
frame times change, give their pool a budget.

```go
pool, err := effects.ReserveBudgeted(host, plan, 1, effects.Budget{
    MaxDrawPerLayer: 1 << 20,
    TargetGPUFrame:  14 * time.Millisecond,
    TargetCoverage:  2,
    MinPercent:      35,
})
if err != nil { return err }
host.OnClose.Add(pool.Close)
```

* `MaxDrawPerLayer` caps draw candidates and output storage separately
  for each GPU layer, lease and camera. Zero reserves full capacity. A layer
  with 4,194,304 live particles and the limit above reserves 64 MiB of
  sprite output instead of 256 MiB, plus the same header. Independent
  motion skips unselected particles. A flock still simulates every
  neighbor and selects the visible subset in a separate draw preparation pass.
* `TargetGPUFrame` enables feedback from completed GPU timestamps covering
  the whole rendered scene. Set it to zero to keep a fixed budget. The
  controller reduces density after three over-budget samples, waits ten
  samples after a change and restores density in five-point steps after
  24 samples with at least 20% headroom. Missing or incomplete timestamps
  leave quality unchanged. Other GPU work can keep the frame over budget.
* `TargetCoverage` gives each GPU layer in each lease a projected area
  target per camera. A value of 2 allows about two screens of overlapping
  particles. A close camera seeing four screens requests 50% density. A
  distant camera seeing one screen can keep 100%. Zero disables this work.
  The estimate uses up to 64 samples of birth positions and baked sprite
  sizes. Motion away from the emitter, transparent edges and occlusion
  can make the actual shaded area different.
* The tighter of the pool and coverage requests wins before layer priority
  and the `MinPercent` floor (default 25) apply. Both can raise the result
  above the coverage target. The hard draw cap always applies.
  `pool.QualityPercent()` reports the pool request.
  `playback.LayerQualityPercent(i)` includes priority and excludes per-camera
  adjustments. Sampling rounds down in blocks before frustum and opacity culling.
  At fewer than 256 requested candidates, sampling takes evenly spaced
  positions in the live interval. Larger samples use stable birth serials.
* Skipped particles still count in `LayerStats`. Restoring density can cost
  extra compute on a stateful layer while it replays missed ticks. Births,
  deaths and the seeded motion of surviving particles stay unchanged.
  The shader boosts additive energy or weighted opacity up to a factor of
  four to approximate the original brightness. Sparse effects can visibly
  change. CPU layers and CPU fallback keep full density and storage.

In **Emission → GPU priority**, set decorative particles to **Background**
to thin them first. **Normal** follows the pool by default. **High** begins
thinning only after Background reaches the floor. **Critical** keeps its
full capped count, which may prevent the pool from meeting its target.
These are the requested percentages with the default floor.

| Pool | Background | Normal | High | Critical |
|---:|---:|---:|---:|---:|
| 100 | 100 | 100 | 100 | 100 |
| 75 | 50 | 75 | 100 | 100 |
| 50 | 25 | 50 | 75 | 100 |
| 25 | 25 | 25 | 25 | 100 |

Open **Solar Wind**, pause at 3 s and choose **GPU quality** of **50%**.
Compare **Outer dust** (25%) with **Polar jets** (75%). This preview setting
also applies to captures and private variations. Only the layer priority
is saved in the effect. In the live editor, try this Lua edit.

```lua
local f = kaiju.vfx
f.current()
f.patch{layer="Outer dust", set={qualityPriority="critical"}}
f.preview{time=3, playing=false, qualityPercent=50}
```

On the next call, inspect `kaiju.vfx.current().layerQualityPercent` by
layer name. Restore full quality with `kaiju.vfx.seek{time=3, qualityPercent=100}`
in its own script. In game code, set `effects.Budget.FixedPercent` between
the floor and 100 with `TargetGPUFrame` left at zero to hold a specific request.

### Light smoke and preview at game resolution

Open **Ashen Dawn** and pause at 2.35 s. Select **Valley fog** and expand
**Cinematic material** in the layer inspector. Set **Lighting** to **Lit**.
Try **Studio** and **Day** in the preview toolbar to change illumination.
Lower **Density** to let the ground show through. Raise **Self-shadow**
to darken the far side. For the light shafts, select **Sunbeams** and
change **Pattern** from **Rays** to **Rings**.

Use the resolution selector under **Effect library** to compare **Full**,
**Half**, **Quarter** and **Adaptive** while paused. This affects shading
of eligible weighted layers in the preview. The saved population and timing
stay unchanged. See [material settings](../engine/vfx_materials.md#cinematic-materials),
[resolution trade-offs](../engine/vfx_resolution.md) and the attached
[Lua example](../examples/automation/vfx-cinematic.lua).

### Inspect overdraw

Enable **Overdraw** next to the resolution selector. Bright areas show
overlapping rasterized particle geometry, including transparent areas of
the artwork. Solo individual layers to find large contributors. This is
a visual guide. Use the GPU counters below for measurements.

Untextured weighted glow, flame, smoke and spark billboards crop their
footprint to a conservative opacity bound below the existing 0.001 discard
threshold. The UVs crop with the geometry. Additive particles retain their
full footprint. Both shaders can skip invisible mask corners before shading.

Launch the editor with `KAIJU_GPU_STATS=1` on a device supporting pipeline
statistics. In the active VFX workspace, run `kaiju.vfx.gpu_profile{frames=30}`.
The action result includes `vfxInvocations.frames`, `verticesPerFrame` and
`fragmentsPerFrame` for complete samples across all views. The VFX counts
exclude ordinary transparent meshes. Dividing fragment invocations by
output pixels estimates shading work, including discarded fragments.
Use a separate run without counters for timings.

## Reproduce the checks

From the repository root in PowerShell with Go 1.27 and the Vulkan SDK installed, run

```powershell
$env:CGO_ENABLED = '0'
Set-Location src
go test ./vfx ./engine/effects ./rendering ./tools/vfxcheck
$env:KAIJU_TEST_VULKAN = '1'
go test ./rendering ./rendering/offscreen ./editor/editor_embedded_content -run 'TestVFX|TestCompute' -count=1
go test ./vfx -bench . -benchmem -count=5
go test ./rendering -run '^TestSprite' -bench '^BenchmarkSpriteCapture' -benchmem -count=3
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=campfire
.\kaijuengine.com.exe -integrationtest=effect-preview
.\kaijuengine.com.exe -integrationtest=vfx-workspace
.\kaijuengine.com.exe -integrationtest=stage-vfx-parameters
.\kaijuengine.com.exe -integrationtest=vfx-parameters
.\kaijuengine.com.exe -integrationtest=vfx-library
.\kaijuengine.com.exe -integrationtest=automation-vfx
.\kaijuengine.com.exe -integrationtest=violet-ascension
.\kaijuengine.com.exe -integrationtest=vfx-materials
.\kaijuengine.com.exe -integrationtest=vfx-cinematic
.\kaijuengine.com.exe -integrationtest=vfx-gpu-cinematic
.\kaijuengine.com.exe -integrationtest=vfx-reduced
.\kaijuengine.com.exe -integrationtest=vfx-projection
.\kaijuengine.com.exe -integrationtest=vfx-distortion
.\kaijuengine.com.exe -integrationtest=helix-conduit
.\kaijuengine.com.exe -integrationtest=vfx-gpu
.\kaijuengine.com.exe -integrationtest=vfx-gpu-layers
.\kaijuengine.com.exe -integrationtest=vfx-views
.\kaijuengine.com.exe -integrationtest=solar-wind
$env:KAIJU_VULKAN_VALIDATION = '0'
.\kaijuengine.com.exe -integrationtest=campfire-alloc
.\kaijuengine.com.exe -integrationtest=vfx-cinematic-alloc
.\kaijuengine.com.exe -integrationtest=helix-alloc
.\kaijuengine.com.exe -integrationtest=vfx-pool-alloc
.\kaijuengine.com.exe -integrationtest=vfx-spatial-alloc
.\kaijuengine.com.exe -integrationtest=vfx-pool
.\kaijuengine.com.exe -integrationtest=vfx-million
```

`vfx-cinematic` checks six-way illumination, opaque clipping, atlas density,
overdraw and temporal reprojection. `vfx-cinematic-alloc` warms up Ashen Dawn
for 300 frames and checks another 300 frames for Go allocations and garbage
collections. Set `KAIJU_ASHEN_DAWN_VIDEO` to a fresh MP4 path to record the
next five seconds after measurement. `vfx-reduced` checks foreground silhouettes.

`vfx-gpu` and `vfx-gpu-cinematic` require GPU support and compare analytical and stateful layers
against CPU reference images, including a restart and a gap in rendering.
`vfx-gpu-layers` checks ribbons, variable-lifetime mesh particles and
death-triggered particles, including independent visibility. `vfx-views`
checks compute counts for matching and distinct frusta and removes the
first camera while a second camera is still drawing.
`solar-wind` writes `solar-wind.png`. Set `KAIJU_SOLAR_IMAGE` to choose a
path and `KAIJU_SOLAR_VIDEO` to save a six-second camera move at 60 FPS.
After editing the compute shader, rebuild it from the repository root with

```powershell
$renderer = 'src/editor/editor_embedded_content/editor_content/renderer'
foreach ($kernel in 'vfx','vfx_advanced','vfx_variable','vfx_event','vfx_ribbon','vfx_pool','vfx_pool_variable') {
    glslc -O "$renderer/src/$kernel.comp" -o "$renderer/spv/$kernel.comp.spv"
    if ($LASTEXITCODE) { throw "Compilation failed for $kernel" }
    spirv-val --target-env vulkan1.0 "$renderer/spv/$kernel.comp.spv"
    if ($LASTEXITCODE) { throw "Invalid SPIR-V for $kernel" }
}
```

The campfire test writes `campfire.png`. Set `KAIJU_CAMPFIRE_VIDEO` to a
fresh MP4 path to record the wind reversal with FFmpeg. The allocation test
warms 120 frames and measures 360 complete rendered frames, including a wind
change. The editor test changes an imported source in an isolated project
and writes `effect-preview.png`. CPU benchmarks measure one tick with births,
deaths, motion, curve sampling and sprite preparation. They exclude graphics
submission and GPU time.

The spell test writes `violet-ascension.png` and `violet-afterglow.png`.
Set `KAIJU_VIOLET_VIDEO` to a fresh MP4 path for one full loop. The
material test samples rendered pixels for occlusion, soft fades in both
blend modes, additive overlap, flipbook order and transparency.

The `helix-conduit` test compares the same frame with individual layers
muted and aims the beams at a new endpoint. Set `KAIJU_HELIX_IMAGE` to
choose a screenshot path and `KAIJU_HELIX_VIDEO` to record a 60 FPS clip.
The `helix-alloc` test warms up for 240 frames, then measures two more
240-frame playbacks. Each cycle includes light removal and the switch
back to the normal compositor when distortion ends.

`vfx-pool-alloc` renders 1,000 simultaneous campfires from one pool.
It warms up for 180 frames, measures 240, checks every playback for live
particles and dropped births, and verifies the rendered grid after timing.
`vfx-spatial-alloc` repeats that test with 1,000 independently seeded
Comet Trails, moving and rotating each source every tick. It checks that
all four layers of every comet are live and no births were dropped.
The four `-alloc` tests and GPU runs of `vfx-million` fail on any Go heap
allocation or garbage collection during the measured interval. These
counters include the entire process, so disable Vulkan validation when
measuring. CPU comparisons and fallback runs of `vfx-million` report heap
activity separately because they stream host buffers through the renderer.
CI also checks 1,000 simultaneous leases, updates and releases without a GPU.

The `automation-vfx` test uses an isolated editor and an authenticated MCP
connection. It renders contact sheets, checks variation isolation, undo,
redo and project saves, then samples Vulkan timings on supported devices.
Set `KAIJU_AUTOMATION_VFX_VIDEO` to a fresh MP4 path to also exercise the
CLI encoder with 120 live samples of Violet Ascension.

## Phase 1 baseline

Measured on Windows amd64 with Go 1.27.0, CGO disabled and a Ryzen 9 7900X.
The CPU results are medians of five runs of the commands above, using a
single simulation thread. The two population tests continuously replace
one second of uniformly aged sprites at the specified rate.

| Workload | CPU time per tick | Observed range | Heap allocations per tick |
|---|---:|---:|---:|
| Five-layer campfire | 1.072 µs | 0.993–1.219 µs | 0 |
| 100,000 live sprites | 0.386 ms | 0.365–0.437 ms | 0 |
| 1,000,000 live sprites | 5.674 ms | 4.402–6.108 ms | 0 |

## Phase 2 results

The same machine and five-run method yielded the following CPU times with
SSE2 enabled. Each population test creates one layer with continuous births
and retirements. The automatic path uses the host's worker configuration.
It runs the 100,000-sprite ballistic layer inline and schedules eight chunks
at one million sprites on this machine.

| Workload | Median per tick | Observed range | Heap allocations per tick |
|---|---:|---:|---:|
| Campfire with turbulence, drag and bursts | 5.368 µs | 5.320–5.486 µs | 0 |
| 100,000 fixed lifetime, automatic | 0.156 ms | 0.140–0.179 ms | 0 |
| 1,000,000 fixed lifetime, serial | 3.620 ms | 3.546–3.776 ms | 0 |
| 1,000,000 fixed lifetime, automatic | 1.793 ms | 1.510–2.133 ms | 0 |
| About 1,008,000 variable lifetime, automatic | 1.728 ms | 1.525–1.862 ms | 0 |

The fixed-lifetime million-sprite median improved by 3.16× over Phase 1.
The variable test emits one million sprites per second, with lifetimes from
0.5 to 1.5 seconds rounded up to whole simulation ticks. These are ballistic
tests. The campfire now evaluates spatial turbulence on three layers, which
increases its cost relative to the original campfire. Measure effects using
the motion stack separately from the ballistic path.

In a separate debug/editor Vulkan run at 1280×720, the campfire scene recorded
zero Go heap allocations, bytes allocated and collections over 360 warmed
frames. This measures the running scene. Compilation, registration, source
reload, video recording and driver memory allocation are outside that check.

## Phase 3 rendering

The renderer takes one immutable snapshot per view. It tests groups of
256 sprites against the camera, copies fully visible groups together and
individually tests sprites along frustum boundaries. Invisible sprites
still simulate. A visible instance uses 64 bytes, independent of the
device's uniform-buffer alignment. A view with 100,000 visible sprites
therefore uploads 6.4 MB of instance data. With half of those visible the
upload is 3.2 MB. Fully culled batches upload no sprite data. Each view
reserves storage for the full capacity.

Most round shapes use an eight-vertex footprint tangent to the circular
mask. It removes 17.16% of the quad area at the cost of four extra vertices.
Sparks, arcs and full-color sprites use quads. Shards use a twelve-triangle
mesh. Material, texture and mesh changes can split batches.

In the debug editor Vulkan build on a Ryzen 9 7900X and RTX 4080 SUPER at
1280×720, `vfx-million` measured 240 frames after warming 120. The test
advances one 60 Hz tick per rendered frame with one million small additive
sparks, continuously replacing them across a spherical volume.

| Measurement | Result |
|---|---:|
| Median GPU duration of the additive pass | 4.599 ms |
| 95th percentile GPU duration of the additive pass | 5.290 ms |
| Mean elapsed time per frame | 12.788 ms |
| Process-wide Go allocations during measurement | 9 allocations, 1,008 bytes |
| Go garbage collections | 0 |

The GPU timestamps exclude CPU simulation and presentation. Frame time
includes overlapping CPU and GPU work. Larger sprites, smoke, high
resolutions and overlapping layers can increase fill cost considerably.
The separate campfire test again recorded zero Go allocations and
collections over 360 warmed frames.

## Phase 7 rendering

With Vulkan validation disabled on the RTX 4080 SUPER at 1280×720, Helix
Conduit recorded zero Go heap allocations and zero collections over the
480 measured frames. The campfire also recorded zero over 360 frames.
These measurements exclude loading, video recording and driver allocations.

In two repeat runs of `vfx-million`, the median GPU time for the additive
pass was 4.63 ms in both runs. Mean elapsed time per frame was 13.82 ms
and 14.62 ms. The process made 25 and 28 Go allocations respectively over
240 measured frames per run, with no collections.

## Phase 8 results

The million-spark test now uses a black HDR sky and checks blue pixels
after timing. The offscreen Vulkan test reads back the indirect command,
checks all one million output sprites and verifies a guard after the buffer.
For paired runs set `KAIJU_VFX_CPU=1` to force CPU execution or `0` for
automatic selection. Set `KAIJU_VFX_MOTION=1` to add drag and turbulence,
or `0` for the ballistic case.

On Windows with Go 1.27, a Ryzen 9 7900X and RTX 4080 SUPER at 1280×720,
each launch warmed up for 120 frames and measured 240. The table shows
the median of three launch means for wall time and the median of three
per-launch GPU medians. The debug editor build used no frame limit and
Vulkan validation was disabled for timing. Both paths rendered through Vulkan.

| Motion | CPU path wall | GPU path wall | GPU compute | GPU path additive pass | Wall speedup |
|---|---:|---:|---:|---:|---:|
| Ballistic | 13.099 ms | 1.143 ms | 0.101 ms | 0.845 ms | 11.46× |
| Drag and turbulence | 13.668 ms | 1.287 ms | 0.231 ms | 0.844 ms | 10.62× |

All six GPU runs recorded zero Go heap allocations, allocated bytes and
collections over the measured frames. The CPU runs recorded 14–24 process-wide
allocations per run and zero collections. GPU intervals may overlap.
The speedups include the change from streamed host memory to device-local
vertex data. They apply to this scene and hardware. Large sprites and
overlapping smoke can cost much more to shade.

## Phase 9 results

On Windows with Go 1.27, a Ryzen 9 7900X and RTX 4080 SUPER at 1280×720,
the debug editor ran the spark field without pacing or validation. Each
launch warmed up for 120 frames and measured 240. Each entry below is the
median of three launch statistics in milliseconds. Wall time includes
presentation. GPU intervals can overlap. All 15 measured intervals recorded
zero Go heap allocations, bytes allocated and garbage collections.

| Live sparks | Motion and budget | Mean wall | GPU compute p50 | GPU additive p50 | GPU additive p95 |
|---:|---|---:|---:|---:|---:|
| 1,000,000 | Analytical, full | 1.132 | 0.102 | 0.842 | 0.844 |
| 4,194,304 | Analytical, full | 4.185 | 0.385 | 3.532 | 4.052 |
| 4,194,304 | Drag and turbulence, full | 4.985 | 0.979 | 3.529 | 4.418 |
| 4,194,304 | Analytical, 1,048,576 draw limit | 1.230 | 0.109 | 0.883 | 0.888 |
| 4,194,304 | Analytical, 2 ms GPU frame target | 1.916 | 0.169 | 1.486 | 1.700 |

The adaptive runs settled at a 43% request, which selects 27 of every 64
births. Separate pipeline statistics runs confirmed 16,777,216 vertex
invocations at full density and 4,194,304 with the fixed limit. Fragment
invocations fell from 9.65 million to 2.41 million per frame. All runs
checked the rendered field after timing. The two reduced-density cases
trade detail for speed. The dynamic target alone retains full output capacity.

For an overdraw comparison, 131,072 weighted smoke sprites of width 0.15
and opacity 0.05 overlapped the same area. Switching only the graphics
shaders, two paired runs measured 78.09 million fragment invocations per
frame before cropping and 72.00 million after it, a 7.8% reduction at
full density. Separate transparency pass medians were 1.77–1.81 ms before
and 1.74 ms after. A 1 ms adaptive frame target reduced fragment invocations
to 31.26 million in a separate run, with a 0.753 ms pass median in a
timing-only run. These results depend on resolution, blending and particle
size. Sparse or textured layers may benefit less.

Run the built editor from the repository root. Each setting persists in
the current PowerShell session. Set a limit or target to zero to disable it.

```powershell
$env:KAIJU_VULKAN_VALIDATION = '0'
$env:KAIJU_VFX_CPU = '0'
$env:KAIJU_GPU_STATS = '0'
$env:KAIJU_VFX_COUNT = '4194304'
$env:KAIJU_VFX_SMOKE = '0'
$env:KAIJU_VFX_MOTION = '0'
$env:KAIJU_VFX_DRAW_LIMIT = '0'
$env:KAIJU_VFX_TARGET_US = '0'
.\kaijuengine.com.exe -integrationtest=vfx-million
$env:KAIJU_VFX_MOTION = '1'
.\kaijuengine.com.exe -integrationtest=vfx-million
$env:KAIJU_VFX_MOTION = '0'
$env:KAIJU_VFX_DRAW_LIMIT = '1048576'
.\kaijuengine.com.exe -integrationtest=vfx-million
$env:KAIJU_VFX_DRAW_LIMIT = '0'
$env:KAIJU_VFX_TARGET_US = '2000'
.\kaijuengine.com.exe -integrationtest=vfx-million
$env:KAIJU_VFX_TARGET_US = '0'
$env:KAIJU_VFX_COUNT = '131072'
$env:KAIJU_VFX_SMOKE = '1'
$env:KAIJU_GPU_STATS = '1'
.\kaijuengine.com.exe -integrationtest=vfx-million
```

## Phase 11 results

On Windows with a Ryzen 9 7900X and RTX 4080 SUPER at 1280×720, the debug
editor measured 240 frames per run after warmup with validation disabled
and no frame limit. Each run below recorded zero Go heap allocations,
zero allocated bytes and zero collections across the process. Both pooled
scenes used one distinct, reproducible seed per lease and dropped no births.

| Workload | Live particles | Mean wall time per frame |
|---|---:|---:|
| 1,000 campfires | 200,634 | 7.22 ms |
| 1,000 moving, rotating Comet Trails | 269,772 | 5.33 ms |
| GPU analytical sparks at full quality | 1,000,000 | 1.16 ms |
| GPU drag and turbulence at full quality | 4,194,304 | 4.78 ms |

Pooled times are the median of three run means. The ranges were
7.07–8.85 ms for campfires and 5.01–5.55 ms for comets. The GPU rows
each use one run. Their median compute times were 0.105 and 0.979 ms.
The measured windows exclude pool reservation, asset loading and capture.

CPU simulation alone measured 0.132 ms per tick at 100,000 particles and
1.607 ms at one million fixed-lifetime particles, with zero allocations.
These are medians of three runs of `BenchmarkAuto100K` and
`BenchmarkParallel1M` with `-benchtime=400ms -benchmem`.

Forcing CPU simulation with `KAIJU_VFX_CPU=1` in the million-spark
renderer averaged 13.52 ms per frame. The process recorded 19 allocations
(2,128 bytes) and no collections over 240 frames. In a separate profiled
run, the 112-byte allocations occurred in Go's `runtime.acquireSudog`
while the simulation waited for parallel jobs and workers waited for the
queue or its mutex. This fallback still has scheduler overhead even with
the particle data and job closures reserved.

## Phase 12 impact and event checks

From `src`, run the following CPU benchmarks with CGO disabled. The table
shows medians from three runs on Windows amd64 with a Ryzen 9 7900X.

```powershell
go test ./vfx -run '^$' -bench 'Benchmark(SilverRain|Auto100K|Parallel1M)$' -count=3 -benchtime=400ms -benchmem
```

| Simulation | Median per tick | Heap allocations per tick |
|---|---:|---:|
| Silver Rain, two swept drop layers and four impact receivers | 29.7 µs | 0 |
| 100,000 ballistic particles | 0.134 ms | 0 |
| 1,000,000 ballistic particles | 1.661 ms | 0 |

Only the first row exercises collision and secondary emission. Run
`-integrationtest=vfx-events` with the debug/editor build to measure
Silver Rain through Vulkan. After 180 warmup frames, the next 360 frames
at 1280×720 recorded zero Go heap allocations and zero collections. All
six layers were active at the end with 1,127 live particles and no dropped
births. These counters exclude setup, driver memory and image capture.
Set `KAIJU_VFX_RAIN_VIDEO` to an MP4 path to record a five-second wind
change with FFmpeg after the measurement.

Run `-integrationtest=vfx-workspace` to exercise collider and event edits
through the inspector and verify the saved file. Run `-integrationtest=automation-vfx`
to replay the triggered shower in the live editor and compare a capture
of the impact rings with the trigger disabled.

## Phase 13 parameter checks

Run `-integrationtest=vfx-parameters` to drive two leases of Arcane Charge
with different colors, charge levels and drift. Only the right instance
receives `release`. The test compares live counts and rendered colors,
then writes `integration_test_vfx_charge.png`. After 180 warmup frames,
360 rendered frames recorded zero Go allocations and zero collections.
The two analytical layers and four CPU layers had no dropped births.

Run `-integrationtest=stage-vfx-parameters` to edit a placed effect, reset
one control, undo, redo and check a new tint after an asset save. The
test checks the resulting pixels in a Stage with no other geometry.

To measure per-frame control changes with one million live sprites,
run the following commands from the root after building the editor.

```powershell
$env:KAIJU_VFX_PARAMETERS = '1'
$env:KAIJU_VFX_MOTION = '0'
.\kaijuengine.com.exe -integrationtest=vfx-million
$env:KAIJU_VFX_MOTION = '1'
.\kaijuengine.com.exe -integrationtest=vfx-million
Remove-Item Env:KAIJU_VFX_PARAMETERS, Env:KAIJU_VFX_MOTION
```

The Windows amd64 debug editor ran at 1280×720 on an RTX 4080 SUPER
with Vulkan validation disabled and full draw quality. Each run varied
emission and tint each tick, warmed up for 120 frames, measured 240 frames
and checked the rendered image after timing. The ranges cover two runs
per path.

| Motion and varying vector | Mean wall time per frame | GPU compute median | GPU additive median | Go heap allocations and collections |
|---|---:|---:|---:|---:|
| Analytical, offset | 1.162–1.163 ms | 0.104 ms | 0.846–0.847 ms | 0 |
| Drag and turbulence, acceleration | 1.264–1.282 ms | 0.227–0.229 ms | 0.842–0.846 ms | 0 |

These local measurements exclude setup, driver
memory and screenshot readback. Authoring edits, JSON conversion and
asset reloads take place outside the gameplay allocation measurement.

## Phase 14 procedural checks

Run `-integrationtest=vfx-procedural` to play Silkwing through Vulkan.
After 180 warm-up frames, the Windows amd64 debug editor recorded zero Go
allocations and zero collections over 360 rendered frames. All 18 layers
were active with 3,775 live particles and zero drops at the final check.
The test reads back both wings into `integration_test_vfx_silkwing.png`
after measurement. Set `KAIJU_SILKWING_VIDEO` to an MP4 path to record
five seconds of playback with FFmpeg. Run `-integrationtest=automation-vfx`
to check the Lua halo edit and render its four-frame contact sheet.

To isolate CPU playback, run this from `src` with the default build tags.

```powershell
go test ./vfx -run '^$' -bench '^BenchmarkSilkwing$' -benchmem -benchtime=600ms -count=3
```

Three runs on a Ryzen 9 7900X measured 77.2–78.4 µs per fixed simulation
tick and 0 B allocated per tick. This benchmark excludes rendering,
compilation and pool creation. The separate `vfx-million` integration
test measures a GPU-eligible workload with different motion and density.

### Procedural GPU checks

Run `-integrationtest=vfx-gpu-procedural` to compare each operation with
a CPU reference, check restart and replay at capped and full draw density,
and measure 192 frames including restarts. Set `KAIJU_TEST_VULKAN=1` for
the offscreen Go tests. They read back the GPU state to verify motion,
phase-dependent targets, point indexing and skipped ticks across slot reuse.

To measure all eight procedural operations together, run from the repository
root after building the editor. Start with the other benchmark overrides unset.

```powershell
$env:KAIJU_VULKAN_VALIDATION = '0'
$env:KAIJU_VFX_PROCEDURAL = '1'
.\kaijuengine.com.exe -integrationtest=vfx-million
Remove-Item Env:KAIJU_VFX_PROCEDURAL, Env:KAIJU_VULKAN_VALIDATION
```

Three Windows amd64 debug editor runs on an RTX 4080 SUPER at 1280×720
used one million live additive sprites, full draw quality and one fixed
tick per frame. Each run warmed up for 120 frames, measured 240 frames
and checked the image afterward. Median GPU compute time ranged from
0.256 to 0.259 ms, median additive rendering from 0.846 to 0.849 ms,
and mean wall time from 1.295 to 1.314 ms per frame. Each measured
interval recorded zero Go heap allocations and zero collections. These
figures describe this workload and exclude setup and image readback.

### Phase 17 verification

Build the debug editor from `src` and run the following from the repository
root. The automation test uses a temporary project and writes PNGs in the
working directory. It covers the parameter sweep, private optimization,
budget selection, atlas and restoration of preview settings.

```powershell
.\kaijuengine.com.exe -integrationtest=automation-vfx
.\kaijuengine.com.exe -integrationtest=vfx-depth
.\kaijuengine.com.exe -integrationtest=vfx-lighting
$env:KAIJU_VULKAN_VALIDATION = '0'
.\kaijuengine.com.exe -integrationtest=vfx-lighting-alloc
.\kaijuengine.com.exe -integrationtest=vfx-event-graph
.\kaijuengine.com.exe -integrationtest=vfx-pool-alloc
```

The [lighting test](../engine/vfx_adaptive_lighting.md) measures the
transparent pass and image error. The [depth test](../engine/vfx_gpu_collision.md)
removes an opaque receiver between runs. The [event test](../engine/vfx_gpu_events.md)
checks 1,020,000 live particles and draws the final generation in isolation.

For the campfire comparison, six launches per build were interleaved on
the same RTX 4080 SUPER at 1280 × 720. Each launch used 180 warmup frames
and measured the next 240. The existing Phase 16 executable measured
6.70 ms per frame (median of launch means, range 5.84–9.28 ms). Phase 17
measured 6.94 ms (5.85–9.81 ms). Both sustained 200,574 live particles
across 1,000 campfires and recorded zero Go allocations and collections
in all measured intervals. The earlier 5.02 ms result did not reproduce
on either build in this comparison.

### Phase 16 GPU scaling checks

`vfx-pool` draws a 40 × 25 grid of independently seeded emitters with
256 slots each. `vfx-million` draws a single field. Both run one fixed
tick per frame with continuous turnover, warm up for 120 frames, measure
240 frames and verify the rendered image. `KAIJU_VFX_COUNT` sets slots
**per emitter**. Leave it unset for the grid. In a fresh PowerShell session
from the repository root, run the following after building the editor.

```powershell
$env:KAIJU_VULKAN_VALIDATION = '0'
foreach ($motion in '0','1') {
    $env:KAIJU_VFX_MOTION = $motion
    foreach ($cpu in '0','1','0','1','0','1') {
        $env:KAIJU_VFX_CPU = $cpu
        .\kaijuengine.com.exe -integrationtest=vfx-pool
    }
}
$env:KAIJU_VFX_CPU = '0'
$env:KAIJU_VFX_VARIABLE = '1'
.\kaijuengine.com.exe -integrationtest=vfx-pool
.\kaijuengine.com.exe -integrationtest=vfx-million
```

Windows amd64 debug editor, RTX 4080 SUPER, 1280 × 720, full density,
no frame limit. Each fixed-lifetime entry is the median of three launch
means. Both paths include rendering. The CPU path forces `ReserveCPU`
and uses the same authored rates, motion, particle count and camera.

| 1,000 emitters, 256,000 live | CPU frame | GPU frame | Wall speedup |
|---|---:|---:|---:|
| Ballistic | 3.459 ms | 0.611 ms | 5.7× |
| Drag and turbulence | 9.145 ms | 0.500 ms | 18.3× |

All 12 measured intervals recorded zero Go allocations and collections.
These ratios compare Kaiju backends on this workload. Individual random
positions differ between the two paths.

With `KAIJU_VFX_VARIABLE=1`, lifetimes span 0.5–1 second. A single run
with drag and turbulence measured 0.566 ms per frame for 194,530 live
particles after warmup in the grid, and 1.033 ms for 758,331 live after
warmup in the million-slot field. Both recorded zero Go heap allocations
and collections. Variable lifetimes reduce the steady population at the
same birth rate, so compare live counts alongside frame times.

The fixed-lifetime million-spark field also ran with `KAIJU_GPU_STATS=1`.
It recorded 4,000,000 vertex invocations per frame, 0.104 ms median
compute time and 0.851 ms median additive time. The analytical path
keeps the compact indirect output. A vertex-only implementation would
repeat the birth lookup and motion evaluation for each vertex and would
need another strategy for culling. No vertex-only timing was measured.
