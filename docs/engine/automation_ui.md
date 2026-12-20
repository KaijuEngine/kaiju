# Author UI Studio documents

Inspect `session` first. Look for `ui.studio`, `ui.capture`, `ui.live` and `save`. Search `help` for `ui.`. Read the [native document format](ui/kui.md) for typed properties, keyed repetitions, slots, project resources and Go actions.

Inspect [typed live HUD controls](ui/kui.md#typed-controls-for-a-live-hud)
with `kaiju.ui.bindings{path="Content/UI/Hud.kui"}`. Each entry in
`controls` has the authored `key`, Go `field` and native UI `type`.
Use `kaiju.ui.bindings()` on a draft after a patch to check the fields before
saving. The operation reads the binding declarations without creating controls.

Use [scenario checks](ui_checks.md) to measure a design, [proposals and protections](ui_variations.md) to review changes, and the [artist guide](../editor/ui_scenarios.md) to record and approve references.

## Render a draft

Run the [HUD example](../examples/automation/hud.lua) against a project with an unused `Content/UI/Status.kui` path. The first command creates a temporary preview. The second explicitly saves when authorized. The third opens that saved file in a new process.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/hud.lua --project C:\Games\Demo --out preview.png
.\kaijuengine.com.exe run docs/examples/automation/hud.lua --project C:\Games\Demo --allow-save --params '{"save":true}'
.\kaijuengine.com.exe render --project C:\Games\Demo --ui Content/UI/Status.kui --params '{"dock":"Dock 14"}' --width 960 --height 540 --dpr 2 --time 0.25 --out status.png
```

In MCP, use `execute` with this Lua script and request `capture` with `{"target":"ui","width":960,"height":540,"dpr":2,"time":0.25}`. A preview is private to this session, including when attached to the editor. It leaves the artist's active workspace and source intact.

```lua
local u = kaiju.ui
local d = u.open{path="Content/UI/Status.kui"}
local revised = u.patch{revision=d.revision, edits={
    {op="text", key="title", value="DESTINATION"},
    {op="css", selector=".title", name="color", value="#ffce87"}
}}
local report = u.validate{data={dock="Dock 07"}}
u.preview{revision=revised.revision}
return report
```

Each script starts with a fresh Lua VM. A successful preview or save keeps the latest native draft, history and sample data in the persistent session. A one-shot CLI process loses them on exit. Call `u.resume()` in a later script to clone the snapshot for editing. If a post-commit capture fails, inspect `ui.context` before retrying.

When no data is set, `ui.preview{}` and captures of a saved screen by path use [Studio's sample values](../editor/ui.md#editing-and-recovery) for required properties. Explicit data replaces the whole sample. Use `ui.validate` with your game's inputs to check for missing required values.

## Edit unsaved work

In the editor, open UI Studio. With an attached session, start the script above with `local d = u.current()` instead of `u.open`, and use keys from the active document. Keep the artist's sample data for an apply. You can audition other data with the capture request. After reviewing the preview, run a separate script.

```lua
local u = kaiju.ui
local d = u.resume()
u.apply{revision=d.revision}
```

Apply verifies the base revision, project inputs and sample data on the editor thread. It combines the proposal into one undo step. Save from Studio to persist the accepted edit. To save a private draft opened from disk, call `u.save{revision=d.revision}` with save permission. A live editor refuses an automation write to an open Studio file. Keep each content write separate from stage mutations.

## Operations

| Operation | Contract |
| --- | --- |
| `ui.library{query="card"}` | Discover project IDs for documents, CSS, fonts and textures. Filter by path. Up to 500 results. |
| `ui.capabilities{query="shadow"}` | Return the format and style registry versions, blank source, edit names and matching properties. Only listed example values have processor coverage. |
| `ui.create{path=...,source=...}` | Create a native draft. Omit source for a blank root. |
| `ui.open{path=...}` | Open an indexed asset by path or use `id`. |
| `ui.current()` | Copy unsaved Studio source and sample data into the script. Requires the active workspace. |
| `ui.context()` / `ui.resume()` | Inspect or clone the last private preview. |
| `ui.inspect{key=...}` / `ui.source()` | Read authored structure, byte spans, props and actions, or the exact source. A path reads a saved asset independently. |
| `ui.patch{revision=...,edits=...}` | Apply 1–128 ordered edits as one transaction. Any error rejects the whole edit list. |
| `ui.undo{revision=...}` / `ui.redo{revision=...}` | Move through the private draft's history. Preview again to keep it. |
| `ui.validate{data=...}` | Compile with sample data and verify assets. Returns expanded paths and authored source keys. Requires no GPU. |
| `ui.play{revision=...,steps=...,measure=...}` | Send input to an isolated native preview. Read focus, simulated actions, time and requested metrics. Requires Vulkan. |
| `ui.preview{}` / `ui.apply{}` / `ui.save{}` | Finish a script by publishing privately, applying to the live editor, or persisting the source. |

Use `key` to address an authored element. The operations `text`, `attr`, `style` and `unset` edit leaf text, an attribute, an inline property or remove an attribute. Supply `name` for attributes and properties and `value` for replacements. Use `css` with `selector`, `name` and `value` for one unambiguous top-level local rule. Use `insert` with a fragment in `value`, or `move` with a key. Both require `parent` and accept a sibling key in `before`. Use `remove` for a subtree and `replace` with full source in `value` for complex or nested rules. Select repeated items by rendered path for measurement and by authored key for edits.

## Visual edits

The [design inspector](../editor/ui_design.md) and Lua share the same revision-checked edits. A single patch may include structural edits, layout and paint.

| Edit | Address and effect |
| --- | --- |
| `duplicate` | Pass `keys` for the subtree roots. Inspect the new keys afterwards. |
| `group` | Pass adjacent sibling `keys` and a `value` of `Row`, `Column` or `Grid`. Generated edits count against the transaction limit. |
| `rule` | Write a property using `name` and `value`. Supply an authored `key` for a local override or a CSS `selector` for a shared rule, including a theme token. |
| `erase` | Address the same rule and property without a value to remove its declaration. |

For a state add `state` with `hover`, `active`, `focus`, `focus-visible`, `disabled` or `checked`. For responsive styles add `maxWidth` from 1 to 4096 logical pixels. To address keyframes use `timeline` with a `selector` of `from`, `to` or a percentage. Bind the timeline using the native `animation` property. Inspect the exact source when selectors are ambiguous or nested.

## Exercise a draft

The [runnable design example](../examples/automation/ui_design.lua) creates a screen, sets local and responsive rules, and checks the button at 480 and 481 pixels before publishing a private preview. Run it with an unused `Content/UI/Arrival.kui` path.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/ui_design.lua --project C:\Games\Demo --out arrival.png
```

Within a script, use a path from `ui.validate().instances` to check a particular rendered occurrence.

```lua
local ui = kaiju.ui
local d = ui.resume()
local target = "root/card/route"
local p = ui.play{revision=d.revision, width=480, height=256,
    steps={{op="Tab"}, {op="Enter"}}, measure={target}}
assert(p.focus == target and p.simulated)
assert(p.metrics[target].rect.width == 160)
return p.actions
```

Each play starts fresh and leaves the revision and published preview intact. Optional fields are `data`, `width`, `height`, `time`, `dpr` and `backdrop`. For a backdrop pass a project texture ID from `ui.library`. It draws behind the document and adds no measured nodes. The same option works for MCP UI captures.

Send `move`, `click` or `scroll` with logical `x` and `y` inside the viewport. Scroll takes a vertical `delta` between -100 and 100. Keyboard steps are `Tab`, `Shift+Tab`, `Enter`, `Escape` and `Space`. A `wait` advances by a positive `seconds` value up to 2. Each call accepts 32 steps, 32 paths and 96 expanded input frames. Actions report the name and occurrence path. Game handlers never run in this worker.

## Capture and verification

The `ui` capture accepts `path` for a saved document or uses the private preview. Optional `data` overrides the sample for this capture. Pass `revision` to reject stale requests. Width and height are logical pixels in 64–4096, DPR is 0.5–4, and each physical dimension must be integral and at most 4096. Time is in seconds. The worker requires three matching, settled Vulkan presentations within 60 frames. It returns a PNG, physical and logical dimensions, the revision, per-path metrics in CSS pixels and `diagnostics` for errors reported by active style processors. An unavailable GPU, incorrect viewport, unsettled render or stale input fails the capture. These measurements do not verify callback behavior.

Use a path's `declarations` for the active matched declaration, including selector, origin, source asset, authored value and resolved value where available. Compare with `styles` and the measured `rect` to check what actually changed. The old HTML/CSS source helpers remain script-local. Preview and capture require `.kui`.

## Pin and check a screen

Look for `ui.scenarios` and `ui.variations` in session capabilities. Start with a saved arrival card. The following script needs save permission and creates a new case in the screen's suite. Review the sample data and input first. A new case cannot replace a case of the same name.

```lua
local u = kaiju.ui
local d = u.open{path="Content/UI/Screen.kui"}
local suite = u.scenarios()
return u.scenario{revision=d.revision, suiteRevision=suite.suiteRevision, scenario={
    name="Route by keyboard", view={width=1280,height=720,dpr=1},
    data={location="North station"}, steps={{op="Tab"},{op="Enter"}},
    requirements={
        {kind="safe",path="root/panel",min=24},
        {kind="focus",path="root/panel/footer/route"},
        {kind="action",path="root/panel/footer/route",value="viewRoute"}
    }
}}
```

Read `action.suiteRevision` on successful commit. Keep this write separate from other saves. The artist can manage existing cases, requirements, protections and approved images in the workspace. Track the entire `database/ui-scenarios` directory in source control. Each screen's JSON filename hashes its asset ID. PNGs are named by their content digest and can be shared between screens. Replacing a reference leaves earlier PNGs intact.

Inspect `ui.scenarios{path=...}` or call `ui.scenarios()` on a draft for the index. Supply `name` to retrieve one fixture. Use a fresh script to check it.

```lua
local u = kaiju.ui
local d = u.open{path="Content/UI/Screen.kui"}
return u.check{revision=d.revision, suiteRevision=d.suiteRevision,
    name="Route by keyboard", measure={"root/panel/footer/route"}}
```

Omit `name` to verify all saved cases. Each `reports[i]` matches `views[i]`. A missing or changed reference file, an unavailable worker or a compilation error produces an unverified result or an operation error. A changed project snapshot invalidates the run. Only accept a successful call with `passed=true` and `unverified=0`. An empty suite is an error. Use `widths={760,761}` for a separate layout sweep of one fixture. Use `requireBaseline=true` for a pinned run that must compare against an approved image.

For MCP capture supply `{"target":"ui","path":"Content/UI/Screen.kui","scenario":"Route by keyboard","image":"diff"}`. Choose `actual`, `baseline` or `diff`. Omit the path to use a private preview, or supply `variation` instead. Optional `revision` and `suiteRevision` guard against stale requests. For a proposal, `image="review"` puts the original, proposal and heat map side by side. Use `against` to substitute another proposal from the same base on the left. The review sheet is limited to 8 megapixels per view. It reports differences between proposals independently of approved references.

## Run in CI

Use the [CI script](../examples/automation/ui_ci.lua) from the repository root with a saved project, Vulkan and a working window system. On Linux use Xvfb for a headless runner. A failing or unverified case exits with a Lua error. Pass `name` to split larger suites into one job per scenario within the script time limit.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/ui_ci.lua --project C:\Games\Demo --params '{"path":"Content/UI/Screen.kui","requireBaseline":true}'
.\kaijuengine.com.exe render --project C:\Games\Demo --ui Content/UI/Screen.kui --scenario "Route by keyboard" --image diff --out route-diff.png
```

## Verify a game action

In a development build tagged `ai_driver`, load the screen with `kui.Load`. Inspect `game.ui` with optional `asset`, `instance`, `path`, `limit` (1–500) and `after` (sequence cursor). Controls include their occurrence path and candidate center in window coordinates. Use the returned input coordinate space, drive the actual control and check the completed handler name, path and instance. The last 64 completions remain available even when a button closes its own screen. `historyLost` means the requested interval is incomplete. Also assert the gameplay effect separately.

The [native route test](../examples/automation/ui_game.lua) accepts `asset`, `instance`, `path` and `action` parameters. The repository's `ui-game` integration fixture runs it against an instrumented host and verifies a real Go callback. It requires an editor build with the additional `ai_driver` tag. Regular games have no UI recording overhead.
