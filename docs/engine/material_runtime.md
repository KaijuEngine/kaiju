# Material runtime

Use [gameplay responses](material_responses.md) to drive parameters with
resolved Go handles and entity fields. [Quality profiles](material_quality.md)
choose approved programs during packaging. [Vulkan diagnostics](material_diagnostics.md)
run in a disposable editor worker.

The [Materials workspace](../editor/material_studio.md) embeds editable
source in the same asset as its compiled program. It uses the builder
described below. Native materials and CLI builds without a Studio section
still require their original sources.

Build an editable [material document](material_language.md) into a Vulkan
`.material` asset with `tools/materialc`. A build contains one rigid or
skinned surface program, its instance layout, texture slots, pass and
pipeline references, plus the requested depth or editor variants.
The game loads the embedded SPIR-V and reflection through the normal
material cache. Only the build machine needs `glslc` on PATH.

## Build and load

From `src`, with CGO disabled, run any of the following.

```powershell
go run ./tools/materialc -id glass -blend transparent -picking -out Glass.material ../docs/examples/materials/toon_glass.json
go run ./tools/materialc -id leaf -blend masked -cutoff 0.45 -shadows -picking -out Leaf.material stock-pbr
go run ./tools/materialc -id hero -skinned -shadows -out Hero.material stock-pbr
go run ./tools/materialc -id sign -out Sign.material stock-unlit
go run ./tools/materialc -id glow -blend additive -two-sided -out Glow.material stock-unlit
```

Import the output as a Material or place it in the game asset database.
Keep the source document for future edits. Choose a unique, stable `-id`
per source asset. Reuse it during edits so the runtime can find the
existing program. The mesh, blending and lighting options distinguish
permutations. Use the replacement API to update an installed program.
A failed build leaves the last successfully written file in place.

Use `-pbr` for a custom surface with linear base color and engine lighting.
The built-in `stock-pbr` option enables it automatically. For a graph that
computes its own final color, such as Toon Glass, leave it off.
The stock documents are available as `materials.StockPBR()` and
`materials.StockUnlit()`. Existing native shader assets, specialized
passes and their registered Go draws can coexist with these documents.

```go
func addGlass(host *engine.Host, mesh *rendering.Mesh, assetID string) error {
    mat, err := host.MaterialCache().Material(assetID)
    if err != nil {
        return err
    }
    draw, err := mat.NewInstance()
    if err != nil {
        return err
    }
    power, err := draw.FloatParameter("rim.power")
    if err != nil {
        return err
    }
    if err := power.Set(5); err != nil {
        return err
    }
    host.Drawings.AddDrawing(rendering.Drawing{
        Material: mat, Mesh: mesh, ShaderData: draw,
        ViewCuller: &host.Cameras.Primary,
    })
    return nil
}
```

Use the project content ID for an imported asset or its database key
for file-backed content. Keep the draw for as long as the object exists.
Call `draw.Destroy()` when removing it, or link its lifetime to the
entity's destruction event.

## Values and ownership

* A material definition owns a reference to its pipeline and its default
  texture set. The render device owns passes and the shader cache owns
  live pipelines. A pipeline is specific to its program, pass and state.
* `mat.WithTexture("baseMap", tex)` returns a cached material for that
  texture set. The input material stays unchanged. A texture used with
  multiple samplers has a separate slot named `textureID:samplerID`
  for each pairing. Texture identity and order determine batching.
* `mat.NewInstance()` returns an independent model-first draw record.
  Use `draw.SetColor("tint", value)`, `draw.SetFloat("opacity", value)`,
  or the typed vector, matrix, boolean and integer setters. The color
  channels are linear RGB. Opacity is a separate scalar. Resolve a handle
  once for frequently animated values. Successful repeated writes to a
  resolved float require zero allocations.
* `draw.NewChild()` follows its parent's parameters and has its own pose,
  model, visibility and overrides. `ResetProperty(id)` restores the inherited
  value. Matrix columns are individually addressable as `basis[0]`, etc.
  Stage snapshots retain explicit overrides by ID. Parent links are live
  gameplay objects and are not serialized.
