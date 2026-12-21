package editor_stage_manager

import (
	"fmt"
	"testing"

	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func surfaceStage(count int) (*StageManager, []*StageEntity) {
	m := new(StageManager)
	h := new(memento.History)
	h.Initialize(count + 2)
	m.Initialize(engine.NewHost("surface", nil, nil), h, nil)
	m.bulkLoading = true
	mesh := rendering.NewMesh("shared", []rendering.Vertex{{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}}, {Position: matrix.Vec3{0, 1, 0}}}, []uint32{0, 1, 2})
	for i := range count {
		e := m.AddEntityWithId(fmt.Sprint(i), "instance", matrix.Vec3{matrix.Float(i) * 3, 0, 0})
		e.StageData.Mesh = mesh
		e.StageData.Bvh = geometry.NewBVH([]geometry.HitObject{mesh.Bounds()}, &e.Transform, e)
		m.AddBVH(e)
	}
	m.finishWorldLoad()
	return m, m.Entities()
}

func TestStageSurfaceInstances(t *testing.T) {
	m, es := surfaceStage(3)
	if len(m.unindexed) != 0 || m.worldBVH == nil {
		t.Fatal("bulk load did not publish the instance tree")
	}
	back, front, off := es[0], es[1], es[2]
	r := geometry.Ray{Origin: matrix.Vec3{0, 0, 10}, Direction: matrix.Vec3{0, 0, -2}}
	front.Transform.SetPosition(matrix.Vec3{0, 0, 4})
	front.Transform.SetScale(matrix.Vec3{-2, 1, .5})
	m.RefitBVH(front)
	check := func(limit matrix.Float, want *StageEntity, z matrix.Float, accept func(*StageEntity) bool) {
		t.Helper()
		p, f, got := m.RaycastSurface(r, limit, accept)
		if got != want || p[2] != z || f[1][2] != z {
			t.Fatalf("surface %p at %v, triangle %v, want %p at z=%v", got, p, f, want, z)
		}
	}
	check(3, front, 4, nil)
	proxy := front.StageData.WorldBvh
	m.RefitWorldBVH()
	if front.StageData.WorldBvh != proxy {
		t.Fatal("rebuild invalidated proxy")
	}
	check(3, front, 4, nil)
	check(2.99, nil, 0, nil)
	check(5, back, 0, func(e *StageEntity) bool {
		if e == off {
			t.Fatal("off-ray candidate")
		}
		return e != front
	})
	front.Deactivate()
	check(5, back, 0, nil)
	front.Activate()
	m.RemoveEntityBVH(front)
	check(5, back, 0, nil)
	m.AddBVH(front)
	check(5, front, 4, nil)
	parent := m.AddEntity("group", matrix.Vec3Zero())
	front.SetParent(&parent.Entity)
	parent.Transform.SetPosition(matrix.Vec3{10, 0, 0})
	m.RefitBVH(parent)
	check(5, back, 0, nil)
	if n := testing.AllocsPerRun(100, func() { m.RaycastSurface(r, 5, nil) }); n != 0 {
		t.Fatalf("%v allocations/query", n)
	}
	m.Clear()
	check(5, nil, 0, nil)
}

func BenchmarkStageSurface(b *testing.B) {
	m, es := surfaceStage(1024)
	r := geometry.Ray{Origin: matrix.Vec3{0, 0, 10}, Direction: matrix.Vec3Forward()}
	es[0].StageData.Mesh.SurfaceBVH()
	b.Run("indexed", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			r.Origin[0] = matrix.Float(i%1024) * 3
			if _, _, hit := m.RaycastSurface(r, 20, nil); hit == nil {
				b.Fatal("miss")
			}
		}
	})
	b.Run("linear-bounds-only", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			r.Origin[0] = matrix.Float(i%1024) * 3
			n := 0
			for _, e := range es {
				box := e.StageData.Bvh.Bounds()
				if _, ok := box.RayHit(r); ok {
					n++
				}
			}
			if n != 1 {
				b.Fatalf("%d candidates", n)
			}
		}
	})
}
