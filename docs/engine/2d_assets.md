# 2D asset contracts

Use a `.sprite` document to describe independently editable regions of a
project texture. The source image stays unchanged. Existing Go sprite sheets
and Stage transform timelines continue to use their original formats.

## Sprite authoring

Create a sprite from a texture or open an existing definition. New definitions
start with one full-image region, a centered pivot and 100 pixels per unit.
Set the density to 16 to make a 16-pixel region one world unit wide. Region
names are labels. References use stable IDs, so renaming does not break them.

| Slice mode | Result |
| --- | --- |
| Single | Replace the sheet with one region covering the image. |
| Rectangle | Append a region drawn inside the source. Existing regions stay intact. |
| Grid | Slice full cells left to right, top to bottom. Margin excludes both edges on each axis. Offset shifts the first cell inside that border. Spacing is the gap between cells. Incomplete trailing cells are omitted. |
| Alpha | Find connected runs of visible pixels, ordered by first visible pixel. Horizontal and vertical neighbors connect. Diagonal contact leaves two regions. |

An 8-bit alpha value must exceed the chosen threshold to count as visible.
Trim shrinks the sampled rectangle to the visible pixels in each cell and
skips empty cells. It preserves the logical size, pivot and whitespace offsets.
Alpha mode already uses tight rectangles. Documents require 1–65,536 regions.

Preview before applying a replacement. Unique matches on the original untrimmed
rectangle retain their ID, name and pivot. Duplicates have distinct IDs even
when they overlap. If a reslice cannot choose between two identical rectangles,
cancel and edit or remove one before trying again. A changed rectangle can
remove an existing ID. Review its consumers in Content before accepting.

The shared editor model is `authoring.SpriteEditor`. Use `NewSprite` or
`OpenSprite` to obtain a draft, then `Document` to get a copy. Submit a
changed copy with `Edit`, or use `Preview` and `Apply` for slicing. Each
change, including a whole batch rename, is one undo step. `Save` checks
both the source image and the document for external edits. Reopen after
conflicts. Saving retains undo history.

## Layers and borders

The v1 document accepts optional `layers`, `variations` and `artwork`.
In a composite, the first region sets the logical canvas and pivot.
Each layer uses a texture Content ID or a local region ID. Draw in ascending
order, breaking ties by document order. The untrimmed layer's top left is
its offset minus its pivot. The visible top left adds its trim.
A variation stores the IDs of its visible layers. Hidden textures remain
package dependencies so a different variation can reveal them. The
[import snapshot](artwork_import.md) tracks original source values
independently from these editable values.

Region `borders.insets` use top, right, bottom, left order on the logical
frame. Each axis accepts `stretch`, `repeat` or `mirror`. Set `fill` to draw
the center. Assign the region as `border-image-source:url('spriteID#regionID')`
in UI or select **Nine Slice** on a world sprite. See [sprite borders](../editor/sprite_borders.md)
for overrides. A packed region with `packed=true` may have transparent logical
margins outside its texture. Its sampled rectangle must still fit.

## Coordinate fixtures

Use `kaijuengine.com/engine/systems/visual2d` in the runtime and editor.
`Frame.Quad` converts source artwork to geometry on an XY plane before applying
the owning entity's transform. It does not alter the entity.

| Value | Convention |
| --- | --- |
| Source image | Top left is (0, 0). X increases rightward and Y downward. Coordinates are pixel **edges**. |
| `source` | Visible rectangle [x, y, width, height] in the sampled texture. Integer edges, right and bottom excluded. For atlas sampling substitute the packed rectangle and atlas size. |
| `size`, `trim` | Original logical frame size and visible top-left offset inside that frame, in integer pixels. An untrimmed frame uses [width, height] and [0, 0]. |
| `pivot` | Pixel coordinates relative to the original logical top left, including fractional or external anchors. Trimming never moves this point. |
| World | Right is +X, up is +Y. Divide pixel distances by finite positive pixels per unit. Flips mirror the visible center around the pivot and reverse sampling on the corresponding axis. |
| UV transform | `[x/W, 1-(y+h)/H, w/W, h/H]` with bottom-origin Y offset, as in legacy sheet frames. The quad's top-left vertex UV is (0, 0). The standard shader translates the offset to top-origin sampling. For a flip, advance the offset by its span and negate that span. |
| Rectangular grid | Transform the world point into grid space, then use `CellAt` with the grid-local origin and positive cell size. Floor each axis. Cell (0, 0) extends right and up from the origin. X = −0.01 lies in column −1 on a unit grid at zero. Ignore the grid during freeform placement. |