* Create one draw per object. Change parameters on the game thread before
  capture. Numeric edits require no shader compilation, pipeline creation
  or extra material group. Skinning uses the engine's joint storage at
  binding 4. Set up bones through `draw.SkinningHeader()` on skinned builds.

## Development and reload

Use `materialbuild.Build(ctx, doc, options)` from
`kaijuengine.com/rendering/materialbuild` for in-memory builds. Supply
`ID` and `IncludeDir` pointing to the renderer's GLSL source directory.
`Textures` maps texture parameter IDs to asset keys. `Filters` maps sampler
IDs to Linear or Nearest. Both override document defaults. Configure
`Skinned`, `PBR`, `Blend`, `AlphaCutoff`, `CastShadows` and `Picking` as
needed. Build away from the render loop. Pass the successful result to
`host.MaterialCache().InstallProgram(data)` and treat its contents as
immutable after installation.

For an installed program call `host.MaterialCache().ReplaceProgram(mat.Id, next)`.
For disk assets publish the new file and call
`host.MaterialCache().ReplaceMaterial(assetID)`. Use the original cache key
even when the new blend mode changes the generated shader name. Make these
calls during update, before capture, with no concurrent writes to the
instances. Device work runs synchronously on the render thread.

Code and default changes reuse the existing groups. A structural change
stages the new pipelines and prepares replacement records for registered
and pending draws. The renderer drains GPU work before swapping the
affected groups. The next frame rebuilds the corresponding streams,
shadow cascades and picking records. Expect a pause when rebuilding a
large material. Validation or pipeline failure leaves the old program
active and returns an error. A successful file save is independent of
the live swap.

Properties follow stable IDs and compatible types. Unmodified fields
inherit new defaults. Texture overrides follow sampler labels across
slot reordering. Removed and retyped property overrides are dropped and
reported in the log. Keep the same draw instance and resolved handles
for surviving fields. Recreate an old instance that had never been
registered before the structural edit. Use a fresh program ID to keep
two different versions in use at the same time.

Structural replacement supports self-contained compiled materials.
Changing skinning on a live mesh requires rebinding its skeleton.
Static instance streams cannot move to transparency. Separate objects
that share a draw record across unrelated programs before changing its
size. Preserve the picking variant for an active editor selection pass.
For code-only edits, `mat.ReloadProgram(host.ShaderCache(), next)` remains
available as a queued operation that rejects incompatible layouts.

## Renderer constraints

The mesh path supports surface, unlit and custom lighting documents.
The portable compiler also supports other domains. UI, particles, decals,
post processing and compute retain their dedicated execution paths.
The standalone WGSL backend remains available for portable output.

Directional shadow variants reuse the source pose, deformation, texture
set and cutout threshold for all three cascades. Weighted transparency
receives PBR lighting when requested and cannot cast a solid shadow.
Transparent scene reads require the current transparent pass asset and
sampleable opaque attachments. The color is the opaque HDR buffer before
transparency resolves. Depth is device depth. The graph supplies normalized
sampling coordinates. The depth sampler uses nearest filtering.

Editor builds can use the optional selection shader to reproduce the
surface's deformation and cutout. Release builds skip selection pipeline
creation. The renderer validates instance stride, attribute locations
and sampler counts against the target device. Each live scalar or vector
uses one vertex input location, and each matrix column uses one. The
model matrix occupies locations 8 through 11. Selection uses one extra
location after the parameters.

## GPU vertex displacement

