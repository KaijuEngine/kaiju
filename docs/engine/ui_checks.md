# Verify a UI Studio scenario

A scenario starts from a fresh compiled screen, a data object and one logical viewport. A pinned case and a private trial use the same hidden Vulkan renderer. See [UI automation](automation_ui.md) for project and session setup.

Try the [production examples](../examples/automation/ui_production.lua) in a project with unused example paths. Choose one of `inventory`, `hud`, `settings`, `menu` or `log` with the `screen` parameter or omit it to check all five. The script creates private drafts and checks them without writing content.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/ui_production.lua --project C:\Games\Demo --params '{"screen":"inventory"}'
```

## Reproduce the repository checks

Run from the repository root on Windows with Vulkan available. The native editor test writes `integration_test.png` and `integration_test_ui_review.png` in that directory. Move any previous captures you want to keep before running it.

```powershell
$env:CGO_ENABLED='0'
$env:KAIJU_TEST_VULKAN='1'
Push-Location src
go test -count=1 -tags=ai_driver ./engine/aidriver ./engine/ui/kui
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/automation ./editor/authoring ./editor/editor_workspace/ui_workspace ./engine/ui/kui ./automation/mcp ./automation/session ./engine/aidriver
go build -tags="debug,editor,filedrop,rawsrc,ai_driver" -o ../ ./
Pop-Location
.\kaijuengine.com.exe -integrationtest=ui-game
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Pop-Location
.\kaijuengine.com.exe -integrationtest=ui-studio
```

| Evidence | What to verify |
| --- | --- |
| `TestUIStudioProductionExamples` | Seven cases across five screens, rejection of a click attributed to the wrong inventory item, and exact source restoration after editing, saving, reopening and undoing a further edit on each screen. |
| `TestUIStudioScenarioSession`, `TestUIStudioScenarioVulkan` | Run pinned fixtures, compare images and check the CI script's response to missing evidence. |
| `TestUIStudioVariationSession`, `TestUIStudioVariationProtection`, `TestUIStudioVariationLive` | Review candidate changes, check protections and reject stale edits. |
| `ui-studio` | Drive the live workspace with controller input, replay a pinned case, share an agent proposal, accept it and undo. |
| `ui-game` | Click the route control in a running development fixture and match the action receipt to exactly one completed Go callback. |

For a project's own screens and gameplay assertions, see [running in CI](automation_ui.md#run-in-ci) and [verifying a game action](automation_ui.md#verify-a-game-action).

## Check a draft

Use paths from `ui.validate().instances`, including the data key for repeated rows. Paths refer to rendered occurrences. Source edits use authored keys.

```lua
local u = kaiju.ui
local d = u.create{path="Content/UI/Launch.kui", source=[[
<kui version="1"><action name="start"/>
<style>body{margin:0} button{margin:32px;width:180px;height:48px}</style>
<body key="root"><button key="launch" onclick="start">Launch</button></body></kui>]]}
local result = u.check{revision=d.revision, measure={"root/launch"}, scenario={
    name="First launch", view={width=640,height=360,dpr=1.5},
    safe={left=8,top=8,right=8,bottom=8},
    steps={{op="Tab"},{op="Enter"}},
    requirements={
        {kind="safe",path="root/launch",min=24},
        {kind="action",path="root/launch",value="start"},
        {kind="focus",path="root/launch"}
    }
}}
assert(result.passed, "Launch failed. Review the scenario report.")
return result
```

Each report includes the final focus, simulated actions, time, measured paths, warnings, failures and performance profile. A missing measured path fails the case. An unavailable renderer, invalid baseline, stale input or failed presentation cannot pass. An unresolved case appears under `unverified` or aborts the call on a revision conflict. A successful command can return failing assertions. Check `passed` explicitly for CI. The worker observes action dispatch without executing game handlers. Use the [game driver](automation.md) to verify gameplay effects.

## Check a HUD at several resolutions

Pass one private scenario or select one pinned case. The worker replays each logical width and height with its own device pixel ratio (DPR). Omit `dpr` on an entry to inherit the original case's DPR. Each run keeps the original data, backdrop, insets, animation time and requirements. Check `reports[i]` against `views[i]` in input order. These trials skip approved images. Use the pinned case at its original view for a baseline comparison.

```lua
local u = kaiju.ui
local d = u.create{path="Content/UI/HudTrial.kui",source=[[
<kui version="1">
<style>body{margin:0;background-color:#000000}
div{width:180px;height:44px;color:#ffffff;background-color:#000000}</style>
<body key="root"><div key="score">Score</div></body></kui>]]}
local result = u.check{
    revision=d.revision,
    scenario={name="Score",view={width=640,height=360,dpr=1},
        requirements={{kind="hud",min=4.5},{kind="visible",path="root/score"}}},
    resolutions={{width=240,height=400,dpr=2},{width=1280,height=720}}
}
assert(result.passed and result.unverified==0)
return result
```

Choose up to 32 `resolutions` or 32 `widths`. Combining the two options or passing `requireBaseline=true` with a sweep is an error. Each resolution must satisfy the same limits as a single view. The worker validates every view before starting the first replay. Pointer coordinates stay fixed.

### Native game HUD

An instrumented game with the `game.hud` capability also checks labels built directly in Go with `ui.Manager.Init`. Inspect after layout has settled. Name native label entities with `label.Base().Entity().SetName("score")` for readable paths. Unnamed labels receive a temporary index. The reply omits text content.

```lua
local report = kaiju.game.hud{minContrast=4.5,margin=8}
assert(report.passed)
return report
```

The game checks all live managers together in window pixels. Optional `margin` applies to all four sides and defaults to zero. Studio checks direct text on rendered occurrences and uses the scenario's `safe` insets, converted to physical pixels by DPR. Read `checked` in game or `hudChecked` in a Studio report. Both fail if there is no active nonempty label to measure or more than 512 measured labels. Each returns the first 128 failures and 128 warnings.

The check compares aligned, transformed text bounds with the safe area, ancestor clips and other text. It checks for overflow, empty layout and estimated sRGB contrast on solid backgrounds. Contrast minimum defaults to 4.5 and accepts 1–21. Warnings flag cutout, translucent or multicolored text with uncertain contrast and labels resolving to the root backdrop, where glyph boxes can appear over gameplay. Review these against a game capture. Intentional scrolling, text shadows built from labels and overlapping lines can trigger findings. This check cannot establish occlusion or prove the final pixel colors.

## Inputs and limits

- Supply a single-line `name` of 1–128 bytes, a `view` with logical `width` and `height` of 64–4096, and `dpr` of 0.5–4. Physical dimensions must be integral and at most 4096 each. Optional `seconds` sets the starting animation time from 0 to 86400. Optional `backdrop` takes an indexed texture ID.
- `data` supplies the component props. Use localized strings, variant data or alternate list sizes to exercise the same source. The [native compiler limits](ui/kui.md) apply. The optional `safe` object defines nonnegative logical insets. The safe rectangle must have positive area. Insets only affect checks.
- With no input, the worker samples the frozen design. Otherwise choose `steps` or `inputs`. Each action starts from the preceding frame.
- `steps` uses the [ui.play sequence](automation_ui.md#exercise-a-draft). Supply up to 32 operations and 96 expanded frames. Use `move`, `click` or `scroll` with logical `x` and `y` inside the viewport. Scroll uses vertical `delta` between −100 and 100. Other operations are `Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape` and `wait` with positive `seconds` up to 2. Ordinary steps advance 1/60 second per frame. The runner appends one idle frame and a pause.
- Studio's `inputs` recording retains up to 1800 native frames, including pause and release edges. Each frame has logical pointer `x,y` within ±65536, optional `down`, `up`, `scrollX`, `scrollY` within ±100, native `keys` and `releases`, optional `navigate` with a supported navigation key and `delta` in 0–0.25 seconds. A `pause` frame advances zero time. Ctrl and Meta are rejected to keep clipboard operations out of replay. Review recordings before sharing because they can contain typed input. Each case supports up to 64 simulated callbacks per frame and 256 overall.

## Requirements

Up to 128 requirements run against the final frame. Action checks look at the entire replay. The worker also fails active CSS processor errors. Each check takes a `kind` and the indicated fields. All box checks use axis-aligned painted bounds in logical pixels, with a top-left origin. Metric, margin and overlap comparisons allow 0.001 logical pixels for float32 rounding.

| Kind | Fields and meaning |
| --- | --- |
| `visible` | `path` has an active box with positive accumulated opacity overlapping the viewport. |
| `absent` | No rendered occurrence exists at `path`. A hidden element remains present. |
| `safe` | `path` lies inside the safe rectangle with optional additional `min` padding on every edge. |
| `inside`, `separate` | `path` lies within `other` or has no positive overlap with it. Both boxes must be active and nonempty. |
| `metric` | `path`, `property` from `x`, `y`, `width`, `height`, `scrollX`, `scrollY` or a textarea metric below, plus inclusive `min`, `max` or both. |
| `style` | Compare the measured style string at `path` and `property` with `value` exactly. Inspect the native representation first. |
| `focus`, `reachable` | `path` has focus at the end, or can be reached during a subsequent native Tab traversal. The worker captures the result before probing navigation. |
| `hit` | The center of `path` falls in the viewport and passes the element's native test for transforms, ancestor clips, modal restrictions and pointer events. |
| `action` | At least one callback named by `value` fired. Add `path` to require an exact source occurrence. |
| `accessible` | Require no accessibility warnings on the optional `path` or across the screen. |
| `hud` | Check the whole screen's active direct text once per scenario. Optional `min` sets the minimum contrast ratio. Review `hud.*` failures and warnings. |
| `performance` | Compare one profile `property` to an inclusive nonnegative `max`. |

A box or center test alone cannot establish sibling occlusion. To verify that a control wins event dispatch over an overlay, replay a pointer click and require the expected `action` and occurrence path. Accessibility warnings cover measured direct text exceeding its box and active enabled controls with missing labels, skipped Tab navigation, invisible boxes or targets smaller than 24 × 24 logical pixels. Treat them as design diagnostics. Inspect scrolling controls and modal focus boundaries in context.

The `log` example sends wheel input over a native textarea containing 4096 event lines. For a textarea, `scrollY` and `maxScrollY` come from the inner scrolling list. `lineCount` counts document lines. `firstLine` and `lastLine` are zero-based inclusive endpoints of the realized range, including overscan. `realizedLines` counts that range. The example checks that scrolling moved the range and at most 64 lines are realized. This exercises Kaiju's virtualized text rows. A `.kui` repeat still expands its elements individually.

## Compare and measure

A case with an approved reference compares every straight-alpha RGBA channel of the final physical image. `rms` is the square root of the mean squared channel difference divided by 255. The optional inclusive `tolerance` ranges from 0 to 1 and defaults to exact equality. `changedPixels` counts any nonzero difference regardless of tolerance. The difference image dims unchanged pixels and highlights changes from yellow to red. Run on consistent hardware and renderer versions when comparing pixels. A width sweep or private trial does not inherit an approved image.

`profile.frames` counts native updates after initial settlement. An interactive case measures every recorded or expanded frame. A static case measures eight additional frozen frames. `updateMs` and `renderMs` are mean wall times spent in host update and render, `frameMs` is their sum and `peakMs` is the largest combined sample. `allocBytes` is mean Go heap allocation in the isolated worker across those frames, including input and action bookkeeping. Startup, initial settlement, screenshot readback, navigation probes and PNG encoding are outside the sample. Use controlled machines and allow timing headroom. These values include presentation cost and do not isolate GPU execution time.