For a 128 × 64 texture and a 64 × 48 logical frame, use source [16, 8, 32, 16],
trim [8, 4], pivot [32, 28] and 16 pixels per unit. The 2 × 1 quad has center
(−0.5, 1) and UVs [0.125, 0.625, 0.25, 0.25]. Flipping both axes yields
(0.5, −1) and [0.375, 0.875, −0.25, −0.25].

For transparent sprites in the same pass, draw back to front by ascending
sorting-layer rank, then ascending signed order, then descending world Y of
the sort origin on Y-sorted layers. Use zero for that key elsewhere. Reject
nonfinite positions. Break ties by persistent entity ID in byte order, then
authored component and part order. Within an orthogonal tile layer use row,
then column, both ascending. [Projected tile layers](tilemap.md) use descending
local center Y, then ascending local center X. Sort groups as a unit using the group's key
and repeat inside each group. Batching must preserve this order regardless of
cache hits, map iteration, chunk boundaries or atlas layout.

## Version 1 documents

Store UTF-8 JSON under `Content/` and commit the enclosing `.kaiju.json`
manifests. Every object at the file root embeds `visual2d.Header`. The
manifest controls the file's Content ID. Mirror it in `ContentID` to support
the same move recovery as native JSON documents. Use the lowercase extension
without the dot for `kind`. Check the expected ID, kind and integer version
before reading the payload. Reject unsupported versions without rewriting
them. A future migration must preserve IDs and make an old fixture pass the
same reference and packaging checks.

| Suffix | Content category | Required payload shape |
| --- | --- | --- |
| `.sprite` | Sprite | One `texture` Content ID, positive `pixelsPerUnit`, `regions[]` with ID, name and Frame fields, optional `tiles[]` referencing local region IDs |
| `.tileset` | Reserved | [Tilesets](../editor/sprite_tilesets.md) live in `.sprite` documents and share their texture |
| `.anim` | Animation | `tracks[]` with typed channels, ordered keys in seconds and typed values, including discrete region references |
| `.sequence` | Sequence | `tracks[]` keyed by binding ID, with timed clips referencing animation Content IDs. Stage owns entity bindings. |
| `.atlas` | Atlas | [Packed sprite page](sprite_atlas.md) with `inputs[]` of region references, output sprite and texture IDs, page size, padding and extrusion |
| `.rig` | Rig | `bones[]` with optional local parent IDs and bind transforms, optional attachments referencing bones and regions |

Each addressable element has a unique document-local `id`. Sprite regions
require a nonempty display `name`. Use the same UUID v7 generator as Content when creating IDs.
IDs remain opaque. Persist a cross-document element reference as
`{"ContentID":"sprite-id","id":"region-id"}` (`visual2d.Ref`). Resolve the
document first and require the expected element type. For related-asset
navigation, map the two values to `asset` and `region`. An array index, display
name or atlas coordinate is unsuitable for a durable reference.

A minimal example with shortened IDs follows.

```json
{
  "ContentID": "sprite-id",
  "kind": "sprite",
  "version": 1,
  "pixelsPerUnit": 16,
  "texture": "texture-id",
  "regions": [{
    "id": "region-id",
    "name": "Idle",
    "source": [16, 8, 32, 16],
    "size": [64, 48],
    "trim": [8, 4],
    "pivot": [32, 28]
  }]
}
```

