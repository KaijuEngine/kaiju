# Sculpting lighting and painting masks

Choose **Toon Glass** in [Material Studio](material_studio.md). Frame the sphere with the sun at an angle. A clear transition from shadow to highlight makes the first edits easy to see.

## Move a light boundary

Choose **Sculpt**, the Toon lighting layer and the **diffuse** coordinate. Choose a stop after the base color. Drag its boundary onto the part of the sphere where you want the new transition. Rotate the light to check the response.

| Coordinate | What the gesture measures | Effect |
| --- | --- | --- |
| diffuse | Positive alignment between the surface normal and the key light | Multiplies the underlying color |
| highlight | Positive alignment between the reflected light and viewing direction | Adds a reflection |
| rim | One minus facing toward the camera, clamped to the unit interval | Adds light toward the silhouette |

The base color holds until the first transition. **Insert stop** adds another boundary between neighbors. **step** switches at the stop, **linear** interpolates and **smooth** eases the transition. Width extends backward from the boundary and stops at the previous edge. A zero width produces a step.

**Open response graph** reveals the local function. The original graph stays available inside it. Sculpting replaces a matching stock lighting response or composes with a custom function's result. Other calls to shared effects retain their original graph. Editing generated math by hand protects that branch from later gesture replacement. Use a fresh layer to sculpt another response. If a gameplay input drives a stock control that sculpting would disconnect, edit the input first.

## Paint a reflection

Choose **Paint** and select the Painted highlight layer. Drag on the mesh to reveal the effect only under the brush. Each layer owns its own strokes. An existing graph mask multiplies the painted coverage.

- **Radius** measures a fraction of the UV tile. **Spacing** measures the distance between stamps in radii.
- **Hardness** adjusts the solid center of the stamp. **Strength** controls how much one stroke adds or removes.
- Enable **Erase** to reduce coverage. Select a previous stroke and choose **Load brush from stroke** or change the settings and click **Apply brush**. Delete the last stroke to restore the original mask connection.

- Enable **Pen pressure** on platforms that supply stylus input. Pressure scales stroke strength from zero to full.
- Use **Wrap U** to continue a stroke across the left and right edges of the atlas, or **Wrap V** to cross the top and bottom. Enable both to paint across a corner. A stroke follows the shorter path across a wrapped seam within the same UV chart. Wrapping spans the whole atlas. Brush and eraser strength apply once where copies overlap.

## Select the UV tiles and resolution

Choose **Fit to mesh** to cover the UVs used by the preview mesh. Studio ignores unreferenced vertices, rounds outward to tile boundaries and reduces the selected resolution if necessary. Alternatively, enter the integer lower-left tile in **UV origin** and the columns and rows in **Tiles U / V**. A grid starting at `[-1, 0]` with dimensions `[3, 1]` covers U from −1 to 2 and V from 0 to 1. Mesh UVs stay in their original coordinates.

**Texels / tile** offers powers of two from 128 through 4096. A mask can use up to four texture pages of 4096 × 4096 texels each. A 2 × 2 grid or a row of four tiles can keep full 4096 resolution on every tile. The inspector shows the page count. Each page adds one texture binding and a sample, with a shared sampler setting. Smaller grids still use a single texture.

Changing resolution replays the original UV gestures. Shrinking the region cannot discard a point from an existing stroke. To move a region, expand it first or use **Fit to mesh**. With one tile at the default origin the graph preserves the original repeating texture sampling. Multi-tile or offset grids add a UV transform and contribute zero coverage outside their bounds.

Studio splits gestures when they cross a chart boundary and clips each stamp, including the eraser, to the touched chart. A chart consists of triangles joined along shared indexed edges. A stroke keeps its footprint when you change the brush, reopen the material or switch preview meshes. Resizing remaps existing footprints at their original precision. Paint new details at the target resolution for the best edge accuracy.

Each mask stores replayable strokes and linear grayscale PNG pages in the material. Older masks default to 256 × 256. Studio processes high-resolution strokes in the background. Appending a stroke recompresses only changed 32-row strips and sends the edited rectangle of each affected page to the live preview. A resize, undo or skipped update can require a full page refresh.

Islands smaller than one texel can be missed. Shared UVs repeat marks on overlapping surfaces, with the first triangle in index order resolving ambiguous texels. Missing or collapsed UVs need a different mesh or a new unwrap. A mesh over 524,288 triangles or exceeding the chart inspection budget needs a simpler preview mesh.

## Repeat an edit through Lua

```lua
local m = kaiju.material
m.create{preset="toon-glass"}
m.response{lighting={
    layer="layer.toon", axis="diffuse",
    stops={
        {position=0, color={0.12,0.22,0.4}, mode="step"},
        {position=0.6, width=0.08, color={1,0.9,0.75}, mode="smooth"}
    }
}}
m.paint{mask={
    layer="layer.highlight", resolution=1024,
    origin={0,0}, tiles={2,1},
    strokes={{
        points={{0.4,0.52},{0.6,0.58}}, pressure={0.3,1},
        radius=0.07, spacing=0.2, hardness=0.6, strength=1
    }}
}}
m.preview{}
```

By default the paint operation replaces the complete stroke list for that layer. Retain the opaque `chart` string on previously projected strokes. Explicit UV strokes without a chart paint across the selected grid. Set `wrapU=true`, `wrapV=true` or both on a stroke and use `pressure` for a strength multiplier in [0, 1] per point. A mask holds up to 1,024 strokes and 65,536 points, with a work budget for large or closely spaced stamps.

To extend the existing mask without resending earlier strokes, use `mode="append"`. Use `mode="resize"` with a resolution and optional `origin` and `tiles` to replay the same strokes on a new grid. Inspect `m.current{compact=true}.masks` for the dimensions and page parameter IDs in row-major order. Preserve the draft revision and respect layer locks. For example, after opening the previous material in a fresh script, run the following before preview.

```lua
local m = kaiju.material
local d = m.current()
local change = m.paint{revision=d.revision, mode="append", mask={
    layer="layer.highlight",
    strokes={{points={{1.2,0.4}},radius=0.04,spacing=0.25,hardness=0.5,strength=1}}
}}
m.paint{revision=change.revision, mode="resize", mask={layer="layer.highlight",resolution=2048}}
m.preview{}
```

Use [gameplay responses](../engine/material_responses.md) to animate other exposed controls.
