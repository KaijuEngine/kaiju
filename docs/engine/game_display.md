# Game display and camera previews

Open **Settings → Project → Display**. Closing Settings saves the project
defaults in `database/project.json`. Play and packaged games read the same
display settings. Leave the fields empty to keep the original startup behavior.

| Setting | Example | Effect |
| --- | --- | --- |
| PC aspect ratio | `16:9` | With no startup size, fit the largest matching window within 80% of the available desktop. |
| Lock aspect ratio | On | Keep that shape when resizing. Center the game with black bars when the screen or window has a different shape. |
| Startup size | `1600x900` | Request this client size in pixels. |
| Resolutions | `1280x720, 1600x900, 1920x1080` | Offer these sizes through the window API. Locked projects require matching proportions. |
| Only listed sizes | On | Disable free resizing and require listed resolutions for player choices. Leave off for fluid resizing. |
| Android render scale | `50` | Render the scene, camera effects and HUD at half width and height, then enlarge to the native surface. |
| Preview presets | `Desktop=16:9, Phone=9:20, Tablet=4:3` | Define named framing choices for the editor. Bare ratios such as `4:3` also work. |

On mobile the game fills the available surface, including devices whose
ratios are absent from the presets. For example, a 19:9 device uses 19:9.

## Android render scale

Choose a whole percentage from 25 through 100 and rebuild the Android game.
The default of 0 uses native pixels. At 50%, Vulkan renders a 1344 × 1892
surface at 672 × 946 and scales the composite during the final presentation
blit. The window, touch coordinates and screenshot dimensions stay unchanged.
Width and height follow the surface when the phone rotates. Smaller values
reduce fill and attachment memory at the cost of softer details, including
text. Check the HUD and frame time on the intended device. Fixed-size shadow
maps keep their own dimensions.

From headless or attached Lua and MCP, inspect the value and save a change
independently of Stage edits.

```lua
local current = kaiju.project.android_render().percent
assert(kaiju.project.set_android_render{percent=50})
```

A game can override the packaged setting before GPU initialization by
implementing `AndroidRenderPercent() int` on its bootstrap game. Use 0 to
force native rendering. Desktop and iOS ignore this setting.

## Check the game runtime

Run Stage builds against the [engine selected by the project](project_engines.md).
A newer editor can preview ratios that an older game runtime cannot read.
**File → Project engine → Use managed SDK** selects the SDK supplied by this
editor. **Use embedded engine** keeps an existing `kaiju/` folder. When
switching from managed mode with no existing folder, it copies the pinned
version. To embed the current editor SDK, back up any existing private engine
outside the project, select the current managed SDK, then choose embedded mode
with the `kaiju/` path vacant. Preserve any custom engine edits separately.

## Startup on desktop

Positive dimensions returned by the game's `WindowGeometry()` override the
corresponding project defaults. With a lock and one positive dimension, Kaiju
derives the other. The lock and resolution restrictions still apply. A
nonpositive dimension uses the default. A negative coordinate centers that axis.

For an oversized request Kaiju picks the largest allowed preset that fits the
work area. If none fits, the window shrinks proportionally even in restricted
mode. For example, a 16:9 project without a startup size targets 1600 × 900
within a 2000 × 1200 usable client area.

## Build a resolution menu in Go

Call the window API on the game thread. Import
`kaijuengine.com/engine/display` for `display.Size`. Games supply their own
menu and decide when to persist a player's choice.

```go
w := host.Window
for _, monitor := range w.MonitorResolutions() {
    // Skip detected sizes that conflict with the aspect lock.
    if err := w.AddResolution(display.Size(monitor)); err != nil {
        continue
    }
}
choices := w.Resolutions()
// In the menu's selection handler, apply the chosen entry.
if index >= 0 && index < len(choices) {
    if err := w.ApplyResolution(choices[index]); err != nil {
        return err
    }
}
```

`MonitorResolutions()` reports the current size of each active monitor.
Adding a candidate is idempotent. Refresh `Resolutions()` after a monitor or
mode change. It filters out sizes larger than the current display and windowed
sizes that cannot fit the desktop. `ValidateResolution(size)` checks a choice
without applying it. A rejected request leaves the current selection unchanged.

In windowed mode, applying a size changes the client area. Call
`w.SetFullscreen()` before applying a fullscreen choice. The display stays in
its current mode. The selected size controls the scene raster, while the HUD
uses the visible game area. On an unlocked 2560 × 1080 display a 1920 × 1080
selection renders at 1920 × 810. With a 16:9 lock the same selection renders
at 1920 × 1080 with 320 black pixels on each side. Use
`w.SetWindowed(width, height)` to return to windowed mode.

`RequestedResolution()` reports the last applied choice. `SceneResolution()`
reports the intended scene dimensions. The built-in renderer uses its
upscaling path for smaller scene sizes, even with temporal AA disabled.
Custom opaque passes need compatible attachments for this path.

