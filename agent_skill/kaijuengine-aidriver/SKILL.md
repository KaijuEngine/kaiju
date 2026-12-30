---
name: kaijuengine-aidriver
description: >-
  Inspect, control, and visually test a running Kaiju game through Kaiju MCP.
  Use for screenshots, mouse and keyboard input, gamepad simulation, stepping
  physics, checking live entity state, or verifying a menu in the game. Also
  covers attaching to a running editor and using Kaiju's Lua CLI for tests.
---

# Kaiju game automation

For [gameplay-driven materials](../../docs/engine/material_responses.md),
sample the low, middle and high response values in an editor or headless
session. In game, drive the bound component through actual gameplay and
compare fixed-camera captures at those values. Verify a second instance
retains its own overrides and that detaching or destroying the source
restores the previous values. Repeat on the selected packaged quality
profile. Studio diagnostics are available in authoring sessions only.

For stage, asset and layout authoring, see the `kaijuengine-automation` skill
or run the editor executable with `guide`.

## Choose a session

Use an existing Kaiju MCP connection when available. Call `inspect` with
`{"query":"session"}` and confirm the target reports `mode: game` before
sending gameplay commands. A live editor, a headless project, and a running
game support different operations. Check `help` with a query such as `game`
to see the current session's API.

For project work, search `help` for `assets.plan_import`, `animation` or
`ui`. Pass object inputs with `params` for `inspect` or `execute` and read
them with `kaiju.params()` in scripts. Review an import before granting a
write. Keep imports and UI saves separate from stage edits. For visual
checks, use `capture` with `target="material"` and `time` in seconds in a
headless project, `target="ui"` after an editor layout preview, or a live
game capture for final rendering.

Use the Kaiju editor executable for the CLI examples below. Replace `kaiju`
with its actual path, such as `.\kaijuengine.com.exe` on Windows.

- **Running game.** Instrumented development builds use the `ai_driver`
  build tag. Set `KAIJU_MCP_TOKEN` to a private random token in the game
  process environment before starting it. The game listens on
  `http://127.0.0.1:7777/mcp` by default. `AI_DRIVER_PORT` changes the port.
- **Running editor.** Enable MCP in editor settings and use its configured
  key and port. The default endpoint is `http://127.0.0.1:39393/mcp`.
  Attach to access unsaved editor state.
- **Authorized test launch.** Use `kaiju test play.lua --project ./MyGame --launch`
  to build and start an instrumented game for one test. The launcher handles
  connection details and cleanup. Avoid relaunching a game being inspected.
- **Headless project.** Use `kaiju mcp --project ./MyGame` for a persistent
  stdio session with stage and asset operations. Saving requires the
  `--allow-save` grant and an explicit Lua save call.

For Streamable HTTP, use a bearer token. For a stdio client or CLI attachment,
supply the same key in the client process environment as `KAIJU_MCP_TOKEN`.
Keep it out of command arguments, project files, screenshots and reports.

```sh
kaiju mcp --attach --port 7777
```

This starts a stdio bridge for a client to manage. For one-off CLI calls use
`--attach` directly on the command. If a connection fails, verify the mode,
configured port, matching token and development build before continuing.

## Inspect, act, and verify

For a screen loaded through `kui.Load`, look for the `game.ui` capability. Read the active control by asset, instance and occurrence path. Pass its center to `game.input` with `coordinate_space="window"`, then inspect completed actions after the previous cursor. Confirm the intended game state changed too. See the [route example](../../docs/examples/automation/ui_game.lua). Studio replays simulate callbacks.

1. Call `inspect` with `{"query":"game.state"}` to check the frame, window
   dimensions, framebuffer dimensions, scale, focus and simulation status.
2. Call `capture` with `{"target":"window","settle":1}` to view a PNG.
3. Call `execute` with a `script` string containing Lua. Use the screenshot's
   pixel coordinates from the top left, with X right and Y down. The engine
   converts to logical coordinates, including on high-DPI displays.
4. Capture again with `settle` set to 1 or 2. Verify the actual result before
   sending additional input. Recheck dimensions after resizing.

Equivalent CLI commands for a running game follow. Choose click coordinates
from the first capture.

