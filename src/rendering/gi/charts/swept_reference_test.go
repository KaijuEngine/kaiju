//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"io"
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

func TestSweptCoverage(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Nocturne chart exports and player placements")
	}
	c := newCompactFixture(t, dir, path)
	old, err := BuildFinitePieceAtlas(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildSweptPieceAtlas(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.WritePrepared(io.Discard); err != nil {
		t.Error(err)
	}
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	partitionArea(t, &a, geo)
	original := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(original, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, original, l)
	taps := make([]bool, a.Width*a.Height)
	for _, v := range a.Taps {
		taps[v] = true
	}
	var dense, buried, peak int
	var lost, missing, raw, holes, gain, newHoles, changed, blocked, adaptBlocked int
	for _, tick := range visibleTourSparse {
		start := holes
		r.project(t, visibleTourView("nocturne", tick))
		var hits []int
		for i, id := range r.owner {
			if id == 0 {
				continue
			}
			hits = append(hits, i)
			x := r.view.origin.Add(r.x[i%visibleWidth].Add(r.y[i/visibleWidth]).Scale(r.depth[i]))
			p := matrix.NewVec3(x[0], x[1], x[2])
			face := uint32(c.toPlayer[id-1])
			before, key := old.owner(face, p, nil), a.owner(face, p, nil)
			raw++
			if key == cacheUnknown {
				holes++
				if before != cacheUnknown {
					newHoles++
				}
				continue
			}
			if before == cacheUnknown {
				gain++
			}
			if a.Rects[key].W == 0 {
				buried++
			}
			q := a.Regions.Anchors[key]
			if before == cacheUnknown || old.Regions.Anchors[before] != q {
				changed++
				f := geo[face]
				n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
				extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
				lift := n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent)))
				hit := func(l matrix.Vec3) bool {
					return c.exchange.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(l), Direction: p.Subtract(q), Limit: 1})
				}
				if hit(n.Scale(1e-5)) {
					blocked++
				}
				if hit(lift) {
					adaptBlocked++
				}
			}
		}
		peak = max(peak, holes-start)
		// Reproduce the six foreground-rank scrambles used by the independent
		// dense energy replay. Check every positive bilinear tap, not just keys.
		for rep := range pairedSeeds {
			rng := rand.New(rand.NewPCG(0x5671f, uint64(0x19552de+rep)))
			for i := range pairedStrata {
				lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
				at := hits[lo+rng.IntN(hi-lo)]
				x := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
				p := matrix.NewVec3(x[0], x[1], x[2])
				face := uint32(c.toPlayer[r.owner[at]-1])
				dense++
				if old.owner(face, p, nil) == cacheUnknown {
					lost++
				}
				key := a.owner(face, p, nil)
				if key == cacheUnknown || a.Rects[key].W == 0 {
					missing++
					t.Errorf("unsupported tick=%d rep=%d stratum=%d face=%d p=%v", tick, rep, i, face, p)
					continue
				}
				pieceTransferTaps(&a, chartref.Query{Face: int(face), Position: p}, func(at int, w matrix.Float) {
					if w > 0 && !taps[at] {
						t.Fatalf("missing tap %d", at)
					}
				})
			}
		}
	}
	t.Logf("dense=%d missing=%d->%d pixel centers=%d unknown=%d peak per view=%d buried=%d gained=%d lost=%d changed rays=%d blocked=%d adaptive blocked=%d", dense, lost, missing, raw, holes, peak, buried, gain, newHoles, changed, blocked, adaptBlocked)
	if missing+blocked+adaptBlocked+buried+newHoles != 0 || lost == 0 || gain == 0 {
		t.Fatal("missing or unsafe support")
	}
}
