package rendering

import (
	"fmt"
	"sync"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestRaycastSurface(t *testing.T) {
	mesh := NewMesh("steps", []Vertex{
		{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}}, {Position: matrix.Vec3{-1, 1, 0}},
		{Position: matrix.Vec3{-1, -1, 1}}, {Position: matrix.Vec3{1, -1, 1}}, {Position: matrix.Vec3{-1, 1, 1}},
	}, []uint32{0, 1, 2, 5, 4, 3})
	ray := geometry.Ray{Origin: matrix.Vec3{-.5, 0, 4}, Direction: matrix.Vec3Forward()}
	p, tri, ok := mesh.RaycastSurface(ray, 4)
	if !ok || !matrix.Vec3Approx(p, matrix.Vec3{-.5, 0, 1}) || tri[0][2] != 1 {
		t.Fatalf("expected nearest backface, got %v %v %v", p, tri, ok)
	}
	if _, _, hit := mesh.RaycastSurface(ray, 2); hit {
		t.Error("hit outside ray length")
	}
	ray.Origin[0] = .5
	if _, _, hit := mesh.RaycastSurface(ray, 4); hit {
		t.Error("bounds hit counted as surface")
	}
}

func TestSurfaceSnapshot(t *testing.T) {
	verts := []Vertex{{Position: matrix.Vec3{0, 0, 0}}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{0, 1, 0}}}
	mesh := NewMesh("surface", verts, []uint32{0, 1, 2})
	r := geometry.Ray{Origin: matrix.Vec3{.25, .25, -4}, Direction: matrix.Vec3{0, 0, 2}}
	if mesh.sky.picking.current.Load() != nil {
		t.Fatal("eager BLAS")
	}
	p, tri, ok := mesh.RaycastSurface(r, 2)
	if !ok || p != (matrix.Vec3{.25, .25, 0}) || tri[1] != verts[2].Position {
		t.Fatalf("backface at closed endpoint: %v %v %v", p, tri, ok)
	}
	if _, _, ok := mesh.RaycastSurface(r, 1.999); ok {
		t.Fatal("hit past scaled limit")
	}
	original := mesh.SurfaceBVH()
	mesh.captureVertexUpdate(verts)
	if mesh.SurfaceBVH() != original {
		t.Fatal("rebuilt identical geometry")
	}
	for i := range verts {
		verts[i].Position[2] = -2
	}
	mesh.MeshId = MeshId{vertexBuffer: testBufferHandle(0), indexBuffer: testBufferHandle(1)}
	mesh.SetPendingVertices(verts)
	if mesh.SurfaceBVH() != original {
		t.Fatal("unsubmitted update changed surface")
	}
	mesh.captureVertexUpdate(verts)
	verts[0].Position[2] = 7
	p, tri, ok = mesh.RaycastSurface(r, 1)
	if !ok || p[2] != -2 || tri[0][2] != -2 || mesh.SurfaceBVH() == original {
		t.Fatal("updated pose not visible")
	}
	h, ok := original.Intersect(tinybvh.Ray{Origin: r.Origin, Direction: r.Direction, Limit: 4})
	if !ok || h.T != 2 {
		t.Fatal("published tree changed")
	}
	if n := testing.AllocsPerRun(100, func() { mesh.RaycastSurface(r, 2) }); n != 0 {
		t.Fatalf("warm query allocated %v times", n)
	}
	if n := testing.AllocsPerRun(100, func() { verts[0].Position[2]++; mesh.captureVertexUpdate(verts) }); n != 0 {
		t.Fatalf("unqueried uploads allocated %v times", n)
	}
}

func TestSurfaceBeforeUpload(t *testing.T) {
	m := surfaceGrid(1)
	old := m.SurfaceBVH()
	verts := m.pendingVerts
	for i := range verts {
		verts[i].Position[2] = 5
	}
	m.SetPendingVertices(verts)
	if m.SurfaceBVH() == old {
		t.Fatal("first upload changed, stale surface")
	}
	p, _, ok := m.RaycastSurface(geometry.Ray{Origin: matrix.Vec3{.1, .1, 9}, Direction: matrix.Vec3Forward()}, 4)
	if !ok || p[2] != 5 {
		t.Fatalf("first upload ray hit %v %v", p, ok)
	}
}

func TestSurfaceReload(t *testing.T) {
	cache := NewMeshCache(nil, nil)
	m := cache.AddMesh(selectionFixture(t))
	first := m.SurfaceBVH()
	if first == nil || first.PrimitiveCount() != 1 {
		t.Fatal("expected only pinned root geometry")
	}
	next := NewMesh(m.key, m.virtual.vertices, m.virtual.indices)
	next.clearPendingVertices() // simulate uploaded data without a GPU
	cache.refresh = map[*Mesh]*Mesh{m: next}
	cache.ProcessPending()
	if got := m.SurfaceBVH(); got == nil || got == first || got.PrimitiveCount() != 2 {
		t.Fatal("hot reload kept root geometry")
	}
	m.setVisibilityGeometry(testVerts(), []uint32{0, 1, 9})
	if m.SurfaceBVH() != nil {
		t.Fatal("invalid topology retained previous tree")
	}
}

type surfaceBackend struct {
	frameBackend
	err error
}

func (b surfaceBackend) uploadMesh(*Mesh, []Vertex, []uint32) error { return b.err }

