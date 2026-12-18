# Sprite Studio

Use Sprite Studio to define reusable regions on a source texture. The editor saves a `.sprite` file beside the texture. Commit both files and the folder's `.kaiju.json` manifest. You can use sprites at any world position.

## Start a sprite

1. In Content, right-click an image and choose **Create sprite in Sprite Studio**. The first region covers the entire image. Use **Save** to keep it that way, or slice it into several regions.
2. To edit an existing definition, right-click the sprite and choose **Open in Sprite Studio**. In Stage Details, right-click a Sprite Renderer’s **Sprite** field to open the assigned region. Return to Stage to resume working with the same selection.
3. To keep a tab visible, enable **Show tab** for Sprite in **Settings → Workspaces**, or choose the **2D** preset. Inside Sprite, **From texture** starts a new document and **Open** selects an existing one.

## Navigate and adjust

Use the mouse wheel to zoom around the pointer, or hold the middle button and drag to pan. **Fit** frames the entire sheet. **1:1** shows one source pixel per display pixel. Toggle **Pixels** to see the grid at 8× magnification or higher.

Select a region on the canvas or in the list. The preview isolates its visible pixels. The amber cross marks the pivot. Drag it or enter **Pivot X / Y** in source pixels relative to the original, untrimmed top left. Positive Y goes down. **Bottom center** is useful for keeping feet planted as a character changes poses.

Edit a name, position, size or **Pixels / unit** and press Enter. The density applies to the whole sheet. A 32-pixel region at 16 pixels per unit spans two world units before scaling. **Duplicate** makes an independently editable copy with a new ID. **Rename all** appends numbers to the prefix, starting at 1.

## Slice and review

| Tool | Result |
| --- | --- |
| **Single** | One full-image region |
| **Grid** | Equal cells with optional symmetric margins, starting offsets and spacing in pixels |
| **Auto** | Regions around connected opaque islands |
| **Draw** | Drag a rectangle on the source to append one region |

Pixels above **Alpha limit** count as opaque. **Trim** removes transparent padding while retaining logical size and pivot coordinates. Review the cyan outlines and the count of removed IDs before choosing **Apply slice**. Use **Cancel** or Escape to keep the original regions. Ambiguous matches block Apply until you resolve overlapping definitions. Reusing a source rectangle preserves the matching region's name, pivot and ID.

**Undo** and **Redo** operate on sprite edits. **Save** or Ctrl+S writes the definition and updates Content. Switching workspaces preserves the draft. Use **Revert** to discard local edits. If another tool changed the image or definition on disk, reopen the current source before saving.

## Compose a character

Open **Layers** to swap the region inspector for a composite preview. Click
**Layers** again to return to the sheet. Start with a texture covering the
desired canvas or [import artwork](../engine/artwork_import.md). The first
region supplies the canvas size and anchor. Add it as a layer to draw it.

1. Select a region on the left and choose **Add region**, or use **Add image**
   to pick another project texture. **Previous** and **Next** in the Layer
   section switch between parts.
2. Set **Offset X / Y** to position the part's pivot on the canvas. Set
   **Pivot X / Y** relative to that part's untrimmed top left. Both use
   pixels, with positive Y pointing down. A higher **Order** draws later.
   **Tint** accepts hex colors such as `#ffbe82ff`. **Opacity** ranges from
   0 to 1. Press Enter to apply a field edit.
3. Choose which parts start visible. Type a name such as **Evening** in
   the Variation section and click **New** to copy the current visibility
   set. Use **Visible** or **Hidden** on individual parts to customize it.
   Other edits, including position and tint, apply across variations.
   Cycle back to **Default visibility** to edit the base appearance.
4. Save. Drag the whole definition onto Stage and choose **Variation** in
   Details. Choose **Layer** to display just one part, including a hidden
   one. Return to **All visible layers** to see the variation again.

To share a resizable frame between Stage and UI Studio, select one region
and choose [Borders](sprite_borders.md).

## Animate a sheet

Choose **Animate**, select a region and create a clip with **New**. Drag regions onto the canvas to append frames or onto a frame to insert before it. Adjust **FPS** and **Hold ticks**, then use **Play** and **Onion skin** to check the motion. Save and select the clip in Stage Details. See [Sprite frame animation](../engine/sprite_animation.md) for events, attachment points and Aseprite timing.

