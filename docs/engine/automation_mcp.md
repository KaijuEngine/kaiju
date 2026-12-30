# Connect an MCP client and test gameplay

Kaiju exposes four Model Context Protocol (MCP) tools through the same executable that runs the editor. Choose the session first. A headless session owns a stage in memory, the editor exposes live unsaved changes, and an instrumented game exposes the running simulation.

The examples use PowerShell and an editor build named `kaijuengine.com.exe`. A `rawsrc` build looks for the Kaiju module beside the executable or in its `src` child, then checks the working directory and its `src` child. You can run an editor built at the checkout root from a game folder. Relative paths stay relative to the caller. See [Building from source](build_from_source.md).

For [lighting diagnostics](lighting.md#lighting-diagnostics), check for `lighting` in the session capabilities. Use `execute` with `return kaiju.render.capabilities{}` to inspect the device. Use `render.configure` and `render.profile` to measure a preview. In the game, call `render.reset{}` to restore the original view. Use `render.compare` in the editor or headless session for isolated before and after renders.

## Inspect nested components

After inspecting `session`, query `components.list`, then
`{"query":"components.describe","params":{"id":"skill-book"}}` using the
actual ID. Follow `fields` on records and `element` on lists and arrays.
Use `execute` to [read, edit and reassign a complete nested field](automation.md#edit-nested-component-values).
The editor groups a script's Stage edits into one undo step.

## Identify the project and preview

Start with MCP `inspect` using `{"query":"session"}`. In a local editor or headless project, check `project.root` before writing Go files or exporting from Blender. Compare `editorVersion`, optional `editorRevision` and `editorModified` from Go build metadata, the project's saved `project.editorVersion`, `sdk.mode` and the managed `sdk.version` pin. Embedded and custom engines have no managed pin. A missing project means there is no open project to target. The game driver reports its own capabilities. A local CLI and an attached editor can run different builds, so query the one you will use.

Direct inspection includes the absolute project root. Lua `kaiju.session()` omits that path. Project settings, encryption keys, tokens and external SDK paths are excluded. `stage` identifies the selected stage. In the editor, `workspace`, `stage.dirty` and `permissions` describe the current session. Check `actions.can_run` again for an individual action.

| MCP inspect arguments | What to check |
| --- | --- |
| `{"query":"operations.describe","params":{"name":"stage.create.sound"}}` | Operation schema and topic fields, including sound defaults |
| `{"query":"editor.state"}` | Live workspace, Stage status, camera and capture readiness |
| `{"query":"sdk.search","params":{"query":"dynamic mesh","limit":5}}` | Ranked exported Go declarations from the active game SDK |
| `{"query":"sdk.describe","params":{"symbol":"rendering.MeshCache.DynamicMesh"}}` | Signature, import path, source location and Go documentation |
| `{"query":"capture.targets"}` | PNG targets supported in this session |
| `{"query":"capture.targets","params":{"target":"studio"}}` | Fields accepted by this renderer, required workspace and setup hints |

These queries do not open a workspace or start a preview. When the capture schema has `openOptions`, use the target's `fields` and `types` to construct the request. Check `required` for mandatory inputs and `requires` for permissions. A ready target may still require a valid asset, job or GPU.

Live Studio uses the dimensions of the visible preview. Set camera inset dimensions through `kaiju.viewport.camera` before capturing `camera_preview`. Use the `production` target for a separate render of the Stage without changing tabs.

For [Mesh Terrain](../editor/mesh_terrain.md#automation), use the attached-only
`terrain` target. Check `kaiju.capture.targets{target="terrain"}.ready` before
`kaiju.render.capture{target="terrain",settle=3}`. The PNG shows the active
preview at its current size. The result includes `mode` and `trial`.

## Review Mesh Terrain with an artist

Connect to the open editor with `kaiju mcp --attach`. Start with
`inspect` and `{"query":"session"}`, confirm the project, Stage and
`terrain` capability, then search `help` for `terrain` and `meshTerrain`.
Use `inspect` for `editor.state`, `terrain.list` and `terrain.tools`.
For example, find saved paths with
`{"query":"terrain.list","filter":"hill","params":{"offset":0,"limit":25}}`
and check tool settings with
`{"query":"terrain.tools","params":{"tool":"spline"}}`.
For initial creation and offline edits see
[Author editable terrain](automation.md#author-editable-terrain).

### Open the right source

Run each command in a separate MCP `execute`. Check the result before
continuing. Switching workspaces can save editor settings and requires
the save grant. Skip the switch if the **Terrain** tab is already active.
The tab uses the workspace ID `mesh-terrain`.

```lua
local id = "editor.openWorkspace.mesh-terrain"
assert(actions.can_run(id).ok)
return actions.run(id)
```

Inspect `terrain.current` and `terrain.view` first. If the artist already
has the right document open, work from that version. Otherwise use
`return kaiju.terrain.show{path="Content/Terrains/Foothills.terrain"}`
to load a saved document, or `return kaiju.terrain.show{new=true,name="Divide"}`
for a blank one. The workspace protects unsaved changes, active strokes
and trials. Check `terrain.current` again after the switch. A private
`terrain.open` reads disk without changing the visible workspace.

Find editable terrains with `kaiju.assets.list{kind="Terrain"}`. To open
one after a folder move, use `kaiju.terrain.show{assetId=asset.id}`.
`terrain.current()` reports the terrain document `id` and the indexed
Content `assetId`. Use the latter for [organizing terrain assets](automation.md#author-editable-terrain).

To build a terrain from scratch in that blank workspace, start the
[creation example](automation.md#create-and-reopen-a-saved-source) with
`local d=t.current()` and assert `d.vertices==0`. Replace the commented
save with `t.preview{revision=d.revision}`. Keep the draft and preview
request together in one script.

### Hand an unfinished tool to an artist

Use `terrain.inspector` to read what is on the tool panel, including
settings the artist has typed but has yet to apply. Its `revision` includes
the document, controls and selection. A document revision from
`terrain.current` cannot authorize a tool command. Check `busy`, `trial`
and `proposal` before switching tools. Respect the artist's pending work.

For example, on the Foothills source, load the river bed and select the
third control point. Read the current document and check the label first.
Run each snippet in a separate request. The editor applies a queued
command only after the script succeeds.

```lua
local t = kaiju.terrain
local i = t.inspector()
assert(not i.busy and not i.trial)
local d = t.current()
assert(i.documentRevision == d.revision)
assert(d.layers[2].operations[2].label == "River bed")
return t.set_tool{revision=i.revision, layer=2, operation=2, point=3,
                  settings={value=0.48}}
```

The artist can continue editing the spline in **Draw Spline**. To preview
the replacement in place, pass the inspector revision from
`action.revision` as `params.revision`.

```lua
return kaiju.terrain.tool_action{revision=kaiju.params().revision, action="previewUpdate"}
```

Read `terrain.trial()` for the evaluated result. The accepted stack remains
in `terrain.current()`. With the artist's agreement, either side can keep
tuning the same trial. Send only `settings` and the latest inspector
revision to `set_tool`. The editor evaluates the change before replacing
the preview. A failed request leaves the previous trial available.

| Inspector task | MCP options |
| --- | --- |
| Start a new tool | Give `set_tool` a `tool` ID from `terrain.tools()`. Compatible brushes carry over shared settings as they do in the editor. Use `settings` to override controls or pass the matching mesh operation template. |
| Select evaluated geometry | Call `set_tool` with `tool="inspect"` and a one-based `vertex` or `face`. In the next request, read the selection with `inspector()`, load the accepted mesh with `current()`, then use `sample{vertex=...}` or `inspect{detail="surface"}`. |
| Inspect an image or mesh before applying | Use `inspector{detail="raster",offset=0,limit=32}` or `detail="source"`. Read the page in `detail`. |
| Select a source element | Pass one-based `sample`, or `vertex`, `face` and an optional `sourceChannel`. Change individual values through [input edits](automation.md#author-editable-terrain) in `settings`. |
| Select plants | Choose `tool="foliage"`, `species`, `foliageMode`, and optionally `pin`, `placement` or `candidates`. Placement indices start at 1 within each species. |
| Append a new operation | Use `tool_action` with `preview` followed by `apply`. |
| Adjust a loaded row | Use `previewUpdate` followed by `update`. |
| Change the type of the selected row | Load the row first, select another tool, then use `previewReplace` followed by `replace`. |
| Abandon a tool trial | Use `tool_action` with `discard` and the reviewed inspector revision. |

To leave the current editable mesh tool for another artist, use
`tool_action{revision=i.revision,action="addPreset",name="Tunnel",description="East passage"}`.
Read `inspector().presets` or `current().presets` to discover the ordered
palette. Load a copy using `set_tool{revision=i.revision,preset="Tunnel"}`.
Use `action="updatePreset"` with `preset` identifying the old entry,
plus the desired `name` and `description`, to replace its settings.
Finish any trial first. Save the document to persist presets.

Read session preferences in `inspector().workspace`. Set individual keys
with `set_tool{revision=i.revision,workspace={grid=0.5}}`. `grid` affects
placement clicks. The other keys are `allTools`, `shortLabels`,
`hideExperimental`, `acceptOnEscape` and `acceptOnExit`. Preserve these
artist preferences unless asked to change them.

After a stale revision error, read the current inspector again and review
the changes. For a proposal spanning several operations, use the separate
document workflow below.

### Propose a change after the artist moves a bend

The [Foothills artist exercise](../editor/mesh_terrain.md#continue-an-agents-terrain)
changes a control point by hand. Use the
[follow-up script](../examples/automation/mesh_terrain_followup.lua) as
the `script` text in an `execute` call. Supply the following `params`.
If the artist changed the label, supply the new one. Omit `label` for
older sources where only the channel identifies the carving spline.

```json
{"live":true,"path":"Content/Terrains/Foothills.terrain","label":"River bed","depth":0.48}
```

Check the returned path, ID, original depth, point count and placement
counts. Execute the same script again with the same params plus
`"step":"preview"` and `"expectedRevision":"<sourceRevision>"`. A stale
revision requires fresh inspection. The script keeps the artist's
control points, edits only the spline target and submits the result for
review. A proposal does not change the accepted document or its undo
history. `terrain.apply` is available for an authorized direct update.

| Read operation | Meaning |
| --- | --- |
| `terrain.current` | Accepted document, including unsaved edits. Start every new live editing script here. |
| `terrain.review` | Pending agent proposal and its revision. Only available while the proposal exists. |
| `terrain.view` | Visible preview, camera, available modes, bounds and readiness. `trial=true` and `proposal=false` means an artist is previewing a tool. |
| `terrain.inspect` with a path | Last terrain source saved on disk. |

For large documents, request a single detail page from either live version.
For example, compare `{"query":"terrain.current","params":{"detail":"topology"}}`
and `{"query":"terrain.review","params":{"detail":"topology"}}` with MCP
`inspect`. Check the bounds, boundary edges and non-manifold edges before
accepting a cut. Use `detail="surface"` with `offset` and `limit` to compare
individual vertices. Reading the proposal leaves the script's draft alone.

### Compare and decide

Record `terrain.view` before changing the artist's framing. Wait until
`busy=false` so the artist can finish a gesture. For each view,
run `set_view` alone, wait for `ready=true`, then call MCP `capture` with
`{"target":"terrain","settle":3}`. Compare the same camera before and
during the proposal. Restore the original framing and mode afterwards.

```lua
return kaiju.terrain.set_view{mode="Mask",channel="river",yaw=28,pitch=-48,frame=true}
```

Use `mode="Shaded"` for the surface or `mode="Clusters"` to check the
virtualized preview. Cluster building is asynchronous. Check `building`,
`residentPages` and `totalPages`. Specify either `frame=true` or an explicit
`target` with `eye` or `zoom`. Yaw and pitch are degrees. A relative
`orbit={10,-5}` turns the camera and `pan={1,0}` shifts it right one unit. Use
`terrain.pick{screen={320,180},channel="river"}` to inspect a pixel from
the top left, or use `origin` and `direction` in terrain coordinates.
Check `hit` before using `point`, `normal`, `weight` and `hitFace`.
Use the one-based `hitFace` for brush targeting. The triangle's `indices`
are zero-based. The pick interpolates `vertexNormal`, `uv`, `color` and
the named `weights` at the hit using its barycentric coordinates.

The artist can choose **Accept** or **Discard** in the workspace.
For an authorized MCP decision, pass the **proposal revision you reviewed**
as `params.revision`. Use the string from `terrain.review`, since a viewport
frame counter cannot identify a proposal. The following call accepts the
proposal in one undo step. Use `discard` instead of `accept` to reject it.

```lua
local t = kaiju.terrain
local expected = kaiju.params().revision
assert(t.review().revision == expected, "Proposal changed")
return t.accept{revision=expected}
```

### Save and publish from the editor

Inspect `terrain.current` after acceptance. Pass its verified `id` and
`revision` as params to the following script. Set `action` to one of the
actions below. Each action requires save permission and a separate call.

```lua
local p = kaiju.params()
assert(p.id and p.revision, "Supply the reviewed document ID and revision")
assert(p.action == "meshTerrain.save" or p.action == "meshTerrain.saveAs"
    or p.action == "meshTerrain.compile" or p.action == "meshTerrain.publish")
local guard = {id=p.id, revision=p.revision}
assert(actions.can_run(p.action,guard).ok)
return actions.run(p.action,guard)
```

| Action | Result |
| --- | --- |
| `meshTerrain.save` | Save the applied document. For a new source, supply an optional `folder` under Content. Check `action.data.path` and reopen that source with `terrain.inspect`. |
| `meshTerrain.saveAs` | Save an independent copy in a different folder or under a different document name. Verify the new path and IDs. |
| `meshTerrain.compile` | Build section assets from the clean, saved source. Check `action.data.assets` and `action.data.sections`. The Stage and selection stay unchanged. |
| `meshTerrain.publish` | Compile the clean, saved terrain and update the current Stage. Check `action.data.root`, `assets`, `sections` and `foliage`. |

Check the current Stage and unrelated unsaved work **before** publishing.
Publishing and saving the Stage are separate. Inspect the hierarchy and
review the Stage viewport. Save the intended Stage only when authorized.
Check `project.validate`, reopen the saved source and compare Stage with
Play. Give the artist the source path, controls to adjust, Stage root and
whether a proposal or unsaved changes remain.

## Run a gameplay test

This example creates a disposable project, saves a stage with a cube named Player and checks that recording and replay advance the simulation by exactly 12 ticks. It requires a desktop and a Vulkan device. Close any editor using this project before building it.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$project = Join-Path $env:TEMP ("kaiju-demo-" + [guid]::NewGuid())
& $kaiju "-newproject=$project" -projectname=AutomationDemo
$scene = @'
local stage = kaiju.stage.current()
stage:create('cube', {name='Player'})
stage:save('Demo')
return stage:summary()
'@
& $kaiju eval $scene --project $project --allow-save
& $kaiju test .\docs\examples\automation\gameplay.lua --launch --project $project --stage Demo
if ($LASTEXITCODE -ne 0) { throw "Gameplay test failed" }
```

The [example script](../examples/automation/gameplay.lua) returns a JSON-compatible table containing `steps`, `player`, `position` and `tape`. The cube has no movement controller. The test checks input timing and playback. Add position assertions when your player responds to input.

`--launch` explicitly authorizes a debug build and game process for this command. Kaiju compiles the project with `debug,ai_driver`, starts the game with a fresh token and an OS-assigned loopback port, then waits for a main-thread state query to succeed. On completion it requests a graceful quit and stops its child if necessary. Only launch projects whose code you trust. Older projects may need an engine source upgrade first.

The project must have an entry point stage even when `--stage` selects another stage by name or ID. The launcher expects the generated `game` executable in the project's `build` folder. `test` runs the supplied Lua file once. An assertion failure returns a nonzero CLI exit status. Without `--launch` or `--attach`, `test` runs against a headless authoring session.

## Choose a connection

| Target | Command or address | Lifecycle |
|---|---|---|
| Headless stage | `kaijuengine.com.exe mcp --project C:\Games\Demo` | The client starts a stdio process. Use `--allow-save` to grant explicit stage saves. |
| Open editor | `http://127.0.0.1:39393/mcp` | Enable MCP in editor settings and supply its API key. |
| Existing session through stdio | `kaijuengine.com.exe mcp --attach --port 39393` | The proxy reads `KAIJU_MCP_TOKEN`. The existing session retains its permissions and lifetime. |
| New instrumented game | `kaijuengine.com.exe mcp --launch --project C:\Games\Demo` | The game stays open for the client session. |
| Existing instrumented game | `http://127.0.0.1:7777/mcp` | Launch separately using the instructions below. |

### Local model clients

For clients that use an `mcpServers` configuration, register the executable directly. Replace the two paths with absolute paths on your machine.

```json
{
  "mcpServers": {
    "kaiju": {
      "command": "C:/Tools/Kaiju/kaijuengine.com.exe",
      "args": ["mcp", "--project", "C:/Games/Demo"]
    }
  }
}
```

To connect to the editor instead, change `args` to `["mcp", "--attach", "--port", "39393"]` and give the client process the editor key as `KAIJU_MCP_TOKEN` through its environment or secret store. For direct HTTP, configure the client with the loopback URL and an `Authorization: Bearer <token>` header. Keep credentials out of shared configuration files. Editor settings control save, build and launch permissions. Migrating old Web API settings preserves the key and port and leaves MCP disabled until enabled explicitly.

### Rebuild Go plugins and restart the editor

Use this action from an attached editor with a project open. In **Settings → MCP**, enable **Allow plugin rebuilds and editor restarts**, **Allow builds** and **Allow launching**. The new grant defaults to off. It lets a connected client replace the editor executable and run all enabled native plugins. Only enable it for trusted clients and plugin sources. Save permission is optional.

Inspect `session` for editor mode and the `pluginRebuild`, `build` and `launch` capabilities. Check `help` for `actions.run.editor.rebuildPlugins`. Send each Lua request separately.

1. Check `return actions.can_run('editor.rebuildPlugins', {})`. A blocked request identifies pending work or a conflicting operation. Resolve it separately and check again.
2. Run `actions.run('editor.rebuildPlugins', {})` once. Keep the returned `action.data.jobId`. The editor compiles enabled Go plugins from disk without changing plugin selection. It checks for edits again before closing.
3. Poll with the MCP `inspect` tool using `{"query":"actions.status","params":{"id":"<jobId>"}}`. Replace the placeholder with the returned ID. A standalone Lua request such as `return actions.status('plugin-...')` also works.
4. After success, inspect `session` and `editor.state` to see the project and restored workspace. A fresh editor has a new Lua session. Recreate any session-only tools or previews you need.

| Job result | Meaning |
| --- | --- |
| `building` | The original editor is compiling plugins. A compiler error leaves it open and returns diagnostics in `error`. |
| `restarting` | Wait for the replacement to open the project and initialize the workspace. |
| `recovering` | The replacement could not launch or exited during startup. Kaiju is reopening the previous executable once. |
| `succeeded` | The replacement opened the project and restored the workspace. The job includes `pid` and `workspace`. |
| `failed` | Read `error`. When `recovery` is `succeeded`, the old editor is usable again and the plugin source still needs attention. A live plugin launch or workspace error can also be reported without a process crash. |

The local HTTP endpoint briefly disappears during replacement. `mcp --attach` retries interrupted plugin status reads for up to 90 seconds, subject to the client's deadline. Use the structured inspection above or a single literal Lua status read. Direct HTTP clients retry that read at the same URL with the same credentials. Never replay the rebuild command on a timeout. A timeout leaves readiness unconfirmed.

The temporary installer carries the active job into the new process. Normal in-memory job history does not survive a restart. If recovery itself cannot launch an editor, check the `<editor executable>.kaiju-update` directory for the job's `-failure.txt` and any retained backup.

### Build and play from the attached editor

Use a trusted project. Enable **Save** and **Build** in the editor's MCP settings. Playing also requires **Launch**. Both the session and the current editor settings must grant these permissions for preflight, dispatch and status queries. Inspect the editor session first and check `mode` and `capabilities`. Supply the editor key through `KAIJU_MCP_TOKEN`.

Start the editor with `kaijuengine.com.exe -openproject=C:\Games\Demo` or attach to the project already open. The editor saves pending stage changes before compiling. Check `data.willSave` with `actions.can_run` before dispatch. A new stage with unsaved edits needs a name. Save it separately with `kaiju.stage.current():save('Main')`. An existing entry point stays selected. Saving a new or existing stage fills an empty entry point.

| Lua request in the editor | Result |
|---|---|
| `actions.run('editor.build',{mode='release'})` | Build a release package. The default mode is `debug`. |
| `actions.run('editor.buildAndRun',{mode='debug'})` | Build and play the project entry point. |
| `actions.run('editor.runCurrentStage',{aiDriver=true,startPaused=true})` | Launch the current stage with a local game MCP endpoint and the simulation paused. |
| `return actions.status(id)` | Read a job in a separate request. MCP clients can also use `inspect` with `{"query":"actions.status","params":{"id":"..."}}` and read `result`. |

Stage overrides and `aiDriver` require debug mode. Use `startPaused` only with an instrumented launch. Run one build at a time. Each `actions.run` queues an action until the script commits. Read `action.data.jobId` from the execution response. The editor retains the last 32 jobs in memory. States are `saving`, `building`, `launching`, `succeeded` and `failed`. Check `error` on failure. Successful jobs report the revision and executable path. Release builds also report an archive path. Launches include the process ID and instrumented launches report the loopback port once a game state query succeeds.

```powershell
& $kaiju inspect session --attach
$request = "'editor.runCurrentStage',{aiDriver=true,startPaused=true}"
$plan = (& $kaiju eval "return actions.can_run($request)" --attach | ConvertFrom-Json).value
if (!$plan.ok) { throw $plan.error }
if ($plan.data.willSave) { Write-Host "The editor will save pending changes before compiling." }
$id = (& $kaiju eval "actions.run($request)" --attach | ConvertFrom-Json).action.data.jobId
if (!$id) { throw "Build request failed" }
do {
    Start-Sleep -Milliseconds 500
    $job = (& $kaiju eval "return actions.status('$id')" --attach | ConvertFrom-Json).value
    if (!$job) { throw "Could not read build job" }
} until ($job.state -in 'succeeded','failed')
if ($job.state -eq 'failed') { throw $job.error }
& $kaiju inspect game.state --attach --port $job.port --job $id
& $kaiju eval "kaiju.game.quit()" --attach --port $job.port --job $id
```

The game stays open across CLI calls. Keep the editor key in your shell environment. With `--job`, the CLI derives the game's separate key from the editor key and job ID. The editor supplies the derived key to the game through its environment. Neither secret appears in the job response.

To replay a route, run `& $kaiju test $route --attach --port $job.port --job $id --checkpoints $directory` before quitting. See [gameplay checkpoints](automation.md#gameplay-checkpoints) for recording reviewed baselines. On Windows, close a running game before replacing its executable.

### Inspect the game while it runs

Before launch, review any [Blender reimport](blender_reimport.md) and check
[Stage references](stage_references.md) with `inspect stage.references`.
After the job succeeds, run these commands before quitting the game. Keep
the editor connection for Stage actions. Send game queries to the job port.

```powershell
& $kaiju eval "actions.run('stage.liveGamePreview',{jobId='$id'})" --attach
& $kaiju eval "actions.run('stage.gamePreviewStatus')" --attach
& $kaiju inspect game.audio --attach --port $job.port --job $id
& $kaiju eval "actions.run('stage.stopGamePreview')" --attach
```

Wait for `action.data.state` to become `live` before capturing target
`editor`. Stop polling on `disconnected` and check `action.data.error`.
A paused game may need startup ticks before its audio bindings appear.
See [Live game preview](live_game_preview.md) and
[Audio diagnostics](audio_diagnostics.md) for camera snapshots, event
history and temporary mixer controls.

### Look up Go code in the project SDK

In an editor or headless session with the `sdk` capability, use `inspect` as above or combine queries in Lua.

```lua
local sdk = kaiju.sdk
local hits = sdk.search{query="dynamic mesh", limit=5}
if hits.total == 0 then return hits end
return sdk.describe{symbol=hits.matches[1].symbol}
```

Search matches all whitespace-separated terms, ignoring case. It ranks names ahead of import paths, signatures and comments. The default limit is 10, with a maximum of 50. Use a package-qualified symbol or a full import path such as `kaijuengine.com/rendering.MeshCache.DynamicMesh` for ambiguous names. A type lists its members. Describe a member to read its own comment. Examples come directly from Go doc comments when present.

The first request parses the project's game module for the host OS and architecture with the debug tag and CGO off. It skips tests, internal packages, editor code, nested modules and vendored dependencies. The index describes source declarations and preserves generic parameters. It does not run a compiler or infer promoted methods. Source locations are relative to the SDK root. Managed SDKs reuse the index for the selected pin. For embedded and custom SDKs, the next request checks file names, sizes and modification times. Reconnect if an external sync preserves all three.

### Run a saved playtest

Create `Playtest/default.lua` in a trusted project. Choose **File → Run playtest**. A single route runs immediately. With multiple routes the menu lists the files. The command palette and MCP use `default` or the sole route when no profile is supplied. Names accept 1–64 letters, digits, underscores or hyphens. The editor launches only the chosen project's game. It owns a private game connection and closes that process when the test finishes.

```lua
local game = kaiju.game
game.pause()
game.step(2)
game.checkpoint{name="start"}
game.hold("W", 30)
game.checkpoint{name="moved"}
return game.state().simulation
```

An optional sibling `Playtest/default.json` configures that route. The following settings request the current stage and a 60 Hz simulation.

```json
{"stage":"current","width":1280,"height":720,"fixedHz":60,"timeoutSeconds":30,"params":{"level":1}}
```

Use `current` (default), `entry` or a saved Stage asset ID. Width and height default to 1280 × 720, with 64–4096 per axis. The driver starts paused. Omit `fixedHz` or set it to zero to keep the game's step. A value of 1–240 requests and checks a rate on current SDKs. Read `params` with `kaiju.params()`. The route and resize share a wall-clock deadline of 1–600 seconds, defaulting to 30. Compilation, startup, final capture and shutdown have separate budgets. The editor caps its refresh rate at 3 fps while the game launches and runs. This leaves GPU time for the game without changing the saved refresh rate or simulation step.

For a longer run, set `timeoutSeconds` in the profile or pass `{profile="default",timeoutSeconds=180}` to both calls below. The action override applies only to that job. Check `data.timeoutSeconds` for the effective limit. Rebuild the game with the matching SDK for tests longer than 30 seconds. Older game SDKs still enforce their own 30-second Lua deadline.

On current SDKs the editor sets `AI_DRIVER_SCRIPTED_INPUT=1` for this paused child. The driver owns gameplay input so focus changes cannot release held keys and physical input cannot steer the route. The game still receives window close and focus events. Use an ordinary Play session for manual input.

The attached editor requires save, build and launch grants. The test can save pending stage changes. Inspect `data.willSave` before dispatch. Use separate requests.

```lua
return actions.can_run("editor.runPlaytest",{profile="default"})
```

```lua
actions.run("editor.runPlaytest",{profile="default"})
```

Poll `actions.status(id)` with the returned `action.data.jobId` until `succeeded` or `failed`. A running route reports `testing`. Instrumented builds publish `build/game-instrumented` (with .exe on Windows). Choose **File → Open playtest results** and open the job folder under `build/playtests/<jobId>/`. The report includes the stage, revision, effective settings, build and total times in milliseconds, Lua output or error. Review `report.json`, `game.log` (up to 1 MiB) and `final.png`. A failing assertion still requests a final frame when the game responds. Successful checkpoint calls in a completed script also produce `frames/checkpoints.json` and PNGs. These files are separate from approved baselines. Use the CLI checkpoint comparison workflow to compare references.

The editor log records the child PID, quit request time and total shutdown time. It allows up to three seconds for the request and another ten for teardown. A forced exit fails the job.

On Linux, launch the editor from the engine checkout with `tools/trace-editor-signals.sh ./kaijuengine.com -openproject=/path/to/project` to investigate unexpected exits. This optional launcher requires `strace` with permission to trace child processes. It prints the editor PID and a temporary log path to stderr. Match the PID and timestamps to the editor log. For a userspace SIGTERM, look for `si_pid` and `si_uid` on the signal delivery line. A SIGKILL may only show an exit unless the sender was also traced.

Retrieve the saved report and frames through the same attached editor, including failures that produced artifacts. Replace `JOB` with the job ID from the run action. These requests require the playtest grants and a retained job in the same open project. Edited files are rejected. The editor retains the last 32 jobs.

| Tool | Arguments |
| --- | --- |
| inspect | `{"query":"playtest.results","params":{"jobId":"JOB"}}` |
| capture | `{"target":"playtest","jobId":"JOB"}` |
| capture | `{"target":"playtest","jobId":"JOB","checkpoint":"start"}` |
| capture | `{"target":"playtest","jobId":"JOB","checkpoints":["start","moved","@final"],"columns":2}` |
| capture | `{"target":"playtest","jobId":"JOB","checkpoints":["start","moved"],"against":"BASE_JOB","maxError":0.005}` |

Read `result.report`, `result.final` and `result.checkpoints` before requesting a frame. Use a returned checkpoint name without the PNG extension. The Lua equivalent is `kaiju.playtest.results{jobId=id}`. These operations read the saved run without launching a game.

### Review playtest frames

Use the requests under `result.captures` directly with the capture tool. `frames[name]` and `final` fetch original PNGs. When checkpoints exist, `sheet` orders them by simulation tick with ties sorted by name. It adds `@final` if there is room. To select your own order, supply 1–16 unique names in `checkpoints`. Use 1–4 columns or omit this field for an automatic grid. In Lua, this also works with clients whose capture tool schema is out of date.

```lua
local p = kaiju.params()
local r = kaiju.playtest.results{jobId=p.jobId}
local sheet = assert(r.captures.sheet, "No checkpoints in this run")
sheet.against = p.baselineJobId
kaiju.render.capture(sheet)
return r.state
```

With `against`, each row shows the baseline, current image and difference. Both jobs must have the requested names and matching framebuffer sizes. Metrics use original pixels within the checkpoint region or the entire frame. A row passes when the normalized RGBA RMS is at most `maxError` (0–1, default 0), checkpoint state matches and any requested HUD check passes. The final frame has no recorded state. Read `frames` for per-row measurements and `passed` for the overall outcome, which also requires successful jobs. A mismatch returns a review image. Use the CLI checkpoint workflow for persistent approved baselines.

In the game route, include `render` in `fields` for drawing counts, materials, culling and warnings on selected entities. Use `game.assert_visible` separately for pixel evidence. Add `hud` for label checks. These options require an updated game SDK. Older playtest PNGs can still be reviewed without them.

```lua
local g = kaiju.game
g.pause()
g.step(2)
local check = g.check_resolutions{
    name="intro", sizes={{width=1280,height=720},{width=1024,height=768}},
    entities={"Hero"}, fields={"active","render"}, hud={minContrast=4.5}
}
return check.passed
```

Replace `Hero` with a unique name or ID in the project. Inspect `report.result.checkpoints[name].state` for the camera, tick, selected entity fields and HUD findings at each resolution. Returning the outcome allows the editor to save frames for a failing HUD check.

To expose game-defined values for assertions, implement this optional method on the object registered with `host.SetGame` and rebuild against the updated SDK.

```go
func (g *GameHost) PlaytestState() map[string]any {
    return map[string]any{"keys": g.keys, "won": g.won}
}
```

In Lua, use `assert(kaiju.game.state().gameplay.won)`. The method runs on the host thread. Return only safe, read-only diagnostics. Invalid JSON or snapshots exceeding 64 KiB are omitted.

### Check the build revision and recover failures

Compare the debug and release jobs' `revision` values to check that both used the same saved project inputs. The SHA-256 digest covers game source, Content, project resource sources, project and lighting settings, the engine pin and Go workspace files. It excludes generated binding code and build products. Changes to the compiler or a custom engine checkout can still change the output. A failed compile, import or package operation leaves the previous executable and archive in place. Debug games read live assets, so their appearance can still change.

The editor refreshes Content before dispatch, including exports made since its last scan. A failed conversion identifies the source file. Finish the export or reimport it, then retry the build. A headless save refreshes debug paths using existing conversions. If a cache is absent or from an older importer, open the project or run an authorized `build --project DIR` once to regenerate it. A message that content was saved but debug assets are stale means the source edit already succeeded.

For managed SDKs with strict lighting decoders, a build checks the serialized fields against the pinned SDK before launching. If the diagnostic names a field such as `default.rayTracing`, use a matching editor or explicitly upgrade the project with `kaijuengine.com.exe -upgradeproject=DIR` after reviewing the changes. Building never upgrades the pin. This check covers the lighting schema and does not test every Go API.

### Standalone HTTP service and instrumented games

Start a persistent project session for local tools with a fresh secret. Stop it with Ctrl+C.

```powershell
$bytes = New-Object byte[] 32
[System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
$env:KAIJU_MCP_TOKEN = [Convert]::ToBase64String($bytes)
& $kaiju mcp --transport http --port 39393 --project $project
```

To keep a game alive across multiple commands, use the same token in the game's environment and the calling shell. Launch the debug game from its project directory.

```powershell
& $kaiju build --project $project --ai-driver
$env:AI_DRIVER_PORT = "7777"
Start-Process -FilePath (Join-Path $project "build\game.exe") -WorkingDirectory $project
# Once the game reports that MCP is listening
& $kaiju inspect game.state --attach --port 7777
& $kaiju test .\docs\examples\automation\gameplay.lua --attach --port 7777
& $kaiju render --attach --port 7777 --out frame.png
& $kaiju eval "kaiju.game.quit()" --attach --port 7777
```

An instrumented game with no token runs with MCP disabled. Ordinary game builds omit the automation server. The CLI rejects combining `--release` and `--ai-driver`. The former Web API and AI Driver REST routes have been removed. Send tool calls to `/mcp`.

## Discover and operate a session

Start with `inspect` and `{"query":"session"}` to identify the session and its capabilities. Request `help` for the relevant namespace before writing Lua.

For [particle effects](automation.md#author-effects), search `vfx`. Inspect
`vfx.current` for the editor's unsaved source summary and `vfx.profile` for a
seeded simulation. After publishing a draft with `kaiju.vfx.preview{}`, call
`capture` with `{"target":"vfx","times":[0.4,0.8,1.2],"columns":3}`.
Attached capture uses the real Vulkan viewport. Headless capture is a CPU
diagnostic. Both return one PNG and per-frame metadata.

| Tool | Example arguments | Result |
|---|---|---|
| `help` | `{"query":"game"}` | Matching operation names and usage examples |
| `inspect` | `{"query":"game.list","filter":"player","limit":10}` | Read-only state with matching registered entities |
| `inspect` | `{"query":"components.list","filter":"Camera*","limit":10}` | Matching schema summaries in ID order |
| `inspect` | `{"query":"components.describe","params":{"id":"engine_entity_data_camera.CameraEntityData"}}` | Field types, defaults and constraints for an exact component ID |
| `execute` | `{"script":"return kaiju.game.find('Player')"}` | Script return value and captured print output |
| `capture` | `{"target":"game","settle":2}` | PNG image plus framebuffer width, height and presented frame ID |

The session reports `apiVersion` (currently `1`), `mode` and `capabilities`.
With the `components` capability, use the ID returned by `components.list` for
[schema inspection](automation.md#inspect-component-schemas). MCP inspection
defaults to 100 list results. Narrow the filter or raise the limit for larger projects.

Use `help` to look up a method's `effect` and usage. For example, ask for `animation` in the editor, then pass the following objects as tool arguments on the [Lift example](automation_animation.md).

| Tool | Arguments |
| --- | --- |
| `inspect` | `{"query":"animation.sample","params":{"id":"Lift","time":0.5}}` |
| `execute` | `{"script":"return kaiju.animation.sample(kaiju.params())","params":{"id":"Lift","time":0.5}}` |
| `inspect` in a session with `viewport.display` | `{"query":"viewport.display"}` returns configured and effective [display settings](automation.md#viewport-display). |
| `execute` | `{"script":"kaiju.viewport.preset('modeling') return kaiju.viewport.configure{grid={opacity=.5},markers={size=32,occlusion='visible',effects=false}}","capture":{"target":"viewport"}}` |
| `capture` | `{"target":"production"}` renders a clean stage snapshot independently of the session display. |
| [GI probe review](baked_gi.md#control-quality-markers-and-warning-navigation-over-mcp) | Use `render.configure` with `bakedGI.quality` and inspect `render.gi_inspect{layout=true}`. In attached Stage or Lighting, use `viewport.gi_probes` to show markers or focus a warning and `viewport.gi_status` to check the view. |
| [WebGPU diffuse GI](webgpu.md#baked-diffuse-lighting) | Use `platform="js"` for Web-specific `render.configure`, `render.gi_bake`, `render.gi_inspect` and attached `viewport.gi_probes` calls. Save with `render.save{}`, then build with `editor.buildWeb`. |
| [Lighting](lighting.md) in a headless session | Use `inspect` with `{"query":"render.settings"}` and `capture` with `{"target":"production"}` for a lit Vulkan preview. |
| `capture` in a headless session | `{"target":"material","time":0.5,"width":800,"height":500}` |
| `inspect` [Material Studio](automation.md#author-materials-through-mcp) | `{"query":"material.style","params":{"preset":"toon-glass"}}` |
| `execute` with a Vulkan preview | `{"script":"local m=kaiju.material; m.create{preset='toon-glass'}; m.preview{}","capture":{"target":"studio"}}` |

Pass inputs as a JSON object in `params` to keep data separate from Lua source. Only operations marked `read` are available for general inspection. Session discovery is always available. See [project imports](automation_assets.md) for reviewing source files and [UI authoring](automation_ui.md) for previewing a draft and returning the `ui` image with `execute`.

Each execution gets a fresh Lua VM. Stage and game state persist in the connected session. Return a tape or entity ID to the client if it will be needed in another request. Gameplay actions have immediate effects. Cancellation or a later assertion failure cannot rewind completed ticks.

### Discover extension commands

When the session advertises `extensions`, use the existing MCP tools to discover and invoke installed Lua commands. The editor exposes active global and project tools. Standalone project sessions load [approved project extensions](../editor/plugins.md#share-a-project-extension) at startup. Restart a standalone session to refresh the list.

| MCP tool | Arguments |
|---|---|
| `inspect` | `{"query":"extensions.list","filter":"stairs","limit":10}` |
| `inspect` | `{"query":"extensions.describe","params":{"id":"org.kaiju.stairs"}}` |
| `help` | `{"query":"tools.org.kaiju.stairs"}` |
| `execute` | `{"script":"return kaiju.editor.run_tool('org.kaiju.stairs.Create Stairs',kaiju.params())","params":{"steps":6}}` |

Use the returned `id` for inspection and the qualified `name` for invocation. The description includes `inputSchema` with types, defaults and bounds, and a runnable `example`. Lua also exposes `kaiju.extensions.list{query="stairs"}` and `kaiju.extensions.describe{id="org.kaiju.stairs"}`. Inspect first to check that the named tool is installed. To review proposed stage edits, call `kaiju.history.preview("Stairs")` before the invocation in the same script.

### Simulation and input

- `game` below means `local game = kaiju.game`. `game.find(key)` accepts an ID or a unique exact name. Use `game.list({query="Player", limit=20})` to disambiguate. Only entities with registered IDs are visible. Rigid bodies also expose velocity and awake state.
- `game.pause()` stops gameplay, tweening, physics and late updates. UI, host frame and time callbacks, host runtime and rendering continue. Read `game.state().simulation.frame` to count gameplay updates. The outer `frame` counts host frames.
- `game.step(n)` pauses, runs 1–1800 ticks using the host's fixed physics timestep and stays paused. `game.resume()` returns to variable-time updates. Each scheduled input frame while paused advances one fixed tick.
- `game.record(fn)` executes and collects successful `game.input` and `game.step` calls, including `press` and `hold`. `game.replay(tape)` reissues them. It does not restore initial state, capture physical device events or control random seeds. Pause first for repeatable tick counts.
- `game.timeline{id='Lift'}` reads playback state. Use `game.play`, `game.pause_timeline` and `game.seek` for [per-entity playback](automation_animation.md).
- `game.resize({width=1280,height=720})` takes logical window dimensions. Mouse input defaults to framebuffer pixels with the origin at the upper left. Use `coordinate_space="window"` for logical points. `game.state()` reports both sizes and their scale.

```lua
local game = kaiju.game
game.input({
    coordinate_space = "framebuffer",
    actions = {
        {type="mouse_click", button="left", x=100, y=80},
        {type="type_text", text="demo"},
        {type="key_press", key="Enter"},
        {type="wait_frames", frames=5},
        {type="gamepad_press", device=0, button="bottom"},
        {type="gamepad_axis", device=0, axis="left_x", value=0.5, hold_frames=12}
    }
})
return game.state()
```

Use `mouse_move`, `mouse_down`, `mouse_up`, `scroll`, `key_down` and `key_up` for finer control. Pair explicit down events with matching releases. Text entry maps supported characters to keys and reports skipped characters in warnings. Gamepad axes are `left_x`, `left_y`, `right_x`, `right_y`, `left_trigger` and `right_trigger`. A gamepad press or axis action holds for at least one tick and then releases.

## Use the Go API

The following helper connects to a Kaiju endpoint from Go. The returned handler supports all four tools. The caller controls the deadline and can cancel the HTTP request.

```go
package example

import (
    "context"
    "encoding/json"
    "os"
    "time"

    "kaijuengine.com/automation/mcp"
)

func CaptureGame(ctx context.Context) (mcp.Result, error) {
    ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
    defer cancel()
    call := mcp.Client("http://127.0.0.1:7777/mcp", os.Getenv("KAIJU_MCP_TOKEN"))
    return call(ctx, "capture", json.RawMessage(`{"target":"game","settle":2}`))
}
```

Read `Result.PNG` for the image bytes and `Result.Data` for decoded metadata. The client targets Kaiju's JSON HTTP responses. For in-process testing, construct `h := aidriver.NewSession(host).Handler()` on the main thread after window creation. Invoke `h` from a worker goroutine so the host can process the scheduled work. Reuse one handler per session to serialize scripts. The `engine/aidriver` package belongs in instrumented builds.

To host a custom session, pass its handler to `mcp.ServeStdio(ctx, in, out, h)` or `session.Listen(ctx, port, token, h)` from `kaijuengine.com/automation/session`. The latter listens on IPv4 loopback and shuts down on context cancellation. Custom handlers own authorization for their underlying operations.

## Protocol and operational limits

Kaiju supports the [2026-07-28 discovery model](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning) and the [2025-11-25 initialization handshake](https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle). It advertises tools only.

- Modern requests include `params._meta` with `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities`. Call `server/discover` to see supported versions. For HTTP include matching `MCP-Protocol-Version`, `Mcp-Method` and, for `tools/call`, `Mcp-Name` headers as specified by [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http).
- Legacy clients send `initialize`, then `notifications/initialized`. Include `MCP-Protocol-Version: 2025-11-25` on subsequent HTTP requests. Both revisions use `tools/list` and `tools/call`.
- HTTP accepts one JSON-RPC message per POST with `Content-Type: application/json`. It returns JSON or an empty 202 for accepted notifications. Requests with an Origin header or a nonlocal host are rejected. There is no independent SSE stream. Use the stdio proxy for clients that cannot supply the required headers.
- Stdio uses one JSON-RPC message per line. Read diagnostics from stderr. Tool errors set `isError` on the result. Protocol failures return JSON-RPC errors.
- To stop a tool on either transport, send `notifications/cancelled` with the original `params.requestId`. For HTTP use the same session header if supplied. Use unique request IDs across concurrent calls. The server ignores ambiguous cancellations. Closing the HTTP request also cancels work.
- Large Stage placements decode assets in the background and prepare new entities across frames. You can keep using the editor. Changing the Stage before placement commits causes the script to fail its conflict check. Drawing registration and hierarchy rows can finish appearing after commit. Wide groups initially fold during bulk placement.
- Cancellation is cooperative. An individual decode or conversion can finish first. If the server processes the cancellation before the Stage starts saving or committing, it discards the placement and rolls back any partial changes. Once that step starts, the server ignores late cancellation notifications and returns the tool result. Already saved assets remain.
- Requests are limited to 2 MiB. Lua has a 1 MiB source limit, 64 KiB print budget, 64 MiB VM arena and 20 million instruction budget. Ordinary session requests have a 30-second deadline. A saved editor playtest can extend the execution deadline in its private game. For other long gameplay tests, split the work across calls to a persistent game.
- Input batches allow up to 512 actions and a combined budget of 4096 text bytes and requested frame counts. Settling is limited to 300 frames. Capture requires a presented frame and can time out if presentation stops.
