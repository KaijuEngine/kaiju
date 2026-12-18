# Query shapes and trace sprites

A [Shape 2D](shape2d.md) on a Stage entity is enough for a hotspot. It can share
an entity with a sprite or stand alone. Use a [Body 2D](physics2d.md) on the
same entity for physical contact or trigger events. For a painted map, add a
[Tile Collider](../editor/tile_collision.md) to its Tile Layer instead.

## Test a region

Try this in an empty Stage. Points are local offsets from the shape's center.
The parent transform applies to the smaller region.

```lua
local m=kaiju.stage
local s=m.current()
local sign=s:create("shape2d",{name="Sign",position=vec3(3,1,0),
    fields={Size={4,2}}})
local pin=s:create("shape2d",{name="Pin",parent=sign.id,
    rotation=vec3(0,0,30),scale=vec3(1.5,1,1),
    fields={Kind="polygon",Priority=5,Points={{-1,-.5},{1,-.5},{0,.75}}}})
local q=m.query2d{point={3,1}}
assert(q.count==2 and q.hits[1].id==pin.id)
assert(m.query2d{min={1,0},max={5,2}}.count==2)
assert(m.query2d{from={-1,1},to={6,1}}.count==2)
```

Use one query at a time. Coordinates are world XY. A point can include
`tolerance` in shape-local units for thin lines. Box queries use opposite corners. Segment queries
use distinct endpoints. Each hit includes `id`, `point`, `local`, `priority`
and `distance`. Access local coordinates with `hit["local"]` in Lua.
Results sort by descending priority then entity ID. Pick the minimum distance
explicitly if the nearest intersection matters.

## Trace a sprite

With a sprite named Traveler selected as the target, inspect the outline
before applying it. The threshold is an alpha byte from 1 through 255.
Tolerance controls simplification in source pixels. Only the largest outer
outline becomes a polygon. Check `islands` and `holes` for details the
polygon leaves out.

```lua
local trace=kaiju.stage.trace_shape{id="Traveler",threshold=128,tolerance=1}
assert(trace.islands==1 and trace.holes==0)
local traveler=kaiju.stage.current():get("Traveler")
trace.fields.Priority=10
traveler.components={shape2d=trace.fields}
```

Tracing reads the sprite. Assigning the returned fields edits the Stage.
Save separately. The polygon remains editable when the image changes.

## Verify in Play

Use `kaiju.game.query2d` with the same parameters to test active entities,
or pass `{pointer=true}` to project the current pointer through the game
camera. A query reports hits. Game code chooses how to respond. For simulated
bodies inspect `game.physics2d{}`, `game.body2d{id="Hero"}` and
`game.ray2d{from={0,4},to={0,-4},mask=1}`. For merged outlines inspect
`game.tiles{id="Ground"}.tileCollider`. Use [tile automation](automation_tiles.md)
to paint a layer. A sprite document's `tileShapes` table maps names to shapes
in normalized cell coordinates. Set a tile's `collision` to a name, to
`solid` for the whole cell or to an empty string for no collision.