func TestSurfaceTopologyReplacement(t *testing.T) {
	m := surfaceGrid(1)
	first := m.SurfaceBVH()
	device := new(GPUDevice)
	device.LogicalDevice.backend = surfaceBackend{err: fmt.Errorf("rejected topology")}
	device.CreateMesh(m, m.pendingVerts, m.pendingIndexes[:3])
	if m.SurfaceBVH() != first {
		t.Fatal("failed upload replaced geometry")
	}
	device.LogicalDevice.backend = surfaceBackend{}
	device.CreateMesh(m, m.pendingVerts, m.pendingIndexes[:3])
	if m.SurfaceBVH() == first || m.SurfaceBVH().PrimitiveCount() != 1 {
		t.Fatal("indices changed without replacing surface")
	}
}

func surfaceGrid(n int) *Mesh {
	vertices := make([]Vertex, (n+1)*(n+1))
	var indices []uint32
	for y := 0; y <= n; y++ {
		for x := 0; x <= n; x++ {
			i := uint32(y*(n+1) + x)
			vertices[i].Position = matrix.Vec3{matrix.Float(x), matrix.Float(y), matrix.Float((x + y) % 7)}
			if x < n && y < n {
				j := i + uint32(n+1)
				indices = append(indices, i, i+1, j, j, i+1, j+1)
			}
		}
	}
	return NewMesh("grid", vertices, indices)
}

func TestSurfaceSharedBuild(t *testing.T) {
	m := surfaceGrid(32)
	var wg sync.WaitGroup
	var trees [12]*tinybvh.BVH
	for i := range trees {
		wg.Go(func() { trees[i] = m.SurfaceBVH() })
	}
	wg.Wait()
	for _, tree := range trees {
		if tree == nil || tree != trees[0] {
			t.Fatal("concurrent callers did not share a BLAS")
		}
	}
}

func TestSurfaceConcurrentUpload(t *testing.T) {
	m := surfaceGrid(1)
	verts := m.pendingVerts
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 100 {
			for j := range verts {
				verts[j].Position[2] = matrix.Float(i)
			}
			m.captureVertexUpdate(verts)
		}
	})
	for range 4 {
		wg.Go(func() {
			r := geometry.Ray{Origin: matrix.Vec3{.25, .25, 100}, Direction: matrix.Vec3Forward()}
			for range 200 {
				point, tri, hit := m.RaycastSurface(r, 101)
				if !hit || point[2] != tri[0][2]*.5+tri[1][2]*.25+tri[2][2]*.25 {
					t.Errorf("ray and triangle read different poses: %v %v %v", point, tri, hit)
					return
				}
			}
		})
	}
	wg.Wait()
}

// The former cluster scan provides both a reference and a performance baseline.
func clusterHit(s *skySurface, ray geometry.Ray, length matrix.Float) (matrix.Vec3, bool) {
	var point matrix.Vec3
	found := false
	best := ray.Direction.Scale(length).LengthSquared()
	for i, bounds := range s.clusters {
		if _, ok := bounds.RayHit(ray); !ok {
			continue
		}
		start := i * skyClusterIndices
		ids := s.indices[start:min(start+skyClusterIndices, len(s.indices))]
		for j := 0; j < len(ids); j += 3 {
			a, b, c := s.points[ids[j]], s.points[ids[j+1]], s.points[ids[j+2]]
			if b.Subtract(a).Cross(c.Subtract(a)).Dot(ray.Direction) > 0 {
				b, c = c, b
			}
			if p, ok := ray.TriangleHit(length, a, b, c); ok {
				if dist := p.SquareDistance(ray.Origin); dist <= best {
					best, point, found = dist, p, true
				}
			}
		}
	}
	return point, found
}

func TestSurfaceGrid(t *testing.T) {
	m := surfaceGrid(32)
	for i := range 1024 {
		r := geometry.Ray{Origin: matrix.Vec3{matrix.Float(i%32) + .2, matrix.Float(i/32) + .6, 10}, Direction: matrix.Vec3{0, 0, -.5}}
		want, hit := clusterHit(m.sky, r, 22)
		got, _, ok := m.RaycastSurface(r, 22)
		if !hit || !ok || !matrix.Vec3ApproxTo(got, want, 1e-5) {
			t.Fatalf("ray %v: %v %v, want %v %v", r, got, ok, want, hit)
		}
	}
}

func BenchmarkMeshSurface(b *testing.B) {
	for _, n := range []int{1, 32, 128} {
		m := surfaceGrid(n)
		r := geometry.Ray{Direction: matrix.Vec3{0, 0, -1}}
		m.SurfaceBVH()
		b.Run(fmt.Sprintf("%d/BLAS", 2*n*n), func(b *testing.B) {
			i := 0
			for b.Loop() {
				r.Origin = matrix.Vec3{matrix.Float(i%n) + .2, matrix.Float((i/n)%n) + .6, 10}
				m.RaycastSurface(r, 11)
				i++
			}
		})
		b.Run(fmt.Sprintf("%d/Clusters", 2*n*n), func(b *testing.B) {
			i := 0
			for b.Loop() {
				r.Origin = matrix.Vec3{matrix.Float(i%n) + .2, matrix.Float((i/n)%n) + .6, 10}
				clusterHit(m.sky, r, 11)
				i++
			}
		})
	}
}
