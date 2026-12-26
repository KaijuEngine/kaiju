// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestRigidSnapshotMatchesStreaming(t *testing.T) {
	base := Face{Points: [3]matrix.Vec3{{-.26, 0, -.4}, {0, 0, .61}, {1.1, 0, 0}}}
	tree, err := tinybvh.New(base.Points[:], nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := tinybvh.Instance{Transform: matrix.Mat4Identity(), BLAS: tree}
	b, c := a, a
	b.Transform.Translate(matrix.Vec3{.12, .01, .1})
	c.Transform.Translate(matrix.Vec3{-.14, .02, .21})
	tile := &Tile{1, 1, []uint32{0xff001122}}
	var s Scene
	var cache, persistent RigidCache
	var resident Residency
	var mapped []uint32
	for frame, ps := range [][]tinybvh.Instance{{a, b}, {a, b}, {a, b, a}, {b, a}, {c, a}, {a, c}, {c, a}, {a}} {
		if _, err := s.Update(ps); err != nil {
			t.Fatal(err)
		}
		n := len(ps)
		v, _ := Around(matrix.Vec3{}, .125, 3)
		if frame >= 6 {
			v.Center[0] = .5
		}
		if frame == 4 {
			tile.Pixels = []uint32{0xff66ffff}
		}
		materials := make([]Material, n)
		for i := range ps {
			materials[i] = Material{Base: tile, ORM: tile, Tint: matrix.Vec3{matrix.Float(frame), matrix.Float(i), 1}}
		}
		get := func(i int) (Face, MappedFace) {
			f := base
			for j := range f.Points {
				f.Points[j] = ps[i].Transform.TransformPoint(f.Points[j])
			}
			return f, MappedFace{Material: i, UV: [3]matrix.Vec2{{.1, .3}, {.2, .9}, {.32, 1}}}
		}
		reserve := func(n int) ([]uint32, error) {
			w := make([]uint32, n)
			for j := range w {
				w[j] = ^uint32(0)
			}
			return w, nil
		}
		tr := Transport{MultiBounce: true, SpatialFilter: true, DistanceFallback: true, WarmupMultiplier: 2, DenoisePasses: 3}
		ref, h, err := s.MappedTransport(n, v, 8, 1, get, materials, reserve, tr)
		if err != nil {
			t.Fatal(err)
		}
		// Compare the same allocation to a completely new streaming snapshot.
		if frame == 5 {
			mapped = nil
		}
		reuse := func(size int) ([]uint32, error) {
			if cap(mapped) < size {
				mapped = make([]uint32, size+2048)
				resident = Residency{ImmutableTiles: true}
			}
			return mapped[:size], nil
		}
		g, h2, e := s.MappedResident(n, v, 8, 1, get, materials, reuse, tr, &persistent, &resident)
		if e != nil || !slices.Equal(g.Words, ref.Words) || !slices.Equal(h.Sites, h2.Sites) {
			t.Fatalf("persistent frame %d differs: %v", frame, e)
		}
		if (frame == 0 || frame == 5) && resident.UntouchedBytes() != 0 {
			t.Fatal("skipped new storage")
		}
		if frame == 1 && resident.UntouchedBytes() != (n*19+nodeWords*tree.NodeCount()+tree.ReferenceCount()+1)*4 {
			t.Fatal("unexpected reuse", resident.UntouchedBytes())
		}
		// Simulate writes by the temporal and lighting passes.
		g.Words[g.Words[19]+6] = 0x7fc00000
		g.Words[g.Words[10]+3] = 0xffffffff
		g.Words[LightOffset] = 77
		calls := 0
		got, k, err := s.MappedRigid(n, v, 8, 1, func(i int) (Face, MappedFace) { calls++; return get(i) }, materials, reserve, tr, &cache)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ref.Words, got.Words) || h.Start != k.Start || !slices.Equal(h.Sites, k.Sites) {
			t.Fatalf("frame %d differs from streaming", frame)
		}
		if frame == 1 && (calls != 0 || cache.Reused != 2) || frame == 4 && cache.Reused != 1 || frame == 6 && calls != n || len(cache.objects) > n {
			t.Fatalf("frame %d fetched %d reused %d", frame, calls, cache.Reused)
		}
	}
}
