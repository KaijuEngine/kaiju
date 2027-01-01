---
title: Shading | Kaiju Engine Editor
description: Documentation for shading features in the Kaiju Engine editor, covering techniques and settings.
keywords: shading, editor, kaiju, graphics, rendering
---

# Shading

Use [Material Studio](material_studio.md) in the **Materials** workspace to
create, preview and apply materials. Right-click a Studio material in
**Content** or on the **Stage** shelf and choose **Open in Materials Workspace**
to reopen its graph.

For existing native materials, shaders, shader pipelines and render passes,
**Open in editor** opens the source file in your configured code editor. Editing a
shader definition alone does not recompile its stages.

## Give each object its own shader values

Two objects can share a material and still have different tints and intensities.
For a custom shader, give the shader a unique name and leave `DrawInstanceData`
empty. The shader compiler can build the instance record from compiled vertex inputs
without a custom Go type.

Keep locations 0–7 for the mesh and 8–11 for the model matrix. Start the
custom inputs at 12 and use consecutive locations on the first build.
For example, add these declarations to a vertex shader that already takes
a model matrix at location 8.

```glsl
layout(location = 12) in vec4 tint;
layout(location = 13) in float intensity;
```

Use both inputs in the shader, for example by assigning
`vec4(tint.rgb * intensity, tint.a)` to the color passed to the fragment stage.
The compiler can remove unused inputs.

1. Build the shader with `shaderbuild.Build` to discover the compiled inputs.
   Keep the returned shader definition and SPIR-V stages together.
2. In the shader's `Properties`, set `Label` to `Tint` for `loc12`, enable
   `Color`, and set `Default` to `[1,1,1,1]`. For `loc13`, set `Label` to
   `Intensity` and `Default` to `[1]`. Set `Visible` to true for both.
3. Apply a material that uses this shader to a mesh. Duplicate the entity.
   Change the tint or intensity of either object in **Stage Details**.
   Undo and redo work on the selected object. Save the stage to keep the
   values in the game.

The editable types are `float`, `int`, `uint`, `vec2`, `vec3` and `vec4`.
Only `vec4` offers the color picker. Arrays, matrices, engine resources and
storage buffers do not produce property controls. Stock shaders and shaders
with an explicit draw type keep their Go-defined fields.

### Rebuilding a shader

The stable IDs are `loc12` and `loc13` in this example. You can rename labels
and strip debug names without disturbing saved values. Defaults initialize
new instances. Hiding a field keeps its value. If a rebuild optimizes away
a known input, the compiler marks it inactive and restores the value when the
input returns.

Keep the location and type of each existing property stable. Live reload
requires a compatible instance layout. For an incompatible change, create
a new shader and explicitly reassign the material and values.

See [Lua automation](../engine/automation.md#custom-shader-properties) for
scripted inspection and edits.
