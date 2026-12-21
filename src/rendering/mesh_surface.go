/******************************************************************************/
/* mesh_surface.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"sync"
	"sync/atomic"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// A published BLAS borrows immutable positions. Vertex uploads may continue
// while the editor is building or querying it. Reuse an unpublished pose for
// successive uploads and only build a new tree when someone needs it.
type surfaceCache struct {
	mu      sync.Mutex
	pose    []matrix.Vec3
	current atomic.Pointer[surfaceSnapshot]
}

type surfaceSnapshot struct {
	points []matrix.Vec3
	once   sync.Once
	tree   *tinybvh.BVH
}

func (s *skySurface) captureSurfacePose(verts []Vertex) {
	if len(verts) != len(s.points) {
		return
	}
	c := &s.picking
	c.mu.Lock()
	defer c.mu.Unlock()
	previous := c.pose
	if previous == nil {
		previous = s.points
	}
	for i := range verts {
		if verts[i].Position != previous[i] {
			if c.pose == nil || c.current.Load() != nil {
				c.pose = make([]matrix.Vec3, len(verts))
			}
			for j := range verts {
				c.pose[j] = verts[j].Position
			}
			c.current.Store(nil)
			return
		}
	}
}

func (s *skySurface) snapshot() *surfaceSnapshot {
	c := &s.picking
	v := c.current.Load()
	if v == nil {
		c.mu.Lock()
		v = c.current.Load()
		if v == nil {
			points := c.pose
			if points == nil {
				points = s.points
			}
			v = &surfaceSnapshot{points: points}
			c.current.Store(v)
		}
		c.mu.Unlock()
	}
	v.once.Do(func() {
		// A rejected surface (e.g. non-finite vertices) is unpickable.
		v.tree, _ = tinybvh.New(v.points, s.indices, tinybvh.Options{Layout: tinybvh.Wide8})
	})
	return v
}

// SurfaceBVH returns the shared, read-only mesh-local BLAS, or nil without
// valid resident triangle geometry. Streamed meshes use the pinned root LOD.
// Do not modify or refit this tree. Fetch it again after an upload or reload
// and refresh any referencing instances if the pointer changed.
func (m *Mesh) SurfaceBVH() *tinybvh.BVH {
	if m.sky == nil {
		return nil
	}
	return m.sky.snapshot().tree
}

// RaycastSurface returns the nearest hit and triangle in mesh-local space.
// Both faces count. The returned winding faces against the incoming ray.
// Length is an inclusive parameter limit, even for a non-unit local direction.
func (m *Mesh) RaycastSurface(ray geometry.Ray, length matrix.Float) (matrix.Vec3, [3]matrix.Vec3, bool) {
	surface := m.sky
	if surface == nil || !(length > 0) {
		return matrix.Vec3{}, [3]matrix.Vec3{}, false
	}
	v := surface.snapshot()
	hit, ok := v.tree.Intersect(tinybvh.Ray{
		Origin: ray.Origin, Direction: ray.Direction, Limit: geometry.InclusiveRayLimit(length),
	})
	if !ok {
		return matrix.Vec3{}, [3]matrix.Vec3{}, false
	}
	idx := surface.indices[3*hit.Prim:]
	a, b, c := v.points[idx[0]], v.points[idx[1]], v.points[idx[2]]
	if b.Subtract(a).Cross(c.Subtract(a)).Dot(ray.Direction) > 0 {
		b, c = c, b
	}
	return ray.Point(hit.T), [3]matrix.Vec3{a, b, c}, true
}
