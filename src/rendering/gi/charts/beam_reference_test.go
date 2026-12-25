//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"os"
	"slices"
	"testing"
	"time"
)

// Optimistic cost of replacing a receiver row by visible subtrees of
// the donor bisection, even with a free perfect silhouette classifier.
// Only cover the support of the encoded intervals. Merge across every
// artificial interval boundary. Grant a single lifted origin the union
// of all four visible sets. Missing mass after quantization is ignored.
type beamRegion struct {
	n    int
	poly exteriorPolygon
}
type beamWork struct {
	sites, terms, donors, groups, edges, capped int
}

func (a *beamWork) add(b beamWork) {
	a.sites += b.sites
	a.terms += b.terms
	a.donors += b.donors
	a.groups += b.groups
	a.edges += b.edges
	a.capped += b.capped
}
func TestGalleryBeamWork(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery and player geometry 08e9cdfa")
	}
	a, parts, _, basis, offsets, words := intervalReferenceRead(t, dir, path, newReflectorWorld(t, dir))
	demand, err := a.BuildDemand(parts)
	if err != nil {
		t.Fatal(err)
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	var forest []beamRegion
	at := make([][]int, len(basis))
	donors, _, err := walkPieceDonors(parts, l, 16384, true, nil, func(first, n int, face uint32, p exteriorPolygon) {
		if first+n > len(basis) || basis[first].Face != face || basis[first+n-1].Face != face {
			t.Fatal("wrong tree span")
		}
		at[first] = append(at[first], len(forest))
		forest = append(forest, beamRegion{n, slices.Clone(p)})
	})
	if err != nil || len(donors) != len(basis) {
		t.Fatal("basis", err)
	}
	for i, q := range donors {
		b := basis[i]
		if q.Face != b.Face || q.U != b.U || q.V != b.V {
			t.Fatal("donor order", i)
		}
	}
	var full, active, peak beamWork
	work := make([]beamWork, len(a.Taps))
	_, view, projection := visibleCamera("gallery", 12)
	m := slices.Clone(demand.Mask(view, projection))
	type query struct {
		eye, n     contactPoint
		first, end int
	}
	var todo []query
	var ids []int
	for i := range work {
		x := beamWork{sites: 1, terms: int(offsets[i+1] - offsets[i])}
		start := len(ids)
		emit := func(b, z int) {
			// A laminar family has a unique maximal complete subtree cover.
			// A node partially intersecting a gap must be split.
			for _, cap := range []int{len(basis), 64} {
				for j := b; j < z; {
					found := false
					for _, k := range at[j] {
						r := forest[k]
						if j+r.n > z || r.n > cap {
							continue
						}
						if cap == 64 {
							x.capped++
						} else {
							x.groups++
							x.edges += len(r.poly)
							x.donors += r.n
							if m[i] {
								ids = append(ids, k)
							}
						}
						j += r.n
						found = true
						break
					}
					if !found {
						t.Fatal("uncovered terminal", j)
					}
				}
			}
		}
		row := words[offsets[i]:offsets[i+1]]
		var members int
		for j := 0; j < len(row); {
			b, z, _ := intervalReferenceDecode(row[j])
			j++
			for j < len(row) {
				bb, zz, _ := intervalReferenceDecode(row[j])
				if bb != z {
					break
				}
				z = zz
				j++
			}
			members += z - b
			emit(b, z)
		}
		if x.donors != members || x.groups > x.capped || x.capped > x.donors {
			t.Fatal("bad cover", i, x)
		}
		if start != len(ids) {
			qs, err := a.packetSamples(faces, i)
			if err != nil {
				t.Fatal(err)
			}
			q := qs[0]
			f := faces[q.Face]
			p, n := panelPoint(f, q)
			extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
			o := p.Add(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
			todo = append(todo, query{cacheWorld(o), cacheWorld(n), start, len(ids)})
		}
		work[i] = x
		full.add(x)
	}
	t.Logf("nodes=%d full=%+v", len(forest), full)
	var count int
	for tick := 10; tick <= 372; tick++ {
		if tick >= 325 && tick <= 360 {
			continue
		}
		_, v, p := visibleCamera("gallery", tick)
		var frame beamWork
		for i, yes := range demand.Mask(v, p) {
			if yes {
				frame.add(work[i])
			}
		}
		if tick == 12 || tick == 181 || tick == 241 {
			t.Logf("tick=%d %+v", tick, frame)
		}
		if frame.groups > peak.groups {
			peak = frame
		}
		active.add(frame)
		count++
	}
	t.Logf("powered=%d sum=%+v peakByGroups=%+v meanGroups=%.1f meanEdges=%.1f", count, active, peak, float64(active.groups)/float64(count), float64(active.edges)/float64(count))
	if os.Getenv("KAIJU_GI_BEAM_COST") != "1" {
		return
	}
	// Diagnostic only. Excludes classification, lookup, other strata,
	// lamp visibility, weighting the illuminated field and publication.
	for pass := range 3 {
		var sum float64
		start := time.Now()
		for _, q := range todo {
			for _, k := range ids[q.first:q.end] {
				sum += projectedWeight(forest[k].poly, q.eye, q.n)
			}
		}
		elapsed := time.Since(start)
		if !(sum > 0) {
			t.Fatal("empty integral")
		}
		t.Logf("pass=%d tick=12 one worker projections=%d sum=%.8f time=%v", pass, len(ids), sum, elapsed)
	}
}
