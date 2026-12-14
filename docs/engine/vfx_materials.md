---
title: VFX materials and built-in textures | Kaiju Engine
---

# VFX materials and built-in textures

In the [VFX workspace](../editor/vfx.md), open **Magma Vent** and solo
**Lava jet**. Scrub across one burst. The **Turbulent flame** texture changes
frame as each particle ages, while its color, brightness and size follow
the layer's curves. Pick **Glass orb** under **Texture** to replace the
flames with bubbles. The editor updates the frame layout in the same edit.

## Choose a material

| Appearance setting | Result | Starting point |
|---|---|---|
| `"blend": "weighted"` | Translucent surfaces obscure the scene. This is the default. | Mist and smoke, with a small `softDistance` to fade intersections |
| `"blend": "additive"` | Light accumulates after transparency resolves. | Sparks and glints, with `emission` above 1 for a bright core |
| `"shape": "distortion"` | A separate pass displaces the rendered scene. | Heat shimmer with a curl mask and `emission` of 6 |

Use `sprite` to display the artwork on a camera-facing quad. Use `decal`
to project it onto opaque geometry. A textured decal replaces the default
impact mark. The editor's preview floor helps when positioning decals.
Sprites, decals and meshes sample straight RGBA. Other textured shapes
multiply their procedural opacity by the red channel. Lights have no texture.

## Pick artwork

The following IDs work in the editor, headless diagnostic captures and
standalone games. Every mask takes its tint from `appearance.color`.
The two noise textures fill a square, so combine them with a shape that
already has a silhouette.

| Texture ID | Pixels | Suggested use |
|---|---|---|
| `builtin/vfx/soft_glow` | 128 × 128 | Fireflies, lanterns and impact halos |
| `builtin/vfx/spark` | 128 × 128 | Four-point glints with a brief size peak |
| `builtin/vfx/orb` | 256 × 256 | Glass beads, bubbles and healing motes |
| `builtin/vfx/smoke_dense` | 256 × 256 | Billowing puffs that grow and fade |
| `builtin/vfx/flame_turbulent` | 512 × 512 | Sixteen animated flame frames in a 4 × 4 grid |
| `builtin/vfx/noise_curl` | 256 × 256 | Break up distortion or smoke with swirling detail |
| `builtin/vfx/noise_voronoi` | 256 × 256 | Project an ice fracture pattern with a decal |
| `builtin/vfx/energy_arc` | 256 × 256 | Vertical lightning forks on a short-lived sprite |
| `builtin/vfx/shockwave` | 256 × 256 | An irregular ring on an expanding decal |
| `builtin/vfx/rune_circle` | 512 × 512 | A projected eight-point seal |

## Author an animated flame

Paste this layer into an effect's `layers` array. The flipbook plays once
from left to right, top to bottom, in 0.6 to 0.9 seconds. Shorten
`lifetime` to speed up the animation.

```json
{
  "name": "Blue pilot flame",
  "capacity": 8,
  "rate": 8,
  "offset": [0, 0.25, 0],
  "velocity": [0, 0.38, 0],
  "lifetime": [0.6, 0.9],
  "appearance": {
    "shape": "sprite",
    "texture": "builtin/vfx/flame_turbulent",
    "flipbook": {"columns": 4, "rows": 4},
    "blend": "additive",
    "color": ["#81eaff", "#3179ff", "#5839de"],
    "size": [0.24, 0.5, 0.13],
    "aspect": 1.4,
    "opacity": [0, 0.63, 0.37, 0],
    "emission": 1.35
  }
}
```

For a static mask, remove `flipbook`. Use a 1 × 1 layout to override an
inherited sheet. For custom artwork, use the project's texture ID and
match the layout to its atlas. A custom ID cannot contain a path.

## Discover and load masks

Use `kaiju.vfx.library().textures` in [Lua](automation.md#author-effects)
or `vfx.BuiltinTextures()` in Go. Each entry supplies its ID, display name
and any required grid. The compiler rejects unknown built-in IDs and
mismatched grids. Validation lists only external dependencies under
`textures`, so these masks never need importing into a project.

The engine embeds grayscale PNGs and decodes them on first binding to a
texture cache. A mask used for both color and red-channel sampling needs
one upload per encoding. Reserve effects before playback to cover this
cost during loading. Headless captures approximate geometry and filtering.
Use an editor capture to check distortion, lighting and depth.

Engine contributors can regenerate the masks from their procedural
definitions with `go generate ./vfx` from `src`.
