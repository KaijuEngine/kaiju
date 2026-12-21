package tinybvh

import (
	"strconv"
	"testing"

	"kaijuengine.com/matrix"
)

// Trace a coherent raster through a tilted stack of overlapping triangles.
// Single ray benchmarks measure one ray, Bundle measures eight.
func BenchmarkTraversal(b *testing.B) {
	v := buildFixture(8192)
	rays := make([]Ray, 4096)
	for i := range rays {
		rays[i] = Ray{Origin: matrix.Vec3{matrix.Float(i%64) * 1.6, matrix.Float(i/64) * 1.6, 20}, Direction: matrix.Vec3{.01, .02, -1}, Limit: 25}
	}
	tree, err := New(v, nil, Options{})
	if err != nil {
		b.Fatal(err)
	}
	for l, name := range []string{"Binary", "Wide4", "Wide8"} {
		tree.SetLayout(Layout(l))
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				tree.Intersect(rays[i%4096])
				i++
			}
		})
		b.Run(name+"Occlusion", func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				tree.IsOccluded(rays[i%4096])
				i++
			}
		})
		b.Run(name+"Refit", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := tree.Refit(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("Bundle", func(b *testing.B) {
		var hits [8]Hit
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			tree.IntersectBundle(rays[i:i+8], hits[:])
			i = (i + 8) % 4096
		}
	})
}

// BenchmarkScale measures cold construction including Wide8 packing.
// Keep spatial density similar at each size by tiling the small scene.
func BenchmarkScale(b *testing.B) {
	for _, count := range []int{1000, 10000, 100000, 1000000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			verts := buildFixture(count)
			for i := range verts {
				tile := i / (3 * 1000)
				verts[i][0] += matrix.Float(tile%32) * 160
				verts[i][1] += matrix.Float(tile/32) * 160
			}
			for _, builder := range []Builder{SAH, Bonsai} {
				name := "SAH"
				if builder == Bonsai {
					name = "Bonsai"
				}
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					var tree *BVH
					var err error
					for b.Loop() {
						tree, err = New(verts, nil, Options{Builder: builder, Layout: Wide8})
						if err != nil {
							b.Fatal(err)
						}
					}
					b.ReportMetric(float64(tree.NodeCount()), "nodes")
					// Pick a ray through the first triangle's interior to
					// check the packed layout after each large build.
					a, c, d := verts[0], verts[1], verts[2]
					p := a.Add(c).Add(d).Scale(1.0 / 3)
					p[2] += 20
					if !tree.IsOccluded(Ray{Origin: p, Direction: matrix.Vec3{0, 0, -1}, Limit: 30}) {
						b.Fatal("missing geometry")
					}
				})
			}
		})
	}
}
