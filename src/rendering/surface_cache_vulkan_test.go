//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
)

func TestCacheRequestModules(t *testing.T) {
	load := func(name string) []byte {
		t.Helper()
		code, err := os.ReadFile(ownershipRenderer + "spv/firsthit_" + name + ".spv")
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	v, f := load("owner.vert"), load("cache.frag")
	if !cacheRequestModules(v, f) || cacheRequestModules(v, load("request.frag")) || cacheRequestModules(nil, f) {
		t.Fatal("cache request version mismatch")
	}
	f[len(f)/2] ^= 1
	if cacheRequestModules(v, f) {
		t.Fatal("mutated request writer accepted")
	}
}

func TestCacheFeedback(t *testing.T) {
	v := surfaceVisible{cache: &cacheDirectory{}, feedback: &geometryBlock{mapped: make([]byte, 64)}}
	v.pending[0] = true
	binary.LittleEndian.PutUint32(v.feedback.mapped[6*4:], 77)
	binary.LittleEndian.PutUint32(v.feedback.mapped[13*4:], 34)
	var s SurfaceGIStats
	v.completed(0, &s)
	if s.CacheRejected != 34 || s.SiteCount != 77 || s.Fallback != "" {
		t.Fatal(s)
	}
	v.cache = nil
	s = SurfaceGIStats{}
	v.completed(0, &s)
	if s.CacheRejected != 0 {
		t.Fatal("mistook legacy scratch pointer for rejects")
	}
}

func TestCacheTopology(t *testing.T) {
	for _, original := range [][]uint32{{1, 2, 0, 0, 2, 3}, {0, 1, 2, 0, 2, 3, 0, 3, 1, 1, 3, 2}} {
		in := slices.Clone(original)
		vertices, faces, index, err := cacheTopology(in, 4)
		if err != nil || !slices.Equal(in, original) {
			t.Fatal("mutated mesh", err)
		}
		if index == nil {
			index = in
		}
		for j, k := range index {
			if vertices[k] != original[j] || j%3 == 0 && faces[k] != uint32(j/3) {
				t.Fatal("corner or flat index mismatch", j, k)
			}
		}
	}
	for _, bad := range [][]uint32{nil, {1, 2}, {0, 1, 4}} {
		if _, _, _, err := cacheTopology(bad, 4); err == nil {
			t.Fatal("accepted invalid mesh", bad)
		}
	}
}

func TestCachePlacementOrder(t *testing.T) {
	a, b := &latticeInstance{}, &latticeInstance{}
	state := &DrawInstanceViewState{visible: []DrawInstance{a, b}, visibleCount: 2}
	m := &skySurface{}
	d := &chartDraw{mesh: m, cacheCorners: 64, offset: 8, capacity: 2, bases: map[*ShaderDataBase]uint32{a.Base(): 20, b.Base(): 38}, seen: make(map[uint32]bool)}
	c := cacheDirectory{draws: map[*DrawInstanceViewState]*chartDraw{state: d}, directory: 72, stride: 8}
	buf := &geometryBlock{mapped: make([]byte, 400)}
	word := func(n int) uint32 { return binary.LittleEndian.Uint32(buf.mapped[4*n:]) }
	if _, off, ok := c.bind(buf, state, m, 0); !ok || off != 32 || word(13) != 20 || word(14) != 38 || word(11) != 64 || word(12) != 56 {
		t.Fatal("initial header")
	}
	state.visible = []DrawInstance{b}
	state.visibleCount = 1
	if _, off, ok := c.bind(buf, state, m, 1); !ok || off != 64 || word(21) != 38 || word(13) != 20 || word(19) != 56 || word(20) != 48 {
		t.Fatal("culled frame reused wrong address")
	}
	if c.drawBytes.Load() != 28+24 {
		t.Fatal("incorrect per-draw upload bytes")
	}
	state.visible = []DrawInstance{a, a}
	state.visibleCount = 2
	if _, _, ok := c.bind(buf, state, m, 1); ok {
		t.Fatal("duplicate accepted")
	}
	state.visible = []DrawInstance{a, &latticeInstance{}}
	if _, _, ok := c.bind(buf, state, m, 1); ok {
		t.Fatal("unknown accepted")
	}
}
