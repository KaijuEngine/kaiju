# Sprite borders

A nine-slice frame keeps its corner artwork intact while the center and four sides change size. One region can supply the same frame to a Stage object and a UI panel.

## Set the cuts in Sprite Studio

1. Open a region in [Sprite Studio](sprite_studio.md) and choose **Borders**. For a region without saved borders, the initial guides preview quarter-size cuts. Click **Add borders** to keep the suggestion, or adjust a guide to start editing.
2. Drag the two amber vertical guides and the two cyan horizontal guides. For precise adjustments enter **Left / Right** or **Top / Bottom** and press Enter. Distances are measured in source pixels from the original edges of the region. Trimming keeps the omitted space transparent. Neighboring atlas artwork stays outside the frame.
3. Click **X** or **Y** to cycle the center strip on that axis through **Stretch**, **Repeat**, and **Mirror**. Repeat places full tiles from the leading edge and clips the last tile. Mirror reverses alternate tiles. To leave one axis unsplit, set both its opposing insets to zero.
4. Toggle **Fill center** to draw or omit the middle rectangle. Resize the preview under the region list with **Width / H**. **Source size** resets only the preview. The minimum width is left plus right, and the minimum height is top plus bottom. Below the minimum, only the affected axis compresses the opposing borders proportionally.
5. Choose **Done** to return to the sheet. **Save** writes the changes to the sprite definition. A guide drag is a single undoable edit. **Remove borders** clears the shared settings.

For example, a 32 × 24 frame with insets of 6 top, 8 right, 6 bottom and 5 left has a 19 × 12 center. At 81 × 43, the center occupies 68 × 31. At 10 × 43 the horizontal cuts compress to fit and the vertical cuts stay at six pixels.

## Use the region in Stage

On a Sprite Renderer, select the region, set **Draw Mode** to **Nine Slice** and edit **Size** in world units. The sheet's pixels per unit convert the world dimensions into destination pixels. **Override Borders** changes just this renderer's four insets in top, right, bottom, left order. Its tiling and center fill continue to follow the region.

World rendering builds geometry for each visible patch. If a repeated frame exceeds 16,384 patches, use a wider source strip or switch an axis to Stretch.

## Use the region in UI Studio

Select a panel and open **Assets → Sprite frames**. Click or drag a region onto the panel to set its frame. The panel inherits the sprite's borders until you set the corresponding CSS properties. **Paint → Slices** edits the selected element's source insets. Other panels keep their own settings.

A KUI element can refer to a region by its stable Content and region IDs. Replace the example IDs with those from your project.

```html
<div key="dialog" style="width:320px; height:96px; border-image-source:url('sheet-id#region-id')"></div>
```

For a single panel with a hollow center, use the same source and omit `fill` in its slice declaration.

```css
border-image-source: url("sheet-id#region-id");
border-image-slice: 6 8 6 5;
border-image-repeat: mirror repeat;
border-image-width: auto;
```

- **Slice** uses top, right, bottom, left order. Percentages refer to the untrimmed region size. Append `fill` to include the center.
- **Repeat** sets the horizontal and vertical distribution. The CSS-only `space` and `round` options remain available for UI elements.
- **Width** changes only the displayed border widths. Sprite frames default to `auto`, which follows the source cuts.
- Remove an override to follow the sprite again. Existing texture-based CSS frames and their local overrides still work.
