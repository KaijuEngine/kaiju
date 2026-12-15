# Regenerating stock shaders

From `src`, use Go 1.27 or later, `CGO_ENABLED=0`, and the Vulkan SDK tools
on PATH. The checked-in modules were generated with SDK 1.4.335.0.

```sh
go run ./generators/spirv
go test -count=1 ./generators/spirv ./rendering/spirv
go test -count=1 -tags=debug,editor,filedrop,rawsrc ./editor/editor_embedded_content
```

The generator reads every `.shader` in
`editor/editor_embedded_content/editor_content/renderer/shaders`.
Edit stage sources, compiler flags, output names and authored properties there.
The generator replaces derived layouts, instance records for known draw types
and stage hashes from the final SPIR-V. Shared output names require identical
sources, flags, debug settings and compiled bytes. Give a different variant
its own output filename and unique shader cache name.

List extra modules with no shader definition in [prebuilt.json](prebuilt.json).
These include compute kernels and paged vertex variants with renderer-owned
layouts. The generator checks every module before writing the bundle.

If the compiled interface changed intentionally, update and inspect the
[independent SPIRV-Cross expectations](../../rendering/spirv/README.md#updating-reference-data)
and repeat the tests.

```sh
go test ./rendering/spirv -run '^TestShaderCorpus$' -update-spirv-corpus
```

The ordinary tests read committed assets. The SDK is needed only for regeneration
and optional GPU checks.

## Migrating custom shaders

Existing unversioned definitions load through the legacy metadata path.
Rebuild from source with [`shaderbuild.Build`](../../rendering/shaderbuild/build.go) to generate
`LayoutVersion: 1`. Keep the definition and its compiled stages together.
The runtime checks each stage's SHA-256 against the definition when loading it.
If they disagree, rebuild the bundle from the original sources.

For ordinary draws, locations 0–7 belong to the mesh and 8–11 hold the model
matrix. Custom instance fields start at 12. On first import, a gap after the
model requires an explicit `InstanceLayout` with the record stride and each
location's byte offset and type. These offsets are relative to `DataPointer()`.
Keep the complete host record even when optimization removes an input.

Custom skinned shaders using the old joint binding should move the read-only
joint buffer to set 0 binding 4. Binding 2 belongs to the shadow sampler array.
Recompile all affected stages together. The stock skinned PBR variant uses
`pbr_skinned` for both the shader cache key and the draw type.
