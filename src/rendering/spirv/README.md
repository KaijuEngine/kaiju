# SPIR-V reflection

`kaijuengine.com/rendering/spirv` reads compiled shader interfaces using only the Go standard library. It requires no Vulkan instance, SDK, source files or native libraries. Use it on the final bytes after optimization, stripping and any other transformations.

```go
func vertexInterface(data []byte) (*spirv.Interface, error) {
    m, err := spirv.Parse(data)
    if err != nil {
        return nil, err
    }
    return m.Reflect("main", spirv.Vertex)
}
```

Use `m.EntryPoints()` to discover entry names and execution models. A parsed module owns its data and supports concurrent reads. Each reflection returns an independent snapshot. Nodes in the type graph can be shared within a snapshot. Treat them as immutable.

## Reading the result

* Inputs and outputs include built-ins. A user variable has a non-nil `Location`, including at location zero. A built-in has a non-nil `BuiltIn`. Interface blocks are flattened by member. An array of two four-column matrices spans eight locations. The outer per-vertex array of a geometry input or a tessellation interface is retained in its type but excluded from the location count.
* Descriptor bindings are ordered by set and binding. `Dimensions` represents descriptor arrays, while `Image.Arrayed` describes layers within one image. A zero count requires inspection of the dimensions for runtime or unresolved lengths. Access flags reflect explicit decorations. A storage buffer can use either the legacy `Uniform` plus `BufferBlock` encoding or the newer `StorageBuffer` plus `Block` encoding.
* A member's byte offset is relative to its parent struct. Its extent includes internal gaps between elements or major vectors. `Block.End` is an exclusive end, measured from byte zero. Host allocation size and padding may differ. A runtime tail with N elements needs space through `RuntimeOffset + N * RuntimeStride`, with overflow checks by the allocator. `PushConstants` reports full declared blocks.
* Dimensions use direct specialization defaults when available. `SpecID` identifies the external setting, including ID zero. General specialization expressions keep their result ID with `Unresolved` set. In that case the enclosing block extent is a lower bound. Check `Unresolved` before consuming sizes. Compute dimensions honor the [WorkgroupSize built-in's precedence](https://docs.vulkan.org/spec/latest/chapters/interfaces.html#interfaces-builtin-variables-workgroupsize) over LocalSize and LocalSizeId.
* Names may be empty or compiler-generated. Reflection cannot recover optimized-out inputs, vertex strides and offsets, resource ownership or authoring semantics. Keep host layout and editor property identities separate.

## Boundaries

The reader targets SPIR-V 1.0 through 1.6 for vertex, tessellation control and evaluation, geometry, fragment and compute shaders. It reads declarations, without interpreting function bodies. For versions before 1.4 it includes all declared resources for a single entry and refuses multi-entry selection. For newer modules it selects globals from the [entry point interface list](https://registry.khronos.org/SPIR-V/specs/unified1/SPIRV.html#OpEntryPoint). This list may include unused resources. Specialization constants are listed at module scope.

The decoder checks framing, supported operand shapes, IDs and referenced layout information. It skips unrecognized instructions by word count. Use `spirv-val` for full validation. Grouped decorations, untyped global variables, conditional entry points and unsupported resource types are outside the supported subset. Reflection limits type depth to 64 and expanded interface nodes to 65,536. Array lengths never drive memory allocation.

## Verification

Run from `src` with `CGO_ENABLED=0` and Go 1.27 or later.

```sh
go test ./rendering/spirv/... -count=1
go test ./rendering/spirv -cover
go vet ./rendering/spirv/...
go test ./rendering/spirv -run '^$' -fuzz FuzzParseReflect -fuzztime 60s
go test ./rendering/spirv -run '^$' -bench BenchmarkReflection -benchmem
```

Ordinary tests read the embedded renderer's SPIR-V files and the reference data in `testdata/corpus.json`. Every module must have a matching entry. The comparison covers the shared features of this corpus and SPIRV-Cross JSON. Separate tests cover built-ins, absent names, specialization, additional resource shapes, malformed inputs and layouts that the JSON does not fully describe.

### Updating reference data

Use Vulkan SDK 1.4.335.0 tools for reproducibility. From `src`, run the following command to validate each embedded module and regenerate its expected interface independently with SPIRV-Cross. Review changes to the reference data whenever shader assets change.

```sh
go test ./rendering/spirv -run '^TestShaderCorpus$' -update-spirv-corpus
```

The additional fixtures are built separately. From `src/rendering/spirv/testdata` run

```sh
glslc --target-env=vulkan1.2 resources.frag -o resources.spv
glslc layout.vert -o layout.spv
glslc -O layout.vert -o optimized.spv
glslc specialize.comp -o workgroup.spv
glslc --target-env=vulkan1.3 specialize.comp -o localsizeid.spv
spirv-as --target-env spv1.4 entries.spvasm -o entries.spv
glslc patch.tesc -o control.spv
glslc patch.tese -o evaluation.spv
glslc -g layout.vert -o debug.spv
```

Check each generated fixture with `spirv-val --target-env vulkan1.3 FILE.spv`. See [grammar generation](internal/gen/README.md) for the pinned definitions and their license.
