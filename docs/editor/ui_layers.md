---
title: Layers, components and bindings | Kaiju Engine
---

# Layers, components and bindings

Open [UI Studio](ui.md) and choose **Design**. The left dock edits the source tree of the current [KUI document](../engine/ui/kui.md). A repeated card has one row here, even if you see many copies on the canvas. Editing that row changes every occurrence.

## Build a list

1. Choose **Blank** with an unused path under `Content/`. Select the root, choose **Insert**, then **Column**. With the new column selected, insert a **Button**. You can also drag an insert button onto a container in the preview.
2. With the button selected, choose **Data**. Enter `items` under **Declare a field**, set its type to **list** and click **Add field**. Studio creates two example records if the sample has no `items` field.
3. Click **items / list** to repeat the button. By default each item must have a unique `id`. Use **Repeat** and **Key by** followed by **Apply list binding** for another key. To remove the repeat, first replace any `item` bindings with ordinary values, then clear **Repeat** and apply.
4. Click **item.name / string** to use each item's name as the label. To change the examples, edit the JSON in **Source** and apply. Sample data is local to the preview. Provide the real list through the game's data model at runtime.
5. In **Events**, select **onclick**, enter `selectItem` in **Action** and choose **Bind action**. Enter `{item.id}` in **Data ID** and press Enter. The Go handler can read `data-id` from the clicked element. Supply the named handler when loading the screen in your game. Preview never runs project handlers.

**Data** also accepts bindings like `Score {points}` in text fields. Click or drag a scalar field onto a text layer, input or progress bar. Drag a boolean onto a checkbox to bind its checked state or onto another layer to control visibility. Repeated field paths refer to the innermost item. The list of suggestions uses the first sample item. Use **Source** for deeper or uncommon expressions.

## Add an enum with multi-word options

1. In **Design**, open **Data** and scroll to **Declare a field**. Enter `difficulty` in **Name** and select **enum** as the **Type**.
2. Enter `Easy, Medium, Hard, Hell on Earth` in **Options**. The **Default** dropdown starts on the first option. Choose **Hell on Earth** and click **Add field**.
3. Select a text layer and click **difficulty / enum** to bind it. The layer displays **Hell on Earth**. To try another option, set `{"difficulty":"Medium"}` in **Source** under **Sample data (JSON)** and click **Apply and preview**.

Studio keeps the selected default when you edit the list if the label still exists. Each option must be unique and nonempty.

## Arrange and reuse layers

- Click a layer name to select it. Use Shift or Ctrl to toggle membership in a selection. The control at the left folds a subtree. The tag at the right opens its bindings or enters the component.
- Use **Up** and **Down** to reorder siblings. Drop a layer onto a container to reparent it. **Outdent** places it after its previous parent. Choose adjacent siblings and **Row**, **Column** or **Grid** to wrap them as a group. Duplicate and delete operate on whole selected subtrees. One Undo reverses the operation.
- Select a group, enter a new filename under **Reusable component** and choose **Save component as**. Confirm to create a sibling `.kui` asset and replace the selection with an instance. Studio keeps inline values, linked stylesheets and the data contract. It copies simple class rules for the subtree as scoped defaults. Theme tokens, keyframes and ancestor-dependent selectors stay in the original screen. Use shared CSS to make these available elsewhere.
- Check the resulting layout because the instance and component root introduce new boxes. Undo restores the selection's source and leaves the created asset available. Components should use self-contained data, since a field from an outer repeat cannot be accessed directly inside the new component.
- In **Assets**, search project paths and click or drag a component or texture onto the canvas. Dropping an image onto an image changes its texture. Choosing a stylesheet links it to the document. Components use matching typed inputs from the parent when possible. For required lists, objects and textures declare a matching parent field first. Inspect **Data** on the instance to set its properties and fill named slots. Use **Edit component** to open the definition and **Back** to return after saving or undoing its edits.
- Hold **Shift** when dropping a texture to set it as a nine-slice frame. The frame starts with the texture's slice settings or defaults to 25% slices and a filled center. Choose **Slices** to adjust the guides.
- Saving a nested component checks the containing screens and their current sample data. If adding a required input would break an existing instance, provide a compatible default or update the contract in coordinated source edits. If a file changes externally, Back can recover the retained parent text in Source. Copy your edits before reopening.
- In **Events**, choose a declared action or enter a new Go handler name. Selecting an existing **Remove** entry unbinds that event without deleting the declaration. Use **ID** and **Link dialog** to connect a button to a dialog by its HTML ID. This ID is separate from a layer's source key.

## Tint a nine-slice background

In the Sprite & Nine-Slice Editor, save the four insets on the **whole texture**. For example, if your frame used `border-image-slice: 8 fill`, set each inset to 8 source pixels and keep the center. Remove the old `border-image-*` declarations from the panel. In KUI, use the texture's project ID in place of `plate-id`.

```css
.plate {
    background-image: url("plate-id");
    background-color: #4287f5;
    background-blend-mode: multiply;
}

.plate:hover {
    background-color: #f56c42;
}
```

The sliced image fills the panel. By default the corners keep their source size while the panel has room for them. Textures without slice metadata use the usual background size and position. Use a white or grayscale texture for predictable tints. Transparent pixels normally reveal the background color. Use `normal` (the default) to keep the original image colors.

For a button with cut-out corners, select **Nine-Slice → Whole Texture**, enable **Preserve Transparency** and save. With `background-blend-mode: multiply`, the background color now tints the image without filling its transparent areas. The scene behind the panel shows through the cutouts and partially transparent edges. This setting (`nineSlice.preserveTransparency`) defaults to off and has no effect on `normal` backgrounds.

For small buttons, open the texture's **Nine-Slice** tab, select **Whole Texture**, and set **Display Scale** to `0.44` or `44%`. Save the texture and keep using the same `background-image` rule. The UI draws all 12 pixels of a 12-pixel corner in 5.28 pixels of panel space. The source guides stay at 12. Values above `1` enlarge the corners.

The texture stores this setting in `nineSlice.displayScale` and defaults to `1`. It affects UI backgrounds only. To share one texture across different button sizes, use `panel.SetBackgroundSliceScale(1)` in Go for a full-size panel or pass another positive scale. Pass `0` to use the texture setting again.

KUI supports a single blend mode, `normal` or `multiply`. A separate `border-image` always draws in its own colors above the background, including its center when `fill` is present.

## Automate structural edits

Use [`ui.patch`](../engine/automation_ui.md) with `{op="duplicate",keys={"item"}}` or `{op="group",keys={"heading","item"},value="Column"}`. Groups accept **Row**, **Column** or **Grid**. Inspect the result with `ui.inspect()` for the allocated keys. Each generated insertion or move counts against the transaction's 128-edit limit.
