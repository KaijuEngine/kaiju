---
title: Content Workspace | Kaiju Engine Editor
---

# Content workspace

Save a file anywhere under your project's `Content/` directory. Kaiju discovers
supported files when the project opens and checks for changes while the editor
is running. Allow a couple of seconds for external saves to settle. You can
keep a model, its textures, and a stage together in one folder.

```text
Content/
  .kaiju.json
  Characters/
    .kaiju.json
    Knight/
      .kaiju.json
      Knight.glb
      Knight_mat.material
      Armor.png
  Town.stage
```

**Commit the source files and all the `.kaiju.json` manifests.** The separate
`.kaiju/` directory at the project root holds disposable indexes, previews and
converted files. Close the editor before clearing it. Reopen the project to
rebuild before launching a debug game from an IDE.

This layout is a breaking change. Create a new project for it. There is no
converter for projects with the former paired content and configuration folders.

## Work with files

- The folder button on the left selects an existing directory. The view includes
  its descendants. **Up one folder** and **New folder** change where new
  documents are saved.
- **Add files** and drag and drop bring external files into the selected folder.
  Kaiju leaves the external originals alone. Edit the project files from then on.
  Save directly into Content to avoid an external copy. For glTF, keep the
  relative paths to buffers and textures intact. Drop the containing directory
  when a model has several companion files.
- Select a tile to see its source path. Changing its name renames the file.
  Right-click a tile in Content or the Stage shelf to **Copy relative path**
  (for example, `Content/Town.stage`) or **Copy absolute path**. Submeshes
  and embedded assets use the original source file.
- Right-click a material in Content or on the Stage shelf and choose
  **Open in Materials Workspace** to edit its graph. The same menu opens
  animation clips in **Animation**, motion assets in **Motion FX**, effects
  in **VFX**, and stages in **Stage**. For UI layouts, choose **Open in UI
  Studio**. For terrain, choose **Open Terrain**.
- **Delete** removes the actual source from disk. **Find references** shows
  where the selected ID appears. A path written literally in game code needs
  updating when that path changes. Deleting a selection or deleting by tag
  checks references before confirmation. The dialog lists every referenced
  path and previews up to three other files. If some files cannot be deleted,
  the editor log lists their paths and errors.
- The stage browser and the Content workspace support searches such as
  `folder:Characters type:Texture tag:pixel`. Use `missing:true` in Content
  to review unresolved entries. **Missing files** clears folder, type and
  tag filters and runs this search across Content. An importer error can
  also mark a file missing.
  Check the editor log for the failed path.
- Expand a mesh to select individual submeshes. Embedded images belong to the
  model and reappear when it is processed. Generated editable materials are
  ordinary project files.

## Streaming virtual textures

Select a raster texture and choose **Streaming virtual texture** to build a page pyramid. For a numbered set, select its `.1001` image and choose a UDIM mode. See [Streaming virtual textures](../streaming_virtual_textures.md) for encoding choices, tile numbering and fallback behavior.

## SVG source assets

Drop a self-contained `.svg` into **Content** or save it under `Content/`.
Search for `type:SVG` and select the preview to inspect the authored width,
height, units and `viewBox`. The `type:Texture` filter includes SVGs too.
Use the asset in texture slots, sprites, materials and UI images.

Drag the tile onto **Stage**, or drop one SVG file directly onto the editable
viewport. Kaiju places a transparent quad in 2D or a transparent plane in 3D.
The initial scale follows the image aspect ratio. Later source edits update
the texture and leave your Stage transform alone.

Set **Settings → External editors → SVG editor** to your preferred application.
**Open in editor** uses the code editor when that field is empty. Edit the
project copy. Kaiju refreshes the details after an external save. If the file
becomes invalid, its tile keeps the same ID and shows a diagnostic. Fix the
source and save again to clear the error. You can also use **Reimport**.

Kaiju stores the original XML byte for byte. The folder manifest holds the
asset ID. There is no companion image or separate texture ID. Keep references
inside the document, for example `href="#mark"` and `fill="url(#paint)"`.
Use UTF-8 and keep the source at or below 16 MiB. The static format excludes
external files, data URLs, scripts, event handlers, animation, XML directives
and CSS at-rules. Validation checks the document structure and root dimensions.
Drawing commands and fragment references are checked when rendering.

