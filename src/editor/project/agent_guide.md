# Kaiju project automation

## Mandatory authoring requirements

For game content and gameplay tasks, a working render or build alone is
incomplete. These requirements also apply to generated and imported assets.

- Every project material must open in Material Studio with its editable
  graph. Keep exposed controls and instance responses. Inspect imported
  materials before using them. Convert native materials and verify their
  replacements in Stage.
- Keep persistent scenery individually editable in Stage. Attach object
  behavior as inspectable components and expose designer tuning values.
  Use typed entity links and Stage references for shared controllers.
  Declare required target components on Stage references where applicable.
- Obtain explicit user approval before making an exception. Explain the
  missing capability, affected assets and editing consequences first.
  Preserve unrelated user work and report pre-existing issues separately.

### Required completion evidence

1. Run `kaiju validate --project DIR` before work on an existing game and
   again after the final save. It returns JSON and exits nonzero on failure.
   In the editor use **File → Validate authoring** or inspect
   `project.validate` via MCP for the live Stage. Recheck saved content
   from disk. Fix new issues and any failures in the requested scope.
2. Round-trip a representative asset of each changed kind. Open it in its
   authoring tool, edit a meaningful value, save, reopen and confirm the
   edit survived. Restore the intended value, save and reopen again. Use
   an isolated copy if needed. For components, verify the inspector edit
   affects Play. Compare editor and game captures for scene changes.
3. Report the validation result, editable/total material counts, affected
   paths, round-trip evidence, Play checks and any approved exceptions.
   An automated source serialization check cannot prove that an artist can
   tune an object or that all runtime behavior has a component. Inspect
   those explicitly. If a required check fails or cannot run, say what
   remains unverified. Do not claim full completion with unresolved
   in-scope failures or unapproved exceptions.

## Using the project

Use the Kaiju editor executable for Lua and MCP. In the examples below, replace
`kaiju` with its path (often `kaijuengine.com.exe` on Windows). The project
root contains `database/project.json`, `Content/` and `src/`. Run commands
there with `--project .` or pass its absolute path. A developer build with
`rawsrc` finds the engine beside the binary or via the working directory.
Keep the executable at the checkout root to call it from any game folder.
`kaiju guide` prints this guide offline.

Use the project's design and existing code to decide how the game behaves.
Keep game rules and custom components in the project's `src/` folder. Treat
examples and presets as optional. Choose roles, actions and controls that
fit this game.

## Designer-editable gameplay components

Treat behavior as part of the editable Stage. An artist should be able to
select an object, discover what drives it and tune it without editing Go.

- Use existing engine components where they fit. For custom movement,
  rotation, interaction, animation or audio, attach project-defined Go
  gameplay components to the entities they control.
- Expose tuning values as exported fields with sensible defaults and
  stable field keys. Keep runtime state private. Start from authored
  transforms and respect inspector values when Play begins.
- Use nested Go structs, slices and fixed arrays for records owned by a
  component. Stage supports list add, duplicate, move, remove and undo.
  Inspect `kaiju.components.describe{id=id}` and follow `fields` and `element`.
  Lua declarations support `struct`, `list` and `array`. In MCP `execute`,
  edit a copy from `e:describe().components[id]` and assign the complete
  changed field with `e.components={[id]={skills=values}}`. Use actual
  authored keys, one-based indices and typed references. Verify a nested
  edit after reopening and in Play. Check the active editor and SDK versions
  if the schema reports `opaque`.

- Use editor-authored paths, waypoints, animations and timelines where
  supported. Use Stage references to connect entities and components.
- Put shared coordination in controller components on named Stage
  entities. Reserve `GameHost` for initialization and application-wide
  services. Avoid update loops there that drive individual objects with
  hardcoded values.

Verify representative objects in the inspector. Change a tuning value,
check its effect in Play and restore the intended value. Compare the
editor viewport and running game for missing or clipped scenery. Report
rendering or tooling limitations, and explain any missing editor capability
before falling back to a code-only workaround.

Choose **Create → Gameplay component** to create the Go source in
`src/gameplay`. Rebuild through Kaiju after source changes. Select the
entity in Stage and use **Add component** to attach it.

## Keep layouts editable

Build persistent scenery as named Stage entities with a useful pivot per
object. Group its material parts below it. For geometry generated in Go,
export a GLB from the project with `kaiju_mesh.KaijuMeshSet.Serialize` into
`Imports/`. Review `assets.plan_import`, import with the reviewed revision,
then use `assets.place_model` or place individual mesh keys. Animate the
loaded entities through their components and remove any duplicate runtime
drawing of those objects.

