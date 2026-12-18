# Sprite atlases

Pack regions that share a filter and display scale onto one texture page. Stage, UI and tile layers use the generated sprite through their existing sprite and region fields. Existing references to source sprites continue to use their original textures. Assign the packed sprite where the page should be shared.

## Pack in Content

1. Save the source sprites in Sprite Studio. In **Content**, select one or more sprites or expand them to select individual regions.
2. Right-click a selected entry and choose **Pack into sprite atlas…**. Enter a project path such as `Content/Panels.atlas`. Choose an existing atlas to append the selection.
3. Enter the page size, padding and extrusion in pixels. The default `1024 1 1` gives each region one copied edge pixel and one transparent pixel on every side.
4. Review the output path and region counts, then choose **Pack**. Sprite Studio opens the packed sprite. Choose it from Content to place its regions in Stage.
5. After changing a source image, right-click the `.atlas` and choose **Edit and repack atlas…**. Change the settings or keep them to refresh the image. Validation reports stale, missing or invalid sources.

| File | What to edit |
| --- | --- |
| `Panels.atlas` | Content definition with page settings, source-to-output mapping and last imported values. Use the repack command or automation. |
| `Panels.sprite` | Ordinary Sprite Studio document. Adjust pivots, names, borders and pixels per unit, or add animations or tiles. |
| `Panels.png` | Generated image. Change its sampler under Content's texture settings. Edit source images to change pixels. |

Check all three files and their Content manifests into version control. New output names must be unused. Subsequent repacks find the source and output assets by ID even after renaming or moving them through Content.

### Page settings

A definition owns one square page, from 1 to 4096 pixels per side. Padding and extrusion each accept 0 to 256 pixels per side, with room left for the image. A 32 × 16 slice with one pixel of each needs a 36 × 20 slot. An overflow leaves the previous files unchanged. Increase the size or split the selection across definitions.

- **Extrusion** repeats edge pixels and corners into the margin. Use at least one pixel for bilinear filtering at the original scale. Heavy minification may need larger margins.
- **Padding** leaves transparent pixels beyond the extruded edge. Neither margin changes the visible rectangle, trim, logical size, pivot or nine-slice insets.
- The first selected sprite supplies the initial pixels per unit. Its texture's effective Linear or Nearest filter becomes the page override. With no source filter the new PNG inherits its destination folder setting. Repacking respects subsequent changes to the output filter and scale. Use separate pages for incompatible sampling requirements.

## Identity and incremental updates

Each `inputs` record in the version 1 definition stores a source `ContentID`, a local region `id` and a `baseline` region. Use `definition.sprite` and `baseline.id` for the packed reference. Different source documents can reuse the same local ID. The packer keeps the output IDs when coordinates change. It copies visible slices without rotating, scaling or compositing layers.

The packer reserves existing slots where possible. If fragmentation prevents a fit, it retries with a deterministic fresh layout. Unchanged slots reuse pixels from the previous page. A metadata-only edit can update the sprite without rewriting the PNG. A no-op leaves all files untouched.

Changes to source pivots, names and borders flow through unless the corresponding output field has been edited in Sprite Studio. To change slice geometry, edit the source sprite and repack. Replacing the generated PNG, moving packed rectangles by hand or changing the generated region set prevents repacking until the expected outputs are restored.

The saved input list identifies regions individually. Add newly sliced regions explicitly. To remove regions, pass the desired complete input list to automation, review `removed` and check **Find references** on the output regions. Broken local references such as a clip that needs a removed region must be repaired first. Release packaging follows the generated sprite to the packed PNG. Original sheets are only needed in the archive if otherwise referenced.

## Automation

The first call below previews without writing. Use an existing source sprite path in the project.

```lua
local request = {
  path = "Content/Panels.atlas",
  inputs = {"Content/Buttons.sprite", "Content/Frames.sprite"},
  pageSize = 1024, padding = 1, extrusion = 2
}
local review = kaiju.atlas.preview(request)
for _, input in ipairs(review.definition.inputs) do
  print(input.ContentID, input.id, review.definition.sprite, input.baseline.id)
end
```

Pass a sprite path or Content ID to include all current regions, or append `#region=local-id` to choose one. A preview with only `path` reads the saved definition. It returns `spritePath`, `texturePath`, `definition`, `filter`, `changed`, `moved`, `reused` and `revision`.

For a reviewed save, pass the same request with the returned revision and save permission. The writer checks the inputs and output edits again before replacing files.

```lua
local request = {path = "Content/Panels.atlas"}
local review = kaiju.atlas.preview(request)
if review.changed then
  request.revision = review.revision
  kaiju.atlas.pack(request)
end
```

For removals, include `confirmRemoved=true` after reviewing the affected IDs. Keep the pack operation separate from other mutations. See [automation](automation.md) and [2D asset identity](2d_assets.md).
