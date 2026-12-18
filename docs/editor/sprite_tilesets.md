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

## Data for game components

**Collision** stores an optional project-defined shape key. It does not generate a collider. Use **Metadata** to record text properties such as `surface` and `stone`. Click **New**, enter the key and value, then click **Set**. Use **Previous** and **Next** to browse keys in alphabetical order. **Remove** deletes the current key.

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
