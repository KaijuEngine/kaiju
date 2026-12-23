# Pixels per unit for 2D games

Set **Project Settings → 2D → Pixels per unit** and save. A 32 × 32 sprite
occupies one world unit on each axis at 32 PPU and half a unit at 64 PPU.
Choose any finite positive value. Projects without the setting use 100.
Rebuild games to update their bundled settings. If an older SDK cannot read
the project setting or camera, upgrade it explicitly or select a compatible SDK.

## Size and anchor

- The Sprite Editor shows **Project PPU** and the inherited value. Edit the
  number to set a texture override. Click **Override PPU** to return to the
  project value. Save the texture after editing. An explicit 100 remains
  pinned even if the project uses 100 today.
- Each automatic Stage sprite axis uses its source pixel extent divided by
  the effective PPU. Explicit positive Width and Height are independent
  world dimensions. Nine-slice borders use the same PPU.
- Each animation frame now uses its own rectangle and pivot. Existing clips
  with mixed frame sizes may change appearance. To keep a fixed footprint,
  set both dimensions. Align pivots at the same feature, such as a foot.
  The entity origin, child transforms and colliders stay where authored.
- This works with ordinary cameras. Changing PPU does not rescale the Stage,
  UI or physics. Inspect collision shapes after changing art scale.

## Pixel-perfect cameras

On an **orthographic** Camera, enable **Pixel Perfect** and choose positive
integer Reference Width and Reference Height (default 320 × 180). The project
PPU sets the camera grid even if a sprite uses a texture override. Disable the
mode to use Width, Height and Fit Viewport again.

For a 320 × 180 camera at 32 PPU on a 1280 × 800 game area, the largest
whole multiplier is 4×.

| Pixel Framing | Visible world | Result |
| --- | --- | --- |
| `fixed` (default) | 10 × 5.625 units | 40 px bars above and below |
| `expand` | 10 × 6.25 units | 20 extra reference rows |

Expand fits additional whole pixels and centers any remainder. Below 1× both
modes scale the entire reference view down to fit. Small details can vanish.
World ray casts exclude bars. UI keeps its own camera and coordinates.

The rendered camera aligns to the project pixel grid. **Pixel Snapping**
controls sprite motion. At 4×, `reference` (default) moves a sprite in
four-screen-pixel increments. `screen` permits one-screen-pixel increments.
Simulation positions remain continuous. Rotation, nonuniform scale and
incompatible texture densities can cause uneven edges.

Stock sprites in pixel-perfect views use Nearest unless a file filter or
folder default is set, in that order. Regular views keep their normal
filtering. Custom shaders control their own sampling. **Validate authoring**
reports conflicting Linear filters and fractional reference pixels per texel
at automatic size as warnings. These warnings do not invalidate the project.

## Go

Use the project conversion helpers for source art measurements. `InitAuto`
reads the texture metadata once and accepts a sprite key or an empty string
for the entire texture. Use the texture asset ID from Content. Existing
`Init` and `SetSize` take explicit sizes.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/systems/visual2d/sprite"
    "kaijuengine.com/matrix"
)

func Spawn(host *engine.Host, textureID string) (*sprite.Sprite, error) {
    offset := host.PixelsToWorld(matrix.NewVec2(32, 16))
    s := new(sprite.Sprite)
    if err := s.InitAuto(offset.X(), offset.Y(), host, textureID, "idle", matrix.ColorWhite()); err != nil {
        return nil, err
    }
    return s, nil
}
```

`host.WorldToPixels(offset)` reverses the conversion. `host.PixelsPerUnit()`
reads the project default. For texture-specific math, use
`meta.ResolvePPU(host.PixelsPerUnit())`. The older `meta.EffectivePPU()`
uses 100 when no override exists.

## Automation

Read `kaiju.project.ppu().pixelsPerUnit` in headless or attached sessions.
Run each write separately with save permission and inspect the result in a
fresh operation.

```lua
assert(kaiju.project.set_ppu{pixelsPerUnit=32})
```

```lua
assert(kaiju.texture.set_meta{path="Content/grid.png", pixelsPerUnit=0})
```

`kaiju.texture.meta` reports `pixelsPerUnit` (effective),
`pixelsPerUnitOverride` (zero when inherited) and `inheritsPixelsPerUnit`.
Use a positive override to pin a texture. Zero resets only a texture.
Stage camera component keys are `PixelPerfect`, `ReferenceWidth`,
`ReferenceHeight`, `PixelFraming` and `PixelSnapping`. `stage.bounds` uses
the first clip frame. Headless production renders the initial sprite
without running project gameplay. Use Play to check timed animation.
