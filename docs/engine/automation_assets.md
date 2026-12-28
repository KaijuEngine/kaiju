# Import assets through Lua

Use `kaiju.assets.plan_import` to inspect a project file and `kaiju.assets.import` to add it to the content database. Both work in the editor and in [headless sessions](automation.md). Save permission is required for the import. Planning is read-only.

For sprite textures, see [project PPU and texture overrides](pixels_per_unit.md#automation).

## Review and change release packaging

Use `kaiju.assets.always_package()` to get explicit release roots and warnings. Each row in `assets` includes the ID, path, individual flag (`asset`), matching folders and expressions, Go export and stock flag. The editor uses the current settings draft. Headless sessions use saved settings.

With save permission, run `kaiju.assets.set_always_package{id="icon", enabled=true}` or `kaiju.assets.set_always_package{folder="Content/Music", enabled=true}` as a separate save. Use `enabled=false` to remove only that rule. See [Release content](../editor/settings.md#release-content).

## Import and place a mesh

This PowerShell example starts in the repository root with an [editor build](build_from_source.md). It creates a disposable project and places a sample OBJ in a staging directory. Lua never needs permission to browse the host filesystem.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$project = Join-Path $env:TEMP ("kaiju-import-" + [guid]::NewGuid())
& $kaiju "-newproject=$project" -projectname=ImportDemo
$imports = New-Item -ItemType Directory -Path (Join-Path $project Imports)
Copy-Item .\src\editor\editor_embedded_content\editor_content\meshes\monkey.obj $imports.FullName
$import = @'
local a = {source='Imports/monkey.obj', path='Content/Models/Ape.obj'}
a.revision = kaiju.assets.plan_import(a).revision
return kaiju.assets.import(a)
'@
& $kaiju eval $import --project $project --allow-save
if ($LASTEXITCODE -ne 0) { throw "Import failed" }
$place = @'
local stage = kaiju.stage.current()
local mesh = kaiju.assets.get('Models/Ape.obj')
stage:create('mesh', {name='Ape', mesh=mesh.id})
stage:save('Gallery')
return stage:summary()
'@
& $kaiju eval $place --project $project --allow-save
& $kaiju render --project $project --stage Gallery --out gallery.png
```

Run the two Lua snippets in separate MCP `execute` calls for a live project. Omit `stage:save('Gallery')` to leave placement as an unsaved undoable edit. For a mesh with multiple parts, use a mesh reference ending in `#mesh=<key>` for a specific submesh. Pass `material` to override the basic fallback material.

## Override a texture filter

For a standalone texture, `kaiju.assets.get` reports the file's `filterMode`,
the folder's `inheritedFilter` and the effective `filter`. An empty effective
filter leaves the choice to the caller. Run this as a separate save operation.

```lua
local icon = kaiju.assets.get("Content/UI/Icon.png")
kaiju.assets.set_texture_filter{id=icon.id, mode="Nearest"}
```

Use `Linear` for smooth sampling or `Inherit` to clear the override.

For large imported images and UDIM texture sets, see [Streaming virtual textures](../editor/streaming_virtual_textures.md). Use `kaiju.assets.set_virtual_texture` in a separate save request.

## Review an import

The MCP `inspect` tool also accepts this request.

```json
{
  "query": "assets.plan_import",
  "params": {"source": "Imports/prop.gltf", "path": "Content/Models/prop.gltf"}
}
```

The result includes `source`, destination `path`, `kind`, total input bytes in `size`, companion destination paths in `dependencies`, and a `revision`. Pass the reviewed revision with the same source and path when importing to reject changes to the inputs or destination manifests. Full conversion and generated material checks happen at commit.

An import must be the last operation in a script and runs separately from stage edits or other persistent actions. A failed script discards the pending import. Check the successful response's `action.id` for the primary asset, `action.ids` for all indexed assets and `action.mesh` for mesh metadata. Look up embedded textures by ID or unique display name. Their shared source path identifies the model. Import writes project files outside the stage undo history. An open editor owns the project write lock, so send writes through the editor session while it is open.

## Files and limits

- Use slash-separated project-relative paths without traversal, hidden directories or links. The destination must be inside `Content/` with the original extension. Omit `path` to register an existing file in `Content/` in place or copy an outside source to `Content/<filename>`. Identical files can be reused. A different existing file causes a conflict.
- Mesh sources include OBJ, FBX, glTF and GLB. Keep external glTF buffer files (`.bin`) and texture files alongside the model or in subdirectories. Relative FBX textures are supported. OBJ uses Kaiju's geometry loader and does not import separate material libraries.
- [SVG source assets](../editor/content/workspace.md#svg-source-assets) accept self-contained static UTF-8 documents up to 16 MiB. Import returns one asset of kind `SVG`. Pass its ID directly to texture slots, sprite detection and `kaiju.assets.set_texture_filter`. Kaiju caches the raster in memory and packages the SVG source. Use `kaiju.assets.get(id)` to inspect `svg.width`, `svg.widthUnit`, `svg.height`, `svg.heightUnit` and `svg.viewBox` when present. An invalid external edit produces `importError` in place of `svg`.
- Standalone textures include PNG, JPEG, BMP and WebP up to 64 megapixels. Other formats include WAV, Ogg, MP3, material and [effect JSON](../editor/vfx.md) (`.material`, `.vfx`), and validated HTML or CSS up to 256 KiB. Audio checks cover headers. Use local project references in document and material data.
- Each import accepts up to 256 input files totaling 256 MiB. Scripts, fonts, shader compilation, external commands and downloads are excluded. Embedded textures use the local conversion cache. After deleting it, reimport the model or open the editor to rebuild those products.
