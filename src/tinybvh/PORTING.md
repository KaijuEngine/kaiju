# TinyBVH CPU library for Kaiju

This package ports the CPU builders and query algorithms from
[TinyBVH 1.9.2, revision 58439efd](https://github.com/jbikker/tinybvh/tree/58439efd892f6738f7ffc4e7fcf3cd50ecb9a3b2).
See the [MIT notice](../../licenses/third-party/TinyBVH-MIT.txt). The upstream
entry points are in `tiny_bvh_base.h`. Kaiju builds the library with Go and
Go assembly. The C++ file in `testdata` only regenerates test fixtures.

See [mesh and scene raycasts](../../docs/engine/surface_queries.md) for
the renderer's shared BLAS, Stage queries and legacy archives.

## Query a mesh

```go
verts := []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
tree, err := tinybvh.New(verts, nil, tinybvh.Options{Layout: tinybvh.Wide8})
if err != nil {
    return err
}
ray := tinybvh.Ray{
    Origin: matrix.Vec3{.25, .25, 2}, Direction: matrix.Vec3{0, 0, -1},
    Limit: 10,
}
hit, ok := tree.Intersect(ray)
// ok is true. hit.Prim is 0, hit.T is 2, and hit.U and hit.V are .25.
```

Import `kaijuengine.com/tinybvh` and `kaijuengine.com/matrix`. An empty
index slice means consecutive groups of three vertices. Otherwise pass
three uint32 indices per triangle. Keep positions finite. The tree borrows
both slices. Edit them exclusively and refit or rebuild before querying
again. Use one tree per mesh and share it between placements.

* A ray covers `Origin + t * Direction` with `0 <= t < Limit`. Directions
  need not have unit length. Use `matrix.FloatMax` for a long ray. Zero
  directions, nonpositive limits and non-finite vectors miss.
* Both windings count. For vertices A, B, C, weights are 1−U−V, U and V.
  Equal-distance hits can choose different primitives across layouts.
  For one-sided triangle BLAS queries use `IntersectFront(ray, mirrored)`.
  Wide kernels return the signed determinant so culling happens before
  choosing the nearest accepted lane. `Ray.BoundsPair` exposes the
  inclusive SIMD sibling test to editable trees with nonadjacent nodes.
* `IsOccluded` stops at any hit. `IntersectBundle` and `IsOccludedBundle`
  process groups of eight rays with an arbitrary final tail. Supply an
  output element per ray. A miss has `Prim == NoPrimitive` in a hit bundle.
* `NewAABB` copies solid boxes. `NewCustom` takes conservative boxes and
  application callbacks. Traversal can call the exact test for any item
  in a candidate leaf, including a root leaf outside the ray interval.
  Both callbacks must check the primitive and respect the current limit.
  Omitting the occlusion callback uses the closest-hit test. `IntersectSphere`
  supports local triangles and boxes, including tangency.
* `NewTLAS` snapshots instances. Each instance references a nonempty BLAS,
  an invertible affine `matrix.Mat4` and a uint64 mask. Use
  `matrix.Mat4Identity()` for an untransformed placement. A zero mask on
  either side matches everything. Otherwise at least one bit must match.
  `Hit.Instance` indexes the original placements. Custom callbacks receive
  a local ray with the original mask, current limit and placement index in
  `Ray.Instance`. Traversal ignores any caller-supplied index. Direct BLAS
  queries use `NoInstance`. Nested TLASes are unsupported.
* Queries can run concurrently with independent outputs and thread-safe
  callbacks. Changes require exclusive access to the tree and its users.
  After modifying a BLAS, update all referencing TLASes. Keep BLASes
  bottom-level throughout their lifetime as an instance target.

## Build and maintain a tree

| Builder | Construction | Input |
| --- | --- | --- |
| SAH (default) | Binned surface-area heuristic | All |
| FullSweep | Evaluate every sorted centroid cut | All |
| Spatial | Clip and optionally unsplit references with a 50% extra reference budget | Triangles |
| Bonsai | Build mini trees by grid cell, prune, build the top tree | All |
| BonsaiHQ | Spatial partitions before mini-tree construction | Triangles |
| HPLOC | Morton ordering and hierarchical local clustering | All |
| Presplit | Dyadic cuts before binning with a 30% extra reference budget | Triangles |
| Quick | In-place midpoint split along the longest axis | All |

The zero options use eight bins, a four-primitive leaf target, unit costs,
binary traversal and up to GOMAXPROCS workers. Bins range from 2 to 64.
Leaf targets range from 1 to 64. HPLOC creates single-primitive leaves.
Quick ignores the target and stops when a midpoint split produces an
empty side or the depth limit is reached.

Use one `BuildScratch` per concurrent builder to reuse work buffers across
calls to `scratch.Build(&tree, verts, indices, opts)`. The completed tree
owns its nodes and references. Workers use disjoint ranges of temporary
storage. A single worker avoids task scheduling on small or repeated builds.

`SetLayout` converts the tree without changing primitive IDs. Binary nodes
store sibling pairs and occupy 32 bytes in the default precision. Wide4
and Wide8 retain the binary tree and additionally pack child boxes and
triangle edges in SIMD lane order. Small contiguous subtrees fit in one
leaf test. Packets always use the binary hierarchy with one ray per lane.
Traversal uses local stacks which can grow for exceptional depths.

Use `Refit`, `RefitBounds` or `UpdateInstances` for unchanged primitive
counts. Spatial, BonsaiHQ and Presplit require a rebuild. Kaiju supports
same-count TLAS updates as an extension. Rebuild after large rearrangements
if cost rises. `SAHCost` and `EPOCost` measure tree quality. EPO clips
triangles against overlapping subtrees and can be expensive. `Optimize`
searches for reinsertions in parallel, then reprices and applies them in
a deterministic order. `SplitLeafs`, `MergeLeafs` and `Compact` also refresh
the selected traversal layout.

## Implementation boundaries

* `internal/buildsimd` handles bounds reduction, bin classification,
  histogram accumulation, partitioning and parent-bound refits.
  `internal/simd` handles adjacent child tests, four- and eight-wide
  boxes and triangles, and packet tests. AMD64 uses SSE2 with AVX2
  selected by CPU features. ARM64 uses NEON. Both precisions have
  assembly kernels. Other architectures and the `purego` tag use Go.
  `Backend()` reports the query backend. Scalar control flow, callbacks,
  binary single-triangle tests and irregular tree edits remain in Go.
* `F64` selects Kaiju's double precision and keeps uint32 IDs. Input is
  limited to 2^29 primitives. This port uses Kaiju vectors and transforms,
  bounded Go workers, stable Morton sorting and a balanced fallback for
  excessively deep H-PLOC trees. BonsaiHQ shares the spatial evaluator.
  Tree shape and optimizer decisions can differ from C++.
* `MarshalBinary` and `UnmarshalBinary` store little-endian KTBVH version
  1 snapshots with a precision byte and CRC32. A snapshot includes the
  triangle data, topology and each shared BLAS once. Wide caches and
  inverse transforms are regenerated. Use `Decode` with a resolver to
  reconnect custom callbacks. The snapshot must match the build precision.
  C++ binary dumps and existing Kaiju mesh archives have distinct formats.
* The package is standalone. GPU formats, hardware tracing, voxel objects,
  experimental oriented boxes, opacity micromaps, alternative triangle
  tests, the C ABI and upstream command-line utilities are outside this port.

## Verification

Run from `src` with Go 1.27 or newer.

```sh
go test -count=1 ./tinybvh/...
go test -tags F64 -count=1 ./tinybvh/...
go test -tags purego -count=1 ./tinybvh/...
go test -tags purego,F64 -count=1 ./tinybvh/...
go test -race ./tinybvh/...
go vet ./tinybvh/...
go test -run '^$' -bench . -benchmem ./tinybvh/...
go test -run '^$' -fuzz '^FuzzBuildTree$' -fuzztime 30s ./tinybvh
go test -run '^$' -fuzz '^FuzzTraversal$' -fuzztime 30s ./tinybvh
go test -run '^$' -fuzz '^FuzzSnapshot$' -fuzztime 30s ./tinybvh
```

Set `GODEBUG=cpu.avx2=off` to exercise the AMD64 fallback. For ARM64,
execute all three packages on an ARM64 host or under emulation. The
benchmarks report time per ray for individual traversal and time per
eight rays for Bundle. Compare the same precision, input and layout.

### Upstream test coverage

The Go suite covers the five programs registered by CTest at the pinned
revision and the applicable cases in the separate C test program. Run
`go test -count=1 -run '^TestUpstream' ./tinybvh` in both the default
and `-tags F64` configurations. The latter includes the C suite's
million-unit instance translations. The `-short` flag skips the
120,000-triangle threaded build and refit case.

| Upstream source | Go test | Coverage |
| --- | --- | --- |
| `tiny_bvh_minimal.cpp` | `TestUpstreamMinimal` | 8,192 triangles, deterministic Go random stream and a linear hit check |
| `tiny_bvh_axis_ray_test.cpp` | `TestUpstreamAxisRays` | Signed zero, parallel slabs, rotated instances and shortened shadow rays |
| `tiny_bvh_double_test.cpp` | `TestUpstreamDouble*` | Sphere callbacks and indexed geometry against unindexed triangles |
| `tiny_bvh_tlas_state_test.cpp` | `TestUpstreamTLASState` | Mask, instance and distance limit in both callbacks, also tested in bundles |
| `tiny_bvh_simd_reference_test.cpp` | `TestUpstreamSIMDReference` | Wide layouts, instances, scalar build and traversal comparisons, plus the upstream disabled packet case |
| `test_tiny_bvh_c.c` | `TestUpstreamC` | Brute-force comparisons, layouts, rebuilds, refits, TLAS, bundles, custom primitives, errors, snapshots, scratch reuse and threaded builds |

The C tests use Go slices, in-memory snapshots and worker settings.
Go supports Quick and bundles on both wide layouts. C-specific checks
for raw pointer alignment and stride, handle state and precision, error
callbacks, allocator failures, thread hooks and file I/O have no direct
counterpart. Cases requiring unsupported layouts or opacity micromaps
are excluded. The SIMD reference uses scalar traversal and a separate
binning implementation. It shares spatial clipping with the Go builder.

### C++ reference fixtures

The two reference fixtures use the pinned C++ scalar implementation and
1,024 deterministic rays each. The first tests unindexed geometry. The
second tests reversed indices and a masked TLAS with shared, rotated,
translated, mirrored and nonuniformly scaled geometry. Each line records
one hit. Absence means a miss. The generator checks occlusion as well.
The Go tests compare all eight builders and three layouts against these
results with absolute tolerance 0.00002 for t, u and v.

To regenerate from `src/tinybvh` with a local checkout of the pinned
revision in `$TINYBVH`, use a C++17 compiler and disable FP contraction.

```sh
g++ -std=c++17 -O2 -ffp-contract=off -I "$TINYBVH" testdata/reference.cpp -o /tmp/tinybvh-reference
/tmp/tinybvh-reference > testdata/hits.txt
/tmp/tinybvh-reference tlas > testdata/instances.txt
```
