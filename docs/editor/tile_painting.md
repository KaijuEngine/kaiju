# Paint tiles in Stage

Use **Paint Tiles** to edit one layer at a time. The palette temporarily occupies the Stage Content shelf. Ordinary sprites can share the scene and move freely between the tiled layers.

## Set up a map

1. Save a [tileset in Sprite Studio](sprite_tilesets.md). For a 16 × 16 pixel tile at 16 pixels per unit, start with a cell size of 1 × 1.
2. Create an empty Stage entity and choose **Details → Add component → Grid**. **Origin** sets the lower-left corner of cell (0, 0) in layer-local units. X increases to the right and Y increases upward.
3. Create a second entity and drag it onto the grid in the Hierarchy. Give the child an identity local transform. Choose **Add component → Tile Layer** and assign the saved sprite document to **Tileset**.
4. Add more children for additional layers. Set **Sorting Layer** and **Order** to place them relative to sprites. Turn off **Visible** to hide a layer or turn on **Locked** to protect painted cells. Moving the Grid moves all its children.
5. Select one visible, unlocked layer, switch the viewport to **2D** and choose **Paint Tiles** in Details. If the palette does not appear, check the message below the button. The layer needs an unlocked, visible Grid as its direct parent and at least one tile in its tileset.

## Paint and inspect

Choose a thumbnail. Hover in the viewport to preview the stamp and inspect the cell coordinates, tile and orientation. Pan and zoom as usual. Drag with the left mouse button and release inside the viewport to commit one undoable stroke. Leaving the viewport mid-stroke cancels it. **Escape** cancels any unfinished stroke and restores the previous Stage tools and Content shelf. Save Stage to keep committed changes.

| Tool | Shortcut | Use |
| --- | --- | --- |
| Brush | B | Paint through the cells crossed by a click or drag. Shift-click more thumbnails to build a horizontal stamp. |
| Erase | E | Clear cells along a stroke. |
| Pick | I | Click a painted cell to load its tile and orientation into the brush. |
| Rect | | Choose a single tile and drag between opposite corners to paint a solid rectangle. |
| Select | | Drag between opposite corners of a region. The amber outline includes both endpoints. |
| Fill | F | Choose one tile, select a rectangle, then click a seed inside it. Only matching connected cells within the selection change. Empty cells can also be filled. |
| Move | | Click the new lower-left corner for the selection. Empty areas in the stamp leave destination tiles alone. |
| Duplicate | Ctrl+D | Place a copy and leave the source in place. |
| Copy | Ctrl+C | Store the selected cells as a reusable stamp. |
| Paste | Ctrl+V | Click to place the copied stamp on a layer using the same tileset. Switch to Brush to paint with it. |
| Rotate | R | Turn the stamp 90° clockwise about its anchor. |
| Flip X, Flip Y | X, Y | Mirror around the anchor before rotation. Every affected tile must allow its final orientation. |

To create a two-dimensional stamp, use **Select → Copy → Paste**. For example, select a cluster of flowers, copy it, then place several rotated copies around the map. Each click has its own undo entry.

## Edit the source

Choose **Edit tile** to open the selected entry in [Sprite Studio](sprite_studio.md). With a multi-tile stamp this opens the first tile. Save changes there, then use **Return** to restore the Stage selection, camera, brush and palette. A removed tile or newly prohibited orientation can prevent restoring that brush. Run **File → Validate authoring** after changing tile definitions.

For scripted editing, see the [two-layer sample](../../src/integration_testing/testdata/scene2d/tiles.lua). It uses the same brush operations and saves the map together with an independently positioned sprite.
