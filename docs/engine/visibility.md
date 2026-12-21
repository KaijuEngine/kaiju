# Visibility queries

Use `kaijuengine.com/engine/visibility` for geometric queries. An observer has a position, a direction, a range in world units and full angles in degrees. Mask zero includes every layer. Otherwise the view and the occluder must have at least one bit in common. A zero mask on a snapshot primitive makes it visible to every query.

| Question | API |
| --- | --- |
| Can the observer see a point? | `Test2D`, `Test3D` |
| Which targets are visible? | `QueryTargets2D`, `QueryTargets3D` return indices in input order |
| Is part of an axis-aligned box visible? | `TestBounds3D` samples the nearest point, center, face centers and corners |
| Where does a ray stop? | `scene.Cast(origin, direction, limit, mask)` returns the nearest parameter, or limit |
| Where can I draw the boundary? | `Query2D`, `QueryCorners2D`, `Query3D` |
| Can I reuse sampling directions? | `Directions2D` or `Directions3D`, then `CastDirections2D` or `CastDirections3D` |
| Which live colliders block the view? | `host.Physics().TestVisibility3D` and `QueryVisibility3D` test the current Stage |

## Query a 3D scene

The following example uses one solid box. Place trees, storage and output arrays on a long-lived game object to reuse them. Import `kaijuengine.com/matrix` and `kaijuengine.com/engine/visibility`.

```go
var scene visibility.Scene3D
var nodes [1]visibility.Node3D
walls := []visibility.Box3D{{
    Min: matrix.Vec3{-2, 0, -5},
    Max: matrix.Vec3{ 2, 2, -4},
    Mask: 1,
}}
if !scene.BuildInto(nil, walls, nodes[:], nil) {
    panic("visibility storage too small")
}

view := visibility.View3D{
    Origin: matrix.Vec3{0, 1, 0},
    Direction: matrix.Vec3Forward(),
    Up: matrix.Vec3Up(),
    HorizontalFOV: 100, VerticalFOV: 70,
    Range: 20, Mask: 1,
}
targets := []matrix.Vec3{{0, 1, -8}, {0, 5, -8}}
var ids [2]int
n := visibility.QueryTargets3D(&scene, view, targets, ids[:])
// Only the second point is above the wall along the sightline.
if n != 1 || ids[0] != 1 {
    panic("unexpected visibility")
}
```

The 3D view uses azimuth and elevation with radial distance. Direction and Up must be linearly independent. The horizontal angle can reach 360° and the vertical angle can reach 180°. Triangles are two-sided. Rays parallel to a triangle plane are ignored. An observer inside a solid box is blocked immediately. Point tests include the first surface. Sampling a box can miss a thin exposed area. Use application-specific points for precise target tests.

For visualization, `Query3D(&scene, view, columns, rows, points)` fills a row-major grid from bottom to top, left to right. Each dimension must be at least two. Use enough samples for the field of view. At 360° the seam repeats, and at 180° vertical FOV the extreme rows collapse to poles. The sampled surface can bridge depth discontinuities or miss openings between rays.

* `VolumeIndices3D(columns, rows, indices)` gives the observer-facing surface using `6*(columns-1)*(rows-1)` indices.
* To include sides, put the origin at `points[columns*rows]` and use `ClosedVolumeIndices3D(columns, rows, wrap, indices)`. Allow another `6*(columns-1)+6*(rows-1)` indices. Set wrap for 360° views.
* For repeated casts, cache unit directions while the orientation, angles and resolution stay fixed. Keep nearby rays together. Clip into a separate output slice to keep the cache intact.

## Use a native 2D scene

```go
walls := []visibility.Segment{{
    A: matrix.Vec2{-2, -4}, B: matrix.Vec2{2, -4},
}}
var scene visibility.Scene2D
var nodes [1]visibility.Node2D
var edges [1]visibility.Edge2D
if !scene.BuildInto(walls, nodes[:], edges[:]) {
    panic("visibility storage too small")
}
view := visibility.View2D{
    Direction: matrix.Vec2{0, -1}, FOV: 90, Range: 12,
}
var perimeter [97]matrix.Vec2
if n := visibility.Query2D(&scene, view, 96, perimeter[:]); n > 0 {
    host.WorldDraw(0.02).Fan(view.Origin, perimeter[:n],
        matrix.Color{1, .8, .2, .5}, matrix.Color{1, .8, .2, .15})
}
```

The fan runs counterclockwise in the chosen plane. Segment intersections at the origin and collinear rays are ignored. `QueryCorners2D` adds samples around segment endpoints. Size both its output and angle scratch to `segments+1+6*len(walls)`.

