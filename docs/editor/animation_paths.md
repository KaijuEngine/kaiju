# Edit motion in the viewport

Choose a bound target in the [Animation workspace](animation.md) under
**Pose → Stage bindings**. Open **Motion** and turn on **Path**. Scrub the
timeline with the viewport visible. You can use **Path** and **Onion**
together or independently.

## Follow a point

**Point** holds three coordinates in the target's own space. The default
`0, 0, 0` follows its origin. To see the arc of a rotating panel, enter the
offset from its hinge to the handle, such as `0.75, 0, 0`. For a floor
contact, enter the local position of a bottom corner. Animated parents,
rotation and scale all affect the point's world position.

The line represents the whole clip. Small dots divide the duration into
24 equal intervals. Larger dots mark transform keys. Wider spacing means
faster motion, with cool colors for slow sections and warmer colors for
faster ones. The readout estimates current speed in world units per second.
Hover a dot to inspect its time and speed. The display samples the path and
limits the number of dots for dense clips. Use **Tracks** for exact edits.
Step changes can appear as large jumps between samples.

## Edit a pose

- Pause and click a dot to go to its time. **Snap** applies to the small
  sample dots. Authored keys keep their exact times.
- Drag the dot in the camera plane. The preview follows the pointer at the
  tracked point's depth. Release to key the changed local position axes
  together. This gesture explicitly edits keys even with **Auto key** off.
  Press **Esc** during a drag to cancel. One **Undo** reverses a completed
  drag.
- Hold **Shift** to pick a dot directly under the gizmo. Click again to
  cycle through overlapping poses. Orbit for a better view if dots overlap.
- Use **Onion** to see the nearest earlier and later keyed poses. Blue
  indicates the previous pose and orange the next. Drag a colored ring to
  edit that pose. Ghosts use the focused target's mesh with a translucent
  tint. An entity without a mesh still has a point handle.
- To change the orientation or size, click a pose and use **Rotate** or
  **Scale**. Dragging a path point translates the target. It keeps the
  existing orientation and scale.

Paths and ghosts are preview controls. They leave the Stage and saved asset
unchanged until you edit and save keys. Muted tracks are excluded. If there
are no earlier or later enabled transform keys on the target or its
ancestors, the corresponding ghost is absent.

## Inspect the same point through MCP

With the editor attached and a clip open on a bound player, run the
following Lua to sample a point and turn on the viewport guides.

```lua
local a = kaiju.animation
local current = a.current()
local tip = {0.75, 0, 0}
local path = a.path{target="self", point=tip, samples=61}
a.preview{revision=current.revision, target="self", point=tip,
          pathVisible=true, ghosts=true, playing=false}
return path
```

Use the slot name in place of `self` to follow another target. The returned
samples use world space. For edits, `animation.patch` writes the same
position channels as a viewport drag. Use local values for absolute tracks
or local offsets from the reference pose for relative tracks. Group the
changed axes in one patch. See
[animation automation](../engine/automation_animation.md) for draft,
preview and save operations.