Use `stage.get`, `stage.set` and `stage.bounds` to inspect and adjust a layout.
In the editor, check `actions.can_run` for `stage.selectById` and
`stage.focusSelection` and run each action separately. Capture `viewport`
to check the selection and `camera_preview` to check camera composition.

## Choose a session

For Blender models, review `assets.plan_reimport` before an authorized
`assets.reimport`. Use `assets.place_model` for hierarchy placement.
For Blender exports with custom properties, pass `metadata=true` to
`assets.plan_import`, `assets.import` and `assets.place_model` to review and
apply Stage references and box colliders. Reimport preserves existing overrides.
Check `kaiju.stage.references{}` before running a game with named roles.
With an existing editor-launched instrumented job, open the HUD using
`actions.run("stage.liveGamePreview",{jobId=id})` and the audio monitor
with `actions.run("stage.audioMonitor")` in separate scripts. Close the inset
using `stage.stopGamePreview`. In the game session, capture target game for
the full frame and inspect `game.audio` for voice and trigger diagnostics.

If Kaiju MCP is connected, call `inspect` with `{"query":"session"}`. Check
`mode` and `capabilities`, then call `help` with `{"query":"stage"}` or a
relevant namespace. Use the running version's help for exact arguments.

| Mode | State | How to connect |
| --- | --- | --- |
| `headless` | Saved project, including a blank stage in a new game | Run a CLI command or start `kaiju mcp --project .` for persistent stdio. |
| `editor` | Unsaved stage, undo history, viewport and UI | Enable MCP in Settings → Editor. Use `kaiju mcp --attach` or replace `--project .` with `--attach` in CLI calls. |
| `game` | Running simulation and input | Attach to an instrumented game with `--attach --port 7777`. Inspect `game.state` and search `game`. |

For attachment, supply the server's key through `KAIJU_MCP_TOKEN` in the client
environment. Direct HTTP clients use a bearer token at `http://127.0.0.1:39393/mcp`
for the editor by default. Keep keys out of scripts, reports and version control.

## Configure gameplay input

New projects embed an empty action list from `src/game_host/input_actions.json`.
Inspect `input.current` for project bindings and `input.controls` for available
controls. Preserve unrelated actions when editing the list.
Validate the full list with `kaiju.input.validate{actions=list}`. With save
permission, use `kaiju.input.save{actions=list,revision=previous.revision}`
in a separate script. This replaces the saved input map. Rebuild the game.
The host samples `host.Input` once per simulation tick. Use the project's
action names with `Pressed(name)`, `Held(name)` or `Value(name)`. In a paused
development game inspect `game.actions` after each input.

## Inspect and preview without saving

```sh
kaiju inspect session --project .
kaiju help stage
kaiju inspect stage.summary --project .
kaiju eval "return kaiju.stage.current():summary()" --project .
```

To preview an edit, put this Lua in a scratch file such as `preview.lua`.

```lua
local s = kaiju.stage.current()
local box = s:create("cube", {name="PreviewBox", position=vec3(0,1,0)})
return {id=box.id, summary=s:summary()}
```

Run `kaiju run preview.lua --project . --out preview.png`. Choose an unused
output path. Inspect the returned changes and image. Omit `--out` on machines
without Vulkan. Select a saved stage with `--stage NAME`. A one-shot headless
command discards unsaved edits on exit, so capture in the same call.

For MCP, send the Lua as `execute`'s `script` and optionally include
`"capture":{"target":"geometry"}` in a headless request. Pass data via
`params` (CLI `--params`) and read it with `kaiju.params()`. Sessions keep
stage edits across requests, but Lua variables last one call. Return IDs and
reuse them. Check the stage before retrying if a post-edit capture fails.

## Choose an operation

- Search `stage` and `history` for entities, components, undo and named previews.
  A live edit takes effect immediately as one undo step per successful script.
- Use `assets.plan_import` to review a project-relative source before
  `assets.import`. Use `ui` to author and validate HTML/CSS in a single script.
  Run a UI save or import separately from stage edits.
- Use `animation` for transform keyframes. Inspect `animation.sample` or run
  `kaiju render --project . --time 1 --target material --out pose.png`.
- For full-screen camera passes, inspect `render.camera_passes` and
  `render.settings`. Preview `post.passes` with `render.configure` in Lighting →
  Camera. Preserve existing passes and lighting. Check lens distortion, grain
  and other effects in `production` headlessly or `viewport` in Lighting.
  For custom effects use Material Studio preset `camera-effect` or `camera-echo`.
  Preview with `studio`. Bind the saved material ID as `asset` on a
  `cameraEffect` pass with `params.mix` for strength. Save the graph and
  lighting separately when authorized.