```sh
kaiju inspect game.state --attach --port 7777
kaiju render --attach --port 7777 --target window --out before.png
kaiju eval "return kaiju.game.input({actions={{type='mouse_click', button='left', x=420, y=310}}, settle_frames=2})" --attach --port 7777
kaiju render --attach --port 7777 --target window --out after.png
```

Use `kaiju run play.lua --attach --port 7777` for a longer sequence. This
example types into an already focused input and submits it.

```lua
return kaiju.game.input({
    settle_frames = 2,
    actions = {
        {type="type_text", text="Player1"},
        {type="key_press", key="Return"},
    }
})
```

## Input reference

Check for the `game.actions` capability. In a paused game, inspect
`kaiju.game.actions()` after each injection to see the last simulation frame
and its named actions. A false `configured` means the game has no host map.
New projects have a configured but empty map. Inspect `input.current` in an
editor or headless session and check which names the running game exposes.
For a keyboard binding, use `g.press(key)` with `g=kaiju.game` and check
`g.actions().actions[name].pressed` and `.released` in the same tick. For a
hold, send `key_down`, inspect, step and inspect again, then send `key_up`.
Avoid settle frames when checking edges. Test analog values with
`gamepad_axis`. Check the game's response during the hold and the released state
after the automatic return to zero. Restore the original pause state.
See [input actions](../../docs/engine/automation.md#input-actions) for rebuild
requirements and the migration path for existing games.

Actions run in order. A click or key press spans a press and a release.
Typing advances one character per frame with a US-QWERTY mapping. Inspect
the returned warnings for skipped characters. Use `coordinate_space="window"`
only for coordinates measured in logical window points.

| Action type | Fields |
|---|---|
| `mouse_move` | `x`, `y` |
| `mouse_down`, `mouse_up`, `mouse_click` | `button`, optional `x` and `y`, optional `hold_frames` for clicks |
| `gesture` | `gesture` is `pan` or `swipe` with `dx`, `dy`, or `pinch` or `rotate` with `value` (positive ratio or radians). Optional `phase` (discrete, begin, update, end, cancel), `sequence`, `momentum`, and paired `x`, `y`. |
| `scroll` | `dx`, `dy`, optional `x` and `y` |
| `key_down`, `key_up`, `key_press` | `key`, optional `hold_frames` for presses |
| `type_text` | `text` |
| `wait_frames` | `frames` |
| `gamepad_press` | `device`, `button` such as `bottom` |
| `gamepad_axis` | `device`, `axis` such as `left_x`, `value` between -1 and 1 |

Mouse buttons include `left`, `middle`, `right`, `x1`, and `x2`. Key names
include `Return`, `Escape`, `Space`, arrow keys, letters, digits, function
keys and modifiers. Release any held keys and reset axes after the test.

## Test a nested component edit

In the authoring session inspect `components.describe`, follow `fields`
and `element`, and [edit a nested field](../../docs/engine/automation.md#edit-nested-component-values).
Check the value after reopening the saved Stage. In a fresh Play session
assert the resulting behavior using a transform, game state or checkpoint.
Restore the original field and repeat. Lua gameplay gets one-based tables
on attachment. Changes made in Play do not save back to Stage.

## Simulation and diagnostics

For [navigation in Play](../../docs/engine/automation_navigation.md#draw-the-live-planner),
inspect `game.navigation` and `game.nav_status`. Set
`kaiju.game.nav_overlay{start=a,goal=b,clearance=true,avoidance=true}` with
world coordinates. Check `game.nav_overlay_status` and capture `game` after
a render. Verify actual agent movement separately. Restore overlay visibility
and the original pause state when done.

With the editor's `playtest.sheet` capability, inspect `playtest.results`
after the job finishes. Send `result.captures.sheet` to capture for labeled
frames. Set `against` to a retained baseline job ID for a diff and check
`passed` and per-frame metrics. In a current game SDK request
`fields={"active","render"}` with selected checkpoint entities and
`hud={minContrast=4.5}` for saved diagnostics.

For [visual and performance regression](../../docs/engine/visual_regression.md),
pause before `game.check_resolutions`. Assert its `passed` value when using
`hud`. Compare a stable physical pixel `region` in a checkpoint when the
rest of the screen moves. Use `game.inspect_entity` for draw state and
`game.assert_visible` for pixel evidence on a stable paused scene. Use
`render.regression` with a reviewed baseline and `requirePass=true` for CI.

For a rendered HUD and its camera metadata, capture target `game` on the driver.
With an editor launch, use [Live game preview](../../docs/engine/live_game_preview.md)
to monitor the game in Stage. Keep preview actions on the editor connection.
Check `kaiju.stage.references{}` in the authoring session before launch.

If the game advertises `game.audio`, read `kaiju.game.audio{}` before sending
input. Query `kaiju.game.audio{after=before.cursor,directAfter=before.direct.cursor}`
afterward on SDKs with `before.direct`. Check `direct.voices`, `direct.events`
and `direct.historyLost` for direct mixer calls. On older SDKs use
`kaiju.game.audio{after=before.cursor}`. Filter by `trigger` for Stage cues only.
Check historyLost, playback events, errors and stream time. A started voice alone
cannot establish audible output. Preserve `before.mixer.trim` and restore it via
`kaiju.game.audio_mix(before.mixer.trim)` after temporary attenuation. The attached
editor offers `actions.run("stage.audioMonitor")`. See
[Audio diagnostics](../../docs/engine/audio_diagnostics.md).

For repeatable editor tests, save `Playtest/default.lua` in the game project.
Optionally add `Playtest/default.json` containing
`{"stage":"current","width":1280,"height":720,"fixedHz":60,"timeoutSeconds":30}`.
Use `entry` or a saved stage ID for a different target. Omit fixedHz to
keep the game's own timestep. Resize and script execution share 1–600 seconds
of wall time (default 30). For a single longer run, pass `timeoutSeconds=180`
alongside `profile` in both calls below and verify `data.timeoutSeconds`. This
requires a matching game SDK. With authorization to save, build and launch,
check `actions.can_run("editor.runPlaytest",{profile="default"})` in the
editor and review `data.willSave`. Dispatch
`actions.run("editor.runPlaytest",{profile="default"})` separately.
Poll `actions.status(id)` using `action.data.jobId` until succeeded or failed.
The job owns the paused game and closes it. Current SDKs isolate scripted
input in that child. Use ordinary Play for manual control. Read its project-relative
`report`, game.log and final.png in build/playtests/<jobId>. Use
`kaiju.game.pause()` before checkpoints. Completed routes also save any
checkpoint PNGs under frames. Compare approved baselines separately.

Prefer assertions on `kaiju.game.state().gameplay` when the Go host provides
`PlaytestState() map[string]any`. Otherwise check entities or UI. Verify the
actual camera and HUD in the running game. The editor's camera_preview
can show the default engine camera before Go changes it. See
[saved playtests](../../docs/engine/automation_mcp.md#run-a-saved-playtest).

Find entities using `kaiju.game.list({query=name})` and inspect an ID or
unique name with `kaiju.game.find(id)`. Supply an entity ID and a bound key
as `params.id` and `params.key` for the example. Fixed steps pause the simulation.
While paused, an input frame advances the simulation by one tick. Restore
the prior simulation state after testing.

```lua
local game = kaiju.game
local params = kaiju.params()
local paused = game.state().simulation.paused
game.pause()
game.press(params.key)
game.step(12)
local entity = game.find(params.id)
if not paused then game.resume() end
return entity
```

- Resize with `kaiju.game.resize({width=1280,height=720})`. The OS may clamp
  the requested window size. Capture a new frame before using coordinates.
- Record input and step calls with
  `local tape=kaiju.game.record(function() kaiju.game.press(key) end)`.
  Replay from a comparable state with `kaiju.game.replay(tape)`.
- For repeatable visual checks, use a fresh instrumented game launched with
  `startPaused=true` from the editor or `AI_DRIVER_PAUSED=1` for standalone tests.
  Call `kaiju.game.pause()`, fix the viewport and call
  `kaiju.game.checkpoint{name="check",entities={id},width=1280,height=720}`.
  Use `test route.lua --checkpoints DIR` with the launch or attach options.
  Only add `--update-checkpoints` to intentionally replace baselines.
  See [gameplay checkpoints](../../docs/engine/automation.md#gameplay-checkpoints).
- Close a game only when authorized using `kaiju.game.quit()`. An existing
  user's game should remain running after inspection.
