// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Compare an aligned, recycled snapshot with a freshly packed one after
// additions, removals, mutable and copy-on-write texels, and partial failures.
func TestResidentMappedRanges(t *testing.T) {
	face := Face{Points: [3]matrix.Vec3{{0, 0, 0}, {0, .2, 0}, {.2, 0, 0}}}
	mesh, err := tinybvh.New(face.Points[:], nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := tinybvh.Instance{BLAS: mesh, Transform: matrix.Mat4Identity()}
	second := first
	second.Transform[12] = .1
	volume, err := Around(matrix.Vec3{}, .125, 6)
	if err != nil {
		t.Fatal(err)
	}
	var scene Scene
	var rigid RigidCache
	current := Residency{}
	tile := &Tile{Width: 1, Height: 1, Pixels: []uint32{1}}
	var storage []uint32
	var compact int
	for frame, placements := range [][]tinybvh.Instance{{first}, {first}, {first, second}, {second, first}, {first, second}, {first}, {first}, {first}, {first}, {first}} {
		if _, err = scene.Update(placements); err != nil {
			t.Fatal(err)
		}
		count := len(placements)
		mats := make([]Material, count)
		for i := range mats {
			mats[i] = Material{Base: tile, ORM: tile, Tint: matrix.Vec3{1, 1, matrix.Float(frame)}}
		}
		if frame == 1 {
			tile.Pixels[0] = 2
		}
		if frame >= 2 {
			current.ImmutableTiles = true
		}
		if frame == 3 {
			tile.Pixels = []uint32{3}
		}
		get := func(i int) (Face, MappedFace) {
			f := face
			for k := range f.Points {
				f.Points[k] = placements[i].Transform.TransformPoint(f.Points[k])
			}
			return f, MappedFace{Material: i}
		}
		tr := Transport{MultiBounce: true, SpatialFilter: true, DistanceFallback: true}
		fresh := func(n int) ([]uint32, error) { return make([]uint32, n), nil }
		ref, h, e := scene.MappedTransport(count, volume, 8, 1, get, mats, fresh, tr)
		if e != nil {
			t.Fatal(e)
		}
		compact = len(ref.Words)
		if frame == 8 {
			current.MaxWords = compact
		} else {
			current.MaxWords = 0
		}
		if frame == 5 {
			mats[0].Strength = -1
		}
		allocate := func(n int) ([]uint32, error) {
			if frame == 6 {
				return nil, errors.New("failed allocation")
			}
			if frame == 7 {
				return storage[:1], nil
			}
			if storage == nil {
				storage = make([]uint32, n+65536)
			}
			return storage[:n], nil
		}
		got, history, e := scene.MappedResident(count, volume, 8, 1, get, mats, allocate, tr, &rigid, &current)
		if frame >= 5 && frame <= 7 {
			if e == nil || current.UntouchedBytes() != 0 || len(current.trees)+len(current.faces)+len(current.tiles) > 0 {
				t.Fatal("failed build retained ranges", frame, e)
			}
			continue
		}
		if e != nil {
			t.Fatal(frame, e)
		}
		if !slices.Equal(h.Sites, history.Sites) {
			t.Fatal("site mismatch", frame)
		}
		a, b := got.Words, ref.Words
		if (len(a) == compact) != (frame == 8) {
			t.Fatal("unexpected layout", frame, len(a), compact)
		}
		if !slices.Equal(a[a[18]:a[22]], b[b[18]:b[22]]) {
			t.Fatal("triangles", frame)
		}
		for j := range count {
			x, y := a[int(a[9])+j], b[int(b[9])+j]
			if !slices.Equal(a[x+3:x+materialWords], b[y+3:y+materialWords]) {
				t.Fatal("material", frame, j)
			}
			if a[a[x]+2] != tile.Pixels[0] || a[a[x+1]+2] != tile.Pixels[0] {
				t.Fatal("stale texel", frame, j)
			}
		}
		if a[a[19]+6] != 0 || a[a[10]+1] != 0 || a[a[13]] != 0 {
			t.Fatal("stale lighting", frame)
		}
		// Shader writes must be invalidated before the next snapshot.
		a[a[19]+6] = 0xdeadbeef
		a[a[10]+1] = 0xdeadbeef
		a[a[13]] = 0xdeadbeef
	}
}
