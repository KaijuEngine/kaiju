package scene_visibility

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestInvalidBounds(t *testing.T) {
	for _, p := range []Placement{
		{Center: matrix.Vec3{matrix.Inf(1), 0, 0}},
		{Extent: matrix.Vec3{0, -1, 0}},
		{Center: matrix.Vec3{0, 0, matrix.FloatMax}, Extent: matrix.Vec3{0, 0, matrix.FloatMax}},
	} {
		if _, err := Build([]Placement{p}); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	for _, count := range []int{-1, 1} {
		if _, err := BuildFrom(count, nil); err == nil {
			t.Fatalf("accepted nil source sized %d", count)
		}
	}
	empty, err := Build(nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := empty.NewView().Cull(geometry.Frustum{}); len(r.Batches) != 0 || len(r.Ranges) != 0 {
		t.Fatal(r)
	}
}

func TestAlternatingVisibility(t *testing.T) {
	// Two interleaved, sparse prototypes. Test worst-case fragmentation and
	// touch the frustum at exactly x=0, which must remain visible.
	var src []Placement
	for i := range 31 {
		for _, p := range []uint32{41, 2} {
			src = append(src, Placement{Prototype: p, Center: matrix.Vec3{-1 - matrix.Float(i%2), 0, 0}, Extent: matrix.Vec3One()})
		}
	}
	src = append(src, Placement{Disabled: true, Prototype: 5})
	idx, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	copyIDs := slices.Clone(idx.PlacementIDs())
	a, b := idx.NewView(), idx.NewView()
	size := a.StorageBytes()
	var f geometry.Frustum
	f.Planes[0].Normal[0] = 1
	clipped := a.Cull(f)
	if !slices.Equal(clipped.Batches, []Batch{{2, 0, 16, 16}, {41, 16, 16, 16}}) || len(clipped.Ranges) != 32 {
		t.Fatal(clipped)
	}
	if size != a.StorageBytes() {
		t.Fatal("view grew on first cull")
	}
	full := b.Cull(geometry.Frustum{})
	if !slices.Equal(full.Ranges, []Range{{0, 31}, {31, 31}}) {
		t.Fatal(full)
	}
	for i, r := range clipped.Ranges {
		id := idx.PlacementIDs()[r.First]
		if r.Count != 1 || id != uint32((i%16)*4+1-i/16) {
			t.Fatalf("range %d: %+v references %d", i, r, id)
		}
	}
	f.Planes[0].Dot = -1
	if r := a.Cull(f); len(r.Batches) != 0 || len(r.Ranges) != 0 {
		t.Fatal(r)
	}
	if !slices.Equal(idx.PlacementIDs(), copyIDs) {
		t.Fatal("query modified the remap")
	}
}

func fixture(t testing.TB) ([]Placement, *Index, []geometry.Frustum) {
	t.Helper()
	src := make([]Placement, 5000)
	for i := range src {
		c := matrix.Vec3{matrix.Float(i%71) - 35, matrix.Float((i*73)%53) - 26, matrix.Float(i/71) - 35}
		if i < 400 {
			c = matrix.Vec3{0, 0, -5}
		}
		src[i] = Placement{Prototype: uint32(i % 3), Disabled: i%41 == 0, Center: c, Extent: matrix.Vec3{.1, .3, matrix.Float(i%10) * .3}}
	}
	idx, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	var proj matrix.Mat4
	proj.Perspective(matrix.Deg2Rad(matrix.Float(70)), 1.7, .1, 48)
	fs := make([]geometry.Frustum, 32)
	for i := range fs {
		a := matrix.Float(i) * .2
		eye := matrix.Vec3{matrix.Cos(a) * 16, 7, matrix.Sin(a) * 16}
		v := matrix.Mat4LookAt(eye, matrix.Vec3Zero(), matrix.Vec3Up())
		fs[i].ExtractPlanes(matrix.Mat4Multiply(v, proj))
	}
	return src, idx, fs
}

func TestExactRanges(t *testing.T) {
	src, idx, fs := fixture(t)
	checkRanges(t, src, idx, fs)
}

func TestVisitCasterBounds(t *testing.T) {
	idx, err := BuildSpatiallyOrdered(4*leafSize, func(i int) Placement {
		return Placement{Center: matrix.Vec3{matrix.Float(i), 0, 0}}
	})
	if err != nil {
		t.Fatal(err)
	}
	// The plane touches only the final placement in the second leaf.
	// Expect that whole leaf and a single box for the right subtree.
	var f geometry.Frustum
	f.Planes[0].Normal[0], f.Planes[0].Dot = 1, -(2*leafSize - 1)
	var budget, count int
	visit := func(b geometry.AABB) bool {
		if count >= 2 || b.Min()[0] != matrix.Float((count+1)*leafSize) ||
			b.Max()[0] != matrix.Float((count+1)*2*leafSize-1) {
			t.Fatalf("unexpected box %d: %+v", count, b)
		}
		count++
		return true
	}
	if n := testing.AllocsPerRun(100, func() {
		budget, count = 5, 0
		if !idx.VisitCasterBounds(f, &budget, visit) || count != 2 || budget != 0 {
			t.Fatalf("received %d boxes, remaining budget %d", count, budget)
		}
	}); n != 0 {
		t.Fatalf("%g allocations per caster query", n)
	}
	budget, count = 4, 0
	if idx.VisitCasterBounds(f, &budget, visit) || count != 1 || budget != 0 {
		t.Fatal("insufficient budget must stop after the first box")
	}
	budget = 5
	if idx.VisitCasterBounds(f, &budget, func(geometry.AABB) bool { return false }) || budget != 1 {
		t.Fatal("visitor stop must prevent descent into the right subtree")
	}
}

func TestVisitCasterBoundsCoverage(t *testing.T) {
	_, idx, fs := fixture(t)
	for pose, f := range fs {
		var cover []bounds
		budget := len(idx.nodes)
		if !idx.VisitCasterBounds(f, &budget, func(b geometry.AABB) bool {
			cover = append(cover, bounds{b.Min(), b.Max()})
			return true
		}) {
			t.Fatal("complete tree budget exhausted")
		}
		for i, box := range idx.boxes {
			b := idx.PlacementBounds(uint32(i))
			if b.IntersectsFrustum(f) && !slices.ContainsFunc(cover, func(c bounds) bool {
				for axis := range 3 {
					if c[0][axis] > box[0][axis] || c[1][axis] < box[1][axis] {
						return false
					}
				}
				return true
			}) {
				t.Fatalf("pose %d missed caster %d", pose, i)
			}
		}
	}
}

func TestBuildSpatiallyOrdered(t *testing.T) {
	src, _, fs := fixture(t)
	for i := range src {
		src[i].Prototype, src[i].Disabled = 23, false
	}
	for _, count := range []int{0, 1, leafSize - 1, leafSize, leafSize + 1, 3 * leafSize, len(src)} {
		calls := 0
		idx, err := BuildSpatiallyOrdered(count, func(i int) Placement {
			if i != calls {
				t.Fatalf("read ID %d instead of %d", i, calls)
			}
			calls++
			return src[i]
		})
		if err != nil || calls != count || len(idx.PlacementIDs()) != count {
			t.Fatalf("size %d: %d calls, err %v", count, calls, err)
		}
		for i, id := range idx.PlacementIDs() {
			if int(id) != i {
				t.Fatalf("ID %d became %d", i, id)
			}
		}
		first := uint32(0)
		for _, n := range idx.nodes {
			if n.right == 0 {
				if n.first != first || n.end <= n.first || n.end-n.first > leafSize {
					t.Fatalf("invalid consecutive leaf %+v after %d", n, first)
				}
				first = n.end
			}
		}
		if int(first) != count {
			t.Fatalf("leaves cover %d of %d IDs", first, count)
		}
		checkRanges(t, src[:count], idx, fs)
	}
	for _, bad := range []Placement{{Disabled: true}, {Prototype: 1}, {Extent: matrix.Vec3{-1, 0, 0}}, {Center: matrix.Vec3{matrix.Inf(1), 0, 0}}} {
		if _, err := BuildSpatiallyOrdered(2, func(i int) Placement {
			if i == 0 {
				return Placement{}
			}
			return bad
		}); err == nil {
			t.Fatalf("accepted invalid second placement %+v", bad)
		}
	}
}

func checkRanges(t *testing.T, src []Placement, idx *Index, fs []geometry.Frustum) {
	t.Helper()
	view := idx.NewView()
	ids := idx.PlacementIDs()
	for i, f := range fs {
		seen := make([]bool, len(src))
		r := view.Cull(f)
		for _, b := range r.Batches {
			var end, count uint32
			for j, span := range r.Ranges[b.FirstRange : b.FirstRange+b.RangeCount] {
				if span.Count == 0 || j > 0 && span.First <= end {
					t.Fatalf("unmerged or overlapping ranges in batch %v", b)
				}
				end = span.First + span.Count
				count += span.Count
				for _, id := range ids[span.First:end] {
					if seen[id] || b.Prototype != src[id].Prototype {
						t.Fatalf("invalid placement %d in batch %+v", id, b)
					}
					seen[id] = true
				}
			}
			if count != b.Count {
				t.Fatalf("expected batch count %d, got %d", b.Count, count)
			}
		}
		for j, p := range src {
			box := geometry.NewAABB(p.Center, p.Extent)
			if seen[j] != (!p.Disabled && box.IntersectsFrustum(f)) {
				t.Fatalf("pose %d placement %d got visible=%t", i, j, seen[j])
			}
		}
	}
}

func BenchmarkSpatialBuild(b *testing.B) {
	src, _, _ := fixture(b)
	for i := range src {
		src[i].Prototype, src[i].Disabled = 0, false
	}
	at := func(i int) Placement { return src[i] }
	for _, build := range []struct {
		name string
		fn   func(int, func(int) Placement) (*Index, error)
	}{{"partition", BuildFrom}, {"ordered", BuildSpatiallyOrdered}} {
		b.Run(build.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := build.fn(len(src), at); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestMovingViewAllocs(t *testing.T) {
	_, idx, fs := fixture(t)
	v := idx.NewView()
	i := 0
	if n := testing.AllocsPerRun(100, func() {
		v.Cull(fs[i%len(fs)])
		i++
	}); n != 0 {
		t.Fatalf("%g allocs/cull", n)
	}
}

func TestIntersectsCells(t *testing.T) {
	// The root spans the query but its two children are on opposite sides.
	// A second prototype tests that all roots are considered.
	src := make([]Placement, 2*leafSize+1)
	for i := range src {
		src[i].Center[0] = -2
		if i >= leafSize {
			src[i].Center[0] = 2
		}
	}
	src[len(src)-1].Prototype = 1
	src[len(src)-1].Center[0] = 1
	idx, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	var f geometry.Frustum
	f.Planes[0].Normal[0], f.Planes[0].Dot = 1, .5
	f.Planes[1].Normal[0], f.Planes[1].Dot = -1, .5
	if idx.IntersectsCells(f) {
		t.Fatal("empty gap between cells was retained")
	}
	f.Planes[1].Dot = 1
	if !idx.IntersectsCells(f) {
		t.Fatal("lost second prototype touching a plane")
	}
	if n := testing.AllocsPerRun(100, func() { idx.IntersectsCells(f) }); n != 0 {
		t.Fatalf("%g allocs testing cells", n)
	}
}

func BenchmarkMovingView(b *testing.B) {
	_, idx, fs := fixture(b)
	v := idx.NewView()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		v.Cull(fs[i%len(fs)])
		i++
	}
}
