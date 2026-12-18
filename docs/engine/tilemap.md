# Tile layers and grid projections

Place a **Grid** on a parent entity. Add a **Tile Layer** to each child you
want to paint. Select a Sprite Studio tileset on each layer. Move, rotate or
scale the Grid to transform the map as a unit. The child transforms can offset
individual layers. Use regular Sprite Renderers for actors and props that move
freely between cells.

The Grid's **Origin** is the lower left of the bounding box of cell `(0, 0)`
in each child's local coordinates. **Cell Size** sets positive width and
height. **Spacing** adds a nonnegative gap to each axis. The sum of size and
spacing is the grid pitch. A click in a gap misses the map. Both logical axes
accept integer coordinates from −1,048,575 through 1,048,575.

Each palette entry keeps its native size in pixels divided by pixels per unit.
For example, a 32 × 16 tile at 16 pixels per unit fills a 2 × 1 cell. Position
the pivot at the cell center plus the tile offset, measured in source pixels
right and down. Flips apply around that pivot before rotation in clockwise
quarter turns. The drawn pixels can extend past the cell boundary.

Use **Sorting Layer**, **Layer Name** and **Order** to interleave layers
with sprites. Orthogonal layers draw higher rows last. For other projections,
tiles closer to the bottom of the layer draw last. Ties draw left to right.
**Visible** controls rendering in Stage and
Play. **Locked** protects against painting in Stage. Game code can still
query and update a locked or hidden layer.

## Choosing a projection

Keep the default **orthogonal** projection for a rectangular grid. Changing
the projection moves cell centers and reshapes their picking outlines. The
artwork stays upright, so a standing character or tree can extend above its
diamond or hexagonal footprint. Existing cell addresses stay the same.

In the table, `x` and `y` are integer cell addresses. Each formula gives a
center offset from the center of cell `(0,0)` in grid pitches. The function
`odd(n)` is 1 for odd addresses, including −1, and 0 for even addresses.
An empty orientation chooses the first option shown for that projection.

| Projection | Orientation | Horizontal offset | Vertical offset |
| --- | --- | --- | --- |
| `orthogonal` | leave empty | `x` | `y` |
| `isometric` | `right` | `(x+y)/2` | `(y-x)/2` |
| `isometric` | `left` | `-(x+y)/2` | `(y-x)/2` |
| `diamond` | `right` | `(x-y)/2` | `(x+y)/2` |
| `diamond` | `left` | `(y-x)/2` | `(x+y)/2` |
| `staggered` | `rows` | `x+odd(y)/2` | `y/2` |
| `staggered` | `columns` | `x/2` | `y+odd(x)/2` |
| `hexagonal` | `pointy` | `x+odd(y)/2` | `3y/4` |
| `hexagonal` | `flat` | `3x/4` | `y+odd(x)/2` |

For example, use cell size `(4,2)`, spacing `(2,2)` and origin `(-2,-1)`.
Cell `(-1,3)` has local center `(6,8)` on a right-facing isometric grid
and `(-3,9)` on a pointy hexagonal grid. A shared edge belongs to the
higher logical row, then to the higher column.

Use `GridEntityData.Center` and `Corners` for layer-local geometry.
`WorldCenter` and `WorldCorners` take the layer's world matrix. Use
`Cell(point).Valid()` to reject gaps. `Neighbors` returns the four or six
edge-sharing addresses. `NeighborOffsets` labels absolute addresses by compass
direction in the local plane and includes corner contacts for four-sided
cells. These methods also work for unoccupied cells.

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

`game.tile` returns world-space origin, center and corners plus neighboring
addresses even for an empty cell.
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
pass a sparse map to `Layer.SetCells` once. Each cell must carry its map
coordinates. An empty tile ID deletes that cell. Invalid changes reject the
whole operation. `Layer.ReplaceCells` accepts a complete replacement map.

Enable **Stream** on a Tile Layer to load its render batches on demand.
`Layer.Navigation` returns the tile's navigation tag, cost, blocked flag
and an occupancy result. Reading an unloaded cell or its navigation data
keeps that chunk unloaded. `Layer.Summary` provides settings without the
serialized cell list and includes each chunk's local bounds, occupied count
and residency. Use `Layer.Stats` or `game.tiles` to measure loading and
rebuilds. See [Streaming tile layers](../editor/tile_streaming.md) for
the storage policy, large region limits and benchmark.

The Stage stores occupied cells as a JSON array sorted by row and column.
Empty cells take no space. Each 32 × 32 chunk batches compatible quads into
a disposable mesh. Palettes that can overlap along both axes use row strips
inside each chunk to preserve the same order across boundaries. Each camera
culls meshes using their transformed artwork bounds. Painting rebuilds the
affected batches while unchanged batches retain their GPU resources.
