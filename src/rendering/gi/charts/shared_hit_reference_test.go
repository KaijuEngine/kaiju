//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
	"math"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
)

// Independent geometry-only sampling. Relight shared hits without another
// shadow test per incoming ray. Keep exact endpoints as an upper control.
func (c *compactFixture) sharedDirect(q incident.SurfaceQuery, l incident.Source) matrix.Vec3 {
	e := c.exchange
	p, n, lift := e.data(q)
	delta := l.Position.Subtract(p)
	d := delta.Length()
	if d == 0 || n.Dot(delta) <= 0 {
		return matrix.Vec3{}
	}
	o := p.Add(lift)
	if e.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}) {
		return matrix.Vec3{}
	}
	return c.donors[q.Face].reflectance(q.U, q.V).Multiply(l.Radiance).Scale(min(1, n.Dot(delta.Shrink(d))) / (math.Pi * max(.0001, l.Constant+l.Linear*d+l.Quadratic*d*d)))
}

type sharedHitResult struct {
	sums           [3]matrix.Vec3
	missing, front int
}

func (f *finiteDenseFixture) sharedHits(row int, qs [4]incident.SurfaceQuery, l incident.Source, direct []matrix.Vec3) sharedHitResult {
	e := f.c.exchange
	var origins [4]matrix.Vec3
	var n matrix.Vec3
	for j, q := range qs {
		p, m, lift := e.data(q)
		origins[j] = p.Add(lift)
		n = m
	}
	axis := matrix.Vec3Up()
	if matrix.Abs(n[1]) > .95 {
		axis = matrix.Vec3Right()
	}
	u := n.Cross(axis).Normal()
	v := n.Cross(u)
	// Use the original geometry position for repeatability under reordering.
	seed := uint64(0x317b4c)
	for _, x := range origins[0] {
		seed = (seed ^ math.Float64bits(float64(x))) * 0x9e3779b97f4a7c15
		seed ^= seed >> 32
	}
	random := rand.New(rand.NewPCG(0x73e4146, seed))
	rot := random.Float64()
	const rays = 2048
	var hits [rays]int
	var out sharedHitResult
	// Each origin gets one sample per four equal-area cells in a
	// randomly rotated 32x64 stratification. Traverse local 4x4 blocks.
	for i := range rays {
		k := i / 16
		x := (k%16)*4 + i%4
		y := (k/16)*4 + (i/4)%4
		r := (float64(y) + random.Float64()) / 32
		sy, cx := math.Sincos(2 * math.Pi * (rot + (float64(x)+random.Float64())/64))
		dir := n.Scale(matrix.Float(math.Sqrt(1 - r))).Add(u.Scale(matrix.Float(cx * math.Sqrt(r)))).Add(v.Scale(matrix.Float(sy * math.Sqrt(r))))
		sample := random.Float64()
		h, ok := e.tree.Intersect(tinybvh.Ray{Origin: origins[(x+y)%4], Direction: dir, Limit: matrix.FloatMax})
		if !ok {
			continue
		}
		q := incident.SurfaceQuery{Face: h.Prim, U: h.U, V: h.V}
		p, m, _ := e.data(q)
		if m.Dot(dir) >= 0 {
			continue
		}
		out.sums[0].AddAssign(f.c.sharedDirect(q, l))
		at := 0
		pieceTransferTaps(&f.a, chartref.Query{Face: int(h.Prim), Position: p}, func(a int, w matrix.Float) {
			if w > 0 && sample >= 0 {
				sample -= float64(w)
				at = f.slots[a]
			}
		})
		if at == 0 {
			out.missing++
			continue
		}
		hits[out.front] = at
		out.front++
		out.sums[1].AddAssign(direct[at])
	}
	keep := min(64, out.front)
	for j := range keep {
		lo, hi := j*out.front/keep, (j+1)*out.front/keep
		out.sums[2].AddAssign(direct[hits[lo+random.IntN(hi-lo)]].Scale(matrix.Float(hi - lo)))
	}
	for k := range out.sums {
		out.sums[k] = out.sums[k].Shrink(rays)
	}
	return out
}