Native 2D queries have their own two-axis tree, ray packets and segment tests. For a horizontal section of 3D obstacles, call `SliceXZ(y, triangles, boxes, segments)` and build the planar tree from the resulting segments. Reserve one segment per triangle and four per box. This conversion has a cost when geometry or slice height changes. It discards height above and below the plane. Use 3D tests for sightlines that cross different elevations.

## Allocation and threading contract

* Count-returning queries report -1 on invalid sizes or insufficient output. Use slice length, not capacity. Discard partial output on error. Point tests fail closed on invalid views.
* For n primitives, `BuildInto` needs n nodes and n edges in 2D, or `max(0, 2*n-1)` nodes and one triangle data entry per triangle in 3D. Supply finite coordinates and ordered box bounds. The scene retains exclusive use of this storage. Constructors and growing `Build` calls can allocate.
* For moving obstacles call `Refit` with the same counts and order. Rebuild after large changes to restore spatial locality. Do updates between query batches. Workers can read the same snapshot with separate output and scratch buffers.
* The live Stage path uses Box3D collision filters, shape rules and transforms. Keep a `box3d.RayCastScratch` field on your game object. Pass its address to `host.Physics().TestVisibility3D(&scratch, view, target)` or `host.Physics().QueryVisibility3D(&scratch, view, columns, rows, points)`. Call from the simulation thread outside physics updates. Exclude observer and target bodies using collision categories. Physics recording may allocate. The live path performs individual physics rays and does not rebuild a snapshot.

## Reference measurements

These medians are from three runs on a Ryzen 9 7900X with Go 1.27.0 on Windows amd64. All listed benchmarks reported 0 B/op and 0 allocs/op with supplied storage. Timings include scene traversal and primitive intersections. The cached ray tests reuse directions and exclude tree construction.

| Work per operation | SIMD packets | Scalar packets with `purego` | Individual rays |
| --- | ---: | ---: | ---: |
| 1,024 cached 3D rays, 512 triangles and 512 boxes | 161.13 µs | 625.16 µs | 634.22 µs |
| 97 cached 2D rays, 2,048 segments | 16.46 µs | 24.67 µs | 36.63 µs |

With 10,000 observers looking at one point each, the serial benchmark took 1.83 ms in 3D and 1.17 ms in 2D. Both found 2,563 unobstructed views. These tests use early-out point queries. They do not generate 10,000 meshes.

### Why Scene3D keeps its own tree

Scene3D shares one origin across eight rays, precomputes direction reciprocals, and rejects subtrees using the combined masks of their primitives. This representation also lets `BuildInto` use caller-owned buffers for the first build. The engine's [TinyBVH](../../src/tinybvh/PORTING.md) mesh queries support independent origins, indexed triangles and instance masks.

The following medians compare 1,024 cached directions on the same CPU and Go version, across three runs per case. Both paths return the first surface point or range endpoint with zero allocations. The benchmark checks distances before timing and excludes construction. The triangle case uses TinyBVH's native triangle traversal. The mixed cases use custom leaves for exact solid box and per-primitive mask tests. All three favored the specialized visibility traversal on this machine.

| Geometry | Scene3D | TinyBVH bundle | Scene3D F64 | TinyBVH bundle F64 |
| --- | ---: | ---: | ---: | ---: |
| 512 triangles | 138.51 µs | 155.67 µs | 190.29 µs | 227.55 µs |
| 512 triangles and 512 boxes | 166.75 µs | 210.79 µs | 254.00 µs | 332.04 µs |
| Same mixed scene with query mask 2 | 157.35 µs | 204.33 µs | 223.34 µs | 342.45 µs |

## Verify performance

From `src`, with desktop CGO disabled, run the tests and benchmarks on the target hardware.

```sh
go test -count=1 ./engine/visibility/... ./box3d ./engine
go test -run '^$' -bench 'Visibility3D|Planar2D|Observers|Packet' -benchmem -benchtime=200ms -count=3 ./engine/visibility/... ./engine
go test -tags purego -run '^$' -bench 'Visibility3D/Dense/Cached|Planar2D/Dense/CastDirections' -benchmem -benchtime=250ms -count=3 ./engine/visibility
go test -bench '^BenchmarkVisibility3DTinyBVH$' -benchmem -benchtime=250ms -count=3 ./engine/visibility
go test -tags F64 -bench '^BenchmarkVisibility3DTinyBVH$' -benchmem -benchtime=250ms -count=3 ./engine/visibility/...
```

The packet kernels test eight rays against one bounding box, dispatching to AVX2 or SSE2 on amd64 and NEON on arm64. Other architectures and the `purego` build tag use scalar packet tests. 3D queries support both float32 and F64 packets. Benchmark the Go SIMD experiment separately on amd64 with `GOEXPERIMENT=simd` and `go test -bench ComparePacket3D -benchmem ./engine/visibility/internal/packet`. This comparison only measures the packet kernel. The scene benchmarks include tree traversal and primitive intersections.