When an opaque or masked graph writes `position`, the builder embeds a
motion program alongside the surface program. Rebuild or re-save existing
materials to opt in. Each [TAA view](lighting.md#viewport-anti-aliasing)
keeps its own last submitted pose. For example, two panes can preview the
same wind animation at different shader times. Vertex positions stay on the
GPU. The CPU tracks instance attributes, joint palettes and view inputs.
When the position depends on a graph's `light` node, motion uses each
pose's light positions, directions, intensities and attenuation. The
renderer uploads the prior light array once per affected view when the
lights change. Lighting used only for shading does not trigger motion.

For a handwritten material, set `MotionShader` to the asset ID of a separate
reflected shader. Pair its vertex stage with `rigid_motion.frag`. Use an
opaque, depth-writing triangle surface and the same world position calculation
in both vertex stages. The shared motion include projects each pose and
rejects history when the instance is new.

This example assumes the surface's first parameter after the model is
a float at location 12. Share the bend function with the surface stage
so both compute exactly the same depth.

```glsl
#version 460
#define VERTEX_SHADER
#define SKINNING
#include "kaiju.glsl"

vec4 motionPoint(uint recordBase, uvec2 joints, vec4 eyeTime) {
    mat4 world = skinJoint(uvec2(recordBase, 1u), 0);
    float amplitude = uintBitsToFloat(skinData[recordBase + 4u].x);
    vec3 p = Position;
    p.x += amplitude * p.y * sin(eyeTime.w + p.y);
    return world * vec4(p, 1.0);
}
#include "motion_vertex.glsl"
```

Compile with optimization so unused instance inputs are removed. The
`SKINNING` define exposes the read-only word stream at set 0, binding 4
even on rigid meshes. For skinned surfaces use `skinMatrix(joints)` as
the world transform. The function receives the corresponding camera
position in `eyeTime.xyz` and shader time in `eyeTime.w`. Read parameters
from `skinData` at `recordBase + 4` onward, one padded `uvec4` per
consecutive attribute location, including each matrix column. Use
`uintBitsToFloat` for float data. Bindings 0 and 1 provide the current
global uniforms and optional surface samplers. The motion pipeline accepts
mesh vertex inputs only and has no push constants.

For handwritten lighting-driven displacement, include `motion_light.glsl`
after `kaiju.glsl` and before `motionPoint`. In that function, read
`motionLight(recordBase, uint(i))` to get the corresponding pose's
`LightInfo` for slot `i`. Reading `lightInfos[i]` directly always returns
the current frame's light.

Both evaluations read the same mesh and texture contents. Replacing the
vertex stream or a sampled texture binding starts fresh history on that
surface. In-place uploads through `Texture.WritePixels` and `WriteMask`,
and color updates to sampled render targets, also start fresh history on
affected programmable and stock Basic and PBR surfaces. This avoids
reusing displaced pixels at their old height.
For continuous motion, animate sample coordinates on a stable height map.
Direct GPU writes outside the texture upload path require an explicit
`ResetTemporalHistory()` on the view.

Transparent passes and geometry or tessellation stages do not receive
an automatic motion program.
Keep mesh bounds large enough for the full displacement.

## Verification

Run the following from `src` on a Windows Vulkan development machine.

```powershell
$env:CGO_ENABLED = '0'
$env:KAIJU_TEST_VULKAN = '1'
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./...
go test -run '^$' -bench 'BenchmarkMaterial' -benchmem ./rendering
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=material-runtime
.\kaijuengine.com.exe -integrationtest=material-lighting
.\kaijuengine.com.exe -integrationtest=material-pbr-profile
.\kaijuengine.com.exe -integrationtest=material-studio
.\kaijuengine.com.exe -integrationtest=material-studio-view
.\kaijuengine.com.exe -integrationtest=material-studio-apply
.\kaijuengine.com.exe -integrationtest=material-character
.\kaijuengine.com.exe -integrationtest=material-audition
.\kaijuengine.com.exe -integrationtest=vfx-materials
```

The runtime probe samples the framebuffer after parameter edits, shader
reload, record resizing, reset, alpha rejection, skinning and moving a
live material to the transparent scene sampling pass.
It reads the editor object ID before and after reload and verifies the
ID disappears when the object falls below the cutout threshold.
The lighting probe compares native and generated PBR pixels, reports
opaque GPU timings and instance bytes, then changes a caster's opacity
without moving it. The VFX probe checks soft depth and blending in the
shared transparency pass. The [PBR benchmark](material_pbr_profile.md)
compares full images and GPU timings for both shadow filters.

The Studio tests use temporary projects. The workspace probe edits a
material, captures the four tabs, checks pixels and controls, then reopens
the source and tests conflict handling. The view probe checks isolated
lighting in simultaneous views. The apply probe assigns the published
asset to a Stage mesh and checks undo, redo and previous overrides.
