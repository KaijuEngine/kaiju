# Rectangular tile layers

Place a **Grid** on a parent entity. Add a **Tile Layer** to each child you
want to paint. Select a Sprite Studio tileset on each layer. Move, rotate or
scale the Grid to transform the map as a unit. The child transforms can offset
individual layers. Use regular Sprite Renderers for actors and props that move
freely between cells.

The Grid's **Origin** is the lower left of cell `(0, 0)` in each child's
local coordinates. **Cell Size** sets positive width and height in local units.
Columns increase to the right and rows increase upward. A point on a boundary
belongs to the cell above or to the right. Both axes accept integer coordinates
from −1,048,575 through 1,048,575.

Each palette entry keeps its native size in pixels divided by pixels per unit.
For example, a 32 × 16 tile at 16 pixels per unit fills a 2 × 1 cell. Position
the pivot at the cell center plus the tile offset, measured in source pixels
right and down. Flips apply around that pivot before rotation in clockwise
quarter turns. The drawn pixels can extend past the cell boundary.

Use **Sorting Layer**, **Layer Name** and **Order** to interleave layers
with sprites. Within a layer, the higher row draws last. At equal row,
the higher column draws last. **Visible** controls rendering in Stage and
Play. **Locked** protects against painting in Stage. Game code can still
query and update a locked or hidden layer.

## Inspect a running map

In the [game driver](automation_mcp.md), use a layer's entity ID or unique name.
The same coordinates work in the editor's `stage.tile` and `stage.tiles`.

```lua
local layer = kaiju.game.tiles{id="Ground"}
local hit = kaiju.game.tile{id="Ground", x=-1, y=0}
if hit.occupied then
    return {id=hit.cell.tile, tile=hit.tile, center=hit.center}
end
return {count=layer.count, chunks=layer.chunks, empty=hit.origin}
```

`game.tile` returns a world-space origin and center even for an empty cell.
An occupied cell also includes the stable tile ID, optional rotation in
degrees, flip flags and the referenced palette entry. `game.tiles` returns
the grid ID, cell size, local grid origin, sorting, visibility, lock state,
tile count, occupied local bounds and a list of chunks. Each chunk includes
its coordinates, cell count and world-space bounds of its drawn geometry.

## Runtime edits

Read the layer after Stage components initialize. Pass the child entity's
world matrix when picking, so transforms on both the Grid and layer apply.
This example erases one occupied cell under a world-space ray.

```go
package gameplay

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/geometry"
    grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

func EraseAt(e *engine.Entity, ray geometry.Ray) error {
    layer := grid.LayerFor(e)
    if layer == nil {
        return nil
    }
    p, hit := layer.Grid().RayCell(e.Transform.WorldMatrix(), ray)
    if !hit {
        return nil
    }
    return layer.Erase(p)
}
```

`Layer.Cell` returns the cell and an occupancy flag. `Layer.Cells` returns
a copy of the sparse map. `SetCell` validates the tile ID and transforms
against the palette. Runtime edits stay in memory. For a group of changes,
edit a copy, encode it with `Cells.Encode`, set `Cells` on a copy of
`Layer.Settings()`, then call `Layer.Refresh` once.

The Stage stores occupied cells as a JSON array sorted by row and column.
Empty cells take no space. Each 32 × 32 chunk batches compatible quads into
a disposable mesh. Palettes that can overlap along both axes use row strips
inside each chunk to preserve the same order across boundaries. Each camera
culls meshes using their transformed artwork bounds. Painting rebuilds the
affected batches while unchanged batches retain their GPU resources.
