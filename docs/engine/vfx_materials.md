---
title: VFX materials and built-in textures | Kaiju Engine
---

# VFX materials and built-in textures

In the [VFX workspace](../editor/vfx.md), open **Magma Vent** and solo
**Lava jet**. Scrub across one burst. The **Turbulent flame** texture changes
frame as each particle ages, while its color, brightness and size follow
the layer's curves. Pick **Glass orb** under **Texture** to replace the
flames with bubbles. The editor updates the frame layout in the same edit.

## Sort an effect with sprites

Select the effect entity in Stage and enable **Ordered 2D** in Details.
**Sorting Layer** and **Order** work like the corresponding fields on
sprites and tile layers. The effect's layers draw in document order.
Keep the underlying asset editable in VFX. The effect still controls
particle motion, color and size curves, flipbook timing and ribbon history.

To sample a particular patch of artwork, set **Sprite** to a Sprite Studio
document and **Region** to its stable region ID. The rectangle supplies the
texture for each sprite layer. With a flipbook, the columns and rows must
divide the region evenly. Both fields can stay empty to use each layer's
original texture. Changing the Stage override leaves the effect file intact.

```lua
local lamp=kaiju.sprite.open{id="Content/Lights.sprite"}
local s=kaiju.stage.current()
s:create("effect",{name="Beacon",fields={
    Id=kaiju.assets.get("Content/Beacon.vfx").id,
    Ordered2D=true,SortingLayer=3,Order=4,
    Sprite=lamp.id,Region=lamp.document.regions[2].id}})
```

Ordered layers use source-over alpha and the world depth test. Pick the
ordinary 3D path for additive or weighted blending, soft depth fades,
distortion, projected decals, mesh particles or cinematic surfaces. For
direct playback in Go use `effects.New2D` with an `effects.SpriteOptions`
value. Set `Order.Entity` to a stable tie breaker. The ordered path uses
a fixed drawing order for the playback.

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

## Cinematic materials

Open **Ashen Dawn** at 2.35 seconds. Its low fog uses a few broad volumes
lit by a warm local light. The sparks use the ordinary additive shader.
Only layers with cinematic settings need the additional material bindings
at full resolution. Both paths keep the same 64-byte particle record.

For a low smoke bank, try this `appearance` object on a smoke emitter
whose center is 0.2 m above the floor.

```json
{
  "shape": "smoke",
  "size": [1.8, 3.5], "aspect": 0.22,
  "color": ["#a8cee2", "#708aab"], "opacity": [0, 0.8, 0],
  "cinematic": {
    "volume": true, "lighting": "lit", "density": 2.4,
    "scattering": 0.25, "shadow": 0.45, "flow": [-0.7, 0.1]
  }
}
```

| `appearance.cinematic` field | How to use it |
|---|---|
| `lighting` | `unlit` by default. Choose `lit` for sky, sun or directional lights and local point and spot lights. Use `sixWay` for baked billboard response. |
| `positive`, `negative` | Pair of project texture IDs for `sixWay`. Linear RGB channels encode light from the local X, Y and Z axes, positive in one texture and negative in the other. +Y is up and +Z faces the camera. |
| `normal` | Tangent-space RGB normal map for lit surfaces, Fresnel rims or distortion. Use the same flipbook grid as the artwork. Mutually exclusive with volumes and six-way maps. |
| `scattering`, `shadow` | Lit particles only. Scattering ranges from −0.95 to 0.95. Positive values brighten backlighting. Shadow from 0 to 1 approximates attenuation within one particle. |
| `volume`, `density` | Smoke only. Ray march a world-aligned ellipsoid up to opaque depth. Size sets X and Z diameters and aspect scales Y. Density per meter defaults to 1 and goes up to 64. |
| `voxels` | Set 2–16 for a project density atlas. Without an atlas, volumes use procedural noise and an optional red-channel mask. |
| `flow` | Two UV offsets over one lifetime, each from −128 to 128. Use on distortion with a normal map for animated refraction. |
| `erosion`, `edge` | Dissolve over time with a final threshold from 0 to 1. Add edge emission from 0 to 16 when erosion is enabled. |
| `fresnel` | Rim emission from 0 to 16. |
| `pattern`, `frequency` | Animated opacity masks for surfaces. Choose `rings`, `veins`, `cells` or `rays`. Frequency defaults to 4 and goes up to 128. |

These controls apply to glow, flame, smoke, spark, sprite and mesh.
Distortion supports flow, erosion and normal maps. In a volume atlas,
each flipbook frame contains an N × N grid of XY slices. For example,
`"voxels": 4` gives 16 slices from −Z to +Z in row-major order with +Y
at the top. Store linear density in red. Each frame must divide evenly
into tiles. The shader interpolates between adjacent slices.

### Motion and resolution

For moving, full-resolution cinematic surfaces in a game with temporal
antialiasing, enable motion vectors when reserving the effect.

```go
view, _ := host.RenderViews.Default()
view.SetTemporalAA(true)
pool, err := effects.ReserveBudgeted(host, plan, 8, effects.Budget{MotionVectors: true})
```

An extra pass reuses the visible instance buffers and accumulates
coverage-weighted velocities in the primary view. The estimate uses
particle velocity and previous camera projection. Rapid rotation, changing
scale, discontinuous movement and overlapping layers can reduce accuracy.
Volumes, distortion, reduced-resolution draws and diagnostics skip this pass.
See [resolution options](vfx_resolution.md) for a different budget on dense
smoke. Use [the attached editor example](../examples/automation/vfx-cinematic.lua)
to review the actual Vulkan image. Headless CPU captures approximate the shapes.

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
