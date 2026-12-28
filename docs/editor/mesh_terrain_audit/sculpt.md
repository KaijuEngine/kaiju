# Sculpt audit

The installed UE 5.9 `MeshTerrainMode` lists six Sculpt tools and four
Height Sculpt tools in `Private/Submodes/SculptSubmode.cpp`. Their builders
use MeshPartition's height tool and the runtime MeshModelingTools vertex
sculpt brushes. This checklist covers the commands active in those two
palettes. The UE height tool disables symmetry. Pull, Smooth Fill, Inflate
and other commands commented out of the UE palettes remain Kaiju extras.

## Tool settings

Use `terrain.tools{tool="heightFlatten"}` to see the shared inspector
fields, choices and defaults. The first column gives the registered command
label. The last column gives each initial Strength and Falloff. Selecting
a different sculpt tool keeps the radius and resets these two values.

| Active command | Kaiju operation | Viewport behavior | Strength / Falloff |
|---|---|---|---|
| SculptN | `offset` | Displace along the hit normal. Freeze target keeps the captured picking surface. | 0.5 / 1 |
| Move | `move` | Drag the original footprint in a view plane. Each drag produces one editable translation with axis constraints. | 1 / 0.5 |
| Smooth | `smooth` | Use cotangent smoothing for UV flow or the uniform neighbor mean. Optionally favor section seams. | 0.5 / 0.5 |
| Pinch | `pinch` | Pull toward a depth measured in brush radii. Smooth the stroke path and damp movement along it. | 0.5 / 0.75 |
| Flatten | `flatten` | Keep the first hit plane throughout the drag or set an explicit plane origin and normal. Apply on both sides or only raise or lower. | 0.5 / 0.5 |
| Erase | `erase` | Move toward the active layer input at a bounded rate. Requires matching vertex indices and topology. | 0.5 / 0.5 |
| Height Sculpt | `heightSculpt` | Displace along the reference normal or the outward radial axis. | 0.5 / 0.85 |
| Height Smooth | `heightSmooth` | Project cotangent smoothing onto the plane normal or radial direction. | 0.5 / 0.5 |
| Height Flatten | `heightFlatten` | Start at the first hit by default. Snap planar stroke height to terrain increments. Disable From stroke to use Target. | 0.5 / 0.85 |
| Slope Erode | `slopeErode` | Start with 20 passes, a 30° slope and 0.5 erosion bias. Increase the slope threshold toward the brush rim. | 0.5 / 0.5 |

Viewport operations store `brush.sculptStamp=true`. Use this flag in a
`terrain.patch` edit to apply the same brush kernel. A scripted Flatten stamp
without a plane origin fits the local surface. Each resolved stamp uses
a fixed 0.03 second step for rate-based displacement, independent of
playback speed. The numeric Apply action and existing operations without
this flag keep the original terrain-unit displacement and brush curves.

## Replay a brush gesture in the editor

Use `terrain.set_tool` to select a brush and set its controls first. In an
attached session, replay one drag against the visible terrain using preview
pixels measured from the upper left, or a terrain-local origin and direction.
Use a separate request for the drag.

```lua
local t = kaiju.terrain
t.tool_action{revision=t.inspector().revision, action="previewStroke", samples={
    {origin={-2,10,0}, direction={0,-1,0}, pressure=.5},
    {origin={ 2,10,0}, direction={0,-1,0}, dt=.016, pressure=1}
}}
```

Each input frame supports `shift`, `ctrl`, `pressure` in [0,1] and elapsed
seconds `dt` for airbrush flow. For pixel input use `screen={x,y}` in place of
both ray fields. The first sample must hit. The brush uses the current camera,
region, picker, spacing, pressure controls and lazy filter. Keep each drag
within 4096 samples and 4096 resolved stamps. Review the resulting proposal
with `terrain.review()` before explicitly accepting or discarding it. The
workspace also offers Accept and Discard. Acceptance makes one undoable edit.
For headless editing, supply resolved stamps through `terrain.patch`.

## Shared settings

- **Footprint** supports world radius or relative size, smooth, linear,
  inverse and round falloff and their square variants. Masks can be
  inverted. Alpha images support rotation and repeatable random variation
  with Seed. Cursor alpha controls the on-surface indicator.
- **Selection** supports front or two-sided hits, open-boundary locking,
  component or section filters and connectivity within the footprint.
  Connected columns require a surface hit. Unrestricted columns can extend
  past an open edge along the reference plane.
- **Input** supports spacing in brush diameters, ray density, dots,
  airbrush flow, lazy cursor filtering and pressure scaling of strength
  and size on systems delivering pen events. Shift passes above zero
  enable independent smoothing strength and falloff. For ordinary sculpt
  tools Shift also has UV and seam preferences. Ctrl reverses signed
  displacement. Saved operations contain the resolved samples, so replay
  requires no input device or time source.
- **Height reference** defaults to the local horizontal plane. Direction
  and Plane origin define a tilted plane. Radial origin switches to a
  sphere. Column projects through the plane or along the outward radial
  axis. Show guide displays the reference and enables manipulation.
  T places the reference on a hit. Shift+T aligns a plane to the hit
  normal and Ctrl+Shift+T aligns it to the view.

## Verification and remaining differences

The core brush tests cover each palette command, projection, constraints,
deterministic alpha, smoothing, filters and restoration. The headless
workspace tests exercise inspector edits, gesture timing, picking,
overlays, Lua/MCP readback and save/reopen. The control coverage tests
check which settings are reachable across modes.

The sculpt stamp tests check defaults, deterministic displacement, grid
snapping, tilted planar fans, erosion thresholds, drag reversal and undo.
Reference captures in both editors are still needed to measure numerical
agreement. Kaiju uses local Y-up terrain coordinates and sections for
group filtering. Move constrains local axes, and Erase restores layer
input before downstream layers replay. The
workspace edits one terrain, so it has no equivalent of enabling a
separate actor gizmo or initializing a world reference from another
actor. Pen handling is tested with synthetic events. Physical tablet
input and rendered cursor opacity need hardware verification.
