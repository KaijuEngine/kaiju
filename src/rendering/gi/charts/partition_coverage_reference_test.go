//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"io"
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Bound unsupported surface area by the sum of all unknown polygons,
// counting both hidden and exterior faces. The partition planes are FP32
// but clipping and area accumulation use FP64.
func partitionArea(t *testing.T, a *PieceAtlas, faces []contactFace) {
	var unknown, total, peak float64
	for i, face := range faces {
		f, err := makeCacheFrame(a.Axes[i], face)
		if err != nil {
			t.Fatal(err)
		}
		area := func(p cachePoly) float64 {
			var sum float64
			for j := 2; j < p.n; j++ {
				u, v := p.points[j-1].Subtract(p.points[0]), p.points[j].Subtract(p.points[0])
				sum += math.Abs(u[0]*v[1] - u[1]*v[0])
			}
			return .5 * f.u.Cross(f.v).Length() * sum
		}
		var walk func(uint32, cachePoly)
		walk = func(key uint32, p cachePoly) {
			if key == cacheUnknown {
				x := area(p)
				unknown += x
				peak = max(peak, x)
				return
			}
			if key&cacheBranch == 0 {
				return
			}
			node := a.Regions.Nodes[key&^cacheBranch:]
			l := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
			walk(node[3], p.clip(l, true))
			walk(node[4], p.clip(l, false))
		}
		total += area(f.triangle)
		walk(a.Regions.Roots[i], f.triangle)
	}
	t.Logf("nodes=%d leaves=%d depth-exhausted=%d taps=%d fallback=%d unrepresented=%d unknown=%.7f/%.5f sq m largest unknown=%.7f sq m", len(a.Regions.Nodes)/5, len(a.Rects), a.DepthExhausted, len(a.Taps), a.Fallback, a.Unrepresented, unknown, total, peak)
}

// Euclidean distance to the finite triangle, not its infinite plane.
func partitionDistance(x contactPoint, f contactFace) float64 {
	p := exteriorFace(f)
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	inside := true
	best := math.Inf(1)
	for i, v := range p {
		w, d := x.Subtract(v), p[(i+1)%3].Subtract(v)
		if d.Cross(n).Dot(w) > 0 {
			inside = false
		}
		t := min(1, max(0, d.Dot(w)/d.LengthSquared()))
		best = min(best, w.Subtract(d.Scale(t)).Length())
	}
	if inside {
		return math.Abs(x.Subtract(p[0]).Dot(n))
	}
	return best
}

func TestPartitionCoverage(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Nocturne chart exports and player placements")
	}
	c := newCompactFixture(t, dir, path)
	r := newVisibleRaster(t, c.parts, c.layout)
	a, err := BuildFinitePieceAtlas(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	partitionArea(t, &c.atlas, r.faces)
	partitionArea(t, &a, r.faces)
	if err := a.WritePrepared(io.Discard); err != nil {
		t.Error(err)
	}
	report, err := FindContacts(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]uint32, len(r.faces))
	for _, s := range report.Segments {
		rows[s.Face] = append(rows[s.Face], s.Other)
	}
	for _, pairs := range [][][2]uint32{report.Ambiguous, report.Coplanar} {
		for _, p := range pairs {
			if cacheLiftAxis(r.faces[p[0]], r.faces[p[1]]) < 0 {
				for i, v := range p {
					rows[v] = append(rows[v], p[1-i])
				}
			}
		}
	}
	if err := cacheLiftContacts(r.faces, rows, make([]int, len(rows))); err != nil {
		t.Fatal(err)
	}
	var probes, missing, oldMissing, pixels, oldHoles, holes, buried, gain, lost, blocked int
	var changed, adaptiveBlocked, interior, peak int
	unknown := make([]bool, len(r.owner))
	var near [5]int
	taps := make([]bool, a.Width*a.Height)
	for _, i := range a.Taps {
		taps[i] = true
	}
	for _, v := range c.views {
		r.project(t, visibleTourView("nocturne", v.tick))
		clear(unknown)
		before, after, hits := 0, 0, 0
		for i, id := range r.owner {
			if id == 0 {
				continue
			}
			hits++
			face := id - 1
			p := r.view.origin.Add(r.x[i%visibleWidth].Add(r.y[i/visibleWidth]).Scale(r.depth[i]))
			x := matrix.NewVec3(p[0], p[1], p[2])
			old := c.atlas.owner(face, x, nil)
			key := a.owner(face, x, nil)
			if old == cacheUnknown {
				before++
			}
			if key == cacheUnknown {
				unknown[i] = true
				after++
				if old != cacheUnknown {
					lost++
				}
				best := math.Inf(1)
				for _, other := range rows[face] {
					best = min(best, partitionDistance(p, r.faces[other&^cacheLiftedFace]))
				}
				bucket := 0
				for _, limit := range []float64{5e-6, 50e-6, .00025, .001} {
					if best > limit {
						bucket++
					}
				}
				near[bucket]++
				continue
			}
			if a.Rects[key].W == 0 {
				buried++
			}
			if old == cacheUnknown {
				gain++
			}
			if old == cacheUnknown || a.Regions.Anchors[key] != c.atlas.Regions.Anchors[old] {
				changed++
				f := r.faces[face]
				n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
				q := a.Regions.Anchors[key]
				if c.exchange.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(n.Scale(1e-5)), Direction: x.Subtract(q), Limit: 1}) {
					blocked++
				}
				extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
				lift := n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent)))
				if c.exchange.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(lift), Direction: x.Subtract(q), Limit: 1}) {
					adaptiveBlocked++
				}
			}
		}
		holes += after
		peak = max(peak, after)
		for i, lost := range unknown {
			if lost && i%visibleWidth > 0 && i%visibleWidth < visibleWidth-1 && i >= visibleWidth && i < len(unknown)-visibleWidth &&
				unknown[i-1] && unknown[i+1] && unknown[i-visibleWidth] && unknown[i+visibleWidth] {
				interior++
			}
		}
		oldHoles += before
		pixels += hits
		t.Logf("tick %d unknown pixels=%d -> %d/%d", v.tick, before, after, hits)
		for i, q := range v.probes {
			probes++
			src := q.Face
			q.Face = c.toPlayer[src]
			prev := c.atlas.owner(uint32(q.Face), q.Position, nil)
			key := a.owner(uint32(q.Face), q.Position, nil)
			if prev == cacheUnknown {
				oldMissing++
				t.Logf("tick=%d probe=%d face=%d weight=%d corrected key=%d", v.tick, i, src, v.weights[i], key)
			}
			if key == cacheUnknown || a.Rects[key].W == 0 {
				missing++
				continue
			}
			pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
				if w > 0 && !taps[at] {
					t.Fatal("absent tap", at)
				}
			})
		}
	}
	t.Logf("probes missing %d -> %d/%d unknown pixels=%d -> %d/%d gained=%d lost=%d buried=%d changed rays blocked=%d", oldMissing, missing, probes, oldHoles, holes, pixels, gain, lost, buried, blocked)
	t.Logf("unknown pixel distance to nearest contact triangle [0,5],(5,50],(50,250],(250,1000],>1000 micrometers: %v", near)
	t.Logf("changed paths=%d adaptive blocked=%d peak unknown=%d unknown with all four neighbors unknown=%d", changed, adaptiveBlocked, peak, interior)
	if missing != 0 || blocked != 0 || adaptiveBlocked != 0 || buried != 0 || lost != 0 || holes >= oldHoles || a.DepthExhausted >= c.atlas.DepthExhausted {
		t.Fatal("incomplete or unsafe support")
	}
}
