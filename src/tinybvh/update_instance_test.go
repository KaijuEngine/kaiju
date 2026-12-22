package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Exercise expanding and shrinking bounds, topology changes, and switching
// between full and incremental updates on the same tree.
func TestUpdateInstance(t *testing.T) {
	mesh, err := New([]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	unit := Instance{BLAS: mesh, Transform: matrix.Mat4Identity()}
	if _, err := mesh.UpdateInstance(0, unit); err == nil {
		t.Fatal("accepted an update on a BLAS")
	}
	for _, count := range []int{1, 2, 135} {
		items := make([]Instance, count)
		for i := range items {
			items[i] = unit
			items[i].Transform.Translate(matrix.Vec3{matrix.Float(2 * i), 0, 0})
		}
		tree, err := NewTLAS(items, Options{Layout: Wide8})
		if err != nil {
			t.Fatal(err)
		}
		original := tree.nodes[0]
		for _, bad := range []Instance{{}, {BLAS: mesh}, {BLAS: tree, Transform: unit.Transform}} {
			if _, err := tree.UpdateInstance(0, bad); err == nil || tree.nodes[0] != original || tree.InstanceAt(0) != unit {
				t.Fatal("failed update was not atomic")
			}
		}
		if _, err := tree.UpdateInstance(uint32(count), unit); err == nil {
			t.Fatal("accepted invalid index")
		}
		for _, layout := range []Layout{Wide8, Binary, Wide4, Wide8} {
			if err := tree.SetLayout(layout); err != nil {
				t.Fatal(err)
			}
			if err := tree.SplitLeafs(1); err != nil {
				t.Fatal(err)
			}
			tree.Optimize(1)
			for j := range 2 * count {
				i := j % count
				items[i].Transform[13] = matrix.Float(4 + i%7)
				if j >= count {
					items[i].Transform[13] = 0
				}
				box, err := tree.UpdateInstance(uint32(i), items[i])
				if err != nil || box.Min[1] != items[i].Transform[13] {
					t.Fatal(layout, i, box, err)
				}
				ray := Ray{Origin: box.Min.Add(matrix.Vec3{.25, .25, 2}), Direction: matrix.Vec3{0, 0, -1}, Limit: 3}
				h, ok := tree.Intersect(ray)
				if !ok || h.Instance != uint32(i) || !tree.IsOccluded(ray) {
					t.Fatal("missed moved instance", layout, i, h)
				}
				ray.Origin[1] = matrix.Float(4+i%7) + .25 - items[i].Transform[13]
				if tree.IsOccluded(ray) {
					t.Fatal("old placement occupied", layout, i)
				}
			}
			if tree.nodes[0].Bounds() != original.Bounds() {
				t.Fatal("root bounds did not shrink")
			}
			if err := tree.MergeLeafs(8); err != nil {
				t.Fatal(err)
			}
			if err := tree.UpdateInstances(items); err != nil {
				t.Fatal(err)
			}
		}
		f := func() {
			items[0].Transform[13] = 1 - items[0].Transform[13]
			if _, err := tree.UpdateInstance(0, items[0]); err != nil {
				t.Fatal(err)
			}
		}
		if n := testing.AllocsPerRun(20, f); n != 0 {
			t.Fatalf("warm update allocated %g times", n)
		}
	}
}
