# Tile collision

A **Tile Collider** turns a Tile Layer into one static 2D body. Add it to a visible layer to derive boundaries from the painted artwork. Use a separate layer when the solid areas and the artwork need independent edits.

## Define the shapes

1. In **Sprite Studio → Tileset**, select a tile and open **Collision**.
2. Choose **Full cell** to follow the grid footprint or **None** for a passable tile. The reserved key `solid` follows the projected cell, including diamonds and hexagons.
3. For a custom outline, enter a **Shape key** such as `ledge`. Click **Kind** to cycle through rectangle, circle, capsule, polygon, edge and chain. Changing kind resets the dimensions.
4. Enter the geometry and click **Apply shape**. A green line shows the assigned outline. Use **Preview** to check the tile's permitted flips and turns.
5. Select another tile and use the **Use shape** arrows to assign a saved definition. Editing a shared key changes every tile that uses it. Enter a new key before applying to make a copy. **None** detaches one tile. **Delete** removes a definition only when no other tile uses it.
6. Save the sprite document. The tile key and shape definitions live together in the `.sprite` file.

A custom shape uses cell coordinates with the origin in the center. X increases rightward and Y increases upward. Keep the outline within −0.5 to 0.5 on each axis. Width and height are full dimensions. A rectangle centered at (0, −0.25) with size (1, 0.5) fills the lower half. Capsule height includes both caps. For polygon, edge and chain, enter a JSON array of XY pairs relative to **Center**. A slope could use `[[-0.5,-0.5],[0.5,-0.5],[0.5,0.5]]`. Leave off the repeated closing vertex.

Custom outlines flip before rotating clockwise about the cell center. The grid scales them into the cell's bounding rectangle. Artwork offsets, animation and sprite pivots leave physics unchanged. Use **Full cell** for seamless projected terrain. Arbitrarily overlapping custom polygons on neighboring projected cells can retain crossing edges.

## Paint a collision layer

1. [Set up a Grid and Tile Layer](tile_painting.md). For independent collision, create another Tile Layer beneath the same Grid and assign a tileset with shapes.
2. On the chosen layer, use **Details → Add component → Tile Collider**. Enable **Collision Only** to hide artwork in Stage, camera previews and Play. Keep the Tile Layer visible and unlocked while painting.
3. Enter **2D → Paint Tiles**. The usual brushes, selection, erase, undo and redo work here. Green outlines show committed boundaries. The collision-only brush previews the shape in cyan. Hover over a painted cell to see its shape key.
4. Check the outline, edge and hole counts. An unassigned tile contributes no geometry. A missing shape key on a used tile blocks the edit. Return to Sprite Studio to assign an existing shape or define the missing key.
5. Save Stage. In Play, **Layer** and **Mask** filter interactions independently of draw order. Choose **Trigger** for overlap events or **One Way** for a platform that can be crossed from below. Each layer shares these settings. Use another layer for different behavior. A Tile Collider provides its own static body.

## Inspect the result

When editing with automation, supply `tileShapes` and the tiles' `collision` keys to `sprite.save`. Add `components={tileCollider={CollisionOnly=true}}` to a `tileLayer` entity. Use `stage.paint_tiles` to edit the cells as usual.

In a running game, inspect a layer by entity ID or name.

```lua
local map = kaiju.game.tiles{id="Ground"}
local collider = map.tileCollider
if collider then
    return {cells=collider.cells, chunks=collider.chunks, rebuilt=collider.rebuilt,
        outlines=collider.contours, holes=collider.holes, edges=collider.edges,
        collisionOnly=collider.collisionOnly}
end
```

A filled rectangle of adjoining solid cells has one outline and four edges, even across chunk seams. The engine cancels matching reverse edges and overlapping horizontal or vertical sides, simplifies straight runs and joins unambiguous open chains. Clockwise inner boundaries preserve holes. Gaps in grid spacing leave separate boundaries.

Collision stays active outside the camera, including on streamed layers. A cell edit rebuilds the changed 32 × 32 chunks and stitches their boundaries together with the cached boundaries of unchanged chunks. The `rebuilt` counter accumulates regenerated or removed chunks. Replacing the body's contours still depends on the total exposed boundary size. Source cells and reusable shapes remain available for later edits.