- Use Material Studio first for surface shaders so artists can edit the graph,
  controls and instance responses. Search `shader` and inspect `material.library`,
  `material.operations` and `material.edits`. Start with `kaiju.material.current()`
  for unsaved work or `kaiju.material.open{preset="vertex-toon"}` for a painted
  mesh. Respect locks and patch by
  revision. Validate and profile before publishing a preview or private variation.
  Capture `{"target":"studio"}` on a project mesh. Check the saved material ID,
  apply separately, save Stage and reopen. Report unsupported operations before
  writing shader code.
- Search `vfx` to author effects. Start with `kaiju.vfx.current()` for an
  unsaved preview, `kaiju.vfx.open{path="Content/Fire.vfx"}` for a saved asset
  or `kaiju.vfx.create{preset="campfire"}` for a new draft. Inspect
  `vfx.library` for preset IDs, suggested times, textures and recipes. Patch by
  layer name, validate, then end with `kaiju.vfx.preview{time=1}`. Capture
  `{"target":"vfx","times":[0.5,1,2]}` for a contact sheet. Headless images
  approximate sprites. Attach to VFX for Vulkan and one-step undo. Use
  `kaiju.vfx.profile{time=2}` for live counts, bounds, drops and CPU timings.
- For native UI, inspect `ui.capabilities` and `ui.library`. Use `ui.current()`
  for the open UI Studio source or `ui.open{path="Content/UI/Menu.kui"}`.
  Call `ui.patch` with the returned revision, validate and finish with
  `ui.preview{}`. Resume that private copy with `ui.resume()` in the same
  session. Apply live edits with `ui.apply{revision=...}` or persist a
  separately opened file with `ui.save{}` when authorized.
- For UI verification, read `ui.scenarios()` and run
  `ui.check{revision=d.revision,suiteRevision=d.suiteRevision}` on the draft.
  Inspect failures and unverified cases. Use a private `scenario` for an
  unpinned design. Capture `ui` with a pinned scenario name for its actual
  image or difference. Compare private drafts with `ui.variation` and
  `ui.compare`. Share only on request. The artist owns approved references
  and protections. Check real callback completion separately with `game.ui`
  in an instrumented game.
- MCP `capture` returns a PNG. Use `viewport` in the editor's Stage workspace,
  `ui` after `kaiju.ui.preview{}`, or `game` for a live frame. The headless
  `material` pass approximates stage materials. Use `studio` for custom shaders.

## Persist and verify

For Stage metadata, search help for `stage.create.sound` or `stage.create.reference`.
In Stage pin `kaiju.viewport.camera{width=1280,height=720}`, inspect
`viewport.camera_status` and capture `camera_preview`. The default camera
works without a placed camera. Use `kaiju.viewport.camera{}` to unpin.
Check the game window for runtime cameras and HUDs. Select sound and
music by their viewport icons. Use the Audio marker toggle to hide them.

For an authorized automated test save `Playtest/default.lua`. Use File →
Run playtest or inspect `actions.can_run("editor.runPlaytest")` and its
`data.willSave`, then dispatch `actions.run("editor.runPlaytest")`.
Poll `actions.status(id)` with `action.data.jobId`. The test closes its
private game and records a report and captures in build/playtests/<jobId>.
Implement `PlaytestState() map[string]any` on the Go host's game object
for optional assertions via `kaiju.game.state().gameplay`.

Save, build and launch only with authorization. For a new stage add
`s:save("Main")` before the return in the authoring script and grant
`--allow-save` on that headless run. For an existing stage use `s:save()`.
Reopen the saved stage with `kaiju inspect stage.summary --project . --stage Main`.
For an open editor use its connection and grants. The editor holds the write lock.
Check `actions.can_run` for pending saves, then use
`actions.run('editor.runCurrentStage',{aiDriver=true,startPaused=true})`.
Poll `actions.status(id)` with the returned `action.data.jobId` in a new call.
After success use `test checks.lua --attach --port PORT --job ID` with the editor key.
Compare the revision to a subsequent `editor.build` job in release mode.

Gameplay code lives in `src/`. If the project embeds an engine copy in
`kaiju/`, upgrades can replace it. Use `kaiju test checks.lua --project .`
for Lua assertions. Adding
`--launch` builds and runs the project's code in a temporary instrumented game
and requires a saved entry stage. Use `--attach` for an existing session.

See the [Lua reference](https://kaijuengine.com/engine/automation/),
[MCP setup](https://kaijuengine.com/engine/automation_mcp/) and
[documentation index](https://kaijuengine.com/llms.txt).
