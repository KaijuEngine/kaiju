//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBandContactWitnesses(t *testing.T) {
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	base, err := BuildSweptPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildBandPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("rows=%d bands=%d extraBytes=%d", len(a.Taps), len(a.bands), 4*a.BandWords())
	if !slices.Equal(base.Taps, a.Taps[:len(base.Taps)]) || !slices.Equal(base.Queries, a.Queries[:len(base.Queries)]) || !slices.Equal(base.Rects, a.Rects[:len(base.Rects)]) || !slices.Equal(base.Regions.Nodes, a.Regions.Nodes) {
		t.Fatal("ordinary rows changed")
	}
	var buf bytes.Buffer
	if err := a.WriteBandPrepared(&buf); err != nil {
		t.Fatal(err)
	}
	disk, err := ReadBandPrepared(&buf, len(geo))
	if err != nil || !slices.Equal(a.bands, disk.bands) || !slices.Equal(a.Taps, disk.Taps) {
		t.Fatal("roundtrip", err)
	}
	for i := range a.Taps {
		if _, err := a.packetSamples(geo, i); err != nil {
			t.Fatal(i, err)
		}
	}
	packed := make([]uint32, a.BandWords())
	if err := disk.PackBands(packed); err != nil {
		t.Fatal(err)
	}
	// Match the hardware fields independently of bandOwner and its
	// binary search. Check the actual adaptive and fixed lift additions.
	verify := func(face, key uint32, q matrix.Vec3) {
		t.Helper()
		b := &a.bands[int(key)-len(base.Rects)]
		c := exteriorFace(geo[b.other])
		n := c[1].Subtract(c[0]).Cross(c[2].Subtract(c[0])).Normal()
		for _, lift := range []contactPoint{{}, adaptiveContactLift(geo[face]), cacheLift(geo[face])} {
			side := func(p matrix.Vec3) float64 {
				return cacheWorld(p.Add(bandVec(lift))).Subtract(c[0]).Dot(n)
			}
			expect := side(q)
			if expect*side(b.anchor) <= 0 {
				t.Fatal("anchor crossed contact", face, b.other, q, lift)
			}
			for _, sample := range b.samples {
				p, _ := panelPoint(geo[face], sample)
				if expect*side(p) <= 0 {
					t.Fatal("sample crossed contact", face, b.other, q, lift)
				}
			}
		}
		count, start := packed[2*face], packed[2*face+1]
		for i := uint32(0); i < count; i++ {
			w := packed[start+16*i:][:16]
			num := func(j int) matrix.Float { return matrix.Float(math.Float32frombits(w[j])) }
			v := func(j int) matrix.Vec3 { return matrix.Vec3{num(j), num(j + 1), num(j + 2)} }
			delta := q.Subtract(v(0))
			x, y := delta.Dot(v(4)), delta.Dot(v(8))
			if x > num(7) && x < num(11) && y > num(12) && y < num(13) {
				r := a.Rects[key]
				if uint32(r.X)|uint32(r.Y)<<16 != w[3] || w[14] != 0 || w[15] != 0 {
					t.Fatal("packed mismatch", face, key, w)
				}
				return
			}
		}
		t.Fatal("packed lookup failed", face, key, q)
	}
	contacts, err := FindContacts(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []int{6, 7} {
		var n int
		for _, s := range contacts.Segments {
			if int(s.Face) == f {
				n++
			}
		}
		var count int
		for _, b := range a.bands {
			if int(b.face) == f {
				count++
			}
		}
		t.Logf("face=%d ordinary=%d bands=%d", f, n, count)
	}
	pub, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, pub)
	for _, tick := range []int{12, 13, 241, 324, 361} {
		r.project(t, visibleTourView("textured", tick))
		recovered, unknown := 0, 0
		for k, f := range r.owner {
			if f != 7 && f != 8 {
				continue
			}
			p := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
			if math.Abs(math.Abs(float64(p[0]))-1.1) > .55 || math.Abs(float64(p[2])-1) > .55 {
				continue
			}
			q := matrix.NewVec3(p[0], p[1], p[2])
			face := uint32(x.faceID[int(f)-1])
			key := a.owner(face, q, nil)
			if key == cacheUnknown || a.Rects[key].W == 0 {
				unknown++
				t.Errorf("tick=%d unresolved floor %d,%d", tick, k%visibleWidth, k/visibleWidth)
			} else if int(key) >= len(base.Rects) {
				recovered++
				verify(face, key, q)
			}
		}
		t.Logf("tick=%d recovered=%d unknown=%d", tick, recovered, unknown)
		check := func(i, j, other int) {
			k := j*visibleWidth + i
			f := x.faceID[int(r.owner[k])-1]
			p := r.view.origin.Add(r.view.ray(i, j).Scale(r.depth[k]))
			q := matrix.NewVec3(p[0], p[1], p[2])
			key := base.owner(uint32(f), q, nil)
			next := a.owner(uint32(f), q, nil)
			if other < 0 {
				if key == cacheUnknown || base.Rects[key].W == 0 || key != next {
					t.Fatal("swept control lost", tick, i, j)
				}
				return
			}
			if key != cacheUnknown {
				t.Fatal("missing witness changed", tick, i, j, key)
			}
			b := exteriorFace(geo[other])
			n := b[1].Subtract(b[0]).Cross(b[2].Subtract(b[0])).Normal()
			var sides [3]float64
			for i, v := range []contactPoint{{}, adaptiveContactLift(geo[f]), cacheLift(geo[f])} {
				sides[i] = cacheWorld(q).Subtract(b[0]).Add(v).Dot(n) * 1e6
			}
			t.Logf("tick=%d x=%d y=%d face=%d other=%d sides_um=%v", tick, i, j, f, other, sides)
			if next == cacheUnknown || int(next) < len(base.Rects) {
				t.Errorf("no band for tick=%d x=%d y=%d", tick, i, j)
				for _, c := range a.bands {
					if int(c.other) == other && int(c.face) == f {
						t.Logf("band=%+v", c)
					}
				}
			}
		}
		switch tick {
		case 12:
			for y := 640; y <= 652; y++ {
				check(267, y, -1)
			}
		case 13:
			check(810, 624, 611)
			check(385, 630, 279)
			check(895, 644, 603)
		case 241:
			for _, xy := range [][2]int{{630, 661}, {471, 682}, {808, 706}} {
				i, j := xy[0], xy[1]
				k := j*visibleWidth + i
				f := r.owner[k]
				if f == 0 {
					t.Fatal("lost raster sample")
				}
				face := uint32(x.faceID[int(f)-1])
				p := r.view.origin.Add(r.view.ray(i, j).Scale(r.depth[k]))
				q := matrix.NewVec3(p[0], p[1], p[2])
				key, next := base.owner(face, q, nil), a.owner(face, q, nil)
				t.Logf("tick=241 x=%d y=%d face=%d p=%v old=%d next=%d", i, j, face, q, key, next)
				t.Logf("receiver=%d %g", face, geo[face].p)
				for j, c := range geo {
					if uint32(j) == face {
						continue
					}
					box := bandBox{center: cacheWorld(q), extent: contactPoint{1e-3, 1e-3, 1e-3}, edge: [3]contactPoint{{1e-3, 0, 0}, {0, 1e-3, 0}, {0, 0, 1e-3}}}
					if !box.clear(c) {
						kind := "ambiguous"
						for _, s := range contacts.Segments {
							if s.Face == face && int(s.Other) == j {
								kind = "ordinary"
							}
						}
						t.Logf("overlap %s j=%d p=%g", kind, j, c.p)
					}
				}
				if next == cacheUnknown || a.Rects[next].W == 0 {
					// These additional observations are on multi-way junctions
					// of the boundary walls, outside the finite contact trial.
					// Preserve a preexisting refusal and report the open miss.
					if next != key || f == 7 || f == 8 {
						t.Fatal("new unsupported address", q)
					}
					t.Logf("OPEN missing boundary wall address at %d,%d", i, j)
				} else if int(next) >= len(base.Rects) {
					verify(face, next, q)
				}
			}
		case 324:
			check(1054, 668, 603)
		case 361:
			check(340, 638, 287)
			check(401, 638, 281)
			check(878, 638, 607)
			check(939, 638, 601)
		}
	}
}
