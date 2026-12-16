# Visual and performance regression tests

These operations run through the usual Kaiju session. Search help on the
connected build before using them. An instrumented game supplies the running
camera, HUD and game draws. The editor and headless sessions also support
[UI checks](ui_checks.md), [material response sheets](material_responses.md)
and performance tests.

## Check one moment at several resolutions

In a saved [playtest](automation_mcp.md#run-a-saved-playtest) or an attached
game, pause in the same script and drive the game to a repeatable point.
This example checks a game with native labels. Omit `hud` for image-only tests.

```lua
local g = kaiju.game
g.pause()
g.step(2)
local result = g.check_resolutions{
    name="start",
    sizes={{width=960,height=540},{width=800,height=600}},
    hud={minContrast=4.5,margin=4}
}
for _, case in ipairs(result.cases) do
    if not case.hud.passed then
        for _, issue in ipairs(case.hud.failures) do
            print(case.name, issue.kind, issue.message)
        end
    end
end
assert(result.passed, "HUD verification failed")
return result
```

Each size is a logical window size between 64 and 4096 on each axis.
The driver captures `start_960x540` and `start_800x600` at the same relative
simulation tick, then requests the original window size even on failure.
A clamped window, changed tick or failed restoration is an error. Inspect
`cases[i].window` for logical dimensions and `cases[i].state` for the actual
framebuffer, camera and selected entity fields. High-DPI framebuffers must
also fit within 4096 pixels per side. The ordinary checkpoint limits apply
across the whole script, including 16 names and 16 MiB of compressed images.

A paused game can still render time-based effects. Gameplay code that
reflows its HUD only in simulation updates should also handle resize events.
HUD checks inspect settled label layout. Inspect the screenshots for effects,
images and obscured text. Return the result without asserting while investigating
a failure to retain all checkpoints from the completed route.

## Compare only a stable region

```lua
local g = kaiju.game
g.pause()
g.checkpoint{name="score", width=1280, height=720,
    region={x=900,y=0,width=380,height=60}}
```

Use the [gameplay checkpoint CLI](automation.md#gameplay-checkpoints)
to compare against a reviewed baseline. An optional region selects a
rectangle in physical framebuffer pixels from the upper left. The full
PNG remains available. Only pixels inside the rectangle contribute to the
RMS denominator, changed count and highlighted differences. The comparison
still requires matching camera, tick, entity state, size and rectangle.
Do not update approved references when investigating a regression.

For evidence that a particular mesh contributes to the frame, see
[entity diagnostics](entity_diagnostics.md). Checking a local image region
does not identify which draw changed those pixels.

## Gate frame cost against a measured baseline

Start with `kaiju.render.profile{frames=60,settle=12}`. Select stable metrics
from repeated runs on the target hardware. Put approved numbers in the
route configuration's `params` or pass them through CLI `--params`. Choose
the same build mode, resolution, camera, number of frames and workload.
For example, a route could supply the following parameters.

```json
{"baseline":{"gpuP95MS":8,"recordMeanMS":2,"builds":0}}
```

```lua
local report = kaiju.render.regression{
    frames=60, settle=12,
    baseline=kaiju.params().baseline,
    maxIncreasePercent=10,
    noise={gpuP95MS=.25, recordMeanMS=.1},
    budgets={gpuP95MS=16.67},
    requirePass=true
}
return report
```

The numbers above are illustrative. The operation samples fresh frames
through [render.profile](lighting.md#lighting-diagnostics) in the current
session. Game and editor runs measure the active renderer. Headless sessions
also accept the camera, dimensions, time and pose list supported by
`render.profile`. Frame count defaults to 30. A paused game measures repeated
presentations, so run a moving workload separately when profiling gameplay.

For each baseline, the allowed increase is the larger of its percentage
allowance and its absolute noise allowance in the metric's units. Both
default to zero. A hard budget caps that limit and may also guard additional
metrics. In this example the GPU limit is 8.8 ms and any build fails.
Use a fixed sample count for cumulative counters. Missing evidence and
unknown metrics produce errors. A timing regression returns `passed=false`
with sorted `violations`, per-metric `checks` and the new `metrics`. With
`requirePass=true` it fails the script with the measured and allowed values.
No operation approves or changes reference data.

## Verify the implementation

From `src/` on Windows, run these commands with the Vulkan SDK installed.
The integration game creates a sphere and a native score label, checks
the rendered pixels, validates two sizes, and tests window restoration on
success and after a missing entity. It deliberately sets a zero GPU limit
to verify that regression detection fires.

```powershell
go test -tags="debug,ai_driver" ./engine/aidriver ./engine/ui ./rendering ./automation/renderdiag
go test -tags="debug,editor,filedrop,rawsrc" ./editor -run 'Checkpoint|Playtest'
$env:KAIJU_TEST_VULKAN='1'
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/automation -run 'Test(ExtensionAPI|RenderDiagnosticsVulkan|ResponseState|UIStudioHUD)'
go build -tags="debug,editor,filedrop,rawsrc,ai_driver" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=automation-game
```
