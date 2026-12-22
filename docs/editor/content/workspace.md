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
  **Delete** removes the actual source from disk. **Find references** shows
  where the selected ID appears. A path written literally in game code needs
  updating when that path changes.
- The stage browser and the Content workspace support searches such as
  `folder:Characters type:Texture tag:pixel`. Use `missing:true` in Content
  to review unresolved entries. An importer error can also mark a file missing.
  Check the editor log for the failed path.
- Expand a mesh to select individual submeshes. Embedded images belong to the
  model and reappear when it is processed. Generated editable materials are
  ordinary project files.

## SVG source assets

Drop a self-contained `.svg` into **Content** or save it under `Content/`.
Search for `type:SVG` and select the tile to inspect the authored width, height,
units and `viewBox`. The shape icon identifies the file type. SVG artwork
previews and texture rendering are not supported yet.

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
It does not interpret drawing commands or resolve fragment IDs.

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

To read an SVG in a game, expose it to Go and pass its generated ID to a
function like this one. The same code works with the debug database and a
release archive. Use `doc.Metadata()` for the authored dimensions and
`doc.Source()` for a copy of the original XML.

```go
package example

import (
    "kaijuengine.com/engine/assets"
    "kaijuengine.com/engine/assets/svg"
)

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