Use `GameWidth()` and `GameHeight()` for game layout. `Width()` and `Height()`
still measure the full client. For custom picking, pass top-left client pixels
to `w.GamePoint(x, y)`. Ignore the point when the returned boolean is false.
Use the returned game-relative coordinates with the camera. The built-in UI
handles this mapping automatically.

## Choose how frames reach the display

Games can set a presentation preference before the first swapchain is created
and change it during play. The default is `display.PresentModeAuto`. On Vulkan,
the order of the modes reported by the driver no longer affects the result.

| Preference | Vulkan, in priority order | Direct3D 12 |
| --- | --- | --- |
| `PresentModeAuto` | Mailbox, Immediate, FIFO | DXGI flip |
| `PresentModeVSync` | FIFO | VSync |
| `PresentModeNoVSync` | Immediate, Mailbox, FIFO | Allow tearing if supported, otherwise DXGI flip |
| `PresentModeMailbox` | Mailbox, FIFO | DXGI flip |

Mailbox replaces a waiting frame with the newest frame before refresh.
[DXGI flip](direct3d12.md#presentation) approximates this behavior. On Vulkan,
Auto can tear if Mailbox is unavailable and Immediate is supported. Choose
`PresentModeMailbox` for a tear-free fallback to FIFO, or `PresentModeVSync`
to always request FIFO. No VSync permits tearing. These controls leave the
game's frame rate limit unchanged.

Embed a settings value like this one in your game or implement
`bootstrap.PresentModeProvider` directly on the game. Load the saved choice
before startup. Call `Apply` from the menu on the game thread.

```go
package example

import (
    "kaijuengine.com/bootstrap"
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/display"
)

type VideoSettings struct {
    Preferred display.PresentMode
}

var _ bootstrap.PresentModeProvider = VideoSettings{}

func (v VideoSettings) InitialPresentMode() display.PresentMode {
    return v.Preferred
}

func (v *VideoSettings) Apply(host *engine.Host, choice display.PresentMode) error {
    if err := host.SetPresentMode(choice); err != nil {
        return err
    }
    v.Preferred = host.PresentationStatus().Requested
    return nil
}
```

Save `Preferred` in the game's player settings. For example, a Vulkan device
with only FIFO can still retain a player's No VSync request for another
display. Kaiju keeps this choice in memory for the session.

Check `host.PresentationStatus()` when updating the menu.

- Hide the control if `Supported` is false, as on WebGPU.
- `Requested` is the last accepted preference. `Active` describes the policy
  in effect. It is `display.PresentationNone` when there is no active output.
- While `Pending` is true, the renderer still needs to apply the request.
  Several changes before the next frame use the last choice. Restoring a
  minimized window lets pending changes proceed.
- A valid choice that needs a fallback succeeds. An invalid setting at
  startup selects Auto. An invalid runtime request returns an error and
  preserves the previous request. Check `LastError` for a later renderer
  failure. A successful switch clears that error.

Vulkan may briefly pause to rebuild its swapchain. A change that resolves to
the current mode skips that work. A simultaneous resize uses the same rebuild.

## Check other screen shapes

In Stage, choose **Pin preview** in the view menu to follow the main camera.
The shortcut shows the active ratio, for example **Pin preview 9:16**.
Open **Project previews** in that menu and cycle **Shared** to change the
common preview. Cycle **Stage only** for an override and return to **Shared**
to clear it. Fixed test sizes are also available in this submenu.

Selecting a camera and pinning that same camera use the same project render
size. The compact inset scales the image down for display. The Stage frustum
and production camera use the same framing rules.

- Perspective and turntable previews keep the vertical field of view.
- Orthographic previews with **FitViewport** expand the view to include both
  authored dimensions. With fitting off, a camera with two dimensions keeps
  the longer world extent. For example, a 12.8 × 7.2 view becomes 7.2 × 12.8
  at 9:16. A single authored dimension stays fixed on its original axis.

These preview calculations leave the saved camera untouched. For a game
that adjusts the camera from Go, use **Live game and HUD** to see the result
of that code at the actual window size.

In UI Studio, use **Size** for a local preset or enter dimensions. **Shared**
returns to the shared size, then cycles the shared presets. These selections
last for the editor session and leave the shipped settings unchanged.

For repeatable captures and saved playtests, the default frame follows the
startup size or PC ratio. Specify a preset by name or supply explicit dimensions.
For example, use `kaiju.viewport.camera{preset="Phone"}` in attached Stage,
`{"preset":"Phone"}` in a playtest profile, or the `preset` argument for
production and UI captures. Explicit dimensions take priority for captures
and playtests. Use `kaiju.viewport.camera{}` to unpin the camera.

An explicit playtest size or preset simulates a device that fills its window,
even for a project with the PC lock enabled. To do this directly in the game
driver, use `kaiju.game.resize{width=390,height=844,preview=true}`.
A subsequent resize without `preview` restores the desktop policy. Use the
ordinary resize to test the game's black bars and HUD on a different screen.
