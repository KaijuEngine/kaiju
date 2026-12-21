package visibility

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Compare identical cached sightlines. A native triangle BLAS is a useful
// control for the mixed scene, which requires per-primitive masks and solid
// boxes. TinyBVH masks operate on instances, so use custom leaves there.
func visibilityTrees(t testing.TB, mixed bool) (*Scene3D, *tinybvh.BVH) {
	t.Helper()
	tris, boxes := fixture3D(512)
	if !mixed {
		verts := make([]matrix.Vec3, 0, 3*len(tris))
		for _, tri := range tris {
			verts = append(verts, tri.A, tri.B, tri.C)
		}
		tree, err := tinybvh.New(verts, nil, tinybvh.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return NewScene3D(tris, nil), tree
	}

	scene := NewScene3D(tris, boxes)
	bounds := make([]tinybvh.Bounds, len(tris)+len(boxes))
	for _, n := range scene.nodes {
		if n.right == 0 {
			bounds[n.slot] = tinybvh.Bounds{Min: n.Min, Max: n.Max}
		}
	}
	test := func(id uint32, ray tinybvh.Ray) (matrix.Float, matrix.Float, matrix.Float, bool) {
		d := ray.Direction
		hit := ray.Limit
		if i := int(id); i < len(tris) {
			if mask3D(tris[i].Mask)&mask3D(ray.Mask) != 0 {
				hit = scene.triangles[i].hit(ray.Origin, d, ray.Limit)
			}
		} else if box := &boxes[i-len(tris)]; mask3D(box.Mask)&mask3D(ray.Mask) != 0 {
			inv := [3]matrix.Float{inverse3D(d[0]), inverse3D(d[1]), inverse3D(d[2])}
			hit = box.entry(ray.Origin, inv, ray.Limit)
		}
		return hit, 0, 0, hit >= 0 && hit < ray.Limit
	}
	tree, err := tinybvh.NewCustom(bounds, tinybvh.Custom{Intersect: test}, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return scene, tree
}

func BenchmarkVisibility3DTinyBVH(b *testing.B) {
	for _, fixture := range []struct {
		name  string
		mixed bool
		mask  uint64
	}{
		{"Triangles", false, 0},
		{"Mixed", true, 0},
		{"Masked", true, 2},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			scene, tree := visibilityTrees(b, fixture.mixed)
			v := view3D()
			v.Range, v.Mask = 50, fixture.mask
			const columns, rows = 64, 16
			var dirs, points [columns * rows]matrix.Vec3
			var rays [columns * rows]tinybvh.Ray
			var hits [columns * rows]tinybvh.Hit
			Directions3D(v, columns, rows, dirs[:])
			for i, d := range dirs {
				rays[i] = tinybvh.Ray{Origin: v.Origin, Direction: d, Limit: v.Range, Mask: v.Mask}
			}
			cast := func() {
				tree.IntersectBundle(rays[:], hits[:])
				for i, h := range hits {
					points[i] = v.Origin.Add(dirs[i].Scale(h.T))
				}
			}
			// Verify comparable results before timing the two query paths.
			cast()
			for i, d := range dirs {
				want := scene.Cast(v.Origin, d, v.Range, v.Mask)
				if !(matrix.Abs(want-hits[i].T) <= 1e-4) {
					b.Fatalf("ray %d: Scene3D %g, TinyBVH %g", i, want, hits[i].T)
				}
			}
			b.Run("Scene3D", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					CastDirections3D(scene, v.Origin, v.Range, v.Mask, dirs[:], points[:])
				}
			})
			b.Run("TinyBVH", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					cast()
				}
			})
		})
	}
}
