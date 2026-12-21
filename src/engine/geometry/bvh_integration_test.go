package geometry

import (
	"math/rand/v2"
	"testing"

	"kaijuengine.com/matrix"
)

func TestRayCandidates(t *testing.T) {
	var root *BVH
	// Insert the farther proxy first so traversal must reorder the pair.
	for _, z := range []matrix.Float{8, 4} {
		sub := NewBVH([]HitObject{AABBFromWidth(matrix.Vec3{0, 0, z}, 1)}, nil, z)
		AddSubBVH(&root, sub, nil)
	}
	ray := Ray{Origin: matrix.Vec3{1, 0, 0}, Direction: matrix.Vec3{0, 0, 2}}
	var calls int
	query := func() {
		calls = 0
		root.RayCandidates(ray, 8, func(item BVHItem, limit matrix.Float) matrix.Float {
			calls++
			if item.Data != matrix.Float(4) || limit != 8 {
				t.Fatalf("unexpected proxy target %v at limit %f", item.Data, limit)
			}
			return 2
		})
	}
	query()
	if calls != 1 {
		t.Fatalf("expected one candidate, got %d", calls)
	}
	if n := testing.AllocsPerRun(100, query); n != 0 {
		t.Fatalf("allocated %v times", n)
	}
	tests := []struct {
		x, z, limit matrix.Float
		want        int
	}{
		{1, 0, 1.5, 1}, // exact distance and parallel on slab
		{1, 0, 1.49, 0},
		{1.01, 0, 10, 0},
		{0, 4, 0, 1}, // inside
		{0, 0, 10, 2},
	}
	for _, tc := range tests {
		ray.Origin = matrix.Vec3{tc.x, 0, tc.z}
		calls = 0
		root.RayCandidates(ray, tc.limit, func(item BVHItem, limit matrix.Float) matrix.Float {
			calls++
			return limit
		})
		if calls != tc.want {
			t.Errorf("%+v got %d", tc, calls)
		}
	}
}

func TestRayCandidatesMatchLinear(t *testing.T) {
	gen := rand.New(rand.NewPCG(17, 11))
	v := func() matrix.Vec3 {
		return matrix.Vec3{matrix.Float(gen.IntN(21) - 10), matrix.Float(gen.IntN(21) - 10), matrix.Float(gen.IntN(21) - 10)}
	}
	var root *BVH
	var boxes [180]AABB
	for i := range boxes {
		boxes[i] = AABBFromWidth(v(), matrix.Float(gen.IntN(4)))
		InsertBVH(&root, boxes[i], nil, i)
	}
	for range 600 {
		ray := Ray{Origin: v(), Direction: v()}
		if ray.Direction == (matrix.Vec3{}) {
			continue
		}
		limit := matrix.Float(gen.IntN(6))
		var got [len(boxes)]bool
		root.RayCandidates(ray, limit, func(item BVHItem, l matrix.Float) matrix.Float {
			got[item.Data.(int)] = true
			return l
		})
		for i := range boxes {
			if _, ok := boxes[i].rayEntry(ray, limit); ok != got[i] {
				t.Fatalf("ray=%v limit=%g box=%v got %v want %v", ray, limit, boxes[i], got[i], ok)
			}
		}
	}
}

func TestBulkBuildAndRebuild(t *testing.T) {
	var root *BVH
	if root.Rebuild() != nil || BuildBVHFromLeaves(nil) != nil {
		t.Fatal("unexpected nonempty tree")
	}
	for _, bulk := range []bool{false, true} {
		root = nil
		const count = 256
		var proxies [count]*BVH
		for i := range proxies {
			tr := testTransform(matrix.Vec3{matrix.Float(i), 0, 0})
			sub := NewBVH([]HitObject{AABBFromWidth(matrix.Vec3Zero(), .25)}, tr, i)
			if bulk {
				var detached *BVH
				proxies[i] = AddSubBVH(&detached, sub, tr)
			} else {
				proxies[i] = AddSubBVH(&root, sub, tr)
			}
		}
		if bulk {
			if BuildBVHFromLeaves([]*BVH{proxies[0], proxies[0]}) != nil || proxies[0].Parent != nil {
				t.Fatal("aliased leaves accepted")
			}
			root = BuildBVHFromLeaves(proxies[:])
		}
		if root == nil || root.Parent != nil || BuildBVHFromLeaves(proxies[:]) != nil {
			t.Fatal("missing root or attached leaves accepted")
		}
		const moved = 47
		proxy := proxies[moved]
		proxy.Item.Transform.SetPosition(matrix.Vec3{-10, 0, 0})
		proxy.Item.HitCheck.(*BVH).Refit()
		root = root.Rebuild()
		for i, leaf := range proxies {
			node := leaf
			for depth := 0; node.Parent != nil; depth++ {
				if depth >= 16 || (node.Parent.Left != node && node.Parent.Right != node) {
					t.Fatalf("imbalanced or broken parent chain on %d", i)
				}
				node = node.Parent
			}
			if node != root {
				t.Fatalf("lost handle %d", i)
			}
		}
		ray := Ray{matrix.Vec3{-10, 0, 1}, matrix.Vec3Forward()}
		if target, _, ok := root.RayIntersect(ray, 2); !ok || target != moved {
			t.Fatalf("lost moved item: %v", target)
		}
		proxy.Item.Transform.SetPosition(matrix.Vec3{-20, 0, 0})
		proxy.Item.HitCheck.(*BVH).Refit()
		proxy.RefitUpwards()
		ray.Origin[0] = -20
		if target, _, ok := root.RayIntersect(ray, 2); !ok || target != moved {
			t.Fatalf("refit moved item: %v", target)
		}
		for _, leaf := range proxies {
			RemoveBVHNode(&root, leaf)
		}
		if root != nil {
			t.Fatal("objects remained after all proxy handles were removed")
		}
	}
}

