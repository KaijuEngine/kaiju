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
| Preview presets | `Desktop=16:9, Phone=9:20, Tablet=4:3` | Define named framing choices for the editor. Bare ratios such as `4:3` also work. |

On mobile the game fills the available surface, including devices whose
ratios are absent from the presets. For example, a 19:9 device uses 19:9.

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
