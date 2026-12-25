//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

type slopeMoment struct {
	near [3]float64
	far  [16][3]float64
	m    [16]float64
}

func slopeBatch(w *areaWorld, l incident.Source, q chartref.Query, shift uint64, count int, transverse matrix.Vec3) (a slopeMoment) {
	n := w.normals[q.Face]
	o := q.Position.Add(w.lifts[q.Face])
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	g := chartref.Geometry{Tree: w.tree, Faces: w.faces}
	for j := range count {
		z := (float64(j) + (float64(uint32(shift))+.5)*0x1p-32) / float64(count)
		t := (float64(bits.Reverse32(uint32(j))^uint32(shift>>32)) + .5) * 0x1p-32
		s, c := math.Sincos(2 * math.Pi * t)
		d := u.Scale(matrix.Float(math.Sqrt(z) * c)).Add(v.Scale(matrix.Float(math.Sqrt(z) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
		h, ok := g.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
		far := !ok || h.T >= .25
		band := 0
		if far {
			// Equal cosine probability for a transverse slope over a hemisphere.
			dt, dn := float64(d.Dot(transverse)), float64(d.Dot(n))
			band = max(0, min(15, int(8*(1+dt/math.Hypot(dn, dt)))))
			a.m[band]++
		}
		if !ok || w.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		var p matrix.Vec3
		for k := range p {
			p[k] = matrix.Float(float64(o[k]) + h.T*float64(d[k]))
		}
		delta := l.Position.Subtract(p)
		r := delta.Length()
		if r == 0 {
			continue
		}
		cos := min(1, w.normals[h.Prim].Dot(delta.Shrink(r)))
		if cos <= 0 {
			continue
		}
		start := p.Add(w.lifts[h.Prim])
		if _, blocked := g.Intersect(tinybvh.Ray{Origin: start, Direction: l.Position.Subtract(start), Limit: 1}, true); blocked {
			continue
		}
		scale := 1 / max(.0001, l.Constant+l.Linear*r+l.Quadratic*r*r)
		rgb := l.Radiance.Scale(cos * scale).Multiply(w.rho(int(h.Prim), h.U, h.V)).Scale(1 / math.Pi)
		for k, x := range rgb {
			if far {
				a.far[band][k] += float64(x)
			} else {
				a.near[k] += float64(x)
			}
		}
	}
	return
}

// Choose the closest finite edge in the original scene, suppressing flat
// interior triangulation diagonals and edges perpendicular to the plane.
// Its projected perpendicular is fixed for the probe and all its taps.
type slopeEdge struct {
	x, e    contactPoint
	face, k int
}

func slopeEdges(geo []contactFace) (out []slopeEdge) {
	for i, f := range geo {
		tri := exteriorFace(f)
		for k, x := range tri {
			if j := f.neighbor[k]; j != 0 {
				flat := true
				for _, q := range geo[j-1].p {
					if !slices.Contains(f.p[:], q) && solidOrientation(f.p, q) != 0 {
						flat = false
						break
					}
				}
				if flat {
					continue
				}
			}
			out = append(out, slopeEdge{x, tri[(k+1)%3].Subtract(x), i, k})
		}
	}
	return
}
func slopeAxis(edges []slopeEdge, p, n matrix.Vec3) (axis matrix.Vec3, edge slopeEdge, distance float64) {
	distance = math.Inf(1)
	o, m := cacheWorld(p), cacheWorld(n)
	for _, e := range edges {
		d := o.Subtract(e.x)
		ds := d.Subtract(e.e.Scale(max(0, min(1, d.Dot(e.e)/e.e.LengthSquared())))).LengthSquared()
		if ds >= distance {
			continue
		}
		a := m.Cross(e.e)
		if a.LengthSquared() <= 1e-14*e.e.LengthSquared() {
			continue
		}
		distance, edge, axis = ds, e, bandVec(a.Normal())
	}
	return axis, edge, math.Sqrt(distance)
}

func (s *slopeMoment) add(b *slopeMoment, scale float64) {
	for k, x := range b.near {
		s.near[k] += scale * x
	}
	for i, z := range b.m {
		s.m[i] += scale * z
		for k, x := range b.far[i] {
			s.far[i][k] += scale * x
		}
	}
}

type slopeStats struct {
	positive, lost, positiveBands, empty, missing, powerless int
}

func slopeRGB(a [3]float64) matrix.Vec3 { return matrix.NewVec3(a[0], a[1], a[2]) }

func (s *slopeStats) project(t *testing.T, q, taps *slopeMoment, bands int, detail bool) (estimate, truth matrix.Vec3) {
	pred, ref := q.near, q.near
	for j := range bands {
		var m, z float64
		var a, b [3]float64
		for i := j * 16 / bands; i < (j+1)*16/bands; i++ {
			m += q.m[i]
			z += taps.m[i]
			for k := range a {
				a[k] += q.far[i][k]
				b[k] += taps.far[i][k]
			}
		}
		if m == 0 {
			continue
		}
		if z == 0 {
			s.empty++
		}
		if a != [3]float64{} {
			s.positiveBands++
			if z == 0 {
				s.missing++
			} else if b == [3]float64{} {
				s.powerless++
			}
		}
		for k := range ref {
			ref[k] += a[k]
			if z > 0 {
				pred[k] += m * b[k] / z
			}
		}
		if detail {
			t.Logf("bands=%d j=%d queryMass=%.9g poolMass=%.9g trueR=%.9g poolR=%.9g predictedR=%.9g", bands, j, m, z, a[0], b[0], m*b[0]/max(z, 1e-300))
		}
	}
	if ref != [3]float64{} {
		s.positive++
		if pred == [3]float64{} {
			s.lost++
		}
	}
	return slopeRGB(pred), slopeRGB(ref)
}

func TestSlopeReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	w := newAreaWorld(t, c.srcFaces, c.srcDonors)
	lut := make([]int, c.atlas.Width*c.atlas.Height)
	for i, j := range c.atlas.Taps {
		lut[j] = i + 1
	}
	from := make([]int, len(c.toPlayer))
	for i, j := range c.toPlayer {
		from[j] = i
	}
	t.Log("25cm split with exact query near and far mass, pooled conditional RGB, same 16 cosine slope bands for probe and taps. Unknown conditionals contribute zero. Paired delete-one-batch jackknife SE covers sampling only. Empty counts absent pooled mass for nonzero query far mass. Missing is the positive subset. Powerless has pooled mass but no observed energy for a positive reference band.")
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	edges := slopeEdges(geo)
	screen := func(v compactView, opening bool) {
		single := len(v.probes) == 1
		lamp, _ := visibleLamp("nocturne", v.tick)
		type tap struct {
			at     int
			weight matrix.Float
		}
		weights := make([][]tap, len(v.probes))
		queries := slices.Clone(v.probes)
		type sampleKey struct {
			at   int
			axis matrix.Vec3
		}
		addr := map[sampleKey]int{}
		axes := make([]matrix.Vec3, len(v.probes))
		for i, q := range v.probes {
			axis, e, dist := slopeAxis(edges, q.Position, w.normals[q.Face])
			if axis == (matrix.Vec3{}) {
				t.Fatal("axis unavailable")
			}
			axes[i] = axis
			q.Face = c.toPlayer[q.Face]
			if opening {
				t.Logf("query=%v playerFace=%d edge=%d/%d axis=%v distance=%.9g", q.Position, q.Face, e.face, e.k, axis, dist)
			}
			var support matrix.Float
			pieceTransferTaps(&c.atlas, q, func(at int, f matrix.Float) {
				if f <= 0 || lut[at] == 0 {
					return
				}
				k, ok := addr[sampleKey{at, axis}]
				if !ok {
					req := c.atlas.Queries[lut[at]-1]
					p, _, _ := c.exchange.data(req)
					k = len(queries)
					axes = append(axes, axis)
					addr[sampleKey{at, axis}] = k
					queries = append(queries, chartref.Query{Face: from[req.Face], Position: p})
				}
				weights[i] = append(weights[i], tap{k, f})
				support += f
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Fatal("missing support", v.tick, i, support)
			}
		}

		if lamp.Kind != incident.PointSource || lamp.ClusterRange != 0 {
			t.Fatal("unexpected light")
		}
		batches, count := 8, 2048
		if single || v.tick >= 213 {
			batches, count = 128, 8192
		}
		data := make([][]slopeMoment, len(queries))
		workers := min(4, runtime.GOMAXPROCS(0))
		var wg sync.WaitGroup
		for worker := range workers {
			wg.Go(func() {
				for i := worker; i < len(queries); i += workers {
					q := queries[i]
					key := uint64(q.Face)
					for _, p := range q.Position {
						key = (key ^ math.Float64bits(float64(p))) * 0x9e3779b97f4a7c15
						key ^= key >> 32
					}
					data[i] = make([]slopeMoment, batches)
					for rep := range batches / 8 {
						rng := rand.NewPCG(0xc5be3741+uint64(rep), key)
						for k := range 8 {
							data[i][8*rep+k] = slopeBatch(w, lamp, q, rng.Uint64(), count, axes[i])
						}
					}
				}
			})
		}
		wg.Wait()

		type metrics [5]float64
		totals := make([]slopeMoment, len(queries))
		for i, x := range data {
			for j := range x {
				totals[i].add(&x[j], 1)
			}
		}
		var sums [2]slopeStats
		score := func(skip int) metrics {
			var errs [2]visibleError
			var stats [2]slopeStats
			nb := batches
			if skip >= 0 {
				nb--
			}
			mass := 1 / float64(nb*count)
			merge := func(dst *slopeMoment, i int, weight float64) {
				x := totals[i]
				if skip >= 0 {
					x.add(&data[i][skip], -1)
				}
				dst.add(&x, mass*weight)
			}
			for i, q := range v.probes {
				var camera, pool slopeMoment
				merge(&camera, i, 1)
				for _, k := range weights[i] {
					merge(&pool, k.at, float64(k.weight))
				}
				rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				for j, bands := range []int{1, 16} {
					got, want := stats[j].project(t, &camera, &pool, bands, opening && skip < 0)
					if opening && skip < 0 {
						t.Logf("bands=%d nearR=%g referenceR=%g estimateR=%g", bands, camera.near[0], want[0], got[0])
					}
					errs[j].add(chartref.Estimate{RGB: want}, chartref.Estimate{RGB: got}, rho, v.weights[i])
				}
			}
			if skip < 0 {
				sums = stats
			}
			return metrics{100 * errs[0].estimate / errs[0].truth, 100 * errs[0].absolute / errs[0].truth, 100 * errs[1].estimate / errs[1].truth, 100 * errs[1].absolute / errs[1].truth, errs[0].truth}
		}
		result := score(-1)
		var mu, se metrics
		for j := range batches {
			x := score(j)
			for k, v := range x {
				d := v - mu[k]
				mu[k] += d / float64(j+1)
				se[k] += d * (v - mu[k])
			}
		}
		for k, v := range se {
			se[k] = math.Sqrt(v * float64(batches-1) / float64(batches))
		}
		for j, bands := range []int{1, 16} {
			s := sums[j]
			t.Logf("tick=%d opening=%v rays=%d refSE=%.4f%% bands=%d Y=%.4f±%.4f NMAE=%.4f±%.4f lost=%d/%d empty=%d missing=%d powerless=%d posBands=%d", v.tick, opening, count*batches, 100*se[4]/result[4], bands, result[j*2], se[j*2], result[j*2+1], se[j*2+1], s.lost, s.positive, s.empty, s.missing, s.powerless, s.positiveBands)
		}
	}
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
	screen(compactView{tick: 181, probes: []chartref.Query{c.openingProbe(t, dir)}, weights: []int{1}}, true)
}