The pure Go rasterizer handles paths, basic shapes, fills, strokes, gradients,
transforms, opacity, clip paths and local `<use>` references. It supports a
subset of SVG and CSS. Convert text to paths and simplify artwork that relies
on filters, masks, patterns or embedded images. A file can pass source
validation and still report a rendering error.

Kaiju rasterizes on demand. The default pixel size follows the document's
width and height, falling back to the `viewBox` or 300 × 150. Large defaults
scale down to fit 8192 pixels per edge and 16 megapixels. The texture keeps
that resolution as the camera zooms. For a sharper close-up, increase the
authored dimensions while keeping the `viewBox`, or request a size in Go.
The in-memory raster cache shares identical sources at the same requested
size and holds up to 64 MiB or 256 entries. Reimport refreshes live textures,
including sized copies. If decoding fails, existing handles keep their last
successful image.

## Folder settings

Select a folder and choose **Folder settings** to set its texture filter
and add default tags. Parent tags accumulate. **Inherit** uses the closest
parent filter, or the engine default if no folder sets one.

To override the filter for one texture file, select it and use **Details →
Texture filter**. Choose **Linear** to smooth pixel edges or **Nearest** to
keep them sharp. The change saves immediately and takes priority over folder
settings. Choose **Inherit** to remove the override and follow the folder again.

A manifest might look like this, with IDs shortened for clarity.

```json
{
  "id": "folder-2",
  "defaults": {
    "tags": ["pixel"],
    "filter": "Nearest"
  },
  "files": {
    "Armor.png": {
      "id": "armor-5",
      "filter": "Linear",
      "export": "KnightArmor"
    }
  }
}
```

Kaiju assigns IDs automatically. Leave them unchanged when editing defaults.
A folder can be moved with its manifest even when every file inside was
edited. A copied folder gets fresh IDs if Kaiju can establish which directory
was the original. Copied documents can still reference the original content.
If two manifests claim the same identity and the original is unknown, resolve
the conflict before reopening. Keep the original manifest and move the copy's
manifest outside Content to let Kaiju rebuild its identities. Restore any
desired overrides manually.

## Reference Content from Go

Right-click a file and choose **Expose to Go**. Enter an exported identifier
such as `KnightArmor`. Kaiju generates constants in
`src/gamecontent/content_gen.go`. Import `game/gamecontent` in a default project.

```go
texture, err := host.TextureCache().Texture(
    gamecontent.KnightArmor, textures.TextureFilterLinear,
)
```

The identifier stays the same when the file moves. You can also pass an exact
path such as `Characters/Knight/Armor.png`. Use forward slashes and match case.
Release packaging follows the entry stage, exported IDs, literal references
in game source and dependencies. Expose content selected dynamically at runtime
so it is included even when the path is assembled in code.

To use an SVG in a game, expose it to Go and pass its ID to
`host.TextureCache().Texture(id, textures.TextureFilterLinear)` as usual.
For a specific resolution use `SVG` with one zero dimension to preserve the
aspect ratio. Explicit sizes over the limits return an error. Project filter
settings still apply. Both the debug database and release archive store the
original XML. Use `doc.Metadata()` for the authored dimensions, `doc.Source()`
for a copy of the XML or `doc.Rasterize(width, height)` for CPU pixels.

```go
package example

import (
    "kaijuengine.com/engine/assets"
    "kaijuengine.com/engine/assets/svg"
    "kaijuengine.com/rendering"
    "kaijuengine.com/rendering/textures"
)

func LoadLargeIcon(cache *rendering.TextureCache, id string) (*rendering.Texture, error) {
    return cache.SVG(id, 512, 0, textures.TextureFilterLinear)
}

func LoadSVG(db assets.Database, id string) (*svg.Document, error) {
    data, err := db.Read(id)
    if err != nil {
        return nil, err
    }
    return svg.Parse(data)
}
```

## Recover missing files

Prefer moving whole folders with their manifests. For individual moves Kaiju
can use the ID embedded in its own documents, a unique unchanged file hash,
or a live filesystem identity. Local history disappears when the cache is
cleared. Two indistinguishable copies cannot establish identity.

For an unresolved move, right-click the missing tile and choose **Relink
missing file**. Review the suggested path or enter a path under Content.
Suggestions can use a staged Git rename, visual similarity and nearby linked
files. Git is optional. Kaiju does not stage or commit files. Relinking assigns
the missing ID to the chosen file and discards its temporary identity. Choose
an unreferenced replacement of the same type. The editor refreshes after the
manifest changes.
