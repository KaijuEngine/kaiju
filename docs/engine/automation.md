# Automate Kaiju with Lua

Use the same Lua script in the Scripting workspace, in a terminal or from an [MCP client](automation_mcp.md). The four MCP tools are `help`, `inspect`, `execute` and `capture`. Choose a session before editing. Headless commands read the saved project. Attaching to an editor sees its unsaved changes and uses its undo stack.

Use [Lighting](lighting.md) for directional shadows, skylight, ambient occlusion, atmosphere, reflections and camera grading. [Preview a lighting profile](lighting.md#preview-and-automate) with `render.configure`, import HDR maps and 3D LUTs with `render.environment` and `render.lut`, and measure the result with `render.profile`. See [lighting diagnostics](lighting.md#lighting-diagnostics) for game controls, camera routes, budgets and comparisons.

## Game materials and framing

For [full-screen camera effects](lighting.md#full-screen-camera-passes), inspect `render.camera_passes` and `render.settings`. Preview an ordered stack with `render.configure` and check the `production` capture. Try [lens distortion and film grain](../examples/automation/camera_passes.lua). For a custom pass try [the Depth Echo draft](../examples/automation/camera_effect.lua) and follow [Camera Effects](../editor/material_studio.md#camera-effects) to bind the saved graph.

Use **Material Studio** first for surface shaders, including toon shading. Keep the editable graph, exposed controls and per-instance responses in the project. Inspect `material.current` or `material.open`, then `material.library` and `material.operations`. Try the [vertex-toon example](../examples/automation/vertex_toon.lua) for painted meshes. Validate, profile and capture `studio` on a game mesh. Save the material, check its ID, apply separately, save Stage and reopen. Report any missing operation before falling back to handwritten shader code.

[Velvet](../examples/velvet/README.md) uses the Stage main camera. Enable **IsMainCamera** and, for an orthographic camera, **FitViewport** to preserve both minimum world extents at any aspect ratio. In Stage's view menu choose **Pin preview 16:9** or **Pin preview 4:3**. Without a main camera, the preview uses the engine's initial camera and leaves the stage unchanged. Assigning or deleting the main camera updates the pinned view. Select the same preset again to return to the selection inset.

With Stage open in the attached editor, pin and capture in separate requests. Each dimension accepts 64–4096 pixels.

```sh
kaiju eval "kaiju.viewport.camera{width=1280,height=720}" --attach
kaiju inspect viewport.camera_status --attach
kaiju render --target camera_preview --out camera.png --attach
kaiju eval "kaiju.viewport.camera{}" --attach
```

Check `source` (default, main, selection or none) and `mainCount` in `kaiju.viewport.camera_status()`. Use `editor` for the caption and surrounding UI. The preview shows the world only. A game can replace the camera from Go or draw its own HUD. Inspect `game.state` and capture the game window after a simulation step for those changes.

## Find supported components and actions

Use `kaiju.describe("stage.create.sound")` in Lua or inspect `operations.describe` with `params.name` for a single operation. Exact help matches also include a schema. Look at `schema.parameters` for dispatch fields, `schema.signatures` for Lua wrappers and `topics` for kind or action details. Use `kaiju.capture.targets{target="studio"}` before requesting a screenshot. See [project and preview discovery](automation_mcp.md#identify-the-project-and-preview).

Use `kaiju help stage.create` to discover kinds. Narrow the result with `kaiju help stage.create.sound`, `kaiju help audio` or `kaiju help stage.create.reference`. Inspect `kaiju.stage.components{query="sound"}` for fields and defaults. In a live editor, `kaiju help editor.runPlaytest --attach` looks up the registered action and its required grants. Always check `actions.can_run` against the current workspace, selection and project before committing a command.

Stage shows sound and music as selectable speaker and note markers. Hover to check the clip and trigger. Click a stack of sources at the same position to choose one by name. Select a spatial sound and drag its wire sphere to edit the radius. Release to commit one undo step or press Escape to cancel. A radius of zero means global playback. Use **Viewport Display → Markers → Audio** or `kaiju.viewport.configure{markers={audio=false}}` to hide them. The markers are editor helpers. For audition, select the entity and run `actions.run("stage.previewAudio")`, then `actions.run("stage.stopAudio")` separately.

For a saved Lua route see [Run a saved playtest](automation_mcp.md#run-a-saved-playtest).

## Start as an agent

Run the editor executable with `--help` for commands, `guide` for a standalone Markdown walkthrough or `help stage` for JSON examples from this build. None needs a project. New games include the walkthrough in `AGENTS.md` and a `CLAUDE.md` pointer. Templates can supply their own instructions. Opening and upgrading a project leave these files alone.

With an existing MCP connection, call `inspect` with `{"query":"session"}`. Check the mode and capabilities. Search `help` for `stage`, `assets`, `animation`, `vfx`, `ui` or `game` as appropriate. A command such as `inspect stage.summary --project DIR` reads a saved stage. Use `--attach` to read unsaved editor state. For the full documentation map, see [llms.txt](../llms.txt).

## Try a stage

Build the editor according to [Build from source](build_from_source.md). These examples use PowerShell from the repository root. Use a new project for the example. The [courtyard script](../examples/automation/courtyard.lua) updates existing objects by name if they are present.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$project = Join-Path $env:TEMP ("kaiju-courtyard-" + [guid]::NewGuid())
$script = ".\docs\examples\automation\courtyard.lua"
& $kaiju "-newproject=$project" -projectname=CourtyardDemo
& $kaiju run $script --project $project
& $kaiju run $script --project $project --allow-save
& $kaiju inspect stage.summary --project $project --stage Courtyard
& $kaiju render --project $project --stage Courtyard --out courtyard.png
```

The first run reports a proposed 15-entity stage and exits without saving. The second grants the script's explicit `s:save("Courtyard")` call. The first save also fills an empty project entry point. Use `--stage` with a stage ID, name or project-relative path. The default is the entry point, then the last open stage, then a blank stage.

Open the project in the editor, enable **Settings → Editor → MCP** and supply the editor key in the calling process's `KAIJU_MCP_TOKEN` environment variable. Leave saving disabled to review edits first.

```powershell
& $kaiju inspect session --attach
& $kaiju run $script --attach --target viewport --out live.png
& $kaiju eval 'kaiju.history.undo()' --attach
```

For a direct local run, paste Lua in **Scripting** and choose **Run**. The workspace works with the listener disabled. Use **Preview** to keep edits separate from the active stage. The **Review** controls show the source, stage and changes. Record supported spawn actions in the Stage workspace and stop recording to get Lua with final transforms. Recording covers a subset of actions.

## Choose a command

| Command | Behavior |
| --- | --- |
| `guide` | Print the project agent guide as Markdown without connecting to a server. |
| `help [query]` | Search the available Lua API. No project is required for offline help. |
| `inspect [query]` | Read state. Try `session`, `stage.summary`, `stage.components`, `stage.list`, `assets.list` or `history.list`. |
| `eval 'return ...'` | Execute inline Lua. Use `return` for the JSON value. |
| `run file.lua` | Execute a file. A one-shot headless session discards in-memory edits at exit. |
| `render --out image.png` | Capture the selected session. `run`, `eval` and `test` also accept `--out` for a post-script capture. |
| `mcp` | Keep a session open over stdio. Use `--transport http --port 39393` with a token for an authenticated localhost listener. |
| `build --project DIR` | Explicitly build and package the project. Add `--release` or `--ai-driver` for an instrumented development build. |
| `test file.lua` | Run assertions. `--launch` builds and starts a temporary game. See [gameplay testing](automation_mcp.md). |

Use `--attach --port 39393` to direct calls to an existing server. With `mcp --attach`, stdio forwards requests to that server. The server owns permissions. Ordinary stage commands run before window, audio and renderer startup. Only captures use a GPU in a headless session. Build and launch commands execute project code, so use trusted projects.

## Gameplay checkpoints

See [visual and performance regression tests](visual_regression.md) for
multi-resolution game captures, optional HUD validation, checkpoint
regions and automated frame cost checks. Use [entity diagnostics](entity_diagnostics.md)
to compare an actor's activation, prepared drawings and actual pixel contribution.

Use `test` with `--launch` or `--attach` to compare a route against reviewed game states and screenshots. The [Velvet example](../examples/automation/velvet.lua) requires the Velvet / The Jade Job project. It pauses during movement, deliberately gets caught, retries, collects both keys and all three rubies, opens the vault and escapes with the opal. To use it, set `$project` to the Velvet project directory.

```powershell
$route = ".\docs\examples\automation\velvet.lua"
$previous = $env:AI_DRIVER_PAUSED
try {
    $env:AI_DRIVER_PAUSED = "1"
    & $kaiju test $route --project $project --launch --checkpoints .\baselines\velvet --update-checkpoints
    # Review checkpoints.json and the PNGs before accepting them.
    & $kaiju test $route --project $project --launch --checkpoints .\baselines\velvet --checkpoint-tolerance 0.01
} finally {
    $env:AI_DRIVER_PAUSED = $previous
}
```

Start a fresh instrumented game paused (`AI_DRIVER_PAUSED=1` in the game environment or `startPaused=true` for an editor launch) to avoid startup timing differences. In each script call `pause()` to set tick zero, even if already paused. Gameplay and physics advance on fixed steps. Host callbacks, UI and rendering continue independently. Seed any game randomness and drive animations from simulation time if they must repeat exactly.

```lua
local g = kaiju.game
g.pause()
g.resize{width=1280, height=720}
g.hold("W", 59) -- 59 ticks held, one tick released
local snap = g.checkpoint{name="door", tick=60, width=1280, height=720,
                          entities={"Hero", "Door"}, fields={"position", "active"}}
assert(snap.entities.Hero.active)
return snap.tick
```

Each checkpoint captures the window PNG and returns the tick, fixed timestep, framebuffer size, primary camera view and projection matrices, and selected entity fields. Optional `tick` and `width`/`height` assert the expected tick and framebuffer pixels. The OS can clamp or scale the logical size requested by `resize`. Choose entities by unique name or ID. Fields default to `active`, `position`, `rotation` and `scale` in world space. You can also select `children`, or `velocity` and `awake` for bodies. Use distinct names of 1–64 ASCII letters, digits, hyphens or underscores. A script can capture 16 checkpoints, 64 entities each, up to 4096 pixels per side and 16 MiB of PNGs total.

`game.record` records input, step and checkpoint calls. To replay the tape, start from the same state in a fresh script, pause, set the same viewport and call `game.replay(tape)`. Restore the original pause state when attaching to an existing game. MCP returns PNGs as base64 under `checkpoints[name].png`. The CLI prints the states without the PNG payload. Only the CLI writes files.

Use one baseline directory per route. Only `--update-checkpoints` creates or replaces baselines. Comparison requires the same names and exact state in `checkpoints.json`. Each PNG must match dimensions and stay within `--checkpoint-tolerance`, the normalized RGBA root mean square error from 0 to 1 (default 0.01, use 0 for exact pixels). On a mismatch the command fails and saves `checkpoints.actual.json`, the affected `NAME.actual.png` and, when dimensions match, a highlighted `NAME.diff.png` for review.

## Write a script

```lua
local s = kaiju.stage.current()
local group = s:create("entity", {name="Row"})
for i=1,5 do
    local e = s:create("cube", {name="Block_"..i, parent=group})
    e:set{position=vec3(i*2,0,0), scale=vec3(1,i,1)}
    e.shader = {VertColors={0.1,0.5,0.8,1}}
end
if kaiju.supports("viewport") then kaiju.viewport.frame_all() end
return s:find("Block_*")
```

- Use `s:get(id)` or a unique name. Entity IDs survive saves. `s:query{kind="cube",limit=50}` and `s:find_in_radius(vec3(),10)` return handles. `e:duplicate()` copies a subtree with new IDs. `e:delete()` removes the subtree.
- Assign complete local or world vectors, such as `e.worldPosition=vec3(0,1,0)`. Read components as `e.position.x`. Mutating a nested Lua table alone changes a copy. Use `s:get(e.id)` to fetch a fresh handle after changing another object. Rotations use degrees.
- Set `e.parent` to another handle or `nil`. Use `e.locked` to protect an object. Create a primitive, an empty `entity`, a built-in component or a `template` with `{template=id}`.
- Find project content with `kaiju.assets.list("Stone*")` and `kaiju.assets.get(id)`. Assign mesh, material and texture references to existing assets.
- New primitives use `pbr_opaque.material` and cast and receive shadows. Set their tint with `VertColors`. Older scripts can still set `Color` on this material. Use `material="basic.material"` to create a primitive with the previous shader.
- Query `kaiju.stage.components()` for built-in field names and defaults. Use `e.components={light={Intensity=2}}` or `s:create("camera",{fields={FOV=60}})`. Other bindings include rigid bodies, joints, effects (`s:create("effect",{fields={Id=effectId}})`), music, sound, skin animation and transform tweens. Custom game bindings are preserved.
- [Sound and music](../editor/stage.md#sound-and-music) covers asset references, audition actions, event triggers, looping and spatial sound.
- In the editor, use `kaiju.viewport.selection()`, `kaiju.viewport.pick(x,y)` and `kaiju.viewport.frame_all()`. Run `kaiju.viewport.mode("wireframe")` separately. Other modes are `normal`, `unlit` and `profile`.
- `actions.definitions()`, `actions.list("spawn")`, `actions.can_run(id,params)` and `actions.run(id,params)` expose editor actions. A permitted run queues one action in its own script. Check the response's `action` field. Discovery can include actions excluded from remote use, including the unrestricted plugin script runner.

Each execute call uses a fresh restricted Lua VM. Scripts can grow a stage to 100,000 entities and nest objects up to 128 levels deep. Persist values in the stage or return them to the caller. Script errors discard pending stage changes. A successful script applies the edits as one undo step and reports added, modified and removed IDs. An explicit `kaiju.history.transaction(label,fn)` aborts the entire batch if the function fails. Invoke `kaiju.history.undo()` and `kaiju.history.redo()` in separate calls. Undo affects memory. Save again to change disk.

Saving, building and launching through the editor require separate grants. Editor builds save the stage first, so they also need the save grant. Launch actions require all three. Switching workspaces can write settings and requires the save grant. The editor locks the project against simultaneous headless writes. A stale offline save reports a conflict. Reopen the stage and reapply the change after inspection.

### Viewport display

Check `kaiju.supports("viewport.display")` in attached and headless sessions. The separate `viewport` capability covers live camera, selection and picking operations.

```lua
local v = kaiju.viewport
v.preset("modeling")
v.configure{
    grid={scale="fixed", spacing=0.5, contrast="light", opacity=0.55},
    markers={size=28, occlusion="ghost", cameras=false},
    environment={background="custom", color={0.12,0.16,0.20}},
    helpers=true
}
return v.display()
```

Each call returns `configured`, `effective` and `lighting`. In Lighting, the grid and markers stay editable while the workspace shows the authored environment. Returning to Stage restores the configured environment. A patch changes only supplied fields. The changes last for the session without altering stage history, artist preferences, lighting profiles or exported games. In an attached editor, submit display changes separately from stage or asset edits.

| Setting | Values |
| --- | --- |
| `grid` | `visible`, `axes`, `contrast` (auto, light, dark, custom), `color` (RGB 0–1), `opacity` and `axisOpacity` (0–1) |
| Grid spacing and weight | `scale` (adaptive, fixed, snap), positive `spacing`, `majorDivisions` (2–100), `thickness` (0.5–3) |
| `environment` | `background` (sky, neutral, custom, hidden), `color` (RGB 0–1), `brightness` (0–2), `fog`, `shafts`, `cameraEffects`, `cameraPasses` |
| `markers` | `enabled`, `lights`, `cameras`, `effects` (all default to true), `size` (12–96 logical pixels, default 24), `occlusion` (ghost, visible, occluded) |
| `helpers` | Boolean toggle for editor helpers, including markers |
| `viewDistance` | Editor camera far clipping distance in world units (1–10,000). Display presets preserve the current distance. |

Use `kaiju.viewport.configure{viewDistance=500}` for a session preview.
Use **Settings → Editor → Camera → View distance** to save a preference.
Headless viewport captures default to 10,000. Explicit Stage cameras and
production captures retain their own clipping planes.

For [world markers](../editor/settings.md#world-markers) behind geometry, `"ghost"` fades the icon, `"visible"` keeps it visible and `"occluded"` hides it. Turning off `helpers` hides all markers and preserves their individual settings.

`viewport.preset("editing")` keeps exposure, bloom and grading but skips the full-screen camera stack to keep picking aligned. `"modeling"` uses a neutral background and disables fog, shafts and camera effects. `"production"` restores the authored stack and hides the grid and helpers. To preview the stack while editing, use `kaiju.viewport.configure{environment={cameraEffects=true,cameraPasses=true}}`. The lighting profile's own bypass still applies. `viewport.reset()` restores the artist's saved display in an attached editor and editing defaults headlessly.

Run the [viewport example](../examples/automation/viewport.lua) with a fresh PNG path. Omit `--out` to check the settings without rendering.

```powershell
& $kaiju run docs/examples/automation/viewport.lua --project $project --target viewport --out work.png
& $kaiju render --project $project --target production --out clean.png
```

### Custom shader properties

For a mesh using a [custom shader](../editor/shading.md), `e:describe()`
returns visible, active inputs in `shaderProperties` and their current
values in `shader`. Use each field's `ID` as the key. Its `Label` can
change. This example expects a `vec4` at location 12 and a `float` at 13.

```lua
local e = kaiju.stage.current():get("Example")
local d = e:describe()
assert(d.shaderProperties and d.shader.loc13 ~= nil)
e:set{shader={loc12={1,0.2,0.1,1}, loc13=0.5}}
return e:describe().shader
```

Supply a number for a scalar or a numeric array of the exact vector length.
Omitted properties keep their values. Unknown IDs, hidden or inactive
properties and invalid values reject the edit. Both headless and attached
sessions use the saved shader metadata. Use a live capture to see custom
shading.

## Author effects

Search `help vfx` for the available operations. Both project sessions expose
`vfx`. The editor also advertises `vfx.live`. The [Twin halos example](../examples/automation/vfx.lua)
builds a spiral and two shockwaves, measures the simulation, previews the
result and captures four moments in one PNG. No save grant is needed.

```powershell
& $kaiju run docs/examples/automation/vfx.lua --project $project --out study.png
& $kaiju run docs/examples/automation/vfx.lua --attach --out live.png
& $kaiju inspect vfx.current --attach
```

Headless capture is a **CPU diagnostic**. It uses the same seeded simulation
with approximate masks and blending. It omits project textures, depth and
post-processing. For the final image, enable the VFX workspace, start in
Stage, Scripting or VFX and attach to the editor. Finish editing text or
dragging keys before publishing. The editor uses its Vulkan viewport and
camera. Capturing samples temporarily displays them in that viewport, then
restores the artist's playback and layer visibility.

### Edit what the artist is watching

Run this script after previewing Twin halos. The two changes become one
VFX undo step. Omit the time and playing options to keep the current
playhead and paused state during an in-place edit.

```lua
local fx = kaiju.vfx
local before = fx.current()
fx.patch{revision=before.revision, set={markers={release=1.1}}}
fx.patch{layer="Echo", set={appearance={emission=4}}}
local report = fx.profile{time=1.4}
fx.preview{time=1.4, playing=false}
kaiju.render.capture{target="vfx", time=1.4}
return report
```

- Begin with `current()` for unsaved edits, `open{path="Content/Fire.vfx"}`
  or `open{id=...}` for a saved asset, or `create{preset="campfire"}`
  for a new draft. A script-local draft lasts one call. A published preview
  lasts for the session. Headless previews are paused.
- Use `kaiju.vfx.library()` or inspect `vfx.library` to list complete
  `presets`, layer `recipes` and built-in `textures`. Each preset has an
  `id`, `name`, `category`, `description` and suggested `previewTime` in seconds.
  Pass the ID to `create{preset="magma-vent", name="Blue caldera"}`.
  For a single layer use `create{recipe="builtin/smoke"}`. Choose one of
  `preset`, `recipe` or `source`. The [library example](../examples/automation/vfx-library.lua)
  recolors the jet and captures its flipbook at four times.
- Read `schema()` for JSON Schema text, `source()` for the authored JSON and
  `inspect{layer="Echo"}` for an expanded layer. The summary includes capacity,
  estimated peak births, markers and a source revision. Use `validate{source=...}`
  for a standalone check. Compilation reports texture and mesh references
  and the expanded `renderCapacity` including strip segments. Binding
  project assets requires the live renderer.
- `create{source=...}` and `replace{source=...}` take a complete JSON string
  or Lua table. `add{name="Mist",recipe="builtin/smoke"}` appends a layer.
  `remove{layer="Mist"}` removes it. Each change must compile. Patch objects
  merge by field. Arrays and flipbook layouts replace the previous value.
  Unchanged recipe references and explicit zero overrides survive edits.
  See the [effect format](../editor/vfx.md#version-1).
- Try the [Silkwing halo](../examples/automation/vfx-procedural.lua) to
  build a morph target cloud, retime a gradient or curve, and capture the
  result. When patching the number of values, update the corresponding
  `sizeKeys`, `opacityKeys` or `colorKeys` array too.
- Use `kaiju.vfx.bake_surface{layer="Sparks",mesh="cube"}` on a draft to
  [emit from a mesh](../editor/vfx.md#emit-from-a-mesh). Supply a project
  mesh ID or path to use your own geometry. Select a part with `#mesh=`.
  Inspect the returned `triangleCount`, then preview or save the draft.
  The snapshot counts toward the 1 MiB automation source limit. Bake again
  after editing a mesh. Both headless and attached sessions support baking.
- Finish with one of `preview`, `variation`, `discard` or `save`. Keep it
  separate from stage changes and other commands. A script error cancels the
  operation. Image capture runs after commit and can fail independently.
  In the active VFX workspace, `kaiju.history.undo()` and
  `kaiju.history.redo()` use VFX history. Call each in a separate script.
- In the live editor, `kaiju.vfx.seek{time=1.4,solo="Echo"}` pauses and
  isolates Echo. Use `solo={}` to clear solos and `playing=true` to resume.
  Existing mute settings still apply. Run seek separately from edits.
- For a live GPU preview, use `kaiju.vfx.preview{resolution="adaptive",overdraw=false}`.
  Choose `full`, `half`, `quarter` or `adaptive` for eligible weighted particles.
  In the VFX workspace these controls sit below the effect library.
  Use `kaiju.vfx.seek{time=1.4,overdraw=true}` to inspect overlap at a fixed tick.
  Read the requested settings from `kaiju.vfx.current().resolution` and
  `.overdraw`. The workspace keeps them across edits, comparisons and live
  captures. Omitted values stay unchanged. These controls require the live
  editor and never change the saved effect.
- Choose **Move source** or call `kaiju.vfx.preview{moving=true,time=1}`
  to test trails and distance emission. The source follows a horizontal
  circle of radius one every four seconds, sampled at each simulation tick.
  Motion starts disabled and never changes the asset. Read
  `kaiju.vfx.current().moving` and use `moving=false` to reset. Editor and
  headless captures inherit preview motion for the current effect and its
  variations. Pass `moving` to override it for one capture, or use
  `kaiju.vfx.profile{moving=true,time=1}` to measure a moving simulation.
- Try [Starlight shower](../examples/automation/vfx-events.lua) to drop six
  particles and emit rings and spray at the actual [collision points](../editor/vfx.md#collisions-and-secondary-emission).
  `kaiju.vfx.preview{trigger="rain",time=0.6,playing=false}` fires the named
  event once at tick zero of every replay. `current().trigger` reports the
  selection. Use `trigger=""` to clear it. Capturing the current effect
  inherits its trigger. Pass `trigger` to override it for one capture or
  sample a variation. Pass it explicitly to
  `kaiju.vfx.profile{time=0.6,trigger="rain"}` to measure that replay.
  A headless player can collide with authored shapes. Use the game to test
  scene physics and custom collision queries.

### Drive exposed parameters

[Aurora signal](../examples/automation/vfx-parameters.lua) binds one charge
control to a fountain's emission rate and a shockwave's size. Run it in a
fresh VFX workspace, then change the color and direction at the same tick.

```lua
local fx = kaiju.vfx
local current = fx.current()
local controls = current.overrides
controls.tint = {1, 0.24, 0.1, 1}
controls.drift = {-0.8, 2.2, 0}
fx.preview{parameters=controls, time=0.5, playing=false}
kaiju.render.capture{target="vfx", time=0.5}
return current.parameters
```

- Read `inspect().parameters` for authored names, types, defaults and float
  ranges. Read `inspect{layer="Fountain"}.layer.bindings` for the targets.
  Use `patch{set={parameters=...}}` to replace declarations and
  `patch{layer="Fountain", set={bindings=...}}` to replace a layer's bindings.
  Clear a list with `{}`. Each edit must leave every reference valid.
- `preview` and live `seek` accept a complete `parameters` table. Supply
  numbers, three-component XYZ arrays or four-component RGBA arrays by exact
  name. `parameters={}` restores all defaults. Omit the option to preserve
  compatible overrides when editing the current effect. Invalid names, types
  and ranges reject the whole update. Overrides never modify the saved asset.
- Capturing the current effect replays its overrides from tick zero. Use
  MCP `capture` with `{"target":"vfx","time":0.5,"parameters":{"charge":1}}`
  for a one-shot comparison. Saved assets, private variations and `profile`
  start from authored defaults. Pass `fx.profile{time=0.5,parameters=current.overrides,trigger=current.trigger}`
  to profile the same parameter and event settings.

Try the [Helix study](../examples/automation/helix.lua) in a fresh workspace.
It builds a beam, coil, trails, mesh burst, decal, refraction and a point light
using the same recipes as the inspector. To change winding in an open study,
run `local fx=kaiju.vfx; fx.current(); fx.patch{layer="Spiral",set={appearance={turns=-2,coil=0.35}}}; fx.preview{}`.
Headless captures show approximate mesh and decal silhouettes and expanded
strips. Use live capture for opaque depth, project assets, distortion and lights.

### Compare and measure

With `vfx.direction`, use `autoFrame=true` with `shots` for angle, lighting,
parameter and variation sweeps. `vfx.bounds` samples a draft before capture.
`vfx.optimize` tests emission rates on a private draft. Attach to compare
the results against a GPU budget with `profileFrames` and `gpuBudgetMs`.
For examples and loop baking see [Direct and compare particle effects](vfx_direction.md).

In a persistent session, end an edit with `fx.variation{name="Late"}` in
place of `fx.preview{}`. The artist's source stays unchanged. Use MCP
`capture` with the following arguments to sample the private version.
Omit `variation` to compare the original at the same times.

```json
{"target":"vfx","variation":"Late","times":[0.6,0.8,1.1,1.4],"columns":2,"width":1280,"height":720}
```

Use `time` for a single frame or `times` for 1–16 frames in row-major order.
Times round to the nearest 60 Hz tick within 0–120 seconds and must fit
the live timeline. Width and height apply to the whole PNG, up to 2048
each. Set `layer` for one layer. Headless capture accepts a saved `path`
or `id`, plus `lookAt` and vertical world-space `span` for framing.
Headless replay stops at 120 million live sprite-ticks and rendering at
64 million clipped sprite rectangle pixels. Lower the time or resolution
if needed.

For a short MP4, use the local CLI with FFmpeg on `PATH` or set
`KAIJU_FFMPEG`. It streams sampled frames to the local encoder. Choose
a fresh output path, even dimensions, 1–300 frames and 1–60 fps. The clip
starts at `--time` (default zero). Leave the editor camera and source
unchanged while the CLI captures successive batches.

```powershell
& $kaiju render --attach --target vfx --time 0.2 --frames 48 --fps 24 --out cast.mp4
& $kaiju render --project $project --effect Content/Fire.vfx --frames 60 --fps 30 --out fire.mp4
```

Inspect `vfx.variations` to list up to eight named snapshots. Use
`fx.open{variation="Late"}` to continue editing or
`fx.preview{variation="Late"}` to apply it. If the underlying editor
document changed, read its current source and reapply the edits. Free a
slot with `fx.discard{name="Late"}`. A one-shot CLI process forgets snapshots
when it exits.

- Inspect `vfx.profile` with `time` and optional `path`, `id`, `variation`
  or `layer`. It reports single-threaded CPU step times in nanoseconds,
  current and peak populations, layer bounds and dropped births. Isolating
  a layer changes visible counts while the full simulation continues.
- In the live editor `kaiju.vfx.current().execution` maps each layer name
  to `cpu`, `analytical` or `compute`. The `layerLightingPercent` map reports
  [lighting tiers](vfx_adaptive_lighting.md) before view-specific adjustments.
  Both GPU paths dispatch before the
  associated graphics pass. The `vfx_compute` timestamp includes spawning,
  simulation, culling and compaction. See [GPU execution](../editor/vfx.md#gpu-execution)
  for selection rules and the difference between random streams.
- In the active VFX workspace run `kaiju.vfx.gpu_profile{frames=30}`
  separately. The response's `action` contains Vulkan frame and pass
  medians and p95 in nanoseconds, omitted frames and dropped query counts.
  Use 1–240 samples on a device with timestamp support. All editor views
  contribute. Passes may overlap, and weighted particles share the transparent
  pass with other content. Compare the same paused pose with layers isolated.

### Save an effect

With save permission, use `kaiju.vfx.current(); kaiju.vfx.save{path="Content/Twin.vfx"}`
in the editor. A new path creates a new asset and refuses to overwrite a
file. Use `save{}` after `current()` or `open` to update an existing source.
Stale file or editor revisions fail. The committed response includes
`action.id` and `action.path`. Headless writes require `--allow-save` and a
project without an active editor writer. Read back the saved version with
`inspect vfx.inspect --params '{"path":"Content/Twin.vfx"}'` and capture
with `render --project DIR --effect Content/Twin.vfx --time 1.4 --out saved.png`.

## Inspect component schemas

Use `kaiju.supports("components")` to check availability. The same calls work
in a headless project, the Scripting workspace and an instrumented debug game.
They read field definitions without attaching a component or changing the stage.

```lua
local matches = kaiju.components.list{query="Camera*", limit=10}
for _, row in ipairs(matches) do
    if row.name == "CameraEntityData" then
        return kaiju.components.describe{id=row.id}
    end
end
```

The list contains `id`, `name`, `language` and `version` in ID order. The optional
`query` matches a case-insensitive substring or glob on the ID or name.
Use the exact returned ID for `describe` to get the ordered [fields and their
metadata](../editor/programming/data_binding.md#component-schemas). For the
writable built-in aliases and their initial values, keep using `kaiju.stage.components()`.
Unsigned values above Lua's signed integer range arrive in Lua as decimal
strings. Direct MCP `inspect` results keep the original JSON numbers.

```powershell
& $kaiju inspect components.list --project $project --params '{"query":"Camera*"}'
& $kaiju run .\docs\examples\automation\components.lua --project $project
```

| Session | Where the schema comes from |
| --- | --- |
| Editor | The editor's current discovery snapshot, which may be the last successful scan while code is broken. |
| Headless | The saved debug sources, scanned once per request that uses these operations. A content-only project without `src/go.mod` gets the built-in catalog. |
| Debug game | The compiled registry of the running build. Source-only enum names are unavailable. |

For headless Go projects, keep the project's `go.work`, engine sources, a
compatible local Go toolchain and cached dependencies available. Discovery
uses CGO-disabled desktop settings and never launches the game. If a scan
fails, fix the reported diagnostic and retry. Other stage operations still work.

## Attach Go and Lua components

In the editor or a headless authoring session, use a component's exact ID as
the key in `components`. Supply an empty table for the declared defaults, or
provide field values using the names returned by `kaiju.components.describe`.
For example, in a project with one Spinner component and a field named `speed`,
the following script creates a cube and sets its rotation speed.

```lua
local matches = kaiju.components.list{query="Spinner"}
assert(#matches == 1, "Expected one Spinner component")
local id = matches[1].id
local stage = kaiju.stage.current()
local cube = stage:create("cube", {components={[id]={}}})
cube.components = {[id]={speed=45}}
assert(cube:describe().components[id].speed == 45)
```

Updating a binding preserves other fields and applies any pending schema
migrations. Use `cube.components = {[id]=false}` to detach it. An edit fails
if the entity has multiple instances of the requested component. Stage edits
participate in the usual script transaction and require an explicit save to
persist to disk. Gameplay callbacks run when the game loads the stage.

## Work with project content

| Task | Start here | How changes persist |
| --- | --- | --- |
| [Import assets](automation_assets.md) | Review `kaiju.assets.plan_import`. Use the revision when calling `kaiju.assets.import`. | Read `action.id` after a successful import. In the next script create a mesh with `s:create("mesh",{mesh=id})`. |
| [Create a HUD](automation_ui.md) | Create and patch native `.kui` documents with revision checks and typed bindings. | Use `ui.preview{}` then `ui.resume()` across calls, `ui.apply` to update unsaved work, or `ui.save` for disk. |
| [Animate a platform](automation_animation.md) | Add transform keyframes, sample a pose and test playback in a game. | Timelines are stage edits. Use the same undo, variations and save flow as other entity changes. |

A UI save or import requires save permission. Run one content write per script, separately from stage changes and variations. The adapter checks permission again before the write. A script error discards the queued write. The stage undo stack covers stage edits only.

Pass structured inputs to `inspect`, `run`, `eval` or `test` with `--params`. Scripts read the object with `kaiju.params()`. For example, on the saved Lift stage in PowerShell 7.3+ use the following commands.

```powershell
& $kaiju inspect animation.sample --project $project --stage Lift --params '{"id":"Lift","time":0.5}'
& $kaiju eval 'return kaiju.animation.sample(kaiju.params())' --project $project --stage Lift --params '{"id":"Lift","time":0.5}'
& $kaiju render --project $project --stage Lift --target material --time 0.5 --out lift.png
```

## Compare variations

Use a persistent session. Each call below is a separate script.

```lua
kaiju.history.preview("Taller")
local c = kaiju.stage.current():get("Column 1")
c.scale = vec3(0.55,5,0.55)
if kaiju.supports("capture") then kaiju.render.capture{target="geometry"} end
return c
```

```lua
return kaiju.history.list()
```

```lua
kaiju.history.accept("Taller")
```

A session holds up to eight named variations in memory. Review `changes` and `version` from the list. To accept only selected changes, use `kaiju.history.accept(name,{id1,id2},version)`. Pass `nil` for the IDs to accept everything. Accepting consumes the entire draft. Use `kaiju.history.discard(name,version)` to drop it. A version check protects against a draft being replaced between review and approval. The merge preserves unrelated changes and rejects conflicts or missing dependencies. Restarting the session clears drafts. Everyone connected to one server shares the session.

## Editable generated scenery

Use named Stage primitives for simple layouts. If the game builds meshes in Go,
reuse that generator from an export command or an opt-in test in the game project.
Split the output at logical object boundaries before combining by material.
Keep vertices relative to the pivot where the artist should move or rotate the
object. For example, with `km` imported from
`kaijuengine.com/rendering/loaders/kaiju_mesh`, append one part at a time.

```go
set.Meshes = append(set.Meshes, km.KaijuMesh{
    Name: name, Key: key, Verts: vertices, Indexes: indices,
    Node: km.KaijuMeshNode{Name: name, Position: pivot, Scale: matrix.Vec3One()},
})
```

Write the bytes from `set.Serialize()` to a GLB under the project's `Imports/`.
Review `assets.plan_import` and pass the revision to `assets.import` in a separate
call. Use `assets.place_model` for a hierarchy or create each mesh using the
imported asset ID and its returned `#mesh=` key. Parent material parts with the
same pivot under the named object at zero offset. Share assets across repeated
instances. Use Stage references and `stages.Bind` for moving objects and animate
the loaded entities from Go. Remove the corresponding runtime creation loop.

```lua
local s = kaiju.stage.current()
local e = s:get("Arch")
e:set{worldPosition=vec3(4,0,-8),rotation=vec3(0,30,0)}
return kaiju.stage.bounds{id=e.id}
```

For a project material that uses a stock engine shader, inspect
`e:describe().shaderProperties` before editing. PBR exposes `VertColors`
and `MeRoEmAo` (metallic, roughness, emissive, ambient occlusion).
Use `e:set{shader={VertColors={1,0.5,0.25,1}}}` to tint one instance.
Unlit materials expose `Color` and `UVs`.

Bounds report the world-space minimum, maximum, center and size of indexed
vertices. Pass `descendants=false` to measure only the selected mesh. Use
the center as the capture target (`lookAt`). In the editor, check
`actions.can_run` and call `actions.run("stage.selectById",{id=id})`, then
`actions.run("stage.focusSelection")` in a separate script. Capture `viewport`
to see the selection. Pin a Stage camera and capture `camera_preview` for
composition. Verify references, save when authorized and check the saved
scene in a playtest, especially when game code adds effects or drives a camera.

## Verify a result

Use MCP `capture` or include `capture` options alongside `script` in `execute`. A script can also request one image with `kaiju.render.capture{target="viewport",settle=3}` or `kaiju.test.capture`. The image arrives in the tool response after commit. A capture failure at that point leaves edits applied. The CLI writes PNG bytes only when an output path is provided.

| Session | Capture targets |
| --- | --- |
| Editor | `editor` for the window or `viewport` for the live Stage or Lighting area. In both editor and headless sessions use `ui` after `kaiju.ui.preview{}` for an isolated native render with per-element metrics. |
| Instrumented game | `game` for a presented frame. |
| Vulkan scene | `production` renders the stage snapshot with authored lighting on a hidden desktop surface, free of viewport adjustments. It accepts an explicit camera or automatically frames the scene, even when attached. Headless `viewport` uses the same renderer with the session display, [world markers](world_markers.md), XZ grid and a one-unit snap increment. Headless scenes omit transform gizmos. See [Lighting](lighting.md) for limits and timing options. |
| Headless | `geometry`, `material`, `object_ids`, `normals`, `wireframe`, `depth` or `lighting`. Choose `width` and `height` from 1 to 2048, `camera` by ID or name, or `eye` and `lookAt` vectors. A named `variation` can be rendered before acceptance. |

Windowless previews use Vulkan compute to rasterize project mesh triangles and basic colors. The response lists visible IDs, pixel bounds and object indices. The `object_ids` image encodes indices in RGB, least significant byte first. `lighting` shows a neutral directional light. Use `material` to sample the first texture with a color tint and basic lighting. Supply `time` in seconds to sample transform timelines on a temporary stage copy for any headless pass. These previews omit skeletal deformation, shadows and custom shader evaluation. Triangles crossing the camera plane can disappear. Use a live capture for final appearance.

## Register a reusable tool

```lua
return kaiju.editor.tool{
    name="Steps",
    parameters={count={type="int",min=1,max=50,default=5}},
    execute=function(p)
        local s = kaiju.stage.current()
        for i=1,p.count do s:create("cube",{position=vec3(i,i,0)}) end
        return s:summary()
    end
}
```

Run the definition alone. Then call `return kaiju.editor.run_tool("Steps",{count=8})` in the same session. In the editor, the command palette opens a parameter form with editable defaults. Session tools live in memory. Package a [Lua extension](../editor/plugins.md) to keep a tool across editor restarts. Registered tools can query state, work with temporary drafts and make reversible edits. Supported parameters are `int`, `float`, `bool`, `string` and `material`.

## Author materials through MCP

Try [Enchanted Glass](../examples/automation/material_exploration.lua) to
shape a lighting response, paint a mask and preview a gameplay input.
The [exploration guide](../editor/material_exploration.md) covers gallery
permissions, transient previews, Vulkan measurements and publishing.

Inspect `session`, search `help` for `material`, then use `execute` with Lua.
Both session modes share [Material Studio](../editor/material_studio.md)
source, typed graph edits, the compiler and project assets. To try
[Sea Glass](../examples/automation/material.lua) in an isolated Vulkan preview,
run the following command from the engine checkout. Set `$project` to the
directory containing `database/project.json`. Preview and save require
`glslc` on PATH.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/material.lua --project $project --target studio --out glass.png
```

### Find the project's style

Inspect `material.library` with optional `filter` to search preset,
effect and project material names. Use `material.style` to find functions,
palette colors and exposed controls. For example, send
`{"query":"material.style","params":{"path":"Content/Ice.material"}}`
to MCP `inspect`. Native shader assets lack Studio source.
For a Studio material, use `stack.import` or `function.import` to copy the
actual implementation into another draft. Shared functions inside one
document affect all their callers. Use `layer.local` before customizing one.

```lua
local library = kaiju.material.library()
local glass = kaiju.material.inspect{preset="toon-glass"}
-- For a project asset use kaiju.material.inspect{id="Content/Glass.material"}
return {effects=library.effects, layers=glass.layers, controls=glass.source.document.parameters}
```

### Propose and review changes

A draft lasts one script. Start with `m.create{name="Vial"}` for a blank
material, `m.create{preset="toon-glass"}`, `m.open{path=...}`, or
`m.current()` for unsaved work. Inspect `material.operations` for portable
node signatures, `material.edits` for commands and `material.graph` for
typed connections. See the [patch reference](material_edits.md) for all
edits. Use one batch for interdependent operations. A failed patch leaves
the draft unchanged.

After previewing Sea Glass, run the following scripts separately in the
same persistent session. First protect the artist's painted reflection.

```lua
local m = kaiju.material
local d = m.current()
m.lock{revision=d.revision, locks={{kind="layer",id="layer.highlight"}}}
```

Create a private proposal. Preview, variation, lock, unlock, discard and
save commands commit only after the script succeeds. Queue one as the last
action in its script, separately from stage changes.

```lua
local m = kaiju.material
local d = m.current()
m.patch{revision=d.revision, edits={
    {op="set",id="tint",value={0.25,0.55,0.9}},
    {op="set",id="opacity",value=0.85}
}}
assert(m.validate().valid)
m.variation{name="Lagoon"}
```

Inspect `material.compare` with `params={"variation":"Lagoon"}` for the
original proposal. To compare against intervening edits, call `m.current()`
and then `m.compare` in one script. Accept just the tint below. The review
retains unrelated changes since the proposal was created. A conflict on a
selected path requires a new decision. Omit `paths` to accept all proposed
changes when there are no conflicts. Acceptance changes only the draft.

```lua
local m = kaiju.material
local d = m.current()
local diff = m.compare{variation="Lagoon"}
assert(#diff.conflicts == 0)
m.accept{variation="Lagoon", revision=d.revision,
    proposalRevision=diff.proposalRevision, paths={"parameter/tint"}}
local options = {}
if kaiju.supports("material.live") then options.compare = true end
m.preview(options)
```

`m.variations()` lists up to eight session snapshots. Reopen one with
`m.open{variation="Lagoon"}`, compare two using `against`, or remove it
with `m.discard{name="Lagoon"}`. Session locks belong to the automation
session and material asset ID. Unsaved drafts share the session's unbound
slot. Clear session locks with `m.current()` and `m.unlock{all=true}` in
a separate script. Saved [artist protections](material_edits.md#artist-protections-and-session-locks)
apply to manual and automated edits and can only be released in Studio.
Reload `m.current()` after an artist edit. The editor rejects stale publication.

### Render, diagnose and refine

Use MCP `capture` with `{"target":"studio"}` or request capture in the
`execute` envelope. A capture failure after commit leaves the edit in
place. Inspect the current revision before retrying. Pass `revision` to
capture to reject stale images.

Use `m.clips{mesh=id}` to list playable clips and `unsupportedCubic`.
Pass `pose={clip="Walk",time=0.5,loop=true}`, `shadows=true` and
`ground=true` to preview a specific instant. See
[diagnostic replay](material_diagnostics.md#inspect-a-moving-character)
for matching pixel and GPU measurements.

- **Attached editor** — `m.preview{mesh="selected",rig="daylight",exposure=1.2}`
  shows the last selected Stage mesh. Add `pose={stage=true}` to follow its
  bones. For a clip, add `playing=true` and `speed=1` to animate the view.
  Use `playing=false` to hold the current pose. Other choices include sphere, cube,
  plane, capsule or project mesh ID. Rigs include studio, daylight, night
  and stage. Use `node` and optional function `scope` to isolate a branch.
  Call preview without a node to restore the full graph. After the current
  build is live, `compare=true` pins it beside the edit and `compare=false`
  releases it. The graph change is one Studio undo step. Capture waits for
  the current build and rejects the fallback image from an earlier build.
- **Headless** — capture the preview or specify a private `variation`.
  The production Vulkan worker renders the compiled material on
  an isolated mesh without writing an asset. Configure `mesh`, `eye`,
  `lookAt`, `rig` (studio, daylight or night) and `exposure` on capture.
  Compare up to eight shots on a contact sheet. Each frame reports its
  revision and normalized RGBA difference from the first cell, including
  background. The existing `material` target is a simplified stage pass.

```json
{"target":"studio","width":960,"height":320,"columns":3,
 "shots":[{"rig":"studio"},{"variation":"Lagoon"},{"variation":"Lagoon","rig":"night"}]}
```

Check `m.validate().diagnostics` or pass `source` to diagnose a candidate
before opening it. `m.compile{backend="mesh",stage="fragment"}` emits
source and line mappings. Choose mesh pass `surface`, `picking` or
`shadow` where enabled. Portable backends are `glsl` and `wgsl`.
`m.profile()` counts optimized operations, samples, uniform bytes and
variants. These are static counts. Compare images and GPU timings under
matching capture conditions before choosing a cheaper proposal.

### Save and apply

With save permission, use `m.current()` followed by
`m.save{path="Content/Lagoon.material"}` for a new asset. Omit the path
to update the opened asset against its disk revision. Check `action.id`
and any reload warning. Headless writes require `--allow-save`.
Inspect the saved ID again in a fresh session. In a separate script,
use `kaiju.material.apply{entity="Bottle",path="Content/Lagoon.material"}`
to change a mesh in Stage. Stage history and stage persistence are separate
from saving the material.

## From imported assets to a running game

1. [Place or refresh a Blender hierarchy](blender_reimport.md) with
   `assets.place_model` or review `assets.plan_reimport` before `assets.reimport`.
2. [Bind Stage roles to Go](stage_references.md) and inspect
   `kaiju.stage.references{}` for broken targets before launching.
3. [Preview a live game with the HUD](live_game_preview.md) in Stage and
   capture a camera snapshot from a running development build.
4. [Inspect audio sources and triggers](audio_diagnostics.md) in the monitor
   or use `kaiju.game.audio{}` to check a cue across simulation ticks.

## Input actions

Open **Settings → Input actions** to bind named controls in a game project.
New projects start with an empty action map (`[]`). Choose **Add action**,
give it a name and add at least one binding. Game code decides how to
respond to each action.

Select **Save actions** and rebuild.
The map lives in `src/game_host/input_actions.json`. The new project template
embeds it in debug and release builds. An editor session and a headless
session both read the saved map. Pending Settings edits remain local until
saved. Reload discards them. Inspect the latest revision before retrying a
conflict.

| Operation | Use |
| --- | --- |
| `input.current` | Read the path, revision and complete ordered action list. An absent file returns an empty list and revision `missing`. |
| `input.controls` | List accepted key, button and axis names and the number of gamepad devices. |
| `input.validate` | Check a proposed list without writing. Inspect `valid` and the optional `error`. |
| `input.save` | Submit the complete list and current revision in a separate script with save permission. An explicit empty list clears bindings. Check `action.revision` and reopen. |
| `game.actions` | In a running instrumented game, inspect `configured`, simulation `frame` and a table indexed by action name. |

Run [input_actions.lua](../examples/automation/input_actions.lua) for a
read-only example. To add or replace menuNext in a closed game project,
pass `--params '{"save":true}' --allow-save`. Use `--attach` and the editor's
save grant for an open project. The example preserves unrelated bindings.

Each action has a unique case-sensitive `name` and one or more `bindings`.
Each binding chooses one of `key`, `button` or `axis`. Controller `device`
indices start at zero. Use a negative `scale` for the opposite direction.
Omitted or zero scale means one. An axis `deadzone` in [0, 1) removes center
drift and rescales the remaining travel. Values add and clamp to [-1, 1].
A positive `repeatInterval` enables repeat in simulation seconds. The first
repeat occurs after `repeatDelay`, or one interval when the delay is zero.

### Read actions in Go

The host samples `host.Input` once before gameplay components and concurrent
updaters on each simulation tick. Read it in gameplay callbacks. Do not
update it again or reconfigure it from a worker. A complete tap can report
both Pressed and Released with Held false. Repeats excludes the initial press.
This example uses `menuNext` from the optional Lua example above.

```go
package example

import "kaijuengine.com/engine"

type Menu struct {
    Index int
}

func (m *Menu) Update(host *engine.Host) {
    next := host.Input.State("menuNext")
    if next.Pressed {
        m.Index++
    }
    m.Index += next.Repeats
}
```

Existing projects keep their Go files. Select a compatible SDK and save an
action map first. Import `_ "embed"` and `"kaijuengine.com/platform/hid"`
in `src/game_host/game_host.go`. Add the following at package scope and call
`installInput(host)` during launch, handling its error before starting gameplay.

```go
//go:embed input_actions.json
var inputActions []byte

func installInput(host *engine.Host) error {
    config, err := hid.ParseActionConfig(inputActions)
    if err != nil {
        return err
    }
    host.Input, err = hid.NewActionMap(config)
    return err
}
```

For a temporary runtime remap, call `host.Input.Configure(config)` on the
host thread between ticks. It resets action state on success and preserves
the old bindings on failure. The editor file remains unchanged.

### Test a mapped action

In a paused game, `configured` indicates that the host has an action map.
A new project reports `configured=true` with no actions. To run this check,
save the optional `menuNext` example, rebuild and launch the game paused.
Avoid extra steps or settle frames until the edge has been inspected.

```lua
local g = kaiju.game
local map = g.actions()
assert(map.configured and map.actions.menuNext)
g.press("Down")
local tap = g.actions().actions.menuNext
assert(tap.pressed and tap.released and not tap.held)
g.step(1)
assert(not g.actions().actions.menuNext.pressed)
```

The driver holds a controller axis for `hold_frames` ticks (one by default)
and centers it before returning. Check the game's response to verify
the applied magnitude. For an axis bound with a deadzone of 0.2, an input of 0.6
produces a value of 0.5 during the hold.

## Extend automation

Keep the four MCP tools stable. `src/automation/mcp` handles the protocol and transports, `automation/session` serializes requests and builds Lua bindings, and `automation/scripting` limits the VM and converts values.

1. Put portable project logic in `src/editor/authoring`. Provide a handler in `src/editor/automation/operations.go` and add a descriptor to `documentMethods`. For example, `table("animation.sample", session.Read, "kaiju.animation.sample{id=e.id,time=0.5}", animate)` registers a Lua function, its help entry and inspection support. Only positional arguments or special handles need a wrapper in `automation/session/api.lua`.
2. Choose the effect from the table below. A session advertises only operations it can provide. Put live-only behavior behind the editor adapter or in `engine/aidriver` for game controls. For a game method taking an options table, use `session.Operation` with `Bind: true` and dispatch it in the game batch.
3. Exercise the method through the session handler. Test denied calls and errors as well as success. For persistent edits, reopen the project and verify the result. See `src/automation/session/operations_test.go`, `src/editor/automation/content_test.go` and the `automation-editor` integration test.

| Effect | Contract |
| --- | --- |
| `Read` | Accept inspection without modifying state. |
| `Edit` | Mutate the private stage copy. Successful edits enter stage history together. |
| `Draft` | Modify scratch data that expires at the end of the script. |
| `Save` | Require save permission. Defer disk changes to commit and recheck the project and permissions in the adapter. |
| `Command` | Perform a host or session action. Check any required grants in the handler. |

Registered Lua tools can use read, edit and draft methods. Keeping save and command calls outside these tools lets callers review side effects separately.
