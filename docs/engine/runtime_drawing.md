# Runtime drawing

For layered screen graphics, see [Motion](motion.md). It adds logical
resolution, Bézier paths, gradients, groups, text layout and MCP capture.

Use `host.WorldDraw(y)` to place a colored shape at height **y**. A
`matrix.Vec2{x, z}` is a point on that horizontal plane. The transparent
world pass tests scene depth, so give ground markers a small lift. For an
overlay use `host.ScreenDraw()` with window pixels from the top left, X
right and Y down. The native UI pass handles those shapes and text.

Draw a selection ring around an entity while it is active. Register the
callback once after loading the Stage.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/matrix"
)

func ShowSelection(h *engine.Host, target *engine.Entity) {
    ink := h.WorldDraw(.03)
    stop := h.AddPoseFollower(func(float64) {
        if !target.IsActive() {
            return
        }
        p := target.Transform.WorldPosition()
        center := matrix.Vec2{p[0], p[2]}
        amber := matrix.Color{1, .7, .1, .85}
        ink.Ring(center, 1, .04, amber)
        ink.Sector(center, 1, 0, 360, matrix.Color{1, .7, .1, 0}, matrix.Color{1, .7, .1, .2})
    })
    target.OnDestroy.Add(stop)
}
```

Both canvases support these operations.

| Call | Behavior |
| --- | --- |
| `Line(a, b, width, color)` | Flat-ended stroke |
| `Polyline(points, width, color)` | Consecutive line segments |
| `DashedLine(a, b, width, dash, gap, color)` | Up to 65,536 dashes, clipped at the end |
| `Disc(center, radius, color)` | Filled circle |
| `Ring(center, radius, width, color)` | Stroke inside the radius |
| `Arc(center, radius, width, start, sweep, color)` | Partial ring |
| `Sector(center, radius, start, sweep, inner, outer)` | Filled pie slice with radial gradient |
| `Fan(center, points, inner, outer)` | One triangle per consecutive pair, repeat first point to close |
| `Triangle(a, b, c, ca, cb, cc)` | Three positions and corresponding colors |
| `Quad(points, colors)` | Four corners of a convex shape in perimeter order and four colors, both fixed arrays |
| `Billboard(center, size, color)` | Camera-facing rectangle, size is a Vec2 |
| `Text(center, text, pixels, color)` | Centered single-line overlay in the regular font |

Angles are degrees, measured from positive X toward positive Z in the
world and downward on the screen. Negative sweeps reverse direction.
World billboards and world text follow the primary camera. Text always
uses pixels, draws above canvas geometry and ignores scene depth.

## Lifetime and batching

Submit in updates on the host. The host flushes submissions after the
updaters finish. Each drawing lasts one `Host.Update`, including paused
frames. For static markers call `ink := h.WorldDraw(.03).Persistent()`
and submit once. Use `ink.Clear()` to remove **all** persistent world
drawings across heights. Transient world, persistent world, transient
screen and persistent screen each have a separate shared list. On the
screen the persistent list draws first, then transient geometry.
Billboards follow other geometry in each list. Concurrent updater
submissions are serialized, with no guaranteed order across workers.

Geometry shares a dynamic mesh per 128 quads or triangles per list.
Batches reuse capacity and skip unchanged vertex uploads. Text uses
reusable glyph instances. The host owns the drawing and mesh lifetimes.
The `runtime-drawing` integration test checks pixels before and after
clearing a retained layer and stopping transient submissions.
