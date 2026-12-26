// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestMappedCascadeSnapshot(t *testing.T) {
	f := Face{Points: [3]matrix.Vec3{{}, {0, 0, 1}, {1, 0, 0}}}
	tree, err := tinybvh.New(f.Points[:], nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := Scene{}
	instance := tinybvh.Instance{Transform: matrix.Mat4Identity(), BLAS: tree}
	if _, err = s.Update([]tinybvh.Instance{instance, instance}); err != nil {
		t.Fatal(err)
	}
	tile := &Tile{1, 1, []uint32{0xff112233}}
	mats := []Material{{Base: tile, ORM: tile}, {Base: tile, ORM: tile, Emissive: tile, Strength: 2}}
	faces := []MappedFace{{}, {UV: [3]matrix.Vec2{{1, 0}, {.25, .5}, {0, 1}}, Material: 1}}
	get := func(i int) (Face, MappedFace) { return f, faces[i] }
	v, _ := Around(matrix.Vec3Zero(), .25, 1)
	control, h, err := s.Cascades([]Face{f, f}, v, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = control.MapMaterials(mats, faces); err != nil {
		t.Fatal(err)
	}
	arena := make([]uint32, len(control.Words)+1)
	for i := range arena {
		arena[i] = ^uint32(0)
	}
	calls := 0
	grid, history, err := s.MappedCascades(2, v, 2, 1, get, mats, func(n int) ([]uint32, error) {
		calls++
		if n != len(control.Words) {
			t.Fatalf("unexpected snapshot size %d", n)
		}
		return arena, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || &grid.Words[0] != &arena[0] || arena[len(arena)-1] != ^uint32(0) || !slices.Equal(control.Words, grid.Words) || history.Start != h.Start || !slices.Equal(history.Sites, h.Sites) {
		t.Fatal("snapshot layout, coverage or allocation changed")
	}
	// A recycled mapped allocation can contain arbitrary values. Ensure
	// the read/write regions do not overlap and no cached energy survives.
	for mask := 0; mask < 4; mask++ {
		opt := Transport{MultiBounce: mask&1 != 0, SpatialFilter: mask&2 != 0, TemporalFrames: 32}
		n := len(control.Words)
		backing := make([]uint32, n+4*len(h.Sites)+1)
		for i := range backing {
			backing[i] = ^uint32(0)
		}
		got, _, err := s.MappedTransport(2, v, 2, 1, get, mats, func(size int) ([]uint32, error) {
			if size != len(backing)-1 {
				t.Fatalf("unexpected transport allocation %d", size)
			}
			return backing, nil
		}, opt)
		if err != nil {
			t.Fatal(err)
		}
		want := slices.Clone(control.Words)
		want[10], want[11], want[12] = uint32(n), uint32(mask), 32
		for _, site := range h.Sites {
			want = append(want, 0, 0, 0, site.Level)
		}
		if !slices.Equal(got.Words, want) || backing[len(backing)-1] != ^uint32(0) {
			t.Fatalf("transport %d altered material data, history or guard", mask)
		}
	}
	high := Transport{MultiBounce: true, SpatialFilter: true, TemporalFrames: 16, DistanceFallback: true, DenoisePasses: 1, WarmupMultiplier: 2}
	probe, _, err := s.MappedTransport(2, v, 4, 1, get, mats, func(size int) ([]uint32, error) {
		return make([]uint32, size), nil
	}, high)
	if err != nil {
		t.Fatal(err)
	}
	w := probe.Words
	offset := len(control.Words) + 4*len(h.Sites)
	if len(w) != offset+probeWords || w[13] != uint32(offset) || w[14] != 1 || w[15] != 2 {
		t.Fatal("bad distant probe layout or quality controls")
	}
	for _, bad := range []Transport{{DenoisePasses: -1}, {DenoisePasses: 5}, {WarmupMultiplier: -1}, {WarmupMultiplier: 9}, {WarmupMultiplier: 8}} {
		if _, _, err := s.MappedTransport(2, v, 33, 1, get, mats, func(int) ([]uint32, error) {
			t.Fatal("allocated before checking filter and warmup ranges")
			return nil, nil
		}, bad); err == nil {
			t.Fatalf("accepted invalid controls %+v", bad)
		}
	}
	for _, frames := range []int{-1, 257} {
		if _, _, err := s.MappedTransport(2, v, 2, 1, get, mats, func(int) ([]uint32, error) {
			t.Fatal("allocated before validating history length")
			return nil, nil
		}, Transport{TemporalFrames: frames}); err == nil {
			t.Fatal("accepted invalid temporal length")
		}
	}
	if _, _, err = s.MappedCascades(2, v, 2, 1, get, mats, func(n int) ([]uint32, error) { return arena[:n-1], nil }); err == nil {
		t.Fatal("accepted short allocation")
	}
}

func TestCompactHistoryReuse(t *testing.T) {
	a, b, c := Key{Level: 1}, Key{Level: 2}, Key{Level: 3}
	old := History{7, []Key{a, b}}
	next := History{4, []Key{b, c, a}}
	w := make([]uint32, 4+3*patchWords)
	for i := range 2 * patchWords {
		w[7+i] = uint32(i + 1)
	}
	saved := old.Saved(w)
	clear(w)
	if next.Restore(w, old, saved) != 2 {
		t.Fatal("lost history")
	}
	for i := range patchWords {
		if w[4+i] != uint32(patchWords+i+1) || w[4+patchWords+i] != 0 || w[4+2*patchWords+i] != uint32(i+1) {
			t.Fatal("overlap or stale history")
		}
	}
}
