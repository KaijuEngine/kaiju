# Sculpt audit

The installed UE 5.9 `MeshTerrainMode` lists six Sculpt tools and four
Height Sculpt tools in `Private/Submodes/SculptSubmode.cpp`. Their builders
use MeshPartition's height tool and the runtime MeshModelingTools vertex
sculpt brushes. This checklist covers the commands active in those two
palettes. The UE height tool disables symmetry. Pull, Smooth Fill, Inflate
and other commands commented out of the UE palettes remain Kaiju extras.

## Tool settings

Use `terrain.tools{tool="heightFlatten"}` to see the shared inspector
fields, choices and defaults. Names below refer to the operation or its
`brush` settings. All ten tools have strength, radius and falloff controls.

| Active command | Kaiju operation | Implemented settings and behavior |
|---|---|---|
| Offset | `offset` | Signed displacement along the hit normal or Direction. Freeze target keeps using the captured picking surface. |
| Move | `move` | Drag or enter Translation. Move axes accepts any single axis, pair, or XYZ in terrain coordinates. |
| Smooth | `smooth` | Passes, UV flow weighting and section seam preference. Junctions stay fixed. |
| Pinch | `pinch` | Depth in radii, stroke damping, normal and freeze target. A stroke supplies its direction. Use Translation for a single stamp. |
| Flatten | `flatten` | Both, raise or lower relative to a plane. The first hit supplies the stroke plane. A supplied plane origin locks its position. |
| Erase Layer | `erase` | Blend positions toward the input of the active layer. Requires matching vertex indices and topology. |
| Height Sculpt | `heightSculpt` | Signed displacement along the reference normal or outward from the sphere center. |
| Height Smooth | `heightSmooth` | Passes average projected height or radius while preserving lateral position. |
| Height Flatten | `heightFlatten` | From stroke takes the first height. Otherwise Target sets plane-relative height or sphere radius. Height step snaps the result. Both, raise and lower enforce side limits. |
| Slope Erode | `slopeErode` | Threshold from 0 to 89 degrees, passes, signed erosion bias and smoothing blend. |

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

Kaiju evaluates its own brush kernels in local, Y-up terrain space.
Strength curves, smoothing weights, erosion, adaptive size and initial
values can differ from UE. Sections serve as the group filter. The
workspace edits one terrain, so it has no equivalent of enabling a
separate actor gizmo or initializing a world reference from another
actor. Pen handling is tested with synthetic events. Physical tablet
input and rendered cursor opacity need hardware verification.
