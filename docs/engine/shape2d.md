# Editable 2D shapes and hotspots

Use **Shape 2D** on a Stage entity for a clickable illustration, selection region or collision outline. A shape works on its own. Add a 2D body to the same entity only when you need simulation. A project component decides what a hit means.

## Edit a shape

1. Add **Shape 2D** to a sprite or an empty entity. Select just that entity, unlock it and click **Edit Shape** in Details.
2. Click **Kind…** to start from a preset, or use **Trace** on an entity with a Sprite Renderer. These actions replace the current geometry. Undo restores the previous shape.
3. Drag the amber center to move the shape relative to the entity. Drag a turquoise handle to resize a primitive or move a vertex. Shift-click to insert a point on the nearest span. Adding a third point to an edge makes it a chain. Alt-click a point to remove it.
4. Use **Simplify** on a chain or polygon to reduce vertices. The tolerance is about one viewport pixel, so zoom in for a finer result. An invalid edit leaves the previous geometry intact.
5. Choose **Finish Shape** or press Escape. A finished drag is one undo step. Save the Stage to persist the shape. Reopen the Stage and use **Edit Shape** to review it.

**Center** and every dimension use local units, with positive Y up. A parent transform carries the entire region with the entity. In Details, **Points** uses JSON pairs relative to **Center**, for example `[[-1,0],[0,1],[1,0]]`.

| Kind | Editable geometry |
| --- | --- |
| `rectangle` | **Size** gives full width and height. Dragging a corner keeps the opposite corner fixed. |
| `circle` | **Radius** controls the circle in local space. Nonuniform entity scale turns it into an ellipse in world space. |
| `capsule` | **Height** includes both end caps and must be at least twice **Radius**. Rotate the entity to turn the upright capsule. |
| `polygon` | Three or more points, automatically closed. Concave outlines are supported. Omit the repeated closing point. |
| `edge` | Exactly two points. |
| `chain` | Two or more points in order. The ends stay open. |

Each path supports up to 2,048 points. Avoid self-intersections, zero-length segments and runs that double back. Closed shapes include their boundaries. Edges and chains have no interior, so give pointer and point queries a small positive tolerance for easier picking.

## Trace an illustration

**Trace** samples the sprite in entity-local space, including trim, pivot, size, flips, visible layers and opacity. The tool uses an alpha threshold of 128 out of 255 and one source pixel of simplification. For animated sprites it uses the first frame. Tracing samples the source artwork before any custom shader effects.

A trace produces one editable polygon. It follows the largest outer contour, fills holes and reports any additional islands. Diagonal contact alone leaves islands separate. For separate click targets, use child entities with individual shapes. Review the result after changing the sprite or its layout. The saved points remain independent of later artwork edits. The sampling area is limited to 16,777,216 pixels.

## Pick without simulation

Set **Priority** higher on an illustration that should receive input ahead of a background. Queries return every hit in descending priority, with ascending entity ID breaking ties. Visual sorting and distance do not change that order. Use the first result for a single target or choose among the hits in the project's input logic.

In Go, import `kaijuengine.com/engine_entity_data/engine_entity_data_shape2d` as `shapes` and `kaijuengine.com/engine/systems/shape2d` as `shape2d`. On the host thread, `shapes.Pointer(host, 0.04)` queries the primary camera and current mouse, touch or stylus position. It skips letterbox bars and intersects each transformed shape plane, including tilted planes. No body, collider or simulation step is required.

Use `items := shapes.Instances(host)` once for several queries in the same update. The snapshot includes active entities with registered IDs. Treat its point arrays as read-only and refresh it when transforms change.

| Query | Result |
| --- | --- |
| `shape2d.Point(items, point, tolerance)` | World XY point inside each shape's projection. Tolerance is measured in each shape's local units. |
| `shape2d.Pointer(items, ray, tolerance)` | Camera ray hits on transformed planes. Rays parallel to a plane or pointing away from it miss. |
| `shape2d.Overlap(items, min, max)` | Shapes touching the world XY rectangle, including full containment. |
| `shape2d.Raycast(items, from, to)` | First contact per shape along a finite world XY segment. A segment starting inside hits immediately. |

A hit contains `ID`, `Priority`, world XY `Point`, entity-local `Local` and world `Distance`. Distance is zero for point and box queries. For a nearest-contact raycast, compare the distances explicitly.

## Editor and game automation

The following example expects a Stage sprite named **Portrait**. It traces the saved artwork, inspects the result and assigns the polygon to the in-memory entity. Save the Stage separately after checking the outline.

```lua
local stage = kaiju.stage
local portrait = stage.current():get("Portrait")
local trace = stage.trace_shape{id="Portrait", threshold=128, tolerance=1}
assert(trace.islands == 1 and trace.holes == 0, "Review the silhouette")
trace.fields.Priority = 5
portrait.components = {shape2d=trace.fields}
return stage.query2d{point={0,0}}
```

`stage.trace_shape` alone is read-only. The threshold ranges from 1 to 255. The tolerance uses source pixels and may be zero. The returned `fields.Points` is a list of XY pairs ready for the `shape2d` component.

`kaiju.stage.query2d` and `kaiju.game.query2d` return `count` and `hits`. Supply one of `point={x,y}`, `min={x,y}, max={x,y}` or `from={x,y}, to={x,y}`. The live game also accepts `kaiju.game.query2d{pointer=true, tolerance=0.04}`. The tolerance option applies to point and pointer queries only.
