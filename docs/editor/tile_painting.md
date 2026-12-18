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

## Advanced brushes

Choose **More** in the palette. **Back** returns to the usual controls without changing the active brush. The status line shows the current tool. Pick a tile or make a stamp before choosing a tool.

| Tool | Gesture |
| --- | --- |
| Line | Drag between two endpoints to stamp along the line in grid coordinates. |
| Ellipse | Drag opposite corners of a box to fill an ellipse with one tile. |
| Connected | Click an occupied cell to select matching tiles that share an edge. Copy, Move, Duplicate and Replace respect holes in the selection. |
| Replace | Select a region, choose a tile, then click a cell inside the selection. All occurrences of that cell's tile change, including disconnected ones. |
| Pattern | Drag a box to repeat the current stamp. Empty places in the stamp leave earlier artwork intact. |
| Scatter | Drag a box to distribute tiles from the stamp. Choose seed and density under **Presets**. Adjacent strokes with the same seed agree at their boundaries. |
| Terrain and Trim | Select a [terrain tile](sprite_tilesets.md), then paint or remove cells. The preview includes affected neighbors. A missing rule blocks the entire stroke and identifies the affected coordinate. |
| Clear | Drag a rectangle to remove occupied cells in one undoable edit. |
| Entity | Paint individually editable Sprite Renderer children from the stamp. Choose a template under **Presets** to place one instance per visited cell instead. |
| Convert | Click one occupied cell to replace it with a Sprite Renderer child, including its pivot, offset, orientation, clip and sorting settings. |
| Chunks and Solo | Inspect [streaming boundaries and navigation](tile_streaming.md) or isolate this layer. Leaving the tool restores the other layers. |

Entities inherit the layer's transform. Select the new object in the hierarchy after leaving Paint Tiles to move it freely or attach components. Moving a painted entity does not change any cells. A single brush stroke can place up to 1,024 entities.

## Save a brush

Choose **Presets**, enter a name and click **Save**. Saving under the same name updates that brush. Choose the name in the list and click **Load** to restore the stamp, tool, orientation, seed, density and entity source. **Delete** removes the selected preset. Each tileset has its own list in the project's local `.kaiju/tile-brushes.json`. Presets stay out of the game archive.

## Edit the source

Choose **Edit tile** to open the selected entry in [Sprite Studio](sprite_studio.md). With a multi-tile stamp this opens the first tile. Save changes there, then use **Return** to restore the Stage selection, camera, brush and palette. A removed tile or newly prohibited orientation can prevent restoring that brush. Run **File → Validate authoring** after changing tile definitions.

For scripted editing, see the [two-layer sample](../../src/integration_testing/testdata/scene2d/tiles.lua). It uses the same brush operations and saves the map together with an independently positioned sprite.
