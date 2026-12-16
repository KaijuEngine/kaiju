package visibility

import (
	"strconv"
	"testing"

	"kaijuengine.com/matrix"
)

// One frame consists of one target test from each observer. The same
// horizontal geometry is used in both dimensions. No slices are built or
// projected inside the measured loops.
func BenchmarkObservers(b *testing.B) {
	var boxes [128]Box3D
	for i := range boxes {
		x, z := matrix.Float(i%16)*6-46, matrix.Float(i/16)*12-45
		boxes[i] = Box3D{Min: matrix.Vec3{x, -2, z}, Max: matrix.Vec3{x + 2, 2, z + 2}}
	}
	var edges [4 * len(boxes)]Segment
	SliceXZ(0, nil, boxes[:], edges[:])
	flat := NewScene2D(edges[:])
	world := NewScene3D(nil, boxes[:])
	for _, count := range []int{1, 10, 100, 1000, 10000} {
		name := strconv.Itoa(count)
		viewers := make([]View3D, count)
		planar := make([]View2D, count)
		for i := range viewers {
			a := matrix.Float(i) * 2.4
			p := matrix.Vec3{matrix.Cos(a), 0, matrix.Sin(a)}.Scale(matrix.Float(16 + i%32))
			viewers[i] = View3D{Origin: p, Direction: p.Negative(), Up: matrix.Vec3Up(), Range: 64, HorizontalFOV: 100, VerticalFOV: 75}
			planar[i] = View2D{Origin: p.XZ(), Direction: p.Negative().XZ(), Range: 64, FOV: 100}
		}
		b.Run("3D/"+name, func(b *testing.B) {
			b.ReportAllocs()
			total := 0
			for b.Loop() {
				for _, view := range viewers {
					if Test3D(world, view, matrix.Vec3{}) {
						total++
					}
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(count), "ns/observer")
			b.ReportMetric(float64(total)/float64(b.N), "visible/frame")
		})
		b.Run("2D/"+name, func(b *testing.B) {
			b.ReportAllocs()
			total := 0
			for b.Loop() {
				for _, view := range planar {
					if Test2D(flat, view, matrix.Vec2{}) {
						total++
					}
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(count), "ns/observer")
			b.ReportMetric(float64(total)/float64(b.N), "visible/frame")
		})
	}
}
