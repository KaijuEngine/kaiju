# Tilesets in Sprite Studio

A tileset is a palette inside a `.sprite` document. Each tile points to a region by ID. Multiple tiles can use the same art with different placement or metadata. The palette stores the source definitions, while painted cells belong to Stage layers.

## Build a palette

1. Open a sheet in [Sprite Studio](sprite_studio.md). Slice the texture using **Grid**, **Auto** or **Draw** and apply the preview.
2. Choose **Tileset**. Click **+ All unused** to add one tile per unassigned region. Repeating the command after adding regions preserves existing tiles. Use **+ Selected** to make an additional tile from the selected region.
3. Select a thumbnail in the palette beneath the canvas. **Previous** and **Next** move between pages. The list on the left contains source regions. To give a tile different art, choose a region there and click **Use selection**. Its ID, name, pivot and offset stay intact.
4. Give the tile a descriptive **Name**. Press Enter after changing text or numeric fields. Click a transform under **Allowed transforms** to enable or disable it for painted cells. Use the buttons beside **Preview** to try those transforms without editing cells.
5. Save. In Stage assign the sprite document to a tile layer's **Tileset**, then choose **Paint Tiles**. Editing a palette entry from Stage opens that specific tile in Sprite Studio. Save before returning to see the new art.

Click the highlighted **Tileset** button again to return to the ordinary sheet controls. **Undo** and **Redo** include bulk additions and tile edits. Removing a tile can leave a painted layer with a missing ID. Run **File → Validate authoring** after removing tiles or narrowing transform permissions.

## Placement and transforms

The preview shows a reference cell the size of the untrimmed region. The cyan outline marks the cell and the amber cross marks the tile pivot. Stage uses the actual grid spacing and the sprite document's pixels per unit.

* **Pivot X / Y** selects the point in untrimmed source pixels. New tiles copy the region pivot. **Use region pivot** copies it again after a region edit.
* **Offset X / Y** moves that point from the cell center in source pixels. Positive X moves right and positive Y moves down. For example, a tile with a bottom-center pivot and zero offset rests on the center of the cell.
* **Flip X** and **Flip Y** mirror the local image about its pivot. Rotation then turns it clockwise in 90° steps. The offset remains fixed.

## Animated tiles

Create a frame clip in **Animate**, then return to **Tileset → Properties**. Use the arrows beside **Clip** to choose an animation or **Static**. The canvas plays the chosen clip. The palette thumbnail keeps the original region so the tile stays recognizable while painting.

The clip supplies the region for each frame. The tile keeps its pivot, offset, transforms, terrain and metadata throughout playback. A layer samples each clip once per simulation tick and updates only resident batches whose frame changed. Tiles sharing a clip stay in sync as chunks load and unload. Hiding the layer pauses its clock. The layer uses the clip's timing, loops and ping-pong settings. It does not dispatch frame events or create attachments for individual cells.

## Terrain rules

Use the **Terrain** tab for tiles that should adapt when their neighbors change. Each tile describes one possible result. Give all variants the same terrain name, such as `grass`. Keep one variant without conditions as a fallback if every layout should work.

1. Select a tile and type the **Terrain** name. Press Enter to apply. Clearing the name removes this tile's conditions and weight.
2. Click a direction in **Neighbor conditions**. Use **Same**, **Empty**, **Other** or **Any**, or enter an exact terrain name or predicate in **Require**. Directions are relative to the projected grid. For example, an edge can require **N** to be empty. A corner can require both **N** and **E** to be empty. A transition can require **E** to be `water`.
3. Choose **Use rule** to make a sample layout from the conditions. Click a direction and change **Preview** to test a specific neighbor. Use a name, `same`, `occupied` or leave the field empty. **Clear layout** tests an isolated tile. The canvas shows the winning variant. **Missing rule** leaves the selected tile visible and explains the unmatched layout in the status bar.
4. Change **Weight** to adjust the relative frequency of equally specific results. For example, weights 3 and 1 give the first variant a 75% chance. **Seed** changes only the sample. The preview uses cell (0, 0) and all eight directions. Use the [Stage brush preview](../engine/automation_tiles.md) to check an actual cell and projection.
5. Save the palette. In Stage use the terrain brush to place a terrain or erase it. The brush recalculates the entire stroke and its immediate neighbors across chunk boundaries. If any occupied terrain lacks a match, fix the rule or add a fallback before applying. A regular brush places the exact tile you choose.

| Condition | Neighbor required |
| --- | --- |
| **Any** or blank | No restriction |
| `same` | The center tile's terrain |
| `other` | Another named terrain |
| `empty` | No tile |
| `occupied` | Any tile, including one without a terrain |
| `different` | Anything except the center terrain, including empty space |
| A terrain name | That specific terrain |

All specified conditions must match. The tile with the most conditions wins. Ties use the weight, stable tile IDs, terrain name, cell coordinates and seed. Reordering the palette or reversing a stroke preserves the result. A pointy hex grid omits N and S. A flat hex grid omits E and W. Rules that require a missing direction cannot match on that grid.

## Data for game components

Use **Collision** to [define reusable shapes and paint collision layers](tile_collision.md). **Properties** shows the assigned key. A layer without a Tile Collider can also use this field for project-defined collision metadata.

Use **Metadata** to record text properties such as `surface` and `stone`. Click **New**, enter the key and value, then click **Set**. Use **Previous** and **Next** to browse keys in alphabetical order. **Remove** deletes the current key.

## Reslicing and reimport

A grid reslice preserves a matching logical rectangle even if its transparent padding changes. The preview lists how many tiles would change. If any tile would lose its source region, cancel the preview and reassign or remove that tile first. Review affected tiles after reimporting packed artwork. If an exported frame disappears, its old region remains available for references and the import preview marks the affected tile for review.

## Automation

Read the current document and revision, then submit the complete updated tile list with save permission. Retain the existing IDs. This example adds one tile to a saved sprite.

```lua
local asset = kaiju.sprite.open{id="Content/Terrain.sprite"}
local region = asset.document.regions[1]
local tiles = asset.document.tiles or {}
table.insert(tiles, {
    id="ledge", name="Stone ledge", region=region.id,
    pivot=region.pivot, offset={0,0},
    allowRotate=true, allowFlipX=true, allowFlipY=false,
    collision="ledge", metadata={surface="stone"}
})
kaiju.sprite.save{id=asset.id, revision=asset.revision, tiles=tiles}
```

Run the example once for a new ID. A duplicate tile ID or missing region fails validation. Omitting `tiles` keeps the palette. Clearing it requires `tiles={}` and `confirmRemoved=true`. A slice preview returns affected tiles in `preview.tileChanges`, with `removed=true` when the region would disappear.

Optional fields on a tile include `clip` (a clip ID from the same document), `terrain`, `neighbors` and `weight`. For example, `terrain="grass", neighbors={N="same", E="water"}, weight=3` describes a shoreline variant. Omit unrestricted directions. A missing or zero weight defaults to 1. The maximum weight is 1,000,000. Terrain names are case-sensitive and cannot use a predicate from the table.

Use `kaiju.sprite.terrain` to test the saved palette without a Stage or write permission. The result includes `matched`, the chosen `tile` ID and the tied `candidates`. A missing match returns `matched=false` and a diagnostic `message`.

```lua
return kaiju.sprite.terrain{
    id="Content/Terrain.sprite", terrain="grass",
    neighbors={N="same", E="water"}, x=-1, y=3, seed=7
}
```