## Articulate a character

Choose [Geometry and Rig](sprite_rig.md) for triangulation, weights, bones, attachments and motion. Use [Layers](#compose-a-character) alone for simple expression swaps. A saved rig adds [playback controls](../engine/sprite_rig.md) to its Sprite Renderer and additional tracks in Animation.

## Place a region on Stage

For grid painting, choose [Tileset](sprite_tilesets.md) to turn regions into a reusable tile palette.

Expand a sprite with **+** on the Stage shelf and drag a region onto the viewport. Dragging a whole multi-region definition without layers opens Sprite Studio so you can review its regions. Single-region and layered definitions place directly. In 2D view you can also drag an ordinary texture into the scene. The [Sprite Renderer](stage.md#sprite-renderer) keeps sizing and ordering on the individual Stage entity.

To replace the source on a selected renderer, drop a region on **Sprite** or an image on **Texture** in Details. Undo restores the previous source and region together. Right-click a region and choose **Find references** to check for uses before reslicing. Run **File → Validate authoring** to identify any broken selections.

## Automate a sheet

Import the texture first. Run [this save example](../../src/integration_testing/testdata/scene2d/sheet.lua) separately from Stage edits, with save permission. For an existing definition, use `kaiju.sprite.open` to get its revision and stable region IDs.

```lua
local sheet = kaiju.sprite.open{id="Content/Lights.sprite"}
local region = sheet.document.regions[2]
local stage = kaiju.stage.current()
stage:create("sprite", {name="Lamp", position=vec3(2.35,1.8,0),
    fields={Sprite=sheet.id, Region=region.id, Order=2}})
```

Use `kaiju.sprite.preview{id=sheet.id,slice={mode="grid",cell={16,16}}}` to inspect proposed regions, removals and conflicts without changing the source. To save an edit, supply the current `revision` and either `slice` or the complete `regions` list. Removing existing IDs requires `confirmRemoved=true`. Resolve conflicts and finish any open Studio edits first.

The same save operation accepts complete `layers` and `variations` lists.
Omitting a list preserves its contents. See [the artwork fixture](../../src/integration_testing/testdata/scene2d/artwork.lua)
for an import, variation, border and reimport sequence.

## Preview a rig

`kaiju.sprite.rig` is a read operation. It samples the saved rig or a supplied draft and returns `meshes`, `bones` and `attachments` keyed by stable IDs. The optional `mesh` edit also returns a revised `rig`. Review that draft before saving. The example starts with a sheet that has a region and no previous rig.

```lua
local sp = kaiju.sprite
local sheet = sp.open{id="Content/Flag.sprite"}
local region = sheet.document.regions[1]
local width = region.source[3]
local draft = {bones={{id="pole",pivot={0,0},["end"]={width,0}}}}
local result = sp.rig{id=sheet.id,rig=draft,
    mesh={id="cloth",region=region.id,columns=4,rows=2,autoWeight=true}}
assert(#result.meshes.cloth==15)
return result.rig
```

When ready to save, run the same script with the last line replaced by
`return sp.save{id=sheet.id,revision=sheet.revision,rig=result.rig}` and grant save permission. Omit `rig` from a later save to preserve it. Removing stable IDs requires `confirmRemoved=true`. To remove the entire rig also pass `clearRig=true`.

For a layer mesh use `layer` in place of `region`. To paint an existing mesh, pass `mesh={id="cloth",paint={{vertex=2,bone="pole",weight=1}}}`. The file stores **zero-based** triangle and vertex indices. The Studio fields and Lua list positions start at one. Use `normalize=true` to normalize existing weights. Up to four bones influence each vertex.

For a [rigged character](../../src/integration_testing/testdata/scene2d/rig.lua), try
`sp.rig{id=sheet.id,options={clip="wave",time=0.5,parameters={lift=0.25}}}`.
The result uses source pixels. A layer's bone and attachment points are in the shared canvas. Use [the game driver](../engine/sprite_rig.md) to read them in world space during Play.
