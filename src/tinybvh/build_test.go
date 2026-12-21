package tinybvh

import (
	"math/rand/v2"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

var builderCases = []struct {
	name    string
	builder Builder
}{
	{"SAH", SAH}, {"FullSweep", FullSweep}, {"Spatial", Spatial}, {"Bonsai", Bonsai}, {"BonsaiHQ", BonsaiHQ}, {"HPLOC", HPLOC},
	{"Presplit", Presplit}, {"Quick", Quick},
}

func TestQuickMidpoint(t *testing.T) {
	// Y and Z tie for longest extent. TinyBVH falls back to X, with
	// centers exactly on the midpoint going to the right child.
	boxes := []Bounds{
		{matrix.Vec3{1, 0, 0}, matrix.Vec3{1, 1, 1}},
		{matrix.Vec3{0, 3, 3}, matrix.Vec3{0, 4, 4}},
		{matrix.Vec3{2, 3, 3}, matrix.Vec3{2, 4, 4}},
	}
	b, err := NewAABB(boxes, Options{Builder: Quick})
	if err != nil {
		t.Fatal(err)
	}
	checkBuiltTree(t, b)
	if len(b.nodes) != 5 || b.nodes[1].Count != 1 || b.prim[0] != 1 || b.nodes[2].Min[0] != 1 {
		t.Fatalf("unexpected split: %+v, indices %v", b.nodes, b.prim)
	}
	for i := range boxes {
		boxes[i] = boxes[0]
	}
	b, err = NewAABB(boxes, Options{Builder: Quick, LeafSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	checkBuiltTree(t, b)
	if len(b.nodes) != 1 || b.nodes[0].Count != 3 {
		t.Fatalf("coincident centroids should stay in one leaf: %+v", b.nodes)
	}
}

func buildFixture(n int) []matrix.Vec3 {
	rng := rand.New(rand.NewPCG(3, 7))
	out := make([]matrix.Vec3, 0, n*3)
	for i := range n {
		x, y, z := matrix.Float(rng.Float64()*100), matrix.Float(rng.Float64()*100), matrix.Float(rng.Float64()*10)
		w := matrix.Float(3)
		if i%31 == 0 {
			w = 50
		}
		out = append(out, matrix.Vec3{x, y, z}, matrix.Vec3{x + w, y + 1, z}, matrix.Vec3{x + 1, y + w, z + 1})
	}
	return out
}

func checkBuiltTree(t *testing.T, b *BVH) {
	t.Helper()
	if b.Depth() > 95 || !b.spatial && len(b.prim) != b.PrimitiveCount() || len(b.prim) > 3*b.PrimitiveCount()/2 {
		t.Fatalf("depth=%d, refs=%d, inputs=%d", b.Depth(), len(b.prim), b.PrimitiveCount())
	}
	seen := make([]bool, len(b.nodes))
	ids := make([]bool, b.PrimitiveCount())
	next := uint32(0)
	var check func(uint32)
	check = func(i uint32) {
		if seen[i] {
			t.Fatalf("repeat node %d", i)
		}
		seen[i] = true
		n := b.nodes[i]
		if !n.Bounds().valid() {
			t.Fatalf("invalid node %+v", n)
		}
		if n.Count == 0 {
			if n.LeftFirst <= i {
				t.Fatalf("incorrect order %d: %+v", i, n)
			}
			for j := n.LeftFirst; j <= n.LeftFirst+1; j++ {
				child := b.nodes[j].Bounds()
				if mergeBoxes(n.Bounds(), child) != n.Bounds() {
					t.Fatalf("node %d %+v outside parent %d %+v", j, child, i, n)
				}
				check(j)
			}
			return
		}
		if n.LeftFirst != next {
			t.Fatalf("non-contiguous refs %d, expected %d", n.LeftFirst, next)
		}
		for _, id := range b.prim[next : next+n.Count] {
			ids[id] = true
			if !b.spatial && mergeBoxes(n.Bounds(), b.primitiveBounds(id)) != n.Bounds() {
				t.Fatalf("primitive %d outside leaf %d", id, i)
			}
		}
		next += n.Count
	}
	check(0)
	if int(next) != len(b.prim) || slices.Contains(ids, false) || slices.Contains(seen, false) {
		t.Fatal("unused nodes, references or primitives")
	}
}

func TestBuilderDeterminism(t *testing.T) {
	v := buildFixture(2603)
	for _, tc := range builderCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{Builder: tc.builder, Workers: 1}
			a, err := New(v, nil, opts)
			if err != nil {
				t.Fatal(err)
			}
			checkBuiltTree(t, a)
			opts.Workers = 4
			b, err := New(v, nil, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(a.nodes, b.nodes) || !slices.Equal(a.prim, b.prim) {
				t.Fatal("tree varies with worker count")
			}
			if b.spatial && len(b.prim) == b.PrimitiveCount() {
				t.Fatal("expected some split triangles")
			}
			old := b.SAHCost()
			b.Optimize(8)
			a.Optimize(8)
			if !slices.Equal(a.nodes, b.nodes) || !slices.Equal(a.prim, b.prim) {
				t.Fatal("optimized tree varies with worker count")
			}
			if tc.builder == SAH && !(b.SAHCost() < old) {
				t.Fatal("optimizer did not improve a suboptimal tree")
			}
			if b.SAHCost() > old {
				t.Fatal("optimizer raised cost")
			}
			checkBuiltTree(t, b)
			b.Compact()
			checkBuiltTree(t, b)
			// Aim at actual triangles; check the closest hit against an
			// unaccelerated Möller-Trumbore vertical cast.
			for i := 0; i < len(v); i += 87 {
				point := v[i].Add(v[i+1]).Add(v[i+2]).Scale(1.0 / 3)
				ray := Ray{Origin: matrix.Vec3{point[0], point[1], 20}, Direction: matrix.Vec3{0, 0, -1}, Limit: 25}
				want := ray.Limit
				for j := 0; j < len(v); j += 3 {
					e, f := v[j+1].Subtract(v[j]), v[j+2].Subtract(v[j])
					p := ray.Direction.Cross(f)
					d := ray.Origin.Subtract(v[j])
					q := d.Cross(e)
					den := e.Dot(p)
					u, w := p.Dot(d)/den, q.Dot(ray.Direction)/den
					if u >= 0 && w >= 0 && u+w <= 1 {
						want = min(want, q.Dot(f)/den)
					}
				}
				for _, tree := range []*BVH{a, b} {
					got, ok := tree.Intersect(ray)
					if !ok || matrix.Abs(got.T-want) > 0.0001 {
						t.Fatalf("ray %+v: got %+v hit %v, want %v", ray, got, ok, want)
					}
				}
			}
		})
	}
}

func TestBuilderDegeneracy(t *testing.T) {
	for _, tc := range builderCases {
		for _, n := range []int{1, 2, 17, 1027} {
			for _, bins := range []int{2, 64} {
				b, err := New(make([]matrix.Vec3, n*3), nil, Options{Builder: tc.builder, Bins: bins, LeafSize: 1})
				if err != nil {
					t.Fatal(err)
				}
				checkBuiltTree(t, b)
				if b.SAHCost() != 0 {
					t.Fatal("nonzero cost for coincident points")
				}
			}
		}
	}
}

func TestBuilderScratchReuse(t *testing.T) {
	var scratch BuildScratch
	var dst BVH
	v := buildFixture(2603)
	for _, n := range []int{1501, 203, 2603, 3, 2571} {
		for _, tc := range builderCases {
			opts := Options{Builder: tc.builder, Workers: 3, Layout: Layout(n % 3)}
			if err := scratch.Build(&dst, v[:3*n], nil, opts); err != nil {
				t.Fatal(err)
			}
			fresh, err := New(v[:3*n], nil, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(dst.nodes, fresh.nodes) || !slices.Equal(dst.prim, fresh.prim) {
				t.Fatalf("stale build scratch: %s with %d triangles", tc.name, n)
			}
		}
	}
}

func TestBuilderScratchAllocations(t *testing.T) {
	v := buildFixture(1073)
	for _, tc := range builderCases {
		var dst BVH
		var scratch BuildScratch
		opts := Options{Builder: tc.builder, Workers: 1}
		rebuild := func() {
			if err := scratch.Build(&dst, v, nil, opts); err != nil {
				t.Fatal(err)
			}
		}
		if allocs := testing.AllocsPerRun(3, rebuild); allocs != 0 {
			t.Errorf("%s: %g allocations per repeat build", tc.name, allocs)
		}
	}
}

// FuzzBuildTree stresses binned boundaries and coincident geometry.
// Use a small integer lattice so repeated vertices and axes are common.
func FuzzBuildTree(f *testing.F) {
	f.Add([]byte("Kaiju Engine, TinyBVH, spatial splits on a sparse lattice"))
	f.Add([]byte{0, 0, 7, 7, 0, 7, 3, 7, 7, 0, 7, 2, 7, 7, 2, 3, 0, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 9 || len(data) > 9*128 {
			return
		}
		v := make([]matrix.Vec3, 3*(len(data)/9))
		for i := range v {
			for k := range 3 {
				v[i][k] = matrix.Float(data[i*3+k] & 7)
			}
		}
		o := Options{Builder: Builder(data[0] % byte(builderCount)), LeafSize: 1, Bins: 2 + int(data[1])%63, Workers: 1}
		tree, err := New(v, nil, o)
		if err != nil {
			t.Fatal(err)
		}
		checkBuiltTree(t, tree)
		tree.Optimize(2)
		checkBuiltTree(t, tree)
	})
}

func BenchmarkBuilderReuse(b *testing.B) {
	v := buildFixture(8192)
	for _, tc := range builderCases {
		b.Run(tc.name, func(b *testing.B) {
			var dst BVH
			var scratch BuildScratch
			opts := Options{Builder: tc.builder, Workers: 1}
			if err := scratch.Build(&dst, v, nil, opts); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := scratch.Build(&dst, v, nil, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkBuilders(b *testing.B) {
	v := buildFixture(8192)
	for _, tc := range builderCases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var tree *BVH
			var err error
			for b.Loop() {
				tree, err = New(v, nil, Options{Builder: tc.builder})
				if err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(tree.SAHCost()), "SAH")
		})
	}
}
