# Material language and compiler

The `kaijuengine.com/materials` package compiles a versioned
material document into typed instructions. GLSL and WGSL are separate outputs of the same
program. The compiler has no editor, device, filesystem or native shader tool dependency.
See [Material runtime](material_runtime.md) to build and render a document on Vulkan.

## Compile a material

The [Toon Glass document](../examples/materials/toon_glass.json) is a complete example.
It combines a thresholded light reflection with a Fresnel rim, increases opacity at
highlights and exposes four adjustable properties. It produces straight RGB and alpha.
The render pipeline chooses how to blend that output.

```go
import "kaijuengine.com/materials"

func shaders(data []byte, target materials.Backend) ([]materials.Source, error) {
    doc, err := materials.Decode(data)
    if err != nil {
        return nil, err
    }
    program, err := materials.Compile(doc)
    if err != nil {
        return nil, err
    }
    return program.Emit(target)
}
```

Pass `materials.GLSL{}` or `materials.WGSL{}` for standalone modules with entry point
`main`. Reuse the compiled program to emit another language. For Kaiju mesh draws use
[`materials.RendererGLSL{}`](#kaiju-mesh-shaders).

Constructing a graph in Go is also supported.

```go
doc := materials.New("Warm edge", materials.DomainUnlit)
doc.Nodes = []materials.Node{
    materials.Constant("amber", materials.Color, 1, 0.46, 0.08),
    materials.Apply("n", "normal"),
    materials.Apply("eye", "view"),
    materials.Constant("power", materials.Float, 3),
    materials.Apply("mask", "fresnel", "n", "eye", "power"),
    materials.Apply("edge", "mul", "amber", "mask"),
}
doc.Outputs["color"] = "edge"
data, err := materials.Encode(doc)
```

## Authoring contract

Version 1 uses JSON. Decode rejects unknown fields, unsupported versions and trailing
data. Encode accepts unfinished documents so tools can persist drafts. Compile checks
the entire graph, including disconnected definitions, before lowering reachable outputs.

IDs are stable local references. Use letters, digits and underscores, with dots and
dashes also permitted after the first character. Labels, roles, editor positions and
declaration order do not affect generated code. Argument order is significant.
`Operations()` lists the primitive operations in stable order. `Lookup` returns one
operation with its categories, search terms, named pins, suggested defaults, permitted
stages, capability requirements and exact signatures. `Infer` checks a proposed set of
connections. Connect every pin, including any with suggested defaults.

The document also has five structural operations.

| Operation | Meaning |
| --- | --- |
| `const` | Store a typed literal in `type` and `value`. |
| `param` | Read the material parameter identified by `ref`. |
| `input` | Read a function's named input identified by `ref`. |
| `call` | Evaluate the function identified by `ref` with positional `args`. |
| `interpolate` | Evaluate a scalar or vector argument in the vertex stage and consume it in the fragment stage. |

Define functions with typed input ports, local nodes and one typed result. Functions
may call other functions and capture document parameters. A call evaluates its inputs
only in stages that consume them. Recursive definitions and node cycles are errors.
Use `materials.Link(doc, library)` to snapshot missing functions and their transitive
dependencies from a map keyed by function ID. Local definitions win. Compile the returned
document. Retain the source document separately to resolve future library revisions.

Colors are linear RGB. Bind an sRGB view to `texture2d.srgb` and a linear data view
to `texture2d`. Sampling returns a Color or raw Vec4, respectively. Coordinate spaces
are part of the type. For example, convert a decoded tangent normal to world space with
`transform_normal` and the tangent-to-world basis before using it for reflection.
The caller supplies unit normals and valid mathematical inputs.

### Extrusion and polar coordinates

`object_normal` returns the unit mesh normal (`normal.object`) before skinning
and world transforms. To extrude a mesh, connect
`add(position(), mul(object_normal(), distance))` to the **position** output.
The distance is a float in mesh units. For a texture-driven distance, use
`x(sample_level(heightMap, sampler, uv(), 0))` in the vertex stage.
`sample` needs fragment derivatives. The **normal** output takes a world-space
normal, available from `normal()`.

In a fragment, `object_normal` normalizes the interpolated mesh normal.
Studio mesh bakes preserve this original direction during animation and
use `decode_object_normal` to unpack the resulting data texture.

`atan2(y, x)` returns a signed angle in radians from the positive X axis,
in the range −π to π. It returns zero at the origin. For a circular pattern
centered on UV (0.5, 0.5), subtract 0.5 from each coordinate and connect
the resulting V to **y** and U to **x**. Divide the angle by 2π and add
0.5 to map it to a texture coordinate. This operation is available in
vertex, fragment and compute graphs, including camera effects.

`polar_uv(uv)` performs that conversion in one node. Its U coordinate is
the mapped angle, with the seam on the negative X axis. V is the radius in
UV units. The center maps to (0.5, 0), the midpoint of the right edge to
(0.5, 0.5), and the point (0.5, 1) to (0.75, 0.5).

## Outputs and stages

| Domain | Required outputs | Optional outputs |
| --- | --- | --- |
| `surface`, `unlit`, `lighting`, `particle`, `decal` | `color` (linear RGB) or `surface` (shaded RGBA) | `opacity` with color, `position` in object space |
| `ui`, `post` | `color` or `surface` | `opacity` with color |
| `compute` | `value` (Vec4) | None |

Graphics domains share a mesh interface. A domain identifies the intended use for the
renderer. Lighting operations read a single supplied light. Renderer backends can
implement additional lighting models and control how they accumulate scene lights.
Compute dispatch is one-dimensional with 64 invocations per workgroup. The output
array length guards the last workgroup. `index` returns global X as f32.

Compile produces ordered, single-assignment instructions per stage. Arguments refer
to earlier instruction indices. The optimizer merges equivalent expressions, folds
finite constant arithmetic, removes unused branches and unreachable work, shares
varyings and moves a uniform rotation of the sole mesh UV consumer into the vertex
stage. Vertex output `uv` replaces the default UV channel in that case.
A constant `select` removes the unused side. A dynamic `select` evaluates both sides.
Expansion is limited to 100,000 node evaluations per document.

Use `errors.As` with `*materials.Diagnostic` for structured errors. Paths identify
the affected ID and include call sites for inlined functions. Each source maps
one-based line numbers to authoring paths. Shared expressions can have several
origins. For example, the nested threshold in Toon Glass maps to
`nodes/spec/glint/stroke/ink/band`.

## Resource layout

The standalone GLSL and WGSL backends use the following contract. Vulkan sets correspond to WGSL
groups. `Program.Reflection` contains only live material bindings, offsets, sizes,
defaults, additional varyings and required capabilities. `Module.RendererInputs()`
identifies the renderer resources each stage uses.

| Group | Binding | Purpose |
| --- | --- | --- |
| 0 | 0 for graphics, 1 for compute | Material uniforms when present |
| 0 | 0 for compute only | Runtime storage array of Vec4 results |
| 0 | From 1 for graphics, 2 for compute | Separate textures and samplers sorted by ID |
| 1 | 0 | Frame uniforms |
| 1 | 1, 2 | Scene color and depth textures as needed |
| 1 | 3 | Shared scene sampler |

Each numeric parameter begins at a 16-byte boundary. Matrices use padded 16-byte
columns. Booleans use u32 values of zero or one. `Reflection.Pack(nil)` returns
little-endian defaults, zero-filling absent values and padding. Supply overrides as
`map[string][]matrix.Float` keyed by parameter ID. Bounds in parameter metadata
describe authoring controls. They do not clamp gameplay values. The document uses
Kaiju's configured scalar precision for literal components, including integer inputs.
In the default build, use integers exactly representable in float32.

Frame offsets in bytes are model Mat4 (0), view-projection Mat4 (64), inverse-transpose
normal Mat3 (128), world eye XYZ and elapsed seconds (176), direction towards the light
(192) and linear RGB intensity (208). The last three fields are Vec4. Mesh locations
0, 1 and 2 carry object position, object normal and UV. When `Program.UsesVertexColor()`
is true, `vertex_color` adds a Vec4 mesh input at 3. The first three interstage
locations carry displaced object position, world normal and UV. Custom varying
locations begin at 3. Vertex tint follows any custom varyings. Fragment
graphs that read `object_normal` use the next available location.
Integers and booleans use flat interpolation.

## Kaiju mesh shaders

`materials.RendererGLSL` targets Kaiju's rigid and skinned world meshes in the
`surface`, `unlit` and `lighting` domains. It uses the engine's shader includes,
global uniforms and mesh bindings. The [runtime builder](material_runtime.md)
resolves includes and compiles the selected stages. Applications can inspect
the stages before building.

```go
doc := materials.StockPBR()
p, err := materials.Compile(doc)
if err != nil {
    return err
}
src, err := p.Emit(materials.RendererGLSL{
    PBR: true, Skinned: true, Blend: "masked", AlphaCutoff: 0.4,
})
```

`StockPBR()` and `StockUnlit()` return independent, editable documents.
Both multiply `baseMap` by the mesh vertex color and instance `tint`. They
decode sRGB bytes using `srgb_to_linear` and combine texture and vertex
alpha with `opacity`. The PBR document adds `normalMap`, `emissiveMap`
and `ormMap` (R occlusion, G roughness, B metallic). Its numeric multipliers
are `emissive`, `occlusion`, `roughness` and `metallic`. The shared sampler
parameter is `linear`.

Choose `Blend` from `opaque` (default), `masked` (default cutoff 0.5),
`additive` (One, One RGB) and `transparent` (weighted order-independent
transparency). Set `TwoSided` to draw both faces. See
[mesh settings](material_edits.md#controls-and-renderer). Only the transparent
pass may sample opaque scene color and depth at the UV supplied to
`scene_color` and `scene_depth`. These reads require renderer-owned 2D
samplers at set 0, bindings 10 and 11. The other passes reject them
to prevent reading the current attachments while writing them. `Shadow`
selects directional cascade depth with a cascade index push constant.
`DepthOnly` uses camera depth. Both variants retain vertex deformation
and masked coverage. Transparent and additive surfaces cannot write depth.

For editor selection, set `Picking` on the mesh variant. This pass appends
a uint object ID to the draw record at vertex location
`12 + len(layout.Attributes)`, including any columns omitted by optimization.
It preserves skinning, vertex deformation and masked alpha rejection, then
writes the flat ID to uint output 0. Transparent and additive surfaces remain selectable
across their full geometry and require no scene textures for selection.
Use a separate pass for `Shadow` or `DepthOnly`.

For temporal anti-aliasing, `Motion` emits a separate pair of mesh stages.
`Program.VertexMotion()` reports eligibility and whether position depends
on shader time or camera position. The [runtime builder](material_runtime.md#gpu-vertex-displacement)
adds the motion stages automatically for eligible graphs.

By default the graph supplies final color. `light` uses the first active
light's incident direction and intensity. Enable `PBR` to interpret a
`surface` document's `color` as linear albedo and use the engine's
direct lighting, environment reflections, indirect lighting and shadows.
This mode accepts these optional outputs.

| Output | Type | Default |
| --- | --- | --- |
| `normal` | WorldNormal | Transformed mesh normal |
| `normal_map` | Vec4 | No map. Supply raw tangent-space normal texture bytes normalized to [0, 1]. The tangent frame uses the primary UV derivatives. |
| `roughness` | Float | 0.5 |
| `metallic` | Float | 0 |
| `occlusion` | Float | 1 |
| `emission` | Color | Black |
| `transmission` | Float | 0, thin-sheet lighting is available on masked surfaces only |

These outputs require the `surface_lighting` capability. Standalone targets
reject them so an unsupported lighting model cannot silently disappear.

`Program.RendererLayout()` describes the mesh ABI before driver optimization.
Instance inputs start at location 12 after the model matrix. Each matrix
column has a distinct ID such as `basis[1]`. Booleans use uint and colors
use vec3. Parameters consumed by the fragment stage use flat varyings.
Unique texture and sampler pairs occupy the combined sampler array at set 0,
binding 1 in sorted ID order. Kaiju's color texture assets use UNORM views.
The mesh backend decodes `texture2d.srgb` samples automatically. Use raw
`texture2d` and `srgb_to_linear` when a graph also needs the alpha channel.

## Extend and test

Implement `Backend.Name`, `Supports` and `Emit`. Call `Program.Emit` so capability
checks run before emission. The backend receives a read-only program. Map its typed
operations and stage interfaces to the target and retain source origins. To add a
portable primitive, register its signatures in `ops.go` and implement it for both
built-in targets. The operation test emits every overload for every supported stage.

Run these commands from `src` with CGO disabled.

```powershell
go test -count=1 -cover ./materials
go test -tags F64 ./materials
go test ./materials -run '^$' -fuzz FuzzDocument -fuzztime=20s
$env:KAIJU_TEST_VULKAN = '1'
go test -count=1 -v ./rendering/offscreen -run TestMaterialComputeReadback
```

### External shader validation

The Windows, Linux and macOS CI jobs compile the portable modules with
`glslc` and Naga, validate the SPIR-V and compare reflected uniform offsets
against `spirv-dis`. The compute readback test dispatches both outputs on
Vulkan and checks the resulting buffer values. Native WebGPU execution remains
outside this test. The Linux job also cross-compiles the material compiler,
material builder and renderer packages for Android ARM64.

Local tests skip external checks when a tool is missing. Set
`KAIJU_REQUIRE_SHADER_TOOLS=1` to fail the compiler tests in that case.
Install `glslc`, `spirv-val` and `spirv-dis` from the Vulkan SDK. Provide a
`naga` executable with SPIR-V output on PATH or set `NAGA_WASI` to an
absolute path to the Naga WASI CLI script. To reproduce the CI toolchain
from `src` with Node 24 and npm, run the following in PowerShell.

```powershell
$tools = Join-Path $env:TEMP ("kaiju-naga-" + [guid]::NewGuid())
Copy-Item -Recurse ../.github/scripts/naga $tools
npm.cmd ci --prefix $tools --ignore-scripts --no-audit --no-fund
$env:NAGA_WASI = Join-Path $tools 'node_modules/naga-wasi-cli/bin/naga.mjs'
$env:CGO_ENABLED = '0'
$env:KAIJU_REQUIRE_SHADER_TOOLS = '1'
$env:KAIJU_TEST_VULKAN = '1'
go test -count=1 -v ./materials ./rendering/materialbuild ./rendering/offscreen ./editor/authoring/materialstudio
```

The pinned validator lives in the temporary directory. Building the engine
and compiling materials in Go do not require Node.