func BenchmarkOrderedBulkBuild(b *testing.B) {
	const count = 512
	for _, method := range []string{"insert", "bulk"} {
		b.Run(method, func(b *testing.B) {
			boxes := make([]HitObject, count)
			leaves := make([]*BVH, count)
			for i := range boxes {
				boxes[i] = AABBFromWidth(matrix.Vec3{matrix.Float(i), 0, 0}, .25)
			}
			b.ReportAllocs()
			for b.Loop() {
				var root *BVH
				if method == "bulk" {
					for i, box := range boxes {
						leaves[i] = newLeaf(box, nil, nil)
					}
					root = BuildBVHFromLeaves(leaves)
				} else {
					for _, box := range boxes {
						InsertBVH(&root, box, nil, nil)
					}
				}
				if root == nil {
					b.Fatal("missing tree")
				}
			}
		})
	}
}

func TestTriangleBLAS(t *testing.T) {
	front := DetailedTriangleFromPoints([3]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}})
	back := DetailedTriangleFromPoints([3]matrix.Vec3{{0, 0, 1}, {0, 1, 1}, {1, 0, 1}})
	entries := []HitObject{back, front, front}
	tree := NewBVH(entries, nil, "hit")
	if _, ok := tree.Item.HitCheck.(*triangleMesh); !ok {
		t.Fatal("expected a shared mesh")
	}
	clone := CloneBVH(tree)
	if tree.Item.HitCheck != clone.Item.HitCheck {
		t.Fatal("duplicate mesh in cloned proxy")
	}
	ray := Ray{matrix.Vec3{.25, .25, 2}, matrix.Vec3{0, 0, -2}}
	test := func() {
		target, p, ok := tree.RayIntersect(ray, 2)
		if !ok || target != "hit" || p[2] != 0 {
			t.Fatalf("nearest front surface at ray endpoint: %v %v %v", target, p, ok)
		}
	}
	test()
	if _, _, ok := tree.RayIntersect(ray, 1.99); ok {
		t.Fatal("ignored cutoff or backface")
	}
	if n := testing.AllocsPerRun(100, test); n != 0 {
		t.Fatalf("allocated %v times", n)
	}
	tr := testTransform(matrix.Vec3{5, 0, 0})
	tr.SetScale(matrix.Vec3{-2, 4, .5})
	restored := NewTriangleBVH(clone).ToBVH(tr, "restored")
	ray.Origin = matrix.Vec3{4.5, 1, 2}
	if id, p, ok := restored.RayIntersect(ray, 2); !ok || id != "restored" || p[2] != .5 {
		t.Fatalf("mirrored backface should be visible: %v %v %v", id, p, ok)
	}
	tr.SetPosition(matrix.Vec3{4, 0, 0})
	tr.SetScale(matrix.Vec3{2, 4, 0})
	restored.Refit()
	if _, p, ok := restored.RayIntersect(ray, 2); !ok || p[2] != 0 {
		t.Fatalf("flattened instance: %v %v", p, ok)
	}
}

func TestMutableBulkBVH(t *testing.T) {
	box := AABBFromWidth(matrix.Vec3{0, 0, 3}, 1)
	tree := NewBVH([]HitObject{&box, box, box}, nil, "boxes")
	box.Center[2] = 1
	tree.Refit()
	ray := Ray{Direction: matrix.Vec3{0, 0, 1}}
	if _, p, ok := tree.RayIntersect(ray, 1); !ok || p != ray.Origin {
		t.Fatalf("refit failed: %v %v", p, ok)
	}
}

func BenchmarkRayCandidates(b *testing.B) {
	var objects []HitObject
	for x := range 64 {
		for z := range 64 {
			objects = append(objects, AABBFromWidth(matrix.Vec3{matrix.Float(x), 0, matrix.Float(z)}, .4))
		}
	}
	tree := NewBVH(objects, nil, nil)
	ray := Ray{Origin: matrix.Vec3{0, 0, -1}, Direction: matrix.Vec3{0, 0, 1}}
	b.ReportAllocs()
	for b.Loop() {
		tree.RayCandidates(ray, 100, func(item BVHItem, limit matrix.Float) matrix.Float {
			return item.HitCheck.(AABB).Center[2] + 1
		})
	}
}

func BenchmarkTriangleBLAS(b *testing.B) {
	var entries []HitObject
	for i := range 4096 {
		x, y := matrix.Float(i%64), matrix.Float(i/64)
		entries = append(entries, DetailedTriangleFromPoints([3]matrix.Vec3{{x, y, 0}, {x + 1, y, 0}, {x, y + 1, 0}}))
	}
	tree := NewBVH(entries, nil, nil)
	ray := Ray{Origin: matrix.Vec3{32.25, 32.25, 1}, Direction: matrix.Vec3Forward()}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, ok := tree.RayIntersect(ray, 2); !ok {
			b.Fatal("miss")
		}
	}
}
