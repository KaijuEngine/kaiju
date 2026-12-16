package visibility

import (
	"testing"

	"kaijuengine.com/matrix"
)

func BenchmarkVisibility3D(b *testing.B) {
	v := view3D()
	v.Range = 50
	const columns, rows = 64, 16
	var directions, dst [columns * rows]matrix.Vec3
	Directions3D(v, columns, rows, directions[:])
	tris, boxes := fixture3D(512)
	for _, fixture := range []struct {
		name string
		s    *Scene3D
	}{
		{"Empty", nil},
		{"Sparse", NewScene3D(tris[:4], boxes[:4])},
		{"Dense", NewScene3D(tris, boxes)},
	} {
		s := fixture.s
		b.Run(fixture.name+"/Grid", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Query3D(s, v, columns, rows, dst[:])
			}
		})
		b.Run(fixture.name+"/Cached", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				CastDirections3D(s, v.Origin, v.Range, v.Mask, directions[:], dst[:])
			}
		})
		b.Run(fixture.name+"/ScalarRays", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for i, d := range directions {
					dst[i] = v.Origin.Add(d.Scale(s.Cast(v.Origin, d, v.Range, v.Mask)))
				}
			}
		})
	}
	s := NewScene3D(tris, boxes)
	b.Run("Point", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Test3D(s, v, matrix.Vec3{0, 0, -30})
		}
	})
	b.Run("Targets", func(b *testing.B) {
		var ids [columns * rows]int
		for i, d := range directions {
			dst[i] = v.Origin.Add(d.Scale(30))
		}
		b.ReportAllocs()
		for b.Loop() {
			QueryTargets3D(s, v, dst[:], ids[:])
		}
	})
	b.Run("Refit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			boxes[0].Max[0] += 1e-6
			s.Refit(tris, boxes)
		}
	})
	b.Run("BuildInto", func(b *testing.B) {
		data := make([]TriangleData3D, len(tris))
		nodes := make([]Node3D, 2*(len(tris)+len(boxes))-1)
		b.ReportAllocs()
		for b.Loop() {
			s.BuildInto(tris, boxes, nodes, data)
		}
	})
}
