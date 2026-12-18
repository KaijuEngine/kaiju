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

## Place a region on Stage

Expand a sprite with **+** on the Stage shelf and drag a region onto the viewport. Dragging an entire multi-region definition opens Sprite Studio so you can review its regions. A single-region definition places directly. In 2D view you can also drag an ordinary texture into the scene. The [Sprite Renderer](stage.md#sprite-renderer) keeps sizing and ordering on the individual Stage entity.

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
