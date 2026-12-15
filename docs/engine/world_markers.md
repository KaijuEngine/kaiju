# World markers

Use a world marker for a waypoint, an objective or a debug annotation. The icon follows an entity's world position and stays the same size in pixels while the camera moves. The renderer draws markers over the graded scene so changes to fog, bloom or exposure leave the icon readable. For smoke, foliage and other sprites that belong in the scene, use [VFX billboards](../editor/vfx.md).

## Attach a marker in Go

Attach once after creating the entity. Retain the handle if the icon will change during play.

```go
import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/markers"
)

func markObjective(host *engine.Host, target *engine.Entity) (*markers.Marker, error) {
    pin, err := markers.Attach(host, target, markers.Pin)
    if err != nil {
        return nil, err
    }
    pin.SetSize(32)
    pin.SetOcclusion("visible")
    return pin, nil
}
```

Choose `markers.Pin`, `markers.Light`, `markers.Camera` or `markers.Effect`. The icons share a distance field atlas and instanced quads. Each camera projects the anchor independently. Rotation and scale of the anchor leave the glyph upright and its size unchanged. To place a marker above an actor, attach it to a child entity offset above the actor.

| Method | Behavior |
| --- | --- |
| `SetSize(pixels)` | Set the icon size in render target pixels. The default is 24. |
| `SetColor(color)` | Tint the icon using a `matrix.Color`. |
| `SetOcclusion(mode)` | Behind geometry, `"ghost"` fades the marker by default, `"visible"` keeps it visible and `"occluded"` hides it. |
| `SetHovered(on)`, `SetSelected(on)` | Show interaction feedback under game control. |
| `Deactivate()`, `Activate()` | Hide and restore a marker while keeping its settings. Deactivating the entity also hides the marker. |
| `Destroy()` | Detach early. Destroying the entity releases its markers automatically. |

## Editor helpers

Stage and Lighting supply markers for lights, cameras and effects. Set editor preferences under [Viewport Display → Markers](../editor/settings.md#world-markers) or use [Lua and MCP](automation.md#viewport-display) to configure individual sessions. The editor uses logical pixels for its size preference. Editor helpers stay out of production captures and exported games. A marker attached by your game follows the game's own settings.
