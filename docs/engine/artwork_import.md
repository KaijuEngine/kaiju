# Import and update artwork

Open **Sprite Studio → Import**. Enter a source and a destination such as `Content/Actors/Sky.sprite`. Use project-relative paths with forward slashes. Choose **Preview** to inspect changes and warnings. **Apply** saves the reviewed document and opens it for editing. **Cancel** leaves the files alone. Finish any open sprite edits before importing.

## Choose a source

| Source field | Result |
| --- | --- |
| `Actors/Body.png, Actors/Eyes.png` | Stack existing Content textures from back to front. The first image defines the canvas. Each image starts at the top left with its pivot centered. Texture IDs also work. |
| `Incoming/Blink.json` | Read an [Aseprite JSON export](https://www.aseprite.org/docs/cli/) and its existing Content texture. Create one region per frame with its trim offset, untrimmed size and duration in milliseconds. |
| `Incoming/Portrait.psd` | Read a layered 8-bit RGB [Photoshop PSD](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/) and create editable image layers. |

Keep working files in the project, for example under `Incoming/`. For Aseprite, import the exported sheet as a texture first. Set `meta.image` to its Content-relative path or specify the sheet explicitly through automation. Both JSON hash and array exports preserve frame order, including names that would sort differently. Use unique frame filenames and disable rotation. Tag ranges are inclusive and zero-based. Tags, direction, repeat count and timing are stored as source metadata for animation tools.

Choose [Animate](sprite_animation.md) to preview clips created from tags. Untagged exports get a single clip called **All frames**. Exact millisecond durations take precedence over FPS.

Use JSON and a PNG sheet for Aseprite handoff. A native `.ase` or `.aseprite` reader would also need to handle linked cels, palette changes, compositing and version-specific chunks. The export already resolves those appearance decisions in Aseprite. Direct native import is deferred.

### PSD support

The importer accepts PSD version 1, raw or PackBits channels, and ZIP with or without prediction. It reads the original canvas size, Unicode layer names, signed top-left coordinates, opacity, visibility and stacking order. A layer's **Offset** is its pivot position on the canvas. For example, a 40 × 20 layer starting at (12, 6) has pivot (20, 10) and offset (32, 16).

Kaiju stores a transparent canvas and the rasterized layer images in a sibling `.layers` directory under Content. Identical pixels reuse a PNG. A changed image gets a new PNG so existing consumers can still use the previous one. The logical layer ID stays stable. Use **Layers** to view the composite.

Review the import warnings before applying. Non-normal blending falls back to normal. Layer effects, clipping and masks are unsupported. Groups flatten and hidden parents hide their children. Text and smart objects use their available raster pixels. Empty layers are skipped. Rasterize appearance-sensitive features in a working copy when needed. Large-document PSB, CMYK and 16-bit or 32-bit documents require conversion. The reader limits PSD input to 128 MiB, 2,048 records, 24 megapixels of canvas and 32 megapixels of layer pixels. JSON input is limited to 16 MiB.

## Reimport with overrides

Open an imported sprite, choose **Import**, leave both fields blank and select **Preview**. To change which files feed the import, provide the new source and keep the original destination. Review added, updated and detached items and the list of fields kept from manual edits.

Matching uses texture IDs for independent images, PSD layer IDs where available and unique layer names otherwise, and exported filenames for Aseprite frames. The importer compares each field with the previous source snapshot. Untouched fields follow the new source. Edited offsets, pivots, names, ordering, visibility, tint, opacity, texture choices and borders survive. Named variations keep their layer IDs.

When a source layer disappears, Kaiju keeps it for existing references and hides it by default unless you changed its visibility. Removed frames retain their last rectangles as manual regions. Check those pixels carefully after repacking. A rectangle outside the updated sheet blocks the import. Use a new destination if the old frame layout must remain available. If the source or saved document changes during review, preview again before applying.

## Automation

Use the same project-relative destination and source options for both operations. Applying requires save permission. The preview itself writes nothing.

```lua
local options = {
    path = "Content/Actors/Blink.sprite",
    source = "Incoming/Blink.json",
    texture = "Content/Actors/Blink.png"
}
local preview = kaiju.sprite.preview_import(options)
return {changes = preview.changes, warnings = preview.warnings, revision = preview.revision}
```

After reviewing, pass the returned revision to `kaiju.sprite.apply_import` with those same options. For independent images, supply `images = {"Actors/Body.png", "Actors/Eyes.png"}` in place of `source` and `texture`. For a reimport, supply just `path` to the preview and add `revision` when applying.
