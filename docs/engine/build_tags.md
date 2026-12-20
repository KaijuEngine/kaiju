---
title: Build Tags | Kaiju Engine
---

# Build Tags
There are a few different build tags that are used by the engine to determine
what should be build from the codebase. Some will do major changes like `editor`
but others will do debugging/runtime changes.

|        Tag         | Description |
| ------------------ | ----------- |
| `editor`           | Used to build the editor, otherwise the runtime will be built |
| `debug`            | Used to enable various debug systems for the editor/runtime |
| `F64`              | Selects float64 CPU math for `matrix.Float`, vectors, transforms and matrices. The default is float32. |
| `purego`           | Selects the scalar Go matrix products for either precision. Other packages may still use assembly. |

## Matrix precision

Run these commands from `src`. Build tags are case-sensitive.

```sh
go build -tags=debug,editor,filedrop,rawsrc,F64 -o ../ ./
go test -tags=F64 ./matrix ./rendering ./registry/shader_data_registry
go test -tags=F64,purego ./matrix
go vet -tags=F64 -asmdecl ./matrix
go test -tags=F64 -run '^$' -bench 'Multiply.*SIMD$|TransformLayoutPass$' -benchmem ./matrix
```

The F64 editor passes the precision tag to component discovery, game builds
and plugin rebuilds. Use the same tag when building the game manually.
On amd64 and arm64 both precision modes use native SIMD by default. Add
`purego` to compare the same matrix operations with the scalar implementation.

Use `matrix.Float` for CPU coordinates and `matrix.FloatBits` for parsing or
formatting them. GPU vertices, uniforms, joint palettes and instance records
still use 32-bit shader words. A custom draw's `Size()` must report the
packed byte count, including the 64-byte `rendering.ShaderBaseDataSize`
model. Count a vec4 as 16 bytes even when a CPU `matrix.Vec4` occupies 32.
Keep shader fields directly after the embedded base and put CPU-only fields
after the payload. If you override `DataPointer()` to return an independent
record, supply the packed GPU bytes yourself.

Box3D positions and the rendered world matrices still have float32 precision.
F64 alone does not provide camera-relative rendering or physics origin shifts.
