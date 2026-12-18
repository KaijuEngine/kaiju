# Paint and inspect tile layers with Lua

Use the same `kaiju.stage` operations in headless scripts and in an attached editor. Start with a saved [Sprite Studio tileset](../editor/sprite_tilesets.md). The layer references the `.sprite` Content ID. Each occupied cell stores the local tile ID, a clockwise rotation and two flip flags. Display names and palette positions can change without redirecting the cell.

## Create a grid and paint a path

This example expects a saved `Content/Terrain.sprite` with at least one tile. Use a fresh Stage. The example keeps its edits in memory unless you add a save call.

```lua
local s = kaiju.stage.current()
local asset = kaiju.sprite.open{id="Content/Terrain.sprite"}
local tile = asset.document.tiles[1]
local grid = s:create("grid", {
    name="Map",
    fields={CellSize={1,1}, Origin={-0.5,-0.5}}
})
local layer = s:create("tileLayer", {
    name="Ground", parent=grid.id,
    fields={Tileset=asset.id, SortingLayer=-1, Order=0}
})

local stroke = {
    id=layer.id, tile=tile.id,
    path={{x=-3,y=1}, {x=3,y=1}, {x=3,y=4}}
}
local preview = kaiju.stage.preview_tiles(stroke)
assert(preview.changed == 10 and preview.count == 10)
assert(kaiju.stage.tiles{id=layer.id}.count == 0)
local applied = kaiju.stage.paint_tiles(stroke)
assert(applied.changed == preview.changed)
return kaiju.stage.tile{id=layer.id, x=-1, y=1}
```

When ready to persist a new Stage, add `s:save("Map")` before the return and run with save permission. A headless run needs `--allow-save`. Save the sprite and edit the Stage in separate requests. A successful script groups its changes into one history entry. If a script fails, the batch discards its pending edits. Call `kaiju.history.undo()` and `kaiju.history.redo()` separately in a persistent session. See [Lua automation](automation.md) for session and save behavior.

A tile layer requires a direct Grid parent. `CellSize` gives positive width and height in layer-local world units. `Origin` marks the lower-left corner of cell (0, 0). Positive X goes right and positive Y goes up. Moving, rotating or scaling the grid or layer transforms the cells with it. Tile image size comes from the sprite's pixels per unit. Adjust `SortingLayer`, `LayerName` and `Order` for placement relative to other layers and sprites.

## Inspect a layer or cell

Use the layer entity ID or a unique name as `id`. All coordinates are integers between −1,048,575 and 1,048,575 inclusive.

| Read operation | Result |
| --- | --- |
| `kaiju.stage.tiles{id="Ground"}` | Layer and grid IDs, tileset Content ID, occupied `count`, local `cellSize` and `origin`, sorting fields, `visible` and effective `locked`. Nonempty layers include `localMin` and `localMax` for the drawn tile bounds. |
| `kaiju.stage.tile{id="Ground",x=-1,y=1}` | `occupied`, cell coordinates, 32 × 32 chunk coordinates and world-space `origin` and `center`. Occupied positions also return the stored `cell` and its `tile` definition, including any metadata and collision key. |
| `kaiju.stage.copy_tiles{id="Ground",from={x=-1,y=1},to={x=2,y=2}}` | A list of occupied cells with offsets relative to the selection's lower-left corner. An empty selection returns an empty list. Copying leaves the layer unchanged. |
| `kaiju.stage.preview_tiles(stroke)` | How many cells would change and the resulting occupied count. The same checks apply as for painting. |

Cell and chunk indices use floor division. For example, cells −1 through −32 on the X axis are all in chunk −1. Cell centers describe grid locations. An offset or oversized sprite can extend beyond its own cell.

## Choose a painting tool

Pass the request to `kaiju.stage.preview_tiles` to check it, then to `kaiju.stage.paint_tiles` to apply. Both return `id`, `changed` and `count`. A repeated write to one cell counts once if the final value changed. Painting an identical value reports zero changes.

| `tool` | Required inputs and behavior |
| --- | --- |
| `brush` (default) | A `tile` ID or a `stamp`, and either `x`, `y` or a `path` of points. The brush fills gaps between consecutive samples. |
| `erase` | A single point or `path`. Clears each crossed cell. Omit tile, stamp and transform fields. |
| `rectangle` | Inclusive `from` and `to` corners plus one tile. Fills the entire selection. |
| `fill` | Inclusive `from` and `to`, a seed `x`, `y` inside that rectangle and one tile. Replaces the four-connected area matching the seed's tile ID, including empty space for an empty seed. |
| `move` or `duplicate` | Inclusive `from` and `to`, and destination `x`, `y`. Uses occupied source cells as a stamp. Move clears the source before writing the destination, so overlapping moves preserve the copied cells. |
| `paste` | A `stamp` and a destination `x`, `y`. Only occupied entries overwrite destination cells. |

Either corner order works. Each selection covers at most 262,144 cells. A stroke is limited to 262,144 attempted writes, counting repeated positions and each stamp entry. Hidden layers and locked grids or layers reject painting. Change layer fields with `s:get("Ground"):set{fields={Visible=true,Locked=false}}`. Edit cells through `paint_tiles`. The serialized `Cells` field is reserved for the editor.

## Transform a stamp

A stamp entry needs integer offsets `x`, `y` and a local `tile` ID. It may include `rotation`, `flipX` and `flipY`. A stroke can also transform the whole stamp. Flips apply before clockwise rotation around the anchor. Use 0, 90, 180 or 270 degrees. Every tile must allow its resulting orientation. The entire stroke fails if a cell has an unsupported transform, a duplicate stamp coordinate or a missing tile.

```lua
local k = kaiju.stage
local cells = k.copy_tiles{
    id="Ground", from={x=-3,y=1}, to={x=-1,y=1}
}
if #cells == 0 then return {changed=0} end
local paste = {id="Ground", tool="paste", stamp=cells, x=5, y=4}
local preview = k.preview_tiles(paste)
if preview.changed > 0 then return k.paint_tiles(paste) end
return preview
```

This second example assumes the first Stage has been saved or remains open in the same editor. If every selected tile allows rotation, adding `rotation=90` to the paste request turns the horizontal row into a column extending down from (5, 4).