func TestSharedHitScreen(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("requires public Nocturne inputs")
	}
	f := finiteDenseFixture{c: newCompactFixture(t, dir, path)}
	var err error
	f.a, err = BuildFinitePieceAtlas(f.c.parts, f.c.layout)
	if err != nil {
		t.Fatal(err)
	}
	f.geo, err = contactGeometry(f.c.parts, f.c.layout)
	if err != nil {
		t.Fatal(err)
	}
	f.slots = make([]int, f.a.Width*f.a.Height)
	for i, at := range f.a.Taps {
		f.slots[at] = i + 1
	}
	parts := visibleParts(t, dir, "nocturne")
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, layout)
	c := f.c
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	for _, tick := range []int{12, 181, 214, 271} {
		l, _ := visibleLamp("nocturne", tick)
		direct := make([]matrix.Vec3, len(f.a.Queries)+1)
		for i, q := range f.a.Queries {
			direct[i+1] = c.sharedDirect(q, l)
		}
		r.project(t, visibleTourView("nocturne", tick))
		var hits []int
		for i, h := range r.owner {
			if h != 0 {
				hits = append(hits, i)
			}
		}
		var rows []int
		id := make(map[int]int)
		var probes [pairedSeeds][]chartref.Query
		var truth [pairedSeeds][]chartref.Estimate
		var weights [pairedStrata]int
		for rep := range pairedSeeds {
			seed := uint64(0x19552de) + uint64(rep)
			rng := rand.New(rand.NewPCG(0x5671f, seed))
			for i := range pairedStrata {
				lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
				at := hits[lo+rng.IntN(hi-lo)]
				weights[i] = hi - lo
				x := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
				q := chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(x[0], x[1], x[2])}
				probes[rep] = append(probes[rep], q)
				q.Face = c.toPlayer[q.Face]
				pieceTransferTaps(&f.a, q, func(tex int, w matrix.Float) {
					if _, ok := id[tex]; w > 0 && !ok && f.slots[tex] > 0 {
						id[tex] = len(rows)
						rows = append(rows, f.slots[tex]-1)
					}
				})
			}
			truth[rep], err = chartref.Evaluate(c.srcFaces, []incident.Source{l}, rho, probes[rep], pairedRays, seed)
			if err != nil {
				t.Fatal(err)
			}
		}
		values := make([]sharedHitResult, len(rows))
		var wg sync.WaitGroup
		for lane := range 8 {
			wg.Go(func() {
				for i := lane; i < len(rows); i += 8 {
					qs, err := f.a.packetSamples(f.geo, rows[i])
					if err != nil {
						t.Error(err)
						return
					}
					values[i] = f.sharedHits(rows[i], qs, l, direct)
				}
			})
		}
		wg.Wait()
		var invalid, front, missing int
		for _, x := range values {
			invalid += x.missing
			front += x.front
		}
		var lost [3]int
		var b, e [3][pairedSeeds]float64
		for rep := range pairedSeeds {
			var stats [3]reflectorStats
			for i, q := range probes[rep] {
				albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				q.Face = c.toPlayer[q.Face]
				var sums [3]matrix.Vec3
				var mass matrix.Float
				pieceTransferTaps(&f.a, q, func(tex int, w matrix.Float) {
					if j, ok := id[tex]; ok && w > 0 {
						for k, x := range values[j].sums {
							sums[k].AddAssign(x.Scale(w))
						}
						mass += w
					}
				})
				if mass < .999999 {
					missing++
					continue
				}
				for k, x := range sums {
					stats[k].add(truth[rep][i], x, albedo, weights[i], 0, 0)
				}
			}
			for k, s := range stats {
				lost[k] += s.lost
				b[k][rep] = 100 * s.err.estimate / s.err.truth
				e[k][rep] = 100 * s.err.absolute / s.err.truth
			}
		}
		t.Logf("tick=%d distinct rows=%d unmapped hit=%d/%d receiver=%d", tick, len(rows), invalid, invalid+front, missing)
		for k, name := range []string{"exact", "shared", "thin64"} {
			y, dy := pairedInterval(b[k])
			a, da := pairedInterval(e[k])
			t.Logf("tick=%d %s brightness=%.3f±%.3f Yerr=%.3f±%.3f supported lost=%d", tick, name, y, dy, a, da, lost[k])
			if k == 2 && (lost[k] > 0 || y < 95 || y > 105 || a > 15) {
				t.Error("shared screen failed", tick)
			}
		}
	}
}