The [Content registry](../../src/editor/project/project_database/content_database/content_database_category.go)
recognizes `.sprite`. A tile layer's `Tileset` field references the Content ID of that
sprite. Each cell selects a local tile ID, and the tile selects a local region ID.
Keep these two IDs independent when reassigning artwork. For a related-asset visit,
use the sprite ID as `asset` and `tile:<tile-id>` as `region` to open Tileset mode.
The standalone `.tileset` suffix is reserved. There is no separate file to import,
save or package. See [tile layer automation](automation_tiles.md).

Extension comparison lowercases the last extension. Reserve each suffix for its
category and reject foreign formats with the same suffix through header validation. Register `ContentID` in
`documentKey` with each importer. Leave existing Stage `Id`, template entity
IDs, sprite-sheet bytes and transform timeline serialization unchanged.

## Reimport and missing references

1. Keep [Content identity](../editor/content/workspace.md) on rename or move.
   Move a folder with its manifest. A copied file receives a new Content ID.
   Its local IDs may be retained because references include the document ID.
   Duplicating one element inside a document requires a fresh local ID.
2. Rename, reorder or explicitly edit an existing element in place. For
   automatic reslicing or reimport, preview `authoring.PlanSliceReimport` per
   document and element kind. Supply the source Content ID and persistent
   importer key, or the original **untrimmed** rectangle for keyless slices.
   A source change, key change or changed keyless rectangle needs review.
3. Carry over one-to-one IDs and designer overrides. Display competing old
   IDs and incoming indices before any write. Report removals and their
   consumers. Require explicit resolution for conflicts. Allocate fresh IDs
   for accepted additions. Check the source revision again before applying
   one undoable change. Cancellation leaves the original and history intact.
4. Retain broken references for repair, display the owning document, field,
   target ID and expected kind, and block packaging of reachable unresolved
   references. Never substitute the first region or silently choose by name.
   Repacking an atlas updates only the lookup from stable references to UVs.

## Runtime products and compatibility

- Sprite documents are native JSON. Debug builds use the editable source.
  A release contains the validated, compact v1 JSON plus its texture. The
  texture is reached by the document's `texture` field even when only the
  sprite is exposed to Go. Labels that happen to name unrelated files never
  add a dependency. `visual2d.DecodeSprite` checks the document and
  `Validate` checks region bounds against the actual texture size.
- Keep the editable files and original artwork in Content. Use
  `.kaiju/products/` for derived blobs, `.kaiju/index.json` for conversion
  records and `.kaiju/debug/paths.json` for the debug lookup. Removing the
  cache must leave all IDs and authored decisions recoverable.
- Extend the [conversion inputs](../../src/editor/project/project_database/content_database/products.go)
  when a product depends on texture bytes. Include document hash and schema,
  importer version, target, relevant settings and a canonical list of consumed
  IDs and input digests including effective texture filters. A dependency
  path and ID alone cannot detect an image edited in place. Rebuild stale,
  absent or corrupt products. Avoid invalidation from unrelated artwork.
- Follow entry stage, Go exports, source references and transitive dependencies
  in the [package graph](../../src/editor/project/content_graph.go). Link to
  the owning Content ID, include generated atlas pages used by those owners,
  and expose dynamically chosen roots to Go. Use the same ID in debug and
  archive readers. Keep all runtime types outside editor packages.

Run these focused tests from `src/` with the normal editor tags.

```sh
go test -count=1 ./engine/systems/visual2d
go test -tags=debug,editor,filedrop,rawsrc -count=1 -run 'Test(Sprite|PlanSliceReimport|Visual2D|ContentInDebugAndPackage|IdenticalCopiesNeverStealIdentity|DocumentIdentitySurvivesEditAndMoveWithoutLocalCache|ManagedSDKRuntimeExport)' ./editor/authoring ./editor/project ./editor/project/project_database/content_database ./editor/project/project_file_system
```

These check the contracts and today's real texture identity through rename,
move, source edit, cache loss, Go export and archive reads. For each future
importer add a golden v1 payload, unknown-version refusal, malformed geometry
and duplicate-ID checks, changed-dependency and unrelated-edit tests, a clean
rebuild and a release round trip following references from an authored Stage.
Verify the old project still plays and compare editor and game captures.
