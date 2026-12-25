// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestCachePrefixMatchesVisible(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("surface cache requires FP32")
	}
	for _, emit := range []bool{false, true} {
		f, m := emitterScene()
		if !emit {
			m[1], m[2] = m[0], m[0]
		}
		// Exercise both shared and distinct tiles, inactive emission and
		// the padding after a nonempty, symmetric pair of contact rows.
		m[0].Material.Base = &Tile{2, 1, []uint32{0xff342100, 0xff010203}}
		m[1].UV[2] = matrix.Vec2{.75, -.25}
		m[2].Paint[1] = matrix.Vec3{.1, .2, .3}
		for _, align := range []int{4, 8, 16, 64, 256, 4096} {
			guards := []uint32{3, 4, 6, 0, 1 << 16, 1, 1 << 16, 0}
			old, prefix, err := PrepareVisible(f, m, guards, 320, 180, align)
			if err != nil {
				t.Fatal(err)
			}
			v, err := PreflightCache(f, m, guards, 320, 180, align)
			if err != nil {
				t.Fatal(err)
			}
			clear(guards)
			guard := old.CameraOffset + cameraWords
			if v.CameraOffset != old.CameraOffset || v.Display != (guard+align/4)&^(align/4-1) ||
				v.area != old.area || v.Camera[0] != uint32(guard) {
				t.Fatal("prefix extent or emitter mismatch")
			}
			v.Queries, v.Results = v.Display+128, v.Display+128+MaxQueries
			v.Size, v.Owners = v.Results, v.Results
			v.Header[5], v.Header[7], v.Camera[3] = uint32(v.Queries), 0, uint32(v.Display+16)
			prefix[5], prefix[7], prefix[old.CameraOffset+3] = v.Header[5], 0, v.Camera[3]
			clear(prefix[guard+1 : v.Display])
			storage := make([]uint32, v.Display+2)
			for _, poison := range []uint32{0xffffffff, 0x5ca1ab1e} {
				for i := range storage {
					storage[i] = poison
				}
				dst := storage[1 : len(storage)-1]
				before := *v
				if err := v.FillCache(dst, f, m); err != nil {
					t.Fatal(err)
				}
				if storage[0] != poison || storage[len(storage)-1] != poison || *v != before {
					t.Fatal("changed adjacent words or the preflight layout")
				}
				for i, got := range dst {
					if got != prefix[i] {
						t.Fatalf("emit=%t align=%d word %d: %x want %x", emit, align, i, got, prefix[i])
					}
				}
			}
			kept := slices.Clone(storage)
			if err := v.Update(matrix.Mat4Identity(), visibleProjection(), nil, 8); err != nil || !slices.Equal(kept, storage) {
				t.Fatal("camera update aliased mapping or failed", err)
			}
		}
	}
}

func TestCachePrefixRejectsInvalidInputs(t *testing.T) {
	f, m := emitterScene()
	guards := []uint32{3, 0, 0, 0}
	reject := func(f []incident.Triangle, m []MaterialFace, g []uint32, alignment int) {
		t.Helper()
		if v, err := PreflightCache(f, m, g, 320, 180, alignment); err == nil || v != nil {
			t.Fatal("invalid cache inputs passed preflight")
		}
	}
	reject(f, m, guards, 12)
	reject(f, m[:2], guards, 16)
	reject(f, m, []uint32{3, 4, 0, 0, 1 << 16, 1}, 16)
	invalid := slices.Clone(f)
	invalid[0].P[1] = invalid[0].P[0]
	reject(invalid, m, guards, 16)
	invalid[0].P[1][0] = matrix.Float(math.NaN())
	reject(invalid, m, guards, 16)
	bad := slices.Clone(m)
	bad[0].Material = nil
	reject(f, bad, guards, 16)
	if matrix.FloatBits != 32 {
		reject(f, m, guards, 16)
		return
	}
	v, err := PreflightCache(f, m, guards, 320, 180, 16)
	if err != nil {
		t.Fatal(err)
	}
	storage := make([]uint32, v.Display+1)
	dst := storage[:v.Display]
	if (*Visible)(nil).FillCache(dst, f, m) == nil || new(Visible).FillCache(nil, f, m) == nil ||
		v.FillCache(dst[:len(dst)-1], f, m) == nil || v.FillCache(storage, f, m) == nil ||
		v.FillCache(dst, invalid, m) == nil || v.FillCache(dst, f, bad) == nil ||
		v.FillCache(dst, f[:2], m) == nil {
		t.Fatal("accepted invalid mapping or inputs")
	}
	for _, i := range []int{0, 1, 2, 3, 11, 12, 15} {
		changed := *v
		changed.Header[i] = math.MaxUint32
		if changed.FillCache(dst, f, m) == nil {
			t.Fatalf("accepted invalid header offset %d", i)
		}
	}
	m[1], m[2] = m[0], m[0]
	if v.FillCache(dst, f, m) == nil {
		t.Fatal("accepted changed emitter layout")
	}
}

func TestCachePrefixReusesMaterialSpaceForBVH(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("surface cache requires FP32")
	}
	// A nontrivial tree permutes enough references to overwrite hundreds
	// of face rows. Include distinct paint and UVs in those exact rows.
	const n = 1021
	f, m := emitterScene()
	faces := make([]incident.Triangle, n)
	mats := make([]MaterialFace, n)
	guards := make([]uint32, n+1)
	guards[0] = n
	for i := range n {
		faces[i], mats[i] = f[i%3], m[i%3]
		for j := range faces[i].P {
			faces[i].P[j][0] += matrix.Float((i * 337) % n)
		}
		mats[i].UV[2][0] = matrix.Float(i) / n
		mats[i].Paint[0][2] = matrix.Float(n-i) / n
	}
	old, words, err := PrepareVisible(faces, mats, guards, 128, 64, 4)
	if err != nil {
		t.Fatal(err)
	}
	v, err := PreflightCache(faces, mats, guards, 128, 64, 4)
	if err != nil {
		t.Fatal(err)
	}
	v.Header[5], v.Header[7], v.Camera[3] = old.Header[5], old.Header[7], old.Camera[3]
	dst := make([]uint32, v.Display)
	if err := v.FillCache(dst, faces, mats); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(words[:v.Display], dst) {
		t.Fatal("mapped BVH construction differs from independent sections")
	}
}
