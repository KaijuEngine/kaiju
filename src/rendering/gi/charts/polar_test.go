// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// The protrusion has one shared vertical edge. Its two faces cut a
// continuous receiver into separate one-sided regions around the origin.
func polarFixture(t *testing.T, z, height matrix.Float, flat bool) ([]Placement, Layout, PieceAtlas) {
	t.Helper()
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{Positions: []matrix.Vec3{{-1, -1, 0}, {2, -1, 0}, {-1, 2, 0}}, Indices: []uint32{0, 1, 2}},
		{Positions: []matrix.Vec3{{0, 0, z}, {0, 0, z + height}, {.75, 0, z}, {0, .75, z}}, Indices: []uint32{0, 1, 2, 1, 0, 3}},
	}
	if flat {
		parts[1].Positions[3] = matrix.Vec3{-.75, 0, z}
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildProjectedPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	return parts, l, a
}

func TestPolarCornerOwners(t *testing.T) {
	parts, l, a := polarFixture(t, 0, .75, false)
	a.MatchRing()
	if err := a.PreparePolarFans(parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	if len(a.Taps) != len(a.Queries) {
		t.Fatal("unpaired polar sites")
	}
	_, _, base := polarFixture(t, 0, .75, false)
	base.MatchRing()
	if err := base.PreparePrivateFans(parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	n := len(base.Taps)
	if n >= len(a.Taps) || !slices.Equal(a.Taps[:n], base.Taps) || !slices.Equal(a.Queries[:n], base.Queries) {
		t.Fatal("polar sites must extend the projected control")
	}
	rows := make(map[uint32]int)
	for i, tap := range a.Taps {
		if _, ok := rows[tap]; ok || int(tap) >= a.Width*a.Height {
			t.Fatal("duplicate or out-of-bounds address", tap)
		}
		rows[tap] = i
	}
	leaves, absent := 0, 0
	sites := make(map[int]bool)
	for key, dir := range a.fans[:len(a.Rects)] {
		if dir == 0 {
			continue
		}
		if dir < 2 || dir >= uint32(len(a.fans)) || a.fans[dir-2] != polarTag {
			t.Fatal("invalid polar directory", key)
		}
		off := a.fans[dir-1]
		if off == 0 {
			continue
		}
		leaves++
		start := dir + off
		if a.Regions.Faces[key] != 0 || int(start)+67 > len(a.fans) || a.fans[start] != 1 {
			t.Fatal("expected one pole per participating receiver leaf", key)
		}
		for _, addr := range a.fans[start+3 : start+67] {
			if addr == cacheUnknown {
				absent++
				continue
			}
			x, y := int(addr&65535), int(addr>>16)
			i, ok := rows[uint32(y*a.Width+x)]
			if !ok || i < n || x >= a.Width || y >= a.Height {
				t.Fatal("unallocated polar address", key, x, y)
			}
			sites[i] = true
			q := a.Queries[i]
			if q.Face != 0 || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
				t.Fatal("invalid polar query", key, q)
			}
			f := parts[0].Positions
			p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
			if got := a.owner(q.Face, p, nil); got != uint32(key) {
				t.Fatal("bearing escaped its clipped receiver", key, got, p)
			}
		}
	}
	if leaves < 2 || len(sites) != len(a.Taps)-n || absent == 0 {
		t.Fatal("missing independent owners or unsupported bearings", leaves, len(sites), absent)
	}
	// Exercise the actual final allocation boundary, including fan sites.
	for _, limit := range []int{len(a.Taps) - 1, len(a.Taps)} {
		_, _, b := polarFixture(t, 0, .75, false)
		b.MatchRing()
		err := b.PreparePolarFans(parts, l, limit)
		if limit < len(a.Taps) {
			if err == nil || len(b.Taps) > limit {
				t.Fatal("ignored polar site budget", limit, len(b.Taps), err)
			}
		} else if err != nil || !slices.Equal(a.Taps, b.Taps) || !slices.Equal(a.Queries, b.Queries) || !slices.Equal(a.fans, b.fans) {
			t.Fatal("unstable allocation at exact capacity", err)
		}
	}
}

func TestPolarCornerRejects(t *testing.T) {
	parts, l, a := polarFixture(t, 0, .75, false)
	for _, b := range []*PieceAtlas{nil, &a, {ring: true, privateRows: true}, {ring: true, projected: true}} {
		if err := b.PreparePolarFans(parts, l, 48000); err == nil {
			t.Fatal("accepted incompatible atlas")
		}
	}
	a.MatchRing()
	for _, limit := range []int{0, len(a.Taps) - 1, 65536} {
		if err := a.PreparePolarFans(parts, l, limit); err == nil {
			t.Fatal("accepted invalid capacity", limit)
		}
	}
	if err := a.PreparePolarFans(parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	if err := a.PreparePolarFans(parts, l, 48000); err == nil {
		t.Fatal("accepted repeated preparation")
	}
	for _, tc := range []struct {
		z, height matrix.Float
		flat      bool
	}{{.000005, .75, false}, {0, .75, true}, {0, .125, false}} {
		parts, l, b := polarFixture(t, tc.z, tc.height, tc.flat)
		b.MatchRing()
		if err := b.PreparePolarFans(parts, l, 48000); err != nil {
			t.Fatal(err)
		}
		for key, dir := range b.fans[:len(b.Rects)] {
			if dir != 0 && b.fans[dir-1] != 0 {
				t.Fatal("off-plane, flat or short edge got a pole", tc, key)
			}
		}
	}
}
