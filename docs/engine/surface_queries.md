# Mesh and scene raycasts

Use `Mesh.RaycastSurface` for a single visual mesh. It returns the nearest
point and the three vertices in local space. Both sides count and the
returned face points toward the ray origin. The mesh keeps its original
index order. The query includes both ends of a positive-length ray.

For repeated queries across many placements, build a top-level acceleration
structure (TLAS) over shared mesh trees (BLAS). This example returns the
placement, original triangle index and barycentric coordinates.

```go
package example

import (
    "errors"

    "kaijuengine.com/engine/geometry"
    "kaijuengine.com/matrix"
    "kaijuengine.com/rendering"
    "kaijuengine.com/tinybvh"
)

func PlaceMesh(mesh *rendering.Mesh, transforms []matrix.Mat4) (*tinybvh.BVH, error) {
    local := mesh.SurfaceBVH()
    if local == nil {
        return nil, errors.New("mesh has no resident triangle surface")
    }
    instances := make([]tinybvh.Instance, len(transforms))
    for i, world := range transforms {
        instances[i] = tinybvh.Instance{BLAS: local, Transform: world}
    }
    return tinybvh.NewTLAS(instances, tinybvh.Options{Layout: tinybvh.Wide8})
}

func Pick(scene *tinybvh.BVH, ray geometry.Ray, limit matrix.Float) (tinybvh.Hit, bool) {
    return scene.Intersect(tinybvh.Ray{
        Origin: ray.Origin, Direction: ray.Direction,
        Limit: geometry.InclusiveRayLimit(limit),
    })
}
```

The point is `ray.Point(hit.T)`. The weights on the original vertices are
`1-hit.U-hit.V`, `hit.U` and `hit.V`. The ray parameter measures distance
when direction is a unit vector. Preserve the direction's magnitude when
transforming it into local space. TinyBVH uses an exclusive upper bound.
`geometry.InclusiveRayLimit` includes contact at a positive endpoint.

## Ownership and updates

- `SurfaceBVH` lazily builds a read-only Wide8 tree. Share it across
  instances. The first query pays the construction cost. Call it ahead
  of time for heavily queried meshes. Streamed meshes query the resident
  root level. Meshes without resident triangles have no surface.
- Reacquire the tree after vertex uploads or geometry replacement. An old
  tree remains a snapshot. Pass the current trees and invertible world
  transforms to `UpdateInstances` between batches. Rebuild the TLAS if the
  number of instances changes. Never refit or repack a mesh-owned tree.
- Stage maintains an editable object tree with stable proxies. A full
  load builds its hierarchy in bulk. Moving a group refits the descendants
  and affected ancestor bounds. Surface queries visit nearby candidates
  first and narrow the ray after each triangle hit. GPU selection keeps
  using its ID pass.
- `geometry.NewBVH` groups immutable detailed triangle values into one
  local tree. Its triangle queries retain front-face culling, including
  reflected transforms. Use the query API instead of relying on one
  public tree node per triangle. Existing native and GLB triangle archives
  remain readable. `TriangleBVH.ToBVH` derives runtime data from their
  points. No asset migration is required.

Use [visibility queries](visibility.md) for masked sightlines and observer
packets. Use physics queries for colliders. Read the [TinyBVH port
notes](../../src/tinybvh/PORTING.md) for standalone builders, layouts,
threading and snapshot formats.

## Regression checks

From `src`, compare warm ray costs separately from tree construction.

```sh
go test -run '^$' -bench 'MeshSurface|RayCandidates|TriangleBLAS|OrderedBulkBuild' -benchmem ./rendering ./engine/geometry
go test -tags=debug,editor,filedrop,rawsrc -run '^$' -bench StageSurface -benchmem ./editor/editor_stage_manager
```
