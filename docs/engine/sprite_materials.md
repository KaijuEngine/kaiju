# Sprite materials

Open **Material Studio** and search the material library for **Sprite**. Choose a preset and preview it on **Plane**. Use **Choose texture** to preview representative artwork. **Controls** exposes the inputs, **Graph** edits the shader, and **Explore** lets you test a response. Save the material in Content. In Stage, select the entity and set **Material** on **Sprite Renderer** or **Tile Layer**. Leaving the field empty keeps the standard ordered sprite renderer.

The renderer replaces the first sampler (`baseMap` on these presets) with the current image. This works with a whole texture, an animated clip, a layered sprite or tiles in a sheet. Other sampler slots come from the saved material. For a mask or normal map, use artwork with the same layout as the color sheet.

## Pick a starting graph

| Preset ID | Effect and controls |
| --- | --- |
| `sprite-unlit` | Multiply the image by `tint`, `opacity` and the sprite's vertex color. |
| `sprite-lit` | Use [2D lighting](lighting2d.md) with a flat normal. `lightMix` blends in the lighting. |
| `sprite-normal` | Sample `normalMap` for relief. The tangent axes follow the final UV orientation, including tile rotations and flips. |
| `sprite-palette` | Replace colors within `tolerance` of `key` with `replacement`. Colors are linear RGB. |
| `sprite-outline` | Trace an inner edge along transparent pixels. Set `ink` and the neighbor distance `width` in frame units. |
| `sprite-silhouette` | Replace the image color with `fill`, retaining alpha. |
| `sprite-mask` | Multiply opacity by the red channel of `maskMap`. |
| `sprite-dissolve` | Increase `progress` to remove pixels. `scale` controls the noise pattern. |
| `sprite-wipe` | Increase `progress` to reveal the image from the left. `feather` sets the soft edge width. |
| `sprite-distortion` | Animate horizontal displacement with `strength`, `speed` and `frequency`. |
| `sprite-pixel` | Quantize the sample positions to `blocks` per axis. |

Each preset includes `tint`, `opacity` and a `fade` response. A fade of 0 sets opacity to 1, and 1 sets it to 0. Stage supplies the component's numeric sorting layer for `spriteLayer` in lighting graphs. Keep the `sprite_uv` node connected and the blend setting transparent to retain ordered alpha blending with standard sprites. This operation supplies local UVs and maps fragment texture samples back to the signed atlas rectangle with a half-texel inset. Each patch of a nine-slice has its own rectangle. Repeating camera backgrounds use the standard material.

## Vary one instance

Use **Material Parameters** to override graph controls by ID, for example `{"tint":[1,0.7,0.4],"progress":0.75}` on a wipe. Use **Material Responses** for gameplay inputs, for example `{"fade":0.2}`. Enter JSON objects in Details. Empty fields inherit the graph defaults. Responses run after parameter overrides and can replace values on their target tracks.

Use the optional `$parts` object in either field to address stable layer IDs or tile IDs. This example gives every tile a cool tint and makes the tile named by ID `stone` warmer.

```json
{
  "tint": [0.7, 0.8, 1],
  "$parts": {
    "stone": {"tint": [1, 0.9, 0.7]}
  }
}
```

Local settings take precedence within each field. A tile ID affects all occurrences in that Tile Layer. Contiguous tiles with the same override key share a draw within their original batch. Alternating keys increase draw counts to preserve overlap order. A brush preview spanning different keys shows the base settings. Project validation also checks IDs on invisible layers and tiles outside the camera.

## Automate a wipe

Create the material in one [Lua request](automation.md) with save permission.

```lua
local m = kaiju.material
local draft = m.create{preset="sprite-wipe", name="Reveal"}
m.patch{revision=draft.revision, edits={{op="set", id="progress", value=0.75}}}
m.save{path="Content/Reveal.material"}
```

In a separate request, use the saved material ID and pass the overrides as tables. Replace the texture path with a project image.

```lua
local m = kaiju.material.open{path="Content/Reveal.material"}
local s = kaiju.stage.current()
s:create("sprite", {name="Portrait", fields={
    Texture="Content/Portrait.png",
    Material=m.id,
    MaterialParameters={tint={1,0.7,0.4}},
    MaterialResponses={fade=0.2}
}})
return kaiju.project.validate()
```

Use the actual Stage viewport, camera preview or Play to inspect shader effects. The lightweight headless material preview samples the first texture and does not execute the graph.
