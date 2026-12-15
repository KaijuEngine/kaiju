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

Strokes use mesh UVs on the first tile. Studio splits gestures when they cross a chart boundary and clips each stamp, including the eraser, to the touched chart. A chart consists of triangles joined along shared indexed edges. A stroke keeps that footprint when you change the brush, reopen the material or switch preview meshes.

Each mask stores its replayable strokes and a generated 256 by 256 linear texture in the material. Footprints use the same texel grid. Islands smaller than one texel can be missed. Shared UVs repeat marks on overlapping surfaces, with the first triangle in index order resolving ambiguous texels. Missing or collapsed UVs need a different mesh or a new unwrap. A mesh over 524,288 triangles or exceeding the chart inspection budget needs a simpler preview mesh.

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
    layer="layer.highlight",
    strokes={{
        points={{0.4,0.52},{0.6,0.58}},
        radius=0.07, spacing=0.2, hardness=0.6, strength=1
    }}
}}
m.preview{}
```

The paint operation replaces the complete stroke list for that layer. Read the current source first when extending an existing mask. Retain the opaque `chart` string on previously projected strokes. Explicit UV strokes without a chart paint across the full tile. Preserve the draft revision and respect layer locks. Use [gameplay responses](../engine/material_responses.md) to animate other exposed controls.
